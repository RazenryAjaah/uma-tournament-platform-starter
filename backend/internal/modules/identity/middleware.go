package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// SessionCookieName is the HttpOnly cookie carrying the opaque session token for browser clients.
const SessionCookieName = "uma_session"

type principalContextKey struct{}

// PrincipalFromContext extracts the authenticated Principal stored by RequireAuth.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalContextKey{}).(Principal)
	return p, ok
}

// ExtractSessionToken reads an opaque session token from Authorization: Bearer or HttpOnly cookie.
func ExtractSessionToken(r *http.Request) string {
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		const prefix = "Bearer "
		if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) {
			return strings.TrimSpace(auth[len(prefix):])
		}
	}
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

// RequireAuth enforces server-side session authentication before invoking next.
func RequireAuth(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ExtractSessionToken(r)
			if token == "" {
				httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}

			principal, err := svc.Authenticate(r.Context(), token)
			if err != nil {
				if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrAccountInactive) {
					httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "invalid or expired session")
					return
				}
				httpserver.WriteError(w, r, http.StatusInternalServerError, "internal_error", "authentication lookup failed")
				return
			}

			ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
