package identity

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/security"
)

const sessionTTL = 7 * 24 * time.Hour

var (
	usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,31}$`)
	// Precomputed dummy Argon2id hash used when login email does not exist to reduce timing oracle leakage.
	dummyPasswordHash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

// ValidationError carries structured field-level validation failures.
type ValidationError struct {
	Fields []httpserver.FieldError
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

// Service implements authentication and principal resolution use cases.
type Service struct {
	repo *Repository
}

// NewService constructs an identity Service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// RegisterInput captures fields required to create an account.
type RegisterInput struct {
	Email       string
	Username    string
	DisplayName string
	UmaID       string
	Password    string
	UserAgent   string
	IPAddress   *netip.Addr
	RequestID   string
}

// LoginInput captures credentials for password login.
type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
	IPAddress *netip.Addr
	RequestID string
}

// AuthResult contains the authenticated user, active roles, and freshly issued session token.
type AuthResult struct {
	User         User             `json:"user"`
	Roles        []RoleAssignment `json:"roles"`
	SessionToken string           `json:"session_token"`
	ExpiresAt    time.Time        `json:"expires_at"`
}

// Register validates input, hashes the password with Argon2id, persists the user + session + audit log.
func (s *Service) Register(ctx context.Context, input RegisterInput) (AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	username := strings.ToLower(strings.TrimSpace(input.Username))
	displayName := strings.TrimSpace(input.DisplayName)
	umaID := strings.TrimSpace(input.UmaID)

	var fields []httpserver.FieldError
	if !isValidEmail(email) {
		fields = append(fields, httpserver.FieldError{Field: "email", Message: "must be a valid email address"})
	}
	if !usernamePattern.MatchString(username) {
		fields = append(fields, httpserver.FieldError{Field: "username", Message: "must be 3-32 lowercase letters, numbers, underscores, or hyphens"})
	}
	if len(displayName) < 1 || len(displayName) > 80 {
		fields = append(fields, httpserver.FieldError{Field: "display_name", Message: "must be between 1 and 80 characters"})
	}
	if len(umaID) > 32 {
		fields = append(fields, httpserver.FieldError{Field: "uma_id", Message: "must be at most 32 characters"})
	}
	if len(input.Password) < 12 || len(input.Password) > 128 {
		fields = append(fields, httpserver.FieldError{Field: "password", Message: "must be between 12 and 128 characters"})
	}
	if len(fields) > 0 {
		return AuthResult{}, &ValidationError{Fields: fields}
	}

	passwordHash, err := security.HashPassword(input.Password)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}

	rawToken, tokenHash, err := security.GenerateSessionToken()
	if err != nil {
		return AuthResult{}, err
	}
	expiresAt := time.Now().UTC().Add(sessionTTL)

	user, _, err := s.repo.createUserWithSession(ctx, createUserParams{
		Email:        email,
		Username:     username,
		DisplayName:  displayName,
		UmaID:        umaID,
		PasswordHash: passwordHash,
		TokenHash:    tokenHash,
		UserAgent:    truncateString(input.UserAgent, 255),
		IPAddress:    input.IPAddress,
		ExpiresAt:    expiresAt,
		RequestID:    input.RequestID,
	})
	if err != nil {
		return AuthResult{}, err
	}

	return AuthResult{
		User:         user,
		Roles:        []RoleAssignment{},
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// Login authenticates an existing user by email and password and issues a new session.
func (s *Service) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	var fields []httpserver.FieldError
	if email == "" {
		fields = append(fields, httpserver.FieldError{Field: "email", Message: "is required"})
	}
	if input.Password == "" {
		fields = append(fields, httpserver.FieldError{Field: "password", Message: "is required"})
	}
	if len(fields) > 0 {
		return AuthResult{}, &ValidationError{Fields: fields}
	}

	rec, err := s.repo.findUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			_, _ = security.VerifyPassword(input.Password, dummyPasswordHash)
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, err
	}

	ok, err := security.VerifyPassword(input.Password, rec.passwordHash)
	if err != nil {
		return AuthResult{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return AuthResult{}, ErrInvalidCredentials
	}
	if rec.user.Status != "active" {
		return AuthResult{}, ErrAccountInactive
	}

	rawToken, tokenHash, err := security.GenerateSessionToken()
	if err != nil {
		return AuthResult{}, err
	}
	expiresAt := time.Now().UTC().Add(sessionTTL)

	if _, err := s.repo.createLoginSession(ctx, createLoginSessionParams{
		UserID:    rec.user.ID,
		TokenHash: tokenHash,
		UserAgent: truncateString(input.UserAgent, 255),
		IPAddress: input.IPAddress,
		ExpiresAt: expiresAt,
		RequestID: input.RequestID,
	}); err != nil {
		return AuthResult{}, err
	}

	roles, err := s.repo.listActiveRoles(ctx, rec.user.ID)
	if err != nil {
		return AuthResult{}, err
	}

	now := time.Now().UTC()
	rec.user.LastLoginAt = &now

	return AuthResult{
		User:         rec.user,
		Roles:        roles,
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// Logout revokes the active session matching rawToken.
func (s *Service) Logout(ctx context.Context, rawToken, requestID string, ip *netip.Addr) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	return s.repo.revokeSessionByHash(ctx, security.HashToken(rawToken), requestID, ip)
}

// Authenticate validates a raw session token against PostgreSQL and resolves the Principal.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (Principal, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Principal{}, ErrUnauthorized
	}
	return s.repo.authenticateSession(ctx, security.HashToken(rawToken))
}

// UpdateProfile updates the signed-in user's display_name and Uma Musume Trainer ID (uma_id).
func (s *Service) UpdateProfile(ctx context.Context, actor Principal, displayName, umaID string) (User, error) {
	displayName = strings.TrimSpace(displayName)
	umaID = strings.TrimSpace(umaID)
	if displayName == "" {
		displayName = actor.User.DisplayName
	}
	var fields []httpserver.FieldError
	if len(displayName) < 1 || len(displayName) > 80 {
		fields = append(fields, httpserver.FieldError{Field: "display_name", Message: "must be between 1 and 80 characters"})
	}
	if len(umaID) > 32 {
		fields = append(fields, httpserver.FieldError{Field: "uma_id", Message: "must be at most 32 characters"})
	}
	if len(fields) > 0 {
		return User{}, &ValidationError{Fields: fields}
	}
	return s.repo.updateProfile(ctx, actor.User.ID, displayName, umaID)
}

func isValidEmail(email string) bool {
	if len(email) < 5 || len(email) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && strings.EqualFold(addr.Address, email) && strings.Contains(email, ".")
}

func truncateString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
