package discordbot

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Handler exposes Discord bot status, dispatch logs, and test announcement routes.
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

	mux.HandleFunc("GET /api/v1/public/discord/status", h.handleStatus)
	mux.Handle("PATCH /api/v1/platform/discord-invite", authMW(http.HandlerFunc(h.handleUpdateServerInvite)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/discord/logs", authMW(http.HandlerFunc(h.handleListLogs)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/discord/test", authMW(http.HandlerFunc(h.handleTestAnnounce)))
}

func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	httpserver.WriteData(w, r, http.StatusOK, h.service.StatusWithContext(r.Context()))
}

type updateDiscordInviteRequest struct {
	ServerInviteURL string `json:"server_invite_url"`
	ServerName      string `json:"server_name"`
}

func (h *Handler) handleUpdateServerInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateDiscordInviteRequest
	if err := httpserver.DecodeJSON(w, r, &req, 4<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	res, err := h.service.UpdateServerInvite(r.Context(), actor, req.ServerInviteURL, req.ServerName)
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			h.writeError(w, r, err)
			return
		}
		httpserver.WriteError(w, r, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, res)
}

func (h *Handler) handleListLogs(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	logs, err := h.service.ListDispatchLogs(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, logs)
}

func (h *Handler) handleTestAnnounce(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	msgID, err := h.service.SendTestAnnouncement(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{
		"status":     "sent",
		"message_id": msgID,
	})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpserver.WriteError(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrBotDisabled), errors.Is(err, ErrNoChannelBind):
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "discord_unavailable", err.Error())
	default:
		h.logger.Error("discord bot operation failed", "error", err.Error(), "request_id", httpserver.RequestIDFromContext(r.Context()))
		httpserver.WriteError(w, r, http.StatusBadGateway, "discord_error", err.Error())
	}
}
