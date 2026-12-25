package tournament

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

const inviteAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateTeamInviteCode() string {
	var b strings.Builder
	b.WriteString("OWI-")
	maxIdx := big.NewInt(int64(len(inviteAlphabet)))
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			b.WriteByte('X')
			continue
		}
		b.WriteByte(inviteAlphabet[n.Int64()])
	}
	return b.String()
}

func marshalRaceConditions(rc *TournamentRaceConditions) ([]byte, error) {
	if rc == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(rc)
}

func unmarshalRaceConditions(raw []byte) *TournamentRaceConditions {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == "null" {
		return nil
	}
	var rc TournamentRaceConditions
	if err := json.Unmarshal(raw, &rc); err != nil {
		return nil
	}
	if rc.Default == nil && len(rc.Rounds) == 0 {
		return nil
	}
	return &rc
}

// createCaptainTeam creates a new team in a team-mode tournament, sets the caller as Captain,
// generates a shareable invite_code, and creates the single team registration (+ 1x payment if paid).
func (r *Repository) createCaptainTeam(
	ctx context.Context,
	tournamentID, userID, teamName, teamTag, entryDisplayName, umaID, requestID string,
	ip *netip.Addr,
) (TeamDetail, Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return TeamDetail{}, Registration{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orgID, compMode, regType, currency, slug string
	var status TournamentStatus
	var feeAmount int64
	var maxParticipants, maxTeams, teamSize int
	if err := tx.QueryRow(
		ctx,
		`SELECT organization_id::text, slug, status, competition_mode, registration_type,
		        entry_fee_amount, entry_fee_currency, max_participants, max_teams, team_size
		   FROM tournaments
		  WHERE id = $1
		  FOR UPDATE`,
		tournamentID,
	).Scan(&orgID, &slug, &status, &compMode, &regType, &feeAmount, &currency, &maxParticipants, &maxTeams, &teamSize); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TeamDetail{}, Registration{}, ErrNotFound
		}
		return TeamDetail{}, Registration{}, err
	}
	if status != StatusRegistrationOpen {
		return TeamDetail{}, Registration{}, ErrRegistrationClosed
	}
	if compMode != "team" {
		return TeamDetail{}, Registration{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "competition_mode", Message: "this tournament is individual mode; register directly without creating a team"}}}
	}

	var activeTeamCount int
	if err := tx.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM teams WHERE tournament_id = $1 AND status NOT IN ('disbanded', 'disqualified')`,
		tournamentID,
	).Scan(&activeTeamCount); err != nil {
		return TeamDetail{}, Registration{}, err
	}
	if activeTeamCount >= maxTeams {
		return TeamDetail{}, Registration{}, ErrCapacityFull
	}

	inviteCode := generateTeamInviteCode()
	var teamID string
	var createdAt = tx.QueryRow(
		ctx,
		`INSERT INTO teams (tournament_id, organization_id, name, tag, invite_code, status, captain_user_id)
		 VALUES ($1, $2, $3, $4, $5, 'forming', $6)
		 RETURNING id::text`,
		tournamentID, orgID, teamName, teamTag, inviteCode, userID,
	)
	if err := createdAt.Scan(&teamID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return TeamDetail{}, Registration{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "team_name", Message: "team name is already taken in this tournament"}}}
		}
		return TeamDetail{}, Registration{}, err
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO team_members (team_id, user_id, member_role) VALUES ($1, $2, 'captain')`,
		teamID, userID,
	); err != nil {
		return TeamDetail{}, Registration{}, err
	}

	regStatus := RegConfirmed
	if regType == "paid" {
		regStatus = RegAwaitingPayment
	}

	var reg Registration
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO registrations (tournament_id, organization_id, user_id, entry_display_name, uma_id, team_id, team_name, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id::text, tournament_id::text, organization_id::text, user_id::text,
		           entry_display_name, uma_id, team_id::text, team_name, status, rejection_reason, created_at, updated_at`,
		tournamentID, orgID, userID, entryDisplayName, umaID, teamID, teamName, string(regStatus),
	).Scan(
		&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
		&reg.EntryDisplayName, &reg.UmaID, &reg.TeamID, &reg.TeamName, &reg.Status, &reg.RejectionReason, &reg.CreatedAt, &reg.UpdatedAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return TeamDetail{}, Registration{}, ErrAlreadyRegistered
		}
		return TeamDetail{}, Registration{}, err
	}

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
			return TeamDetail{}, Registration{}, err
		}
		reg.Payment = &pay
	} else {
		var part Participant
		if err := tx.QueryRow(
			ctx,
			`INSERT INTO participants (tournament_id, organization_id, registration_id, user_id, team_id, display_name, uma_id, status)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, 'confirmed')
			 RETURNING id::text, tournament_id::text, registration_id::text, user_id::text,
			           team_id::text, display_name, uma_id, status, seed_number, checked_in_at, created_at`,
			tournamentID, orgID, reg.ID, userID, teamID, entryDisplayName, umaID,
		).Scan(
			&part.ID, &part.TournamentID, &part.RegistrationID, &part.UserID,
			&part.TeamID, &part.DisplayName, &part.UmaID, &part.Status, &part.SeedNumber, &part.CheckedInAt, &part.CreatedAt,
		); err != nil {
			return TeamDetail{}, Registration{}, err
		}
		reg.Participant = &part
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &userID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "team.captain_registered",
		ResourceType:   "team",
		ResourceID:     teamID,
		AfterState: map[string]any{
			"team_name":   teamName,
			"invite_code": inviteCode,
			"reg_status":  reg.Status,
		},
		RequestID: requestID,
		IPAddress: ip,
	}); err != nil {
		return TeamDetail{}, Registration{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return TeamDetail{}, Registration{}, err
	}

	detail, err := r.getTeamDetailByID(ctx, teamID, true)
	if err != nil {
		return TeamDetail{}, reg, err
	}
	return detail, reg, nil
}

// joinTeamByInviteCode joins an existing team via its shareable invite code (or direct invitation).
// Teammates NEVER create a second payment row: they inherit the Captain's confirmation status!
func (r *Repository) joinTeamByInviteCode(
	ctx context.Context,
	tournamentID, userID, inviteCode, entryDisplayName, umaID, requestID string,
	ip *netip.Addr,
) (TeamDetail, Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return TeamDetail{}, Registration{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var teamID, orgID, teamName, teamStatus, captainUserID string
	var tStatus TournamentStatus
	var teamSize int
	err = tx.QueryRow(
		ctx,
		`SELECT tm.id::text, tm.organization_id::text, tm.name, tm.status, tm.captain_user_id::text,
		        t.status, t.team_size
		   FROM teams tm
		   JOIN tournaments t ON t.id = tm.tournament_id
		  WHERE tm.tournament_id = $1 AND UPPER(tm.invite_code) = UPPER($2)
		  FOR UPDATE OF tm`,
		tournamentID, strings.TrimSpace(inviteCode),
	).Scan(&teamID, &orgID, &teamName, &teamStatus, &captainUserID, &tStatus, &teamSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamDetail{}, Registration{}, ErrTeamInviteInvalid
	}
	if err != nil {
		return TeamDetail{}, Registration{}, err
	}

	return r.joinLockedTeamTx(ctx, tx, tournamentID, orgID, teamID, teamName, teamStatus, captainUserID, tStatus, teamSize, userID, entryDisplayName, umaID, requestID, ip)
}

func (r *Repository) joinLockedTeamTx(
	ctx context.Context,
	tx pgx.Tx,
	tournamentID, orgID, teamID, teamName, teamStatus, captainUserID string,
	tStatus TournamentStatus,
	teamSize int,
	userID, entryDisplayName, umaID, requestID string,
	ip *netip.Addr,
) (TeamDetail, Registration, error) {
	if tStatus != StatusRegistrationOpen && tStatus != StatusRegistrationClosed && tStatus != StatusCheckIn {
		return TeamDetail{}, Registration{}, ErrRegistrationClosed
	}
	if teamStatus == "locked" || teamStatus == "disbanded" || teamStatus == "disqualified" {
		return TeamDetail{}, Registration{}, ErrTeamFull
	}

	var memberCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM team_members WHERE team_id = $1`, teamID).Scan(&memberCount); err != nil {
		return TeamDetail{}, Registration{}, err
	}
	if memberCount >= teamSize {
		return TeamDetail{}, Registration{}, ErrTeamFull
	}

	// Inherit team confirmation status from Captain's registration (Captain pays 1x per team!).
	var captainRegStatus RegistrationStatus
	if err := tx.QueryRow(
		ctx,
		`SELECT status FROM registrations
		  WHERE tournament_id = $1 AND user_id = $2 AND status NOT IN ('rejected', 'cancelled', 'withdrawn')
		  ORDER BY created_at DESC LIMIT 1`,
		tournamentID, captainUserID,
	).Scan(&captainRegStatus); err != nil {
		captainRegStatus = RegPending
	}

	memberRegStatus := RegAwaitingPayment
	if captainRegStatus == RegConfirmed {
		memberRegStatus = RegConfirmed
	} else if captainRegStatus == RegPaymentSubmitted {
		memberRegStatus = RegPaymentSubmitted
	}

	var reg Registration
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO registrations (tournament_id, organization_id, user_id, entry_display_name, uma_id, team_id, team_name, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id::text, tournament_id::text, organization_id::text, user_id::text,
		           entry_display_name, uma_id, team_id::text, team_name, status, rejection_reason, created_at, updated_at`,
		tournamentID, orgID, userID, entryDisplayName, umaID, teamID, teamName, string(memberRegStatus),
	).Scan(
		&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
		&reg.EntryDisplayName, &reg.UmaID, &reg.TeamID, &reg.TeamName, &reg.Status, &reg.RejectionReason, &reg.CreatedAt, &reg.UpdatedAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return TeamDetail{}, Registration{}, ErrAlreadyRegistered
		}
		return TeamDetail{}, Registration{}, err
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO team_members (team_id, user_id, member_role) VALUES ($1, $2, 'member')
		 ON CONFLICT (team_id, user_id) DO NOTHING`,
		teamID, userID,
	); err != nil {
		return TeamDetail{}, Registration{}, err
	}

	if umaID != "" {
		_, _ = tx.Exec(ctx, `UPDATE users SET uma_id = $2, updated_at = NOW() WHERE id = $1 AND uma_id = ''`, userID, umaID)
	}

	// Mark any pending direct invite as accepted.
	_, _ = tx.Exec(
		ctx,
		`UPDATE team_invitations SET status = 'accepted', responded_at = NOW()
		  WHERE team_id = $1 AND invited_user_id = $2 AND status = 'pending'`,
		teamID, userID,
	)

	// If Captain is already confirmed, immediately confirm teammate as participant!
	if memberRegStatus == RegConfirmed {
		var part Participant
		if err := tx.QueryRow(
			ctx,
			`INSERT INTO participants (tournament_id, organization_id, registration_id, user_id, team_id, display_name, uma_id, status)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, 'confirmed')
			 ON CONFLICT (tournament_id, user_id) DO UPDATE SET team_id = EXCLUDED.team_id, status = 'confirmed', updated_at = NOW()
			 RETURNING id::text, tournament_id::text, registration_id::text, user_id::text,
			           team_id::text, display_name, uma_id, status, seed_number, checked_in_at, created_at`,
			tournamentID, orgID, reg.ID, userID, teamID, entryDisplayName, umaID,
		).Scan(
			&part.ID, &part.TournamentID, &part.RegistrationID, &part.UserID,
			&part.TeamID, &part.DisplayName, &part.UmaID, &part.Status, &part.SeedNumber, &part.CheckedInAt, &part.CreatedAt,
		); err != nil {
			return TeamDetail{}, Registration{}, err
		}
		reg.Participant = &part
	}

	if memberCount+1 >= teamSize {
		_, _ = tx.Exec(ctx, `UPDATE teams SET status = 'complete', updated_at = NOW() WHERE id = $1 AND status = 'forming'`, teamID)
	}

	_, _ = tx.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 VALUES ($1, $2, 'registration', $3, $4, '/app')`,
		captainUserID, tournamentID,
		fmt.Sprintf("Anggota Baru Bergabung ke Tim %s", teamName),
		fmt.Sprintf("%s telah bergabung ke roster tim kamu (%d/%d pemain).", entryDisplayName, memberCount+1, teamSize),
	)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &userID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "team.member_joined",
		ResourceType:   "team",
		ResourceID:     teamID,
		AfterState:     map[string]any{"team_name": teamName, "member_user_id": userID, "reg_status": reg.Status},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return TeamDetail{}, Registration{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return TeamDetail{}, Registration{}, err
	}

	detail, err := r.getTeamDetailByID(ctx, teamID, true)
	if err != nil {
		return TeamDetail{}, reg, err
	}
	return detail, reg, nil
}

// inviteUserToTeam allows a Team Captain to send an in-app direct invitation by username, Discord username, or email.
func (r *Repository) inviteUserToTeam(
	ctx context.Context,
	tournamentID, teamID, captainUserID, identifier, requestID string,
	ip *netip.Addr,
) (TeamInvitation, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return TeamInvitation{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orgID, teamName, actualCaptain, teamStatus, tournTitle, tournSlug string
	var teamSize int
	err = tx.QueryRow(
		ctx,
		`SELECT tm.organization_id::text, tm.name, tm.captain_user_id::text, tm.status, t.title, t.slug, t.team_size
		   FROM teams tm
		   JOIN tournaments t ON t.id = tm.tournament_id
		  WHERE tm.id = $1 AND tm.tournament_id = $2
		  FOR UPDATE OF tm`,
		teamID, tournamentID,
	).Scan(&orgID, &teamName, &actualCaptain, &teamStatus, &tournTitle, &tournSlug, &teamSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamInvitation{}, ErrNotFound
	}
	if err != nil {
		return TeamInvitation{}, err
	}
	if actualCaptain != captainUserID {
		return TeamInvitation{}, ErrNotTeamCaptain
	}
	if teamStatus == "locked" || teamStatus == "disbanded" {
		return TeamInvitation{}, ErrTeamFull
	}

	var memberCount int
	_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM team_members WHERE team_id = $1`, teamID).Scan(&memberCount)
	if memberCount >= teamSize {
		return TeamInvitation{}, ErrTeamFull
	}

	cleanIdent := strings.TrimPrefix(strings.TrimSpace(identifier), "@")
	var targetUserID, targetUsername, targetDisplayName string
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, username, display_name
		   FROM users
		  WHERE status = 'active'
		    AND (LOWER(username) = LOWER($1) OR LOWER(email) = LOWER($1) OR LOWER(discord_username) = LOWER($1))
		  LIMIT 1`,
		cleanIdent,
	).Scan(&targetUserID, &targetUsername, &targetDisplayName)
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamInvitation{}, ErrTargetUserNotFound
	}
	if err != nil {
		return TeamInvitation{}, err
	}
	if targetUserID == captainUserID {
		return TeamInvitation{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "identifier", Message: "cannot invite yourself"}}}
	}

	var alreadyInTournament bool
	_ = tx.QueryRow(
		ctx,
		`SELECT EXISTS(
			SELECT 1 FROM registrations
			 WHERE tournament_id = $1 AND user_id = $2 AND status NOT IN ('rejected', 'cancelled', 'withdrawn')
		)`,
		tournamentID, targetUserID,
	).Scan(&alreadyInTournament)
	if alreadyInTournament {
		return TeamInvitation{}, ErrAlreadyRegistered
	}

	var captainName string
	_ = tx.QueryRow(ctx, `SELECT display_name FROM users WHERE id = $1`, captainUserID).Scan(&captainName)

	var inv TeamInvitation
	err = tx.QueryRow(
		ctx,
		`INSERT INTO team_invitations (team_id, tournament_id, organization_id, invited_by_user_id, invited_user_id, status)
		 VALUES ($1, $2, $3, $4, $5, 'pending')
		 RETURNING id::text, team_id::text, tournament_id::text, invited_by_user_id::text, invited_user_id::text, status, created_at`,
		teamID, tournamentID, orgID, captainUserID, targetUserID,
	).Scan(&inv.ID, &inv.TeamID, &inv.TournamentID, &inv.InvitedByUserID, &inv.InvitedUserID, &inv.Status, &inv.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return TeamInvitation{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "identifier", Message: "an active invitation is already pending for this player"}}}
		}
		return TeamInvitation{}, err
	}
	inv.TeamName = teamName
	inv.TournamentTitle = tournTitle
	inv.TournamentSlug = tournSlug
	inv.InvitedByName = captainName
	inv.InvitedUsername = targetUsername
	inv.InvitedDisplayName = targetDisplayName

	_, _ = tx.Exec(
		ctx,
		`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
		 VALUES ($1, $2, 'registration', $3, $4, '/app')`,
		targetUserID, tournamentID,
		fmt.Sprintf("Undangan Tim: %s (%s)", teamName, tournTitle),
		fmt.Sprintf("%s mengundang kamu bergabung ke tim %s. Buka Portal Peserta untuk menerima undangan!", captainName, teamName),
	)

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &captainUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "team.invitation_sent",
		ResourceType:   "team_invitation",
		ResourceID:     inv.ID,
		AfterState:     map[string]any{"team_id": teamID, "invited_user_id": targetUserID},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return TeamInvitation{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return TeamInvitation{}, err
	}
	return inv, nil
}

func (r *Repository) listMyTeamInvitations(ctx context.Context, userID string) ([]TeamInvitation, error) {
	rows, err := r.pool.Query(
		ctx,
		`SELECT ti.id::text, ti.team_id::text, tm.name, ti.tournament_id::text, t.title, t.slug,
		        ti.invited_by_user_id::text, cap.display_name, ti.invited_user_id::text,
		        invu.username, invu.display_name, ti.status, ti.created_at, ti.responded_at
		   FROM team_invitations ti
		   JOIN teams tm ON tm.id = ti.team_id
		   JOIN tournaments t ON t.id = ti.tournament_id
		   JOIN users cap ON cap.id = ti.invited_by_user_id
		   JOIN users invu ON invu.id = ti.invited_user_id
		  WHERE ti.invited_user_id = $1 AND ti.status = 'pending'
		  ORDER BY ti.created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]TeamInvitation, 0)
	for rows.Next() {
		var inv TeamInvitation
		if err := rows.Scan(
			&inv.ID, &inv.TeamID, &inv.TeamName, &inv.TournamentID, &inv.TournamentTitle, &inv.TournamentSlug,
			&inv.InvitedByUserID, &inv.InvitedByName, &inv.InvitedUserID,
			&inv.InvitedUsername, &inv.InvitedDisplayName, &inv.Status, &inv.CreatedAt, &inv.RespondedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (r *Repository) respondTeamInvitation(
	ctx context.Context,
	invitationID, userID, decision, entryDisplayName, umaID, requestID string,
	ip *netip.Addr,
) (*TeamDetail, *Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var teamID, tournamentID, orgID, invitedUserID, invStatus string
	var teamName, teamStatus, captainUserID string
	var tStatus TournamentStatus
	var teamSize int
	err = tx.QueryRow(
		ctx,
		`SELECT ti.team_id::text, ti.tournament_id::text, ti.organization_id::text, ti.invited_user_id::text, ti.status,
		        tm.name, tm.status, tm.captain_user_id::text, t.status, t.team_size
		   FROM team_invitations ti
		   JOIN teams tm ON tm.id = ti.team_id
		   JOIN tournaments t ON t.id = ti.tournament_id
		  WHERE ti.id = $1
		  FOR UPDATE OF ti, tm`,
		invitationID,
	).Scan(&teamID, &tournamentID, &orgID, &invitedUserID, &invStatus, &teamName, &teamStatus, &captainUserID, &tStatus, &teamSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrTeamInviteInvalid
	}
	if err != nil {
		return nil, nil, err
	}
	if invitedUserID != userID {
		return nil, nil, ErrForbidden
	}
	if invStatus != "pending" {
		return nil, nil, ErrTeamInviteInvalid
	}

	if decision == "decline" {
		if _, err := tx.Exec(ctx, `UPDATE team_invitations SET status = 'declined', responded_at = NOW() WHERE id = $1`, invitationID); err != nil {
			return nil, nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, nil, err
		}
		return nil, nil, nil
	}

	detail, reg, err := r.joinLockedTeamTx(ctx, tx, tournamentID, orgID, teamID, teamName, teamStatus, captainUserID, tStatus, teamSize, userID, entryDisplayName, umaID, requestID, ip)
	if err != nil {
		return nil, nil, err
	}
	return &detail, &reg, nil
}

func (r *Repository) removeTeamMember(
	ctx context.Context,
	tournamentID, teamID, targetUserID, actorUserID string,
	isStaff bool,
	requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var orgID, captainUserID, teamStatus string
	err = tx.QueryRow(
		ctx,
		`SELECT organization_id::text, captain_user_id::text, status
		   FROM teams WHERE id = $1 AND tournament_id = $2 FOR UPDATE`,
		teamID, tournamentID,
	).Scan(&orgID, &captainUserID, &teamStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !isStaff && actorUserID != captainUserID && actorUserID != targetUserID {
		return ErrNotTeamCaptain
	}
	if targetUserID == captainUserID {
		return &ValidationError{Fields: []httpserver.FieldError{{Field: "member_user_id", Message: "captain cannot be removed; withdraw or disband team instead"}}}
	}
	if teamStatus == "locked" && !isStaff {
		return ErrTeamFull
	}

	tag, err := tx.Exec(ctx, `DELETE FROM team_members WHERE team_id = $1 AND user_id = $2 AND member_role <> 'captain'`, teamID, targetUserID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, _ = tx.Exec(
		ctx,
		`UPDATE registrations SET status = 'withdrawn', updated_at = NOW()
		  WHERE tournament_id = $1 AND user_id = $2 AND team_id = $3 AND status NOT IN ('rejected', 'cancelled', 'withdrawn')`,
		tournamentID, targetUserID, teamID,
	)
	_, _ = tx.Exec(
		ctx,
		`UPDATE participants SET status = 'withdrawn', team_id = NULL, updated_at = NOW()
		  WHERE tournament_id = $1 AND user_id = $2 AND team_id = $3`,
		tournamentID, targetUserID, teamID,
	)
	_, _ = tx.Exec(ctx, `UPDATE teams SET status = 'forming', updated_at = NOW() WHERE id = $1 AND status = 'complete'`, teamID)

	_ = audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "team.member_removed",
		ResourceType:   "team",
		ResourceID:     teamID,
		AfterState:     map[string]any{"removed_user_id": targetUserID},
		RequestID:      requestID,
		IPAddress:      ip,
	})

	return tx.Commit(ctx)
}

func (r *Repository) listTournamentTeamDetails(ctx context.Context, tournamentID, viewerUserID string, isStaff bool) ([]TeamDetail, error) {
	rows, err := r.pool.Query(
		ctx,
		`SELECT tm.id::text, tm.tournament_id::text, tm.name, tm.tag, tm.status,
		        tm.captain_user_id::text, cap.display_name, tm.invite_code, t.team_size, tm.created_at,
		        COALESCE(creg.status, ''), COALESCE(cpay.status, 'free')
		   FROM teams tm
		   JOIN tournaments t ON t.id = tm.tournament_id
		   JOIN users cap ON cap.id = tm.captain_user_id
		   LEFT JOIN registrations creg
		     ON creg.tournament_id = tm.tournament_id
		    AND creg.user_id = tm.captain_user_id
		    AND creg.status NOT IN ('rejected', 'cancelled', 'withdrawn')
		   LEFT JOIN payments cpay ON cpay.registration_id = creg.id
		  WHERE tm.tournament_id = $1 AND tm.status <> 'disbanded'
		  ORDER BY tm.created_at ASC`,
		tournamentID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	teams := make([]TeamDetail, 0)
	byID := make(map[string]int)
	for rows.Next() {
		var td TeamDetail
		if err := rows.Scan(
			&td.ID, &td.TournamentID, &td.Name, &td.Tag, &td.Status,
			&td.CaptainUserID, &td.CaptainName, &td.InviteCode, &td.MaxSize, &td.CreatedAt,
			&td.RegistrationStatus, &td.PaymentStatus,
		); err != nil {
			return nil, err
		}
		td.Members = []TeamMemberInfo{}
		byID[td.ID] = len(teams)
		teams = append(teams, td)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(teams) == 0 {
		return teams, nil
	}

	mRows, err := r.pool.Query(
		ctx,
		`SELECT m.team_id::text, u.id::text, u.username,
		        COALESCE(NULLIF(reg.entry_display_name, ''), u.display_name),
		        COALESCE(NULLIF(reg.uma_id, ''), u.uma_id, ''),
		        COALESCE(NULLIF(reg.discord_username, ''), u.discord_username, ''),
		        m.member_role, COALESCE(reg.status, ''), COALESCE(part.status, ''), m.created_at
		   FROM team_members m
		   JOIN teams tm ON tm.id = m.team_id
		   JOIN users u ON u.id = m.user_id
		   LEFT JOIN registrations reg
		     ON reg.tournament_id = tm.tournament_id
		    AND reg.user_id = m.user_id
		    AND reg.status NOT IN ('rejected', 'cancelled', 'withdrawn')
		   LEFT JOIN participants part ON part.registration_id = reg.id
		  WHERE tm.tournament_id = $1
		  ORDER BY CASE WHEN m.member_role = 'captain' THEN 0 ELSE 1 END, m.created_at ASC`,
		tournamentID,
	)
	if err != nil {
		return nil, err
	}
	defer mRows.Close()

	for mRows.Next() {
		var teamID string
		var mi TeamMemberInfo
		if err := mRows.Scan(
			&teamID, &mi.UserID, &mi.Username, &mi.DisplayName, &mi.UmaID, &mi.DiscordUsername,
			&mi.MemberRole, &mi.RegistrationStatus, &mi.ParticipantStatus, &mi.JoinedAt,
		); err != nil {
			return nil, err
		}
		if idx, ok := byID[teamID]; ok {
			teams[idx].Members = append(teams[idx].Members, mi)
			teams[idx].MemberCount = len(teams[idx].Members)
		}
	}
	if err := mRows.Err(); err != nil {
		return nil, err
	}

	// Hide invite_code from non-members/non-staff so uninvited players cannot hijack private team slots.
	for i := range teams {
		if isStaff || (viewerUserID != "" && teams[i].CaptainUserID == viewerUserID) {
			continue
		}
		isMember := false
		for _, m := range teams[i].Members {
			if viewerUserID != "" && m.UserID == viewerUserID {
				isMember = true
				break
			}
		}
		if !isMember {
			teams[i].InviteCode = ""
		}
	}
	return teams, nil
}

func (r *Repository) getTeamDetailByID(ctx context.Context, teamID string, includeInviteCode bool) (TeamDetail, error) {
	var tournamentID string
	if err := r.pool.QueryRow(ctx, `SELECT tournament_id::text FROM teams WHERE id = $1`, teamID).Scan(&tournamentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TeamDetail{}, ErrNotFound
		}
		return TeamDetail{}, err
	}
	list, err := r.listTournamentTeamDetails(ctx, tournamentID, "", includeInviteCode)
	if err != nil {
		return TeamDetail{}, err
	}
	for _, tm := range list {
		if tm.ID == teamID {
			return tm, nil
		}
	}
	return TeamDetail{}, ErrNotFound
}

// confirmTeamTeammatesTx automatically confirms every pending/awaiting_payment teammate registration
// belonging to teamID when the Team Captain's registration is confirmed (Captain pays 1x per team).
func confirmTeamTeammatesTx(
	ctx context.Context,
	tx pgx.Tx,
	orgID, tournamentID, teamID, captainRegID, actorUserID string,
) error {
	rows, err := tx.Query(
		ctx,
		`SELECT id::text, user_id::text, entry_display_name, uma_id
		   FROM registrations
		  WHERE tournament_id = $1 AND team_id = $2 AND id <> $3
		    AND status IN ('pending', 'awaiting_payment', 'payment_submitted')
		  FOR UPDATE`,
		tournamentID, teamID, captainRegID,
	)
	if err != nil {
		return err
	}
	type pendingMember struct {
		regID, userID, name, umaID string
	}
	var members []pendingMember
	for rows.Next() {
		var m pendingMember
		if err := rows.Scan(&m.regID, &m.userID, &m.name, &m.umaID); err != nil {
			rows.Close()
			return err
		}
		members = append(members, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, m := range members {
		if _, err := tx.Exec(
			ctx,
			`UPDATE registrations SET status = 'confirmed', reviewed_by = $2, reviewed_at = NOW(), updated_at = NOW() WHERE id = $1`,
			m.regID, actorUserID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO participants (tournament_id, organization_id, registration_id, user_id, team_id, display_name, uma_id, status)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, 'confirmed')
			 ON CONFLICT (tournament_id, user_id) DO UPDATE SET team_id = EXCLUDED.team_id, status = 'confirmed', updated_at = NOW()`,
			tournamentID, orgID, m.regID, m.userID, teamID, m.name, m.umaID,
		); err != nil {
			return err
		}
		_, _ = tx.Exec(
			ctx,
			`INSERT INTO notifications (user_id, tournament_id, category, title, message, action_url)
			 VALUES ($1, $2, 'registration', 'Slot Tim Terkonfirmasi!', 'Pembayaran kapten tim telah diverifikasi dan seluruh roster tim kamu sekarang terkonfirmasi.', '/app')`,
			m.userID, tournamentID,
		)
	}
	return nil
}
