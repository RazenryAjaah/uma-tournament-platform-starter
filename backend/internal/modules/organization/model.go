package organization

import (
	"errors"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

var (
	ErrNotFound                 = errors.New("organization not found")
	ErrSlugTaken                = errors.New("organization slug is already taken")
	ErrForbidden                = errors.New("insufficient permissions for organization")
	ErrUserNotFound             = errors.New("target user not found")
	ErrAlreadyMember            = errors.New("user is already an active member of this organization")
	ErrNotMember                = errors.New("user is not an active member of this organization")
	ErrRoleAlreadyGranted       = errors.New("role is already active for this user in this organization")
	ErrRoleNotAssigned          = errors.New("role is not currently active for this user")
	ErrLastOwnerCannotBeRevoked = errors.New("cannot revoke the last active organization owner")
	ErrOrgHasTournaments        = errors.New("cannot delete organization while it still has tournaments; delete draft tournaments or archive the organization instead")
)

// ValidationError carries structured field validation errors.
type ValidationError struct {
	Fields []httpserver.FieldError
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

// Organization represents a tournament operating organization.
type Organization struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Member represents an organization member and their active org-scoped roles.
type Member struct {
	UserID      string              `json:"user_id"`
	Email       string              `json:"email"`
	Username    string              `json:"username"`
	DisplayName string              `json:"display_name"`
	Status      string              `json:"status"`
	JoinedAt    *time.Time          `json:"joined_at,omitempty"`
	Roles       []identity.RoleCode `json:"roles"`
}
