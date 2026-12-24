package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/organization"
	"github.com/razenry/uma-tournament-platform/internal/modules/tournament"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/migrate"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
	"github.com/razenry/uma-tournament-platform/migrations"
)

func TestTournamentLifecyclePaidRegistrationAndFinanceRBAC(t *testing.T) {
	dbURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect test postgres: %v", err)
	}
	defer pool.Close()

	runner, err := migrate.NewRunner(pool, migrations.FS)
	if err != nil {
		t.Fatalf("create migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	identitySvc := identity.NewService(identity.NewRepository(pool))
	identityHandler := identity.NewHandler(identitySvc, log, false)
	orgSvc := organization.NewService(organization.NewRepository(pool))
	orgHandler := organization.NewHandler(orgSvc, identitySvc, log)
	tournSvc := tournament.NewService(tournament.NewRepository(pool))
	tournHandler := tournament.NewHandler(tournSvc, identitySvc, log)

	handler := httpserver.NewHandler(config.Config{
		AppEnv:             "test",
		LogLevel:           "info",
		HTTPAddr:           ":8080",
		DatabaseURL:        dbURL,
		CORSAllowedOrigins: []string{"http://localhost:3000"},
	}, httpserver.Dependencies{
		Logger: log,
		DB:     pool,
		Registrars: []httpserver.RouteRegistrar{
			identityHandler.RegisterRoutes,
			orgHandler.RegisterRoutes,
			tournHandler.RegisterRoutes,
		},
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	short := suffix[len(suffix)-8:]
	var createdUserIDs []string
	var createdOrgIDs []string
	var createdTournIDs []string

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		if len(createdTournIDs) > 0 {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM participants WHERE tournament_id = ANY($1::uuid[])`, createdTournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM teams WHERE tournament_id = ANY($1::uuid[])`, createdTournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM payments WHERE tournament_id = ANY($1::uuid[])`, createdTournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM registrations WHERE tournament_id = ANY($1::uuid[])`, createdTournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM role_assignments WHERE tournament_id = ANY($1::uuid[])`, createdTournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_logs WHERE tournament_id = ANY($1::uuid[])`, createdTournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM tournaments WHERE id = ANY($1::uuid[])`, createdTournIDs)
		}
		if len(createdOrgIDs) > 0 {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_logs WHERE organization_id = ANY($1::uuid[])`, createdOrgIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM role_assignments WHERE organization_id = ANY($1::uuid[])`, createdOrgIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM organization_memberships WHERE organization_id = ANY($1::uuid[])`, createdOrgIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM organizations WHERE id = ANY($1::uuid[])`, createdOrgIDs)
		}
		if len(createdUserIDs) > 0 {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM role_assignments WHERE user_id = ANY($1::uuid[])`, createdUserIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_logs WHERE actor_user_id = ANY($1::uuid[])`, createdUserIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM user_sessions WHERE user_id = ANY($1::uuid[])`, createdUserIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, createdUserIDs)
		}
	})

	// 1. Register distinct actors: Org Owner, Organizer, Finance, Player.
	owner := registerUser(t, srv.URL, "towner-"+short+"@example.test", "towner_"+short, "Org Owner", "uma-strong-pass-123")
	organizer := registerUser(t, srv.URL, "torgz-"+short+"@example.test", "torgz_"+short, "Tournament Organizer", "uma-strong-pass-123")
	finance := registerUser(t, srv.URL, "tfin-"+short+"@example.test", "tfin_"+short, "Finance Officer", "uma-strong-pass-123")
	player := registerUser(t, srv.URL, "tplay-"+short+"@example.test", "tplay_"+short, "Special Week", "uma-strong-pass-123")
	createdUserIDs = append(createdUserIDs, owner.User.ID, organizer.User.ID, finance.User.ID, player.User.ID)

	// 2. Owner (as internal platform_admin) creates organization and adds organizer + finance with their distinct roles.
	grantPlatformAdmin(t, pool, owner.User.ID)
	code, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations", owner.SessionToken, map[string]string{
		"slug":        "tracen-" + short,
		"name":        "Tracen Grand Prix",
		"description": "Phase 3 integration org",
	})
	if code != http.StatusCreated {
		t.Fatalf("create org failed %d: %s", code, body)
	}
	var orgResp struct {
		Data organization.Organization `json:"data"`
	}
	_ = json.Unmarshal(body, &orgResp)
	orgID := orgResp.Data.ID
	createdOrgIDs = append(createdOrgIDs, orgID)

	for _, member := range []struct {
		email string
		role  string
	}{
		{organizer.User.Email, "organizer"},
		{finance.User.Email, "finance"},
	} {
		code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/members", owner.SessionToken, map[string]string{
			"identifier": member.email,
			"role_code":  member.role,
			"reason":     "assigned distinct operational role",
		})
		if code != http.StatusCreated {
			t.Fatalf("add %s failed %d: %s", member.role, code, body)
		}
	}

	// 3. Organizer and Finance CANNOT create/configure a tournament (403 per RBAC_MATRIX.md).
	tournPayload := map[string]any{
		"slug":                 "autumn-cup-" + short,
		"title":                "Autumn Champions Cup",
		"description":          "Official Uma Musume paid competition",
		"competition_mode":     "individual",
		"draft_mode":           "organizer_draft",
		"format_type":          "single_elimination",
		"registration_type":    "paid",
		"entry_fee_amount":     50000,
		"entry_fee_currency":   "IDR",
		"payment_instructions": "Transfer to BCA 1234567890",
		"max_participants":     16,
	}
	for _, deniedToken := range []string{organizer.SessionToken, finance.SessionToken, player.SessionToken} {
		code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments", deniedToken, tournPayload)
		if code != http.StatusForbidden {
			t.Fatalf("expected 403 for non-config role creating tournament, got %d", code)
		}
	}

	// 4. Org Owner creates paid tournament in draft state; draft tournament must NOT appear in public discovery.
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments", owner.SessionToken, tournPayload)
	if code != http.StatusCreated {
		t.Fatalf("create tournament failed %d: %s", code, body)
	}
	var tResp struct {
		Data tournament.Tournament `json:"data"`
	}
	_ = json.Unmarshal(body, &tResp)
	tourn := tResp.Data
	createdTournIDs = append(createdTournIDs, tourn.ID)

	code, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/public/tournaments/"+tourn.Slug, "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("draft tournament must not be publicly visible, got %d", code)
	}

	// 5. Illegal state skip (draft -> registration_open) must fail with 409; valid transitions succeed.
	code, _ = doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/status", owner.SessionToken, map[string]string{
		"status": "registration_open",
		"reason": "illegal skip",
	})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 on illegal state skip, got %d", code)
	}

	for _, next := range []string{"configured", "published", "registration_open"} {
		code, body = doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/status", owner.SessionToken, map[string]string{
			"status": next,
			"reason": "phase progression",
		})
		if code != http.StatusOK {
			t.Fatalf("transition to %s failed %d: %s", next, code, body)
		}
	}

	// Public endpoint now exposes tournament WITHOUT leaking payment_instructions or internal data.
	code, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/public/tournaments/"+tourn.Slug, "", nil)
	if code != http.StatusOK {
		t.Fatalf("expected 200 for published public tournament, got %d: %s", code, body)
	}
	if strings.Contains(string(body), "BCA 1234567890") {
		t.Fatalf("public endpoint leaked private payment_instructions: %s", body)
	}

	// 6. Player registers for paid tournament with ID Uma -> awaiting_payment + unpaid payment record.
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/tournaments/"+tourn.ID+"/registrations", player.SessionToken, map[string]string{
		"entry_display_name": "Special Week",
		"uma_id":             "987654321",
	})
	if code != http.StatusCreated {
		t.Fatalf("player registration failed %d: %s", code, body)
	}
	var regResp struct {
		Data tournament.Registration `json:"data"`
	}
	_ = json.Unmarshal(body, &regResp)
	reg := regResp.Data
	if reg.Status != tournament.RegAwaitingPayment || reg.Payment == nil || reg.Payment.Status != tournament.PayUnpaid {
		t.Fatalf("unexpected paid registration state: %+v", reg)
	}

	// 7. Organizer CANNOT confirm paid registration before Finance approves payment (409).
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/registrations/"+reg.ID+"/confirm", organizer.SessionToken, map[string]string{
		"reason": "premature confirmation",
	})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 confirming unpaid registration, got %d: %s", code, body)
	}

	// 8. Player submits manual payment proof.
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/registrations/"+reg.ID+"/payment-proof", player.SessionToken, map[string]string{
		"proof_reference": "TRX-BCA-20261222-001",
		"proof_note":      "Paid via m-BCA",
	})
	if code != http.StatusOK {
		t.Fatalf("submit payment proof failed %d: %s", code, body)
	}

	// 9. Separation of duties: Organizer CANNOT list or verify payments (403); Finance CAN!
	code, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/payments", organizer.SessionToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("organizer must NOT view payments (expected 403, got %d)", code)
	}
	code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/payments/"+reg.Payment.ID+"/verify", organizer.SessionToken, map[string]string{
		"decision": "approved",
		"reason":   "organizer unauthorized attempt",
	})
	if code != http.StatusForbidden {
		t.Fatalf("organizer must NOT verify payments (expected 403, got %d)", code)
	}

	// Finance approves payment (does NOT auto-confirm registration per AGENTS.md).
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/payments/"+reg.Payment.ID+"/verify", finance.SessionToken, map[string]string{
		"decision": "approved",
		"reason":   "bank mutation matched TRX-BCA-20261222-001",
	})
	if code != http.StatusOK {
		t.Fatalf("finance approve payment failed %d: %s", code, body)
	}

	// 10. Finance CANNOT confirm registration (403); Organizer CAN now confirm after Finance approval!
	code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/registrations/"+reg.ID+"/confirm", finance.SessionToken, map[string]string{
		"reason": "finance should not confirm registration",
	})
	if code != http.StatusForbidden {
		t.Fatalf("finance must NOT confirm registrations (expected 403, got %d)", code)
	}

	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/registrations/"+reg.ID+"/confirm", organizer.SessionToken, map[string]string{
		"reason": "payment approved by finance, slot confirmed",
	})
	if code != http.StatusOK {
		t.Fatalf("organizer confirm registration failed %d: %s", code, body)
	}
	var confirmResp struct {
		Data tournament.Registration `json:"data"`
	}
	_ = json.Unmarshal(body, &confirmResp)
	if confirmResp.Data.Status != tournament.RegConfirmed || confirmResp.Data.Participant == nil {
		t.Fatalf("expected confirmed registration + participant, got %+v", confirmResp.Data)
	}

	// 11. Advance to check_in and verify player self check-in succeeds.
	for _, next := range []string{"registration_closed", "check_in"} {
		code, body = doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/status", owner.SessionToken, map[string]string{
			"status": next,
			"reason": "opening check-in",
		})
		if code != http.StatusOK {
			t.Fatalf("transition to %s failed %d: %s", next, code, body)
		}
	}

	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/participants/"+confirmResp.Data.Participant.ID+"/checkin", player.SessionToken, nil)
	if code != http.StatusOK {
		t.Fatalf("player check-in failed %d: %s", code, body)
	}
	if !strings.Contains(string(body), `"checked_in"`) {
		t.Fatalf("expected checked_in status, got %s", body)
	}

	// 12. Export Data Player CSV includes id_player and id_uma, and blocks regular players with 403.
	code, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/players/export", player.SessionToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("player must NOT export tournament player CSV (expected 403, got %d)", code)
	}
	code, csvBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/players/export", organizer.SessionToken, nil)
	if code != http.StatusOK {
		t.Fatalf("organizer export players CSV failed %d: %s", code, csvBody)
	}
	csvText := string(csvBody)
	if !strings.Contains(csvText, "id_player,id_uma,") || !strings.Contains(csvText, player.User.ID) || !strings.Contains(csvText, "987654321") {
		t.Fatalf("exported CSV missing id_player or id_uma: %s", csvText)
	}
}
