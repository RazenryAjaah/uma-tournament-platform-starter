package competition

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/realtime"
)

// Handler exposes Competition, Draft, Multi-Race, Verification, Scoring, Standings, and Public WS endpoints.
type Handler struct {
	service *Service
	auth    *identity.Service
	hub     *realtime.Hub
	logger  *slog.Logger
}

// NewHandler creates a competition HTTP Handler.
func NewHandler(service *Service, auth *identity.Service, hub *realtime.Hub, logger *slog.Logger) *Handler {
	return &Handler{
		service: service,
		auth:    auth,
		hub:     hub,
		logger:  logger,
	}
}

// RegisterRoutes mounts competition, scoring, standings, and public WebSocket routes.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	authMW := identity.RequireAuth(h.auth)

	// Public competition snapshot, track catalog & live read-only WebSocket (zero private data!).
	mux.HandleFunc("GET /api/v1/public/umamusume/tracks", h.handlePublicTrackCatalog)
	mux.HandleFunc("GET /api/v1/public/tournaments/{slug}/competition", h.handlePublicSnapshot)
	mux.HandleFunc("GET /ws/v1/public/tournaments/{slug}", h.handlePublicWS)

	// Player-accessible live Draft Room action route (enforces player_draft turn ownership & organizer override).
	mux.Handle("POST /api/v1/tournaments/{tournamentId}/draft/actions", authMW(http.HandlerFunc(h.handleTournamentDraftAction)))

	// Operational competition routes.
	mux.Handle("GET /api/v1/organizations/{orgId}/tournaments/{tournamentId}/competition", authMW(http.HandlerFunc(h.handleOrgSnapshot)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/start", authMW(http.HandlerFunc(h.handleStartDraft)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/picks", authMW(http.HandlerFunc(h.handleRecordDraftPick)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/undo", authMW(http.HandlerFunc(h.handleUndoDraftPick)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/pause", authMW(http.HandlerFunc(h.handlePauseDraft)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/resume", authMW(http.HandlerFunc(h.handleResumeDraft)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/reset", authMW(http.HandlerFunc(h.handleResetDraft)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/auto-pick", authMW(http.HandlerFunc(h.handleAutoPickDraft)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/draft/complete", authMW(http.HandlerFunc(h.handleCompleteDraft)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/stages/single-elimination", authMW(http.HandlerFunc(h.handleGenerateBracket)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/stages/round-robin", authMW(http.HandlerFunc(h.handleGenerateRoundRobin)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/stages/points-league", authMW(http.HandlerFunc(h.handleGeneratePointsLeague)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/matches/{matchId}/schedule", authMW(http.HandlerFunc(h.handleScheduleMatch)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/matches/{matchId}/races", authMW(http.HandlerFunc(h.handleAddRace)))
	mux.Handle("PATCH /api/v1/organizations/{orgId}/tournaments/{tournamentId}/races/{raceId}", authMW(http.HandlerFunc(h.handleUpdateRace)))
	mux.Handle("DELETE /api/v1/organizations/{orgId}/tournaments/{tournamentId}/races/{raceId}", authMW(http.HandlerFunc(h.handleDeleteRace)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/races/{raceId}/results", authMW(http.HandlerFunc(h.handleSubmitResult)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/results/{resultId}/verify", authMW(http.HandlerFunc(h.handleVerifyResult)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/results/{resultId}/correct", authMW(http.HandlerFunc(h.handleCorrectResult)))
	mux.Handle("PUT /api/v1/organizations/{orgId}/tournaments/{tournamentId}/scoring", authMW(http.HandlerFunc(h.handleUpsertScoring)))
	mux.Handle("POST /api/v1/organizations/{orgId}/tournaments/{tournamentId}/standings/resolve-tie", authMW(http.HandlerFunc(h.handleResolveTie)))
}

func (h *Handler) handlePublicTrackCatalog(w http.ResponseWriter, r *http.Request) {
	httpserver.WriteData(w, r, http.StatusOK, DefaultUmaMusumeTracks())
}

func (h *Handler) handlePublicSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := h.service.GetPublicSnapshot(r.Context(), r.PathValue("slug"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, snap)
}

func (h *Handler) handlePublicWS(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	h.hub.ServePublicWS(w, r, slug)
}

func (h *Handler) handleOrgSnapshot(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	snap, err := h.service.GetOrgSnapshot(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, snap)
}

type startDraftRequest struct {
	MatchID           string             `json:"match_id"`
	DraftScope        string             `json:"draft_scope"`
	FormatStyle       string             `json:"format_style"`
	IncludeTrackDraft *bool              `json:"include_track_draft"`
	TrackBansPerTeam  *int               `json:"track_bans_per_team"`
	TrackPool         []TrackCatalogItem `json:"track_pool"`
	PreBansPerPlayer  *int               `json:"pre_bans_per_player"`
	PicksPerPlayer    *int               `json:"picks_per_player"`
	PostBansPerPlayer *int               `json:"post_bans_per_player"`
	TurnSeconds       *int               `json:"turn_seconds"`
}

func (h *Handler) handleStartDraft(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req startDraftRequest
	if r.ContentLength > 0 {
		if err := httpserver.DecodeJSON(w, r, &req, 64<<10); err != nil {
			httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
			return
		}
	}
	cfg := StartDraftParams{
		MatchID:           req.MatchID,
		DraftScope:        req.DraftScope,
		FormatStyle:       req.FormatStyle,
		IncludeTrackDraft: req.IncludeTrackDraft,
		TrackBansPerTeam:  1,
		TrackPool:         req.TrackPool,
		PreBansPerPlayer:  1,
		PicksPerPlayer:    3,
		PostBansPerPlayer: 1,
		TurnSeconds:       60,
	}
	if req.TrackBansPerTeam != nil {
		cfg.TrackBansPerTeam = *req.TrackBansPerTeam
	}
	if req.PreBansPerPlayer != nil {
		cfg.PreBansPerPlayer = *req.PreBansPerPlayer
	}
	if req.PicksPerPlayer != nil {
		cfg.PicksPerPlayer = *req.PicksPerPlayer
	}
	if req.PostBansPerPlayer != nil {
		cfg.PostBansPerPlayer = *req.PostBansPerPlayer
	}
	if req.TurnSeconds != nil {
		cfg.TurnSeconds = *req.TurnSeconds
	}

	ds, err := h.service.StartDraft(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), cfg, httpserver.RequestIDFromContext(r.Context()), clientIP(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, ds)
}

type draftPickRequest struct {
	DraftSessionID      string         `json:"draft_session_id"`
	MatchID             string         `json:"match_id"`
	ParticipantID       string         `json:"participant_id"`
	TargetParticipantID string         `json:"target_participant_id"`
	ActionType          string         `json:"action_type"`
	ItemCategory        string         `json:"item_category"`
	PickedItem          string         `json:"picked_item"`
	UmapyoiCharaID      *int           `json:"umapyoi_chara_id"`
	UmaGameID           *int           `json:"uma_game_id"`
	UmaNameEN           string         `json:"uma_name_en"`
	UmaNameJP           string         `json:"uma_name_jp"`
	UmaThumbImg         string         `json:"uma_thumb_img"`
	UmaColorMain        string         `json:"uma_color_main"`
	Metadata            map[string]any `json:"metadata"`
	Notes               string         `json:"notes"`
}

func (h *Handler) handleRecordDraftPick(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req draftPickRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	pick, err := h.service.RecordDraftPick(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"),
		DraftPickInput{
			DraftSessionID:      req.DraftSessionID,
			MatchID:             req.MatchID,
			ParticipantID:       req.ParticipantID,
			TargetParticipantID: req.TargetParticipantID,
			ActionType:          req.ActionType,
			ItemCategory:        req.ItemCategory,
			PickedItem:          req.PickedItem,
			UmapyoiCharaID:      req.UmapyoiCharaID,
			UmaGameID:           req.UmaGameID,
			UmaNameEN:           req.UmaNameEN,
			UmaNameJP:           req.UmaNameJP,
			UmaThumbImg:         req.UmaThumbImg,
			UmaColorMain:        req.UmaColorMain,
			Metadata:            req.Metadata,
			Notes:               req.Notes,
		},
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, pick)
}

func (h *Handler) handleTournamentDraftAction(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req draftPickRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	pick, err := h.service.RecordTournamentDraftAction(
		r.Context(), actor, r.PathValue("tournamentId"),
		DraftPickInput{
			DraftSessionID:      req.DraftSessionID,
			MatchID:             req.MatchID,
			ParticipantID:       req.ParticipantID,
			TargetParticipantID: req.TargetParticipantID,
			ActionType:          req.ActionType,
			ItemCategory:        req.ItemCategory,
			PickedItem:          req.PickedItem,
			UmapyoiCharaID:      req.UmapyoiCharaID,
			UmaGameID:           req.UmaGameID,
			UmaNameEN:           req.UmaNameEN,
			UmaNameJP:           req.UmaNameJP,
			UmaThumbImg:         req.UmaThumbImg,
			UmaColorMain:        req.UmaColorMain,
			Metadata:            req.Metadata,
			Notes:               req.Notes,
		},
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, pick)
}

func (h *Handler) handleUndoDraftPick(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.UndoLastDraftPick(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), httpserver.RequestIDFromContext(r.Context()), clientIP(r)); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "undone"})
}

func (h *Handler) handlePauseDraft(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	ds, err := h.service.PauseDraft(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), httpserver.RequestIDFromContext(r.Context()), clientIP(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, ds)
}

func (h *Handler) handleResumeDraft(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	ds, err := h.service.ResumeDraft(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), httpserver.RequestIDFromContext(r.Context()), clientIP(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, ds)
}

func (h *Handler) handleResetDraft(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.ResetDraft(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), httpserver.RequestIDFromContext(r.Context()), clientIP(r)); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "reset"})
}

func (h *Handler) handleAutoPickDraft(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	pick, err := h.service.AutoPickDraftTurn(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), httpserver.RequestIDFromContext(r.Context()), clientIP(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, pick)
}

func (h *Handler) handleGenerateRoundRobin(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req generateBracketRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	stage, err := h.service.GenerateRoundRobin(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.StageName, req.RacesPerMatch,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, stage)
}

type generateLeagueRequest struct {
	StageName     string `json:"stage_name"`
	RoundsCount   int    `json:"rounds_count"`
	RacesPerRound int    `json:"races_per_round"`
}

func (h *Handler) handleGeneratePointsLeague(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req generateLeagueRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	stage, err := h.service.GeneratePointsLeague(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.StageName, req.RoundsCount, req.RacesPerRound,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, stage)
}

type scheduleMatchRequest struct {
	ScheduledAt *time.Time `json:"scheduled_at"`
}

func (h *Handler) handleScheduleMatch(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req scheduleMatchRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	m, err := h.service.ScheduleMatch(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("matchId"),
		req.ScheduledAt, httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, m)
}

func (h *Handler) handleCompleteDraft(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	ds, err := h.service.CompleteDraft(r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), httpserver.RequestIDFromContext(r.Context()), clientIP(r))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, ds)
}

type generateBracketRequest struct {
	StageName     string `json:"stage_name"`
	RacesPerMatch int    `json:"races_per_match"`
}

func (h *Handler) handleGenerateBracket(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req generateBracketRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	stage, err := h.service.GenerateSingleElimination(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.StageName, req.RacesPerMatch,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, stage)
}

type addRaceRequest struct {
	Title          string `json:"title"`
	TrackName      string `json:"track_name"`
	DistanceMeters int    `json:"distance_meters"`
	Surface        string `json:"surface"`
	Weather        string `json:"weather"`
	Season         string `json:"season"`
}

func (h *Handler) handleAddRace(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req addRaceRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	race, err := h.service.AddRaceToMatch(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("matchId"),
		req.Title, req.TrackName, req.DistanceMeters, req.Surface, req.Weather, req.Season,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, race)
}

type submitResultRequest struct {
	EvidenceURL string            `json:"evidence_url"`
	Notes       string            `json:"notes"`
	Entries     []RaceResultEntry `json:"entries"`
}

func (h *Handler) handleSubmitResult(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req submitResultRequest
	if err := httpserver.DecodeJSON(w, r, &req, 64<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	res, err := h.service.SubmitRaceResult(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("raceId"),
		req.EvidenceURL, req.Notes, req.Entries,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusCreated, res)
}

type verifyResultRequest struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (h *Handler) handleVerifyResult(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req verifyResultRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	res, err := h.service.VerifyRaceResult(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("resultId"),
		req.Decision, req.Reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, res)
}

type correctResultRequest struct {
	CorrectionReason string            `json:"correction_reason"`
	EvidenceURL      string            `json:"evidence_url"`
	Entries          []RaceResultEntry `json:"entries"`
}

func (h *Handler) handleCorrectResult(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req correctResultRequest
	if err := httpserver.DecodeJSON(w, r, &req, 64<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	out, err := h.service.CorrectVerifiedResult(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("resultId"),
		req.CorrectionReason, req.EvidenceURL, req.Entries,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, out)
}

type upsertScoringRequest struct {
	TeamAggregation    string             `json:"team_aggregation"`
	TeamTopN           *int               `json:"team_top_n"`
	PlacementPoints    map[string]float64 `json:"placement_points"`
	ParticipationPoint float64            `json:"participation_point"`
	Reason             string             `json:"reason"`
}

func (h *Handler) handleUpsertScoring(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req upsertScoringRequest
	if err := httpserver.DecodeJSON(w, r, &req, 32<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	cfg, err := h.service.UpsertScoringConfig(
		r.Context(), actor, r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.TeamAggregation, req.TeamTopN, req.PlacementPoints, req.ParticipationPoint, req.Reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, cfg)
}

type updateRaceRequest struct {
	Title          string `json:"title"`
	TrackName      string `json:"track_name"`
	DistanceMeters int    `json:"distance_meters"`
	Surface        string `json:"surface"`
	Weather        string `json:"weather"`
	Season         string `json:"season"`
	Status         string `json:"status"`
}

func (h *Handler) handleUpdateRace(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req updateRaceRequest
	if err := httpserver.DecodeJSON(w, r, &req, 16<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	race, err := h.service.UpdateRace(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("raceId"),
		req.Title, req.TrackName, req.DistanceMeters, req.Surface, req.Weather, req.Season, req.Status,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, race)
}

func (h *Handler) handleDeleteRace(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	if err := h.service.DeleteRace(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"), r.PathValue("raceId"),
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	); err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, map[string]string{"status": "deleted"})
}

type resolveTieRequest struct {
	ParticipantID string `json:"participant_id"`
	ResolvedRank  int    `json:"resolved_rank"`
	Reason        string `json:"reason"`
}

func (h *Handler) handleResolveTie(w http.ResponseWriter, r *http.Request) {
	actor, ok := identity.PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}
	var req resolveTieRequest
	if err := httpserver.DecodeJSON(w, r, &req, 8<<10); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "bad_request", "invalid JSON request body")
		return
	}
	s, err := h.service.ResolveStandingsTie(
		r.Context(), actor,
		r.PathValue("orgId"), r.PathValue("tournamentId"),
		req.ParticipantID, req.ResolvedRank, req.Reason,
		httpserver.RequestIDFromContext(r.Context()), clientIP(r),
	)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteData(w, r, http.StatusOK, s)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpserver.WriteValidationError(w, r, valErr.Fields)
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrSelfVerificationForbidden), errors.Is(err, ErrScoringLocked):
		httpserver.WriteError(w, r, http.StatusForbidden, "forbidden", err.Error())
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrInsufficientParticipants),
		errors.Is(err, ErrInvalidState),
		errors.Is(err, ErrStageAlreadyExists),
		errors.Is(err, ErrCharacterUnavailable),
		errors.Is(err, ErrNotYourDraftTurn):
		httpserver.WriteError(w, r, http.StatusConflict, "conflict", err.Error())
	default:
		h.logger.Error("competition operation failed",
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
