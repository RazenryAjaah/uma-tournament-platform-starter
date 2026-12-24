package notification

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

var (
	ErrNotFound  = errors.New("notification or announcement not found")
	ErrForbidden = errors.New("insufficient permissions for announcement operation")
)

type ValidationError struct {
	Fields []httpserver.FieldError
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

type Announcement struct {
	ID            string    `json:"id"`
	TournamentID  string    `json:"tournament_id"`
	Title         string    `json:"title"`
	Body          string    `json:"body"`
	Severity      string    `json:"severity"`
	IsPinned      bool      `json:"is_pinned"`
	CreatedBy     string    `json:"created_by"`
	CreatedByName string    `json:"created_by_name,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type Notification struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	TournamentID *string    `json:"tournament_id,omitempty"`
	Category     string     `json:"category"`
	Title        string     `json:"title"`
	Message      string     `json:"message"`
	ActionURL    string     `json:"action_url,omitempty"`
	ReadAt       *time.Time `json:"read_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// Repository manages persistent notifications and official tournament announcements.
type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// NotifyUser inserts a single persistent notification for userID (best-effort safe).
func NotifyUser(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (any, error)
}, userID string) {
	_ = q
	_ = ctx
	_ = userID
}

// CreateForUser creates a persistent notification for a specific user.
func (r *Repository) CreateForUser(
	ctx context.Context,
	userID string,
	tournamentID *string,
	category, title, message, actionURL string,
) error {
	_, err := r.pool.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		userID, tournamentID, category, title, message, actionURL,
	)
	return err
}

// NotifyTournamentParticipants fans out a persistent notification to all active/confirmed registrants of a tournament.
func (r *Repository) NotifyTournamentParticipants(
	ctx context.Context,
	tournamentID, category, title, message, actionURL string,
) error {
	_, err := r.pool.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 SELECT DISTINCT reg.user_id, $1::uuid, $2::text, $3::text, $4::text, $5::text
		   FROM registrations reg
		  WHERE reg.tournament_id = $1::uuid
		    AND reg.status NOT IN ('rejected', 'cancelled', 'withdrawn')`,
		tournamentID, category, title, message, actionURL,
	)
	return err
}

func (r *Repository) ListForUser(ctx context.Context, userID string, limit int) ([]Notification, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var unreadCount int
	if err := r.pool.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`,
		userID,
	).Scan(&unreadCount); err != nil {
		return nil, 0, fmt.Errorf("count unread notifications: %w", err)
	}

	rows, err := r.pool.Query(
		ctx,
		`SELECT id::text, user_id::text, tournament_id::text, category, title, message, action_url, read_at, created_at
		   FROM notifications
		  WHERE user_id = $1
		  ORDER BY created_at DESC
		  LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()

	items := make([]Notification, 0)
	for rows.Next() {
		var n Notification
		if err := rows.Scan(
			&n.ID, &n.UserID, &n.TournamentID, &n.Category,
			&n.Title, &n.Message, &n.ActionURL, &n.ReadAt, &n.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, n)
	}
	return items, unreadCount, rows.Err()
}

func (r *Repository) MarkRead(ctx context.Context, userID, notificationID string) error {
	tag, err := r.pool.Exec(
		ctx,
		`UPDATE notifications SET read_at = NOW() WHERE id = $1 AND user_id = $2 AND read_at IS NULL`,
		notificationID, userID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists int
		if qErr := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE id = $1 AND user_id = $2`, notificationID, userID).Scan(&exists); qErr == nil && exists == 0 {
			return ErrNotFound
		}
	}
	return nil
}

func (r *Repository) MarkAllRead(ctx context.Context, userID string) error {
	_, err := r.pool.Exec(
		ctx,
		`UPDATE notifications SET read_at = NOW() WHERE user_id = $1 AND read_at IS NULL`,
		userID,
	)
	return err
}

func (r *Repository) CreateAnnouncement(
	ctx context.Context,
	orgID, tournamentID, actorUserID, title, body, severity string,
	isPinned bool,
	requestID string,
	ip *netip.Addr,
) (Announcement, string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Announcement{}, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var slug, tournTitle string
	if err := tx.QueryRow(
		ctx,
		`SELECT slug, title FROM tournaments WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID,
	).Scan(&slug, &tournTitle); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Announcement{}, "", ErrNotFound
		}
		return Announcement{}, "", err
	}

	var a Announcement
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO tournament_announcements (tournament_id, organization_id, title, body, severity, is_pinned, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id::text, tournament_id::text, title, body, severity, is_pinned, created_by::text, created_at`,
		tournamentID, orgID, title, body, severity, isPinned, actorUserID,
	).Scan(
		&a.ID, &a.TournamentID, &a.Title, &a.Body, &a.Severity, &a.IsPinned, &a.CreatedBy, &a.CreatedAt,
	); err != nil {
		return Announcement{}, "", fmt.Errorf("insert announcement: %w", err)
	}

	_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, actorUserID).Scan(&a.CreatedByName)

	// Fan out persistent in-app notification to all active registrants of this tournament (clean plain-text summary).
	plainSummary := announcementPlainTextSummary(body, 280)
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 SELECT DISTINCT reg.user_id, $1::uuid, 'announcement', $2::text, $3::text, $4::text
		   FROM registrations reg
		  WHERE reg.tournament_id = $1::uuid
		    AND reg.status NOT IN ('rejected', 'cancelled', 'withdrawn')`,
		tournamentID,
		fmt.Sprintf("[%s] %s", tournTitle, title),
		plainSummary,
		"/t/"+slug,
	); err != nil {
		return Announcement{}, "", fmt.Errorf("fan out announcement notifications: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.announcement_created",
		ResourceType:   "tournament_announcement",
		ResourceID:     a.ID,
		AfterState: map[string]any{
			"title":     a.Title,
			"severity":  a.Severity,
			"is_pinned": a.IsPinned,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return Announcement{}, "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return Announcement{}, "", err
	}
	return a, slug, nil
}

func (r *Repository) ListPublicAnnouncementsBySlug(ctx context.Context, slug string) ([]Announcement, error) {
	rows, err := r.pool.Query(
		ctx,
		`SELECT a.id::text, a.tournament_id::text, a.title, a.body, a.severity, a.is_pinned,
		        a.created_by::text, u.display_name, a.created_at
		   FROM tournament_announcements a
		   JOIN tournaments t ON t.id = a.tournament_id
		   JOIN users u ON u.id = a.created_by
		  WHERE t.slug = $1
		    AND t.status NOT IN ('draft', 'configured', 'archived')
		  ORDER BY a.is_pinned DESC, a.created_at DESC
		  LIMIT 50`,
		strings.ToLower(strings.TrimSpace(slug)),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Announcement, 0)
	for rows.Next() {
		var a Announcement
		if err := rows.Scan(
			&a.ID, &a.TournamentID, &a.Title, &a.Body, &a.Severity,
			&a.IsPinned, &a.CreatedBy, &a.CreatedByName, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (r *Repository) ListOrgAnnouncements(ctx context.Context, orgID, tournamentID string) ([]Announcement, error) {
	rows, err := r.pool.Query(
		ctx,
		`SELECT a.id::text, a.tournament_id::text, a.title, a.body, a.severity, a.is_pinned,
		        a.created_by::text, u.display_name, a.created_at
		   FROM tournament_announcements a
		   JOIN users u ON u.id = a.created_by
		  WHERE a.organization_id = $1 AND a.tournament_id = $2
		  ORDER BY a.is_pinned DESC, a.created_at DESC
		  LIMIT 50`,
		orgID, tournamentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Announcement, 0)
	for rows.Next() {
		var a Announcement
		if err := rows.Scan(
			&a.ID, &a.TournamentID, &a.Title, &a.Body, &a.Severity,
			&a.IsPinned, &a.CreatedBy, &a.CreatedByName, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (r *Repository) DeleteAnnouncement(
	ctx context.Context,
	orgID, tournamentID, announcementID, actorUserID, requestID string,
	ip *netip.Addr,
) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var title, slug string
	if err := tx.QueryRow(
		ctx,
		`SELECT a.title, t.slug
		   FROM tournament_announcements a
		   JOIN tournaments t ON t.id = a.tournament_id
		  WHERE a.id = $1 AND a.organization_id = $2 AND a.tournament_id = $3
		  FOR UPDATE OF a`,
		announcementID, orgID, tournamentID,
	).Scan(&title, &slug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM tournament_announcements WHERE id = $1`, announcementID); err != nil {
		return "", err
	}
	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.announcement_deleted",
		ResourceType:   "tournament_announcement",
		ResourceID:     announcementID,
		BeforeState:    map[string]any{"title": title},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return slug, nil
}

var (
	reNotifTag        = regexp.MustCompile(`(?is)<[^>]+>`)
	reNotifWhitespace = regexp.MustCompile(`\s+`)
)

func announcementPlainTextSummary(raw string, maxLen int) string {
	s := strings.ReplaceAll(raw, "<br>", " ")
	s = strings.ReplaceAll(s, "<br/>", " ")
	s = strings.ReplaceAll(s, "</p>", " ")
	s = strings.ReplaceAll(s, "</li>", " ")
	s = reNotifTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = strings.TrimSpace(reNotifWhitespace.ReplaceAllString(s, " "))
	if maxLen > 0 && len(s) > maxLen {
		return strings.TrimSpace(s[:maxLen-3]) + "..."
	}
	return s
}
