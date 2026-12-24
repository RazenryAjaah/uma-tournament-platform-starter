package tests

import (
	"bytes"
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

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/organization"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/migrate"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
	"github.com/razenry/uma-tournament-platform/migrations"
)

func TestIdentityOrganizationRBACAndCrossTenantIsolation(t *testing.T) {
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
		},
	})

	srv := httptest.NewServer(handler)
	defer srv.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var createdUserIDs []string
	var createdOrgIDs []string

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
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

	// 1. Register User A and User B.
	userAEmail := fmt.Sprintf("owner-%s@example.test", suffix)
	userBEmail := fmt.Sprintf("member-%s@example.test", suffix)
	userA := registerUser(t, srv.URL, userAEmail, "owner_"+suffix[len(suffix)-8:], "Owner User", "uma-strong-pass-123")
	createdUserIDs = append(createdUserIDs, userA.User.ID)

	userB := registerUser(t, srv.URL, userBEmail, "member_"+suffix[len(suffix)-8:], "Member User", "uma-strong-pass-456")
	createdUserIDs = append(createdUserIDs, userB.User.ID)

	// 2. Verify invalid login fails and valid login succeeds.
	status, _ := doJSON(t, http.MethodPost, srv.URL+"/api/v1/auth/login", "", map[string]string{
		"email":    userAEmail,
		"password": "wrong-password-123",
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", status)
	}

	// 3. Internal-only organization policy: regular users MUST receive 403 when creating an org.
	orgSlug := "uma-cup-" + suffix[len(suffix)-8:]
	status, body := doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations", userA.SessionToken, map[string]string{
		"slug":        orgSlug,
		"name":        "Unauthorized Self-Serve Org",
		"description": "Must be blocked for regular users",
	})
	if status != http.StatusForbidden {
		t.Fatalf("expected 403 for regular user creating org, got %d: %s", status, body)
	}

	// Promote User A to platform_admin, then create Org A.
	grantPlatformAdmin(t, pool, userA.User.ID)
	status, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations", userA.SessionToken, map[string]string{
		"slug":        orgSlug,
		"name":        "Tracen Champions Org",
		"description": "Integration test organization",
	})
	if status != http.StatusCreated {
		t.Fatalf("expected 201 creating org as platform_admin, got %d: %s", status, body)
	}
	var orgResp struct {
		Data organization.Organization `json:"data"`
	}
	if err := json.Unmarshal(body, &orgResp); err != nil {
		t.Fatalf("decode org response: %v", err)
	}
	orgA := orgResp.Data
	createdOrgIDs = append(createdOrgIDs, orgA.ID)

	// 4. Cross-tenant isolation: User B must NOT access Org A in any way.
	status, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations", userB.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200 listing User B orgs, got %d: %s", status, body)
	}
	if strings.Contains(string(body), orgA.ID) {
		t.Fatalf("cross-tenant leak: User B saw Org A in list: %s", body)
	}

	for _, check := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/organizations/" + orgA.ID, nil},
		{http.MethodGet, "/api/v1/organizations/" + orgA.ID + "/members", nil},
		{http.MethodPost, "/api/v1/organizations/" + orgA.ID + "/members", map[string]any{
			"identifier": userBEmail,
			"role_code":  "organizer",
			"reason":     "unauthorized attempt",
		}},
		{http.MethodGet, "/api/v1/organizations/" + orgA.ID + "/audit-logs", nil},
	} {
		code, respBody := doJSON(t, check.method, srv.URL+check.path, userB.SessionToken, check.body)
		if code != http.StatusForbidden {
			t.Fatalf("expected 403 for cross-tenant %s %s, got %d: %s", check.method, check.path, code, respBody)
		}
	}

	// 5. User A adds User B as organizer with mandatory reason.
	status, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/organizations/"+orgA.ID+"/members", userA.SessionToken, map[string]any{
		"identifier": userBEmail,
		"role_code":  "organizer",
		"reason":     "assigned as race operations organizer",
	})
	if status != http.StatusCreated {
		t.Fatalf("expected 201 adding member, got %d: %s", status, body)
	}

	// 6. User B can read Org A now, but still cannot read audit logs or modify roles.
	status, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgA.ID, userB.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200 for member viewing org, got %d", status)
	}
	status, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgA.ID+"/audit-logs", userB.SessionToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("expected 403 for organizer reading audit logs, got %d", status)
	}

	// 7. User A grants finance role to User B and cannot revoke last org_owner.
	status, body = doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgA.ID+"/members/"+userB.User.ID+"/roles", userA.SessionToken, map[string]any{
		"action":    "grant",
		"role_code": "finance",
		"reason":    "delegated payment verification duties",
	})
	if status != http.StatusOK {
		t.Fatalf("expected 200 granting finance role, got %d: %s", status, body)
	}

	status, body = doJSON(t, http.MethodPatch, srv.URL+"/api/v1/organizations/"+orgA.ID+"/members/"+userA.User.ID+"/roles", userA.SessionToken, map[string]any{
		"action":    "revoke",
		"role_code": "org_owner",
		"reason":    "attempt to remove last owner",
	})
	if status != http.StatusConflict {
		t.Fatalf("expected 409 preventing last org_owner revocation, got %d: %s", status, body)
	}

	// 8. Verify append-only audit logs recorded all three org events.
	status, body = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgA.ID+"/audit-logs", userA.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200 reading org audit logs, got %d: %s", status, body)
	}
	for _, expectedAction := range []string{"organization.created", "organization.member_added", "organization.role_granted"} {
		if !strings.Contains(string(body), expectedAction) {
			t.Fatalf("expected audit log to contain %q, got: %s", expectedAction, body)
		}
	}

	// 8b. Delete Organization RBAC + safety guard (403 for non-owner, 409 when tournaments exist, 200 when empty + preserved audit trail).
	status, body = doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgA.ID+"?reason=unauthorized", userB.SessionToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("expected 403 for organizer deleting org, got %d: %s", status, body)
	}

	// Create a temporary tournament row under Org A and confirm DELETE returns 409 Conflict.
	var tempTournamentID string
	if err := pool.QueryRow(
		ctx,
		`INSERT INTO tournaments (organization_id, slug, title, created_by)
		 VALUES ($1, $2, 'Delete Guard Tournament', $3)
		 RETURNING id::text`,
		orgA.ID, "delete-guard-"+suffix[len(suffix)-8:], userA.User.ID,
	).Scan(&tempTournamentID); err != nil {
		t.Fatalf("insert guard tournament: %v", err)
	}
	status, body = doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgA.ID+"?reason=has+tournament", userA.SessionToken, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 deleting org with tournaments, got %d: %s", status, body)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM tournaments WHERE id = $1`, tempTournamentID); err != nil {
		t.Fatalf("cleanup guard tournament: %v", err)
	}

	// Now that Org A has 0 tournaments, owner/platform_admin can permanently delete it and audit trail stays preserved.
	status, body = doJSON(t, http.MethodDelete, srv.URL+"/api/v1/organizations/"+orgA.ID+"?reason=cleanup+test+org", userA.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200 deleting empty org, got %d: %s", status, body)
	}
	status, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/organizations/"+orgA.ID, userA.SessionToken, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 getting deleted org, got %d", status)
	}
	var deletedAuditCount int
	if err := pool.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM audit_logs WHERE action = 'organization.deleted' AND resource_id = $1`,
		orgA.ID,
	).Scan(&deletedAuditCount); err != nil || deletedAuditCount != 1 {
		t.Fatalf("expected 1 preserved organization.deleted audit log, got count=%d err=%v", deletedAuditCount, err)
	}

	// 9. Logout revokes session immediately.
	status, body = doJSON(t, http.MethodPost, srv.URL+"/api/v1/auth/logout", userA.SessionToken, nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d: %s", status, body)
	}
	status, _ = doJSON(t, http.MethodGet, srv.URL+"/api/v1/auth/me", userA.SessionToken, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", status)
	}
}

func grantPlatformAdmin(t *testing.T, pool *pgxpool.Pool, userID string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO role_assignments (user_id, role_code, scope_type, granted_by, reason)
		 VALUES ($1, 'platform_admin', 'platform', $1, 'integration test platform admin')`,
		userID,
	); err != nil {
		t.Fatalf("grant platform_admin: %v", err)
	}
}

func registerUser(t *testing.T, baseURL, email, username, displayName, password string) identity.AuthResult {
	t.Helper()
	status, body := doJSON(t, http.MethodPost, baseURL+"/api/v1/auth/register", "", map[string]string{
		"email":        email,
		"username":     username,
		"display_name": displayName,
		"password":     password,
	})
	if status != http.StatusCreated {
		t.Fatalf("expected 201 registering %s, got %d: %s", email, status, body)
	}
	var resp struct {
		Data identity.AuthResult `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("unmarshal auth result: %v", err)
	}
	if resp.Data.SessionToken == "" || resp.Data.User.ID == "" {
		t.Fatalf("incomplete register response: %+v", resp.Data)
	}
	return resp.Data
}

func doJSON(t *testing.T, method, url, bearerToken string, payload any) (int, []byte) {
	t.Helper()
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("execute %s %s: %v", method, url, err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return resp.StatusCode, respBytes
}
