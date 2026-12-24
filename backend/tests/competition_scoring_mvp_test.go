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
	"github.com/razenry/uma-tournament-platform/internal/modules/tournament"
	"github.com/razenry/uma-tournament-platform/internal/modules/umapyoi"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/migrate"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
	"github.com/razenry/uma-tournament-platform/internal/platform/realtime"
	"github.com/razenry/uma-tournament-platform/migrations"
)

func TestCompetitionDraftMultiRaceVerificationScoringAndCorrection(t *testing.T) {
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
	hub := realtime.NewHub(log, []string{"http://localhost:3000"})
	identitySvc := identity.NewService(identity.NewRepository(pool))
	identityHandler := identity.NewHandler(identitySvc, log, false)
	orgSvc := organization.NewService(organization.NewRepository(pool))
	orgHandler := organization.NewHandler(orgSvc, identitySvc, log)
	tournSvc := tournament.NewService(tournament.NewRepository(pool))
	tournHandler := tournament.NewHandler(tournSvc, identitySvc, log)
	umaClient := umapyoi.NewClient("http://127.0.0.1:1/offline-test-fallback")
	compSvc := competition.NewService(competition.NewRepository(pool), hub, umaClient)
	compHandler := competition.NewHandler(compSvc, identitySvc, hub, log)
	notifSvc := notification.NewService(notification.NewRepository(pool), hub)
	notifHandler := notification.NewHandler(notifSvc, identitySvc, log)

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
			_, _ = pool.Exec(cleanCtx, `DELETE FROM standings WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM score_entries WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM scoring_rule_versions WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM scoring_configs WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM race_results WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM races WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM matches WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM stages WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM draft_picks WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM draft_sessions WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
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
			_, _ = pool.Exec(cleanCtx, `DELETE FROM role_assignments WHERE user_id = ANY($1::uuid[])`, userIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM audit_logs WHERE actor_user_id = ANY($1::uuid[])`, userIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM user_sessions WHERE user_id = ANY($1::uuid[])`, userIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, userIDs)
		}
	})

	// 1. Create Owner, Race Operator, Result Verifier, and 3 Players.
	owner := registerUser(t, srv.URL, "mowner-"+short+"@example.test", "mown_"+short, "Cup Owner", "uma-strong-pass-123")
	raceOp := registerUser(t, srv.URL, "mop-"+short+"@example.test", "mop_"+short, "Race Op", "uma-strong-pass-123")
	verifier := registerUser(t, srv.URL, "mver-"+short+"@example.test", "mver_"+short, "Result Verifier", "uma-strong-pass-123")
	p1 := registerUser(t, srv.URL, "mp1-"+short+"@example.test", "mp1_"+short, "Special Week", "uma-strong-pass-123")
	p2 := registerUser(t, srv.URL, "mp2-"+short+"@example.test", "mp2_"+short, "Silence Suzuka", "uma-strong-pass-123")
	p3 := registerUser(t, srv.URL, "mp3-"+short+"@example.test", "mp3_"+short, "Tokai Teio", "uma-strong-pass-123")
	userIDs = append(userIDs, owner.User.ID, raceOp.User.ID, verifier.User.ID, p1.User.ID, p2.User.ID, p3.User.ID)

	// 2. Create Org (as internal platform_admin) & Free Tournament with Organizer Draft.
	grantPlatformAdmin(t, pool, owner.User.ID)
	code, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations", owner.SessionToken, map[string]string{
		"slug": "mvp-org-" + short, "name": "MVP Cup Org", "description": "MVP test",
	})
	if code != http.StatusCreated {
		t.Fatalf("create org failed %d: %s", code, body)
	}
	var orgResp struct {
		Data organization.Organization `json:"data"`
	}
	_ = json.Unmarshal(body, &orgResp)
	orgID := orgResp.Data.ID
	orgIDs = append(orgIDs, orgID)

	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments", owner.SessionToken, map[string]any{
		"slug":              "mvp-cup-" + short,
		"title":             "MVP Grand Prix",
		"competition_mode":  "individual",
		"draft_mode":        "organizer_draft",
		"format_type":       "single_elimination",
		"registration_type": "free",
		"max_participants":  8,
	})
	if code != http.StatusCreated {
		t.Fatalf("create tournament failed %d: %s", code, body)
	}
	var tResp struct {
		Data tournament.Tournament `json:"data"`
	}
	_ = json.Unmarshal(body, &tResp)
	tourn := tResp.Data
	tournIDs = append(tournIDs, tourn.ID)

	// Assign distinct tournament-scoped roles: race_operator & result_verifier.
	for _, grant := range []struct {
		email string
		role  string
	}{
		{raceOp.User.Email, "race_operator"},
		{verifier.User.Email, "result_verifier"},
	} {
		code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/roles", owner.SessionToken, map[string]string{
			"identifier": grant.email, "role_code": grant.role, "reason": "mvp test role grant",
		})
		if code != http.StatusCreated {
			t.Fatalf("grant %s failed %d: %s", grant.role, code, body)
		}
	}

	// Open registration & register 3 players (all auto-confirmed since free).
	for _, next := range []string{"configured", "published", "registration_open"} {
		code, _ = doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/status", owner.SessionToken, map[string]string{
			"status": next, "reason": "open",
		})
		if code != http.StatusOK {
			t.Fatalf("transition %s failed %d", next, code)
		}
	}

	var partIDs []string
	for _, pl := range []identity.AuthResult{p1, p2, p3} {
		code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/tournaments/"+tourn.ID+"/registrations", pl.SessionToken, map[string]string{
			"entry_display_name": pl.User.DisplayName,
		})
		if code != http.StatusCreated {
			t.Fatalf("register player failed %d: %s", code, body)
		}
		var rr struct {
			Data tournament.Registration `json:"data"`
		}
		_ = json.Unmarshal(body, &rr)
		partIDs = append(partIDs, rr.Data.Participant.ID)
	}

	// 3. Start UmaDrafter Draft with 45s timer, verify pause/resume/auto-pick, duplicate ban rejection, and turn notifications!
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/draft/start", owner.SessionToken, map[string]any{
		"format_style":         "umadrafter",
		"pre_bans_per_player":  1,
		"picks_per_player":     1,
		"post_bans_per_player": 0,
		"turn_seconds":         45,
	})
	if code != http.StatusOK {
		t.Fatalf("start draft failed %d: %s", code, body)
	}
	if !strings.Contains(string(body), `"turn_deadline_at"`) {
		t.Fatalf("expected turn_deadline_at on started draft session: %s", body)
	}

	// Pause & Resume timer cleanly.
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/draft/pause", owner.SessionToken, nil)
	if code != http.StatusOK || !strings.Contains(string(body), `"paused"`) {
		t.Fatalf("pause draft failed %d: %s", code, body)
	}
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/draft/resume", owner.SessionToken, nil)
	if code != http.StatusOK || !strings.Contains(string(body), `"in_progress"`) {
		t.Fatalf("resume draft failed %d: %s", code, body)
	}

	// Pre-ban Oguri Cap (fallback umapyoi_chara_id 5006).
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/draft/picks", owner.SessionToken, map[string]any{
		"participant_id":   partIDs[0],
		"action_type":      "pre_ban",
		"umapyoi_chara_id": 5006,
		"notes":            "Pre-ban #1",
	})
	if code != http.StatusCreated {
		t.Fatalf("draft pre-ban failed %d: %s", code, body)
	}
	// Duplicate pre-ban of Oguri Cap must be blocked with 409 Conflict!
	code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/draft/picks", owner.SessionToken, map[string]any{
		"participant_id":   partIDs[1],
		"action_type":      "pre_ban",
		"umapyoi_chara_id": 5006,
	})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 blocking duplicate banned Umamusume, got %d", code)
	}
	// Auto-pick advances turn smoothly when timer expires!
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/draft/auto-pick", owner.SessionToken, nil)
	if code != http.StatusCreated {
		t.Fatalf("auto-pick failed %d: %s", code, body)
	}

	// Official announcement + persistent player notifications!
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/announcements", owner.SessionToken, map[string]any{
		"title":     "Lobby Opens in 15 Minutes",
		"body":      "Prepare your drafted Umamusume for Semifinal 1.",
		"severity":  "schedule",
		"is_pinned": true,
	})
	if code != http.StatusCreated {
		t.Fatalf("create announcement failed %d: %s", code, body)
	}
	code, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/me/notifications", p2.SessionToken, nil)
	if code != http.StatusOK || !strings.Contains(string(body), "Lobby Opens in 15 Minutes") {
		t.Fatalf("expected player 2 to receive persistent announcement/draft notifications, got %d: %s", code, body)
	}

	// 4. Generate Single Elimination bracket with 2 races per match (tests 1 Match : 1..N Race!).
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/stages/single-elimination", owner.SessionToken, map[string]any{
		"stage_name": "Main Bracket", "races_per_match": 2,
	})
	if code != http.StatusCreated {
		t.Fatalf("generate bracket failed %d: %s", code, body)
	}

	// Fetch competition snapshot to get Semifinal 1 (with 2 participants & 2 races).
	code, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/competition", owner.SessionToken, nil)
	if code != http.StatusOK {
		t.Fatalf("get competition failed %d: %s", code, body)
	}
	var snapResp struct {
		Data competition.CompetitionSnapshot `json:"data"`
	}
	_ = json.Unmarshal(body, &snapResp)
	var semi1 *competition.Match
	for i := range snapResp.Data.Matches {
		m := &snapResp.Data.Matches[i]
		if m.RoundNumber == 1 && len(m.Participants) == 2 {
			semi1 = m
			break
		}
	}
	if semi1 == nil || len(semi1.Races) != 2 {
		t.Fatalf("expected round 1 match with 2 participants and 2 races, got %+v", snapResp.Data.Matches)
	}

	// 5. Race Operator submits Race 1 result; Result Verifier cannot submit (403).
	race1Payload := map[string]any{
		"evidence_url": "https://cdn.example/race1-proof.png",
		"entries": []map[string]any{
			{"participant_id": semi1.Participants[0].ParticipantID, "placement": 1, "bonus_points": 2},
			{"participant_id": semi1.Participants[1].ParticipantID, "placement": 2},
		},
	}
	code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/races/"+semi1.Races[0].ID+"/results", verifier.SessionToken, race1Payload)
	if code != http.StatusForbidden {
		t.Fatalf("result_verifier must NOT submit results, got %d", code)
	}

	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/races/"+semi1.Races[0].ID+"/results", raceOp.SessionToken, race1Payload)
	if code != http.StatusCreated {
		t.Fatalf("race operator submit failed %d: %s", code, body)
	}
	var res1Resp struct {
		Data competition.RaceResult `json:"data"`
	}
	_ = json.Unmarshal(body, &res1Resp)
	res1 := res1Resp.Data

	// Unverified result MUST NOT affect public standings!
	code, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/public/tournaments/"+tourn.Slug+"/competition", "", nil)
	if code != http.StatusOK {
		t.Fatalf("public competition failed %d", code)
	}
	var pubSnap struct {
		Data competition.CompetitionSnapshot `json:"data"`
	}
	_ = json.Unmarshal(body, &pubSnap)
	if len(pubSnap.Data.IndividualStandings) != 0 {
		t.Fatalf("unverified race result leaked into official standings: %+v", pubSnap.Data.IndividualStandings)
	}

	// 6. Separation of Duties: Race Operator CANNOT verify (403).
	code, _ = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/results/"+res1.ID+"/verify", raceOp.SessionToken, map[string]string{
		"decision": "approved", "reason": "self approve attempt",
	})
	if code != http.StatusForbidden {
		t.Fatalf("race_operator must NOT verify result, got %d", code)
	}

	// Result Verifier approves Race 1 -> Standings update, Match still in_progress (Race 2 pending!).
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/results/"+res1.ID+"/verify", verifier.SessionToken, map[string]string{
		"decision": "approved", "reason": "screenshot verified",
	})
	if code != http.StatusOK {
		t.Fatalf("verifier approve race 1 failed %d: %s", code, body)
	}

	code, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/public/tournaments/"+tourn.Slug+"/competition", "", nil)
	_ = json.Unmarshal(body, &pubSnap)
	if len(pubSnap.Data.IndividualStandings) != 2 || pubSnap.Data.IndividualStandings[0].TotalPoints != 12 {
		t.Fatalf("expected 2 standings rows with 12 pts leader (10+2 bonus), got %+v", pubSnap.Data.IndividualStandings)
	}
	for _, m := range pubSnap.Data.Matches {
		if m.ID == semi1.ID && m.Status == "completed" {
			t.Fatal("match MUST NOT complete while Race 2 is still unverified")
		}
	}

	// 7. Submit & verify Race 2 -> Match completes and advances winner into Grand Final!
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/races/"+semi1.Races[1].ID+"/results", raceOp.SessionToken, map[string]any{
		"evidence_url": "https://cdn.example/race2-proof.png",
		"entries": []map[string]any{
			{"participant_id": semi1.Participants[0].ParticipantID, "placement": 1},
			{"participant_id": semi1.Participants[1].ParticipantID, "placement": 2},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("submit race 2 failed %d: %s", code, body)
	}
	var res2Resp struct {
		Data competition.RaceResult `json:"data"`
	}
	_ = json.Unmarshal(body, &res2Resp)
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/results/"+res2Resp.Data.ID+"/verify", verifier.SessionToken, map[string]string{
		"decision": "approved", "reason": "race 2 verified",
	})
	if code != http.StatusOK {
		t.Fatalf("verify race 2 failed %d: %s", code, body)
	}

	code, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/public/tournaments/"+tourn.Slug+"/competition", "", nil)
	_ = json.Unmarshal(body, &pubSnap)
	var semiCompleted, finalReady bool
	for _, m := range pubSnap.Data.Matches {
		if m.ID == semi1.ID && m.Status == "completed" && m.WinnerParticipantID != nil && *m.WinnerParticipantID == semi1.Participants[0].ParticipantID {
			semiCompleted = true
		}
		if m.RoundNumber == 2 && len(m.Participants) == 2 {
			finalReady = true
		}
	}
	if !semiCompleted || !finalReady {
		t.Fatalf("expected semi1 completed and winner advanced into Grand Final, matches: %+v", pubSnap.Data.Matches)
	}

	// 8. Versioned Result Correction on Race 1 -> version 2 created, old superseded, advancement warning raised!
	code, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tourn.ID+"/results/"+res1.ID+"/correct", verifier.SessionToken, map[string]any{
		"correction_reason": "photo finish review swapped 1st and 2nd place",
		"evidence_url":      "https://cdn.example/photo-finish.png",
		"entries": []map[string]any{
			{"participant_id": semi1.Participants[1].ParticipantID, "placement": 1},
			{"participant_id": semi1.Participants[0].ParticipantID, "placement": 2},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("correct verified result failed %d: %s", code, body)
	}
	var corrResp struct {
		Data competition.CorrectionOutcome `json:"data"`
	}
	_ = json.Unmarshal(body, &corrResp)
	if corrResp.Data.Result.Version != 2 || !corrResp.Data.AdvancementImpactWarning {
		t.Fatalf("expected version=2 and advancement_impact_warning=true, got %+v", corrResp.Data)
	}
}
