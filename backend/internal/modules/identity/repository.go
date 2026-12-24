package identity

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
)

// Repository handles PostgreSQL persistence for users, sessions, and active roles.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs an identity Repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type userWithPassword struct {
	user         User
	passwordHash string
}

type createUserParams struct {
	Email        string
	Username     string
	DisplayName  string
	UmaID        string
	PasswordHash string
	TokenHash    string
	UserAgent    string
	IPAddress    *netip.Addr
	ExpiresAt    time.Time
	RequestID    string
}

func (r *Repository) createUserWithSession(ctx context.Context, p createUserParams) (User, string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, "", fmt.Errorf("begin register transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var user User
	const insertUserSQL = `
INSERT INTO users (email, username, display_name, uma_id, password_hash, last_login_at)
VALUES ($1, $2, $3, $4, $5, NOW())
RETURNING id::text, email, username, display_name, uma_id, status, email_verified_at, last_login_at, created_at, updated_at`

	err = tx.QueryRow(ctx, insertUserSQL, p.Email, p.Username, p.DisplayName, p.UmaID, p.PasswordHash).Scan(
		&user.ID,
		&user.Email,
		&user.Username,
		&user.DisplayName,
		&user.UmaID,
		&user.Status,
		&user.EmailVerifiedAt,
		&user.LastLoginAt,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if mapped := mapUniqueViolation(err); mapped != nil {
			return User{}, "", mapped
		}
		return User{}, "", fmt.Errorf("insert user: %w", err)
	}

	var sessionID string
	const insertSessionSQL = `
INSERT INTO user_sessions (user_id, token_hash, user_agent, ip_address, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id::text`

	if err := tx.QueryRow(
		ctx,
		insertSessionSQL,
		user.ID,
		p.TokenHash,
		p.UserAgent,
		p.IPAddress,
		p.ExpiresAt,
	).Scan(&sessionID); err != nil {
		return User{}, "", fmt.Errorf("insert registration session: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:  &user.ID,
		ScopeType:    string(ScopePlatform),
		Action:       "user.registered",
		ResourceType: "user",
		ResourceID:   user.ID,
		AfterState: map[string]string{
			"username":     user.Username,
			"display_name": user.DisplayName,
			"status":       user.Status,
		},
		RequestID: p.RequestID,
		IPAddress: p.IPAddress,
	}); err != nil {
		return User{}, "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return User{}, "", fmt.Errorf("commit register transaction: %w", err)
	}
	return user, sessionID, nil
}

func (r *Repository) findUserByEmail(ctx context.Context, email string) (userWithPassword, error) {
	const q = `
SELECT id::text, email, username, display_name, uma_id, password_hash, status, email_verified_at, last_login_at, created_at, updated_at
  FROM users
 WHERE LOWER(email) = LOWER($1)`

	var rec userWithPassword
	err := r.pool.QueryRow(ctx, q, email).Scan(
		&rec.user.ID,
		&rec.user.Email,
		&rec.user.Username,
		&rec.user.DisplayName,
		&rec.user.UmaID,
		&rec.passwordHash,
		&rec.user.Status,
		&rec.user.EmailVerifiedAt,
		&rec.user.LastLoginAt,
		&rec.user.CreatedAt,
		&rec.user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return userWithPassword{}, ErrUserNotFound
		}
		return userWithPassword{}, fmt.Errorf("find user by email: %w", err)
	}
	return rec, nil
}

type createLoginSessionParams struct {
	UserID    string
	TokenHash string
	UserAgent string
	IPAddress *netip.Addr
	ExpiresAt time.Time
	RequestID string
}

func (r *Repository) createLoginSession(ctx context.Context, p createLoginSessionParams) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin login transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE users SET last_login_at = NOW(), updated_at = NOW() WHERE id = $1`, p.UserID); err != nil {
		return "", fmt.Errorf("update last_login_at: %w", err)
	}

	var sessionID string
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO user_sessions (user_id, token_hash, user_agent, ip_address, expires_at)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id::text`,
		p.UserID,
		p.TokenHash,
		p.UserAgent,
		p.IPAddress,
		p.ExpiresAt,
	).Scan(&sessionID); err != nil {
		return "", fmt.Errorf("insert login session: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:  &p.UserID,
		ScopeType:    string(ScopePlatform),
		Action:       "auth.login",
		ResourceType: "user_session",
		ResourceID:   sessionID,
		RequestID:    p.RequestID,
		IPAddress:    p.IPAddress,
	}); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit login transaction: %w", err)
	}
	return sessionID, nil
}

func (r *Repository) revokeSessionByHash(ctx context.Context, tokenHash, requestID string, ip *netip.Addr) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin logout transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var sessionID, userID string
	err = tx.QueryRow(
		ctx,
		`UPDATE user_sessions
		    SET revoked_at = NOW()
		  WHERE token_hash = $1 AND revoked_at IS NULL
		 RETURNING id::text, user_id::text`,
		tokenHash,
	).Scan(&sessionID, &userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("revoke session: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:  &userID,
		ScopeType:    string(ScopePlatform),
		Action:       "auth.logout",
		ResourceType: "user_session",
		ResourceID:   sessionID,
		RequestID:    requestID,
		IPAddress:    ip,
	}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit logout transaction: %w", err)
	}
	return nil
}

func (r *Repository) authenticateSession(ctx context.Context, tokenHash string) (Principal, error) {
	const q = `
SELECT s.id::text,
       u.id::text, u.email, u.username, u.display_name, u.uma_id,
       u.discord_id, u.discord_username, u.discord_avatar, u.status,
       u.email_verified_at, u.last_login_at, u.created_at, u.updated_at
  FROM user_sessions s
  JOIN users u ON u.id = s.user_id
 WHERE s.token_hash = $1
   AND s.revoked_at IS NULL
   AND s.expires_at > NOW()`

	var p Principal
	err := r.pool.QueryRow(ctx, q, tokenHash).Scan(
		&p.SessionID,
		&p.User.ID,
		&p.User.Email,
		&p.User.Username,
		&p.User.DisplayName,
		&p.User.UmaID,
		&p.User.DiscordID,
		&p.User.DiscordUsername,
		&p.User.DiscordAvatar,
		&p.User.Status,
		&p.User.EmailVerifiedAt,
		&p.User.LastLoginAt,
		&p.User.CreatedAt,
		&p.User.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Principal{}, ErrUnauthorized
		}
		return Principal{}, fmt.Errorf("authenticate session: %w", err)
	}

	if p.User.Status != "active" {
		return Principal{}, ErrAccountInactive
	}

	roles, err := r.listActiveRoles(ctx, p.User.ID)
	if err != nil {
		return Principal{}, err
	}
	p.Roles = roles
	return p, nil
}

func (r *Repository) listActiveRoles(ctx context.Context, userID string) ([]RoleAssignment, error) {
	const q = `
SELECT id::text, role_code, scope_type, organization_id::text, tournament_id::text, created_at
  FROM role_assignments
 WHERE user_id = $1
   AND revoked_at IS NULL
 ORDER BY created_at ASC`

	rows, err := r.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("list active role assignments: %w", err)
	}
	defer rows.Close()

	roles := make([]RoleAssignment, 0)
	for rows.Next() {
		var ra RoleAssignment
		if err := rows.Scan(
			&ra.ID,
			&ra.RoleCode,
			&ra.ScopeType,
			&ra.OrganizationID,
			&ra.TournamentID,
			&ra.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan role assignment: %w", err)
		}
		roles = append(roles, ra)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate role assignments: %w", err)
	}
	return roles, nil
}

func (r *Repository) updateProfile(ctx context.Context, userID, displayName, umaID string) (User, error) {
	var u User
	err := r.pool.QueryRow(
		ctx,
		`UPDATE users
		    SET display_name = $2,
		        uma_id = $3,
		        updated_at = NOW()
		  WHERE id = $1
		 RETURNING id::text, email, username, display_name, uma_id,
		           discord_id, discord_username, discord_avatar, status,
		           email_verified_at, last_login_at, created_at, updated_at`,
		userID, displayName, umaID,
	).Scan(
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.UmaID,
		&u.DiscordID, &u.DiscordUsername, &u.DiscordAvatar, &u.Status,
		&u.EmailVerifiedAt, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, fmt.Errorf("update profile: %w", err)
	}
	return u, nil
}

func mapUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch {
	case strings.Contains(pgErr.ConstraintName, "email"):
		return ErrEmailTaken
	case strings.Contains(pgErr.ConstraintName, "username"):
		return ErrUsernameTaken
	default:
		return nil
	}
}
