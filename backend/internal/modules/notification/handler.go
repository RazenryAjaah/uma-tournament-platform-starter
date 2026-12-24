package notification

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/realtime"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// DiscordAnnouncer is an optional non-blocking publisher for official announcements.
type DiscordAnnouncer interface {
	PublishAnnouncement(tournamentID, slug, title, body, severity string)
}

type Service struct {
	repo      *Repository
	hub       *realtime.Hub
	announcer DiscordAnnouncer
}

func NewService(repo *Repository, hub *realtime.Hub) *Service {
	return &Service{repo: repo, hub: hub}
}

func (s *Service) SetDiscordAnnouncer(a DiscordAnnouncer) {
	s.announcer = a
}

func (s *Service) ListMyNotifications(ctx context.Context, actor identity.Principal) ([]Notification, int, error) {
	return s.repo.ListForUser(ctx, actor.User.ID, 40)
}

func (s *Service) MarkRead(ctx context.Context, actor identity.Principal, notificationID string) error {
	if !uuidPattern.MatchString(notificationID) {
		return ErrNotFound
	}
	return s.repo.MarkRead(ctx, actor.User.ID, notificationID)
}

func (s *Service) MarkAllRead(ctx context.Context, actor identity.Principal) error {
	return s.repo.MarkAllRead(ctx, actor.User.ID)
}

func (s *Service) CreateAnnouncement(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, title, body, severity string,
	isPinned bool,
	requestID string,
	ip *netip.Addr,
) (Announcement, error) {
	if !uuidPattern.MatchString(orgID) || !uuidPattern.MatchString(tournamentID) {
		return Announcement{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return Announcement{}, ErrForbidden
	}

	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	severity = strings.ToLower(strings.TrimSpace(severity))
	if severity == "" {
		severity = "info"
	}

	var fields []httpserver.FieldError
	if len(title) < 2 || len(title) > 160 {
		fields = append(fields, httpserver.FieldError{Field: "title", Message: "title must be 2-160 characters"})
	}
	if len(body) < 2 || len(body) > 16000 {
		fields = append(fields, httpserver.FieldError{Field: "body", Message: "body must be 2-16000 characters"})
	}
	if severity != "info" && severity != "schedule" && severity != "urgent" && severity != "result" {
		fields = append(fields, httpserver.FieldError{Field: "severity", Message: "must be info, schedule, urgent, or result"})
	}
	if len(fields) > 0 {
		return Announcement{}, &ValidationError{Fields: fields}
	}

	ann, slug, err := s.repo.CreateAnnouncement(ctx, orgID, tournamentID, actor.User.ID, title, body, severity, isPinned, requestID, ip)
	if err != nil {
		return Announcement{}, err
	}
	if s.hub != nil {
		s.hub.Publish(slug, "announcement.created", tournamentID, ann.ID, map[string]any{
			"title":    ann.Title,
			"severity": ann.Severity,
		})
	}
	if s.announcer != nil {
		s.announcer.PublishAnnouncement(tournamentID, slug, ann.Title, ann.Body, ann.Severity)
	}
	return ann, nil
}

func (s *Service) ListPublicAnnouncements(ctx context.Context, slug string) ([]Announcement, error) {
	return s.repo.ListPublicAnnouncementsBySlug(ctx, slug)
}

func (s *Service) ListOrgAnnouncements(ctx context.Context, actor identity.Principal, orgID, tournamentID string) ([]Announcement, error) {
	if !uuidPattern.MatchString(orgID) || !uuidPattern.MatchString(tournamentID) {
		return nil, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermRaceManage) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermRaceVerifyResult) {
		return nil, ErrForbidden
	}
	return s.repo.ListOrgAnnouncements(ctx, orgID, tournamentID)
}

func (s *Service) DeleteAnnouncement(ctx context.Context, actor identity.Principal, orgID, tournamentID, announcementID, requestID string, ip *netip.Addr) error {
	if !uuidPattern.MatchString(orgID) || !uuidPattern.MatchString(tournamentID) || !uuidPattern.MatchString(announcementID) {
		return ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return ErrForbidden
	}
	slug, err := s.repo.DeleteAnnouncement(ctx, orgID, tournamentID, announcementID, actor.User.ID, requestID, ip)
	if err != nil {
		return err
	}
	if s.hub != nil && slug != "" {
		s.hub.Publish(slug, "announcement.deleted", tournamentID, announcementID, map[string]any{"deleted": true})
	}
	return nil
}

// Handler mounts persistent notification and official tournament announcement routes.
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

	// User inbox notifications
	mux.Handle("GET /api/v1/me/notifications", authMW(http.HandlerFunc(h.handleListMyNotifications)))
	mux.Handle("POST /api/v1/me/notifications/{notificationId}/read", authMW(http.HandlerFunc(h.handleMarkRead)))
	mux.Handle("POST /api/v1/me/notifications/read-all", authMW(http.HandlerFunc(h.handleMarkAllRead)))

	// Official tournament announcements (public + organizer)
	mux.HandleFunc("GET /api/v1/public/tournaments/{slug}/announcements", h.handleListPublicAnnouncements)
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/announcements", authMW(http.HandlerFunc(h.handleListOrgAnnouncements)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/announcements", authMW(http.HandlerFunc(h.handleCreateAnnouncement)))
	mux.Handle("DELETE /api/v1/organizations/{orgId}/tournaments/{tournamentId}/announcements/{announcementId}", authMW(http.HandlerFunc(h.handleDeleteAnnouncement)))
}

func (h *Handler) handleListMyNotifications(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	items, unread, err := h.service.ListMyNotifications(r.Context(), actor)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"unread_count":  unread,
		"notifications": items,
	})
}

func (h *Handler) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.MarkRead(r.Context(), actor, r.PathValue("notificationId")); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "read"})
}

func (h *Handler) handleMarkAllRead(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.MarkAllRead(r.Context(), actor); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "all_read"})
}

func (h *Handler) handleListPublicAnnouncements(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.ListPublicAnnouncements(r.Context(), r.PathValue("slug"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, list)
}

func (h *Handler) handleListOrgAnnouncements(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	list, err := h.service.ListOrgAnnouncements(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, list)
}

type createAnnouncementRequest struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Severity string `json:"severity"`
	IsPinned bool   `json:"is_pinned"`
}

func (h *Handler) handleCreateAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req createAnnouncementRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	ann, err := h.service.CreateAnnouncement(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.Title, req.Body, req.Severity, req.IsPinned,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, ann)
}

func (h *Handler) handleDeleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.DeleteAnnouncement(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("announcementId"),
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpserver.WriteValidationError(w, r, valErr.Fields)
	case errors.Is(err, ErrForbidden):
		httpserver.WriteError(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found", err.Error())
	default:
		h.logger.Error("notification operation failed", "error", err.Error(), "request_id", httpserver.RequestIDFromContext(r.Context()))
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
