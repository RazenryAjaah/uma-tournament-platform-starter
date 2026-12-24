package identity

import "testing"

func TestRBACPermissionMatrixMatchesSpec(t *testing.T) {
	orgA := "11111111-1111-1111-1111-111111111111"
	orgB := "22222222-2222-2222-2222-222222222222"
	tournA := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	tournB := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"

	makeOrgPrincipal := func(userID string, role RoleCode, orgID string) Principal {
		return Principal{
			User: User{ID: userID},
			Roles: []RoleAssignment{{
				RoleCode:       role,
				ScopeType:      ScopeOrganization,
				OrganizationID: &orgID,
			}},
		}
	}
	makeTournPrincipal := func(userID string, role RoleCode, orgID, tournID string) Principal {
		return Principal{
			User: User{ID: userID},
			Roles: []RoleAssignment{{
				RoleCode:       role,
				ScopeType:      ScopeTournament,
				OrganizationID: &orgID,
				TournamentID:   &tournID,
			}},
		}
	}

	platformAdmin := Principal{
		User:  User{ID: "u-plat"},
		Roles: []RoleAssignment{{RoleCode: RolePlatformAdmin, ScopeType: ScopePlatform}},
	}
	orgOwner := makeOrgPrincipal("u-owner", RoleOrgOwner, orgA)
	orgAdmin := makeOrgPrincipal("u-admin", RoleOrgAdmin, orgA)
	tournAdmin := makeTournPrincipal("u-tadmin", RoleTournamentAdmin, orgA, tournA)
	organizer := makeTournPrincipal("u-orgz", RoleOrganizer, orgA, tournA)
	finance := makeTournPrincipal("u-fin", RoleFinance, orgA, tournA)
	raceOp := makeTournPrincipal("u-op", RoleRaceOperator, orgA, tournA)
	verifier := makeTournPrincipal("u-ver", RoleResultVerifier, orgA, tournA)
	player := makeTournPrincipal("u-player", RolePlayer, orgA, tournA)
	spectator := makeTournPrincipal("u-spec", RoleSpectator, orgA, tournA)

	// 1. Platform settings: ONLY platform_admin
	if !platformAdmin.CanOnPlatform(PermPlatformSettings) {
		t.Fatal("platform_admin must have platform.settings")
	}
	for _, p := range []Principal{orgOwner, orgAdmin, tournAdmin, organizer, finance, raceOp, verifier, player, spectator} {
		if p.CanOnPlatform(PermPlatformSettings) {
			t.Fatalf("role %v must NOT have platform.settings", p.Roles)
		}
	}

	// 2. Finance verification: ONLY platform_admin, org_owner, finance (separation from org_admin/tournament_admin/organizer)
	for _, allowed := range []Principal{platformAdmin, orgOwner, finance} {
		if !allowed.CanInTournament(orgA, tournA, PermFinanceVerify) {
			t.Fatalf("expected %v to verify payments in tournA", allowed.Roles)
		}
	}
	for _, denied := range []Principal{orgAdmin, tournAdmin, organizer, raceOp, verifier, player, spectator} {
		if denied.CanInTournament(orgA, tournA, PermFinanceVerify) {
			t.Fatalf("role %v must NOT verify payments", denied.Roles)
		}
	}
	// Cross-tournament isolation for finance
	if finance.CanInTournament(orgA, tournB, PermFinanceVerify) || finance.CanInTournament(orgB, tournA, PermFinanceVerify) {
		t.Fatal("tournament-scoped finance must NOT verify payments in another tournament or organization")
	}

	// 3. Tournament config: platform_admin, org_owner, org_admin, tournament_admin
	for _, allowed := range []Principal{platformAdmin, orgOwner, orgAdmin, tournAdmin} {
		if !allowed.CanInTournament(orgA, tournA, PermTournamentConfig) {
			t.Fatalf("expected %v to configure tournA", allowed.Roles)
		}
	}
	for _, denied := range []Principal{organizer, finance, raceOp, verifier, player, spectator} {
		if denied.CanInTournament(orgA, tournA, PermTournamentConfig) {
			t.Fatalf("role %v must NOT configure tournaments", denied.Roles)
		}
	}

	// 4. Race Operator submits results but CANNOT verify; Result Verifier verifies but CANNOT submit.
	if !raceOp.CanInTournament(orgA, tournA, PermRaceSubmitResult) {
		t.Fatal("race_operator must be able to submit race results")
	}
	if raceOp.CanInTournament(orgA, tournA, PermRaceVerifyResult) {
		t.Fatal("race_operator must NOT be able to verify race results")
	}
	if !verifier.CanInTournament(orgA, tournA, PermRaceVerifyResult) {
		t.Fatal("result_verifier must be able to verify race results")
	}
	if verifier.CanInTournament(orgA, tournA, PermRaceSubmitResult) {
		t.Fatal("result_verifier must NOT submit race results")
	}

	// 5. Separation of duties: even org_owner / result_verifier CANNOT self-verify their own submission.
	if verifier.CanVerifyRaceResult(orgA, tournA, verifier.User.ID) {
		t.Fatal("self-verification must be rejected by default")
	}
	if orgOwner.CanVerifyRaceResult(orgA, tournA, orgOwner.User.ID) {
		t.Fatal("org_owner self-verification must be rejected by default")
	}
	if !verifier.CanVerifyRaceResult(orgA, tournA, raceOp.User.ID) {
		t.Fatal("result_verifier must be able to verify race_operator submission")
	}

	// 6. Locked scoring modifications: ONLY platform_admin, org_owner, tournament_admin
	for _, allowed := range []Principal{platformAdmin, orgOwner, tournAdmin} {
		if !allowed.CanInTournament(orgA, tournA, PermScoringModifyLocked) {
			t.Fatalf("expected %v to have scoring.modify_locked", allowed.Roles)
		}
	}
	for _, denied := range []Principal{orgAdmin, organizer, finance, raceOp, verifier, player, spectator} {
		if denied.CanInTournament(orgA, tournA, PermScoringModifyLocked) {
			t.Fatalf("role %v must NOT have scoring.modify_locked", denied.Roles)
		}
	}

	// 7. Player & Spectator cannot perform staff operations.
	for _, staffPerm := range []Permission{
		PermOrgManage, PermOrgAuditRead, PermTournamentConfig, PermTournamentOps,
		PermFinanceVerify, PermRaceManage, PermRaceSubmitResult, PermRaceVerifyResult,
	} {
		if player.CanInTournament(orgA, tournA, staffPerm) || spectator.CanInTournament(orgA, tournA, staffPerm) {
			t.Fatalf("player/spectator must NOT hold staff permission %s", staffPerm)
		}
	}
}
