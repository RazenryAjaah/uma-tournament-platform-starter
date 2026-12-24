package identity

import (
	"slices"
)

// Permission represents an atomic backend-enforced capability mapped from docs/security/RBAC_MATRIX.md.
type Permission string

const (
	PermPlatformSettings    Permission = "platform.settings"
	PermOrgManage           Permission = "org.manage"
	PermOrgAuditRead        Permission = "org.audit.read"
	PermTournamentConfig    Permission = "tournament.config"
	PermTournamentOps       Permission = "tournament.ops"
	PermFinanceVerify       Permission = "finance.verify_payment"
	PermRaceManage          Permission = "race.manage"
	PermRaceSubmitResult    Permission = "race.submit_result"
	PermRaceVerifyResult    Permission = "race.verify_result"
	PermRaceCorrectResult   Permission = "race.correct_result"
	PermScoringModifyLocked Permission = "scoring.modify_locked"
	PermPublicView          Permission = "public.view"
)

// AllRoles enumerates every canonical role in the platform.
var AllRoles = []RoleCode{
	RolePlatformAdmin,
	RoleOrgOwner,
	RoleOrgAdmin,
	RoleTournamentAdmin,
	RoleOrganizer,
	RoleFinance,
	RoleRaceOperator,
	RoleResultVerifier,
	RolePlayer,
	RoleSpectator,
}

// IsValidTournamentRole validates whether role may be assigned at tournament scope.
func IsValidTournamentRole(role RoleCode) bool {
	switch role {
	case RoleTournamentAdmin,
		RoleOrganizer,
		RoleFinance,
		RoleRaceOperator,
		RoleResultVerifier,
		RolePlayer,
		RoleSpectator:
		return true
	default:
		return false
	}
}

// RolePermissions defines the authoritative capability matrix per role (docs/security/RBAC_MATRIX.md).
var rolePermissions = map[RoleCode][]Permission{
	RolePlatformAdmin: {
		PermPlatformSettings,
		PermOrgManage,
		PermOrgAuditRead,
		PermTournamentConfig,
		PermTournamentOps,
		PermFinanceVerify,
		PermRaceManage,
		PermRaceSubmitResult,
		PermRaceVerifyResult,
		PermRaceCorrectResult,
		PermScoringModifyLocked,
		PermPublicView,
	},
	RoleOrgOwner: {
		PermOrgManage,
		PermOrgAuditRead,
		PermTournamentConfig,
		PermTournamentOps,
		PermFinanceVerify,
		PermRaceManage,
		PermRaceSubmitResult,
		PermRaceVerifyResult,
		PermRaceCorrectResult,
		PermScoringModifyLocked,
		PermPublicView,
	},
	RoleOrgAdmin: {
		PermOrgManage,
		PermOrgAuditRead,
		PermTournamentConfig,
		PermTournamentOps,
		PermRaceManage,
		PermRaceSubmitResult,
		PermRaceVerifyResult,
		PermPublicView,
	},
	RoleTournamentAdmin: {
		PermTournamentConfig,
		PermTournamentOps,
		PermRaceManage,
		PermRaceSubmitResult,
		PermRaceVerifyResult,
		PermRaceCorrectResult,
		PermScoringModifyLocked,
		PermPublicView,
	},
	RoleOrganizer: {
		PermTournamentOps,
		PermRaceManage,
		PermPublicView,
	},
	RoleFinance: {
		PermFinanceVerify,
		PermPublicView,
	},
	RoleRaceOperator: {
		PermRaceManage,
		PermRaceSubmitResult,
		PermPublicView,
	},
	RoleResultVerifier: {
		PermRaceVerifyResult,
		PermRaceCorrectResult,
		PermPublicView,
	},
	RolePlayer: {
		PermPublicView,
	},
	RoleSpectator: {
		PermPublicView,
	},
}

// RoleHasPermission checks whether a single role grants permission per RBAC_MATRIX.md.
func RoleHasPermission(role RoleCode, perm Permission) bool {
	return slices.Contains(rolePermissions[role], perm)
}

// CanOnPlatform evaluates whether principal holds perm at platform scope.
func (p Principal) CanOnPlatform(perm Permission) bool {
	if perm == PermPublicView {
		return true
	}
	for _, ra := range p.Roles {
		if ra.ScopeType == ScopePlatform && RoleHasPermission(ra.RoleCode, perm) {
			return true
		}
	}
	return false
}

// CanInOrg evaluates whether principal holds perm within organizationID (including platform_admin).
func (p Principal) CanInOrg(organizationID string, perm Permission) bool {
	if perm == PermPublicView {
		return true
	}
	if p.CanOnPlatform(perm) {
		return true
	}
	for _, ra := range p.Roles {
		if ra.ScopeType == ScopeOrganization &&
			ra.OrganizationID != nil &&
			*ra.OrganizationID == organizationID &&
			RoleHasPermission(ra.RoleCode, perm) {
			return true
		}
	}
	return false
}

// CanInTournament evaluates whether principal holds perm for (organizationID, tournamentID),
// inheriting platform and parent organization grants while blocking cross-tenant/cross-tournament access.
func (p Principal) CanInTournament(organizationID, tournamentID string, perm Permission) bool {
	if perm == PermPublicView {
		return true
	}
	if p.CanInOrg(organizationID, perm) {
		return true
	}
	for _, ra := range p.Roles {
		if ra.ScopeType == ScopeTournament &&
			ra.OrganizationID != nil && *ra.OrganizationID == organizationID &&
			ra.TournamentID != nil && *ra.TournamentID == tournamentID &&
			RoleHasPermission(ra.RoleCode, perm) {
			return true
		}
	}
	return false
}

// CanVerifyRaceResult enforces both PermRaceVerifyResult AND default Separation of Duties:
// a user cannot verify a race result they submitted themselves.
func (p Principal) CanVerifyRaceResult(organizationID, tournamentID, submittedByUserID string) bool {
	if p.User.ID == "" || p.User.ID == submittedByUserID {
		return false
	}
	return p.CanInTournament(organizationID, tournamentID, PermRaceVerifyResult)
}

// OrgPermissions returns the sorted deduplicated list of permissions p holds inside organizationID.
func (p Principal) OrgPermissions(organizationID string) []Permission {
	seen := make(map[Permission]struct{})
	for _, ra := range p.Roles {
		if ra.ScopeType == ScopePlatform ||
			(ra.ScopeType == ScopeOrganization && ra.OrganizationID != nil && *ra.OrganizationID == organizationID) {
			for _, perm := range rolePermissions[ra.RoleCode] {
				seen[perm] = struct{}{}
			}
		}
	}
	seen[PermPublicView] = struct{}{}
	out := make([]Permission, 0, len(seen))
	for perm := range seen {
		out = append(out, perm)
	}
	slices.Sort(out)
	return out
}

// TournamentPermissions returns the sorted deduplicated list of permissions p holds for (organizationID, tournamentID).
func (p Principal) TournamentPermissions(organizationID, tournamentID string) []Permission {
	seen := make(map[Permission]struct{})
	for _, perm := range p.OrgPermissions(organizationID) {
		seen[perm] = struct{}{}
	}
	for _, ra := range p.Roles {
		if ra.ScopeType == ScopeTournament &&
			ra.OrganizationID != nil && *ra.OrganizationID == organizationID &&
			ra.TournamentID != nil && *ra.TournamentID == tournamentID {
			for _, perm := range rolePermissions[ra.RoleCode] {
				seen[perm] = struct{}{}
			}
		}
	}
	out := make([]Permission, 0, len(seen))
	for perm := range seen {
		out = append(out, perm)
	}
	slices.Sort(out)
	return out
}
