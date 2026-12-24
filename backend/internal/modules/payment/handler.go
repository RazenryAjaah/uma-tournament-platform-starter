package payment

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Handler exposes Midtrans Snap checkout, webhook callback, status sync, and Finance refund endpoints.
type Handler struct {
	service *Service
	auth    *identity.Service
	logger  *slog.Logger
}

func NewHandler(service *Service, auth *identity.Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, auth: auth, logger: logger}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	authMW := identity.RequireAuth(h.auth)

	// Public gateway capability info (client key + snap.js URL only; NEVER exposes secrets).
	mux.HandleFunc("GET /api/v1/public/payments/config", h.handlePublicConfig)

	// Midtrans HTTP(S) notification webhook (authenticates via SHA512 signature_key!).
	mux.HandleFunc("POST /api/v1/webhooks/midtrans", h.handleMidtransWebhook)

	// Player Snap checkout & server-side status reconciliation.
	mux.Handle("POST /api/v1/registrations/{registrationId}/midtrans/checkout", authMW(http.HandlerFunc(h.handleCreateCheckout)))
	mux.Handle("POST /api/v1/registrations/{registrationId}/midtrans/sync", authMW(http.HandlerFunc(h.handleSyncStatus)))

	// Finance idempotent refund endpoint (online Midtrans or manual refund).
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/payments/{paymentId}/refund", authMW(http.HandlerFunc(h.handleRefund)))
}

func (h *Handler) handlePublicConfig(w http.ResponseWriter, r *http.Request) {
	httpserver.WriteData(w, r, http.StatusOK, h.service.PublicConfig())
}

func (h *Handler) handleCreateCheckout(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	res, err := h.service.CreateMidtransCheckout(
		r.Context(), actor, r.PathValue("registrationId"),
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, res)
}

func (h *Handler) handleSyncStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	res, err := h.service.SyncRegistrationPayment(
		r.Context(), actor, r.PathValue("registrationId"),
		httpserver.RequestIDFromContext(r.Context()),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, res)
}

func (h *Handler) handleMidtransWebhook(w http.ResponseWriter, r *http.Request) {
	// Webhook payloads from Midtrans may include extra provider fields; decode permissively (without DisallowUnknownFields).
	body, err := io.ReadAll(io.LimitReader(r.Body, 128<<10))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "unable to read webhook body")
		return
	}
	var payload MidtransWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid webhook JSON")
		return
	}
	if err := h.service.HandleWebhook(r.Context(), payload, httpserver.RequestIDFromContext(r.Context())); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "accepted"})
}

type refundRequest struct {
	Amount int64  `json:"amount"`
	Reason string `json:"reason"`
}

func (h *Handler) handleRefund(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req refundRequest
	if r.ContentLength > 0 {
		if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
			httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
			return
		}
	}
	res, err := h.service.RefundPayment(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("paymentId"),
		req.Amount, req.Reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, res)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidSignature):
		httpserver.WriteError(w, r, http.StatusUnauthorized, "invalid_signature", err.Error())
	case errors.Is(err, ErrForbidden):
		httpserver.WriteError(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrPaymentNotFound):
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrGatewayNotConfigured):
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "gateway_not_configured", err.Error())
	case errors.Is(err, ErrInvalidState), errors.Is(err, ErrRefundNotSupported), errors.Is(err, ErrRefundExceedsAmount):
		httpserver.WriteError(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		h.logger.Error("payment gateway error", "error", err.Error(), "request_id", httpserver.RequestIDFromContext(r.Context()))
		httpserver.WriteError(w, r, http.StatusBadGateway, "provider_error", err.Error())
	}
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
