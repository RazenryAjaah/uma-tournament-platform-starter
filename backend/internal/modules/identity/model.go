package identity

import (
	"errors"
	"slices"
	"time"
)

// RoleCode enumerates backend-enforced RBAC roles defined in AGENTS.md.
type RoleCode string

const (
	RolePlatformAdmin   RoleCode = "platform_admin"
	RoleOrgOwner        RoleCode = "org_owner"
	RoleOrgAdmin        RoleCode = "org_admin"
	RoleTournamentAdmin RoleCode = "tournament_admin"
	RoleOrganizer       RoleCode = "organizer"
	RoleRaceOperator    RoleCode = "race_operator"
	RoleResultVerifier  RoleCode = "result_verifier"
	RoleFinance         RoleCode = "finance"
	RolePlayer          RoleCode = "player"
	RoleSpectator       RoleCode = "spectator"
)

// ScopeType enumerates authorization scope levels.
type ScopeType string

const (
	ScopePlatform     ScopeType = "platform"
	ScopeOrganization ScopeType = "organization"
	ScopeTournament   ScopeType = "tournament"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrEmailTaken         = errors.New("email is already registered")
	ErrUsernameTaken      = errors.New("username is already taken")
	ErrUnauthorized       = errors.New("authentication required")
	ErrForbidden          = errors.New("insufficient permissions for requested scope")
	ErrAccountInactive    = errors.New("account is not active")
	ErrUserNotFound       = errors.New("user not found")
)

// User is the public-safe representation of an account (never includes password_hash).
type User struct {
	ID              string     `json:"id"`
	Email           string     `json:"email"`
	Username        string     `json:"username"`
	DisplayName     string     `json:"display_name"`
	UmaID           string     `json:"uma_id"`
	DiscordID       string     `json:"discord_id,omitempty"`
	DiscordUsername string     `json:"discord_username,omitempty"`
	DiscordAvatar   string     `json:"discord_avatar,omitempty"`
	Status          string     `json:"status"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	LastLoginAt     *time.Time `json:"last_login_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// RoleAssignment represents an active server-resolved role grant.
type RoleAssignment struct {
	ID             string    `json:"id"`
	RoleCode       RoleCode  `json:"role_code"`
	ScopeType      ScopeType `json:"scope_type"`
	OrganizationID *string   `json:"organization_id,omitempty"`
	TournamentID   *string   `json:"tournament_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// Principal is the authenticated actor resolved from PostgreSQL on each request.
type Principal struct {
	User      User             `json:"user"`
	Roles     []RoleAssignment `json:"roles"`
	SessionID string           `json:"-"`
}

// HasPlatformAdmin returns true when the actor holds an active platform_admin grant.
func (p Principal) HasPlatformAdmin() bool {
	for _, r := range p.Roles {
		if r.ScopeType == ScopePlatform && r.RoleCode == RolePlatformAdmin {
			return true
		}
	}
	return false
}

// HasOrgRole returns true when the actor is a platform_admin or holds any of the
// allowed roles scoped to organizationID.
func (p Principal) HasOrgRole(organizationID string, allowed ...RoleCode) bool {
	if p.HasPlatformAdmin() {
		return true
	}
	for _, r := range p.Roles {
		if r.ScopeType == ScopeOrganization &&
			r.OrganizationID != nil &&
			*r.OrganizationID == organizationID &&
			slices.Contains(allowed, r.RoleCode) {
			return true
		}
	}
	return false
}

// HasAnyOrgRole returns true when the actor is a platform_admin or holds any active
// role scoped to organizationID.
func (p Principal) HasAnyOrgRole(organizationID string) bool {
	if p.HasPlatformAdmin() {
		return true
	}
	for _, r := range p.Roles {
		if r.ScopeType == ScopeOrganization &&
			r.OrganizationID != nil &&
			*r.OrganizationID == organizationID {
			return true
		}
	}
	return false
}

// IsValidOrgRole validates whether role may be assigned at organization scope.
func IsValidOrgRole(role RoleCode) bool {
	switch role {
	case RoleOrgOwner,
		RoleOrgAdmin,
		RoleTournamentAdmin,
		RoleOrganizer,
		RoleRaceOperator,
		RoleResultVerifier,
		RoleFinance,
		RolePlayer,
		RoleSpectator:
		return true
	default:
		return false
	}
}
