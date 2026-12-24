package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/platform/config"
)

// Pinger abstracts dependency health checks (e.g., PostgreSQL and Redis).
type Pinger interface {
	Ping(ctx context.Context) error
}

// RouteRegistrar mounts module routes onto the shared HTTP ServeMux.
type RouteRegistrar func(mux *http.ServeMux)

// Dependencies bundles platform dependencies required by HTTP handlers.
type Dependencies struct {
	Logger     *slog.Logger
	DB         Pinger
	Redis      Pinger
	Registrars []RouteRegistrar
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

// NewHandler constructs the root HTTP handler with middleware and health/readiness endpoints.
func NewHandler(cfg config.Config, deps Dependencies) http.Handler {
	log := deps.Logger
	if log == nil {
		log = slog.Default()
	}

	mux := http.NewServeMux()
	healthHandler := func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"service": "uma-tournament-api",
			"env":     cfg.AppEnv,
		})
	}
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /healthz", healthHandler)

	readyHandler := func(w http.ResponseWriter, r *http.Request) {
		checks := map[string]string{}
		ready := true

		if deps.DB == nil {
			checks["postgres"] = "unconfigured"
			ready = false
		} else {
			pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			err := deps.DB.Ping(pingCtx)
			cancel()
			if err != nil {
				log.Warn("postgres readiness check failed",
					"error", err.Error(),
					"request_id", RequestIDFromContext(r.Context()),
				)
				checks["postgres"] = "unhealthy"
				ready = false
			} else {
				checks["postgres"] = "ok"
			}
		}

		if deps.Redis == nil {
			checks["redis"] = "disabled"
		} else {
			pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			err := deps.Redis.Ping(pingCtx)
			cancel()
			if err != nil {
				log.Warn("redis readiness check failed",
					"error", err.Error(),
					"request_id", RequestIDFromContext(r.Context()),
				)
				checks["redis"] = "unhealthy"
				ready = false
			} else {
				checks["redis"] = "ok"
			}
		}

		status := http.StatusOK
		overall := "ready"
		if !ready {
			status = http.StatusServiceUnavailable
			overall = "not_ready"
		}

		WriteJSON(w, status, map[string]any{
			"status":  overall,
			"service": "uma-tournament-api",
			"checks":  checks,
		})
	}
	mux.HandleFunc("GET /ready", readyHandler)
	mux.HandleFunc("GET /readyz", readyHandler)

	for _, register := range deps.Registrars {
		if register != nil {
			register(mux)
		}
	}

	var handler http.Handler = mux
	handler = CORS(cfg.CORSAllowedOrigins)(handler)
	handler = SecurityHeaders(handler)
	handler = Recover(log)(handler)
	handler = AccessLog(log)(handler)
	handler = RealIP(cfg.TrustProxyHeaders)(handler)
	handler = RequestID(handler)
	return handler
}

// NewServer constructs an http.Server with production-minded timeouts.
func NewServer(cfg config.Config, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}
}

// WriteJSON encodes value as UTF-8 JSON with the provided HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// WriteError writes a consistent JSON error envelope including the request ID.
func WriteError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	WriteJSON(w, status, errorEnvelope{
		Error: errorBody{
			Code:      code,
			Message:   message,
			RequestID: RequestIDFromContext(r.Context()),
		},
	})
}
