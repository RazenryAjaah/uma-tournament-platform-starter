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

	"github.com/razenry/uma-tournament-platform/internal/modules/discordbot"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/notification"
	"github.com/razenry/uma-tournament-platform/internal/modules/organization"
	"github.com/razenry/uma-tournament-platform/internal/modules/tournament"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/migrate"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
	"github.com/razenry/uma-tournament-platform/internal/platform/realtime"
	"github.com/razenry/uma-tournament-platform/migrations"
)

func TestPlayerRecordsCRUDImportExportAndDiscordConfig(t *testing.T) {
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
	discordOAuthHandler := identity.NewDiscordOAuthHandler(identitySvc, config.DiscordConfig{OAuthEnabled: false}, false)
	botSvc := discordbot.NewService(pool, config.DiscordConfig{BotEnabled: false, PublicBaseURL: "http://localhost:3000"}, log)
	botHandler := discordbot.NewHandler(botSvc, identitySvc, log)
	orgSvc := organization.NewService(organization.NewRepository(pool))
	orgHandler := organization.NewHandler(orgSvc, identitySvc, log)
	tournSvc := tournament.NewService(tournament.NewRepository(pool))
	tournSvc.SetDiscordAnnouncer(botSvc)
	tournHandler := tournament.NewHandler(tournSvc, identitySvc, log)
	notifSvc := notification.NewService(notification.NewRepository(pool), hub)
	notifSvc.SetDiscordAnnouncer(botSvc)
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
			discordOAuthHandler.RegisterRoutes,
			botHandler.RegisterRoutes,
			orgHandler.RegisterRoutes,
			tournHandler.RegisterRoutes,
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
			_, _ = pool.Exec(cleanCtx, `DELETE FROM discord_dispatch_logs WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM notifications WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM tournament_announcements WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM participants WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM teams WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM payments WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM registrations WHERE tournament_id = ANY($1::uuid[])`, tournIDs)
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
			_, _ = pool.Exec(cleanCtx, `DELETE FROM user_sessions WHERE user_id = ANY($1::uuid[])`, userIDs)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, userIDs)
		}
		// Clean up auto-created imported placeholder users for this test run.
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE email LIKE $1`, "%imp_"+short+"%")
	})

	admin := registerUser(t, srv.URL, "dcadm_"+short+"@example.com", "dcadm_"+short, "OWI Admin", "StrongPass!123")
	userIDs = append(userIDs, admin.User.ID)
	grantPlatformAdmin(t, pool, admin.User.ID)

	// 1. Public Discord Bot Status & OAuth Config endpoints.
	status, stBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/public/discord/status", "", nil)
	if status != http.StatusOK || !strings.Contains(string(stBody), "/owi-tournaments") {
		t.Fatalf("discord status failed %d: %s", status, stBody)
	}
	status, oaBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/auth/discord/config", "", nil)
	if status != http.StatusOK || !strings.Contains(string(oaBody), `"enabled":false`) {
		t.Fatalf("discord oauth config failed %d: %s", status, oaBody)
	}

	// 2. Create Org & Free Tournament.
	status, orgBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations", admin.SessionToken, map[string]any{
		"slug": "owi-org-" + short, "name": "OWI Org", "description": "Registration Focus",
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

	status, tBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments", admin.SessionToken, map[string]any{
		"slug": "owi-reg-" + short, "title": "OWI Open Cup", "competition_mode": "individual",
		"draft_mode": "none", "registration_type": "free", "max_participants": 32,
	})
	if status != http.StatusCreated {
		t.Fatalf("create tournament failed %d: %s", status, tBody)
	}
	var tResp struct {
		Data struct {
			ID string `json:"id"`
		}
	}
	_ = json.Unmarshal(tBody, &tResp)
	tournID := tResp.Data.ID
	tournIDs = append(tournIDs, tournID)

	// 3. Configure Discord Announcement Channel & Verify Logs Endpoint.
	status, dcCfgBody := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/discord", admin.SessionToken, map[string]any{
		"discord_guild_id": "123456789012345678", "discord_channel_id": "987654321098765432",
		"discord_role_id": "111222333444555666", "discord_announce_enabled": true,
	})
	if status != http.StatusOK || !strings.Contains(string(dcCfgBody), "987654321098765432") {
		t.Fatalf("update discord config failed %d: %s", status, dcCfgBody)
	}
	status, logsBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/discord/logs", admin.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list discord logs failed %d: %s", status, logsBody)
	}

	// 4. Admin Manual Create Player Record -> Full Edit -> Safe Delete!
	status, addBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/players", admin.SessionToken, map[string]any{
		"email": "manual_imp_" + short + "@example.com", "entry_display_name": "Gold Ship",
		"uma_id": "555111222", "discord_id": "222333444555", "discord_username": "golshi",
		"admin_notes": "VIP invited", "seed_number": 1, "auto_confirm": true,
	})
	if status != http.StatusCreated || !strings.Contains(string(addBody), "Gold Ship") {
		t.Fatalf("admin create player failed %d: %s", status, addBody)
	}
	var regResp struct {
		Data tournament.Registration `json:"data"`
	}
	_ = json.Unmarshal(addBody, &regResp)
	userIDs = append(userIDs, regResp.Data.UserID)

	status, updBody := doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/registrations/"+regResp.Data.ID, admin.SessionToken, map[string]any{
		"entry_display_name": "Gold Ship EX", "uma_id": "555111999", "discord_id": "222333444555",
		"discord_username": "golshi_ex", "admin_notes": "Updated notes", "seed_number": 2, "reason": "Fix trainer ID",
	})
	if status != http.StatusOK || !strings.Contains(string(updBody), "Gold Ship EX") || !strings.Contains(string(updBody), "555111999") {
		t.Fatalf("admin update registration failed %d: %s", status, updBody)
	}

	status, delBody := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/registrations/"+regResp.Data.ID+"?reason=Duplicate+entry", admin.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("admin delete registration failed %d: %s", status, delBody)
	}

	// 5. Bulk CSV Import (with upsert + 1 invalid row) & Export CSV with Discord fields!
	csvData := fmt.Sprintf(
		"display_name,id_uma,email,discord_id,discord_username,seed_number,admin_notes\n"+
			"Oguri Cap,888111222,oguri_imp_%s@example.com,999000111,oguricap,1,Top Seed\n"+
			",000000000,bad_imp_%s@example.com,,,2,Missing name should error\n"+
			"Rice Shower,777222333,rice_imp_%s@example.com,999000222,riceshower,3,Ready\n",
		short, short, short,
	)
	status, impBody := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/players/import", admin.SessionToken, map[string]any{
		"csv_content": csvData, "mode": "upsert", "auto_confirm": true,
	})
	if status != http.StatusOK {
		t.Fatalf("bulk import failed %d: %s", status, impBody)
	}
	var impResp struct {
		Data tournament.PlayerImportReport `json:"data"`
	}
	_ = json.Unmarshal(impBody, &impResp)
	if impResp.Data.Created != 2 || len(impResp.Data.Errors) != 1 {
		t.Fatalf("expected 2 created and 1 row error, got %+v", impResp.Data)
	}

	// Re-importing same CSV in upsert mode updates existing rows cleanly!
	status, imp2Body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/players/import", admin.SessionToken, map[string]any{
		"csv_content": csvData, "mode": "upsert", "auto_confirm": true,
	})
	if status != http.StatusOK {
		t.Fatalf("bulk import upsert failed %d: %s", status, imp2Body)
	}
	var imp2Resp struct {
		Data tournament.PlayerImportReport `json:"data"`
	}
	_ = json.Unmarshal(imp2Body, &imp2Resp)
	if imp2Resp.Data.Updated != 2 {
		t.Fatalf("expected 2 updated on second upsert import, got %+v", imp2Resp.Data)
	}

	// Template download & Player Export CSV include discord_id + admin_notes!
	status, tmplBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/players/import-template", admin.SessionToken, nil)
	if status != http.StatusOK || !strings.Contains(string(tmplBody), "discord_id") {
		t.Fatalf("import template failed %d: %s", status, tmplBody)
	}
	status, expBody := doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"/players/export?format=csv", admin.SessionToken, nil)
	if status != http.StatusOK || !strings.Contains(string(expBody), "Oguri Cap") || !strings.Contains(string(expBody), "999000111") {
		t.Fatalf("export players CSV missing expected rows %d: %s", status, expBody)
	}

	// 6. Verify Force-Delete Tournament cleans all registrations/participants/data while preserving immutable audit history.
	status, _ = doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID, admin.SessionToken, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 deleting non-draft tournament without force=true, got %d", status)
	}
	status, delTournBody := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID+"?force=true&reason=Cleanup+finished+test+tournament", admin.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200 force-deleting tournament with players, got %d: %s", status, delTournBody)
	}
	status, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgID+"/tournaments/"+tournID, admin.SessionToken, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 getting deleted tournament, got %d", status)
	}
	var auditDeleted int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'tournament.deleted' AND resource_id = $1`, tournID).Scan(&auditDeleted); err != nil || auditDeleted != 1 {
		t.Fatalf("expected 1 preserved tournament.deleted audit row, got count=%d err=%v", auditDeleted, err)
	}
}
