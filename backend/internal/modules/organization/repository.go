package organization

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
)

// Repository manages PostgreSQL persistence for organizations, memberships, and org-scoped roles.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs an organization Repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) createWithOwner(
	ctx context.Context,
	actorUserID, slug, name, description, requestID string,
	ip *netip.Addr,
) (Organization, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Organization{}, fmt.Errorf("begin create organization tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var org Organization
	const insertOrgSQL = `
INSERT INTO organizations (slug, name, description, created_by)
VALUES ($1, $2, $3, $4)
RETURNING id::text, slug, name, description, status, created_by::text, created_at, updated_at`

	err = tx.QueryRow(ctx, insertOrgSQL, slug, name, description, actorUserID).Scan(
		&org.ID,
		&org.Slug,
		&org.Name,
		&org.Description,
		&org.Status,
		&org.CreatedBy,
		&org.CreatedAt,
		&org.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Organization{}, ErrSlugTaken
		}
		return Organization{}, fmt.Errorf("insert organization: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO organization_memberships (organization_id, user_id, status, invited_by, joined_at)
		 VALUES ($1, $2, 'active', $2, NOW())`,
		org.ID,
		actorUserID,
	); err != nil {
		return Organization{}, fmt.Errorf("insert founder membership: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO role_assignments (user_id, role_code, scope_type, organization_id, granted_by, reason)
		 VALUES ($1, $2, 'organization', $3, $1, 'organization creator')`,
		actorUserID,
		string(identity.RoleOrgOwner),
		org.ID,
	); err != nil {
		return Organization{}, fmt.Errorf("insert founder org_owner role: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeOrganization),
		OrganizationID: &org.ID,
		Action:         "organization.created",
		ResourceType:   "organization",
		ResourceID:     org.ID,
		AfterState: map[string]string{
			"slug": org.Slug,
			"name": org.Name,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return Organization{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Organization{}, fmt.Errorf("commit create organization tx: %w", err)
	}
	return org, nil
}

func (r *Repository) listForUser(ctx context.Context, userID string, isPlatformAdmin bool, limit, offset int) ([]Organization, int64, error) {
	var total int64
	var rows pgx.Rows
	var err error

	if isPlatformAdmin {
		if err = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM organizations`).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count all organizations: %w", err)
		}
		rows, err = r.pool.Query(
			ctx,
			`SELECT id::text, slug, name, description, status, created_by::text, created_at, updated_at
			   FROM organizations
			  ORDER BY created_at DESC
			  LIMIT $1 OFFSET $2`,
			limit,
			offset,
		)
	} else {
		if err = r.pool.QueryRow(
			ctx,
			`SELECT COUNT(*)
			   FROM organizations o
			   JOIN organization_memberships m ON m.organization_id = o.id
			  WHERE m.user_id = $1 AND m.status = 'active'`,
			userID,
		).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count user organizations: %w", err)
		}
		rows, err = r.pool.Query(
			ctx,
			`SELECT o.id::text, o.slug, o.name, o.description, o.status, o.created_by::text, o.created_at, o.updated_at
			   FROM organizations o
			   JOIN organization_memberships m ON m.organization_id = o.id
			  WHERE m.user_id = $1 AND m.status = 'active'
			  ORDER BY o.created_at DESC
			  LIMIT $2 OFFSET $3`,
			userID,
			limit,
			offset,
		)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("list organizations: %w", err)
	}
	defer rows.Close()

	orgs := make([]Organization, 0, limit)
	for rows.Next() {
		var org Organization
		if err := rows.Scan(
			&org.ID,
			&org.Slug,
			&org.Name,
			&org.Description,
			&org.Status,
			&org.CreatedBy,
			&org.CreatedAt,
			&org.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan organization: %w", err)
		}
		orgs = append(orgs, org)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate organizations: %w", err)
	}
	return orgs, total, nil
}

func (r *Repository) getByID(ctx context.Context, orgID string) (Organization, error) {
	var org Organization
	err := r.pool.QueryRow(
		ctx,
		`SELECT id::text, slug, name, description, status, created_by::text, created_at, updated_at
		   FROM organizations
		  WHERE id = $1`,
		orgID,
	).Scan(
		&org.ID,
		&org.Slug,
		&org.Name,
		&org.Description,
		&org.Status,
		&org.CreatedBy,
		&org.CreatedAt,
		&org.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Organization{}, ErrNotFound
		}
		return Organization{}, fmt.Errorf("get organization by id: %w", err)
	}
	return org, nil
}

func (r *Repository) isActiveMember(ctx context.Context, orgID, userID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(
		ctx,
		`SELECT EXISTS(
			SELECT 1 FROM organization_memberships
			 WHERE organization_id = $1 AND user_id = $2 AND status = 'active'
		)`,
		orgID,
		userID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check organization membership: %w", err)
	}
	return exists, nil
}

func (r *Repository) listMembers(ctx context.Context, orgID string) ([]Member, error) {
	const q = `
SELECT u.id::text, u.email, u.username, u.display_name, m.status, m.joined_at,
       COALESCE(
           ARRAY_AGG(ra.role_code ORDER BY ra.created_at) FILTER (WHERE ra.id IS NOT NULL),
           ARRAY[]::text[]
       ) AS roles
  FROM organization_memberships m
  JOIN users u ON u.id = m.user_id
  LEFT JOIN role_assignments ra
         ON ra.user_id = m.user_id
        AND ra.organization_id = m.organization_id
        AND ra.scope_type = 'organization'
        AND ra.revoked_at IS NULL
 WHERE m.organization_id = $1
   AND m.status = 'active'
 GROUP BY u.id, u.email, u.username, u.display_name, m.status, m.joined_at, m.created_at
 ORDER BY m.created_at ASC`

	rows, err := r.pool.Query(ctx, q, orgID)
	if err != nil {
		return nil, fmt.Errorf("list organization members: %w", err)
	}
	defer rows.Close()

	members := make([]Member, 0)
	for rows.Next() {
		var m Member
		var rawRoles []string
		if err := rows.Scan(
			&m.UserID,
			&m.Email,
			&m.Username,
			&m.DisplayName,
			&m.Status,
			&m.JoinedAt,
			&rawRoles,
		); err != nil {
			return nil, fmt.Errorf("scan member row: %w", err)
		}
		m.Roles = make([]identity.RoleCode, 0, len(rawRoles))
		for _, rc := range rawRoles {
			m.Roles = append(m.Roles, identity.RoleCode(rc))
		}
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}
	return members, nil
}

func (r *Repository) addMemberWithRole(
	ctx context.Context,
	orgID, actorUserID, identifier string,
	role identity.RoleCode,
	reason, requestID string,
	ip *netip.Addr,
) (Member, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Member{}, fmt.Errorf("begin add member tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var member Member
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, email, username, display_name
		   FROM users
		  WHERE (LOWER(email) = LOWER($1) OR username = LOWER($1))
		    AND status = 'active'`,
		strings.TrimSpace(identifier),
	).Scan(&member.UserID, &member.Email, &member.Username, &member.DisplayName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Member{}, ErrUserNotFound
		}
		return Member{}, fmt.Errorf("lookup target user: %w", err)
	}

	var existingStatus string
	err = tx.QueryRow(
		ctx,
		`SELECT status FROM organization_memberships WHERE organization_id = $1 AND user_id = $2 FOR UPDATE`,
		orgID,
		member.UserID,
	).Scan(&existingStatus)
	if err == nil {
		if existingStatus == "active" {
			return Member{}, ErrAlreadyMember
		}
		if _, err := tx.Exec(
			ctx,
			`UPDATE organization_memberships
			    SET status = 'active', invited_by = $3, joined_at = NOW(), updated_at = NOW()
			  WHERE organization_id = $1 AND user_id = $2`,
			orgID,
			member.UserID,
			actorUserID,
		); err != nil {
			return Member{}, fmt.Errorf("reactivate organization membership: %w", err)
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO organization_memberships (organization_id, user_id, status, invited_by, joined_at)
			 VALUES ($1, $2, 'active', $3, NOW())`,
			orgID,
			member.UserID,
			actorUserID,
		); err != nil {
			return Member{}, fmt.Errorf("insert organization membership: %w", err)
		}
	} else {
		return Member{}, fmt.Errorf("check existing membership: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO role_assignments (user_id, role_code, scope_type, organization_id, granted_by, reason)
		 VALUES ($1, $2, 'organization', $3, $4, $5)
		 ON CONFLICT DO NOTHING`,
		member.UserID,
		string(role),
		orgID,
		actorUserID,
		reason,
	); err != nil {
		return Member{}, fmt.Errorf("grant initial org role: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeOrganization),
		OrganizationID: &orgID,
		Action:         "organization.member_added",
		ResourceType:   "organization_membership",
		ResourceID:     member.UserID,
		Reason:         reason,
		AfterState: map[string]any{
			"user_id":  member.UserID,
			"username": member.Username,
			"role":     role,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return Member{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Member{}, fmt.Errorf("commit add member tx: %w", err)
	}

	member.Status = "active"
	member.Roles = []identity.RoleCode{role}
	return member, nil
}

func (r *Repository) updateMemberRole(
	ctx context.Context,
	orgID, actorUserID, targetUserID string,
	action string,
	role identity.RoleCode,
	reason, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin role update tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var isMember bool
	if err := tx.QueryRow(
		ctx,
		`SELECT EXISTS(
			SELECT 1 FROM organization_memberships
			 WHERE organization_id = $1 AND user_id = $2 AND status = 'active'
		)`,
		orgID,
		targetUserID,
	).Scan(&isMember); err != nil {
		return fmt.Errorf("check target membership: %w", err)
	}
	if !isMember {
		return ErrNotMember
	}

	switch action {
	case "grant":
		_, err := tx.Exec(
			ctx,
			`INSERT INTO role_assignments (user_id, role_code, scope_type, organization_id, granted_by, reason)
			 VALUES ($1, $2, 'organization', $3, $4, $5)`,
			targetUserID,
			string(role),
			orgID,
			actorUserID,
			reason,
		)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrRoleAlreadyGranted
			}
			return fmt.Errorf("grant org role: %w", err)
		}

		if err := audit.Append(ctx, tx, audit.Entry{
			ActorUserID:    &actorUserID,
			ScopeType:      string(identity.ScopeOrganization),
			OrganizationID: &orgID,
			Action:         "organization.role_granted",
			ResourceType:   "role_assignment",
			ResourceID:     targetUserID,
			Reason:         reason,
			AfterState: map[string]any{
				"user_id": targetUserID,
				"role":    role,
			},
			RequestID: requestID,
			IPAddress: ip,
		}); err != nil {
			return err
		}

	case "revoke":
		if role == identity.RoleOrgOwner {
			rows, err := tx.Query(
				ctx,
				`SELECT id::text FROM role_assignments
				  WHERE organization_id = $1
				    AND scope_type = 'organization'
				    AND role_code = 'org_owner'
				    AND revoked_at IS NULL
				  FOR UPDATE`,
				orgID,
			)
			if err != nil {
				return fmt.Errorf("lock active org owners: %w", err)
			}
			ownerCount := 0
			for rows.Next() {
				ownerCount++
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return fmt.Errorf("iterate org owners: %w", err)
			}
			if ownerCount <= 1 {
				return ErrLastOwnerCannotBeRevoked
			}
		}

		tag, err := tx.Exec(
			ctx,
			`UPDATE role_assignments
			    SET revoked_at = NOW()
			  WHERE organization_id = $1
			    AND user_id = $2
			    AND scope_type = 'organization'
			    AND role_code = $3
			    AND revoked_at IS NULL`,
			orgID,
			targetUserID,
			string(role),
		)
		if err != nil {
			return fmt.Errorf("revoke org role: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrRoleNotAssigned
		}

		if err := audit.Append(ctx, tx, audit.Entry{
			ActorUserID:    &actorUserID,
			ScopeType:      string(identity.ScopeOrganization),
			OrganizationID: &orgID,
			Action:         "organization.role_revoked",
			ResourceType:   "role_assignment",
			ResourceID:     targetUserID,
			Reason:         reason,
			BeforeState: map[string]any{
				"user_id": targetUserID,
				"role":    role,
			},
			RequestID: requestID,
			IPAddress: ip,
		}); err != nil {
			return err
		}
	default:
		return errors.New("unsupported role update action")
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit role update tx: %w", err)
	}
	return nil
}

func (r *Repository) listAuditLogs(ctx context.Context, orgID string, limit, offset int) ([]audit.Record, int64, error) {
	return audit.ListByOrganization(ctx, r.pool, orgID, limit, offset)
}

func (r *Repository) updateOrganization(
	ctx context.Context,
	orgID, actorUserID, name, description, status, requestID string,
	ip *netip.Addr,
) (Organization, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Organization{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prevName, prevStatus string
	if err := tx.QueryRow(ctx, `SELECT name, status FROM organizations WHERE id = $1 FOR UPDATE`, orgID).Scan(&prevName, &prevStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Organization{}, ErrNotFound
		}
		return Organization{}, err
	}

	var org Organization
	if err := tx.QueryRow(
		ctx,
		`UPDATE organizations
		    SET name = $2, description = $3, status = $4, updated_at = NOW()
		  WHERE id = $1
		 RETURNING id::text, slug, name, description, status, created_by::text, created_at, updated_at`,
		orgID, name, description, status,
	).Scan(&org.ID, &org.Slug, &org.Name, &org.Description, &org.Status, &org.CreatedBy, &org.CreatedAt, &org.UpdatedAt); err != nil {
		return Organization{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeOrganization),
		OrganizationID: &orgID,
		Action:         "organization.updated",
		ResourceType:   "organization",
		ResourceID:     orgID,
		BeforeState:    map[string]any{"name": prevName, "status": prevStatus},
		AfterState:     map[string]any{"name": org.Name, "status": org.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Organization{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Organization{}, err
	}
	return org, nil
}

func (r *Repository) removeMember(
	ctx context.Context,
	orgID, actorUserID, targetUserID string,
	actorIsOwner bool,
	reason, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	if err := tx.QueryRow(
		ctx,
		`SELECT status FROM organization_memberships WHERE organization_id = $1 AND user_id = $2 FOR UPDATE`,
		orgID, targetUserID,
	).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotMember
		}
		return err
	}
	if status != "active" {
		return ErrNotMember
	}

	var targetIsOwner bool
	_ = tx.QueryRow(
		ctx,
		`SELECT EXISTS(
			SELECT 1 FROM role_assignments
			 WHERE organization_id = $1 AND user_id = $2 AND scope_type = 'organization'
			   AND role_code = 'org_owner' AND revoked_at IS NULL
		)`,
		orgID, targetUserID,
	).Scan(&targetIsOwner)

	if targetIsOwner {
		if !actorIsOwner {
			return ErrForbidden
		}
		rows, err := tx.Query(
			ctx,
			`SELECT id::text FROM role_assignments
			  WHERE organization_id = $1 AND scope_type = 'organization' AND role_code = 'org_owner' AND revoked_at IS NULL
			  FOR UPDATE`,
			orgID,
		)
		if err != nil {
			return err
		}
		ownerCount := 0
		for rows.Next() {
			ownerCount++
		}
		rows.Close()
		if ownerCount <= 1 {
			return ErrLastOwnerCannotBeRevoked
		}
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE organization_memberships SET status = 'removed', updated_at = NOW() WHERE organization_id = $1 AND user_id = $2`,
		orgID, targetUserID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		ctx,
		`UPDATE role_assignments SET revoked_at = NOW()
		  WHERE organization_id = $1 AND user_id = $2 AND revoked_at IS NULL`,
		orgID, targetUserID,
	); err != nil {
		return err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeOrganization),
		OrganizationID: &orgID,
		Action:         "organization.member_removed",
		ResourceType:   "organization_membership",
		ResourceID:     targetUserID,
		Reason:         reason,
		BeforeState:    map[string]any{"user_id": targetUserID, "status": "active"},
		AfterState:     map[string]any{"user_id": targetUserID, "status": "removed"},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) deleteOrganization(
	ctx context.Context,
	orgID, actorUserID, reason, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var slug, name, status string
	if err := tx.QueryRow(
		ctx,
		`SELECT slug, name, status FROM organizations WHERE id = $1 FOR UPDATE`,
		orgID,
	).Scan(&slug, &name, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	var tournCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM tournaments WHERE organization_id = $1`, orgID).Scan(&tournCount); err != nil {
		return err
	}
	if tournCount > 0 {
		return ErrOrgHasTournaments
	}

	// Preserve immutable audit_logs history while releasing FK before deleting the organization row.
	if _, err := tx.Exec(ctx, `UPDATE audit_logs SET organization_id = NULL WHERE organization_id = $1`, orgID); err != nil {
		return fmt.Errorf("detach audit logs for org delete: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM role_assignments WHERE organization_id = $1`, orgID); err != nil {
		return fmt.Errorf("delete org role assignments: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM organization_memberships WHERE organization_id = $1`, orgID); err != nil {
		return fmt.Errorf("delete org memberships: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:  &actorUserID,
		ScopeType:    string(identity.ScopePlatform),
		Action:       "organization.deleted",
		ResourceType: "organization",
		ResourceID:   orgID,
		Reason:       reason,
		BeforeState: map[string]any{
			"slug":   slug,
			"name":   name,
			"status": status,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID); err != nil {
		return fmt.Errorf("delete organization: %w", err)
	}
	return tx.Commit(ctx)
}
