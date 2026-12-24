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

	"github.com/razenry/uma-tournament-platform/internal/modules/competition"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/notification"
	"github.com/razenry/uma-tournament-platform/internal/modules/organization"
	"github.com/razenry/uma-tournament-platform/internal/modules/payment"
	"github.com/razenry/uma-tournament-platform/internal/modules/tournament"
	"github.com/razenry/uma-tournament-platform/internal/modules/umapyoi"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/migrate"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
	"github.com/razenry/uma-tournament-platform/internal/platform/realtime"
	"github.com/razenry/uma-tournament-platform/migrations"
)

func TestMidtransPaymentGatewayAndCompleteCRUD(t *testing.T) {
	dbURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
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

	// Mock Midtrans Snap (app.*) and Core API (api.*) servers.
	const (
		testServerKey    = "SB-Mid-server-TEST-SECRET-123"
		testClientKey    = "SB-Mid-client-TEST-PUBLIC-456"
		testSigSecretKey = "MIDTRANS-SIG-SECRET-KEY-XYZ789"
	)

	var lastRefundKey string
	mockMidtrans := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/snap/v1/transactions":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token":        "snap-token-integration-001",
				"redirect_url": "https://app.sandbox.midtrans.com/snap/v4/redirection/snap-token-integration-001",
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/") && strings.HasSuffix(r.URL.Path, "/status"):
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/v2/"), "/")
			orderID := parts[0]
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code":        "200",
				"order_id":           orderID,
				"transaction_id":     "tx-midtrans-001",
				"transaction_status": "settlement",
				"fraud_status":       "accept",
				"payment_type":       "gopay",
				"gross_amount":       "75000.00",
			})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v2/") && strings.HasSuffix(r.URL.Path, "/refund"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if rk, ok := body["refund_key"].(string); ok {
				lastRefundKey = rk
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code":        "200",
				"transaction_id":     "tx-refund-001",
				"transaction_status": "refund",
				"refund_amount":      "75000.00",
				"refund_key":         lastRefundKey,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockMidtrans.Close()

	mtClient := payment.NewMidtransClientWithEndpoints(config.MidtransConfig{
		Enabled:            true,
		Env:                "sandbox",
		ServerKey:          testServerKey,
		ClientKey:          testClientKey,
		SignatureSecretKey: testSigSecretKey,
	}, mockMidtrans.URL, mockMidtrans.URL)

	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	hub := realtime.NewHub(log, []string{"http://localhost:3000"})
	identitySvc := identity.NewService(identity.NewRepository(pool))
	identityHandler := identity.NewHandler(identitySvc, log, false)
	orgSvc := organization.NewService(organization.NewRepository(pool))
	orgHandler := organization.NewHandler(orgSvc, identitySvc, log)
	tournSvc := tournament.NewService(tournament.NewRepository(pool))
	tournHandler := tournament.NewHandler(tournSvc, identitySvc, log)
	umaClient := umapyoi.NewClient("http://127.0.0.1:1/offline")
	compSvc := competition.NewService(competition.NewRepository(pool), hub, umaClient)
	compHandler := competition.NewHandler(compSvc, identitySvc, hub, log)
	notifSvc := notification.NewService(notification.NewRepository(pool), hub)
	notifHandler := notification.NewHandler(notifSvc, identitySvc, log)
	paySvc := payment.NewService(pool, mtClient, log)
	payHandler := payment.NewHandler(paySvc, identitySvc, log)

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
			compHandler.RegisterRoutes,
			notifHandler.RegisterRoutes,
			payHandler.RegisterRoutes,
		},
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	short := suffix[len(suffix)-8:]
	var userIDs, orgIDs, tournIDs []string

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		if len(tournIDs) > 0 {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM notifications WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM tournament_announcements WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM standings WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM score_entries WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM scoring_rule_versions WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM scoring_configs WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM race_results WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM races WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM matches WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM stages WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM participants WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM teams WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM payments WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM registrations WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM role_assignments WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_logs WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM tournaments WHERE id = ANY($1::uuid[])`, tournIDs)
		}
		if len(orgIDs) > 0 {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_logs WHERE organization_id = ANY($1::uuid[])`, orgIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM role_assignments WHERE organization_id = ANY($1::uuid[])`, orgIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM organization_memberships WHERE organization_id = ANY($1::uuid[])`, orgIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM organizations WHERE id = ANY($1::uuid[])`, orgIDs)
		}
		if len(userIDs) > 0 {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM notifications WHERE user_id = ANY($1::uuid[])`, userIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM role_assignments WHERE user_id = ANY($1::uuid[])`, userIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM sessions WHERE user_id = ANY($1::uuid[])`, userIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, userIDs)
		}
	})

	// 1. Register users: platform admin/owner, staff member, and 4 players.
	owner := registerUser(t, srv.URL, "pgo_"+short+"@example.com", "pgo_"+short, "PG Owner", "StrongPass!123")
	staff := registerUser(t, srv.URL, "pgs_"+short+"@example.com", "pgs_"+short, "PG Staff", "StrongPass!123")
	p1 := registerUser(t, srv.URL, "pgp1_"+short+"@example.com", "pgp1_"+short, "Player One", "StrongPass!123")
	p2 := registerUser(t, srv.URL, "pgp2_"+short+"@example.com", "pgp2_"+short, "Player Two", "StrongPass!123")
	p3 := registerUser(t, srv.URL, "pgp3_"+short+"@example.com", "pgp3_"+short, "Player Three", "StrongPass!123")
	p4 := registerUser(t, srv.URL, "pgp4_"+short+"@example.com", "pgp4_"+short, "Player Four", "StrongPass!123")
	userIDs = append(userIDs, owner.User.ID, staff.User.ID, p1.User.ID, p2.User.ID, p3.User.ID, p4.User.ID)

	grantPlatformAdmin(t, pool, owner.User.ID)

	// 2. Public Midtrans payment config endpoint.
	status, cfgBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/public/payments/config", "", nil)
	if status != http.StatusOK || !strings.Contains(string(cfgBody), `"midtrans_enabled":true`) {
		t.Fatalf("expected public payments config enabled, got %d: %s", status, cfgBody)
	}

	// 3. Create Org, Update Org, Add & Remove Member, Protect Last Owner.
	status, orgBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations", owner.SessionToken, map[string]any{
		"slug": "pg-org-" + short, "name": "PG Test Org", "description": "Initial",
	})
	if status != http.StatusCreated {
		t.Fatalf("create org failed %d: %s", status, orgBody)
	}
	var orgResp struct {
		Data struct {
			ID string `json:"id"`
		}
	}
	_ = json.Unmarshal(orgBody, &orgResp)
	orgID := orgResp.Data.ID
	orgIDs = append(orgIDs, orgID)

	status, updOrgBody := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID, owner.SessionToken, map[string]any{
		"name": "PG Test Org Updated", "description": "Updated desc", "status": "active",
	})
	if status != http.StatusOK || !strings.Contains(string(updOrgBody), "PG Test Org Updated") {
		t.Fatalf("update org failed %d: %s", status, updOrgBody)
	}

	status, addBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/members", owner.SessionToken, map[string]any{
		"identifier": "pgs_" + short, "role_code": "organizer", "reason": "Initial staffing",
	})
	if status != http.StatusCreated {
		t.Fatalf("add org member failed %d: %s", status, addBody)
	}

	// Removing last org_owner must return 409 Conflict.
	status, _ = doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/members/"+owner.User.ID, owner.SessionToken, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 when removing last org_owner, got %d", status)
	}

	// Removing regular org member succeeds.
	status, remBody := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/members/"+staff.User.ID+"?reason=Rotation", owner.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("remove org member failed %d: %s", status, remBody)
	}

	// 4. Create Draft Tournament -> Edit -> Delete empty draft tournament.
	status, draftBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments", owner.SessionToken, map[string]any{
		"slug": "pg-draft-" + short, "title": "Temp Draft", "competition_mode": "individual", "registration_type": "free", "max_participants": 16,
	})
	if status != http.StatusCreated {
		t.Fatalf("create draft tournament failed %d: %s", status, draftBody)
	}
	var draftResp struct {
		Data struct {
			ID string `json:"id"`
		}
	}
	_ = json.Unmarshal(draftBody, &draftResp)
	draftID := draftResp.Data.ID
	tournIDs = append(tournIDs, draftID)

	status, editBody := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+draftID, owner.SessionToken, map[string]any{
		"title": "Temp Draft Edited", "competition_mode": "individual", "draft_mode": "none", "format_type": "single_elimination", "registration_type": "free", "max_participants": 24,
	})
	if status != http.StatusOK || !strings.Contains(string(editBody), "Temp Draft Edited") {
		t.Fatalf("edit draft tournament failed %d: %s", status, editBody)
	}

	status, delBody := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+draftID, owner.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delete draft tournament failed %d: %s", status, delBody)
	}

	// 5. Create Paid Team Tournament & open registration.
	status, tBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments", owner.SessionToken, map[string]any{
		"slug": "pg-paid-" + short, "title": "Midtrans Championship", "competition_mode": "team", "team_size": 3,
		"draft_mode": "none", "format_type": "single_elimination", "registration_type": "paid",
		"entry_fee_amount": 75000, "entry_fee_currency": "IDR", "max_participants": 16,
	})
	if status != http.StatusCreated {
		t.Fatalf("create paid tournament failed %d: %s", status, tBody)
	}
	var tResp struct {
		Data struct {
			ID string `json:"id"`
		}
	}
	_ = json.Unmarshal(tBody, &tResp)
	tournID := tResp.Data.ID
	tournIDs = append(tournIDs, tournID)

	for _, nextStatus := range []string{"configured", "published", "registration_open"} {
		st, b := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/status", owner.SessionToken, map[string]any{
			"status": nextStatus, "reason": "advance",
		})
		if st != http.StatusOK {
			t.Fatalf("transition %s failed %d: %s", nextStatus, st, b)
		}
	}

	// 6. Grant & Revoke Tournament Staff Role + Create & Delete Announcement.
	status, roleBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/roles", owner.SessionToken, map[string]any{
		"identifier": "pgs_" + short, "role_code": "race_operator", "reason": "Match operator",
	})
	if status != http.StatusCreated {
		t.Fatalf("grant tournament role failed %d: %s", status, roleBody)
	}
	var roleResp struct {
		Data struct {
			ID string `json:"id"`
		}
	}
	_ = json.Unmarshal(roleBody, &roleResp)

	status, revBody := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/roles/"+roleResp.Data.ID, owner.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("revoke tournament role failed %d: %s", status, revBody)
	}

	status, annBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/announcements", owner.SessionToken, map[string]any{
		"title": "Welcome Trainers", "body": "Midtrans online checkout is live!", "severity": "info", "is_pinned": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("create announcement failed %d: %s", status, annBody)
	}
	var annResp struct {
		Data struct {
			ID string `json:"id"`
		}
	}
	_ = json.Unmarshal(annBody, &annResp)

	status, delAnnBody := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/announcements/"+annResp.Data.ID, owner.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delete announcement failed %d: %s", status, delAnnBody)
	}

	// 7. Register 4 Players:
	// - Player 1 & Player 4: confirmed so we can also test Race Edit/Delete & Tie Resolution!
	// - Player 2: Rejected by Organizer
	// - Player 3: Self-withdraws
	regPlayer := func(token, name, team string) (string, string) {
		st, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/tournaments/"+tournID+"/registrations", token, map[string]any{
			"entry_display_name": name, "uma_id": "111222333", "team_name": team,
		})
		if st != http.StatusCreated {
			t.Fatalf("register %s failed %d: %s", name, st, body)
		}
		var rr struct {
			Data struct {
				ID      string `json:"id"`
				Payment struct {
					ID string `json:"id"`
				} `json:"payment"`
			}
		}
		_ = json.Unmarshal(body, &rr)
		return rr.Data.ID, rr.Data.Payment.ID
	}

	reg1ID, pay1ID := regPlayer(p1.SessionToken, "Special Week", "Team Spica")
	reg2ID, _ := regPlayer(p2.SessionToken, "Silence Suzuka", "Team Spica")
	reg3ID, _ := regPlayer(p3.SessionToken, "Tokai Teio", "Team Rigil")
	reg4ID, pay4ID := regPlayer(p4.SessionToken, "Mejiro McQueen", "Team Spica")

	// Reject Player 2 registration.
	status, rejBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/registrations/"+reg2ID+"/reject", owner.SessionToken, map[string]any{
		"reason": "Incomplete team roster verification",
	})
	if status != http.StatusOK || !strings.Contains(string(rejBody), `"rejected"`) {
		t.Fatalf("reject registration failed %d: %s", status, rejBody)
	}

	// Player 3 self-withdraws.
	status, wdBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/registrations/"+reg3ID+"/withdraw", p3.SessionToken, map[string]any{
		"reason": "Schedule conflict",
	})
	if status != http.StatusOK || !strings.Contains(string(wdBody), `"withdrawn"`) {
		t.Fatalf("withdraw registration failed %d: %s", status, wdBody)
	}

	// 8. Player 1 Midtrans Snap Checkout.
	status, coBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/registrations/"+reg1ID+"/midtrans/checkout", p1.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("midtrans checkout failed %d: %s", status, coBody)
	}
	var coResp struct {
		Data struct {
			ProviderOrderID string `json:"provider_order_id"`
			SnapToken       string `json:"snap_token"`
		}
	}
	_ = json.Unmarshal(coBody, &coResp)
	if coResp.Data.SnapToken != "snap-token-integration-001" || !strings.HasPrefix(coResp.Data.ProviderOrderID, "UMA-") {
		t.Fatalf("unexpected checkout response: %s", coBody)
	}
	orderID := coResp.Data.ProviderOrderID

	// 9. Midtrans Webhook: MUST reject signature computed with ServerKey (401)!
	badSig := payment.ComputeSignatureKey(orderID, "200", "75000.00", testServerKey)
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/webhooks/midtrans", "", map[string]any{
		"order_id": orderID, "status_code": "200", "gross_amount": "75000.00",
		"signature_key": badSig, "transaction_id": "tx-1", "transaction_status": "settlement",
		"fraud_status": "accept", "payment_type": "gopay",
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 when webhook signed with server key instead of signature secret key, got %d", status)
	}

	// Valid webhook signed with MIDTRANS_SIGNATURE_SECRET_KEY -> 200 OK & approved!
	goodSig := payment.ComputeSignatureKey(orderID, "200", "75000.00", testSigSecretKey)
	whPayload := map[string]any{
		"order_id": orderID, "status_code": "200", "gross_amount": "75000.00",
		"signature_key": goodSig, "transaction_id": "tx-midtrans-001", "transaction_status": "settlement",
		"fraud_status": "accept", "payment_type": "gopay",
	}
	status, whBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/webhooks/midtrans", "", whPayload)
	if status != http.StatusOK {
		t.Fatalf("valid midtrans webhook failed %d: %s", status, whBody)
	}
	// Duplicate webhook is idempotently acknowledged with 200 OK.
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/webhooks/midtrans", "", whPayload)
	if status != http.StatusOK {
		t.Fatalf("duplicate webhook should return 200, got %d", status)
	}
	// Late 'expire' webhook MUST NOT downgrade approved payment!
	expireSig := payment.ComputeSignatureKey(orderID, "202", "75000.00", testSigSecretKey)
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/webhooks/midtrans", "", map[string]any{
		"order_id": orderID, "status_code": "202", "gross_amount": "75000.00",
		"signature_key": expireSig, "transaction_id": "tx-midtrans-001", "transaction_status": "expire", "payment_type": "gopay",
	})
	if status != http.StatusOK {
		t.Fatalf("late expire webhook failed %d", status)
	}

	var payStatusAfter string
	_ = pool.QueryRow(ctx, `SELECT status FROM payments WHERE id = $1`, pay1ID).Scan(&payStatusAfter)
	if payStatusAfter != "approved" {
		t.Fatalf("expected monotonic guard to keep payment approved after late expire, got %s", payStatusAfter)
	}

	// Server-side Core API sync endpoint works.
	status, syncBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/registrations/"+reg1ID+"/midtrans/sync", p1.SessionToken, nil)
	if status != http.StatusOK || !strings.Contains(string(syncBody), `"approved"`) {
		t.Fatalf("midtrans sync failed %d: %s", status, syncBody)
	}

	// Also approve Player 4 manually so we have 2 confirmed participants for bracket + race CRUD!
	_, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/registrations/"+reg4ID+"/payment-proof", p4.SessionToken, map[string]any{
		"proof_reference": "BCA-99887766", "proof_note": "Transfer verified",
	})
	_, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/payments/"+pay4ID+"/verify", owner.SessionToken, map[string]any{
		"decision": "approved", "reason": "Manual bank transfer matched",
	})

	// Confirm Player 1 & Player 4 registrations -> creates participants & team!
	status, confBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/registrations/"+reg1ID+"/confirm", owner.SessionToken, map[string]any{
		"reason": "Settled via Midtrans",
	})
	if status != http.StatusOK {
		t.Fatalf("confirm registration 1 failed %d: %s", status, confBody)
	}
	var confResp struct {
		Data struct {
			Participant struct {
				ID string `json:"id"`
			} `json:"participant"`
		}
	}
	_ = json.Unmarshal(confBody, &confResp)
	part1ID := confResp.Data.Participant.ID

	status, conf4Body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/registrations/"+reg4ID+"/confirm", owner.SessionToken, map[string]any{
		"reason": "Manual verified",
	})
	if status != http.StatusOK {
		t.Fatalf("confirm registration 4 failed %d: %s", status, conf4Body)
	}

	// Update Participant seed & inspect Teams + Update Team.
	status, partUpd := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/participants/"+part1ID, owner.SessionToken, map[string]any{
		"seed_number": 1, "reason": "Top seed",
	})
	if status != http.StatusOK || !strings.Contains(string(partUpd), `"seed_number":1`) {
		t.Fatalf("update participant seed failed %d: %s", status, partUpd)
	}

	status, teamsBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/teams", owner.SessionToken, nil)
	if status != http.StatusOK || !strings.Contains(string(teamsBody), "Team Spica") {
		t.Fatalf("list teams failed %d: %s", status, teamsBody)
	}
	var teamsResp struct {
		Data []struct {
			ID string `json:"id"`
		}
	}
	_ = json.Unmarshal(teamsBody, &teamsResp)
	if len(teamsResp.Data) == 0 {
		t.Fatalf("expected at least 1 team, got %s", teamsBody)
	}
	status, teamUpd := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/teams/"+teamsResp.Data[0].ID, owner.SessionToken, map[string]any{
		"name": "Team Spica Prime", "status": "locked",
	})
	if status != http.StatusOK || !strings.Contains(string(teamUpd), "Team Spica Prime") {
		t.Fatalf("update team failed %d: %s", status, teamUpd)
	}

	// 10. Generate Single Elimination (2 races) -> Edit Race 1 -> Delete Race 2!
	status, stgBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/stages/single-elimination", owner.SessionToken, map[string]any{
		"stage_name": "Finals", "races_per_match": 2,
	})
	if status != http.StatusCreated {
		t.Fatalf("generate stage failed %d: %s", status, stgBody)
	}
	status, snapBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/competition", owner.SessionToken, nil)
	var snapResp struct {
		Data competition.CompetitionSnapshot `json:"data"`
	}
	_ = json.Unmarshal(snapBody, &snapResp)
	if len(snapResp.Data.Matches) == 0 || len(snapResp.Data.Matches[0].Races) < 2 {
		t.Fatalf("expected match with 2 races, got %+v", snapResp.Data.Matches)
	}
	r1ID := snapResp.Data.Matches[0].Races[0].ID
	r2ID := snapResp.Data.Matches[0].Races[1].ID

	status, raceUpd := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/races/"+r1ID, owner.SessionToken, map[string]any{
		"title": "Arima Kinen Special", "track_name": "Nakayama", "distance_meters": 2500, "surface": "turf", "weather": "cloudy", "season": "winter",
	})
	if status != http.StatusOK || !strings.Contains(string(raceUpd), "Arima Kinen Special") {
		t.Fatalf("update race failed %d: %s", status, raceUpd)
	}

	status, raceDel := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/races/"+r2ID, owner.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delete extra unverified race failed %d: %s", status, raceDel)
	}

	// Seed a tied standing row and verify Manual Tie-Break Resolution!
	_, _ = pool.Exec(ctx,
		`INSERT INTO standings (tournament_id, standing_type, participant_id, display_name, rank, total_points, races_counted, first_places, is_unresolved_tie)
		 VALUES ($1, 'individual', $2, 'Special Week', 1, 10, 1, 1, TRUE)`,
		tournID, part1ID,
	)
	status, tieBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/standings/resolve-tie", owner.SessionToken, map[string]any{
		"participant_id": part1ID, "resolved_rank": 1, "reason": "Head-to-head tiebreaker won by Special Week",
	})
	if status != http.StatusOK || !strings.Contains(string(tieBody), `"is_unresolved_tie":false`) {
		t.Fatalf("resolve standings tie failed %d: %s", status, tieBody)
	}

	// 11. Finance Online Midtrans Refund + Bank Confirmed Webhook!
	status, refBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/payments/"+pay1ID+"/refund", owner.SessionToken, map[string]any{
		"amount": 75000, "reason": "Player requested refund before bracket lock",
	})
	if status != http.StatusOK || !strings.Contains(string(refBody), `"refunded"`) {
		t.Fatalf("finance midtrans refund failed %d: %s", status, refBody)
	}
	if lastRefundKey == "" {
		t.Fatalf("expected Midtrans refund_key to be sent to Core API")
	}

	// Bank-confirmed refund webhook updates payment_refunds.bank_confirmed_at!
	refSig := payment.ComputeSignatureKey(orderID, "200", "75000.00", testSigSecretKey)
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/webhooks/midtrans", "", map[string]any{
		"order_id": orderID, "status_code": "200", "gross_amount": "75000.00",
		"signature_key": refSig, "transaction_id": "tx-midtrans-001", "transaction_status": "refund",
		"payment_type": "gopay",
		"refunds": []map[string]any{
			{"refund_key": lastRefundKey, "refund_amount": "75000.00", "bank_confirmed_at": "2026-12-22 15:00:00"},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("refund confirmation webhook failed %d", status)
	}
	var refStatus string
	_ = pool.QueryRow(ctx, `SELECT status FROM payment_refunds WHERE refund_key = $1`, lastRefundKey).Scan(&refStatus)
	if refStatus != "confirmed" {
		t.Fatalf("expected payment_refunds status='confirmed' after bank_confirmed_at webhook, got %s", refStatus)
	}
}
