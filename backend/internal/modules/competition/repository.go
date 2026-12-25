package competition

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
)

// Repository manages PostgreSQL persistence for draft, brackets, multi-race, results, scoring, and standings.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository creates a competition Repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) getTournamentMeta(ctx context.Context, orgID, tournamentID string) (slug, draftMode, compMode, status string, err error) {
	err = r.pool.QueryRow(
		ctx,
		`SELECT slug, draft_mode, competition_mode, status FROM tournaments WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID,
	).Scan(&slug, &draftMode, &compMode, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", "", ErrNotFound
	}
	return slug, draftMode, compMode, status, err
}

func (r *Repository) getTournamentIDBySlug(ctx context.Context, slug string) (tournamentID, orgID string, err error) {
	err = r.pool.QueryRow(
		ctx,
		`SELECT id::text, organization_id::text FROM tournaments
		  WHERE slug = $1 AND status NOT IN ('draft', 'configured', 'archived')`,
		slug,
	).Scan(&tournamentID, &orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return tournamentID, orgID, err
}

type StartDraftParams struct {
	MatchID           string
	DraftScope        string
	FormatStyle       string
	IncludeTrackDraft *bool
	TrackBansPerTeam  int
	TrackPool         []TrackCatalogItem
	PreBansPerPlayer  int
	PicksPerPlayer    int
	PostBansPerPlayer int
	TurnSeconds       int
}

type DraftPickInput struct {
	DraftSessionID      string
	MatchID             string
	ParticipantID       string
	TargetParticipantID string
	ActionType          string
	ItemCategory        string
	PickedItem          string
	UmapyoiCharaID      *int
	UmaGameID           *int
	UmaNameEN           string
	UmaNameJP           string
	UmaThumbImg         string
	UmaColorMain        string
	Metadata            map[string]any
	Notes               string
}

func (r *Repository) getTournamentMetaByID(ctx context.Context, tournamentID string) (orgID, slug, draftMode, compMode, status string, err error) {
	err = r.pool.QueryRow(
		ctx,
		`SELECT organization_id::text, slug, draft_mode, competition_mode, status FROM tournaments WHERE id = $1`,
		tournamentID,
	).Scan(&orgID, &slug, &draftMode, &compMode, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", "", "", ErrNotFound
	}
	return orgID, slug, draftMode, compMode, status, err
}

func (r *Repository) startDraftSession(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	cfg StartDraftParams,
	requestID string,
	ip *netip.Addr,
) (DraftSession, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return DraftSession{}, fmt.Errorf("begin start draft tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var draftMode, compMode, tournDraftScope, slug, tournTitle string
	if err := tx.QueryRow(
		ctx,
		`SELECT draft_mode, competition_mode, draft_scope, slug, title FROM tournaments WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID,
	).Scan(&draftMode, &compMode, &tournDraftScope, &slug, &tournTitle); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DraftSession{}, ErrNotFound
		}
		return DraftSession{}, err
	}
	if compMode == "individual" {
		return DraftSession{}, fmt.Errorf("%w: draft pick is disabled for individual tournaments; race track and conditions are configured by the organizer", ErrInvalidState)
	}
	if draftMode == "none" {
		return DraftSession{}, fmt.Errorf("%w: draft mode is disabled on this tournament", ErrInvalidState)
	}

	matchID := strings.TrimSpace(cfg.MatchID)
	scope := strings.TrimSpace(cfg.DraftScope)
	if matchID != "" {
		scope = "per_match"
	} else if scope == "" {
		scope = tournDraftScope
	}
	if scope != "per_match" {
		scope = "global"
	}

	turnOrder := make([]DraftTurnEntry, 0)
	orderIDs := make([]string, 0)

	if matchID != "" {
		// Per-match draft: turn order is the 2 Team Captains assigned to this match.
		mRows, err := tx.Query(
			ctx,
			`SELECT p.id::text, p.user_id::text, COALESCE(tm.id::text, ''), COALESCE(tm.name, p.display_name), p.display_name, p.uma_id
			   FROM match_participants mp
			   JOIN participants p ON p.id = mp.participant_id
			   LEFT JOIN teams tm ON tm.id = p.team_id
			  WHERE mp.match_id = $1
			  ORDER BY mp.slot_number ASC`,
			matchID,
		)
		if err != nil {
			return DraftSession{}, err
		}
		for mRows.Next() {
			var entry DraftTurnEntry
			if err := mRows.Scan(&entry.ParticipantID, &entry.UserID, &entry.TeamID, &entry.TeamName, &entry.DisplayName, &entry.UmaID); err != nil {
				mRows.Close()
				return DraftSession{}, err
			}
			if entry.TeamName != "" {
				entry.DisplayName = entry.TeamName
			}
			turnOrder = append(turnOrder, entry)
			orderIDs = append(orderIDs, entry.ParticipantID)
		}
		mRows.Close()
		if err := mRows.Err(); err != nil {
			return DraftSession{}, err
		}
		if len(turnOrder) < 2 {
			return DraftSession{}, fmt.Errorf("%w: match must have 2 assigned teams to start a per-match draft", ErrInsufficientParticipants)
		}
	} else {
		// Global team draft: 1 turn entry per active Team (operated by the Team Captain).
		pRows, err := tx.Query(
			ctx,
			`SELECT p.id::text, p.user_id::text, tm.id::text, tm.name, p.uma_id
			   FROM teams tm
			   JOIN participants p ON p.team_id = tm.id AND p.user_id = tm.captain_user_id
			  WHERE tm.tournament_id = $1
			    AND tm.status NOT IN ('disbanded', 'disqualified')
			    AND p.status IN ('checked_in', 'confirmed', 'active')
			  ORDER BY p.seed_number ASC NULLS LAST, tm.created_at ASC`,
			tournamentID,
		)
		if err != nil {
			return DraftSession{}, err
		}
		for pRows.Next() {
			var entry DraftTurnEntry
			if err := pRows.Scan(&entry.ParticipantID, &entry.UserID, &entry.TeamID, &entry.TeamName, &entry.UmaID); err != nil {
				pRows.Close()
				return DraftSession{}, err
			}
			entry.DisplayName = entry.TeamName
			turnOrder = append(turnOrder, entry)
			orderIDs = append(orderIDs, entry.ParticipantID)
		}
		pRows.Close()
		if err := pRows.Err(); err != nil {
			return DraftSession{}, err
		}
		// Fallback to confirmed participants if teams weren't captain-linked yet (legacy data).
		if len(turnOrder) < 2 {
			fRows, err := tx.Query(
				ctx,
				`SELECT p.id::text, p.user_id::text, COALESCE(tm.id::text, ''), COALESCE(tm.name, ''), p.display_name, p.uma_id
				   FROM participants p
				   LEFT JOIN teams tm ON tm.id = p.team_id
				  WHERE p.tournament_id = $1 AND p.status IN ('checked_in', 'confirmed', 'active')
				  ORDER BY CASE WHEN p.status = 'checked_in' THEN 0 ELSE 1 END,
				           p.seed_number ASC NULLS LAST, p.created_at ASC`,
				tournamentID,
			)
			if err != nil {
				return DraftSession{}, err
			}
			turnOrder = turnOrder[:0]
			orderIDs = orderIDs[:0]
			for fRows.Next() {
				var entry DraftTurnEntry
				if err := fRows.Scan(&entry.ParticipantID, &entry.UserID, &entry.TeamID, &entry.TeamName, &entry.DisplayName, &entry.UmaID); err != nil {
					fRows.Close()
					return DraftSession{}, err
				}
				turnOrder = append(turnOrder, entry)
				orderIDs = append(orderIDs, entry.ParticipantID)
			}
			fRows.Close()
		}
		if len(turnOrder) < 2 {
			return DraftSession{}, fmt.Errorf("%w: at least 2 confirmed teams are required to start draft", ErrInsufficientParticipants)
		}
	}

	formatStyle := cfg.FormatStyle
	if formatStyle != "standard" && formatStyle != "umadrafter" {
		formatStyle = "umadrafter"
	}
	includeTrack := true
	if cfg.IncludeTrackDraft != nil {
		includeTrack = *cfg.IncludeTrackDraft
	}
	trackBans := cfg.TrackBansPerTeam
	if trackBans < 0 || trackBans > 5 {
		trackBans = 1
	}
	trackPool := cfg.TrackPool
	if includeTrack && len(trackPool) == 0 {
		trackPool = DefaultUmaMusumeTracks()
	}
	preBans := cfg.PreBansPerPlayer
	picks := cfg.PicksPerPlayer
	postBans := cfg.PostBansPerPlayer
	turnSec := cfg.TurnSeconds
	if turnSec < 10 || turnSec > 600 {
		turnSec = 60
	}
	if picks < 1 {
		picks = 3
	}
	if formatStyle == "standard" {
		includeTrack = false
		trackBans = 0
		preBans = 0
		postBans = 0
	}

	initialTurn := ComputeTeamDraftTurn(orderIDs, includeTrack, trackBans, preBans, picks, postBans, 0)
	initialPhase := initialTurn.Phase

	turnOrderJSON, err := json.Marshal(turnOrder)
	if err != nil {
		return DraftSession{}, err
	}
	trackPoolJSON, err := json.Marshal(trackPool)
	if err != nil {
		return DraftSession{}, err
	}

	now := time.Now().UTC()
	deadline := now.Add(time.Duration(turnSec) * time.Second)

	var matchArg *string
	if matchID != "" {
		matchArg = &matchID
	}

	upsertSQL := `INSERT INTO draft_sessions (
			tournament_id, organization_id, match_id, draft_scope, draft_mode, format_style, status,
			current_phase, include_track_draft, track_bans_per_team, track_pool,
			pre_bans_per_player, picks_per_player, post_bans_per_player,
			turn_seconds, turn_started_at, turn_deadline_at, paused_remaining_seconds,
			turn_order, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, 'in_progress', $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, NULL, $17, $18)
		 ON CONFLICT (tournament_id) WHERE match_id IS NULL
		 DO UPDATE SET
			draft_scope = EXCLUDED.draft_scope,
			format_style = EXCLUDED.format_style,
			status = 'in_progress',
			current_phase = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.current_phase ELSE draft_sessions.current_phase END,
			include_track_draft = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.include_track_draft ELSE draft_sessions.include_track_draft END,
			track_bans_per_team = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.track_bans_per_team ELSE draft_sessions.track_bans_per_team END,
			track_pool = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.track_pool ELSE draft_sessions.track_pool END,
			pre_bans_per_player = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.pre_bans_per_player ELSE draft_sessions.pre_bans_per_player END,
			picks_per_player = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.picks_per_player ELSE draft_sessions.picks_per_player END,
			post_bans_per_player = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.post_bans_per_player ELSE draft_sessions.post_bans_per_player END,
			turn_seconds = EXCLUDED.turn_seconds,
			turn_started_at = EXCLUDED.turn_started_at,
			turn_deadline_at = EXCLUDED.turn_deadline_at,
			paused_remaining_seconds = NULL,
			turn_order = CASE WHEN draft_sessions.current_pick_no = 1 THEN EXCLUDED.turn_order ELSE draft_sessions.turn_order END,
			updated_at = NOW()
		 RETURNING id::text, tournament_id::text, match_id::text, draft_scope, draft_mode, format_style, status, current_phase,
		           include_track_draft, track_bans_per_team, track_pool, selected_track,
		           pre_bans_per_player, picks_per_player, post_bans_per_player,
		           turn_seconds, turn_started_at, turn_deadline_at, paused_remaining_seconds,
		           turn_order, current_round, current_pick_no, created_at`
	if matchArg != nil {
		upsertSQL = strings.Replace(upsertSQL, "ON CONFLICT (tournament_id) WHERE match_id IS NULL", "ON CONFLICT (tournament_id, match_id) WHERE match_id IS NOT NULL", 1)
	}

	var ds DraftSession
	var rawOrder, rawPool, rawSelTrack []byte
	err = tx.QueryRow(
		ctx, upsertSQL,
		tournamentID, orgID, matchArg, scope, draftMode, formatStyle, initialPhase,
		includeTrack, trackBans, trackPoolJSON,
		preBans, picks, postBans,
		turnSec, now, deadline, turnOrderJSON, actorUserID,
	).Scan(
		&ds.ID, &ds.TournamentID, &ds.MatchID, &ds.DraftScope, &ds.DraftMode, &ds.FormatStyle, &ds.Status, &ds.CurrentPhase,
		&ds.IncludeTrackDraft, &ds.TrackBansPerTeam, &rawPool, &rawSelTrack,
		&ds.PreBansPerPlayer, &ds.PicksPerPlayer, &ds.PostBansPerPlayer,
		&ds.TurnSeconds, &ds.TurnStartedAt, &ds.TurnDeadlineAt, &ds.PausedRemainingSeconds,
		&rawOrder, &ds.CurrentRound, &ds.CurrentPickNo, &ds.CreatedAt,
	)
	if err != nil {
		return DraftSession{}, fmt.Errorf("upsert draft session: %w", err)
	}
	ds.ServerNow = now
	_ = json.Unmarshal(rawOrder, &ds.TurnOrder)
	_ = json.Unmarshal(rawPool, &ds.TrackPool)
	if len(rawSelTrack) > 0 && string(rawSelTrack) != "null" {
		var st DraftedTrackCondition
		if json.Unmarshal(rawSelTrack, &st) == nil && st.TrackName != "" {
			ds.SelectedTrack = &st
		}
	}
	if ds.TurnOrder == nil {
		ds.TurnOrder = []DraftTurnEntry{}
	}
	if ds.FormatStyle == "umadrafter" && len(orderIDs) > 0 {
		turn := ComputeTeamDraftTurn(orderIDs, ds.IncludeTrackDraft, ds.TrackBansPerTeam, ds.PreBansPerPlayer, ds.PicksPerPlayer, ds.PostBansPerPlayer, ds.CurrentPickNo-1)
		ds.CurrentTurn = &turn
		// Notify all participants that Draft has started and highlight the first active turn.
		for _, entry := range ds.TurnOrder {
			if entry.ParticipantID == turn.ActiveParticipantID {
				insertDraftNotificationTx(ctx, tx, entry.UserID, tournamentID,
					fmt.Sprintf("[%s] Your Turn in Draft!", tournTitle),
					fmt.Sprintf("UmaDrafter started! You are up first (%s, %ds timer).", strings.ReplaceAll(turn.ActionType, "_", " "), ds.TurnSeconds),
					slug,
				)
			} else {
				insertDraftNotificationTx(ctx, tx, entry.UserID, tournamentID,
					fmt.Sprintf("[%s] UmaDrafter Started", tournTitle),
					"The official Ban & Pick draft room is now live. Enter to follow turns in real time.",
					slug,
				)
			}
		}
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "draft.started",
		ResourceType:   "draft_session",
		ResourceID:     ds.ID,
		AfterState: map[string]any{
			"draft_mode":           ds.DraftMode,
			"format_style":         ds.FormatStyle,
			"status":               ds.Status,
			"pre_bans_per_player":  ds.PreBansPerPlayer,
			"picks_per_player":     ds.PicksPerPlayer,
			"post_bans_per_player": ds.PostBansPerPlayer,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return DraftSession{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return DraftSession{}, err
	}
	return ds, nil
}

func (r *Repository) recordDraftPick(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	in DraftPickInput,
	isOrganizer bool,
	requestID string,
	ip *netip.Addr,
) (DraftPick, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return DraftPick{}, fmt.Errorf("begin draft pick tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ds DraftSession
	var rawOrder, rawPool, rawSelTrack []byte
	var sessQuery string
	var sessArgs []any
	switch {
	case strings.TrimSpace(in.DraftSessionID) != "":
		sessQuery = `SELECT id::text, tournament_id::text, match_id::text, draft_scope, draft_mode, format_style, status, current_phase,
		                    include_track_draft, track_bans_per_team, track_pool, selected_track,
		                    pre_bans_per_player, picks_per_player, post_bans_per_player, turn_seconds, turn_order,
		                    current_round, current_pick_no
		               FROM draft_sessions
		              WHERE id = $1 AND tournament_id = $2 AND organization_id = $3
		              FOR UPDATE`
		sessArgs = []any{strings.TrimSpace(in.DraftSessionID), tournamentID, orgID}
	case strings.TrimSpace(in.MatchID) != "":
		sessQuery = `SELECT id::text, tournament_id::text, match_id::text, draft_scope, draft_mode, format_style, status, current_phase,
		                    include_track_draft, track_bans_per_team, track_pool, selected_track,
		                    pre_bans_per_player, picks_per_player, post_bans_per_player, turn_seconds, turn_order,
		                    current_round, current_pick_no
		               FROM draft_sessions
		              WHERE match_id = $1 AND tournament_id = $2 AND organization_id = $3
		              FOR UPDATE`
		sessArgs = []any{strings.TrimSpace(in.MatchID), tournamentID, orgID}
	default:
		sessQuery = `SELECT id::text, tournament_id::text, match_id::text, draft_scope, draft_mode, format_style, status, current_phase,
		                    include_track_draft, track_bans_per_team, track_pool, selected_track,
		                    pre_bans_per_player, picks_per_player, post_bans_per_player, turn_seconds, turn_order,
		                    current_round, current_pick_no
		               FROM draft_sessions
		              WHERE tournament_id = $1 AND organization_id = $2
		              ORDER BY CASE WHEN match_id IS NULL THEN 0 ELSE 1 END, created_at DESC
		              LIMIT 1
		              FOR UPDATE`
		sessArgs = []any{tournamentID, orgID}
	}

	err = tx.QueryRow(ctx, sessQuery, sessArgs...).Scan(
		&ds.ID, &ds.TournamentID, &ds.MatchID, &ds.DraftScope, &ds.DraftMode, &ds.FormatStyle, &ds.Status, &ds.CurrentPhase,
		&ds.IncludeTrackDraft, &ds.TrackBansPerTeam, &rawPool, &rawSelTrack,
		&ds.PreBansPerPlayer, &ds.PicksPerPlayer, &ds.PostBansPerPlayer, &ds.TurnSeconds, &rawOrder,
		&ds.CurrentRound, &ds.CurrentPickNo,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DraftPick{}, fmt.Errorf("%w: draft session has not been started", ErrInvalidState)
		}
		return DraftPick{}, err
	}
	if ds.Status != "in_progress" && ds.Status != "open" {
		return DraftPick{}, fmt.Errorf("%w: draft session is %s", ErrInvalidState, ds.Status)
	}
	_ = json.Unmarshal(rawOrder, &ds.TurnOrder)
	_ = json.Unmarshal(rawPool, &ds.TrackPool)
	if len(rawSelTrack) > 0 && string(rawSelTrack) != "null" {
		var st DraftedTrackCondition
		if json.Unmarshal(rawSelTrack, &st) == nil {
			ds.SelectedTrack = &st
		}
	}
	orderIDs := make([]string, 0, len(ds.TurnOrder))
	for _, entry := range ds.TurnOrder {
		orderIDs = append(orderIDs, entry.ParticipantID)
	}

	var existingCount, nextPickNo int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(pick_number), 0) + 1 FROM draft_picks WHERE draft_session_id = $1`, ds.ID).Scan(&existingCount, &nextPickNo); err != nil {
		return DraftPick{}, err
	}

	actionType := strings.ToLower(strings.TrimSpace(in.ActionType))
	roundNum := ds.CurrentRound
	participantID := strings.TrimSpace(in.ParticipantID)

	if ds.FormatStyle == "umadrafter" && len(orderIDs) > 0 {
		turn := ComputeTeamDraftTurn(orderIDs, ds.IncludeTrackDraft, ds.TrackBansPerTeam, ds.PreBansPerPlayer, ds.PicksPerPlayer, ds.PostBansPerPlayer, existingCount)
		if turn.Completed {
			return DraftPick{}, fmt.Errorf("%w: draft session already reached final turn", ErrInvalidState)
		}
		if actionType == "" {
			actionType = turn.ActionType
		}
		if participantID == "" {
			participantID = turn.ActiveParticipantID
		}
		if !isOrganizer && participantID != turn.ActiveParticipantID {
			return DraftPick{}, ErrNotYourDraftTurn
		}
		roundNum = turn.RoundNumber
	} else {
		if actionType == "" {
			actionType = "pick"
		}
	}

	switch actionType {
	case "track_ban", "track_pick", "condition_pick", "pre_ban", "pick", "post_ban":
	default:
		actionType = "pick"
	}

	itemCategory := "uma"
	if actionType == "track_ban" || actionType == "track_pick" {
		itemCategory = "track"
	} else if actionType == "condition_pick" {
		itemCategory = "condition"
	}

	var partUserID, partName string
	var partTeamID *string
	if err := tx.QueryRow(
		ctx,
		`SELECT p.user_id::text, COALESCE(tm.name, p.display_name), p.team_id::text
		   FROM participants p
		   LEFT JOIN teams tm ON tm.id = p.team_id
		  WHERE p.id = $1 AND p.tournament_id = $2`,
		participantID, tournamentID,
	).Scan(&partUserID, &partName, &partTeamID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DraftPick{}, ErrNotFound
		}
		return DraftPick{}, err
	}

	if ds.DraftMode == "organizer_draft" && !isOrganizer {
		return DraftPick{}, ErrForbidden
	}
	if ds.DraftMode == "player_draft" && !isOrganizer && partUserID != actorUserID {
		return DraftPick{}, ErrForbidden
	}

	// Enforce uniqueness rules across Track bans/picks and Uma bans/picks.
	var targetPartArg *string
	if strings.TrimSpace(in.TargetParticipantID) != "" {
		tp := strings.TrimSpace(in.TargetParticipantID)
		targetPartArg = &tp
	}

	metaMap := in.Metadata
	if metaMap == nil {
		metaMap = map[string]any{}
	}
	var updatedSelectedTrack *DraftedTrackCondition = ds.SelectedTrack

	if actionType == "track_ban" || actionType == "track_pick" {
		var takenTracks int
		if err := tx.QueryRow(
			ctx,
			`SELECT COUNT(*) FROM draft_picks
			  WHERE draft_session_id = $1 AND action_type IN ('track_ban', 'track_pick')
			    AND LOWER(picked_item) = LOWER($2)`,
			ds.ID, in.PickedItem,
		).Scan(&takenTracks); err != nil {
			return DraftPick{}, err
		}
		if takenTracks > 0 {
			return DraftPick{}, fmt.Errorf("%w: track is already banned or picked", ErrCharacterUnavailable)
		}
		pool := ds.TrackPool
		if len(pool) == 0 {
			pool = DefaultUmaMusumeTracks()
		}
		if matched := findTrackInPool(pool, in.PickedItem); matched != nil {
			in.PickedItem = matched.Label
			metaMap["track_id"] = matched.ID
			metaMap["track_name"] = matched.TrackName
			metaMap["distance_meters"] = matched.DistanceMeters
			metaMap["distance_type"] = matched.DistanceType
			metaMap["surface"] = matched.Surface
			metaMap["direction"] = matched.Direction
			if actionType == "track_pick" {
				updatedSelectedTrack = &DraftedTrackCondition{
					TrackID:         matched.ID,
					TrackName:       matched.TrackName,
					DistanceMeters:  matched.DistanceMeters,
					DistanceType:    matched.DistanceType,
					Surface:         matched.Surface,
					Direction:       matched.Direction,
					GroundCondition: "firm",
					Weather:         "sunny",
					Season:          "spring",
				}
			}
		} else if actionType == "track_pick" {
			updatedSelectedTrack = &DraftedTrackCondition{
				TrackName:       in.PickedItem,
				DistanceMeters:  2000,
				Surface:         "turf",
				Direction:       "right",
				GroundCondition: "firm",
				Weather:         "sunny",
				Season:          "spring",
			}
		}
	} else if actionType == "condition_pick" {
		season := strings.ToLower(strings.TrimSpace(fmt.Sprint(metaMap["season"])))
		weather := strings.ToLower(strings.TrimSpace(fmt.Sprint(metaMap["weather"])))
		ground := strings.ToLower(strings.TrimSpace(fmt.Sprint(metaMap["ground_condition"])))
		if season != "spring" && season != "summer" && season != "autumn" && season != "winter" {
			season = "spring"
		}
		if weather != "sunny" && weather != "cloudy" && weather != "rainy" && weather != "snowy" {
			weather = "sunny"
		}
		if ground != "firm" && ground != "good" && ground != "soft" && ground != "heavy" {
			ground = "firm"
		}
		metaMap["season"] = season
		metaMap["weather"] = weather
		metaMap["ground_condition"] = ground
		if strings.TrimSpace(in.PickedItem) == "" {
			in.PickedItem = fmt.Sprintf("%s · %s · %s", strings.Title(season), strings.Title(weather), strings.Title(ground))
		}
		if updatedSelectedTrack == nil {
			updatedSelectedTrack = &DraftedTrackCondition{TrackName: "Tokyo", DistanceMeters: 2000, Surface: "turf", Direction: "left"}
		}
		updatedSelectedTrack.Season = season
		updatedSelectedTrack.Weather = weather
		updatedSelectedTrack.GroundCondition = ground
	} else if actionType == "pre_ban" || actionType == "pick" {
		var takenCount int
		if in.UmapyoiCharaID != nil && *in.UmapyoiCharaID > 0 {
			if err := tx.QueryRow(
				ctx,
				`SELECT COUNT(*) FROM draft_picks
				  WHERE draft_session_id = $1 AND action_type IN ('pre_ban', 'pick')
				    AND (umapyoi_chara_id = $2 OR LOWER(picked_item) = LOWER($3))`,
				ds.ID, *in.UmapyoiCharaID, in.PickedItem,
			).Scan(&takenCount); err != nil {
				return DraftPick{}, err
			}
		} else {
			if err := tx.QueryRow(
				ctx,
				`SELECT COUNT(*) FROM draft_picks
				  WHERE draft_session_id = $1 AND action_type IN ('pre_ban', 'pick')
				    AND LOWER(picked_item) = LOWER($2)`,
				ds.ID, in.PickedItem,
			).Scan(&takenCount); err != nil {
				return DraftPick{}, err
			}
		}
		if takenCount > 0 {
			return DraftPick{}, ErrCharacterUnavailable
		}
	} else if actionType == "post_ban" {
		// Post-ban targets an already-picked Uma (ideally from an opponent's roster) that has not been post-banned yet.
		var pickedOwner string
		var qErr error
		if in.UmapyoiCharaID != nil && *in.UmapyoiCharaID > 0 {
			qErr = tx.QueryRow(
				ctx,
				`SELECT participant_id::text FROM draft_picks
				  WHERE draft_session_id = $1 AND action_type = 'pick'
				    AND (umapyoi_chara_id = $2 OR LOWER(picked_item) = LOWER($3))
				  LIMIT 1`,
				ds.ID, *in.UmapyoiCharaID, in.PickedItem,
			).Scan(&pickedOwner)
		} else {
			qErr = tx.QueryRow(
				ctx,
				`SELECT participant_id::text FROM draft_picks
				  WHERE draft_session_id = $1 AND action_type = 'pick'
				    AND LOWER(picked_item) = LOWER($2)
				  LIMIT 1`,
				ds.ID, in.PickedItem,
			).Scan(&pickedOwner)
		}
		if errors.Is(qErr, pgx.ErrNoRows) {
			return DraftPick{}, fmt.Errorf("%w: post-ban must target a drafted umamusume", ErrInvalidState)
		}
		if qErr != nil {
			return DraftPick{}, qErr
		}
		if pickedOwner == participantID && len(orderIDs) > 1 {
			return DraftPick{}, fmt.Errorf("%w: cannot post-ban your own drafted umamusume", ErrInvalidState)
		}
		targetPartArg = &pickedOwner

		var alreadyPostBanned int
		if err := tx.QueryRow(
			ctx,
			`SELECT COUNT(*) FROM draft_picks
			  WHERE draft_session_id = $1 AND action_type = 'post_ban'
			    AND LOWER(picked_item) = LOWER($2)`,
			ds.ID, in.PickedItem,
		).Scan(&alreadyPostBanned); err != nil {
			return DraftPick{}, err
		}
		if alreadyPostBanned > 0 {
			return DraftPick{}, ErrCharacterUnavailable
		}
	}

	metaJSON, _ := json.Marshal(metaMap)
	var pick DraftPick
	var rawMeta []byte
	err = tx.QueryRow(
		ctx,
		`INSERT INTO draft_picks (
			draft_session_id, tournament_id, pick_number, round_number, action_type, item_category,
			participant_id, team_id, target_participant_id, picked_item,
			umapyoi_chara_id, uma_game_id, uma_name_en, uma_name_jp, uma_thumb_img, uma_color_main,
			metadata, picked_by, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
		 RETURNING id::text, draft_session_id::text, pick_number, round_number, action_type, item_category,
		           participant_id::text, team_id::text, target_participant_id::text, picked_item,
		           umapyoi_chara_id, uma_game_id, uma_name_en, uma_name_jp, uma_thumb_img, uma_color_main,
		           metadata, picked_by::text, notes, created_at`,
		ds.ID, tournamentID, nextPickNo, roundNum, actionType, itemCategory,
		participantID, partTeamID, targetPartArg, in.PickedItem,
		in.UmapyoiCharaID, in.UmaGameID, in.UmaNameEN, in.UmaNameJP, in.UmaThumbImg, in.UmaColorMain,
		metaJSON, actorUserID, in.Notes,
	).Scan(
		&pick.ID, &pick.DraftSessionID, &pick.PickNumber, &pick.RoundNumber, &pick.ActionType, &pick.ItemCategory,
		&pick.ParticipantID, &pick.TeamID, &pick.TargetParticipantID, &pick.PickedItem,
		&pick.UmapyoiCharaID, &pick.UmaGameID, &pick.UmaNameEN, &pick.UmaNameJP, &pick.UmaThumbImg, &pick.UmaColorMain,
		&rawMeta, &pick.PickedBy, &pick.Notes, &pick.CreatedAt,
	)
	if err != nil {
		return DraftPick{}, fmt.Errorf("insert draft pick: %w", err)
	}
	_ = json.Unmarshal(rawMeta, &pick.Metadata)
	pick.ParticipantName = partName

	nextPhase := ds.CurrentPhase
	nextStatus := ds.Status
	nextRound := roundNum
	now := time.Now().UTC()
	var nextStartedAt *time.Time = &now
	var nextDeadlineAt *time.Time
	turnSec := ds.TurnSeconds
	if turnSec < 10 {
		turnSec = 60
	}
	dl := now.Add(time.Duration(turnSec) * time.Second)
	nextDeadlineAt = &dl

	var nextActiveUserID, nextActionLabel string
	if ds.FormatStyle == "umadrafter" && len(orderIDs) > 0 {
		nextTurn := ComputeTeamDraftTurn(orderIDs, ds.IncludeTrackDraft, ds.TrackBansPerTeam, ds.PreBansPerPlayer, ds.PicksPerPlayer, ds.PostBansPerPlayer, existingCount+1)
		nextPhase = nextTurn.Phase
		if nextTurn.Completed {
			nextStatus = "completed"
			nextStartedAt = nil
			nextDeadlineAt = nil
		} else {
			nextRound = nextTurn.RoundNumber
			nextActionLabel = strings.ReplaceAll(nextTurn.ActionType, "_", " ")
			for _, entry := range ds.TurnOrder {
				if entry.ParticipantID == nextTurn.ActiveParticipantID {
					nextActiveUserID = entry.UserID
					break
				}
			}
		}
	}

	var selTrackArg []byte
	if updatedSelectedTrack != nil {
		selTrackArg, _ = json.Marshal(updatedSelectedTrack)
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE draft_sessions
		    SET current_pick_no = $2,
		        current_round = $3,
		        current_phase = $4,
		        status = $5,
		        turn_started_at = $6,
		        turn_deadline_at = $7,
		        selected_track = COALESCE($8::jsonb, selected_track),
		        paused_remaining_seconds = NULL,
		        updated_at = NOW()
		  WHERE id = $1`,
		ds.ID, nextPickNo+1, nextRound, nextPhase, nextStatus, nextStartedAt, nextDeadlineAt,
		nullableJSONBytes(selTrackArg),
	); err != nil {
		return DraftPick{}, err
	}

	// Sync drafted track & conditions directly onto the Match's Races when running Per-Match Draft!
	if updatedSelectedTrack != nil && ds.MatchID != nil && *ds.MatchID != "" && (actionType == "track_pick" || actionType == "condition_pick") {
		_, _ = tx.Exec(
			ctx,
			`UPDATE races
			    SET track_name = $2,
			        distance_meters = $3,
			        surface = $4,
			        direction = $5,
			        ground_condition = $6,
			        weather = $7,
			        season = $8,
			        updated_at = NOW()
			  WHERE match_id = $1`,
			*ds.MatchID,
			defaultStr(updatedSelectedTrack.TrackName, "Tokyo"),
			max(1000, updatedSelectedTrack.DistanceMeters),
			defaultStr(updatedSelectedTrack.Surface, "turf"),
			defaultStr(updatedSelectedTrack.Direction, "right"),
			defaultStr(updatedSelectedTrack.GroundCondition, "firm"),
			defaultStr(updatedSelectedTrack.Weather, "sunny"),
			defaultStr(updatedSelectedTrack.Season, "spring"),
		)
	}

	if nextActiveUserID != "" {
		var slug, tournTitle string
		if err := tx.QueryRow(ctx, `SELECT slug, title FROM tournaments WHERE id = $1`, tournamentID).Scan(&slug, &tournTitle); err == nil {
			insertDraftNotificationTx(ctx, tx, nextActiveUserID, tournamentID,
				fmt.Sprintf("[%s] Your Turn (%s)!", tournTitle, strings.ToUpper(nextActionLabel)),
				fmt.Sprintf("%s locked in %s. You have %ds to make your %s.", partName, pick.PickedItem, turnSec, nextActionLabel),
				slug,
			)
		}
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "draft.pick_recorded",
		ResourceType:   "draft_pick",
		ResourceID:     pick.ID,
		AfterState: map[string]any{
			"pick_number":    pick.PickNumber,
			"action_type":    pick.ActionType,
			"participant_id": participantID,
			"picked_item":    pick.PickedItem,
			"uma_game_id":    pick.UmaGameID,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return DraftPick{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return DraftPick{}, err
	}
	return pick, nil
}

func (r *Repository) undoLastDraftPick(
	ctx context.Context,
	orgID, tournamentID, actorUserID, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ds DraftSession
	var rawOrder []byte
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, format_style, pre_bans_per_player, picks_per_player, post_bans_per_player, turn_order
		   FROM draft_sessions WHERE tournament_id = $1 AND organization_id = $2 FOR UPDATE`,
		tournamentID, orgID,
	).Scan(&ds.ID, &ds.FormatStyle, &ds.PreBansPerPlayer, &ds.PicksPerPlayer, &ds.PostBansPerPlayer, &rawOrder)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	var lastID, lastItem string
	var lastNo int
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, pick_number, picked_item FROM draft_picks WHERE draft_session_id = $1 ORDER BY pick_number DESC LIMIT 1`,
		ds.ID,
	).Scan(&lastID, &lastNo, &lastItem)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: no draft actions to undo", ErrInvalidState)
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM draft_picks WHERE id = $1`, lastID); err != nil {
		return err
	}

	var remaining int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM draft_picks WHERE draft_session_id = $1`, ds.ID).Scan(&remaining); err != nil {
		return err
	}

	_ = json.Unmarshal(rawOrder, &ds.TurnOrder)
	orderIDs := make([]string, 0, len(ds.TurnOrder))
	for _, entry := range ds.TurnOrder {
		orderIDs = append(orderIDs, entry.ParticipantID)
	}
	nextPhase := "snake_pick"
	nextRound := 1
	if ds.FormatStyle == "umadrafter" && len(orderIDs) > 0 {
		turn := ComputeUmaDrafterTurn(orderIDs, ds.PreBansPerPlayer, ds.PicksPerPlayer, ds.PostBansPerPlayer, remaining)
		nextPhase = turn.Phase
		if turn.RoundNumber > 0 {
			nextRound = turn.RoundNumber
		}
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE draft_sessions
		    SET status = 'in_progress',
		        current_phase = $2,
		        current_round = $3,
		        current_pick_no = GREATEST(1, $4),
		        updated_at = NOW()
		  WHERE id = $1`,
		ds.ID, nextPhase, nextRound, lastNo,
	); err != nil {
		return err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "draft.pick_undone",
		ResourceType:   "draft_session",
		ResourceID:     ds.ID,
		BeforeState:    map[string]any{"undone_pick_number": lastNo, "picked_item": lastItem},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *Repository) completeDraftSession(
	ctx context.Context,
	orgID, tournamentID, actorUserID, requestID string,
	ip *netip.Addr,
) (DraftSession, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return DraftSession{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ds DraftSession
	var rawOrder []byte
	err = tx.QueryRow(
		ctx,
		`UPDATE draft_sessions
		    SET status = 'completed', current_phase = 'completed', updated_at = NOW()
		  WHERE tournament_id = $1 AND organization_id = $2
		 RETURNING id::text, tournament_id::text, draft_mode, format_style, status, current_phase,
		           pre_bans_per_player, picks_per_player, post_bans_per_player, turn_order,
		           current_round, current_pick_no, created_at`,
		tournamentID, orgID,
	).Scan(
		&ds.ID, &ds.TournamentID, &ds.DraftMode, &ds.FormatStyle, &ds.Status, &ds.CurrentPhase,
		&ds.PreBansPerPlayer, &ds.PicksPerPlayer, &ds.PostBansPerPlayer, &rawOrder,
		&ds.CurrentRound, &ds.CurrentPickNo, &ds.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DraftSession{}, ErrNotFound
	}
	if err != nil {
		return DraftSession{}, err
	}
	_ = json.Unmarshal(rawOrder, &ds.TurnOrder)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "draft.completed",
		ResourceType:   "draft_session",
		ResourceID:     ds.ID,
		AfterState:     map[string]any{"status": "completed"},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return DraftSession{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return DraftSession{}, err
	}
	return ds, nil
}

func (r *Repository) generateSingleElimination(
	ctx context.Context,
	orgID, tournamentID, actorUserID, stageName string,
	racesPerMatch int,
	requestID string,
	ip *netip.Addr,
) (Stage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Stage{}, fmt.Errorf("begin generate bracket tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existingStages int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM stages WHERE tournament_id = $1`, tournamentID).Scan(&existingStages); err != nil {
		return Stage{}, err
	}
	if existingStages > 0 {
		return Stage{}, ErrStageAlreadyExists
	}

	// Ensure default scoring config exists for the tournament.
	if _, err := ensureScoringConfigTx(ctx, tx, orgID, tournamentID, actorUserID); err != nil {
		return Stage{}, err
	}

	// Read tournament mode and organizer-configured Individual race conditions.
	var compMode string
	var rawRaceCond []byte
	if err := tx.QueryRow(
		ctx,
		`SELECT competition_mode, race_conditions FROM tournaments WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID,
	).Scan(&compMode, &rawRaceCond); err != nil {
		return Stage{}, err
	}
	type raceCondJSON struct {
		TrackName       string `json:"track_name"`
		DistanceMeters  int    `json:"distance_meters"`
		Surface         string `json:"surface"`
		Direction       string `json:"direction"`
		GroundCondition string `json:"ground_condition"`
		Weather         string `json:"weather"`
		Season          string `json:"season"`
	}
	var tournRC struct {
		Default *raceCondJSON           `json:"default"`
		Rounds  map[string]raceCondJSON `json:"rounds"`
	}
	_ = json.Unmarshal(rawRaceCond, &tournRC)

	type entrant struct {
		id   string
		name string
	}
	var entrants []entrant
	if compMode == "team" {
		// In Team mode (max 6 teams), bracket slots represent Teams (backed by each Team Captain's participant_id).
		tRows, err := tx.Query(
			ctx,
			`SELECT p.id::text, tm.name
			   FROM teams tm
			   JOIN participants p ON p.team_id = tm.id AND p.user_id = tm.captain_user_id
			  WHERE tm.tournament_id = $1
			    AND tm.status NOT IN ('disbanded', 'disqualified')
			    AND p.status IN ('checked_in', 'confirmed', 'active')
			  ORDER BY p.seed_number ASC NULLS LAST, tm.created_at ASC`,
			tournamentID,
		)
		if err != nil {
			return Stage{}, err
		}
		for tRows.Next() {
			var e entrant
			if err := tRows.Scan(&e.id, &e.name); err != nil {
				tRows.Close()
				return Stage{}, err
			}
			entrants = append(entrants, e)
		}
		tRows.Close()
		if err := tRows.Err(); err != nil {
			return Stage{}, err
		}
	}

	if len(entrants) == 0 {
		// Individual mode (up to 64 players) or legacy fallback.
		rows, err := tx.Query(
			ctx,
			`SELECT id::text, display_name
			   FROM participants
			  WHERE tournament_id = $1
			    AND status IN ('checked_in', 'confirmed', 'active')
			  ORDER BY CASE WHEN status = 'checked_in' THEN 0 ELSE 1 END,
			           seed_number ASC NULLS LAST, created_at ASC`,
			tournamentID,
		)
		if err != nil {
			return Stage{}, err
		}
		for rows.Next() {
			var e entrant
			if err := rows.Scan(&e.id, &e.name); err != nil {
				rows.Close()
				return Stage{}, err
			}
			entrants = append(entrants, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return Stage{}, err
		}
	}
	if len(entrants) < 2 {
		return Stage{}, ErrInsufficientParticipants
	}

	// Assign sequential seeds to entrants.
	for i, e := range entrants {
		if _, err := tx.Exec(
			ctx,
			`UPDATE participants SET seed_number = $2, status = 'active', updated_at = NOW() WHERE id = $1`,
			e.id, i+1,
		); err != nil {
			return Stage{}, err
		}
	}

	var stage Stage
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO stages (tournament_id, organization_id, name, format_type, order_index, status)
		 VALUES ($1, $2, $3, 'single_elimination', 1, 'in_progress')
		 RETURNING id::text, name, format_type, order_index, status, created_at`,
		tournamentID, orgID, stageName,
	).Scan(&stage.ID, &stage.Name, &stage.FormatType, &stage.OrderIndex, &stage.Status, &stage.CreatedAt); err != nil {
		return Stage{}, fmt.Errorf("insert stage: %w", err)
	}

	// Compute power-of-2 bracket size (2, 4, 8, 16, 32, 64).
	bracketSize := 2
	for bracketSize < len(entrants) {
		bracketSize *= 2
	}
	totalRounds := int(math.Log2(float64(bracketSize)))

	resolveRoundRaceCond := func(round int) (track string, dist int, surface, dir, ground, weather, season string) {
		track, dist, surface, dir, ground, weather, season = "Tokyo", 2400, "turf", "left", "firm", "sunny", "spring"
		var chosen *raceCondJSON
		if tournRC.Rounds != nil {
			if rCfg, ok := tournRC.Rounds[strconv.Itoa(round)]; ok && rCfg.TrackName != "" {
				chosen = &rCfg
			}
		}
		if chosen == nil && tournRC.Default != nil && tournRC.Default.TrackName != "" {
			chosen = tournRC.Default
		}
		if chosen != nil {
			if chosen.TrackName != "" {
				track = chosen.TrackName
			}
			if chosen.DistanceMeters >= 1000 && chosen.DistanceMeters <= 4000 {
				dist = chosen.DistanceMeters
			}
			if chosen.Surface == "turf" || chosen.Surface == "dirt" {
				surface = chosen.Surface
			}
			if chosen.Direction == "right" || chosen.Direction == "left" || chosen.Direction == "straight" {
				dir = chosen.Direction
			}
			if chosen.GroundCondition == "firm" || chosen.GroundCondition == "good" || chosen.GroundCondition == "soft" || chosen.GroundCondition == "heavy" {
				ground = chosen.GroundCondition
			}
			if chosen.Weather == "sunny" || chosen.Weather == "cloudy" || chosen.Weather == "rainy" || chosen.Weather == "snowy" {
				weather = chosen.Weather
			}
			if chosen.Season == "spring" || chosen.Season == "summer" || chosen.Season == "autumn" || chosen.Season == "winter" {
				season = chosen.Season
			}
		}
		return
	}

	// Create matches from final round down to round 1 so next_match_id links are wired cleanly.
	roundMatchIDs := make([][]string, totalRounds+1)
	for round := totalRounds; round >= 1; round-- {
		matchCount := bracketSize / (1 << round)
		roundMatchIDs[round] = make([]string, matchCount)
		track, dist, surface, dir, ground, weather, season := resolveRoundRaceCond(round)
		for mIdx := 0; mIdx < matchCount; mIdx++ {
			var nextID *string
			if round < totalRounds {
				nid := roundMatchIDs[round+1][mIdx/2]
				nextID = &nid
			}
			title := fmt.Sprintf("Round %d · Match %d", round, mIdx+1)
			if round == totalRounds {
				title = "Grand Final"
			} else if round == totalRounds-1 && totalRounds >= 2 {
				title = fmt.Sprintf("Semifinal %d", mIdx+1)
			} else if round == totalRounds-2 && totalRounds >= 3 {
				title = fmt.Sprintf("Quarterfinal %d", mIdx+1)
			}

			var matchID string
			if err := tx.QueryRow(
				ctx,
				`INSERT INTO matches (stage_id, tournament_id, organization_id, round_number, match_number, title, status, required_races, next_match_id)
				 VALUES ($1, $2, $3, $4, $5, $6, 'scheduled', $7, $8)
				 RETURNING id::text`,
				stage.ID, tournamentID, orgID, round, mIdx+1, title, racesPerMatch, nextID,
			).Scan(&matchID); err != nil {
				return Stage{}, fmt.Errorf("insert bracket match r%d m%d: %w", round, mIdx+1, err)
			}
			roundMatchIDs[round][mIdx] = matchID

			// Create initial required races (1..racesPerMatch) per match with organizer preset conditions.
			for rNum := 1; rNum <= racesPerMatch; rNum++ {
				raceTitle := fmt.Sprintf("%s — Race %d", title, rNum)
				if _, err := tx.Exec(
					ctx,
					`INSERT INTO races (match_id, tournament_id, organization_id, race_number, title, track_name, distance_meters, surface, direction, ground_condition, weather, season)
					 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
					matchID, tournamentID, orgID, rNum, raceTitle, track, dist, surface, dir, ground, weather, season,
				); err != nil {
					return Stage{}, fmt.Errorf("insert initial race: %w", err)
				}
			}
		}
	}

	// Populate Round 1 using standard symmetric tournament seeding so top seeds receive automatic BYEs
	// and Seed 1 / Seed 2 sit on opposite sides (Left vs Right) meeting only in the Grand Final.
	seedOrder := StandardSeedOrder(bracketSize)
	round1Matches := roundMatchIDs[1]
	for mIdx, matchID := range round1Matches {
		seedA := seedOrder[mIdx*2] - 1
		seedB := seedOrder[mIdx*2+1] - 1
		var pA, pB *entrant
		if seedA < len(entrants) {
			pA = &entrants[seedA]
		}
		if seedB < len(entrants) {
			pB = &entrants[seedB]
		}
		if pA == nil && pB != nil {
			pA, pB = pB, nil
		}
		if pA != nil {
			if _, err := tx.Exec(
				ctx,
				`INSERT INTO match_participants (match_id, participant_id, slot_number) VALUES ($1, $2, 1)`,
				matchID, pA.id,
			); err != nil {
				return Stage{}, err
			}
		}
		if pB != nil {
			if _, err := tx.Exec(
				ctx,
				`INSERT INTO match_participants (match_id, participant_id, slot_number) VALUES ($1, $2, 2)`,
				matchID, pB.id,
			); err != nil {
				return Stage{}, err
			}
		}
		if pA != nil && pB != nil {
			if _, err := tx.Exec(ctx, `UPDATE matches SET status = 'ready', updated_at = NOW() WHERE id = $1`, matchID); err != nil {
				return Stage{}, err
			}
		} else if pA != nil && pB == nil {
			// Bye: mark completed with pA as winner and place pA into next match slot.
			if _, err := tx.Exec(
				ctx,
				`UPDATE matches SET status = 'completed', winner_participant_id = $2, updated_at = NOW() WHERE id = $1`,
				matchID, pA.id,
			); err != nil {
				return Stage{}, err
			}
			if totalRounds > 1 {
				nextMatchID := roundMatchIDs[2][mIdx/2]
				slot := (mIdx % 2) + 1
				if _, err := tx.Exec(
					ctx,
					`INSERT INTO match_participants (match_id, participant_id, slot_number) VALUES ($1, $2, $3)
					 ON CONFLICT (match_id, slot_number) DO UPDATE SET participant_id = EXCLUDED.participant_id`,
					nextMatchID, pA.id, slot,
				); err != nil {
					return Stage{}, err
				}
			}
		}
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "competition.single_elimination_generated",
		ResourceType:   "stage",
		ResourceID:     stage.ID,
		AfterState: map[string]any{
			"entrants":        len(entrants),
			"bracket_size":    bracketSize,
			"races_per_match": racesPerMatch,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return Stage{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Stage{}, err
	}
	return stage, nil
}

func (r *Repository) addRaceToMatch(
	ctx context.Context,
	orgID, tournamentID, matchID, actorUserID string,
	title, trackName string,
	distanceMeters int,
	surface, weather, season, requestID string,
	ip *netip.Addr,
) (Race, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Race{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentReq int
	if err := tx.QueryRow(
		ctx,
		`SELECT required_races FROM matches WHERE id = $1 AND tournament_id = $2 AND organization_id = $3 FOR UPDATE`,
		matchID, tournamentID, orgID,
	).Scan(&currentReq); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Race{}, ErrNotFound
		}
		return Race{}, err
	}

	var maxNum int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(race_number), 0) FROM races WHERE match_id = $1`, matchID).Scan(&maxNum); err != nil {
		return Race{}, err
	}
	nextNum := maxNum + 1
	if strings.TrimSpace(title) == "" {
		title = fmt.Sprintf("Race %d (%s %dm)", nextNum, trackName, distanceMeters)
	}

	var race Race
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO races (match_id, tournament_id, organization_id, race_number, title, track_name, distance_meters, surface, weather, season, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'ready')
		 RETURNING id::text, match_id::text, race_number, title, track_name, distance_meters, surface, weather, season, status`,
		matchID, tournamentID, orgID, nextNum, title, trackName, distanceMeters, surface, weather, season,
	).Scan(
		&race.ID, &race.MatchID, &race.RaceNumber, &race.Title,
		&race.TrackName, &race.DistanceMeters, &race.Surface, &race.Weather, &race.Season, &race.Status,
	); err != nil {
		return Race{}, fmt.Errorf("insert race: %w", err)
	}

	if nextNum > currentReq {
		if _, err := tx.Exec(ctx, `UPDATE matches SET required_races = $2, updated_at = NOW() WHERE id = $1`, matchID, nextNum); err != nil {
			return Race{}, err
		}
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "race.created",
		ResourceType:   "race",
		ResourceID:     race.ID,
		AfterState:     map[string]any{"match_id": matchID, "race_number": nextNum, "track_name": trackName, "distance_meters": distanceMeters},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Race{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Race{}, err
	}
	return race, nil
}

func (r *Repository) submitRaceResult(
	ctx context.Context,
	orgID, tournamentID, raceID, actorUserID, evidenceURL, notes string,
	entries []RaceResultEntry,
	requestID string,
	ip *netip.Addr,
) (RaceResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return RaceResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var matchID string
	if err := tx.QueryRow(
		ctx,
		`SELECT match_id::text FROM races WHERE id = $1 AND tournament_id = $2 AND organization_id = $3 FOR UPDATE`,
		raceID, tournamentID, orgID,
	).Scan(&matchID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RaceResult{}, ErrNotFound
		}
		return RaceResult{}, err
	}

	var maxVer int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM race_results WHERE race_id = $1`, raceID).Scan(&maxVer); err != nil {
		return RaceResult{}, err
	}
	nextVer := maxVer + 1

	var res RaceResult
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO race_results (race_id, tournament_id, organization_id, version, result_status, verification_status, evidence_url, notes, submitted_by)
		 VALUES ($1, $2, $3, $4, 'submitted', 'pending', $5, $6, $7)
		 RETURNING id::text, race_id::text, version, result_status, verification_status, evidence_url, notes, submitted_by::text, submitted_at`,
		raceID, tournamentID, orgID, nextVer, evidenceURL, notes, actorUserID,
	).Scan(
		&res.ID, &res.RaceID, &res.Version, &res.ResultStatus,
		&res.VerificationStatus, &res.EvidenceURL, &res.Notes, &res.SubmittedBy, &res.SubmittedAt,
	); err != nil {
		return RaceResult{}, fmt.Errorf("insert race result: %w", err)
	}

	for _, e := range entries {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO race_result_entries (race_result_id, participant_id, placement, finish_time, bonus_points, penalty_points, participation_points)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			res.ID, e.ParticipantID, e.Placement, e.FinishTime, e.BonusPoints, e.PenaltyPoints, e.ParticipationPoints,
		); err != nil {
			return RaceResult{}, fmt.Errorf("insert race result entry: %w", err)
		}
	}
	res.Entries = entries

	if _, err := tx.Exec(ctx, `UPDATE races SET status = 'result_submitted', updated_at = NOW() WHERE id = $1`, raceID); err != nil {
		return RaceResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE matches SET status = 'awaiting_verification', updated_at = NOW() WHERE id = $1 AND status <> 'completed'`, matchID); err != nil {
		return RaceResult{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "race_result.submitted",
		ResourceType:   "race_result",
		ResourceID:     res.ID,
		AfterState:     map[string]any{"race_id": raceID, "version": nextVer, "entries": len(entries)},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return RaceResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return RaceResult{}, err
	}
	return res, nil
}

func (r *Repository) verifyRaceResult(
	ctx context.Context,
	orgID, tournamentID, resultID, verifierUserID, decision, reason, requestID string,
	ip *netip.Addr,
) (RaceResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return RaceResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var res RaceResult
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, race_id::text, version, result_status, verification_status,
		        evidence_url, notes, submitted_by::text, submitted_at
		   FROM race_results
		  WHERE id = $1 AND tournament_id = $2 AND organization_id = $3
		  FOR UPDATE`,
		resultID, tournamentID, orgID,
	).Scan(
		&res.ID, &res.RaceID, &res.Version, &res.ResultStatus, &res.VerificationStatus,
		&res.EvidenceURL, &res.Notes, &res.SubmittedBy, &res.SubmittedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return RaceResult{}, ErrNotFound
		}
		return RaceResult{}, err
	}

	// Separation of Duties: reject self-verification strictly in backend!
	if res.SubmittedBy == verifierUserID {
		return RaceResult{}, ErrSelfVerificationForbidden
	}
	if res.VerificationStatus != "pending" {
		return RaceResult{}, fmt.Errorf("%w: result verification status is already %s", ErrInvalidState, res.VerificationStatus)
	}

	if err := tx.QueryRow(
		ctx,
		`UPDATE race_results
		    SET verification_status = $2,
		        verified_by = $3,
		        verification_reason = $4,
		        verified_at = NOW()
		  WHERE id = $1
		 RETURNING verification_status, verified_by::text, verification_reason, verified_at`,
		resultID, decision, verifierUserID, reason,
	).Scan(&res.VerificationStatus, &res.VerifiedBy, &res.VerificationReason, &res.VerifiedAt); err != nil {
		return RaceResult{}, err
	}

	if decision == "rejected" {
		if _, err := tx.Exec(ctx, `UPDATE races SET status = 'disputed', updated_at = NOW() WHERE id = $1`, res.RaceID); err != nil {
			return RaceResult{}, err
		}
	} else {
		// Supersede any previously approved version on this race (preserve history, never delete).
		if _, err := tx.Exec(
			ctx,
			`UPDATE race_results SET result_status = 'superseded' WHERE race_id = $1 AND id <> $2 AND result_status = 'submitted'`,
			res.RaceID, res.ID,
		); err != nil {
			return RaceResult{}, err
		}
		if _, err := tx.Exec(
			ctx,
			`UPDATE score_entries SET is_active = FALSE WHERE race_id = $1 AND race_result_id <> $2 AND is_active = TRUE`,
			res.RaceID, res.ID,
		); err != nil {
			return RaceResult{}, err
		}

		if _, err := tx.Exec(ctx, `UPDATE races SET status = 'verified', updated_at = NOW() WHERE id = $1`, res.RaceID); err != nil {
			return RaceResult{}, err
		}

		if err := scoreAndRecomputeTx(ctx, tx, orgID, tournamentID, res.RaceID, res.ID, verifierUserID); err != nil {
			return RaceResult{}, err
		}
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &verifierUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "race_result." + decision,
		ResourceType:   "race_result",
		ResourceID:     res.ID,
		Reason:         reason,
		AfterState:     map[string]any{"race_id": res.RaceID, "version": res.Version, "verification_status": decision},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return RaceResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return RaceResult{}, err
	}
	return res, nil
}

func (r *Repository) correctVerifiedResult(
	ctx context.Context,
	orgID, tournamentID, oldResultID, actorUserID, correctionReason, evidenceURL string,
	entries []RaceResultEntry,
	requestID string,
	ip *netip.Addr,
) (CorrectionOutcome, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return CorrectionOutcome{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var raceID string
	var oldVersion int
	var oldVerStatus string
	err = tx.QueryRow(
		ctx,
		`SELECT race_id::text, version, verification_status
		   FROM race_results
		  WHERE id = $1 AND tournament_id = $2 AND organization_id = $3
		  FOR UPDATE`,
		oldResultID, tournamentID, orgID,
	).Scan(&raceID, &oldVersion, &oldVerStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CorrectionOutcome{}, ErrNotFound
		}
		return CorrectionOutcome{}, err
	}
	if oldVerStatus != "approved" {
		return CorrectionOutcome{}, fmt.Errorf("%w: only approved results can be corrected", ErrInvalidState)
	}

	// Mark prior version superseded (NEVER delete history!).
	if _, err := tx.Exec(ctx, `UPDATE race_results SET result_status = 'superseded' WHERE id = $1`, oldResultID); err != nil {
		return CorrectionOutcome{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE score_entries SET is_active = FALSE WHERE race_result_id = $1`, oldResultID); err != nil {
		return CorrectionOutcome{}, err
	}

	var maxVer int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM race_results WHERE race_id = $1`, raceID).Scan(&maxVer); err != nil {
		return CorrectionOutcome{}, err
	}
	newVersion := maxVer + 1

	var newRes RaceResult
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO race_results (
			race_id, tournament_id, organization_id, version, result_status, verification_status,
			evidence_url, submitted_by, verified_by, verification_reason, verified_at, correction_reason
		) VALUES ($1, $2, $3, $4, 'submitted', 'approved', $5, $6, $6, $7, NOW(), $7)
		 RETURNING id::text, race_id::text, version, result_status, verification_status,
		           evidence_url, submitted_by::text, submitted_at, verified_by::text,
		           verification_reason, verified_at, correction_reason`,
		raceID, tournamentID, orgID, newVersion, evidenceURL, actorUserID, correctionReason,
	).Scan(
		&newRes.ID, &newRes.RaceID, &newRes.Version, &newRes.ResultStatus, &newRes.VerificationStatus,
		&newRes.EvidenceURL, &newRes.SubmittedBy, &newRes.SubmittedAt, &newRes.VerifiedBy,
		&newRes.VerificationReason, &newRes.VerifiedAt, &newRes.CorrectionReason,
	); err != nil {
		return CorrectionOutcome{}, fmt.Errorf("insert corrected race result: %w", err)
	}

	for _, e := range entries {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO race_result_entries (race_result_id, participant_id, placement, finish_time, bonus_points, penalty_points, participation_points)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			newRes.ID, e.ParticipantID, e.Placement, e.FinishTime, e.BonusPoints, e.PenaltyPoints, e.ParticipationPoints,
		); err != nil {
			return CorrectionOutcome{}, err
		}
	}
	newRes.Entries = entries

	// Check whether downstream advancement has already occurred for this match.
	var nextMatchID *string
	var matchStatus string
	if err := tx.QueryRow(
		ctx,
		`SELECT m.next_match_id::text, m.status FROM races r JOIN matches m ON m.id = r.match_id WHERE r.id = $1`,
		raceID,
	).Scan(&nextMatchID, &matchStatus); err != nil {
		return CorrectionOutcome{}, err
	}
	advancementWarning := matchStatus == "completed" && nextMatchID != nil

	if err := scoreAndRecomputeTx(ctx, tx, orgID, tournamentID, raceID, newRes.ID, actorUserID); err != nil {
		return CorrectionOutcome{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "race_result.corrected",
		ResourceType:   "race_result",
		ResourceID:     newRes.ID,
		Reason:         correctionReason,
		BeforeState:    map[string]any{"superseded_result_id": oldResultID, "version": oldVersion},
		AfterState:     map[string]any{"new_result_id": newRes.ID, "version": newVersion, "advancement_impact_warning": advancementWarning},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return CorrectionOutcome{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return CorrectionOutcome{}, err
	}
	return CorrectionOutcome{
		Result:                   newRes,
		AdvancementImpactWarning: advancementWarning,
	}, nil
}

func (r *Repository) upsertScoringConfig(
	ctx context.Context,
	orgID, tournamentID, actorUserID, teamAggregation string,
	teamTopN *int,
	placementPoints map[string]float64,
	participationPoint float64,
	reason string,
	hasElevatedPerm bool,
	requestID string,
	ip *netip.Addr,
) (ScoringConfig, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ScoringConfig{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM tournaments WHERE id = $1 AND organization_id = $2`, tournamentID, orgID).Scan(&tStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ScoringConfig{}, ErrNotFound
		}
		return ScoringConfig{}, err
	}

	isLocked := tStatus == "in_progress" || tStatus == "completed" || tStatus == "archived"
	if isLocked && (!hasElevatedPerm || len(strings.TrimSpace(reason)) < 3) {
		return ScoringConfig{}, ErrScoringLocked
	}

	var cfgID string
	var nextVersion int
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, active_version + 1 FROM scoring_configs WHERE tournament_id = $1 FOR UPDATE`,
		tournamentID,
	).Scan(&cfgID, &nextVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		nextVersion = 1
		if err := tx.QueryRow(
			ctx,
			`INSERT INTO scoring_configs (tournament_id, organization_id, team_aggregation, team_top_n, is_locked, active_version)
			 VALUES ($1, $2, $3, $4, $5, 1)
			 RETURNING id::text`,
			tournamentID, orgID, teamAggregation, teamTopN, isLocked,
		).Scan(&cfgID); err != nil {
			return ScoringConfig{}, err
		}
	} else if err != nil {
		return ScoringConfig{}, err
	} else {
		if _, err := tx.Exec(
			ctx,
			`UPDATE scoring_configs
			    SET team_aggregation = $2, team_top_n = $3, is_locked = $4, active_version = $5, updated_at = NOW()
			  WHERE id = $1`,
			cfgID, teamAggregation, teamTopN, isLocked, nextVersion,
		); err != nil {
			return ScoringConfig{}, err
		}
	}

	ppJSON, err := json.Marshal(placementPoints)
	if err != nil {
		return ScoringConfig{}, err
	}
	if _, err := tx.Exec(
		ctx,
		`INSERT INTO scoring_rule_versions (scoring_config_id, tournament_id, version, placement_points, participation_point, reason, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		cfgID, tournamentID, nextVersion, ppJSON, participationPoint, reason, actorUserID,
	); err != nil {
		return ScoringConfig{}, err
	}

	// Recompute standings if team aggregation policy changed.
	if err := recomputeStandingsTx(ctx, tx, tournamentID); err != nil {
		return ScoringConfig{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "scoring_config.updated",
		ResourceType:   "scoring_config",
		ResourceID:     cfgID,
		Reason:         reason,
		AfterState: map[string]any{
			"version":          nextVersion,
			"team_aggregation": teamAggregation,
			"team_top_n":       teamTopN,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return ScoringConfig{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return ScoringConfig{}, err
	}

	return ScoringConfig{
		ID:                 cfgID,
		TeamAggregation:    teamAggregation,
		TeamTopN:           teamTopN,
		IsLocked:           isLocked,
		ActiveVersion:      nextVersion,
		PlacementPoints:    placementPoints,
		ParticipationPoint: participationPoint,
	}, nil
}

func ensureScoringConfigTx(ctx context.Context, tx pgx.Tx, orgID, tournamentID, actorUserID string) (string, error) {
	var versionID string
	err := tx.QueryRow(
		ctx,
		`SELECT v.id::text
		   FROM scoring_configs c
		   JOIN scoring_rule_versions v ON v.scoring_config_id = c.id AND v.version = c.active_version
		  WHERE c.tournament_id = $1`,
		tournamentID,
	).Scan(&versionID)
	if err == nil {
		return versionID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}

	var cfgID string
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO scoring_configs (tournament_id, organization_id, team_aggregation, active_version)
		 VALUES ($1, $2, 'all_members', 1)
		 ON CONFLICT (tournament_id) DO UPDATE SET updated_at = NOW()
		 RETURNING id::text`,
		tournamentID, orgID,
	).Scan(&cfgID); err != nil {
		return "", err
	}

	ppJSON, _ := json.Marshal(DefaultPlacementPoints())
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO scoring_rule_versions (scoring_config_id, tournament_id, version, placement_points, participation_point, reason, created_by)
		 VALUES ($1, $2, 1, $3, 0, 'default placement scoring', $4)
		 ON CONFLICT (scoring_config_id, version) DO UPDATE SET reason = EXCLUDED.reason
		 RETURNING id::text`,
		cfgID, tournamentID, ppJSON, actorUserID,
	).Scan(&versionID); err != nil {
		return "", err
	}
	return versionID, nil
}

func scoreAndRecomputeTx(ctx context.Context, tx pgx.Tx, orgID, tournamentID, raceID, raceResultID, actorUserID string) error {
	ruleVersionID, err := ensureScoringConfigTx(ctx, tx, orgID, tournamentID, actorUserID)
	if err != nil {
		return err
	}

	var rawPlacement []byte
	var defaultPart float64
	if err := tx.QueryRow(
		ctx,
		`SELECT placement_points, participation_point::float8 FROM scoring_rule_versions WHERE id = $1`,
		ruleVersionID,
	).Scan(&rawPlacement, &defaultPart); err != nil {
		return err
	}
	placementMap := DefaultPlacementPoints()
	_ = json.Unmarshal(rawPlacement, &placementMap)

	rows, err := tx.Query(
		ctx,
		`SELECT participant_id::text, placement, bonus_points::float8, penalty_points::float8, participation_points::float8
		   FROM race_result_entries
		  WHERE race_result_id = $1`,
		raceResultID,
	)
	if err != nil {
		return err
	}
	type entryRow struct {
		partID string
		place  int
		bonus  float64
		pen    float64
		part   float64
	}
	var entries []entryRow
	for rows.Next() {
		var er entryRow
		if err := rows.Scan(&er.partID, &er.place, &er.bonus, &er.pen, &er.part); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, er)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// Idempotent upsert keyed by (race_result_id, participant_id, scoring_rule_version_id).
	for _, er := range entries {
		calc := ComputeRaceEntryScore(er.place, placementMap, defaultPart, er.bonus, er.part, er.pen)
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO score_entries (
				tournament_id, race_id, race_result_id, scoring_rule_version_id, participant_id,
				placement, placement_points, bonus_points, participation_points, penalty_points, total_points, is_active
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,TRUE)
			ON CONFLICT (race_result_id, participant_id, scoring_rule_version_id)
			DO UPDATE SET
				placement_points = EXCLUDED.placement_points,
				bonus_points = EXCLUDED.bonus_points,
				participation_points = EXCLUDED.participation_points,
				penalty_points = EXCLUDED.penalty_points,
				total_points = EXCLUDED.total_points,
				is_active = TRUE,
				calculated_at = NOW()`,
			tournamentID, raceID, raceResultID, ruleVersionID, er.partID,
			er.place, calc.PlacementPoints, calc.BonusPoints, calc.ParticipationPoints, calc.PenaltyPoints, calc.TotalPoints,
		); err != nil {
			return fmt.Errorf("upsert score_entry: %w", err)
		}
	}

	if err := recomputeStandingsTx(ctx, tx, tournamentID); err != nil {
		return err
	}

	// Evaluate match completion & Single Elimination advancement (ONLY when all required races are verified!).
	return evaluateMatchCompletionTx(ctx, tx, raceID)
}

func recomputeStandingsTx(ctx context.Context, tx pgx.Tx, tournamentID string) error {
	var teamAgg string
	var teamTopN *int
	err := tx.QueryRow(
		ctx,
		`SELECT team_aggregation, team_top_n FROM scoring_configs WHERE tournament_id = $1`,
		tournamentID,
	).Scan(&teamAgg, &teamTopN)
	if errors.Is(err, pgx.ErrNoRows) {
		teamAgg = "all_members"
	} else if err != nil {
		return err
	}

	rows, err := tx.Query(
		ctx,
		`SELECT se.participant_id::text, p.display_name, p.team_id::text, COALESCE(t.name, ''),
		        se.placement, se.total_points::float8
		   FROM score_entries se
		   JOIN participants p ON p.id = se.participant_id
		   LEFT JOIN teams t ON t.id = p.team_id
		  WHERE se.tournament_id = $1 AND se.is_active = TRUE`,
		tournamentID,
	)
	if err != nil {
		return err
	}
	var verified []VerifiedScoreRow
	for rows.Next() {
		var vr VerifiedScoreRow
		if err := rows.Scan(&vr.ParticipantID, &vr.DisplayName, &vr.TeamID, &vr.TeamName, &vr.Placement, &vr.TotalPoints); err != nil {
			rows.Close()
			return err
		}
		verified = append(verified, vr)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	indStandings := ComputeIndividualStandings(verified)
	topN := 0
	if teamTopN != nil {
		topN = *teamTopN
	}
	teamStandings := ComputeTeamStandings(verified, teamAgg, topN)

	if _, err := tx.Exec(ctx, `DELETE FROM standings WHERE tournament_id = $1`, tournamentID); err != nil {
		return err
	}

	for _, s := range indStandings {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO standings (tournament_id, standing_type, participant_id, display_name, rank, total_points, races_counted, first_places, is_unresolved_tie)
			 VALUES ($1, 'individual', $2, $3, $4, $5, $6, $7, $8)`,
			tournamentID, s.ParticipantID, s.DisplayName, s.Rank, s.TotalPoints, s.RacesCounted, s.FirstPlaces, s.IsUnresolvedTie,
		); err != nil {
			return err
		}
	}

	for _, s := range teamStandings {
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO standings (tournament_id, standing_type, team_id, display_name, rank, total_points, races_counted, first_places, is_unresolved_tie)
			 VALUES ($1, 'team', $2, $3, $4, $5, $6, $7, $8)`,
			tournamentID, s.TeamID, s.DisplayName, s.Rank, s.TotalPoints, s.RacesCounted, s.FirstPlaces, s.IsUnresolvedTie,
		); err != nil {
			return err
		}
	}

	return nil
}

func evaluateMatchCompletionTx(ctx context.Context, tx pgx.Tx, raceID string) error {
	var matchID string
	var requiredRaces, matchNumber int
	var nextMatchID *string
	if err := tx.QueryRow(
		ctx,
		`SELECT m.id::text, m.required_races, m.match_number, m.next_match_id::text
		   FROM races r JOIN matches m ON m.id = r.match_id
		  WHERE r.id = $1`,
		raceID,
	).Scan(&matchID, &requiredRaces, &matchNumber, &nextMatchID); err != nil {
		return err
	}

	var verifiedRaces int
	if err := tx.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM races WHERE match_id = $1 AND status = 'verified'`,
		matchID,
	).Scan(&verifiedRaces); err != nil {
		return err
	}

	// Match CANNOT complete until all required races have verified results!
	if verifiedRaces < requiredRaces {
		_, err := tx.Exec(ctx, `UPDATE matches SET status = 'in_progress', updated_at = NOW() WHERE id = $1`, matchID)
		return err
	}

	// Pick top scorer across verified races in this match.
	var winnerID string
	err := tx.QueryRow(
		ctx,
		`SELECT se.participant_id::text
		   FROM score_entries se
		   JOIN races r ON r.id = se.race_id
		  WHERE r.match_id = $1 AND se.is_active = TRUE
		  GROUP BY se.participant_id
		  ORDER BY SUM(se.total_points) DESC,
		           COUNT(*) FILTER (WHERE se.placement = 1) DESC,
		           MIN(se.placement) ASC
		  LIMIT 1`,
		matchID,
	).Scan(&winnerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE matches SET status = 'completed', winner_participant_id = $2, updated_at = NOW() WHERE id = $1`,
		matchID, winnerID,
	); err != nil {
		return err
	}

	// Advance winner into next Single Elimination match slot.
	if nextMatchID != nil {
		slot := ((matchNumber - 1) % 2) + 1
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO match_participants (match_id, participant_id, slot_number)
			 VALUES ($1, $2, $3)
			 ON CONFLICT (match_id, slot_number) DO UPDATE SET participant_id = EXCLUDED.participant_id`,
			*nextMatchID, winnerID, slot,
		); err != nil {
			return err
		}
		var filled int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM match_participants WHERE match_id = $1`, *nextMatchID).Scan(&filled); err == nil && filled >= 2 {
			_, _ = tx.Exec(ctx, `UPDATE matches SET status = 'ready', updated_at = NOW() WHERE id = $1 AND status = 'scheduled'`, *nextMatchID)
		}
	}
	return nil
}

func (r *Repository) getCompetitionSnapshot(ctx context.Context, tournamentID string, includeInternalResults bool) (CompetitionSnapshot, error) {
	snap := CompetitionSnapshot{
		DraftPicks:          []DraftPick{},
		Stages:              []Stage{},
		Matches:             []Match{},
		IndividualStandings: []Standing{},
		TeamStandings:       []Standing{},
	}

	// Draft sessions (global + per-match) and picks
	dsRows, err := r.pool.Query(
		ctx,
		`SELECT id::text, tournament_id::text, match_id::text, draft_scope, draft_mode, format_style, status, current_phase,
		        include_track_draft, track_bans_per_team, track_pool, selected_track,
		        pre_bans_per_player, picks_per_player, post_bans_per_player,
		        turn_seconds, turn_started_at, turn_deadline_at, paused_remaining_seconds,
		        turn_order, current_round, current_pick_no, created_at
		   FROM draft_sessions
		  WHERE tournament_id = $1
		  ORDER BY CASE WHEN match_id IS NULL THEN 0 ELSE 1 END, created_at ASC`,
		tournamentID,
	)
	if err == nil {
		now := time.Now().UTC()
		for dsRows.Next() {
			var ds DraftSession
			var rawOrder, rawPool, rawSelTrack []byte
			if scanErr := dsRows.Scan(
				&ds.ID, &ds.TournamentID, &ds.MatchID, &ds.DraftScope, &ds.DraftMode, &ds.FormatStyle, &ds.Status, &ds.CurrentPhase,
				&ds.IncludeTrackDraft, &ds.TrackBansPerTeam, &rawPool, &rawSelTrack,
				&ds.PreBansPerPlayer, &ds.PicksPerPlayer, &ds.PostBansPerPlayer,
				&ds.TurnSeconds, &ds.TurnStartedAt, &ds.TurnDeadlineAt, &ds.PausedRemainingSeconds,
				&rawOrder, &ds.CurrentRound, &ds.CurrentPickNo, &ds.CreatedAt,
			); scanErr == nil {
				ds.ServerNow = now
				_ = json.Unmarshal(rawOrder, &ds.TurnOrder)
				_ = json.Unmarshal(rawPool, &ds.TrackPool)
				if len(rawSelTrack) > 0 && string(rawSelTrack) != "null" {
					var st DraftedTrackCondition
					if json.Unmarshal(rawSelTrack, &st) == nil && st.TrackName != "" {
						ds.SelectedTrack = &st
					}
				}
				if ds.TurnOrder == nil {
					ds.TurnOrder = []DraftTurnEntry{}
				}
				snap.DraftSessions = append(snap.DraftSessions, ds)
			}
		}
		dsRows.Close()

		pRows, err := r.pool.Query(
			ctx,
			`SELECT dp.id::text, dp.draft_session_id::text, dp.pick_number, dp.round_number, dp.action_type, dp.item_category,
			        dp.participant_id::text, dp.team_id::text, COALESCE(tm.name, p.display_name), dp.target_participant_id::text, dp.picked_item,
			        dp.umapyoi_chara_id, dp.uma_game_id, dp.uma_name_en, dp.uma_name_jp, dp.uma_thumb_img, dp.uma_color_main,
			        dp.metadata, dp.picked_by::text, dp.notes, dp.created_at
			   FROM draft_picks dp
			   JOIN participants p ON p.id = dp.participant_id
			   LEFT JOIN teams tm ON tm.id = COALESCE(dp.team_id, p.team_id)
			  WHERE dp.tournament_id = $1
			  ORDER BY dp.pick_number ASC`,
			tournamentID,
		)
		pickCounts := make(map[string]int)
		if err == nil {
			for pRows.Next() {
				var dp DraftPick
				var rawMeta []byte
				if scanErr := pRows.Scan(
					&dp.ID, &dp.DraftSessionID, &dp.PickNumber, &dp.RoundNumber, &dp.ActionType, &dp.ItemCategory,
					&dp.ParticipantID, &dp.TeamID, &dp.ParticipantName, &dp.TargetParticipantID, &dp.PickedItem,
					&dp.UmapyoiCharaID, &dp.UmaGameID, &dp.UmaNameEN, &dp.UmaNameJP, &dp.UmaThumbImg, &dp.UmaColorMain,
					&rawMeta, &dp.PickedBy, &dp.Notes, &dp.CreatedAt,
				); scanErr == nil {
					_ = json.Unmarshal(rawMeta, &dp.Metadata)
					snap.DraftPicks = append(snap.DraftPicks, dp)
					pickCounts[dp.DraftSessionID]++
				}
			}
			pRows.Close()
		}

		for i := range snap.DraftSessions {
			ds := &snap.DraftSessions[i]
			if ds.FormatStyle == "umadrafter" && len(ds.TurnOrder) > 0 {
				orderIDs := make([]string, 0, len(ds.TurnOrder))
				for _, entry := range ds.TurnOrder {
					orderIDs = append(orderIDs, entry.ParticipantID)
				}
				turn := ComputeTeamDraftTurn(orderIDs, ds.IncludeTrackDraft, ds.TrackBansPerTeam, ds.PreBansPerPlayer, ds.PicksPerPlayer, ds.PostBansPerPlayer, pickCounts[ds.ID])
				ds.CurrentTurn = &turn
			}
		}
		if len(snap.DraftSessions) > 0 {
			primary := snap.DraftSessions[0]
			snap.DraftSession = &primary
		}
	}

	// Stages
	sRows, err := r.pool.Query(
		ctx,
		`SELECT id::text, name, format_type, order_index, status, created_at
		   FROM stages WHERE tournament_id = $1 ORDER BY order_index ASC`,
		tournamentID,
	)
	if err != nil {
		return snap, err
	}
	for sRows.Next() {
		var st Stage
		if err := sRows.Scan(&st.ID, &st.Name, &st.FormatType, &st.OrderIndex, &st.Status, &st.CreatedAt); err != nil {
			sRows.Close()
			return snap, err
		}
		snap.Stages = append(snap.Stages, st)
	}
	sRows.Close()

	// Matches
	mRows, err := r.pool.Query(
		ctx,
		`SELECT id::text, stage_id::text, round_number, match_number, title, status,
		        required_races, winner_participant_id::text, next_match_id::text, scheduled_at
		   FROM matches WHERE tournament_id = $1 ORDER BY round_number ASC, match_number ASC`,
		tournamentID,
	)
	if err != nil {
		return snap, err
	}
	matchIdx := make(map[string]int)
	for mRows.Next() {
		var m Match
		m.Participants = []MatchParticipant{}
		m.Races = []Race{}
		if err := mRows.Scan(&m.ID, &m.StageID, &m.RoundNumber, &m.MatchNumber, &m.Title, &m.Status, &m.RequiredRaces, &m.WinnerParticipantID, &m.NextMatchID, &m.ScheduledAt); err != nil {
			mRows.Close()
			return snap, err
		}
		matchIdx[m.ID] = len(snap.Matches)
		snap.Matches = append(snap.Matches, m)
	}
	mRows.Close()

	// Match participants (includes seed_number and team_name for symmetric bracket rendering)
	mpRows, err := r.pool.Query(
		ctx,
		`SELECT mp.match_id::text, mp.participant_id::text,
		        COALESCE(NULLIF(tm.name, ''), p.display_name),
		        COALESCE(tm.name, ''), p.seed_number, mp.slot_number
		   FROM match_participants mp
		   JOIN matches m ON m.id = mp.match_id
		   JOIN participants p ON p.id = mp.participant_id
		   LEFT JOIN teams tm ON tm.id = p.team_id
		  WHERE m.tournament_id = $1
		  ORDER BY mp.slot_number ASC`,
		tournamentID,
	)
	if err == nil {
		for mpRows.Next() {
			var mid string
			var mp MatchParticipant
			if err := mpRows.Scan(&mid, &mp.ParticipantID, &mp.DisplayName, &mp.TeamName, &mp.SeedNumber, &mp.SlotNumber); err == nil {
				if idx, ok := matchIdx[mid]; ok {
					snap.Matches[idx].Participants = append(snap.Matches[idx].Participants, mp)
				}
			}
		}
		mpRows.Close()
	}

	// Races
	rRows, err := r.pool.Query(
		ctx,
		`SELECT id::text, match_id::text, race_number, title, track_name, distance_meters,
		        surface, direction, ground_condition, weather, season, status
		   FROM races WHERE tournament_id = $1 ORDER BY race_number ASC`,
		tournamentID,
	)
	if err == nil {
		for rRows.Next() {
			var rc Race
			if err := rRows.Scan(&rc.ID, &rc.MatchID, &rc.RaceNumber, &rc.Title, &rc.TrackName, &rc.DistanceMeters, &rc.Surface, &rc.Direction, &rc.GroundCondition, &rc.Weather, &rc.Season, &rc.Status); err == nil {
				if idx, ok := matchIdx[rc.MatchID]; ok {
					snap.Matches[idx].Races = append(snap.Matches[idx].Races, rc)
				}
			}
		}
		rRows.Close()
	}

	// Standings (verified only)
	stRows, err := r.pool.Query(
		ctx,
		`SELECT standing_type, participant_id::text, team_id::text, display_name, rank,
		        total_points::float8, races_counted, first_places, is_unresolved_tie, updated_at
		   FROM standings WHERE tournament_id = $1 ORDER BY rank ASC, display_name ASC`,
		tournamentID,
	)
	if err == nil {
		for stRows.Next() {
			var st Standing
			if err := stRows.Scan(&st.StandingType, &st.ParticipantID, &st.TeamID, &st.DisplayName, &st.Rank, &st.TotalPoints, &st.RacesCounted, &st.FirstPlaces, &st.IsUnresolvedTie, &st.UpdatedAt); err == nil {
				if st.StandingType == "team" {
					snap.TeamStandings = append(snap.TeamStandings, st)
				} else {
					snap.IndividualStandings = append(snap.IndividualStandings, st)
				}
			}
		}
		stRows.Close()
	}

	if includeInternalResults {
		snap.Results = []RaceResult{}
		resRows, err := r.pool.Query(
			ctx,
			`SELECT rr.id::text, rr.race_id::text, r.title, rr.version, rr.result_status,
			        rr.verification_status, rr.evidence_url, rr.notes, rr.submitted_by::text,
			        u.display_name, rr.submitted_at, rr.verified_by::text, rr.verification_reason,
			        rr.verified_at, rr.correction_reason
			   FROM race_results rr
			   JOIN races r ON r.id = rr.race_id
			   JOIN users u ON u.id = rr.submitted_by
			  WHERE rr.tournament_id = $1
			  ORDER BY rr.created_at DESC`,
			tournamentID,
		)
		if err == nil {
			resIdx := make(map[string]int)
			for resRows.Next() {
				var rr RaceResult
				rr.Entries = []RaceResultEntry{}
				if err := resRows.Scan(
					&rr.ID, &rr.RaceID, &rr.RaceTitle, &rr.Version, &rr.ResultStatus,
					&rr.VerificationStatus, &rr.EvidenceURL, &rr.Notes, &rr.SubmittedBy,
					&rr.SubmittedByName, &rr.SubmittedAt, &rr.VerifiedBy, &rr.VerificationReason,
					&rr.VerifiedAt, &rr.CorrectionReason,
				); err == nil {
					resIdx[rr.ID] = len(snap.Results)
					snap.Results = append(snap.Results, rr)
				}
			}
			resRows.Close()

			eRows, err := r.pool.Query(
				ctx,
				`SELECT e.race_result_id::text, e.participant_id::text, p.display_name, e.placement,
				        e.finish_time, e.bonus_points::float8, e.penalty_points::float8, e.participation_points::float8
				   FROM race_result_entries e
				   JOIN race_results rr ON rr.id = e.race_result_id
				   JOIN participants p ON p.id = e.participant_id
				  WHERE rr.tournament_id = $1
				  ORDER BY e.placement ASC`,
				tournamentID,
			)
			if err == nil {
				for eRows.Next() {
					var rrid string
					var re RaceResultEntry
					if err := eRows.Scan(&rrid, &re.ParticipantID, &re.DisplayName, &re.Placement, &re.FinishTime, &re.BonusPoints, &re.PenaltyPoints, &re.ParticipationPoints); err == nil {
						if idx, ok := resIdx[rrid]; ok {
							snap.Results[idx].Entries = append(snap.Results[idx].Entries, re)
						}
					}
				}
				eRows.Close()
			}
		}

		// Scoring config
		var sc ScoringConfig
		var rawPP []byte
		err = r.pool.QueryRow(
			ctx,
			`SELECT c.id::text, c.team_aggregation, c.team_top_n, c.is_locked, c.active_version,
			        v.placement_points, v.participation_point::float8
			   FROM scoring_configs c
			   JOIN scoring_rule_versions v ON v.scoring_config_id = c.id AND v.version = c.active_version
			  WHERE c.tournament_id = $1`,
			tournamentID,
		).Scan(&sc.ID, &sc.TeamAggregation, &sc.TeamTopN, &sc.IsLocked, &sc.ActiveVersion, &rawPP, &sc.ParticipationPoint)
		if err == nil {
			sc.PlacementPoints = DefaultPlacementPoints()
			_ = json.Unmarshal(rawPP, &sc.PlacementPoints)
			snap.ScoringConfig = &sc
		}
	}

	return snap, nil
}
