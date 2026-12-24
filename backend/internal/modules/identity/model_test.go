package identity

import "testing"

func TestPrincipalAuthorizationHelpers(t *testing.T) {
	orgA := "11111111-1111-1111-1111-111111111111"
	orgB := "22222222-2222-2222-2222-222222222222"

	orgOwner := Principal{
		Roles: []RoleAssignment{
			{
				RoleCode:       RoleOrgOwner,
				ScopeType:      ScopeOrganization,
				OrganizationID: &orgA,
			},
		},
	}

	if orgOwner.HasPlatformAdmin() {
		t.Fatal("org owner should not have platform_admin")
	}
	if !orgOwner.HasOrgRole(orgA, RoleOrgOwner, RoleOrgAdmin) {
		t.Fatal("expected orgOwner to be authorized in orgA")
	}
	if orgOwner.HasOrgRole(orgB, RoleOrgOwner, RoleOrgAdmin) {
		t.Fatal("orgOwner must NOT be authorized in orgB (cross-tenant violation)")
	}
	if orgOwner.HasAnyOrgRole(orgB) {
		t.Fatal("orgOwner must NOT have any role in orgB")
	}

	platformAdmin := Principal{
		Roles: []RoleAssignment{
			{
				RoleCode:  RolePlatformAdmin,
				ScopeType: ScopePlatform,
			},
		},
	}
	if !platformAdmin.HasPlatformAdmin() || !platformAdmin.HasOrgRole(orgB, RoleOrgOwner) {
		t.Fatal("platform_admin should be authorized across organizations")
	}
}
