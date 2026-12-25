package tournament

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Repository handles PostgreSQL persistence for tournaments, registrations, payments, participants, teams, and staff grants.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs a tournament Repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type createTournamentParams struct {
	OrganizationID       string
	Slug                 string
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
	ActorUserID          string
	RequestID            string
	IPAddress            *netip.Addr
}

func (r *Repository) createTournament(ctx context.Context, p createTournamentParams) (Tournament, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Tournament{}, fmt.Errorf("begin create tournament tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rcJSON, err := marshalRaceConditions(p.RaceConditions)
	if err != nil {
		return Tournament{}, fmt.Errorf("marshal race conditions: %w", err)
	}

	var t Tournament
	var rawRC []byte
	const q = `
INSERT INTO tournaments (
	organization_id, slug, title, description, competition_mode, draft_mode, draft_scope,
	format_type, registration_type, entry_fee_amount, entry_fee_currency,
	payment_instructions, max_participants, max_teams, team_size, race_conditions, starts_at,
	registration_closes_at, check_in_starts_at, check_in_ends_at, draft_starts_at,
	prize_pool, rules_summary, created_by
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
RETURNING id::text, organization_id::text, slug, title, description, game_code, status,
          competition_mode, draft_mode, draft_scope, format_type, registration_type, entry_fee_amount,
          entry_fee_currency, payment_instructions, max_participants, max_teams, team_size, race_conditions,
          starts_at, registration_closes_at, check_in_starts_at, check_in_ends_at,
          draft_starts_at, prize_pool, rules_summary, created_by::text, created_at, updated_at`

	err = tx.QueryRow(
		ctx, q,
		p.OrganizationID, p.Slug, p.Title, p.Description, p.CompetitionMode, p.DraftMode, p.DraftScope,
		p.FormatType, p.RegistrationType, p.EntryFeeAmount, p.EntryFeeCurrency,
		p.PaymentInstructions, p.MaxParticipants, p.MaxTeams, p.TeamSize, rcJSON, p.StartsAt,
		p.RegistrationClosesAt, p.CheckInStartsAt, p.CheckInEndsAt, p.DraftStartsAt,
		p.PrizePool, p.RulesSummary, p.ActorUserID,
	).Scan(
		&t.ID, &t.OrganizationID, &t.Slug, &t.Title, &t.Description, &t.GameCode, &t.Status,
		&t.CompetitionMode, &t.DraftMode, &t.DraftScope, &t.FormatType, &t.RegistrationType, &t.EntryFeeAmount,
		&t.EntryFeeCurrency, &t.PaymentInstructions, &t.MaxParticipants, &t.MaxTeams, &t.TeamSize, &rawRC,
		&t.StartsAt, &t.RegistrationClosesAt, &t.CheckInStartsAt, &t.CheckInEndsAt,
		&t.DraftStartsAt, &t.PrizePool, &t.RulesSummary, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
	)
	t.RaceConditions = unmarshalRaceConditions(rawRC)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Tournament{}, ErrSlugTaken
		}
		return Tournament{}, fmt.Errorf("insert tournament: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &p.ActorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &p.OrganizationID,
		TournamentID:   &t.ID,
		Action:         "tournament.created",
		ResourceType:   "tournament",
		ResourceID:     t.ID,
		AfterState: map[string]any{
			"slug":              t.Slug,
			"title":             t.Title,
			"competition_mode":  t.CompetitionMode,
			"registration_type": t.RegistrationType,
			"status":            t.Status,
		},
		RequestID: p.RequestID,
		IPAddress: p.IPAddress,
	}); err != nil {
		return Tournament{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Tournament{}, fmt.Errorf("commit create tournament tx: %w", err)
	}
	return t, nil
}

func (r *Repository) listOrgTournaments(ctx context.Context, orgID string, limit, offset int) ([]Tournament, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM tournaments WHERE organization_id = $1`, orgID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count org tournaments: %w", err)
	}

	const q = `
SELECT t.id::text, t.organization_id::text, t.slug, t.title, t.description, t.game_code, t.status,
       t.competition_mode, t.draft_mode, t.draft_scope, t.format_type, t.registration_type, t.entry_fee_amount,
       t.entry_fee_currency, t.payment_instructions, t.max_participants, t.max_teams, t.team_size, t.race_conditions,
       (SELECT COUNT(*) FROM participants p WHERE p.tournament_id = t.id AND p.status NOT IN ('disqualified','withdrawn')) AS confirmed_count,
       t.starts_at, t.registration_closes_at, t.check_in_starts_at, t.check_in_ends_at,
       t.draft_starts_at, t.prize_pool, t.rules_summary,
       t.discord_guild_id, t.discord_channel_id, t.discord_role_id, t.discord_announce_enabled,
       t.created_by::text, t.created_at, t.updated_at
  FROM tournaments t
 WHERE t.organization_id = $1
 ORDER BY t.created_at DESC
 LIMIT $2 OFFSET $3`

	rows, err := r.pool.Query(ctx, q, orgID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query org tournaments: %w", err)
	}
	defer rows.Close()

	list := make([]Tournament, 0, limit)
	for rows.Next() {
		var t Tournament
		var rawRC []byte
		if err := rows.Scan(
			&t.ID, &t.OrganizationID, &t.Slug, &t.Title, &t.Description, &t.GameCode, &t.Status,
			&t.CompetitionMode, &t.DraftMode, &t.DraftScope, &t.FormatType, &t.RegistrationType, &t.EntryFeeAmount,
			&t.EntryFeeCurrency, &t.PaymentInstructions, &t.MaxParticipants, &t.MaxTeams, &t.TeamSize, &rawRC,
			&t.ConfirmedCount, &t.StartsAt, &t.RegistrationClosesAt, &t.CheckInStartsAt, &t.CheckInEndsAt,
			&t.DraftStartsAt, &t.PrizePool, &t.RulesSummary,
			&t.DiscordGuildID, &t.DiscordChannelID, &t.DiscordRoleID, &t.DiscordAnnounceEnabled,
			&t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan tournament: %w", err)
		}
		t.RaceConditions = unmarshalRaceConditions(rawRC)
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate tournaments: %w", err)
	}
	return list, total, nil
}

func (r *Repository) getOrgTournament(ctx context.Context, orgID, tournamentID string) (Tournament, error) {
	const q = `
SELECT t.id::text, t.organization_id::text, t.slug, t.title, t.description, t.game_code, t.status,
       t.competition_mode, t.draft_mode, t.draft_scope, t.format_type, t.registration_type, t.entry_fee_amount,
       t.entry_fee_currency, t.payment_instructions, t.max_participants, t.max_teams, t.team_size, t.race_conditions,
       (SELECT COUNT(*) FROM participants p WHERE p.tournament_id = t.id AND p.status NOT IN ('disqualified','withdrawn')) AS confirmed_count,
       t.starts_at, t.registration_closes_at, t.check_in_starts_at, t.check_in_ends_at,
       t.draft_starts_at, t.prize_pool, t.rules_summary,
       t.discord_guild_id, t.discord_channel_id, t.discord_role_id, t.discord_announce_enabled,
       t.created_by::text, t.created_at, t.updated_at
  FROM tournaments t
 WHERE t.id = $1 AND t.organization_id = $2`

	var t Tournament
	var rawRC []byte
	err := r.pool.QueryRow(ctx, q, tournamentID, orgID).Scan(
		&t.ID, &t.OrganizationID, &t.Slug, &t.Title, &t.Description, &t.GameCode, &t.Status,
		&t.CompetitionMode, &t.DraftMode, &t.DraftScope, &t.FormatType, &t.RegistrationType, &t.EntryFeeAmount,
		&t.EntryFeeCurrency, &t.PaymentInstructions, &t.MaxParticipants, &t.MaxTeams, &t.TeamSize, &rawRC,
		&t.ConfirmedCount, &t.StartsAt, &t.RegistrationClosesAt, &t.CheckInStartsAt, &t.CheckInEndsAt,
		&t.DraftStartsAt, &t.PrizePool, &t.RulesSummary,
		&t.DiscordGuildID, &t.DiscordChannelID, &t.DiscordRoleID, &t.DiscordAnnounceEnabled,
		&t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
	)
	t.RaceConditions = unmarshalRaceConditions(rawRC)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Tournament{}, ErrNotFound
		}
		return Tournament{}, fmt.Errorf("get org tournament: %w", err)
	}
	return t, nil
}

func (r *Repository) transitionTournamentStatus(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	targetStatus TournamentStatus,
	reason, requestID string,
	ip *netip.Addr,
) (Tournament, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Tournament{}, fmt.Errorf("begin tournament transition tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentStatus TournamentStatus
	err = tx.QueryRow(
		ctx,
		`SELECT status FROM tournaments WHERE id = $1 AND organization_id = $2 FOR UPDATE`,
		tournamentID, orgID,
	).Scan(&currentStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Tournament{}, ErrNotFound
		}
		return Tournament{}, fmt.Errorf("lock tournament: %w", err)
	}

	if !CanTransitionTournament(currentStatus, targetStatus) {
		return Tournament{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, currentStatus, targetStatus)
	}

	var t Tournament
	err = tx.QueryRow(
		ctx,
		`UPDATE tournaments
		    SET status = $3, updated_at = NOW()
		  WHERE id = $1 AND organization_id = $2
		 RETURNING id::text, organization_id::text, slug, title, description, game_code, status,
		           competition_mode, draft_mode, format_type, registration_type, entry_fee_amount,
		           entry_fee_currency, payment_instructions, max_participants, team_size,
		           starts_at, created_by::text, created_at, updated_at`,
		tournamentID, orgID, string(targetStatus),
	).Scan(
		&t.ID, &t.OrganizationID, &t.Slug, &t.Title, &t.Description, &t.GameCode, &t.Status,
		&t.CompetitionMode, &t.DraftMode, &t.FormatType, &t.RegistrationType, &t.EntryFeeAmount,
		&t.EntryFeeCurrency, &t.PaymentInstructions, &t.MaxParticipants, &t.TeamSize,
		&t.StartsAt, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return Tournament{}, fmt.Errorf("update tournament status: %w", err)
	}

	// Lock forming teams automatically when competition enters in_progress per PARTICIPANT_TEAM.md.
	if targetStatus == StatusInProgress {
		if _, err := tx.Exec(
			ctx,
			`UPDATE teams SET status = 'locked', updated_at = NOW()
			  WHERE tournament_id = $1 AND status IN ('forming', 'complete')`,
			tournamentID,
		); err != nil {
			return Tournament{}, fmt.Errorf("lock tournament teams: %w", err)
		}
	}

	// Automatically notify active registrants on key official lifecycle milestones.
	switch targetStatus {
	case StatusCheckIn:
		_, _ = tx.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 SELECT DISTINCT reg.user_id, $1::uuid, 'check_in', $2::text, $3::text, '/app'
			   FROM registrations reg WHERE reg.tournament_id = $1::uuid AND reg.status = 'confirmed'`,
			tournamentID, fmt.Sprintf("[%s] Check-In is Now OPEN!", t.Title),
			"Open My Player Portal to complete check-in before seeding begins.",
		)
	case StatusDraftPhase:
		_, _ = tx.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 SELECT DISTINCT reg.user_id, $1::uuid, 'draft', $2::text, $3::text, $4::text
			   FROM registrations reg WHERE reg.tournament_id = $1::uuid AND reg.status = 'confirmed'`,
			tournamentID, fmt.Sprintf("[%s] Draft Phase Open", t.Title),
			"Enter the UmaDrafter Room to prepare for official Ban & Pick.", "/t/"+t.Slug+"/draft",
		)
	case StatusInProgress:
		_, _ = tx.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 SELECT DISTINCT reg.user_id, $1::uuid, 'match', $2::text, $3::text, $4::text
			   FROM registrations reg WHERE reg.tournament_id = $1::uuid AND reg.status = 'confirmed'`,
			tournamentID, fmt.Sprintf("[%s] Competition is LIVE!", t.Title),
			"Matches and races are now underway. Check your bracket and race schedule.", "/t/"+t.Slug,
		)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.status_changed",
		ResourceType:   "tournament",
		ResourceID:     tournamentID,
		Reason:         reason,
		BeforeState:    map[string]any{"status": currentStatus},
		AfterState:     map[string]any{"status": targetStatus},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Tournament{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Tournament{}, fmt.Errorf("commit tournament transition tx: %w", err)
	}
	return t, nil
}

func (r *Repository) listPublicTournaments(ctx context.Context, limit, offset int) ([]PublicTournament, int64, error) {
	var total int64
	if err := r.pool.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM tournaments WHERE status NOT IN ('draft', 'configured', 'archived')`,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count public tournaments: %w", err)
	}

	const q = `
SELECT t.id::text, o.name, t.slug, t.title, t.description, t.game_code, t.status,
       t.competition_mode, t.draft_mode, t.draft_scope, t.format_type, t.registration_type,
       t.entry_fee_amount, t.entry_fee_currency, t.max_participants, t.max_teams, t.team_size, t.race_conditions,
       (SELECT COUNT(*) FROM participants p WHERE p.tournament_id = t.id AND p.status NOT IN ('disqualified','withdrawn')) AS confirmed_count,
       t.starts_at, t.registration_closes_at, t.check_in_starts_at, t.check_in_ends_at,
       t.draft_starts_at, t.prize_pool, t.rules_summary
  FROM tournaments t
  JOIN organizations o ON o.id = t.organization_id
 WHERE t.status NOT IN ('draft', 'configured', 'archived')
 ORDER BY t.created_at DESC
 LIMIT $1 OFFSET $2`

	rows, err := r.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list public tournaments: %w", err)
	}
	defer rows.Close()

	list := make([]PublicTournament, 0, limit)
	for rows.Next() {
		var pt PublicTournament
		var rawRC []byte
		if err := rows.Scan(
			&pt.ID, &pt.OrganizationName, &pt.Slug, &pt.Title, &pt.Description, &pt.GameCode,
			&pt.Status, &pt.CompetitionMode, &pt.DraftMode, &pt.DraftScope, &pt.FormatType, &pt.RegistrationType,
			&pt.EntryFeeAmount, &pt.EntryFeeCurrency, &pt.MaxParticipants, &pt.MaxTeams, &pt.TeamSize, &rawRC,
			&pt.ConfirmedCount, &pt.StartsAt, &pt.RegistrationClosesAt, &pt.CheckInStartsAt,
			&pt.CheckInEndsAt, &pt.DraftStartsAt, &pt.PrizePool, &pt.RulesSummary,
		); err != nil {
			return nil, 0, fmt.Errorf("scan public tournament: %w", err)
		}
		pt.RaceConditions = unmarshalRaceConditions(rawRC)
		list = append(list, pt)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate public tournaments: %w", err)
	}
	return list, total, nil
}

func (r *Repository) getPublicTournamentBySlug(ctx context.Context, slug string) (PublicTournament, []PublicParticipant, error) {
	const q = `
SELECT t.id::text, o.name, t.slug, t.title, t.description, t.game_code, t.status,
       t.competition_mode, t.draft_mode, t.draft_scope, t.format_type, t.registration_type,
       t.entry_fee_amount, t.entry_fee_currency, t.max_participants, t.max_teams, t.team_size, t.race_conditions,
       (SELECT COUNT(*) FROM participants p WHERE p.tournament_id = t.id AND p.status NOT IN ('disqualified','withdrawn')) AS confirmed_count,
       t.starts_at, t.registration_closes_at, t.check_in_starts_at, t.check_in_ends_at,
       t.draft_starts_at, t.prize_pool, t.rules_summary
  FROM tournaments t
  JOIN organizations o ON o.id = t.organization_id
 WHERE t.slug = $1
   AND t.status NOT IN ('draft', 'configured', 'archived')`

	var pt PublicTournament
	var rawRC []byte
	err := r.pool.QueryRow(ctx, q, slug).Scan(
		&pt.ID, &pt.OrganizationName, &pt.Slug, &pt.Title, &pt.Description, &pt.GameCode,
		&pt.Status, &pt.CompetitionMode, &pt.DraftMode, &pt.DraftScope, &pt.FormatType, &pt.RegistrationType,
		&pt.EntryFeeAmount, &pt.EntryFeeCurrency, &pt.MaxParticipants, &pt.MaxTeams, &pt.TeamSize, &rawRC,
		&pt.ConfirmedCount, &pt.StartsAt, &pt.RegistrationClosesAt, &pt.CheckInStartsAt,
		&pt.CheckInEndsAt, &pt.DraftStartsAt, &pt.PrizePool, &pt.RulesSummary,
	)
	pt.RaceConditions = unmarshalRaceConditions(rawRC)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublicTournament{}, nil, ErrNotFound
		}
		return PublicTournament{}, nil, fmt.Errorf("get public tournament: %w", err)
	}

	rows, err := r.pool.Query(
		ctx,
		`SELECT p.id::text, p.user_id::text, p.display_name, p.uma_id, COALESCE(tm.name, ''), p.status, p.seed_number
		   FROM participants p
		   LEFT JOIN teams tm ON tm.id = p.team_id
		  WHERE p.tournament_id = $1 AND p.status NOT IN ('withdrawn')
		  ORDER BY p.seed_number ASC NULLS LAST, p.created_at ASC`,
		pt.ID,
	)
	if err != nil {
		return PublicTournament{}, nil, fmt.Errorf("list public participants: %w", err)
	}
	defer rows.Close()

	participants := make([]PublicParticipant, 0)
	for rows.Next() {
		var pp PublicParticipant
		if err := rows.Scan(&pp.ID, &pp.UserID, &pp.DisplayName, &pp.UmaID, &pp.TeamName, &pp.Status, &pp.SeedNumber); err != nil {
			return PublicTournament{}, nil, fmt.Errorf("scan public participant: %w", err)
		}
		participants = append(participants, pp)
	}
	if err := rows.Err(); err != nil {
		return PublicTournament{}, nil, fmt.Errorf("iterate public participants: %w", err)
	}

	return pt, participants, nil
}

func (r *Repository) registerPlayer(
	ctx context.Context,
	tournamentID, userID, entryDisplayName, umaID, teamName, requestID string,
	ip *netip.Addr,
) (Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Registration{}, fmt.Errorf("begin registration tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orgID, compMode, regType, currency string
	var status TournamentStatus
	var feeAmount int64
	var maxParticipants, teamSize int

	err = tx.QueryRow(
		ctx,
		`SELECT organization_id::text, status, competition_mode, registration_type,
		        entry_fee_amount, entry_fee_currency, max_participants, team_size
		   FROM tournaments
		  WHERE id = $1
		  FOR UPDATE`,
		tournamentID,
	).Scan(&orgID, &status, &compMode, &regType, &feeAmount, &currency, &maxParticipants, &teamSize)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Registration{}, ErrNotFound
		}
		return Registration{}, fmt.Errorf("lock tournament for registration: %w", err)
	}
	if status != StatusRegistrationOpen {
		return Registration{}, ErrRegistrationClosed
	}
	if compMode == "team" && strings.TrimSpace(teamName) == "" {
		return Registration{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "team_name", Message: "team name is required for team tournaments"}}}
	}

	var activeCount int
	if err := tx.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM registrations
		  WHERE tournament_id = $1 AND status NOT IN ('rejected', 'cancelled', 'withdrawn')`,
		tournamentID,
	).Scan(&activeCount); err != nil {
		return Registration{}, fmt.Errorf("count active registrations: %w", err)
	}
	if activeCount >= maxParticipants {
		return Registration{}, ErrCapacityFull
	}

	regStatus := RegConfirmed
	if regType == "paid" {
		regStatus = RegAwaitingPayment
	}

	var reg Registration
	err = tx.QueryRow(
		ctx,
		`INSERT INTO registrations (tournament_id, organization_id, user_id, entry_display_name, uma_id, team_name, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id::text, tournament_id::text, organization_id::text, user_id::text,
		           entry_display_name, uma_id, team_name, status, rejection_reason, created_at, updated_at`,
		tournamentID, orgID, userID, entryDisplayName, umaID, teamName, string(regStatus),
	).Scan(
		&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
		&reg.EntryDisplayName, &reg.UmaID, &reg.TeamName, &reg.Status, &reg.RejectionReason, &reg.CreatedAt, &reg.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Registration{}, ErrAlreadyRegistered
		}
		return Registration{}, fmt.Errorf("insert registration: %w", err)
	}

	// Persist uma_id onto user profile when profile has none yet so future registrations auto-fill.
	if umaID != "" {
		_, _ = tx.Exec(ctx, `UPDATE users SET uma_id = $2, updated_at = NOW() WHERE id = $1 AND uma_id = ''`, userID, umaID)
	}

	if regType == "paid" {
		var pay Payment
		if err := tx.QueryRow(
			ctx,
			`INSERT INTO payments (registration_id, tournament_id, organization_id, user_id, amount, currency, status)
			 VALUES ($1, $2, $3, $4, $5, $6, 'unpaid')
			 RETURNING id::text, registration_id::text, tournament_id::text, organization_id::text,
			           user_id::text, amount, currency, status, proof_reference, proof_note,
			           submitted_at, verified_by::text, verification_reason, verified_at, created_at, updated_at`,
			reg.ID, tournamentID, orgID, userID, feeAmount, currency,
		).Scan(
			&pay.ID, &pay.RegistrationID, &pay.TournamentID, &pay.OrganizationID,
			&pay.UserID, &pay.Amount, &pay.Currency, &pay.Status, &pay.ProofReference, &pay.ProofNote,
			&pay.SubmittedAt, &pay.VerifiedBy, &pay.VerificationReason, &pay.VerifiedAt, &pay.CreatedAt, &pay.UpdatedAt,
		); err != nil {
			return Registration{}, fmt.Errorf("create payment record: %w", err)
		}
		reg.Payment = &pay
	} else {
		part, err := createParticipantTx(ctx, tx, tournamentID, orgID, reg.ID, userID, entryDisplayName, umaID, compMode, teamName, teamSize)
		if err != nil {
			return Registration{}, err
		}
		reg.Participant = &part
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &userID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "registration.created",
		ResourceType:   "registration",
		ResourceID:     reg.ID,
		AfterState: map[string]any{
			"status":            reg.Status,
			"registration_type": regType,
			"uma_id":            umaID,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return Registration{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Registration{}, fmt.Errorf("commit registration tx: %w", err)
	}
	return reg, nil
}

func createParticipantTx(
	ctx context.Context,
	tx pgx.Tx,
	tournamentID, orgID, registrationID, userID, displayName, umaID, compMode, teamName string,
	teamSize int,
) (Participant, error) {
	var teamID *string
	cleanTeam := strings.TrimSpace(teamName)
	if compMode == "team" && cleanTeam != "" {
		var existingTID, existingStatus string
		err := tx.QueryRow(
			ctx,
			`SELECT id::text, status FROM teams WHERE tournament_id = $1 AND LOWER(name) = LOWER($2) FOR UPDATE`,
			tournamentID, cleanTeam,
		).Scan(&existingTID, &existingStatus)
		if err == nil {
			if existingStatus != "forming" {
				return Participant{}, ErrTeamFull
			}
			var memberCount int
			if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM team_members WHERE team_id = $1`, existingTID).Scan(&memberCount); err != nil {
				return Participant{}, err
			}
			if teamSize > 0 && memberCount >= teamSize {
				return Participant{}, ErrTeamFull
			}
			if _, err := tx.Exec(
				ctx,
				`INSERT INTO team_members (team_id, user_id, member_role) VALUES ($1, $2, 'member') ON CONFLICT (team_id, user_id) DO NOTHING`,
				existingTID, userID,
			); err != nil {
				return Participant{}, fmt.Errorf("join existing team: %w", err)
			}
			if teamSize > 0 && memberCount+1 >= teamSize {
				_, _ = tx.Exec(ctx, `UPDATE teams SET status = 'complete', updated_at = NOW() WHERE id = $1`, existingTID)
			}
			teamID = &existingTID
		} else if errors.Is(err, pgx.ErrNoRows) {
			var tid string
			if err := tx.QueryRow(
				ctx,
				`INSERT INTO teams (tournament_id, organization_id, name, status, captain_user_id)
				 VALUES ($1, $2, $3, 'forming', $4)
				 RETURNING id::text`,
				tournamentID, orgID, cleanTeam, userID,
			).Scan(&tid); err != nil {
				return Participant{}, fmt.Errorf("create team for registration: %w", err)
			}
			if _, err := tx.Exec(
				ctx,
				`INSERT INTO team_members (team_id, user_id, member_role) VALUES ($1, $2, 'captain')`,
				tid, userID,
			); err != nil {
				return Participant{}, fmt.Errorf("add team captain: %w", err)
			}
			teamID = &tid
		} else {
			return Participant{}, fmt.Errorf("lookup team: %w", err)
		}
	}

	var part Participant
	err := tx.QueryRow(
		ctx,
		`INSERT INTO participants (tournament_id, organization_id, registration_id, user_id, team_id, display_name, uma_id, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 'confirmed')
		 RETURNING id::text, tournament_id::text, registration_id::text, user_id::text,
		           team_id::text, display_name, uma_id, status, seed_number, checked_in_at, created_at`,
		tournamentID, orgID, registrationID, userID, teamID, displayName, umaID,
	).Scan(
		&part.ID, &part.TournamentID, &part.RegistrationID, &part.UserID,
		&part.TeamID, &part.DisplayName, &part.UmaID, &part.Status, &part.SeedNumber, &part.CheckedInAt, &part.CreatedAt,
	)
	if err != nil {
		return Participant{}, fmt.Errorf("insert participant: %w", err)
	}
	return part, nil
}

func (r *Repository) submitPaymentProof(
	ctx context.Context,
	registrationID, actorUserID, proofRef, proofNote, idempotencyKey, requestID string,
	ip *netip.Addr,
) (Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Payment{}, fmt.Errorf("begin submit payment proof tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var pay Payment
	var existingKey *string
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, registration_id::text, tournament_id::text, organization_id::text,
		        user_id::text, amount, currency, status, proof_reference, proof_note,
		        idempotency_key, submitted_at, verified_by::text, verification_reason, verified_at, created_at, updated_at
		   FROM payments
		  WHERE registration_id = $1
		  FOR UPDATE`,
		registrationID,
	).Scan(
		&pay.ID, &pay.RegistrationID, &pay.TournamentID, &pay.OrganizationID,
		&pay.UserID, &pay.Amount, &pay.Currency, &pay.Status, &pay.ProofReference, &pay.ProofNote,
		&existingKey, &pay.SubmittedAt, &pay.VerifiedBy, &pay.VerificationReason, &pay.VerifiedAt, &pay.CreatedAt, &pay.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}
		return Payment{}, fmt.Errorf("lock payment record: %w", err)
	}
	if pay.UserID != actorUserID {
		return Payment{}, ErrForbidden
	}

	// Idempotent replay with same Idempotency-Key returns current record safely.
	if idempotencyKey != "" && existingKey != nil && *existingKey == idempotencyKey {
		return pay, nil
	}

	if !CanTransitionPayment(pay.Status, PayProofSubmitted) {
		return Payment{}, fmt.Errorf("%w: payment %s -> proof_submitted", ErrInvalidTransition, pay.Status)
	}

	var keyArg any
	if idempotencyKey != "" {
		keyArg = idempotencyKey
	}

	prevStatus := pay.Status
	err = tx.QueryRow(
		ctx,
		`UPDATE payments
		    SET status = 'proof_submitted',
		        proof_reference = $2,
		        proof_note = $3,
		        idempotency_key = COALESCE($4, idempotency_key),
		        submitted_at = NOW(),
		        updated_at = NOW()
		  WHERE id = $1
		 RETURNING status, proof_reference, proof_note, submitted_at, updated_at`,
		pay.ID, proofRef, proofNote, keyArg,
	).Scan(&pay.Status, &pay.ProofReference, &pay.ProofNote, &pay.SubmittedAt, &pay.UpdatedAt)
	if err != nil {
		return Payment{}, fmt.Errorf("update payment proof: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE registrations SET status = 'payment_submitted', updated_at = NOW() WHERE id = $1`,
		registrationID,
	); err != nil {
		return Payment{}, fmt.Errorf("update registration to payment_submitted: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &pay.OrganizationID,
		TournamentID:   &pay.TournamentID,
		Action:         "payment.proof_submitted",
		ResourceType:   "payment",
		ResourceID:     pay.ID,
		BeforeState:    map[string]any{"status": prevStatus},
		AfterState:     map[string]any{"status": pay.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Payment{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Payment{}, fmt.Errorf("commit submit payment proof tx: %w", err)
	}
	return pay, nil
}

func (r *Repository) verifyPayment(
	ctx context.Context,
	orgID, tournamentID, paymentID, actorUserID string,
	decision PaymentStatus,
	reason, requestID string,
	ip *netip.Addr,
) (Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Payment{}, fmt.Errorf("begin verify payment tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var pay Payment
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, registration_id::text, tournament_id::text, organization_id::text,
		        user_id::text, amount, currency, status, proof_reference, proof_note,
		        submitted_at, verified_by::text, verification_reason, verified_at, created_at, updated_at
		   FROM payments
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		paymentID, orgID, tournamentID,
	).Scan(
		&pay.ID, &pay.RegistrationID, &pay.TournamentID, &pay.OrganizationID,
		&pay.UserID, &pay.Amount, &pay.Currency, &pay.Status, &pay.ProofReference, &pay.ProofNote,
		&pay.SubmittedAt, &pay.VerifiedBy, &pay.VerificationReason, &pay.VerifiedAt, &pay.CreatedAt, &pay.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Payment{}, ErrNotFound
		}
		return Payment{}, fmt.Errorf("lock payment for verification: %w", err)
	}

	if !CanTransitionPayment(pay.Status, decision) {
		return Payment{}, fmt.Errorf("%w: payment %s -> %s", ErrInvalidTransition, pay.Status, decision)
	}

	prevStatus := pay.Status
	err = tx.QueryRow(
		ctx,
		`UPDATE payments
		    SET status = $2,
		        verified_by = $3,
		        verification_reason = $4,
		        verified_at = NOW(),
		        updated_at = NOW()
		  WHERE id = $1
		 RETURNING status, verified_by::text, verification_reason, verified_at, updated_at`,
		pay.ID, string(decision), actorUserID, reason,
	).Scan(&pay.Status, &pay.VerifiedBy, &pay.VerificationReason, &pay.VerifiedAt, &pay.UpdatedAt)
	if err != nil {
		return Payment{}, fmt.Errorf("update payment verification: %w", err)
	}

	// If Finance rejects payment, return registration to awaiting_payment so player can resubmit proof.
	// Note: Approving payment does NOT auto-approve registration (AGENTS.md invariant).
	if decision == PayRejected {
		if _, err := tx.Exec(
			ctx,
			`UPDATE registrations SET status = 'awaiting_payment', updated_at = NOW() WHERE id = $1`,
			pay.RegistrationID,
		); err != nil {
			return Payment{}, fmt.Errorf("reset registration after payment rejection: %w", err)
		}
		_, _ = tx.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 VALUES ($1, $2, 'payment', 'Payment Proof Rejected', $3, '/app')`,
			pay.UserID, tournamentID, "Finance rejected your proof: "+reason+". Please resubmit in My Portal.",
		)
	} else if decision == PayApproved {
		_, _ = tx.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 VALUES ($1, $2, 'payment', 'Payment Verified by Finance', $3, '/app')`,
			pay.UserID, tournamentID, "Your payment proof was approved. Waiting for Organizer slot confirmation.",
		)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "payment.verified",
		ResourceType:   "payment",
		ResourceID:     pay.ID,
		Reason:         reason,
		BeforeState:    map[string]any{"status": prevStatus},
		AfterState:     map[string]any{"status": decision},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Payment{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Payment{}, fmt.Errorf("commit verify payment tx: %w", err)
	}
	return pay, nil
}

func (r *Repository) confirmRegistration(
	ctx context.Context,
	orgID, tournamentID, registrationID, actorUserID, reason, requestID string,
	ip *netip.Addr,
) (Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Registration{}, fmt.Errorf("begin confirm registration tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var compMode, regType string
	var teamSize int
	if err := tx.QueryRow(
		ctx,
		`SELECT competition_mode, registration_type, team_size FROM tournaments WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID,
	).Scan(&compMode, &regType, &teamSize); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Registration{}, ErrNotFound
		}
		return Registration{}, fmt.Errorf("fetch tournament config: %w", err)
	}

	var reg Registration
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, tournament_id::text, organization_id::text, user_id::text,
		        entry_display_name, uma_id, team_id::text, team_name, status, rejection_reason, created_at, updated_at
		   FROM registrations
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		registrationID, orgID, tournamentID,
	).Scan(
		&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
		&reg.EntryDisplayName, &reg.UmaID, &reg.TeamID, &reg.TeamName, &reg.Status, &reg.RejectionReason, &reg.CreatedAt, &reg.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Registration{}, ErrNotFound
		}
		return Registration{}, fmt.Errorf("lock registration: %w", err)
	}

	if reg.Status == RegConfirmed {
		return reg, nil
	}
	if reg.Status == RegRejected || reg.Status == RegCancelled || reg.Status == RegWithdrawn {
		return Registration{}, fmt.Errorf("%w: registration %s -> confirmed", ErrInvalidTransition, reg.Status)
	}

	if regType == "paid" {
		var payStatus PaymentStatus
		if err := tx.QueryRow(
			ctx,
			`SELECT status FROM payments WHERE registration_id = $1`,
			reg.ID,
		).Scan(&payStatus); err != nil {
			return Registration{}, fmt.Errorf("check payment approval: %w", err)
		}
		if payStatus != PayApproved {
			return Registration{}, ErrPaymentNotApproved
		}
	}

	prevStatus := reg.Status
	if err := tx.QueryRow(
		ctx,
		`UPDATE registrations
		    SET status = 'confirmed', reviewed_by = $2, reviewed_at = NOW(), updated_at = NOW()
		  WHERE id = $1
		 RETURNING status, updated_at`,
		reg.ID, actorUserID,
	).Scan(&reg.Status, &reg.UpdatedAt); err != nil {
		return Registration{}, fmt.Errorf("confirm registration: %w", err)
	}

	part, err := createParticipantTx(ctx, tx, tournamentID, orgID, reg.ID, reg.UserID, reg.EntryDisplayName, reg.UmaID, compMode, reg.TeamName, teamSize)
	if err != nil {
		return Registration{}, err
	}
	reg.Participant = &part

	// In Team mode (Captain pays 1x per team), confirming the Captain's registration auto-confirms all teammates!
	if compMode == "team" {
		teamIDToSync := ""
		if reg.TeamID != nil && *reg.TeamID != "" {
			teamIDToSync = *reg.TeamID
		} else if part.TeamID != nil && *part.TeamID != "" {
			teamIDToSync = *part.TeamID
		}
		if teamIDToSync != "" {
			if err := confirmTeamTeammatesTx(ctx, tx, orgID, tournamentID, teamIDToSync, reg.ID, actorUserID); err != nil {
				return Registration{}, fmt.Errorf("auto-confirm teammates: %w", err)
			}
		}
	}

	_, _ = tx.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 VALUES ($1, $2, 'registration', 'Tournament Registration Confirmed!', 'Your slot is confirmed. Watch for Check-In and Draft schedule updates.', '/app')`,
		reg.UserID, tournamentID,
	)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "registration.confirmed",
		ResourceType:   "registration",
		ResourceID:     reg.ID,
		Reason:         reason,
		BeforeState:    map[string]any{"status": prevStatus},
		AfterState:     map[string]any{"status": reg.Status, "participant_id": part.ID},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Registration{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Registration{}, fmt.Errorf("commit confirm registration tx: %w", err)
	}
	return reg, nil
}

func (r *Repository) checkInParticipant(
	ctx context.Context,
	orgID, tournamentID, participantID, actorUserID string,
	isStaff bool,
	requestID string,
	ip *netip.Addr,
) (Participant, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Participant{}, fmt.Errorf("begin check-in tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tStatus TournamentStatus
	if err := tx.QueryRow(
		ctx,
		`SELECT status FROM tournaments WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID,
	).Scan(&tStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Participant{}, ErrNotFound
		}
		return Participant{}, fmt.Errorf("check tournament status: %w", err)
	}
	if tStatus != StatusCheckIn {
		return Participant{}, ErrCheckInNotOpen
	}

	var part Participant
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, tournament_id::text, registration_id::text, user_id::text,
		        team_id::text, display_name, status, seed_number, checked_in_at, created_at
		   FROM participants
		  WHERE id = $1 AND tournament_id = $2 AND organization_id = $3
		  FOR UPDATE`,
		participantID, tournamentID, orgID,
	).Scan(
		&part.ID, &part.TournamentID, &part.RegistrationID, &part.UserID,
		&part.TeamID, &part.DisplayName, &part.Status, &part.SeedNumber, &part.CheckedInAt, &part.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Participant{}, ErrNotFound
		}
		return Participant{}, fmt.Errorf("lock participant for check-in: %w", err)
	}
	if !isStaff && part.UserID != actorUserID {
		return Participant{}, ErrForbidden
	}
	if part.Status == PartCheckedIn {
		return part, nil
	}
	if part.Status != PartConfirmed {
		return Participant{}, fmt.Errorf("%w: participant %s -> checked_in", ErrInvalidTransition, part.Status)
	}

	if err := tx.QueryRow(
		ctx,
		`UPDATE participants
		    SET status = 'checked_in', checked_in_at = NOW(), updated_at = NOW()
		  WHERE id = $1
		 RETURNING status, checked_in_at`,
		part.ID,
	).Scan(&part.Status, &part.CheckedInAt); err != nil {
		return Participant{}, fmt.Errorf("update participant check-in: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "participant.checked_in",
		ResourceType:   "participant",
		ResourceID:     part.ID,
		AfterState:     map[string]any{"status": part.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return Participant{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Participant{}, fmt.Errorf("commit check-in tx: %w", err)
	}
	return part, nil
}

func (r *Repository) listMyRegistrations(ctx context.Context, userID string) ([]Registration, error) {
	const q = `
SELECT reg.id::text, reg.tournament_id::text, t.title, t.slug, t.status,
       reg.organization_id::text, reg.user_id::text, reg.entry_display_name, reg.uma_id, reg.team_name,
       reg.status, reg.rejection_reason, reg.created_at, reg.updated_at,
       pay.id::text, pay.amount, pay.currency, pay.status,
       pay.provider, pay.provider_order_id, pay.provider_payment_type, pay.provider_status,
       pay.snap_redirect_url, pay.refunded_amount,
       pay.proof_reference, pay.proof_note,
       pay.submitted_at, pay.verification_reason, pay.verified_at,
       part.id::text, part.status, part.seed_number, part.checked_in_at
  FROM registrations reg
  JOIN tournaments t ON t.id = reg.tournament_id
  LEFT JOIN payments pay ON pay.registration_id = reg.id
  LEFT JOIN participants part ON part.registration_id = reg.id
 WHERE reg.user_id = $1
 ORDER BY reg.created_at DESC`

	rows, err := r.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("list user registrations: %w", err)
	}
	defer rows.Close()

	list := make([]Registration, 0)
	for rows.Next() {
		var reg Registration
		var payID, payCurr, payProvider, payOrderID, payType, payProvStatus, payRedirect, payRef, payNote, payReason *string
		var payAmount, payRefunded *int64
		var payStatus *PaymentStatus
		var paySubAt, payVerAt *time.Time
		var partID *string
		var partStatus *ParticipantStatus
		var partSeed *int
		var partCheckedAt *time.Time

		if err := rows.Scan(
			&reg.ID, &reg.TournamentID, &reg.TournamentTitle, &reg.TournamentSlug, &reg.TournamentStatus,
			&reg.OrganizationID, &reg.UserID, &reg.EntryDisplayName, &reg.UmaID, &reg.TeamName,
			&reg.Status, &reg.RejectionReason, &reg.CreatedAt, &reg.UpdatedAt,
			&payID, &payAmount, &payCurr, &payStatus,
			&payProvider, &payOrderID, &payType, &payProvStatus,
			&payRedirect, &payRefunded,
			&payRef, &payNote,
			&paySubAt, &payReason, &payVerAt,
			&partID, &partStatus, &partSeed, &partCheckedAt,
		); err != nil {
			return nil, fmt.Errorf("scan user registration: %w", err)
		}
		if payID != nil && payAmount != nil && payCurr != nil && payStatus != nil {
			var refunded int64
			if payRefunded != nil {
				refunded = *payRefunded
			}
			reg.Payment = &Payment{
				ID:                  *payID,
				RegistrationID:      reg.ID,
				TournamentID:        reg.TournamentID,
				OrganizationID:      reg.OrganizationID,
				UserID:              reg.UserID,
				Amount:              *payAmount,
				Currency:            *payCurr,
				Status:              *payStatus,
				Provider:            derefString(payProvider),
				ProviderOrderID:     derefString(payOrderID),
				ProviderPaymentType: derefString(payType),
				ProviderStatus:      derefString(payProvStatus),
				SnapRedirectURL:     derefString(payRedirect),
				RefundedAmount:      refunded,
				ProofReference:      derefString(payRef),
				ProofNote:           derefString(payNote),
				SubmittedAt:         paySubAt,
				VerificationReason:  derefString(payReason),
				VerifiedAt:          payVerAt,
			}
		}
		if partID != nil && partStatus != nil {
			reg.Participant = &Participant{
				ID:             *partID,
				TournamentID:   reg.TournamentID,
				RegistrationID: reg.ID,
				UserID:         reg.UserID,
				DisplayName:    reg.EntryDisplayName,
				Status:         *partStatus,
				SeedNumber:     partSeed,
				CheckedInAt:    partCheckedAt,
			}
		}
		list = append(list, reg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user registrations: %w", err)
	}
	return list, nil
}

func (r *Repository) listTournamentRegistrations(ctx context.Context, orgID, tournamentID string) ([]Registration, error) {
	const q = `
SELECT reg.id::text, reg.tournament_id::text, reg.organization_id::text, reg.user_id::text,
       u.username, u.email, reg.entry_display_name, COALESCE(NULLIF(reg.uma_id, ''), u.uma_id, ''),
       COALESCE(NULLIF(reg.discord_id, ''), u.discord_id, ''),
       COALESCE(NULLIF(reg.discord_username, ''), u.discord_username, ''),
       reg.team_name, reg.admin_notes, reg.status, reg.rejection_reason,
       reg.created_at, reg.updated_at,
       pay.id::text, pay.amount, pay.currency, pay.status, pay.provider, pay.provider_payment_type, pay.verification_reason,
       part.id::text, part.status, part.seed_number, part.checked_in_at
  FROM registrations reg
  JOIN users u ON u.id = reg.user_id
  LEFT JOIN payments pay ON pay.registration_id = reg.id
  LEFT JOIN participants part ON part.registration_id = reg.id
 WHERE reg.organization_id = $1 AND reg.tournament_id = $2
 ORDER BY part.seed_number ASC NULLS LAST, reg.created_at ASC`

	rows, err := r.pool.Query(ctx, q, orgID, tournamentID)
	if err != nil {
		return nil, fmt.Errorf("list tournament registrations: %w", err)
	}
	defer rows.Close()

	list := make([]Registration, 0)
	for rows.Next() {
		var reg Registration
		var payID, payCurr, payProvider, payType, payReason *string
		var payAmount *int64
		var payStatus *PaymentStatus
		var partID *string
		var partStatus *ParticipantStatus
		var partSeed *int
		var partCheckedAt *time.Time

		if err := rows.Scan(
			&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
			&reg.Username, &reg.Email, &reg.EntryDisplayName, &reg.UmaID,
			&reg.DiscordID, &reg.DiscordUsername,
			&reg.TeamName, &reg.AdminNotes, &reg.Status, &reg.RejectionReason,
			&reg.CreatedAt, &reg.UpdatedAt,
			&payID, &payAmount, &payCurr, &payStatus, &payProvider, &payType, &payReason,
			&partID, &partStatus, &partSeed, &partCheckedAt,
		); err != nil {
			return nil, fmt.Errorf("scan tournament registration: %w", err)
		}
		// Note: payment proof details are NOT exposed here; Finance views full proofs via /payments.
		if payID != nil && payAmount != nil && payCurr != nil && payStatus != nil {
			reg.Payment = &Payment{
				ID:                  *payID,
				RegistrationID:      reg.ID,
				TournamentID:        reg.TournamentID,
				OrganizationID:      reg.OrganizationID,
				UserID:              reg.UserID,
				Amount:              *payAmount,
				Currency:            *payCurr,
				Status:              *payStatus,
				Provider:            derefString(payProvider),
				ProviderPaymentType: derefString(payType),
				VerificationReason:  derefString(payReason),
			}
		}
		if partID != nil && partStatus != nil {
			reg.Participant = &Participant{
				ID:             *partID,
				TournamentID:   reg.TournamentID,
				RegistrationID: reg.ID,
				UserID:         reg.UserID,
				DisplayName:    reg.EntryDisplayName,
				UmaID:          reg.UmaID,
				Status:         *partStatus,
				SeedNumber:     partSeed,
				CheckedInAt:    partCheckedAt,
			}
		}
		list = append(list, reg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tournament registrations: %w", err)
	}
	return list, nil
}

func (r *Repository) exportTournamentPlayers(ctx context.Context, orgID, tournamentID string) (string, []PlayerExportRow, error) {
	var slug string
	if err := r.pool.QueryRow(
		ctx,
		`SELECT slug FROM tournaments WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID,
	).Scan(&slug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil, ErrNotFound
		}
		return "", nil, err
	}

	const q = `
SELECT reg.user_id::text,
       COALESCE(NULLIF(part.uma_id, ''), NULLIF(reg.uma_id, ''), u.uma_id, '') AS uma_id,
       COALESCE(NULLIF(reg.discord_id, ''), u.discord_id, '') AS discord_id,
       COALESCE(NULLIF(reg.discord_username, ''), u.discord_username, '') AS discord_username,
       COALESCE(part.id::text, '') AS participant_id,
       u.username,
       reg.entry_display_name,
       u.email,
       COALESCE(tm.name, reg.team_name, '') AS team_name,
       reg.status AS registration_status,
       COALESCE(pay.status, 'free') AS payment_status,
       COALESCE(part.status, '') AS participant_status,
       part.seed_number,
       part.checked_in_at,
       COALESCE((
           SELECT string_agg(dp.picked_item, ' | ' ORDER BY dp.pick_number ASC)
             FROM draft_picks dp
            WHERE dp.participant_id = part.id AND dp.action_type = 'pick'
       ), '') AS drafted_umas,
       COALESCE(reg.admin_notes, '') AS admin_notes
  FROM registrations reg
  JOIN users u ON u.id = reg.user_id
  LEFT JOIN payments pay ON pay.registration_id = reg.id
  LEFT JOIN participants part ON part.registration_id = reg.id
  LEFT JOIN teams tm ON tm.id = part.team_id
 WHERE reg.organization_id = $1 AND reg.tournament_id = $2
 ORDER BY part.seed_number ASC NULLS LAST, reg.created_at ASC`

	rows, err := r.pool.Query(ctx, q, orgID, tournamentID)
	if err != nil {
		return "", nil, fmt.Errorf("export tournament players: %w", err)
	}
	defer rows.Close()

	out := make([]PlayerExportRow, 0)
	for rows.Next() {
		var row PlayerExportRow
		if err := rows.Scan(
			&row.PlayerID, &row.UmaID, &row.DiscordID, &row.DiscordUsername, &row.ParticipantID,
			&row.Username, &row.DisplayName, &row.Email,
			&row.TeamName, &row.RegistrationStatus, &row.PaymentStatus,
			&row.ParticipantStatus, &row.SeedNumber, &row.CheckedInAt, &row.DraftedUmas, &row.AdminNotes,
		); err != nil {
			return "", nil, fmt.Errorf("scan player export row: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}
	return slug, out, nil
}

func (r *Repository) listTournamentPayments(ctx context.Context, orgID, tournamentID string) ([]Payment, error) {
	const q = `
SELECT p.id::text, p.registration_id::text, p.tournament_id::text, p.organization_id::text,
       p.user_id::text, u.username, reg.entry_display_name, p.amount, p.currency, p.status,
       COALESCE(p.provider, 'manual'), COALESCE(p.provider_order_id, ''),
       COALESCE(p.provider_payment_type, ''), COALESCE(p.provider_status, ''),
       COALESCE(p.snap_redirect_url, ''), p.refunded_amount,
       p.proof_reference, p.proof_note, p.submitted_at, p.verified_by::text,
       p.verification_reason, p.verified_at, p.created_at, p.updated_at
  FROM payments p
  JOIN users u ON u.id = p.user_id
  JOIN registrations reg ON reg.id = p.registration_id
 WHERE p.organization_id = $1 AND p.tournament_id = $2
 ORDER BY p.created_at DESC`

	rows, err := r.pool.Query(ctx, q, orgID, tournamentID)
	if err != nil {
		return nil, fmt.Errorf("list tournament payments: %w", err)
	}
	defer rows.Close()

	list := make([]Payment, 0)
	for rows.Next() {
		var p Payment
		if err := rows.Scan(
			&p.ID, &p.RegistrationID, &p.TournamentID, &p.OrganizationID,
			&p.UserID, &p.Username, &p.EntryDisplayName, &p.Amount, &p.Currency, &p.Status,
			&p.Provider, &p.ProviderOrderID, &p.ProviderPaymentType, &p.ProviderStatus,
			&p.SnapRedirectURL, &p.RefundedAmount,
			&p.ProofReference, &p.ProofNote, &p.SubmittedAt, &p.VerifiedBy,
			&p.VerificationReason, &p.VerifiedAt, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan payment: %w", err)
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payments: %w", err)
	}
	return list, nil
}

func (r *Repository) grantTournamentRole(
	ctx context.Context,
	orgID, tournamentID, actorUserID, identifier string,
	role identity.RoleCode,
	reason, requestID string,
	ip *netip.Addr,
) (StaffRoleAssignment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return StaffRoleAssignment{}, fmt.Errorf("begin grant tournament role tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM tournaments WHERE id = $1 AND organization_id = $2)`,
		tournamentID, orgID,
	).Scan(&exists); err != nil || !exists {
		if err != nil {
			return StaffRoleAssignment{}, fmt.Errorf("verify tournament exists: %w", err)
		}
		return StaffRoleAssignment{}, ErrNotFound
	}

	var staff StaffRoleAssignment
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, username, display_name
		   FROM users
		  WHERE (LOWER(email) = LOWER($1) OR username = LOWER($1)) AND status = 'active'`,
		strings.TrimSpace(identifier),
	).Scan(&staff.UserID, &staff.Username, &staff.DisplayName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return StaffRoleAssignment{}, ErrTargetUserNotFound
		}
		return StaffRoleAssignment{}, fmt.Errorf("lookup staff user: %w", err)
	}

	err = tx.QueryRow(
		ctx,
		`INSERT INTO role_assignments (user_id, role_code, scope_type, organization_id, tournament_id, granted_by, reason)
		 VALUES ($1, $2, 'tournament', $3, $4, $5, $6)
		 RETURNING id::text, role_code, reason, created_at`,
		staff.UserID, string(role), orgID, tournamentID, actorUserID, reason,
	).Scan(&staff.ID, &staff.RoleCode, &staff.Reason, &staff.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return StaffRoleAssignment{}, ErrTournamentRoleAssigned
		}
		return StaffRoleAssignment{}, fmt.Errorf("insert tournament role grant: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.role_granted",
		ResourceType:   "role_assignment",
		ResourceID:     staff.ID,
		Reason:         reason,
		AfterState: map[string]any{
			"user_id":  staff.UserID,
			"username": staff.Username,
			"role":     role,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return StaffRoleAssignment{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return StaffRoleAssignment{}, fmt.Errorf("commit grant tournament role tx: %w", err)
	}
	return staff, nil
}

func (r *Repository) listTournamentRoles(ctx context.Context, orgID, tournamentID string) ([]StaffRoleAssignment, error) {
	rows, err := r.pool.Query(
		ctx,
		`SELECT ra.id::text, u.id::text, u.username, u.display_name, ra.role_code, ra.reason, ra.created_at
		   FROM role_assignments ra
		   JOIN users u ON u.id = ra.user_id
		  WHERE ra.scope_type = 'tournament'
		    AND ra.organization_id = $1
		    AND ra.tournament_id = $2
		    AND ra.revoked_at IS NULL
		  ORDER BY ra.created_at ASC`,
		orgID, tournamentID,
	)
	if err != nil {
		return nil, fmt.Errorf("list tournament roles: %w", err)
	}
	defer rows.Close()

	list := make([]StaffRoleAssignment, 0)
	for rows.Next() {
		var s StaffRoleAssignment
		if err := rows.Scan(&s.ID, &s.UserID, &s.Username, &s.DisplayName, &s.RoleCode, &s.Reason, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan tournament role: %w", err)
		}
		list = append(list, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tournament roles: %w", err)
	}
	return list, nil
}

func (r *Repository) isOrgMember(ctx context.Context, orgID, userID string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(
		ctx,
		`SELECT EXISTS(
			SELECT 1 FROM organization_memberships
			 WHERE organization_id = $1 AND user_id = $2 AND status = 'active'
		)`,
		orgID, userID,
	).Scan(&ok)
	return ok, err
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
