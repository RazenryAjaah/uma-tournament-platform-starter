package tournament

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Handler exposes public, player, organizer, tournament admin, and finance HTTP routes.
type Handler struct {
	service *Service
	auth    *identity.Service
	logger  *slog.Logger
}

// NewHandler creates a tournament HTTP Handler.
func NewHandler(service *Service, auth *identity.Service, logger *slog.Logger) *Handler {
	return &Handler{
		service: service,
		auth:    auth,
		logger:  logger,
	}
}

// RegisterRoutes mounts public and protected tournament, registration, and finance endpoints.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	authMW := identity.RequireAuth(h.auth)

	// Public discovery routes (strictly public-safe fields per DATA_ACCESS_POLICY.md).
	mux.HandleFunc("GET /api/v1/public/tournaments", h.handleListPublic)
	mux.HandleFunc("GET /api/v1/public/tournaments/{slug}", h.handleGetPublicBySlug)

	// Player self-service routes.
	mux.Handle("POST /api/v1/tournaments/{tournamentId}/registrations", authMW(http.HandlerFunc(h.handleRegisterPlayer)))
	mux.Handle("GET /api/v1/tournaments/{tournamentId}/access", authMW(http.HandlerFunc(h.handleResolveMyAccess)))
	mux.HandleFunc("GET /api/v1/tournaments/{tournamentId}/teams", h.handleListTournamentTeamsPublicOrAuth)
	mux.Handle("POST /api/v1/tournaments/{tournamentId}/teams", authMW(http.HandlerFunc(h.handleCreateCaptainTeam)))
	mux.Handle("POST /api/v1/tournaments/{tournamentId}/teams/join", authMW(http.HandlerFunc(h.handleJoinTeamByInviteCode)))
	mux.Handle("POST /api/v1/tournaments/{tournamentId}/teams/{teamId}/invite", authMW(http.HandlerFunc(h.handleInviteUserToTeam)))
	mux.Handle("DELETE /api/v1/tournaments/{tournamentId}/teams/{teamId}/members/{memberUserId}", authMW(http.HandlerFunc(h.handleRemoveTeamMember)))
	mux.Handle("GET /api/v1/me/team-invitations", authMW(http.HandlerFunc(h.handleListMyTeamInvitations)))
	mux.Handle("POST /api/v1/team-invitations/{invitationId}/respond", authMW(http.HandlerFunc(h.handleRespondTeamInvitation)))
	mux.Handle("GET /api/v1/me/registrations", authMW(http.HandlerFunc(h.handleListMyRegistrations)))
	mux.Handle("POST /api/v1/registrations/{registrationId}/payment-proof", authMW(http.HandlerFunc(h.handleSubmitPaymentProof)))
	mux.Handle("POST /api/v1/registrations/{registrationId}/withdraw", authMW(http.HandlerFunc(h.handleWithdrawRegistration)))

	// Scoped Organization & Tournament operations routes.
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments", authMW(http.HandlerFunc(h.handleCreate)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments", authMW(http.HandlerFunc(h.handleListByOrg)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}", authMW(http.HandlerFunc(h.handleGetByOrg)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}", authMW(http.HandlerFunc(h.handleUpdateTournament)))
	mux.Handle("DELETE /api/v1/organizations/{orgId}/tournaments/{tournamentId}", authMW(http.HandlerFunc(h.handleDeleteTournament)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/status", authMW(http.HandlerFunc(h.handleTransitionStatus)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/schedule", authMW(http.HandlerFunc(h.handleUpdateSchedule)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/discord", authMW(http.HandlerFunc(h.handleUpdateDiscordConfig)))

	// Registration, Player Record Full CRUD, Bulk CSV Import/Export, Check-In, Seeding, Teams, Finance, and Staff RBAC.
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/registrations", authMW(http.HandlerFunc(h.handleListRegistrations)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/players", authMW(http.HandlerFunc(h.handleAdminCreatePlayer)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/registrations/{registrationId}", authMW(http.HandlerFunc(h.handleAdminUpdateRegistration)))
	mux.Handle("DELETE /api/v1/organizations/{orgId}/tournaments/{tournamentId}/registrations/{registrationId}", authMW(http.HandlerFunc(h.handleAdminDeleteRegistration)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/players/import", authMW(http.HandlerFunc(h.handleImportPlayers)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/players/import-template", authMW(http.HandlerFunc(h.handleDownloadImportTemplate)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/players/export", authMW(http.HandlerFunc(h.handleExportPlayers)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/registrations/{registrationId}/confirm", authMW(http.HandlerFunc(h.handleConfirmRegistration)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/registrations/{registrationId}/reject", authMW(http.HandlerFunc(h.handleRejectRegistration)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/participants/{participantId}/checkin", authMW(http.HandlerFunc(h.handleCheckIn)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/participants/{participantId}", authMW(http.HandlerFunc(h.handleUpdateParticipant)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/teams", authMW(http.HandlerFunc(h.handleListTeams)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/teams/{teamId}", authMW(http.HandlerFunc(h.handleUpdateTeam)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/payments", authMW(http.HandlerFunc(h.handleListPayments)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/payments/export", authMW(http.HandlerFunc(h.handleExportPayments)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/payments/{paymentId}/verify", authMW(http.HandlerFunc(h.handleVerifyPayment)))
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/roles", authMW(http.HandlerFunc(h.handleListRoles)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/roles", authMW(http.HandlerFunc(h.handleGrantRole)))
	mux.Handle("DELETE /api/v1/organizations/{orgId}/tournaments/{tournamentId}/roles/{assignmentId}", authMW(http.HandlerFunc(h.handleRevokeRole)))
}

type createTournamentRequest struct {
	Slug                 string                    `json:"slug"`
	Title                string                    `json:"title"`
	Description          string                    `json:"description"`
	CompetitionMode      string                    `json:"competition_mode"`
	DraftMode            string                    `json:"draft_mode"`
	DraftScope           string                    `json:"draft_scope"`
	FormatType           string                    `json:"format_type"`
	RegistrationType     string                    `json:"registration_type"`
	EntryFeeAmount       int64                     `json:"entry_fee_amount"`
	EntryFeeCurrency     string                    `json:"entry_fee_currency"`
	PaymentInstructions  string                    `json:"payment_instructions"`
	MaxParticipants      int                       `json:"max_participants"`
	MaxTeams             int                       `json:"max_teams"`
	TeamSize             int                       `json:"team_size"`
	RaceConditions       *TournamentRaceConditions `json:"race_conditions"`
	StartsAt             *time.Time                `json:"starts_at"`
	RegistrationClosesAt *time.Time                `json:"registration_closes_at"`
	CheckInStartsAt      *time.Time                `json:"check_in_starts_at"`
	CheckInEndsAt        *time.Time                `json:"check_in_ends_at"`
	DraftStartsAt        *time.Time                `json:"draft_starts_at"`
	PrizePool            string                    `json:"prize_pool"`
	RulesSummary         string                    `json:"rules_summary"`
}

func (h *Handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req createTournamentRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}

	t, err := h.service.Create(r.Context(), actor, r.PathValue("orgId"), CreateInput{
		Slug:                 req.Slug,
		Title:                req.Title,
		Description:          req.Description,
		CompetitionMode:      req.CompetitionMode,
		DraftMode:            req.DraftMode,
		DraftScope:           req.DraftScope,
		FormatType:           req.FormatType,
		RegistrationType:     req.RegistrationType,
		EntryFeeAmount:       req.EntryFeeAmount,
		EntryFeeCurrency:     req.EntryFeeCurrency,
		PaymentInstructions:  req.PaymentInstructions,
		MaxParticipants:      req.MaxParticipants,
		MaxTeams:             req.MaxTeams,
		TeamSize:             req.TeamSize,
		RaceConditions:       req.RaceConditions,
		StartsAt:             req.StartsAt,
		RegistrationClosesAt: req.RegistrationClosesAt,
		CheckInStartsAt:      req.CheckInStartsAt,
		CheckInEndsAt:        req.CheckInEndsAt,
		DraftStartsAt:        req.DraftStartsAt,
		PrizePool:            req.PrizePool,
		RulesSummary:         req.RulesSummary,
		RequestID:            httpserver.RequestIDFromContext(r.Context()),
		IPAddress:            clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, t)
}

func (h *Handler) handleListByOrg(w http.ResponseWriter, r *http.Request) {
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
	list, total, err := h.service.ListByOrg(r.Context(), actor, r.PathValue("orgId"), params)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteList(w, r, http.StatusOK, list, params, total)
}

func (h *Handler) handleGetByOrg(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	orgID := r.PathValue("orgId")
	tournID := r.PathValue("tournamentId")
	t, err := h.service.GetByOrg(r.Context(), actor, orgID, tournID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"tournament":            t,
		"allowed_next_statuses": NextTournamentStatuses(t.Status),
		"actor_permissions":     actor.TournamentPermissions(orgID, tournID),
	})
}

type transitionStatusRequest struct {
	Status TournamentStatus `json:"status"`
	Reason string           `json:"reason"`
}

func (h *Handler) handleTransitionStatus(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req transitionStatusRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	t, err := h.service.TransitionStatus(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.Status, req.Reason, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"tournament":            t,
		"allowed_next_statuses": NextTournamentStatuses(t.Status),
	})
}

func (h *Handler) handleListPublic(w http.ResponseWriter, r *http.Request) {
	params, err := httpserver.ParsePagination(r)
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	list, total, err := h.service.ListPublic(r.Context(), params)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteList(w, r, http.StatusOK, list, params, total)
}

func (h *Handler) handleGetPublicBySlug(w http.ResponseWriter, r *http.Request) {
	pt, participants, err := h.service.GetPublicBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"tournament":   pt,
		"participants": participants,
	})
}

type registerPlayerRequest struct {
	EntryDisplayName string `json:"entry_display_name"`
	UmaID            string `json:"uma_id"`
	TeamName         string `json:"team_name"`
}

func (h *Handler) handleRegisterPlayer(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req registerPlayerRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	reg, err := h.service.RegisterPlayer(
		r.Context(), actor, r.PathValue("tournamentId"),
		req.EntryDisplayName, req.UmaID, req.TeamName,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, reg)
}

func (h *Handler) handleListMyRegistrations(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	list, err := h.service.ListMyRegistrations(r.Context(), actor)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, list)
}

type submitPaymentProofRequest struct {
	ProofReference string `json:"proof_reference"`
	ProofNote      string `json:"proof_note"`
}

func (h *Handler) handleSubmitPaymentProof(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req submitPaymentProofRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	pay, err := h.service.SubmitPaymentProof(
		r.Context(), actor, r.PathValue("registrationId"),
		req.ProofReference, req.ProofNote, r.Header.Get("Idempotency-Key"),
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, pay)
}

type updateScheduleRequest struct {
	StartsAt             *time.Time `json:"starts_at"`
	RegistrationClosesAt *time.Time `json:"registration_closes_at"`
	CheckInStartsAt      *time.Time `json:"check_in_starts_at"`
	CheckInEndsAt        *time.Time `json:"check_in_ends_at"`
	DraftStartsAt        *time.Time `json:"draft_starts_at"`
	PrizePool            string     `json:"prize_pool"`
	RulesSummary         string     `json:"rules_summary"`
}

func (h *Handler) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateScheduleRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	t, err := h.service.UpdateSchedule(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), ScheduleUpdateInput{
		StartsAt:             req.StartsAt,
		RegistrationClosesAt: req.RegistrationClosesAt,
		CheckInStartsAt:      req.CheckInStartsAt,
		CheckInEndsAt:        req.CheckInEndsAt,
		DraftStartsAt:        req.DraftStartsAt,
		PrizePool:            req.PrizePool,
		RulesSummary:         req.RulesSummary,
		RequestID:            httpserver.RequestIDFromContext(r.Context()),
		IPAddress:            clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, t)
}

func (h *Handler) handleResolveMyAccess(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	access, err := h.service.ResolveMyAccess(r.Context(), actor, r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, access)
}

func (h *Handler) handleExportPayments(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if strings.EqualFold(r.URL.Query().Get("format"), "xlsx") {
		slug, raw, err := h.service.ExportPaymentsXLSX(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="finance-%s.xlsx"`, slug))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
		return
	}
	list, err := h.service.ListPayments(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"payment_id", "registration_id", "id_player", "username", "display_name",
		"provider", "provider_order_id", "payment_type", "amount", "refunded_amount", "currency",
		"status", "proof_reference", "submitted_at", "verified_at", "verification_reason",
	})
	for _, p := range list {
		subAt := ""
		if p.SubmittedAt != nil {
			subAt = p.SubmittedAt.UTC().Format(time.RFC3339)
		}
		verAt := ""
		if p.VerifiedAt != nil {
			verAt = p.VerifiedAt.UTC().Format(time.RFC3339)
		}
		_ = cw.Write([]string{
			sanitizeCSVCell(p.ID),
			sanitizeCSVCell(p.RegistrationID),
			sanitizeCSVCell(p.UserID),
			sanitizeCSVCell(p.Username),
			sanitizeCSVCell(p.EntryDisplayName),
			sanitizeCSVCell(p.Provider),
			sanitizeCSVCell(p.ProviderOrderID),
			sanitizeCSVCell(p.ProviderPaymentType),
			strconv.FormatInt(p.Amount, 10),
			strconv.FormatInt(p.RefundedAmount, 10),
			sanitizeCSVCell(p.Currency),
			sanitizeCSVCell(string(p.Status)),
			sanitizeCSVCell(p.ProofReference),
			subAt,
			verAt,
			sanitizeCSVCell(p.VerificationReason),
		})
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="finance-payments-report.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (h *Handler) handleExportPlayers(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if strings.EqualFold(r.URL.Query().Get("format"), "xlsx") {
		slug, raw, err := h.service.ExportPlayersXLSX(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="players-%s.xlsx"`, slug))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
		return
	}
	slug, rows, err := h.service.ExportPlayers(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	if strings.EqualFold(r.URL.Query().Get("format"), "json") {
		httpserver.WriteData(w, r, http.StatusOK, map[string]any{
			"tournament_slug": slug,
			"total":           len(rows),
			"players":         rows,
		})
		return
	}

	var buf bytes.Buffer
	// Write UTF-8 BOM for clean Excel compatibility on Windows.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"id_player",
		"id_uma",
		"discord_id",
		"discord_username",
		"participant_id",
		"username",
		"display_name",
		"email",
		"team_name",
		"registration_status",
		"payment_status",
		"participant_status",
		"seed_number",
		"checked_in_at",
		"drafted_umas",
		"admin_notes",
	})
	for _, row := range rows {
		seedStr := ""
		if row.SeedNumber != nil {
			seedStr = strconv.Itoa(*row.SeedNumber)
		}
		checkedInStr := ""
		if row.CheckedInAt != nil {
			checkedInStr = row.CheckedInAt.UTC().Format(time.RFC3339)
		}
		_ = cw.Write([]string{
			sanitizeCSVCell(row.PlayerID),
			sanitizeCSVCell(row.UmaID),
			sanitizeCSVCell(row.DiscordID),
			sanitizeCSVCell(row.DiscordUsername),
			sanitizeCSVCell(row.ParticipantID),
			sanitizeCSVCell(row.Username),
			sanitizeCSVCell(row.DisplayName),
			sanitizeCSVCell(row.Email),
			sanitizeCSVCell(row.TeamName),
			sanitizeCSVCell(row.RegistrationStatus),
			sanitizeCSVCell(row.PaymentStatus),
			sanitizeCSVCell(row.ParticipantStatus),
			seedStr,
			checkedInStr,
			sanitizeCSVCell(row.DraftedUmas),
			sanitizeCSVCell(row.AdminNotes),
		})
	}
	cw.Flush()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="players-%s.csv"`, slug))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// sanitizeCSVCell neutralizes spreadsheet formula injection (CWE-1236).
func sanitizeCSVCell(v string) string {
	trimmed := strings.TrimLeft(v, " ")
	if trimmed != "" {
		switch trimmed[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + v
		}
	}
	return v
}

func (h *Handler) handleListRegistrations(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	list, err := h.service.ListRegistrations(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, list)
}

type confirmRegistrationRequest struct {
	Reason string `json:"reason"`
}

func (h *Handler) handleConfirmRegistration(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req confirmRegistrationRequest
	if err := httpserver.DecodeJSON(w, r, &req, 8<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	reg, err := h.service.ConfirmRegistration(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("registrationId"),
		req.Reason, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, reg)
}

func (h *Handler) handleCheckIn(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	part, err := h.service.CheckInParticipant(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("participantId"),
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, part)
}

func (h *Handler) handleListPayments(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	list, err := h.service.ListPayments(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, list)
}

type verifyPaymentRequest struct {
	Decision PaymentStatus `json:"decision"`
	Reason   string        `json:"reason"`
}

func (h *Handler) handleVerifyPayment(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req verifyPaymentRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	pay, err := h.service.VerifyPayment(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("paymentId"),
		req.Decision, req.Reason, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, pay)
}

func (h *Handler) handleListRoles(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	list, err := h.service.ListTournamentRoles(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, list)
}

type grantTournamentRoleRequest struct {
	Identifier string            `json:"identifier"`
	RoleCode   identity.RoleCode `json:"role_code"`
	Reason     string            `json:"reason"`
}

func (h *Handler) handleGrantRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req grantTournamentRoleRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	staff, err := h.service.GrantTournamentRole(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.Identifier, req.RoleCode, req.Reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, staff)
}

func (h *Handler) handleUpdateTournament(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req createTournamentRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	t, err := h.service.Update(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), UpdateTournamentInput{
		Title:                req.Title,
		Description:          req.Description,
		CompetitionMode:      req.CompetitionMode,
		DraftMode:            req.DraftMode,
		DraftScope:           req.DraftScope,
		FormatType:           req.FormatType,
		RegistrationType:     req.RegistrationType,
		EntryFeeAmount:       req.EntryFeeAmount,
		EntryFeeCurrency:     req.EntryFeeCurrency,
		PaymentInstructions:  req.PaymentInstructions,
		MaxParticipants:      req.MaxParticipants,
		MaxTeams:             req.MaxTeams,
		TeamSize:             req.TeamSize,
		RaceConditions:       req.RaceConditions,
		StartsAt:             req.StartsAt,
		RegistrationClosesAt: req.RegistrationClosesAt,
		CheckInStartsAt:      req.CheckInStartsAt,
		CheckInEndsAt:        req.CheckInEndsAt,
		DraftStartsAt:        req.DraftStartsAt,
		PrizePool:            req.PrizePool,
		RulesSummary:         req.RulesSummary,
		RequestID:            httpserver.RequestIDFromContext(r.Context()),
		IPAddress:            clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, t)
}

func (h *Handler) handleDeleteTournament(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	force := strings.EqualFold(r.URL.Query().Get("force"), "true") || r.URL.Query().Get("force") == "1"
	reason := r.URL.Query().Get("reason")
	if err := h.service.DeleteTournament(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"),
		force, reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) handleRejectRegistration(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req confirmRegistrationRequest
	if err := httpserver.DecodeJSON(w, r, &req, 8<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	reg, err := h.service.RejectRegistration(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("registrationId"),
		req.Reason, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, reg)
}

func (h *Handler) handleWithdrawRegistration(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req confirmRegistrationRequest
	if r.ContentLength > 0 {
		_ = httpserver.DecodeJSON(w, r, &req, 8<<10)
	}
	reg, err := h.service.WithdrawMyRegistration(
		r.Context(), actor, r.PathValue("registrationId"), req.Reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, reg)
}

type updateParticipantRequest struct {
	SeedNumber *int               `json:"seed_number"`
	Status     *ParticipantStatus `json:"status"`
	Reason     string             `json:"reason"`
}

func (h *Handler) handleUpdateParticipant(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateParticipantRequest
	if err := httpserver.DecodeJSON(w, r, &req, 8<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	part, err := h.service.UpdateParticipant(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("participantId"),
		req.SeedNumber, req.Status, req.Reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, part)
}

func (h *Handler) handleListTeams(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	teams, err := h.service.ListTeams(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, teams)
}

type updateTeamRequest struct {
	Name   string     `json:"name"`
	Status TeamStatus `json:"status"`
}

func (h *Handler) handleUpdateTeam(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateTeamRequest
	if err := httpserver.DecodeJSON(w, r, &req, 8<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	team, err := h.service.UpdateTeam(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("teamId"),
		req.Name, req.Status,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, team)
}

func (h *Handler) handleRevokeRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	reason := r.URL.Query().Get("reason")
	if err := h.service.RevokeTournamentRole(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("assignmentId"),
		reason, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "revoked"})
}

type adminCreatePlayerRequest struct {
	Email            string `json:"email"`
	Username         string `json:"username"`
	EntryDisplayName string `json:"entry_display_name"`
	UmaID            string `json:"uma_id"`
	DiscordID        string `json:"discord_id"`
	DiscordUsername  string `json:"discord_username"`
	TeamName         string `json:"team_name"`
	AdminNotes       string `json:"admin_notes"`
	SeedNumber       *int   `json:"seed_number"`
	AutoConfirm      bool   `json:"auto_confirm"`
}

func (h *Handler) handleAdminCreatePlayer(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req adminCreatePlayerRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	reg, err := h.service.AdminCreatePlayer(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), AdminCreatePlayerInput{
		Email:            req.Email,
		Username:         req.Username,
		EntryDisplayName: req.EntryDisplayName,
		UmaID:            req.UmaID,
		DiscordID:        req.DiscordID,
		DiscordUsername:  req.DiscordUsername,
		TeamName:         req.TeamName,
		AdminNotes:       req.AdminNotes,
		SeedNumber:       req.SeedNumber,
		AutoConfirm:      req.AutoConfirm,
		RequestID:        httpserver.RequestIDFromContext(r.Context()),
		IPAddress:        clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, reg)
}

type adminUpdateRegRequest struct {
	EntryDisplayName  string             `json:"entry_display_name"`
	UmaID             string             `json:"uma_id"`
	DiscordID         string             `json:"discord_id"`
	DiscordUsername   string             `json:"discord_username"`
	TeamName          string             `json:"team_name"`
	AdminNotes        string             `json:"admin_notes"`
	SeedNumber        *int               `json:"seed_number"`
	ParticipantStatus *ParticipantStatus `json:"participant_status"`
	Reason            string             `json:"reason"`
}

func (h *Handler) handleAdminUpdateRegistration(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req adminUpdateRegRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	reg, err := h.service.AdminUpdateRegistration(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("registrationId"),
		AdminUpdatePlayerInput{
			EntryDisplayName:  req.EntryDisplayName,
			UmaID:             req.UmaID,
			DiscordID:         req.DiscordID,
			DiscordUsername:   req.DiscordUsername,
			TeamName:          req.TeamName,
			AdminNotes:        req.AdminNotes,
			SeedNumber:        req.SeedNumber,
			ParticipantStatus: req.ParticipantStatus,
			Reason:            req.Reason,
			RequestID:         httpserver.RequestIDFromContext(r.Context()),
			IPAddress:         clientIP(r),
		},
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, reg)
}

func (h *Handler) handleAdminDeleteRegistration(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.AdminDeleteRegistration(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("registrationId"),
		r.URL.Query().Get("reason"), httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "deleted"})
}

type bulkImportRequest struct {
	CSVContent  string `json:"csv_content"`
	Mode        string `json:"mode"`
	AutoConfirm bool   `json:"auto_confirm"`
}

func (h *Handler) handleImportPlayers(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req bulkImportRequest
	if err := httpserver.DecodeJSON(w, r, &req, 2<<20); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body (max 2MB CSV)")
		return
	}
	report, err := h.service.BulkImportPlayers(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.CSVContent, req.Mode, req.AutoConfirm,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, report)
}

func (h *Handler) handleDownloadImportTemplate(w http.ResponseWriter, _ *http.Request) {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"display_name", "id_uma", "email", "username", "discord_id", "discord_username", "team_name", "seed_number", "admin_notes",
	})
	_ = cw.Write([]string{
		"Special Week", "123456789", "spechan@example.com", "spechan", "112233445566778899", "spechan#0001", "Team Spica", "1", "Verified player",
	})
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="owi-players-import-template.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

type updateDiscordConfigRequest struct {
	DiscordGuildID         string `json:"discord_guild_id"`
	DiscordChannelID       string `json:"discord_channel_id"`
	DiscordRoleID          string `json:"discord_role_id"`
	DiscordAnnounceEnabled bool   `json:"discord_announce_enabled"`
}

func (h *Handler) handleUpdateDiscordConfig(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateDiscordConfigRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	t, err := h.service.UpdateDiscordConfig(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), DiscordConfigInput{
		GuildID:         req.DiscordGuildID,
		ChannelID:       req.DiscordChannelID,
		RoleID:          req.DiscordRoleID,
		AnnounceEnabled: req.DiscordAnnounceEnabled,
		RequestID:       httpserver.RequestIDFromContext(r.Context()),
		IPAddress:       clientIP(r),
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, t)
}

func (h *Handler) handleListTournamentTeamsPublicOrAuth(w http.ResponseWriter, r *http.Request) {
	var viewer *identity.Principal
	if tok := identity.ExtractSessionToken(r); tok != "" {
		if p, err := h.auth.Authenticate(r.Context(), tok); err == nil {
			viewer = &p
		}
	}
	teams, err := h.service.ListTournamentTeamDetails(r.Context(), viewer, r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, teams)
}

type createCaptainTeamRequest struct {
	TeamName         string `json:"team_name"`
	TeamTag          string `json:"team_tag"`
	EntryDisplayName string `json:"entry_display_name"`
	UmaID            string `json:"uma_id"`
}

func (h *Handler) handleCreateCaptainTeam(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req createCaptainTeamRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	team, reg, err := h.service.CreateCaptainTeam(
		r.Context(), actor, r.PathValue("tournamentId"),
		req.TeamName, req.TeamTag, req.EntryDisplayName, req.UmaID,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, map[string]any{
		"team":         team,
		"registration": reg,
	})
}

type joinTeamByInviteRequest struct {
	InviteCode       string `json:"invite_code"`
	EntryDisplayName string `json:"entry_display_name"`
	UmaID            string `json:"uma_id"`
}

func (h *Handler) handleJoinTeamByInviteCode(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req joinTeamByInviteRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	team, reg, err := h.service.JoinTeamByInviteCode(
		r.Context(), actor, r.PathValue("tournamentId"),
		req.InviteCode, req.EntryDisplayName, req.UmaID,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, map[string]any{
		"team":         team,
		"registration": reg,
	})
}

type inviteUserToTeamRequest struct {
	Identifier string `json:"identifier"`
}

func (h *Handler) handleInviteUserToTeam(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req inviteUserToTeamRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	inv, err := h.service.InviteUserToTeam(
		r.Context(), actor, r.PathValue("tournamentId"), r.PathValue("teamId"),
		req.Identifier, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, inv)
}

func (h *Handler) handleListMyTeamInvitations(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	list, err := h.service.ListMyTeamInvitations(r.Context(), actor)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, list)
}

type respondTeamInvitationRequest struct {
	Decision         string `json:"decision"`
	EntryDisplayName string `json:"entry_display_name"`
	UmaID            string `json:"uma_id"`
}

func (h *Handler) handleRespondTeamInvitation(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req respondTeamInvitationRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	team, reg, err := h.service.RespondTeamInvitation(
		r.Context(), actor, r.PathValue("invitationId"),
		req.Decision, req.EntryDisplayName, req.UmaID,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"status":       req.Decision,
		"team":         team,
		"registration": reg,
	})
}

func (h *Handler) handleRemoveTeamMember(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.RemoveTeamMember(
		r.Context(), actor,
		r.PathValue("tournamentId"), r.PathValue("teamId"), r.PathValue("memberUserId"),
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "removed"})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpserver.WriteValidationError(w, r, valErr.Fields)
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrNotTeamCaptain):
		httpserver.WriteError(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrTargetUserNotFound):
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrSlugTaken),
		errors.Is(err, ErrInvalidTransition),
		errors.Is(err, ErrRegistrationClosed),
		errors.Is(err, ErrAlreadyRegistered),
		errors.Is(err, ErrCapacityFull),
		errors.Is(err, ErrPaymentNotApproved),
		errors.Is(err, ErrCheckInNotOpen),
		errors.Is(err, ErrTournamentRoleAssigned),
		errors.Is(err, ErrTeamFull),
		errors.Is(err, ErrTeamInviteInvalid):
		httpserver.WriteError(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		h.logger.Error("tournament operation failed",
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
