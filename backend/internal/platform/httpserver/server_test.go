package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/razenry/uma-tournament-platform/internal/platform/config"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error {
	return s.err
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func testConfig() config.Config {
	return config.Config{
		AppEnv:             "test",
		LogLevel:           "info",
		HTTPAddr:           ":8080",
		DatabaseURL:        "postgres://uma_app:secret@postgres:5432/uma_tournament",
		CORSAllowedOrigins: []string{"http://localhost:3000"},
	}
}

func TestHealthEndpointAndSecurityHeaders(t *testing.T) {
	h := NewHandler(testConfig(), Dependencies{Logger: testLogger()})
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("expected generated X-Request-ID header")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff header, got %q", rec.Header().Get("X-Content-Type-Options"))
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("expected DENY X-Frame-Options, got %q", rec.Header().Get("X-Frame-Options"))
	}

	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal health body: %v", err)
	}
	if body["status"] != "ok" || body["service"] != "uma-tournament-api" {
		t.Fatalf("unexpected health body: %#v", body)
	}
}

func TestReadyEndpointChecksDependencies(t *testing.T) {
	cases := []struct {
		name       string
		db         Pinger
		redis      Pinger
		wantStatus int
		wantState  string
	}{
		{
			name:       "db and redis ok",
			db:         stubPinger{},
			redis:      stubPinger{},
			wantStatus: http.StatusOK,
			wantState:  "ready",
		},
		{
			name:       "db ok redis disabled",
			db:         stubPinger{},
			redis:      nil,
			wantStatus: http.StatusOK,
			wantState:  "ready",
		},
		{
			name:       "db nil",
			db:         nil,
			redis:      stubPinger{},
			wantStatus: http.StatusServiceUnavailable,
			wantState:  "not_ready",
		},
		{
			name:       "db down",
			db:         stubPinger{err: errors.New("connection refused")},
			redis:      stubPinger{},
			wantStatus: http.StatusServiceUnavailable,
			wantState:  "not_ready",
		},
		{
			name:       "redis down",
			db:         stubPinger{},
			redis:      stubPinger{err: errors.New("auth failed")},
			wantStatus: http.StatusServiceUnavailable,
			wantState:  "not_ready",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHandler(testConfig(), Dependencies{
				Logger: testLogger(),
				DB:     tc.db,
				Redis:  tc.redis,
			})
			req := httptest.NewRequest(http.MethodGet, "/ready", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d (%s)", tc.wantStatus, rec.Code, rec.Body.String())
			}

			var body struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal body: %v", err)
			}
			if body.Status != tc.wantState {
				t.Fatalf("expected status %q, got %q", tc.wantState, body.Status)
			}
		})
	}
}

func TestCORSPolicy(t *testing.T) {
	h := NewHandler(testConfig(), Dependencies{Logger: testLogger()})

	t.Run("allowed preflight", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/health", nil)
		req.Header.Set("Origin", "http://localhost:3000")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
			t.Fatalf("expected allow-origin header, got %q", rec.Header().Get("Access-Control-Allow-Origin"))
		}
	})

	t.Run("disallowed preflight", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/health", nil)
		req.Header.Set("Origin", "https://evil.example")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("expected no allow-origin header, got %q", rec.Header().Get("Access-Control-Allow-Origin"))
		}
	})
}

func TestRecoverMiddlewareReturnsSafeJSONEnvelope(t *testing.T) {
	panicHandler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("unexpected failure")
	})

	h := RequestID(Recover(testLogger())(panicHandler))
	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set("X-Request-ID", "req-test-123")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}

	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal error envelope: %v", err)
	}
	if env.Error.Code != "internal_error" || env.Error.RequestID != "req-test-123" {
		t.Fatalf("unexpected error envelope: %#v", env)
	}
}

func TestRealIPMiddleware(t *testing.T) {
	captureAddr := func(trust bool, xff, xri string) string {
		var got string
		h := RealIP(trust)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.RemoteAddr
			w.WriteHeader(http.StatusOK)
		}))
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.RemoteAddr = "172.18.0.2:41234"
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		if xri != "" {
			req.Header.Set("X-Real-IP", xri)
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
		return got
	}

	if got := captureAddr(false, "203.0.113.10", ""); got != "172.18.0.2:41234" {
		t.Fatalf("expected untrusted proxy to ignore XFF, got %q", got)
	}
	if got := captureAddr(true, "203.0.113.10, 10.0.0.1", "198.51.100.5"); got != "203.0.113.10:0" {
		t.Fatalf("expected first XFF IP, got %q", got)
	}
	if got := captureAddr(true, "not-an-ip", "198.51.100.5"); got != "198.51.100.5:0" {
		t.Fatalf("expected fallback to X-Real-IP, got %q", got)
	}
}
