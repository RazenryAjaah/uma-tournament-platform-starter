package tournament

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
)

type ScheduleUpdateInput struct {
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

func (r *Repository) updateTournamentSchedule(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	in ScheduleUpdateInput,
) (Tournament, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Tournament{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var t Tournament
	err = tx.QueryRow(
		ctx,
		`UPDATE tournaments
		    SET starts_at = $3,
		        registration_closes_at = $4,
		        check_in_starts_at = $5,
		        check_in_ends_at = $6,
		        draft_starts_at = $7,
		        prize_pool = $8,
		        rules_summary = $9,
		        updated_at = NOW()
		  WHERE id = $1 AND organization_id = $2
		 RETURNING id::text, organization_id::text, slug, title, description, game_code, status,
		           competition_mode, draft_mode, format_type, registration_type, entry_fee_amount,
		           entry_fee_currency, payment_instructions, max_participants, team_size,
		           starts_at, registration_closes_at, check_in_starts_at, check_in_ends_at,
		           draft_starts_at, prize_pool, rules_summary, created_by::text, created_at, updated_at`,
		tournamentID, orgID, in.StartsAt, in.RegistrationClosesAt, in.CheckInStartsAt,
		in.CheckInEndsAt, in.DraftStartsAt, in.PrizePool, in.RulesSummary,
	).Scan(
		&t.ID, &t.OrganizationID, &t.Slug, &t.Title, &t.Description, &t.GameCode, &t.Status,
		&t.CompetitionMode, &t.DraftMode, &t.FormatType, &t.RegistrationType, &t.EntryFeeAmount,
		&t.EntryFeeCurrency, &t.PaymentInstructions, &t.MaxParticipants, &t.TeamSize,
		&t.StartsAt, &t.RegistrationClosesAt, &t.CheckInStartsAt, &t.CheckInEndsAt,
		&t.DraftStartsAt, &t.PrizePool, &t.RulesSummary, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Tournament{}, ErrNotFound
	}
	if err != nil {
		return Tournament{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.schedule_updated",
		ResourceType:   "tournament",
		ResourceID:     tournamentID,
		AfterState: map[string]any{
			"starts_at":              t.StartsAt,
			"registration_closes_at": t.RegistrationClosesAt,
			"draft_starts_at":        t.DraftStartsAt,
			"prize_pool":             t.PrizePool,
		},
		RequestID: in.RequestID,
		IPAddress: in.IPAddress,
	}); err != nil {
		return Tournament{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Tournament{}, err
	}
	return t, nil
}

func (r *Repository) resolveActorTournamentAccess(
	ctx context.Context,
	tournamentID, userID string,
) (orgID string, participantID string, err error) {
	if err := r.pool.QueryRow(
		ctx,
		`SELECT organization_id::text FROM tournaments WHERE id = $1`,
		tournamentID,
	).Scan(&orgID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	_ = r.pool.QueryRow(
		ctx,
		`SELECT id::text FROM participants WHERE tournament_id = $1 AND user_id = $2`,
		tournamentID, userID,
	).Scan(&participantID)
	return orgID, participantID, nil
}
