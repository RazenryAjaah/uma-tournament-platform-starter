package competition

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/umapyoi"
)

func (r *Repository) pauseDraftSession(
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
	var deadline *time.Time
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, tournament_id::text, draft_mode, format_style, status, current_phase,
		        pre_bans_per_player, picks_per_player, post_bans_per_player, turn_seconds,
		        turn_started_at, turn_deadline_at, turn_order, current_round, current_pick_no, created_at
		   FROM draft_sessions
		  WHERE tournament_id = $1 AND organization_id = $2
		  FOR UPDATE`,
		tournamentID, orgID,
	).Scan(
		&ds.ID, &ds.TournamentID, &ds.DraftMode, &ds.FormatStyle, &ds.Status, &ds.CurrentPhase,
		&ds.PreBansPerPlayer, &ds.PicksPerPlayer, &ds.PostBansPerPlayer, &ds.TurnSeconds,
		&ds.TurnStartedAt, &deadline, &rawOrder, &ds.CurrentRound, &ds.CurrentPickNo, &ds.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DraftSession{}, ErrNotFound
	}
	if err != nil {
		return DraftSession{}, err
	}
	if ds.Status != "in_progress" {
		return DraftSession{}, fmt.Errorf("%w: draft session is %s", ErrInvalidState, ds.Status)
	}

	remaining := ds.TurnSeconds
	if deadline != nil {
		sec := int(math.Ceil(time.Until(*deadline).Seconds()))
		if sec < 5 {
			sec = 5
		}
		remaining = sec
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE draft_sessions
		    SET status = 'paused',
		        paused_remaining_seconds = $2,
		        turn_deadline_at = NULL,
		        updated_at = NOW()
		  WHERE id = $1`,
		ds.ID, remaining,
	); err != nil {
		return DraftSession{}, err
	}

	ds.Status = "paused"
	ds.PausedRemainingSeconds = &remaining
	ds.TurnDeadlineAt = nil
	ds.ServerNow = time.Now().UTC()
	_ = json.Unmarshal(rawOrder, &ds.TurnOrder)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "draft.paused",
		ResourceType:   "draft_session",
		ResourceID:     ds.ID,
		AfterState:     map[string]any{"remaining_seconds": remaining},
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

func (r *Repository) resumeDraftSession(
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
	var pausedRem *int
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, tournament_id::text, draft_mode, format_style, status, current_phase,
		        pre_bans_per_player, picks_per_player, post_bans_per_player, turn_seconds,
		        paused_remaining_seconds, turn_order, current_round, current_pick_no, created_at
		   FROM draft_sessions
		  WHERE tournament_id = $1 AND organization_id = $2
		  FOR UPDATE`,
		tournamentID, orgID,
	).Scan(
		&ds.ID, &ds.TournamentID, &ds.DraftMode, &ds.FormatStyle, &ds.Status, &ds.CurrentPhase,
		&ds.PreBansPerPlayer, &ds.PicksPerPlayer, &ds.PostBansPerPlayer, &ds.TurnSeconds,
		&pausedRem, &rawOrder, &ds.CurrentRound, &ds.CurrentPickNo, &ds.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DraftSession{}, ErrNotFound
	}
	if err != nil {
		return DraftSession{}, err
	}
	if ds.Status != "paused" {
		return DraftSession{}, fmt.Errorf("%w: draft session is not paused", ErrInvalidState)
	}

	rem := ds.TurnSeconds
	if pausedRem != nil && *pausedRem >= 5 {
		rem = *pausedRem
	}
	now := time.Now().UTC()
	deadline := now.Add(time.Duration(rem) * time.Second)

	if _, err := tx.Exec(
		ctx,
		`UPDATE draft_sessions
		    SET status = 'in_progress',
		        turn_started_at = $2,
		        turn_deadline_at = $3,
		        paused_remaining_seconds = NULL,
		        updated_at = NOW()
		  WHERE id = $1`,
		ds.ID, now, deadline,
	); err != nil {
		return DraftSession{}, err
	}

	ds.Status = "in_progress"
	ds.TurnStartedAt = &now
	ds.TurnDeadlineAt = &deadline
	ds.PausedRemainingSeconds = nil
	ds.ServerNow = now
	_ = json.Unmarshal(rawOrder, &ds.TurnOrder)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "draft.resumed",
		ResourceType:   "draft_session",
		ResourceID:     ds.ID,
		AfterState:     map[string]any{"deadline": deadline.Format(time.RFC3339)},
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

func (r *Repository) resetDraftSession(
	ctx context.Context,
	orgID, tournamentID, actorUserID, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dsID string
	err = tx.QueryRow(
		ctx,
		`SELECT id::text FROM draft_sessions WHERE tournament_id = $1 AND organization_id = $2 FOR UPDATE`,
		tournamentID, orgID,
	).Scan(&dsID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM draft_picks WHERE draft_session_id = $1`, dsID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM draft_sessions WHERE id = $1`, dsID); err != nil {
		return err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "draft.reset",
		ResourceType:   "draft_session",
		ResourceID:     dsID,
		Reason:         "organizer reset draft session",
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// pickAutoCandidate finds the first available Umapyoi character (or opponent pick for post_ban)
// when a draft turn expires or an organizer triggers Auto-Pick.
func (r *Repository) pickAutoCandidate(
	ctx context.Context,
	tournamentID string,
	catalog []umapyoi.Character,
) (DraftPickInput, error) {
	snap, err := r.getCompetitionSnapshot(ctx, tournamentID, false)
	if err != nil {
		return DraftPickInput{}, err
	}
	if snap.DraftSession == nil || snap.DraftSession.CurrentTurn == nil || snap.DraftSession.CurrentTurn.Completed {
		return DraftPickInput{}, fmt.Errorf("%w: no active draft turn available", ErrInvalidState)
	}
	turn := snap.DraftSession.CurrentTurn

	taken := make(map[string]struct{}, len(snap.DraftPicks))
	postBanned := make(map[string]struct{})
	for _, p := range snap.DraftPicks {
		k := strings.ToLower(p.UmaNameEN)
		if k == "" {
			k = strings.ToLower(p.PickedItem)
		}
		if p.ActionType == "post_ban" {
			postBanned[k] = struct{}{}
		} else {
			taken[k] = struct{}{}
		}
	}

	if turn.ActionType == "post_ban" {
		for _, p := range snap.DraftPicks {
			if p.ActionType != "pick" {
				continue
			}
			k := strings.ToLower(p.UmaNameEN)
			if k == "" {
				k = strings.ToLower(p.PickedItem)
			}
			if _, already := postBanned[k]; already {
				continue
			}
			if len(snap.DraftSession.TurnOrder) > 1 && p.ParticipantID == turn.ActiveParticipantID {
				continue
			}
			return DraftPickInput{
				ParticipantID:       turn.ActiveParticipantID,
				TargetParticipantID: p.ParticipantID,
				ActionType:          "post_ban",
				PickedItem:          p.PickedItem,
				UmapyoiCharaID:      p.UmapyoiCharaID,
				UmaGameID:           p.UmaGameID,
				UmaNameEN:           p.UmaNameEN,
				UmaNameJP:           p.UmaNameJP,
				UmaThumbImg:         p.UmaThumbImg,
				UmaColorMain:        p.UmaColorMain,
				Notes:               "Auto-selected on turn timeout",
			}, nil
		}
		return DraftPickInput{}, fmt.Errorf("%w: no eligible post-ban target remaining", ErrInvalidState)
	}

	for _, ch := range catalog {
		if _, used := taken[strings.ToLower(ch.NameEN)]; used {
			continue
		}
		id := ch.ID
		gid := ch.GameID
		return DraftPickInput{
			ParticipantID:  turn.ActiveParticipantID,
			ActionType:     turn.ActionType,
			PickedItem:     ch.NameEN,
			UmapyoiCharaID: &id,
			UmaGameID:      &gid,
			UmaNameEN:      ch.NameEN,
			UmaNameJP:      ch.NameJP,
			UmaThumbImg:    ch.ThumbImg,
			UmaColorMain:   ch.ColorMain,
			Notes:          "Auto-selected on turn timeout",
		}, nil
	}
	return DraftPickInput{}, fmt.Errorf("%w: no available umamusume left in catalog", ErrInvalidState)
}

func (r *Repository) scheduleMatch(
	ctx context.Context,
	orgID, tournamentID, matchID, actorUserID string,
	scheduledAt *time.Time,
	requestID string,
	ip *netip.Addr,
) (Match, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Match{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var m Match
	err = tx.QueryRow(
		ctx,
		`UPDATE matches
		    SET scheduled_at = $4, updated_at = NOW()
		  WHERE id = $1 AND tournament_id = $2 AND organization_id = $3
		 RETURNING id::text, stage_id::text, round_number, match_number, title, status,
		           required_races, winner_participant_id::text, next_match_id::text, scheduled_at`,
		matchID, tournamentID, orgID, scheduledAt,
	).Scan(
		&m.ID, &m.StageID, &m.RoundNumber, &m.MatchNumber, &m.Title, &m.Status,
		&m.RequiredRaces, &m.WinnerParticipantID, &m.NextMatchID, &m.ScheduledAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Match{}, ErrNotFound
	}
	if err != nil {
		return Match{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "match.scheduled",
		ResourceType:   "match",
		ResourceID:     m.ID,
		AfterState:     map[string]any{"scheduled_at": scheduledAt},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Match{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Match{}, err
	}
	return m, nil
}

// generateRoundRobin creates a full circle-method Round Robin schedule where every participant faces every other once.
func (r *Repository) generateRoundRobin(
	ctx context.Context,
	orgID, tournamentID, actorUserID, stageName string,
	racesPerMatch int,
	requestID string,
	ip *netip.Addr,
) (Stage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Stage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM stages WHERE tournament_id = $1`, tournamentID).Scan(&existing); err != nil {
		return Stage{}, err
	}
	if existing > 0 {
		return Stage{}, ErrStageAlreadyExists
	}

	if _, err := ensureScoringConfigTx(ctx, tx, orgID, tournamentID, actorUserID); err != nil {
		return Stage{}, err
	}

	entrants, err := loadAndSeedEntrantsTx(ctx, tx, tournamentID)
	if err != nil {
		return Stage{}, err
	}
	if len(entrants) < 2 {
		return Stage{}, ErrInsufficientParticipants
	}

	var stage Stage
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO stages (tournament_id, organization_id, name, format_type, order_index, status)
		 VALUES ($1, $2, $3, 'round_robin', 1, 'in_progress')
		 RETURNING id::text, name, format_type, order_index, status, created_at`,
		tournamentID, orgID, stageName,
	).Scan(&stage.ID, &stage.Name, &stage.FormatType, &stage.OrderIndex, &stage.Status, &stage.CreatedAt); err != nil {
		return Stage{}, err
	}

	// Circle method: pad with empty sentinel if odd.
	ids := make([]string, len(entrants))
	for i, e := range entrants {
		ids[i] = e.id
	}
	if len(ids)%2 == 1 {
		ids = append(ids, "")
	}
	n := len(ids)
	numRounds := n - 1

	for round := 1; round <= numRounds; round++ {
		mNum := 0
		for i := 0; i < n/2; i++ {
			a := ids[i]
			b := ids[n-1-i]
			if a == "" || b == "" {
				continue
			}
			mNum++
			title := fmt.Sprintf("Round %d · Match %d", round, mNum)
			var matchID string
			if err := tx.QueryRow(
				ctx,
				`INSERT INTO matches (stage_id, tournament_id, organization_id, round_number, match_number, title, status, required_races)
				 VALUES ($1, $2, $3, $4, $5, $6, 'ready', $7)
				 RETURNING id::text`,
				stage.ID, tournamentID, orgID, round, mNum, title, racesPerMatch,
			).Scan(&matchID); err != nil {
				return Stage{}, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO match_participants (match_id, participant_id, slot_number) VALUES ($1,$2,1),($1,$3,2)`, matchID, a, b); err != nil {
				return Stage{}, err
			}
			for rNum := 1; rNum <= racesPerMatch; rNum++ {
				raceTitle := fmt.Sprintf("%s — Race %d", title, rNum)
				if _, err := tx.Exec(
					ctx,
					`INSERT INTO races (match_id, tournament_id, organization_id, race_number, title) VALUES ($1,$2,$3,$4,$5)`,
					matchID, tournamentID, orgID, rNum, raceTitle,
				); err != nil {
					return Stage{}, err
				}
			}
		}
		// Rotate all except index 0.
		last := ids[n-1]
		copy(ids[2:], ids[1:n-1])
		ids[1] = last
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "competition.round_robin_generated",
		ResourceType:   "stage",
		ResourceID:     stage.ID,
		AfterState:     map[string]any{"entrants": len(entrants), "rounds": numRounds, "races_per_match": racesPerMatch},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Stage{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Stage{}, err
	}
	return stage, nil
}

// generatePointsLeague creates a multi-round Uma Musume Points/League stage where all entrants race in shared lobbies.
func (r *Repository) generatePointsLeague(
	ctx context.Context,
	orgID, tournamentID, actorUserID, stageName string,
	roundsCount, racesPerRound int,
	requestID string,
	ip *netip.Addr,
) (Stage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Stage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var existing int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM stages WHERE tournament_id = $1`, tournamentID).Scan(&existing); err != nil {
		return Stage{}, err
	}
	if existing > 0 {
		return Stage{}, ErrStageAlreadyExists
	}

	if _, err := ensureScoringConfigTx(ctx, tx, orgID, tournamentID, actorUserID); err != nil {
		return Stage{}, err
	}

	entrants, err := loadAndSeedEntrantsTx(ctx, tx, tournamentID)
	if err != nil {
		return Stage{}, err
	}
	if len(entrants) < 2 {
		return Stage{}, ErrInsufficientParticipants
	}

	var stage Stage
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO stages (tournament_id, organization_id, name, format_type, order_index, status)
		 VALUES ($1, $2, $3, 'points_league', 1, 'in_progress')
		 RETURNING id::text, name, format_type, order_index, status, created_at`,
		tournamentID, orgID, stageName,
	).Scan(&stage.ID, &stage.Name, &stage.FormatType, &stage.OrderIndex, &stage.Status, &stage.CreatedAt); err != nil {
		return Stage{}, err
	}

	for round := 1; round <= roundsCount; round++ {
		title := fmt.Sprintf("League Matchday %d", round)
		var matchID string
		if err := tx.QueryRow(
			ctx,
			`INSERT INTO matches (stage_id, tournament_id, organization_id, round_number, match_number, title, status, required_races)
			 VALUES ($1, $2, $3, $4, 1, $5, 'ready', $6)
			 RETURNING id::text`,
			stage.ID, tournamentID, orgID, round, title, racesPerRound,
		).Scan(&matchID); err != nil {
			return Stage{}, err
		}
		for slotIdx, e := range entrants {
			if _, err := tx.Exec(
				ctx,
				`INSERT INTO match_participants (match_id, participant_id, slot_number) VALUES ($1,$2,$3)`,
				matchID, e.id, slotIdx+1,
			); err != nil {
				return Stage{}, err
			}
		}
		for rNum := 1; rNum <= racesPerRound; rNum++ {
			raceTitle := fmt.Sprintf("%s — Race %d", title, rNum)
			if _, err := tx.Exec(
				ctx,
				`INSERT INTO races (match_id, tournament_id, organization_id, race_number, title) VALUES ($1,$2,$3,$4,$5)`,
				matchID, tournamentID, orgID, rNum, raceTitle,
			); err != nil {
				return Stage{}, err
			}
		}
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "competition.points_league_generated",
		ResourceType:   "stage",
		ResourceID:     stage.ID,
		AfterState:     map[string]any{"entrants": len(entrants), "rounds": roundsCount, "races_per_round": racesPerRound},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Stage{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Stage{}, err
	}
	return stage, nil
}

type seededEntrant struct {
	id   string
	name string
}

func loadAndSeedEntrantsTx(ctx context.Context, tx pgx.Tx, tournamentID string) ([]seededEntrant, error) {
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
		return nil, err
	}
	var entrants []seededEntrant
	for rows.Next() {
		var e seededEntrant
		if err := rows.Scan(&e.id, &e.name); err != nil {
			rows.Close()
			return nil, err
		}
		entrants = append(entrants, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, e := range entrants {
		if _, err := tx.Exec(
			ctx,
			`UPDATE participants SET seed_number = $2, status = 'active', updated_at = NOW() WHERE id = $1`,
			e.id, i+1,
		); err != nil {
			return nil, err
		}
	}
	return entrants, nil
}

func insertDraftNotificationTx(ctx context.Context, tx pgx.Tx, userID, tournamentID, title, message, slug string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	_, _ = tx.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 VALUES ($1, $2, 'draft', $3, $4, $5)`,
		userID, tournamentID, title, message, "/t/"+slug+"/draft",
	)
}
