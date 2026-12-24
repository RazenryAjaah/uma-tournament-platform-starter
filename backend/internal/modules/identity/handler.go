package identity

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Handler exposes HTTP endpoints for authentication and session inspection.
type Handler struct {
	service        *Service
	logger         *slog.Logger
	secureCookie   bool
	cookieSameSite http.SameSite
	cookieDomain   string
}

// NewHandler creates an identity HTTP Handler.
func NewHandler(service *Service, logger *slog.Logger, secureCookie bool) *Handler {
	return &Handler{
		service:        service,
		logger:         logger,
		secureCookie:   secureCookie,
		cookieSameSite: http.SameSiteLaxMode,
	}
}

// SetCookieOptions customizes SameSite and Domain attributes for session cookies (e.g. cross-site Dokploy domains).
func (h *Handler) SetCookieOptions(sameSite http.SameSite, domain string) {
	if sameSite != 0 {
		h.cookieSameSite = sameSite
	}
	h.cookieDomain = strings.TrimSpace(domain)
}

// ParseSameSite converts a config string ("lax", "none", "strict") into http.SameSite.
func ParseSameSite(raw string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "none":
		return http.SameSiteNoneMode
	case "strict":
		return http.SameSiteStrictMode
	default:
		return http.SameSiteLaxMode
	}
}

// RegisterRoutes mounts /api/v1/auth endpoints on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	authMW := RequireAuth(h.service)
	mux.HandleFunc("POST /api/v1/auth/register", h.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/login", h.handleLogin)
	mux.HandleFunc("GET /api/v1/auth/session", h.handleSession)
	mux.Handle("POST /api/v1/auth/logout", authMW(http.HandlerFunc(h.handleLogout)))
	mux.Handle("GET /api/v1/auth/me", authMW(http.HandlerFunc(h.handleMe)))
	mux.Handle("PATCH /api/v1/me/profile", authMW(http.HandlerFunc(h.handleUpdateProfile)))
}

type registerRequest struct {
	Email       string `json:"email"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	UmaID       string `json:"uma_id"`
	Password    string `json:"password"`
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}

	res, err := h.service.Register(r.Context(), RegisterInput{
		Email:       req.Email,
		Username:    req.Username,
		DisplayName: req.DisplayName,
		UmaID:       req.UmaID,
		Password:    req.Password,
		UserAgent:   r.UserAgent(),
		IPAddress:   clientIP(r),
		RequestID:   httpserver.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		h.writeAuthError(w, r, err)
		return
	}

	h.setSessionCookie(w, res.SessionToken, res.ExpiresAt)
	httpserver.WriteData(w, r, http.StatusCreated, res)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}

	res, err := h.service.Login(r.Context(), LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IPAddress: clientIP(r),
		RequestID: httpserver.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		h.writeAuthError(w, r, err)
		return
	}

	h.setSessionCookie(w, res.SessionToken, res.ExpiresAt)
	httpserver.WriteData(w, r, http.StatusOK, res)
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := ExtractSessionToken(r)
	if err := h.service.Logout(
		r.Context(),
		token,
		httpserver.RequestIDFromContext(r.Context()),
		clientIP(r),
	); err != nil {
		h.logger.Error("logout failed", "error", err.Error(), "request_id", httpserver.RequestIDFromContext(r.Context()))
		httpserver.WriteError(w, r, http.StatusInternalServerError, "internal_error", "failed to end session")
		return
	}

	h.clearSessionCookie(w)
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "logged_out"})
}

type updateProfileRequest struct {
	DisplayName string `json:"display_name"`
	UmaID       string `json:"uma_id"`
}

func (h *Handler) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateProfileRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	user, err := h.service.UpdateProfile(r.Context(), principal, req.DisplayName, req.UmaID)
	if err != nil {
		h.writeAuthError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, user)
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, principal)
}

// handleSession safely checks current session state without emitting noisy 401 responses
// on public or unauthenticated browser pages. Protected endpoints still enforce strict 401.
func (h *Handler) handleSession(w http.ResponseWriter, r *http.Request) {
	token := ExtractSessionToken(r)
	if token == "" {
		httpserver.WriteData(w, r, http.StatusOK, map[string]any{
			"authenticated": false,
			"principal":     nil,
		})
		return
	}

	principal, err := h.service.Authenticate(r.Context(), token)
	if err != nil {
		httpserver.WriteData(w, r, http.StatusOK, map[string]any{
			"authenticated": false,
			"principal":     nil,
		})
		return
	}

	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"authenticated": true,
		"principal":     principal,
	})
}

func (h *Handler) writeAuthError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpserver.WriteValidationError(w, r, valErr.Fields)
	case errors.Is(err, ErrEmailTaken):
		httpserver.WriteError(w, r, http.StatusConflict, "conflict", "email is already registered")
	case errors.Is(err, ErrUsernameTaken):
		httpserver.WriteError(w, r, http.StatusConflict, "conflict", "username is already taken")
	case errors.Is(err, ErrInvalidCredentials):
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "invalid email or password")
	case errors.Is(err, ErrAccountInactive):
		httpserver.WriteError(w, r, http.StatusForbidden, "forbidden", "account is inactive")
	default:
		h.logger.Error("auth operation failed",
			"error", err.Error(),
			"request_id", httpserver.RequestIDFromContext(r.Context()),
		)
		httpserver.WriteError(w, r, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	sameSite := h.cookieSameSite
	if sameSite == 0 {
		sameSite = http.SameSiteLaxMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Domain:   h.cookieDomain,
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   h.secureCookie || sameSite == http.SameSiteNoneMode,
		SameSite: sameSite,
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	sameSite := h.cookieSameSite
	if sameSite == 0 {
		sameSite = http.SameSiteLaxMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Domain:   h.cookieDomain,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie || sameSite == http.SameSiteNoneMode,
		SameSite: sameSite,
	})
}

func clientIP(r *http.Request) *netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return nil
	}
	return &addr
}
