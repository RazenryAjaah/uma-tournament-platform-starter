package tournament

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
)

// UpdateTournamentInput holds editable tournament configuration fields while in draft/configured status.
type UpdateTournamentInput struct {
	Title                string
	Description          string
	CompetitionMode      string
	DraftMode            string
	DraftScope           string
	FormatType           string
	RegistrationType     string
	EntryFeeAmount       int64
	EntryFeeCurrency     string
	PaymentInstructions  string
	MaxParticipants      int
	MaxTeams             int
	TeamSize             int
	RaceConditions       *TournamentRaceConditions
	StartsAt             *time.Time
	RegistrationClosesAt *time.Time
	CheckInStartsAt      *time.Time
	CheckInEndsAt        *time.Time
	DraftStartsAt        *time.Time
	PrizePool            string
	RulesSummary         string
	RequestID            string
	IPAddress            *netip.Addr
}

func (r *Repository) updateTournament(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	in UpdateTournamentInput,
) (Tournament, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Tournament{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentStatus TournamentStatus
	var prevTitle string
	if err := tx.QueryRow(
		ctx,
		`SELECT status, title FROM tournaments WHERE id = $1 AND organization_id = $2 FOR UPDATE`,
		tournamentID, orgID,
	).Scan(&currentStatus, &prevTitle); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Tournament{}, ErrNotFound
		}
		return Tournament{}, err
	}
	if currentStatus != StatusDraft && currentStatus != StatusConfigured {
		return Tournament{}, fmt.Errorf("%w: tournament configuration can only be edited in draft or configured status (current: %s)", ErrInvalidTransition, currentStatus)
	}

	rcJSON, err := marshalRaceConditions(in.RaceConditions)
	if err != nil {
		return Tournament{}, fmt.Errorf("marshal race conditions: %w", err)
	}

	var t Tournament
	var rawRC []byte
	if err := tx.QueryRow(
		ctx,
		`UPDATE tournaments
		    SET title = $3,
		        description = $4,
		        competition_mode = $5,
		        draft_mode = $6,
		        draft_scope = $7,
		        format_type = $8,
		        registration_type = $9,
		        entry_fee_amount = $10,
		        entry_fee_currency = $11,
		        payment_instructions = $12,
		        max_participants = $13,
		        max_teams = $14,
		        team_size = $15,
		        race_conditions = $16,
		        starts_at = $17,
		        registration_closes_at = $18,
		        check_in_starts_at = $19,
		        check_in_ends_at = $20,
		        draft_starts_at = $21,
		        prize_pool = $22,
		        rules_summary = $23,
		        updated_at = NOW()
		  WHERE id = $1 AND organization_id = $2
		 RETURNING id::text, organization_id::text, slug, title, description, game_code, status,
		           competition_mode, draft_mode, draft_scope, format_type, registration_type,
		           entry_fee_amount, entry_fee_currency, payment_instructions,
		           max_participants, max_teams, team_size, race_conditions, starts_at, registration_closes_at,
		           check_in_starts_at, check_in_ends_at, draft_starts_at, prize_pool, rules_summary,
		           created_by::text, created_at, updated_at`,
		tournamentID, orgID, in.Title, in.Description, in.CompetitionMode, in.DraftMode, in.DraftScope,
		in.FormatType, in.RegistrationType, in.EntryFeeAmount, in.EntryFeeCurrency,
		in.PaymentInstructions, in.MaxParticipants, in.MaxTeams, in.TeamSize, rcJSON,
		in.StartsAt, in.RegistrationClosesAt, in.CheckInStartsAt, in.CheckInEndsAt, in.DraftStartsAt,
		in.PrizePool, in.RulesSummary,
	).Scan(
		&t.ID, &t.OrganizationID, &t.Slug, &t.Title, &t.Description, &t.GameCode, &t.Status,
		&t.CompetitionMode, &t.DraftMode, &t.DraftScope, &t.FormatType, &t.RegistrationType,
		&t.EntryFeeAmount, &t.EntryFeeCurrency, &t.PaymentInstructions,
		&t.MaxParticipants, &t.MaxTeams, &t.TeamSize, &rawRC, &t.StartsAt, &t.RegistrationClosesAt,
		&t.CheckInStartsAt, &t.CheckInEndsAt, &t.DraftStartsAt, &t.PrizePool, &t.RulesSummary,
		&t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return Tournament{}, fmt.Errorf("update tournament: %w", err)
	}
	t.RaceConditions = unmarshalRaceConditions(rawRC)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.updated",
		ResourceType:   "tournament",
		ResourceID:     tournamentID,
		BeforeState:    map[string]any{"title": prevTitle},
		AfterState:     map[string]any{"title": t.Title, "format_type": t.FormatType, "registration_type": t.RegistrationType},
		RequestID:      in.RequestID,
		IPAddress:      in.IPAddress,
	}); err != nil {
		return Tournament{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tournament{}, err
	}
	return t, nil
}

func (r *Repository) deleteTournament(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	force bool,
	reason, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status TournamentStatus
	var slug, title string
	if err := tx.QueryRow(
		ctx,
		`SELECT status, slug, title FROM tournaments WHERE id = $1 AND organization_id = $2 FOR UPDATE`,
		tournamentID, orgID,
	).Scan(&status, &slug, &title); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	var regCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM registrations WHERE tournament_id = $1`, tournamentID).Scan(&regCount); err != nil {
		return err
	}

	if !force {
		if status != StatusDraft {
			return fmt.Errorf("%w: non-draft tournament requires force=true with an audit reason", ErrInvalidTransition)
		}
		if regCount > 0 {
			return fmt.Errorf("%w: tournament with registrations requires force=true with an audit reason", ErrInvalidTransition)
		}
	}

	// Clean dependent tournament data in strict FK-safe order so every test/completed tournament can be purged cleanly.
	cleanupQueries := []string{
		`DELETE FROM standings WHERE tournament_id = $1`,
		`DELETE FROM score_entries WHERE tournament_id = $1`,
		`DELETE FROM race_result_entries WHERE race_result_id IN (SELECT id FROM race_results WHERE tournament_id = $1)`,
		`DELETE FROM race_results WHERE tournament_id = $1`,
		`DELETE FROM races WHERE tournament_id = $1`,
		`DELETE FROM match_participants WHERE match_id IN (SELECT id FROM matches WHERE tournament_id = $1)`,
		`UPDATE matches SET next_match_id = NULL, winner_participant_id = NULL WHERE tournament_id = $1`,
		`DELETE FROM matches WHERE tournament_id = $1`,
		`DELETE FROM stages WHERE tournament_id = $1`,
		`DELETE FROM draft_picks WHERE tournament_id = $1`,
		`DELETE FROM draft_sessions WHERE tournament_id = $1`,
		`DELETE FROM scoring_rule_versions WHERE tournament_id = $1`,
		`DELETE FROM scoring_configs WHERE tournament_id = $1`,
		`DELETE FROM team_members WHERE team_id IN (SELECT id FROM teams WHERE tournament_id = $1)`,
		`DELETE FROM participants WHERE tournament_id = $1`,
		`DELETE FROM teams WHERE tournament_id = $1`,
		`DELETE FROM payments WHERE tournament_id = $1`,
		`DELETE FROM registrations WHERE tournament_id = $1`,
		`DELETE FROM role_assignments WHERE tournament_id = $1`,
		`DELETE FROM tournament_announcements WHERE tournament_id = $1`,
		`DELETE FROM notifications WHERE tournament_id = $1`,
		`DELETE FROM discord_dispatch_logs WHERE tournament_id = $1`,
		// Preserve immutable audit_logs history while releasing FK reference before deleting tournament row.
		`UPDATE audit_logs SET tournament_id = NULL WHERE tournament_id = $1`,
	}
	for _, q := range cleanupQueries {
		if _, err := tx.Exec(ctx, q, tournamentID); err != nil {
			return fmt.Errorf("cleanup tournament data (%s): %w", q, err)
		}
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeOrganization),
		OrganizationID: &orgID,
		Action:         "tournament.deleted",
		ResourceType:   "tournament",
		ResourceID:     tournamentID,
		Reason:         reason,
		BeforeState: map[string]any{
			"slug":                  slug,
			"title":                 title,
			"status":                status,
			"registrations_cleaned": regCount,
			"force":                 force,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM tournaments WHERE id = $1 AND organization_id = $2`, tournamentID, orgID); err != nil {
		return fmt.Errorf("delete tournament: %w", err)
	}
	return tx.Commit(ctx)
}

func (r *Repository) rejectRegistration(
	ctx context.Context,
	orgID, tournamentID, registrationID, actorUserID, reason, requestID string,
	ip *netip.Addr,
) (Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Registration{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var reg Registration
	if err := tx.QueryRow(
		ctx,
		`SELECT id::text, tournament_id::text, organization_id::text, user_id::text,
		        entry_display_name, uma_id, team_name, status, rejection_reason, created_at, updated_at
		   FROM registrations
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		registrationID, orgID, tournamentID,
	).Scan(
		&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
		&reg.EntryDisplayName, &reg.UmaID, &reg.TeamName, &reg.Status, &reg.RejectionReason, &reg.CreatedAt, &reg.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Registration{}, ErrNotFound
		}
		return Registration{}, err
	}
	if reg.Status == RegRejected || reg.Status == RegWithdrawn || reg.Status == RegCancelled {
		return Registration{}, fmt.Errorf("%w: registration is already %s", ErrInvalidTransition, reg.Status)
	}

	prevStatus := reg.Status
	if err := tx.QueryRow(
		ctx,
		`UPDATE registrations
		    SET status = 'rejected', rejection_reason = $2, reviewed_by = $3, reviewed_at = NOW(), updated_at = NOW()
		  WHERE id = $1
		 RETURNING status, rejection_reason, updated_at`,
		reg.ID, reason, actorUserID,
	).Scan(&reg.Status, &reg.RejectionReason, &reg.UpdatedAt); err != nil {
		return Registration{}, err
	}

	// If participant already existed, mark withdrawn so they cannot enter brackets/draft.
	_, _ = tx.Exec(ctx, `UPDATE participants SET status = 'withdrawn', updated_at = NOW() WHERE registration_id = $1`, reg.ID)

	_, _ = tx.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 VALUES ($1, $2, 'registration', 'Registration Rejected', $3, '/app')`,
		reg.UserID, tournamentID, "Organizer rejected your registration: "+reason,
	)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "registration.rejected",
		ResourceType:   "registration",
		ResourceID:     reg.ID,
		Reason:         reason,
		BeforeState:    map[string]any{"status": prevStatus},
		AfterState:     map[string]any{"status": reg.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Registration{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Registration{}, err
	}
	return reg, nil
}

func (r *Repository) withdrawRegistration(
	ctx context.Context,
	registrationID, actorUserID, reason, requestID string,
	ip *netip.Addr,
) (Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Registration{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var reg Registration
	var tStatus TournamentStatus
	if err := tx.QueryRow(
		ctx,
		`SELECT reg.id::text, reg.tournament_id::text, reg.organization_id::text, reg.user_id::text,
		        reg.entry_display_name, reg.uma_id, reg.team_name, reg.status, reg.rejection_reason,
		        reg.created_at, reg.updated_at, t.status
		   FROM registrations reg
		   JOIN tournaments t ON t.id = reg.tournament_id
		  WHERE reg.id = $1
		  FOR UPDATE OF reg`,
		registrationID,
	).Scan(
		&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
		&reg.EntryDisplayName, &reg.UmaID, &reg.TeamName, &reg.Status, &reg.RejectionReason,
		&reg.CreatedAt, &reg.UpdatedAt, &tStatus,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Registration{}, ErrNotFound
		}
		return Registration{}, err
	}
	if reg.UserID != actorUserID {
		return Registration{}, ErrForbidden
	}
	if tStatus == StatusInProgress || tStatus == StatusCompleted || tStatus == StatusArchived {
		return Registration{}, fmt.Errorf("%w: cannot self-withdraw after competition has started; contact Organizer", ErrInvalidTransition)
	}
	if reg.Status == RegWithdrawn || reg.Status == RegRejected || reg.Status == RegCancelled {
		return Registration{}, fmt.Errorf("%w: registration is already %s", ErrInvalidTransition, reg.Status)
	}

	prevStatus := reg.Status
	if err := tx.QueryRow(
		ctx,
		`UPDATE registrations SET status = 'withdrawn', rejection_reason = $2, updated_at = NOW()
		  WHERE id = $1
		 RETURNING status, rejection_reason, updated_at`,
		reg.ID, reason,
	).Scan(&reg.Status, &reg.RejectionReason, &reg.UpdatedAt); err != nil {
		return Registration{}, err
	}

	_, _ = tx.Exec(ctx, `UPDATE participants SET status = 'withdrawn', updated_at = NOW() WHERE registration_id = $1`, reg.ID)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &reg.OrganizationID,
		TournamentID:   &reg.TournamentID,
		Action:         "registration.withdrawn",
		ResourceType:   "registration",
		ResourceID:     reg.ID,
		Reason:         reason,
		BeforeState:    map[string]any{"status": prevStatus},
		AfterState:     map[string]any{"status": reg.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Registration{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Registration{}, err
	}
	return reg, nil
}

func (r *Repository) updateParticipant(
	ctx context.Context,
	orgID, tournamentID, participantID, actorUserID string,
	seedNumber *int,
	status *ParticipantStatus,
	reason, requestID string,
	ip *netip.Addr,
) (Participant, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Participant{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var part Participant
	if err := tx.QueryRow(
		ctx,
		`SELECT id::text, tournament_id::text, registration_id::text, user_id::text,
		        team_id::text, display_name, uma_id, status, seed_number, checked_in_at, created_at
		   FROM participants
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		participantID, orgID, tournamentID,
	).Scan(
		&part.ID, &part.TournamentID, &part.RegistrationID, &part.UserID,
		&part.TeamID, &part.DisplayName, &part.UmaID, &part.Status, &part.SeedNumber, &part.CheckedInAt, &part.CreatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Participant{}, ErrNotFound
		}
		return Participant{}, err
	}

	prevStatus := part.Status
	prevSeed := part.SeedNumber
	nextStatus := part.Status
	if status != nil && *status != "" {
		nextStatus = *status
	}
	nextSeed := part.SeedNumber
	if seedNumber != nil {
		if *seedNumber <= 0 {
			nextSeed = nil
		} else {
			v := *seedNumber
			nextSeed = &v
		}
	}

	if err := tx.QueryRow(
		ctx,
		`UPDATE participants
		    SET status = $2, seed_number = $3, updated_at = NOW()
		  WHERE id = $1
		 RETURNING status, seed_number`,
		part.ID, string(nextStatus), nextSeed,
	).Scan(&part.Status, &part.SeedNumber); err != nil {
		return Participant{}, err
	}

	if nextStatus == PartDisqualified || nextStatus == PartWithdrawn {
		_, _ = tx.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 VALUES ($1, $2, 'registration', 'Participant Status Updated', $3, '/app')`,
			part.UserID, tournamentID, fmt.Sprintf("Your tournament status was updated to %s (%s).", nextStatus, reason),
		)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "participant.updated",
		ResourceType:   "participant",
		ResourceID:     part.ID,
		Reason:         reason,
		BeforeState:    map[string]any{"status": prevStatus, "seed_number": prevSeed},
		AfterState:     map[string]any{"status": part.Status, "seed_number": part.SeedNumber},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Participant{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Participant{}, err
	}
	return part, nil
}

func (r *Repository) listTournamentTeams(ctx context.Context, orgID, tournamentID string) ([]Team, error) {
	rows, err := r.pool.Query(
		ctx,
		`SELECT id::text, tournament_id::text, name, status, captain_user_id::text, created_at, updated_at
		   FROM teams
		  WHERE organization_id = $1 AND tournament_id = $2
		  ORDER BY created_at ASC`,
		orgID, tournamentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	teams := make([]Team, 0)
	teamIdx := make(map[string]int)
	for rows.Next() {
		var t Team
		t.Members = make([]TeamMember, 0)
		if err := rows.Scan(&t.ID, &t.TournamentID, &t.Name, &t.Status, &t.CaptainUserID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		teamIdx[t.ID] = len(teams)
		teams = append(teams, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(teams) == 0 {
		return teams, nil
	}

	mRows, err := r.pool.Query(
		ctx,
		`SELECT tm.team_id::text, u.id::text, u.username, u.display_name, COALESCE(u.uma_id, ''), tm.member_role
		   FROM team_members tm
		   JOIN teams t ON t.id = tm.team_id
		   JOIN users u ON u.id = tm.user_id
		  WHERE t.organization_id = $1 AND t.tournament_id = $2
		  ORDER BY tm.created_at ASC`,
		orgID, tournamentID,
	)
	if err != nil {
		return nil, err
	}
	defer mRows.Close()
	for mRows.Next() {
		var tid string
		var m TeamMember
		if err := mRows.Scan(&tid, &m.UserID, &m.Username, &m.DisplayName, &m.UmaID, &m.MemberRole); err != nil {
			return nil, err
		}
		if idx, ok := teamIdx[tid]; ok {
			teams[idx].Members = append(teams[idx].Members, m)
		}
	}
	return teams, mRows.Err()
}

func (r *Repository) updateTournamentTeam(
	ctx context.Context,
	orgID, tournamentID, teamID, actorUserID, name string,
	status TeamStatus,
	requestID string,
	ip *netip.Addr,
) (Team, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Team{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prevName string
	var prevStatus TeamStatus
	if err := tx.QueryRow(
		ctx,
		`SELECT name, status FROM teams WHERE id = $1 AND organization_id = $2 AND tournament_id = $3 FOR UPDATE`,
		teamID, orgID, tournamentID,
	).Scan(&prevName, &prevStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Team{}, ErrNotFound
		}
		return Team{}, err
	}
	if strings.TrimSpace(name) == "" {
		name = prevName
	}
	if status == "" {
		status = prevStatus
	}

	var t Team
	t.Members = make([]TeamMember, 0)
	if err := tx.QueryRow(
		ctx,
		`UPDATE teams SET name = $4, status = $5, updated_at = NOW()
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		 RETURNING id::text, tournament_id::text, name, status, captain_user_id::text, created_at, updated_at`,
		teamID, orgID, tournamentID, strings.TrimSpace(name), string(status),
	).Scan(&t.ID, &t.TournamentID, &t.Name, &t.Status, &t.CaptainUserID, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return Team{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "team.updated",
		ResourceType:   "team",
		ResourceID:     teamID,
		BeforeState:    map[string]any{"name": prevName, "status": prevStatus},
		AfterState:     map[string]any{"name": t.Name, "status": t.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Team{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Team{}, err
	}
	return t, nil
}

func (r *Repository) revokeTournamentRole(
	ctx context.Context,
	orgID, tournamentID, assignmentID, actorUserID, reason, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID, roleCode string
	if err := tx.QueryRow(
		ctx,
		`SELECT user_id::text, role_code FROM role_assignments
		  WHERE id = $1 AND scope_type = 'tournament' AND organization_id = $2 AND tournament_id = $3 AND revoked_at IS NULL
		  FOR UPDATE`,
		assignmentID, orgID, tournamentID,
	).Scan(&userID, &roleCode); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE role_assignments SET revoked_at = NOW() WHERE id = $1`, assignmentID); err != nil {
		return err
	}
	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.role_revoked",
		ResourceType:   "role_assignment",
		ResourceID:     assignmentID,
		Reason:         reason,
		BeforeState:    map[string]any{"user_id": userID, "role": roleCode},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
