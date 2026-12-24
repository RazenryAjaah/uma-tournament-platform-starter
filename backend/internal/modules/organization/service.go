package organization

import (
	"context"
	"net/netip"
	"regexp"
	"strings"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,62}$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Service enforces domain validation and scoped RBAC for organization operations.
type Service struct {
	repo *Repository
}

// NewService creates an organization Service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// CreateInput holds parameters to create an organization.
type CreateInput struct {
	Slug        string
	Name        string
	Description string
	RequestID   string
	IPAddress   *netip.Addr
}

// Create creates an organization and assigns the creator as active org_owner.
// Internal organization operations first: ONLY platform_admin may create organizations.
func (s *Service) Create(ctx context.Context, actor identity.Principal, input CreateInput) (Organization, error) {
	if !actor.HasPlatformAdmin() {
		return Organization{}, ErrForbidden
	}
	slug := strings.ToLower(strings.TrimSpace(input.Slug))
	name := strings.TrimSpace(input.Name)
	description := strings.TrimSpace(input.Description)

	var fields []httpserver.FieldError
	if !slugPattern.MatchString(slug) {
		fields = append(fields, httpserver.FieldError{Field: "slug", Message: "must be 3-63 lowercase letters, digits, or hyphens"})
	}
	if len(name) < 2 || len(name) > 120 {
		fields = append(fields, httpserver.FieldError{Field: "name", Message: "must be between 2 and 120 characters"})
	}
	if len(description) > 1000 {
		fields = append(fields, httpserver.FieldError{Field: "description", Message: "must be at most 1000 characters"})
	}
	if len(fields) > 0 {
		return Organization{}, &ValidationError{Fields: fields}
	}

	return s.repo.createWithOwner(ctx, actor.User.ID, slug, name, description, input.RequestID, input.IPAddress)
}

// List returns organizations visible to actor (only active memberships unless platform_admin).
func (s *Service) List(ctx context.Context, actor identity.Principal, params httpserver.PaginationParams) ([]Organization, int64, error) {
	return s.repo.listForUser(ctx, actor.User.ID, actor.HasPlatformAdmin(), params.PerPage, params.Offset)
}

// Get returns organization details only if actor is an active member or platform_admin.
func (s *Service) Get(ctx context.Context, actor identity.Principal, orgID string) (Organization, error) {
	if !isValidUUID(orgID) {
		return Organization{}, ErrNotFound
	}
	if err := s.requireMembershipOrPlatformAdmin(ctx, actor, orgID); err != nil {
		return Organization{}, err
	}
	return s.repo.getByID(ctx, orgID)
}

// UpdateInput holds editable fields for an organization.
type UpdateInput struct {
	Name        string
	Description string
	Status      string
	RequestID   string
	IPAddress   *netip.Addr
}

// Update updates organization metadata/status. Requires org_owner or platform_admin.
func (s *Service) Update(ctx context.Context, actor identity.Principal, orgID string, input UpdateInput) (Organization, error) {
	if !isValidUUID(orgID) {
		return Organization{}, ErrNotFound
	}
	if !actor.HasOrgRole(orgID, identity.RoleOrgOwner) {
		return Organization{}, ErrForbidden
	}
	name := strings.TrimSpace(input.Name)
	desc := strings.TrimSpace(input.Description)
	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status == "" {
		status = "active"
	}
	var fields []httpserver.FieldError
	if len(name) < 2 || len(name) > 120 {
		fields = append(fields, httpserver.FieldError{Field: "name", Message: "must be between 2 and 120 characters"})
	}
	if len(desc) > 1000 {
		fields = append(fields, httpserver.FieldError{Field: "description", Message: "must be at most 1000 characters"})
	}
	if status != "active" && status != "archived" && status != "suspended" {
		fields = append(fields, httpserver.FieldError{Field: "status", Message: "must be active, suspended, or archived"})
	}
	if len(fields) > 0 {
		return Organization{}, &ValidationError{Fields: fields}
	}
	return s.repo.updateOrganization(ctx, orgID, actor.User.ID, name, desc, status, input.RequestID, input.IPAddress)
}

// RemoveMember removes a member from the organization and revokes their org roles (protects last org_owner).
func (s *Service) RemoveMember(ctx context.Context, actor identity.Principal, orgID, targetUserID, reason, requestID string, ip *netip.Addr) error {
	if !isValidUUID(orgID) || !isValidUUID(targetUserID) {
		return ErrNotFound
	}
	if !actor.HasOrgRole(orgID, identity.RoleOrgOwner, identity.RoleOrgAdmin) {
		return ErrForbidden
	}
	return s.repo.removeMember(ctx, orgID, actor.User.ID, targetUserID, actor.HasOrgRole(orgID, identity.RoleOrgOwner), strings.TrimSpace(reason), requestID, ip)
}

// Delete removes an empty organization (0 tournaments). Requires org_owner or platform_admin.
func (s *Service) Delete(ctx context.Context, actor identity.Principal, orgID, reason, requestID string, ip *netip.Addr) error {
	if !isValidUUID(orgID) {
		return ErrNotFound
	}
	if !actor.HasOrgRole(orgID, identity.RoleOrgOwner) {
		return ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Deleted via organization governance settings"
	}
	return s.repo.deleteOrganization(ctx, orgID, actor.User.ID, reason, requestID, ip)
}

// ListMembers returns active members and roles for orgID if actor belongs to orgID or is platform_admin.
func (s *Service) ListMembers(ctx context.Context, actor identity.Principal, orgID string) ([]Member, error) {
	if !isValidUUID(orgID) {
		return nil, ErrNotFound
	}
	if err := s.requireMembershipOrPlatformAdmin(ctx, actor, orgID); err != nil {
		return nil, err
	}
	return s.repo.listMembers(ctx, orgID)
}

// AddMemberInput holds parameters for adding a member with an initial org role.
type AddMemberInput struct {
	Identifier string
	RoleCode   identity.RoleCode
	Reason     string
	RequestID  string
	IPAddress  *netip.Addr
}

// AddMember adds an existing user to orgID and assigns an initial scoped role.
func (s *Service) AddMember(ctx context.Context, actor identity.Principal, orgID string, input AddMemberInput) (Member, error) {
	if !isValidUUID(orgID) {
		return Member{}, ErrNotFound
	}
	if !actor.HasOrgRole(orgID, identity.RoleOrgOwner, identity.RoleOrgAdmin) {
		return Member{}, ErrForbidden
	}

	identifier := strings.TrimSpace(input.Identifier)
	reason := strings.TrimSpace(input.Reason)
	role := identity.RoleCode(strings.TrimSpace(string(input.RoleCode)))

	var fields []httpserver.FieldError
	if identifier == "" {
		fields = append(fields, httpserver.FieldError{Field: "identifier", Message: "email or username is required"})
	}
	if !identity.IsValidOrgRole(role) {
		fields = append(fields, httpserver.FieldError{Field: "role_code", Message: "must be a valid organization role"})
	}
	if len(reason) < 3 || len(reason) > 300 {
		fields = append(fields, httpserver.FieldError{Field: "reason", Message: "reason must be between 3 and 300 characters"})
	}
	if len(fields) > 0 {
		return Member{}, &ValidationError{Fields: fields}
	}

	// Only org_owner or platform_admin may assign privileged governance roles.
	if (role == identity.RoleOrgOwner || role == identity.RoleOrgAdmin) && !actor.HasOrgRole(orgID, identity.RoleOrgOwner) {
		return Member{}, ErrForbidden
	}

	return s.repo.addMemberWithRole(ctx, orgID, actor.User.ID, identifier, role, reason, input.RequestID, input.IPAddress)
}

// UpdateRoleInput holds parameters to grant or revoke an organization-scoped role.
type UpdateRoleInput struct {
	Action    string
	RoleCode  identity.RoleCode
	Reason    string
	RequestID string
	IPAddress *netip.Addr
}

// UpdateMemberRole grants or revokes a scoped role for an organization member with audit trail.
func (s *Service) UpdateMemberRole(
	ctx context.Context,
	actor identity.Principal,
	orgID, targetUserID string,
	input UpdateRoleInput,
) error {
	if !isValidUUID(orgID) || !isValidUUID(targetUserID) {
		return ErrNotFound
	}
	if !actor.HasOrgRole(orgID, identity.RoleOrgOwner, identity.RoleOrgAdmin) {
		return ErrForbidden
	}

	action := strings.ToLower(strings.TrimSpace(input.Action))
	role := identity.RoleCode(strings.TrimSpace(string(input.RoleCode)))
	reason := strings.TrimSpace(input.Reason)

	var fields []httpserver.FieldError
	if action != "grant" && action != "revoke" {
		fields = append(fields, httpserver.FieldError{Field: "action", Message: "must be 'grant' or 'revoke'"})
	}
	if !identity.IsValidOrgRole(role) {
		fields = append(fields, httpserver.FieldError{Field: "role_code", Message: "must be a valid organization role"})
	}
	if len(reason) < 3 || len(reason) > 300 {
		fields = append(fields, httpserver.FieldError{Field: "reason", Message: "reason must be between 3 and 300 characters"})
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}

	if (role == identity.RoleOrgOwner || role == identity.RoleOrgAdmin) && !actor.HasOrgRole(orgID, identity.RoleOrgOwner) {
		return ErrForbidden
	}

	return s.repo.updateMemberRole(ctx, orgID, actor.User.ID, targetUserID, action, role, reason, input.RequestID, input.IPAddress)
}

// ListAuditLogs returns append-only audit history for orgID, restricted to org admins/owners/platform admins.
func (s *Service) ListAuditLogs(
	ctx context.Context,
	actor identity.Principal,
	orgID string,
	params httpserver.PaginationParams,
) ([]audit.Record, int64, error) {
	if !isValidUUID(orgID) {
		return nil, 0, ErrNotFound
	}
	if !actor.HasOrgRole(orgID, identity.RoleOrgOwner, identity.RoleOrgAdmin) {
		return nil, 0, ErrForbidden
	}
	return s.repo.listAuditLogs(ctx, orgID, params.PerPage, params.Offset)
}

func (s *Service) requireMembershipOrPlatformAdmin(ctx context.Context, actor identity.Principal, orgID string) error {
	if actor.HasPlatformAdmin() {
		return nil
	}
	isMember, err := s.repo.isActiveMember(ctx, orgID, actor.User.ID)
	if err != nil {
		return err
	}
	if !isMember {
		return ErrForbidden
	}
	return nil
}

func isValidUUID(value string) bool {
	return uuidPattern.MatchString(value)
}
