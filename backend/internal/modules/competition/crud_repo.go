package competition

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
)

func (r *Repository) updateRace(
	ctx context.Context,
	orgID, tournamentID, raceID, actorUserID, title, trackName string,
	distanceMeters int,
	surface, weather, season, status, requestID string,
	ip *netip.Addr,
) (Race, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Race{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prev Race
	if err := tx.QueryRow(
		ctx,
		`SELECT id::text, match_id::text, race_number, title, track_name, distance_meters, surface, weather, season, status
		   FROM races
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		raceID, orgID, tournamentID,
	).Scan(
		&prev.ID, &prev.MatchID, &prev.RaceNumber, &prev.Title, &prev.TrackName,
		&prev.DistanceMeters, &prev.Surface, &prev.Weather, &prev.Season, &prev.Status,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Race{}, ErrNotFound
		}
		return Race{}, err
	}

	if strings.TrimSpace(title) == "" {
		title = prev.Title
	}
	if strings.TrimSpace(trackName) == "" {
		trackName = prev.TrackName
	}
	if distanceMeters < 1000 || distanceMeters > 4000 {
		distanceMeters = prev.DistanceMeters
	}
	if surface == "" {
		surface = prev.Surface
	}
	if weather == "" {
		weather = prev.Weather
	}
	if season == "" {
		season = prev.Season
	}
	if status == "" {
		status = prev.Status
	}

	var updated Race
	if err := tx.QueryRow(
		ctx,
		`UPDATE races
		    SET title = $4, track_name = $5, distance_meters = $6,
		        surface = $7, weather = $8, season = $9, status = $10, updated_at = NOW()
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		 RETURNING id::text, match_id::text, race_number, title, track_name, distance_meters, surface, weather, season, status`,
		raceID, orgID, tournamentID, strings.TrimSpace(title), strings.TrimSpace(trackName),
		distanceMeters, surface, weather, season, status,
	).Scan(
		&updated.ID, &updated.MatchID, &updated.RaceNumber, &updated.Title, &updated.TrackName,
		&updated.DistanceMeters, &updated.Surface, &updated.Weather, &updated.Season, &updated.Status,
	); err != nil {
		return Race{}, fmt.Errorf("update race: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "race.updated",
		ResourceType:   "race",
		ResourceID:     raceID,
		BeforeState:    map[string]any{"title": prev.Title, "track_name": prev.TrackName, "status": prev.Status},
		AfterState:     map[string]any{"title": updated.Title, "track_name": updated.TrackName, "status": updated.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Race{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Race{}, err
	}
	return updated, nil
}

func (r *Repository) deleteRace(
	ctx context.Context,
	orgID, tournamentID, raceID, actorUserID, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var matchID, title, status string
	if err := tx.QueryRow(
		ctx,
		`SELECT match_id::text, title, status FROM races
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		raceID, orgID, tournamentID,
	).Scan(&matchID, &title, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status == "verified" || status == "completed" {
		return fmt.Errorf("%w: verified/completed races cannot be deleted", ErrInvalidState)
	}

	var resultCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM race_results WHERE race_id = $1`, raceID).Scan(&resultCount); err != nil {
		return err
	}
	if resultCount > 0 {
		return fmt.Errorf("%w: cannot delete a race that already has submitted results", ErrInvalidState)
	}

	var raceCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM races WHERE match_id = $1`, matchID).Scan(&raceCount); err != nil {
		return err
	}
	if raceCount <= 1 {
		return fmt.Errorf("%w: match must keep at least 1 race", ErrInvalidState)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM races WHERE id = $1`, raceID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE matches SET required_races = GREATEST(1, required_races - 1), updated_at = NOW() WHERE id = $1`, matchID); err != nil {
		return err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "race.deleted",
		ResourceType:   "race",
		ResourceID:     raceID,
		BeforeState:    map[string]any{"match_id": matchID, "title": title},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) resolveStandingsTie(
	ctx context.Context,
	orgID, tournamentID, actorUserID, participantID string,
	resolvedRank int,
	reason, requestID string,
	ip *netip.Addr,
) (Standing, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Standing{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prevRank int
	var prevUnresolved bool
	var standingID string
	if err := tx.QueryRow(
		ctx,
		`SELECT s.id::text, s.rank, s.is_unresolved_tie
		   FROM standings s
		   JOIN tournaments t ON t.id = s.tournament_id
		  WHERE s.tournament_id = $1 AND t.organization_id = $2 AND s.standing_type = 'individual' AND s.participant_id = $3
		  FOR UPDATE OF s`,
		tournamentID, orgID, participantID,
	).Scan(&standingID, &prevRank, &prevUnresolved); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Standing{}, ErrNotFound
		}
		return Standing{}, err
	}

	var s Standing
	if err := tx.QueryRow(
		ctx,
		`UPDATE standings
		    SET rank = $2, is_unresolved_tie = FALSE, updated_at = NOW()
		  WHERE id = $1
		 RETURNING standing_type, participant_id::text, team_id::text, display_name,
		           rank, total_points, races_counted, first_places, is_unresolved_tie, updated_at`,
		standingID, resolvedRank,
	).Scan(
		&s.StandingType, &s.ParticipantID, &s.TeamID, &s.DisplayName,
		&s.Rank, &s.TotalPoints, &s.RacesCounted, &s.FirstPlaces, &s.IsUnresolvedTie, &s.UpdatedAt,
	); err != nil {
		return Standing{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "standings.tie_resolved",
		ResourceType:   "standing",
		ResourceID:     standingID,
		Reason:         reason,
		BeforeState:    map[string]any{"rank": prevRank, "is_unresolved_tie": prevUnresolved},
		AfterState:     map[string]any{"rank": s.Rank, "is_unresolved_tie": false},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Standing{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Standing{}, err
	}
	return s, nil
}
