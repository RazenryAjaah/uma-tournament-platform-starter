package competition

import (
	"context"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/umapyoi"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/realtime"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Service enforces RBAC_MATRIX.md, separation of duties, and publishes post-commit realtime events.
type Service struct {
	repo    *Repository
	hub     *realtime.Hub
	umapyoi *umapyoi.Client
}

// NewService constructs a competition Service.
func NewService(repo *Repository, hub *realtime.Hub, umaClient *umapyoi.Client) *Service {
	if umaClient == nil {
		umaClient = umapyoi.NewClient("")
	}
	return &Service{repo: repo, hub: hub, umapyoi: umaClient}
}

func (s *Service) GetPublicSnapshot(ctx context.Context, slug string) (CompetitionSnapshot, error) {
	tournID, _, err := s.repo.getTournamentIDBySlug(ctx, strings.ToLower(strings.TrimSpace(slug)))
	if err != nil {
		return CompetitionSnapshot{}, err
	}
	return s.repo.getCompetitionSnapshot(ctx, tournID, false)
}

func (s *Service) GetOrgSnapshot(ctx context.Context, actor identity.Principal, orgID, tournamentID string) (CompetitionSnapshot, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return CompetitionSnapshot{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermRaceManage) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermRaceVerifyResult) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) {
		return CompetitionSnapshot{}, ErrForbidden
	}
	return s.repo.getCompetitionSnapshot(ctx, tournamentID, true)
}

func (s *Service) StartDraft(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID string,
	cfg StartDraftParams,
	requestID string,
	ip *netip.Addr,
) (DraftSession, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return DraftSession{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return DraftSession{}, ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return DraftSession{}, err
	}
	ds, err := s.repo.startDraftSession(ctx, orgID, tournamentID, actor.User.ID, cfg, requestID, ip)
	if err != nil {
		return DraftSession{}, err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, ds.ID, map[string]any{"status": ds.Status, "phase": ds.CurrentPhase})
	return ds, nil
}

func (s *Service) RecordDraftPick(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID string,
	in DraftPickInput,
	requestID string,
	ip *netip.Addr,
) (DraftPick, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return DraftPick{}, ErrNotFound
	}
	if in.ParticipantID != "" && !isUUID(in.ParticipantID) {
		return DraftPick{}, ErrNotFound
	}
	if in.ActionType != "track_ban" && in.ActionType != "track_pick" && in.ActionType != "condition_pick" {
		in = s.enrichFromUmapyoi(ctx, in)
	}
	if in.ActionType != "condition_pick" && (len(in.PickedItem) < 1 || len(in.PickedItem) > 120) {
		return DraftPick{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "picked_item", Message: "select a track, condition, or Umamusume character (1-120 chars)"}}}
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return DraftPick{}, err
	}
	isOrganizer := actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps)
	pick, err := s.repo.recordDraftPick(ctx, orgID, tournamentID, actor.User.ID, in, isOrganizer, requestID, ip)
	if err != nil {
		return DraftPick{}, err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, pick.ID, map[string]any{"pick_number": pick.PickNumber, "action_type": pick.ActionType})
	return pick, nil
}

// RecordTournamentDraftAction allows players (in player_draft mode) and organizers to act from the public Draft Room.
func (s *Service) RecordTournamentDraftAction(
	ctx context.Context,
	actor identity.Principal,
	tournamentID string,
	in DraftPickInput,
	requestID string,
	ip *netip.Addr,
) (DraftPick, error) {
	if !isUUID(tournamentID) {
		return DraftPick{}, ErrNotFound
	}
	orgID, slug, _, _, _, err := s.repo.getTournamentMetaByID(ctx, tournamentID)
	if err != nil {
		return DraftPick{}, err
	}
	if in.ActionType != "track_ban" && in.ActionType != "track_pick" && in.ActionType != "condition_pick" {
		in = s.enrichFromUmapyoi(ctx, in)
	}
	if in.ActionType != "condition_pick" && (len(in.PickedItem) < 1 || len(in.PickedItem) > 120) {
		return DraftPick{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "picked_item", Message: "select a track, condition, or Umamusume character (1-120 chars)"}}}
	}
	isOrganizer := actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps)
	pick, err := s.repo.recordDraftPick(ctx, orgID, tournamentID, actor.User.ID, in, isOrganizer, requestID, ip)
	if err != nil {
		return DraftPick{}, err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, pick.ID, map[string]any{"pick_number": pick.PickNumber, "action_type": pick.ActionType})
	return pick, nil
}

func (s *Service) UndoLastDraftPick(ctx context.Context, actor identity.Principal, orgID, tournamentID, requestID string, ip *netip.Addr) error {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return err
	}
	if err := s.repo.undoLastDraftPick(ctx, orgID, tournamentID, actor.User.ID, requestID, ip); err != nil {
		return err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, tournamentID, map[string]any{"undone": true})
	return nil
}

func (s *Service) PauseDraft(ctx context.Context, actor identity.Principal, orgID, tournamentID, requestID string, ip *netip.Addr) (DraftSession, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return DraftSession{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return DraftSession{}, ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return DraftSession{}, err
	}
	ds, err := s.repo.pauseDraftSession(ctx, orgID, tournamentID, actor.User.ID, requestID, ip)
	if err != nil {
		return DraftSession{}, err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, ds.ID, map[string]any{"status": "paused"})
	return ds, nil
}

func (s *Service) ResumeDraft(ctx context.Context, actor identity.Principal, orgID, tournamentID, requestID string, ip *netip.Addr) (DraftSession, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return DraftSession{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return DraftSession{}, ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return DraftSession{}, err
	}
	ds, err := s.repo.resumeDraftSession(ctx, orgID, tournamentID, actor.User.ID, requestID, ip)
	if err != nil {
		return DraftSession{}, err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, ds.ID, map[string]any{"status": "in_progress"})
	return ds, nil
}

func (s *Service) ResetDraft(ctx context.Context, actor identity.Principal, orgID, tournamentID, requestID string, ip *netip.Addr) error {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return err
	}
	if err := s.repo.resetDraftSession(ctx, orgID, tournamentID, actor.User.ID, requestID, ip); err != nil {
		return err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, tournamentID, map[string]any{"reset": true})
	return nil
}

func (s *Service) AutoPickDraftTurn(ctx context.Context, actor identity.Principal, orgID, tournamentID, requestID string, ip *netip.Addr) (DraftPick, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return DraftPick{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return DraftPick{}, ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return DraftPick{}, err
	}
	chars, _ := s.umapyoi.ListCharacters(ctx, "")
	in, err := s.repo.pickAutoCandidate(ctx, tournamentID, chars)
	if err != nil {
		return DraftPick{}, err
	}
	pick, err := s.repo.recordDraftPick(ctx, orgID, tournamentID, actor.User.ID, in, true, requestID, ip)
	if err != nil {
		return DraftPick{}, err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, pick.ID, map[string]any{"pick_number": pick.PickNumber, "auto_picked": true})
	return pick, nil
}

func (s *Service) GenerateRoundRobin(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, stageName string,
	racesPerMatch int,
	requestID string,
	ip *netip.Addr,
) (Stage, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Stage{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Stage{}, ErrForbidden
	}
	if strings.TrimSpace(stageName) == "" {
		stageName = "Round Robin Stage"
	}
	if racesPerMatch < 1 || racesPerMatch > 12 {
		racesPerMatch = 1
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return Stage{}, err
	}
	stage, err := s.repo.generateRoundRobin(ctx, orgID, tournamentID, actor.User.ID, strings.TrimSpace(stageName), racesPerMatch, requestID, ip)
	if err != nil {
		return Stage{}, err
	}
	s.hub.Publish(slug, "match.status_changed", tournamentID, stage.ID, map[string]any{"stage": stage.Name})
	return stage, nil
}

func (s *Service) GeneratePointsLeague(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, stageName string,
	roundsCount, racesPerRound int,
	requestID string,
	ip *netip.Addr,
) (Stage, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Stage{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Stage{}, ErrForbidden
	}
	if strings.TrimSpace(stageName) == "" {
		stageName = "Points League Stage"
	}
	if roundsCount < 1 || roundsCount > 20 {
		roundsCount = 3
	}
	if racesPerRound < 1 || racesPerRound > 12 {
		racesPerRound = 2
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return Stage{}, err
	}
	stage, err := s.repo.generatePointsLeague(ctx, orgID, tournamentID, actor.User.ID, strings.TrimSpace(stageName), roundsCount, racesPerRound, requestID, ip)
	if err != nil {
		return Stage{}, err
	}
	s.hub.Publish(slug, "match.status_changed", tournamentID, stage.ID, map[string]any{"stage": stage.Name})
	return stage, nil
}

func (s *Service) ScheduleMatch(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, matchID string,
	scheduledAt *time.Time,
	requestID string,
	ip *netip.Addr,
) (Match, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(matchID) {
		return Match{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermRaceManage) {
		return Match{}, ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return Match{}, err
	}
	m, err := s.repo.scheduleMatch(ctx, orgID, tournamentID, matchID, actor.User.ID, scheduledAt, requestID, ip)
	if err != nil {
		return Match{}, err
	}
	s.hub.Publish(slug, "match.status_changed", tournamentID, m.ID, map[string]any{"scheduled_at": scheduledAt})
	return m, nil
}

func (s *Service) CompleteDraft(ctx context.Context, actor identity.Principal, orgID, tournamentID, requestID string, ip *netip.Addr) (DraftSession, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return DraftSession{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return DraftSession{}, ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return DraftSession{}, err
	}
	ds, err := s.repo.completeDraftSession(ctx, orgID, tournamentID, actor.User.ID, requestID, ip)
	if err != nil {
		return DraftSession{}, err
	}
	s.hub.Publish(slug, "draft.updated", tournamentID, ds.ID, map[string]any{"status": "completed"})
	return ds, nil
}

func (s *Service) enrichFromUmapyoi(ctx context.Context, in DraftPickInput) DraftPickInput {
	in.PickedItem = strings.TrimSpace(in.PickedItem)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.UmapyoiCharaID != nil && *in.UmapyoiCharaID > 0 {
		if ch, ok := s.umapyoi.FindByID(ctx, *in.UmapyoiCharaID); ok {
			id := ch.ID
			gid := ch.GameID
			in.UmapyoiCharaID = &id
			in.UmaGameID = &gid
			in.UmaNameEN = ch.NameEN
			in.UmaNameJP = ch.NameJP
			in.UmaThumbImg = ch.ThumbImg
			in.UmaColorMain = ch.ColorMain
			if in.PickedItem == "" {
				in.PickedItem = ch.NameEN
			}
		}
	}
	if in.PickedItem == "" && in.UmaNameEN != "" {
		in.PickedItem = strings.TrimSpace(in.UmaNameEN)
	}
	return in
}

func (s *Service) GenerateSingleElimination(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, stageName string,
	racesPerMatch int,
	requestID string,
	ip *netip.Addr,
) (Stage, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Stage{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Stage{}, ErrForbidden
	}
	if strings.TrimSpace(stageName) == "" {
		stageName = "Main Bracket (Single Elimination)"
	}
	if racesPerMatch < 1 || racesPerMatch > 12 {
		racesPerMatch = 1
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return Stage{}, err
	}
	stage, err := s.repo.generateSingleElimination(ctx, orgID, tournamentID, actor.User.ID, strings.TrimSpace(stageName), racesPerMatch, requestID, ip)
	if err != nil {
		return Stage{}, err
	}
	s.hub.Publish(slug, "match.status_changed", tournamentID, stage.ID, map[string]any{"stage": stage.Name})
	return stage, nil
}

func (s *Service) AddRaceToMatch(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, matchID, title, trackName string,
	distanceMeters int,
	surface, weather, season, requestID string,
	ip *netip.Addr,
) (Race, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(matchID) {
		return Race{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermRaceManage) {
		return Race{}, ErrForbidden
	}
	if strings.TrimSpace(trackName) == "" {
		trackName = "Tokyo"
	}
	if distanceMeters < 1000 || distanceMeters > 4000 {
		distanceMeters = 2400
	}
	if surface != "turf" && surface != "dirt" {
		surface = "turf"
	}
	if weather != "sunny" && weather != "cloudy" && weather != "rainy" && weather != "snowy" {
		weather = "sunny"
	}
	if season != "spring" && season != "summer" && season != "autumn" && season != "winter" {
		season = "spring"
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return Race{}, err
	}
	race, err := s.repo.addRaceToMatch(ctx, orgID, tournamentID, matchID, actor.User.ID, title, strings.TrimSpace(trackName), distanceMeters, surface, weather, season, requestID, ip)
	if err != nil {
		return Race{}, err
	}
	s.hub.Publish(slug, "race.status_changed", tournamentID, race.ID, map[string]any{"race_number": race.RaceNumber})
	return race, nil
}

func (s *Service) SubmitRaceResult(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, raceID, evidenceURL, notes string,
	entries []RaceResultEntry,
	requestID string,
	ip *netip.Addr,
) (RaceResult, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(raceID) {
		return RaceResult{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermRaceSubmitResult) {
		return RaceResult{}, ErrForbidden
	}
	if err := validateEntries(entries); err != nil {
		return RaceResult{}, err
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return RaceResult{}, err
	}
	res, err := s.repo.submitRaceResult(ctx, orgID, tournamentID, raceID, actor.User.ID, strings.TrimSpace(evidenceURL), strings.TrimSpace(notes), entries, requestID, ip)
	if err != nil {
		return RaceResult{}, err
	}
	s.hub.Publish(slug, "race.status_changed", tournamentID, raceID, map[string]any{"status": "result_submitted"})
	return res, nil
}

func (s *Service) VerifyRaceResult(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, resultID, decision, reason, requestID string,
	ip *netip.Addr,
) (RaceResult, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(resultID) {
		return RaceResult{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermRaceVerifyResult) {
		return RaceResult{}, ErrForbidden
	}
	decision = strings.ToLower(strings.TrimSpace(decision))
	reason = strings.TrimSpace(reason)
	var fields []httpserver.FieldError
	if decision != "approved" && decision != "rejected" {
		fields = append(fields, httpserver.FieldError{Field: "decision", Message: "must be approved or rejected"})
	}
	if decision == "rejected" && len(reason) < 3 {
		fields = append(fields, httpserver.FieldError{Field: "reason", Message: "rejection reason is required (min 3 chars)"})
	}
	if len(fields) > 0 {
		return RaceResult{}, &ValidationError{Fields: fields}
	}

	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return RaceResult{}, err
	}
	res, err := s.repo.verifyRaceResult(ctx, orgID, tournamentID, resultID, actor.User.ID, decision, reason, requestID, ip)
	if err != nil {
		return RaceResult{}, err
	}
	if decision == "approved" {
		s.hub.Publish(slug, "result.verified", tournamentID, res.RaceID, map[string]any{"result_id": res.ID, "version": res.Version})
		s.hub.Publish(slug, "standings.updated", tournamentID, tournamentID, map[string]any{"trigger": "result_verified"})
	}
	return res, nil
}

func (s *Service) CorrectVerifiedResult(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, resultID, correctionReason, evidenceURL string,
	entries []RaceResultEntry,
	requestID string,
	ip *netip.Addr,
) (CorrectionOutcome, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(resultID) {
		return CorrectionOutcome{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermRaceCorrectResult) {
		return CorrectionOutcome{}, ErrForbidden
	}
	correctionReason = strings.TrimSpace(correctionReason)
	if len(correctionReason) < 5 {
		return CorrectionOutcome{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "correction_reason", Message: "mandatory correction reason must be at least 5 characters"}}}
	}
	if err := validateEntries(entries); err != nil {
		return CorrectionOutcome{}, err
	}

	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return CorrectionOutcome{}, err
	}
	outcome, err := s.repo.correctVerifiedResult(ctx, orgID, tournamentID, resultID, actor.User.ID, correctionReason, strings.TrimSpace(evidenceURL), entries, requestID, ip)
	if err != nil {
		return CorrectionOutcome{}, err
	}
	s.hub.Publish(slug, "result.verified", tournamentID, outcome.Result.RaceID, map[string]any{"result_id": outcome.Result.ID, "version": outcome.Result.Version, "corrected": true})
	s.hub.Publish(slug, "standings.updated", tournamentID, tournamentID, map[string]any{"trigger": "result_corrected"})
	return outcome, nil
}

func (s *Service) UpsertScoringConfig(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, teamAggregation string,
	teamTopN *int,
	placementPoints map[string]float64,
	participationPoint float64,
	reason, requestID string,
	ip *netip.Addr,
) (ScoringConfig, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return ScoringConfig{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return ScoringConfig{}, ErrForbidden
	}
	if teamAggregation != "all_members" && teamAggregation != "top_n" {
		teamAggregation = "all_members"
	}
	if teamAggregation == "top_n" && (teamTopN == nil || *teamTopN < 1) {
		return ScoringConfig{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "team_top_n", Message: "must be >= 1 when team_aggregation is top_n"}}}
	}
	if len(placementPoints) == 0 {
		placementPoints = DefaultPlacementPoints()
	}
	hasElevated := actor.CanInTournament(orgID, tournamentID, identity.PermScoringModifyLocked)
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return ScoringConfig{}, err
	}
	cfg, err := s.repo.upsertScoringConfig(ctx, orgID, tournamentID, actor.User.ID, teamAggregation, teamTopN, placementPoints, participationPoint, strings.TrimSpace(reason), hasElevated, requestID, ip)
	if err != nil {
		return ScoringConfig{}, err
	}
	s.hub.Publish(slug, "standings.updated", tournamentID, tournamentID, map[string]any{"trigger": "scoring_config_updated"})
	return cfg, nil
}

func (s *Service) UpdateRace(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, raceID, title, trackName string,
	distanceMeters int,
	surface, weather, season, status, requestID string,
	ip *netip.Addr,
) (Race, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(raceID) {
		return Race{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermRaceManage) {
		return Race{}, ErrForbidden
	}
	if surface != "" && surface != "turf" && surface != "dirt" {
		return Race{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "surface", Message: "must be turf or dirt"}}}
	}
	if weather != "" && weather != "sunny" && weather != "cloudy" && weather != "rainy" && weather != "snowy" {
		return Race{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "weather", Message: "invalid weather"}}}
	}
	if season != "" && season != "spring" && season != "summer" && season != "autumn" && season != "winter" {
		return Race{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "season", Message: "invalid season"}}}
	}
	if status != "" && status != "scheduled" && status != "in_progress" && status != "result_submitted" && status != "verified" && status != "cancelled" {
		return Race{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "status", Message: "invalid race status"}}}
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return Race{}, err
	}
	race, err := s.repo.updateRace(ctx, orgID, tournamentID, raceID, actor.User.ID, title, trackName, distanceMeters, surface, weather, season, status, requestID, ip)
	if err != nil {
		return Race{}, err
	}
	s.hub.Publish(slug, "race.status_changed", tournamentID, race.ID, map[string]any{"status": race.Status})
	return race, nil
}

func (s *Service) DeleteRace(ctx context.Context, actor identity.Principal, orgID, tournamentID, raceID, requestID string, ip *netip.Addr) error {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(raceID) {
		return ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermRaceManage) {
		return ErrForbidden
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return err
	}
	if err := s.repo.deleteRace(ctx, orgID, tournamentID, raceID, actor.User.ID, requestID, ip); err != nil {
		return err
	}
	s.hub.Publish(slug, "race.status_changed", tournamentID, raceID, map[string]any{"deleted": true})
	return nil
}

func (s *Service) ResolveStandingsTie(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, participantID string,
	resolvedRank int,
	reason, requestID string,
	ip *netip.Addr,
) (Standing, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(participantID) {
		return Standing{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Standing{}, ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	var fields []httpserver.FieldError
	if resolvedRank < 1 {
		fields = append(fields, httpserver.FieldError{Field: "resolved_rank", Message: "must be >= 1"})
	}
	if len(reason) < 3 || len(reason) > 300 {
		fields = append(fields, httpserver.FieldError{Field: "reason", Message: "manual tie-break resolution reason must be 3-300 characters"})
	}
	if len(fields) > 0 {
		return Standing{}, &ValidationError{Fields: fields}
	}
	slug, _, _, _, err := s.repo.getTournamentMeta(ctx, orgID, tournamentID)
	if err != nil {
		return Standing{}, err
	}
	standing, err := s.repo.resolveStandingsTie(ctx, orgID, tournamentID, actor.User.ID, participantID, resolvedRank, reason, requestID, ip)
	if err != nil {
		return Standing{}, err
	}
	s.hub.Publish(slug, "standings.updated", tournamentID, participantID, map[string]any{"tie_resolved": true})
	return standing, nil
}

func validateEntries(entries []RaceResultEntry) error {
	if len(entries) == 0 {
		return &ValidationError{Fields: []httpserver.FieldError{{Field: "entries", Message: "at least one race placement entry is required"}}}
	}
	seenPart := make(map[string]struct{}, len(entries))
	seenPlace := make(map[int]struct{}, len(entries))
	for _, e := range entries {
		if !isUUID(e.ParticipantID) {
			return &ValidationError{Fields: []httpserver.FieldError{{Field: "entries.participant_id", Message: "must be a valid UUID"}}}
		}
		if e.Placement < 1 {
			return &ValidationError{Fields: []httpserver.FieldError{{Field: "entries.placement", Message: "must be >= 1"}}}
		}
		if e.PenaltyPoints < 0 {
			return &ValidationError{Fields: []httpserver.FieldError{{Field: "entries.penalty_points", Message: "must be >= 0"}}}
		}
		if _, dup := seenPart[e.ParticipantID]; dup {
			return &ValidationError{Fields: []httpserver.FieldError{{Field: "entries", Message: "duplicate participant in race result"}}}
		}
		if _, dup := seenPlace[e.Placement]; dup {
			return &ValidationError{Fields: []httpserver.FieldError{{Field: "entries", Message: "duplicate placement in race result"}}}
		}
		seenPart[e.ParticipantID] = struct{}{}
		seenPlace[e.Placement] = struct{}{}
	}
	return nil
}

func isUUID(s string) bool {
	return uuidPattern.MatchString(s)
}
