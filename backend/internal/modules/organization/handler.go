package organization

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Handler exposes HTTP endpoints for organization management, memberships, RBAC, and audit logs.
type Handler struct {
	service *Service
	auth    *identity.Service
	logger  *slog.Logger
}

// NewHandler creates an organization HTTP Handler.
func NewHandler(service *Service, auth *identity.Service, logger *slog.Logger) *Handler {
	return &Handler{
		service: service,
		auth:    auth,
		logger:  logger,
	}
}

// RegisterRoutes mounts /api/v1/organizations endpoints behind RequireAuth middleware.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	authMW := identity.RequireAuth(h.auth)
	mux.Handle("POST /api/v1/organizations", authMW(http.HandlerFunc(h.handleCreate)))
	mux.Handle("GET /api/v1/organizations", authMW(http.HandlerFunc(h.handleList)))
	mux.Handle("GET /api/v1/organizations/{orgId}", authMW(http.HandlerFunc(h.handleGet)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}", authMW(http.HandlerFunc(h.handleUpdate)))
	mux.Handle("DELETE /api/v1/organizations/{orgId}", authMW(http.HandlerFunc(h.handleDelete)))
	mux.Handle("GET /api/v1/organizations/{orgId}/members", authMW(http.HandlerFunc(h.handleListMembers)))
	mux.Handle("POST /api/v1/organizations/{orgId}/members", authMW(http.HandlerFunc(h.handleAddMember)))
	mux.Handle("DELETE /api/v1/organizations/{orgId}/members/{userId}", authMW(http.HandlerFunc(h.handleRemoveMember)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/members/{userId}/roles", authMW(http.HandlerFunc(h.handleUpdateRole)))
	mux.Handle("GET /api/v1/organizations/{orgId}/audit-logs", authMW(http.HandlerFunc(h.handleListAuditLogs)))
}

type createOrgRequest struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *Handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var req createOrgRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}

	org, err := h.service.Create(r.Context(), actor, CreateInput{
		Slug:        req.Slug,
		Name:        req.Name,
		Description: req.Description,
		RequestID:   httpserver.RequestIDFromContext(r.Context()),
		IPAddress:   clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	httpserver.WriteData(w, r, http.StatusCreated, org)
}

func (h *Handler) handleList(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	params, err := httpserver.ParsePagination(r)
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	orgs, total, err := h.service.List(r.Context(), actor, params)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteList(w, r, http.StatusOK, orgs, params, total)
}

func (h *Handler) handleGet(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	org, err := h.service.Get(r.Context(), actor, r.PathValue("orgId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, org)
}

type updateOrgRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

func (h *Handler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateOrgRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	org, err := h.service.Update(r.Context(), actor, r.PathValue("orgId"), UpdateInput{
		Name:        req.Name,
		Description: req.Description,
		Status:      req.Status,
		RequestID:   httpserver.RequestIDFromContext(r.Context()),
		IPAddress:   clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, org)
}

func (h *Handler) handleDelete(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.Delete(
		r.Context(), actor, r.PathValue("orgId"), r.URL.Query().Get("reason"),
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) handleRemoveMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	reason := r.URL.Query().Get("reason")
	if reason == "" {
		reason = "Removed from organization"
	}
	if err := h.service.RemoveMember(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("userId"),
		reason, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "removed"})
}

func (h *Handler) handleListMembers(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	members, err := h.service.ListMembers(r.Context(), actor, r.PathValue("orgId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, members)
}

type addMemberRequest struct {
	Identifier string            `json:"identifier"`
	RoleCode   identity.RoleCode `json:"role_code"`
	Reason     string            `json:"reason"`
}

func (h *Handler) handleAddMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var req addMemberRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}

	member, err := h.service.AddMember(r.Context(), actor, r.PathValue("orgId"), AddMemberInput{
		Identifier: req.Identifier,
		RoleCode:   req.RoleCode,
		Reason:     req.Reason,
		RequestID:  httpserver.RequestIDFromContext(r.Context()),
		IPAddress:  clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, member)
}

type updateRoleRequest struct {
	Action   string            `json:"action"`
	RoleCode identity.RoleCode `json:"role_code"`
	Reason   string            `json:"reason"`
}

func (h *Handler) handleUpdateRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var req updateRoleRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}

	err := h.service.UpdateMemberRole(
		r.Context(),
		actor,
		r.PathValue("orgId"),
		r.PathValue("userId"),
		UpdateRoleInput{
			Action:    req.Action,
			RoleCode:  req.RoleCode,
			Reason:    req.Reason,
			RequestID: httpserver.RequestIDFromContext(r.Context()),
			IPAddress: clientIP(r),
		},
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "updated"})
}

func (h *Handler) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	params, err := httpserver.ParsePagination(r)
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	records, total, err := h.service.ListAuditLogs(r.Context(), actor, r.PathValue("orgId"), params)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteList(w, r, http.StatusOK, records, params, total)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpserver.WriteValidationError(w, r, valErr.Fields)
	case errors.Is(err, ErrForbidden):
		httpserver.WriteError(w, r, http.StatusForbidden, "forbidden", "insufficient permissions for this organization")
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrUserNotFound), errors.Is(err, ErrNotMember), errors.Is(err, ErrRoleNotAssigned):
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrSlugTaken), errors.Is(err, ErrAlreadyMember), errors.Is(err, ErrRoleAlreadyGranted), errors.Is(err, ErrLastOwnerCannotBeRevoked), errors.Is(err, ErrOrgHasTournaments):
		httpserver.WriteError(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		h.logger.Error("organization operation failed",
			"error", err.Error(),
			"request_id", httpserver.RequestIDFromContext(r.Context()),
		)
		httpserver.WriteError(w, r, http.StatusInternalServerError, "internal_error", "internal server error")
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
