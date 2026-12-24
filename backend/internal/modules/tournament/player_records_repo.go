package tournament

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/security"
)

var nonAlnumRegex = regexp.MustCompile(`[^a-z0-9_]+`)

// AdminCreatePlayerInput allows Organizers/Admins to register a player directly (free or paid).
type AdminCreatePlayerInput struct {
	Email            string
	Username         string
	EntryDisplayName string
	UmaID            string
	DiscordID        string
	DiscordUsername  string
	TeamName         string
	AdminNotes       string
	SeedNumber       *int
	AutoConfirm      bool
	RequestID        string
	IPAddress        *netip.Addr
}

// AdminUpdatePlayerInput updates registration & participant metadata in one atomic transaction.
type AdminUpdatePlayerInput struct {
	EntryDisplayName  string
	UmaID             string
	DiscordID         string
	DiscordUsername   string
	TeamName          string
	AdminNotes        string
	SeedNumber        *int
	ParticipantStatus *ParticipantStatus
	Reason            string
	RequestID         string
	IPAddress         *netip.Addr
}

// DiscordConfigInput updates tournament-scoped Discord announcement channel settings.
type DiscordConfigInput struct {
	GuildID         string
	ChannelID       string
	RoleID          string
	AnnounceEnabled bool
	RequestID       string
	IPAddress       *netip.Addr
}

func (r *Repository) adminCreatePlayerRegistration(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	in AdminCreatePlayerInput,
) (Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Registration{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var compMode, regType, currency string
	var feeAmount int64
	var maxParticipants, teamSize int
	if err := tx.QueryRow(
		ctx,
		`SELECT competition_mode, registration_type, entry_fee_amount, entry_fee_currency, max_participants, team_size
		   FROM tournaments WHERE id = $1 AND organization_id = $2 FOR UPDATE`,
		tournamentID, orgID,
	).Scan(&compMode, &regType, &feeAmount, &currency, &maxParticipants, &teamSize); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Registration{}, ErrNotFound
		}
		return Registration{}, err
	}

	var activeCount int
	_ = tx.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM registrations WHERE tournament_id = $1 AND status NOT IN ('rejected', 'cancelled', 'withdrawn')`,
		tournamentID,
	).Scan(&activeCount)
	if activeCount >= maxParticipants {
		return Registration{}, ErrCapacityFull
	}

	userID, username, email, err := resolveOrCreatePlayerUserTx(ctx, tx, in.Email, in.Username, in.EntryDisplayName, in.UmaID, in.DiscordID, in.DiscordUsername)
	if err != nil {
		return Registration{}, err
	}

	// Check if user already has an active registration in this tournament.
	var existingRegID string
	err = tx.QueryRow(
		ctx,
		`SELECT id::text FROM registrations WHERE tournament_id = $1 AND user_id = $2 AND status NOT IN ('rejected', 'cancelled', 'withdrawn')`,
		tournamentID, userID,
	).Scan(&existingRegID)
	if err == nil && existingRegID != "" {
		return Registration{}, ErrAlreadyRegistered
	}

	regStatus := RegConfirmed
	if regType == "paid" && !in.AutoConfirm {
		regStatus = RegAwaitingPayment
	}

	var reg Registration
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO registrations (
			tournament_id, organization_id, user_id, entry_display_name, uma_id,
			discord_id, discord_username, team_name, admin_notes, status, reviewed_by, reviewed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NOW())
		 RETURNING id::text, tournament_id::text, organization_id::text, user_id::text,
		           entry_display_name, uma_id, discord_id, discord_username, team_name, admin_notes,
		           status, rejection_reason, created_at, updated_at`,
		tournamentID, orgID, userID, in.EntryDisplayName, in.UmaID,
		in.DiscordID, in.DiscordUsername, in.TeamName, in.AdminNotes, string(regStatus), actorUserID,
	).Scan(
		&reg.ID, &reg.TournamentID, &reg.OrganizationID, &reg.UserID,
		&reg.EntryDisplayName, &reg.UmaID, &reg.DiscordID, &reg.DiscordUsername,
		&reg.TeamName, &reg.AdminNotes, &reg.Status, &reg.RejectionReason, &reg.CreatedAt, &reg.UpdatedAt,
	); err != nil {
		return Registration{}, fmt.Errorf("admin insert registration: %w", err)
	}
	reg.Username = username
	reg.Email = email

	if regType == "paid" {
		payStatus := "unpaid"
		verReason := ""
		if in.AutoConfirm {
			payStatus = "approved"
			verReason = "Admin manual registration import/override"
		}
		var pay Payment
		if err := tx.QueryRow(
			ctx,
			`INSERT INTO payments (
				registration_id, tournament_id, organization_id, user_id, amount, currency,
				status, provider, verification_reason, verified_by, verified_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,'manual',$8,$9, CASE WHEN $7='approved' THEN NOW() ELSE NULL END)
			 RETURNING id::text, registration_id::text, tournament_id::text, organization_id::text,
			           user_id::text, amount, currency, status, proof_reference, proof_note,
			           submitted_at, verified_by::text, verification_reason, verified_at, created_at, updated_at`,
			reg.ID, tournamentID, orgID, userID, feeAmount, currency, payStatus, verReason,
			nullableUUID(in.AutoConfirm, actorUserID),
		).Scan(
			&pay.ID, &pay.RegistrationID, &pay.TournamentID, &pay.OrganizationID,
			&pay.UserID, &pay.Amount, &pay.Currency, &pay.Status, &pay.ProofReference, &pay.ProofNote,
			&pay.SubmittedAt, &pay.VerifiedBy, &pay.VerificationReason, &pay.VerifiedAt, &pay.CreatedAt, &pay.UpdatedAt,
		); err != nil {
			return Registration{}, fmt.Errorf("admin insert payment: %w", err)
		}
		reg.Payment = &pay
	}

	if regStatus == RegConfirmed {
		part, err := createParticipantTx(ctx, tx, tournamentID, orgID, reg.ID, userID, in.EntryDisplayName, in.UmaID, compMode, in.TeamName, teamSize)
		if err != nil {
			return Registration{}, err
		}
		_, _ = tx.Exec(
			ctx,
			`UPDATE participants SET discord_id = $2, discord_username = $3, admin_notes = $4, seed_number = COALESCE($5, seed_number), updated_at = NOW() WHERE id = $1`,
			part.ID, in.DiscordID, in.DiscordUsername, in.AdminNotes, in.SeedNumber,
		)
		part.DiscordID = in.DiscordID
		part.DiscordUsername = in.DiscordUsername
		part.AdminNotes = in.AdminNotes
		if in.SeedNumber != nil && *in.SeedNumber > 0 {
			part.SeedNumber = in.SeedNumber
		}
		reg.Participant = &part
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "registration.admin_created",
		ResourceType:   "registration",
		ResourceID:     reg.ID,
		AfterState: map[string]any{
			"entry_display_name": reg.EntryDisplayName,
			"uma_id":             reg.UmaID,
			"discord_id":         reg.DiscordID,
			"status":             reg.Status,
		},
		RequestID: in.RequestID,
		IPAddress: in.IPAddress,
	}); err != nil {
		return Registration{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Registration{}, err
	}
	return reg, nil
}

func (r *Repository) adminUpdateRegistrationRecord(
	ctx context.Context,
	orgID, tournamentID, registrationID, actorUserID string,
	in AdminUpdatePlayerInput,
) (Registration, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Registration{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prev Registration
	if err := tx.QueryRow(
		ctx,
		`SELECT id::text, tournament_id::text, organization_id::text, user_id::text,
		        entry_display_name, uma_id, discord_id, discord_username, team_name, admin_notes,
		        status, rejection_reason, created_at, updated_at
		   FROM registrations
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3
		  FOR UPDATE`,
		registrationID, orgID, tournamentID,
	).Scan(
		&prev.ID, &prev.TournamentID, &prev.OrganizationID, &prev.UserID,
		&prev.EntryDisplayName, &prev.UmaID, &prev.DiscordID, &prev.DiscordUsername,
		&prev.TeamName, &prev.AdminNotes, &prev.Status, &prev.RejectionReason, &prev.CreatedAt, &prev.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Registration{}, ErrNotFound
		}
		return Registration{}, err
	}

	nextName := strings.TrimSpace(in.EntryDisplayName)
	if nextName == "" {
		nextName = prev.EntryDisplayName
	}

	var updated Registration
	if err := tx.QueryRow(
		ctx,
		`UPDATE registrations
		    SET entry_display_name = $2,
		        uma_id = $3,
		        discord_id = $4,
		        discord_username = $5,
		        team_name = $6,
		        admin_notes = $7,
		        updated_at = NOW()
		  WHERE id = $1
		 RETURNING id::text, tournament_id::text, organization_id::text, user_id::text,
		           entry_display_name, uma_id, discord_id, discord_username, team_name, admin_notes,
		           status, rejection_reason, created_at, updated_at`,
		registrationID, nextName, in.UmaID, in.DiscordID, in.DiscordUsername, in.TeamName, in.AdminNotes,
	).Scan(
		&updated.ID, &updated.TournamentID, &updated.OrganizationID, &updated.UserID,
		&updated.EntryDisplayName, &updated.UmaID, &updated.DiscordID, &updated.DiscordUsername,
		&updated.TeamName, &updated.AdminNotes, &updated.Status, &updated.RejectionReason, &updated.CreatedAt, &updated.UpdatedAt,
	); err != nil {
		return Registration{}, err
	}

	// Sync matching participant row if already confirmed.
	var part Participant
	pErr := tx.QueryRow(
		ctx,
		`SELECT id::text, status, seed_number FROM participants WHERE registration_id = $1 FOR UPDATE`,
		registrationID,
	).Scan(&part.ID, &part.Status, &part.SeedNumber)
	if pErr == nil {
		nextPartStatus := part.Status
		if in.ParticipantStatus != nil && *in.ParticipantStatus != "" {
			nextPartStatus = *in.ParticipantStatus
		}
		nextSeed := part.SeedNumber
		if in.SeedNumber != nil {
			if *in.SeedNumber <= 0 {
				nextSeed = nil
			} else {
				v := *in.SeedNumber
				nextSeed = &v
			}
		}
		if err := tx.QueryRow(
			ctx,
			`UPDATE participants
			    SET display_name = $2, uma_id = $3, discord_id = $4, discord_username = $5,
			        admin_notes = $6, status = $7, seed_number = $8, updated_at = NOW()
			  WHERE id = $1
			 RETURNING id::text, tournament_id::text, registration_id::text, user_id::text,
			           team_id::text, display_name, uma_id, discord_id, discord_username,
			           admin_notes, status, seed_number, checked_in_at, created_at`,
			part.ID, nextName, in.UmaID, in.DiscordID, in.DiscordUsername, in.AdminNotes, string(nextPartStatus), nextSeed,
		).Scan(
			&part.ID, &part.TournamentID, &part.RegistrationID, &part.UserID,
			&part.TeamID, &part.DisplayName, &part.UmaID, &part.DiscordID, &part.DiscordUsername,
			&part.AdminNotes, &part.Status, &part.SeedNumber, &part.CheckedInAt, &part.CreatedAt,
		); err != nil {
			return Registration{}, err
		}
		updated.Participant = &part
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "registration.admin_updated",
		ResourceType:   "registration",
		ResourceID:     registrationID,
		Reason:         in.Reason,
		BeforeState: map[string]any{
			"entry_display_name": prev.EntryDisplayName,
			"uma_id":             prev.UmaID,
			"discord_id":         prev.DiscordID,
			"team_name":          prev.TeamName,
		},
		AfterState: map[string]any{
			"entry_display_name": updated.EntryDisplayName,
			"uma_id":             updated.UmaID,
			"discord_id":         updated.DiscordID,
			"team_name":          updated.TeamName,
			"admin_notes":        updated.AdminNotes,
		},
		RequestID: in.RequestID,
		IPAddress: in.IPAddress,
	}); err != nil {
		return Registration{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Registration{}, err
	}
	return updated, nil
}

func (r *Repository) adminDeleteRegistrationRecord(
	ctx context.Context,
	orgID, tournamentID, registrationID, actorUserID, reason, requestID string,
	ip *netip.Addr,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var entryName, regStatus string
	if err := tx.QueryRow(
		ctx,
		`SELECT entry_display_name, status FROM registrations
		  WHERE id = $1 AND organization_id = $2 AND tournament_id = $3 FOR UPDATE`,
		registrationID, orgID, tournamentID,
	).Scan(&entryName, &regStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	// Protect financial ledger integrity: settled/refunded payments cannot be hard-deleted.
	var settledPayCount int
	_ = tx.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM payments WHERE registration_id = $1 AND status IN ('approved', 'refunded')`,
		registrationID,
	).Scan(&settledPayCount)
	if settledPayCount > 0 {
		return fmt.Errorf("%w: cannot delete registration with approved/refunded payment history; reject or withdraw instead", ErrInvalidTransition)
	}

	// Protect competition history: participants with race results or draft picks cannot be hard-deleted.
	var partID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM participants WHERE registration_id = $1`, registrationID).Scan(&partID); err == nil {
		var scoredCount int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM race_result_entries WHERE participant_id = $1`, partID).Scan(&scoredCount)
		if scoredCount > 0 {
			return fmt.Errorf("%w: cannot delete participant with recorded race results; disqualify or withdraw instead", ErrInvalidTransition)
		}
		_, _ = tx.Exec(ctx, `DELETE FROM match_participants WHERE participant_id = $1`, partID)
		_, _ = tx.Exec(ctx, `DELETE FROM draft_picks WHERE participant_id = $1`, partID)
		_, _ = tx.Exec(ctx, `DELETE FROM standings WHERE participant_id = $1`, partID)
		_, _ = tx.Exec(ctx, `DELETE FROM participants WHERE id = $1`, partID)
	}

	_, _ = tx.Exec(ctx, `DELETE FROM payments WHERE registration_id = $1`, registrationID)
	if _, err := tx.Exec(ctx, `DELETE FROM registrations WHERE id = $1`, registrationID); err != nil {
		return fmt.Errorf("delete registration record: %w", err)
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "registration.admin_deleted",
		ResourceType:   "registration",
		ResourceID:     registrationID,
		Reason:         reason,
		BeforeState:    map[string]any{"entry_display_name": entryName, "status": regStatus},
		RequestID:      requestID,
		IPAddress:      ip,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// bulkImportPlayersCSV imports players row-by-row from UTF-8 CSV (supports comma or semicolon delimiter).
func (r *Repository) bulkImportPlayersCSV(
	ctx context.Context,
	orgID, tournamentID, actorUserID, csvContent, mode string,
	autoConfirm bool,
	requestID string,
	ip *netip.Addr,
) (PlayerImportReport, error) {
	// Strip UTF-8 BOM if present (Excel export compatibility).
	cleanCSV := strings.TrimPrefix(csvContent, "\uFEFF")
	cleanCSV = strings.TrimSpace(cleanCSV)
	if cleanCSV == "" {
		return PlayerImportReport{}, errors.New("csv_content is empty")
	}

	// Auto-detect semicolon vs comma delimiter from header line.
	firstLine := cleanCSV
	if idx := strings.IndexAny(cleanCSV, "\r\n"); idx >= 0 {
		firstLine = cleanCSV[:idx]
	}
	reader := csv.NewReader(strings.NewReader(cleanCSV))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		reader.Comma = ';'
	}

	header, err := reader.Read()
	if err != nil {
		return PlayerImportReport{}, fmt.Errorf("parse CSV header: %w", err)
	}
	colIdx := make(map[string]int, len(header))
	for i, h := range header {
		key := strings.ToLower(strings.TrimSpace(h))
		key = strings.ReplaceAll(key, " ", "_")
		colIdx[key] = i
	}

	getCol := func(row []string, aliases ...string) string {
		for _, alias := range aliases {
			if idx, ok := colIdx[alias]; ok && idx < len(row) {
				return strings.TrimSpace(row[idx])
			}
		}
		return ""
	}

	report := PlayerImportReport{Errors: make([]PlayerImportRowError, 0)}
	rowNum := 1
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		rowNum++
		if err != nil {
			report.Errors = append(report.Errors, PlayerImportRowError{Row: rowNum, Message: err.Error()})
			continue
		}
		// Skip completely empty rows.
		nonEmpty := false
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				nonEmpty = true
				break
			}
		}
		if !nonEmpty {
			continue
		}
		report.TotalRows++

		displayName := getCol(rec, "display_name", "entry_display_name", "name", "nama", "player_name")
		umaID := getCol(rec, "id_uma", "uma_id", "trainer_id")
		email := getCol(rec, "email")
		username := getCol(rec, "username")
		discordID := getCol(rec, "discord_id")
		discordUser := getCol(rec, "discord_username", "discord")
		teamName := getCol(rec, "team_name", "team", "tim")
		notes := getCol(rec, "admin_notes", "notes", "catatan")
		seedStr := getCol(rec, "seed_number", "seed")

		if displayName == "" && username != "" {
			displayName = username
		}
		if displayName == "" {
			report.Errors = append(report.Errors, PlayerImportRowError{Row: rowNum, Message: "display_name is required"})
			continue
		}

		var seedPtr *int
		if seedStr != "" {
			if s, err := strconv.Atoi(seedStr); err == nil && s > 0 {
				seedPtr = &s
			}
		}

		_, createErr := r.adminCreatePlayerRegistration(ctx, orgID, tournamentID, actorUserID, AdminCreatePlayerInput{
			Email:            email,
			Username:         username,
			EntryDisplayName: displayName,
			UmaID:            umaID,
			DiscordID:        discordID,
			DiscordUsername:  discordUser,
			TeamName:         teamName,
			AdminNotes:       notes,
			SeedNumber:       seedPtr,
			AutoConfirm:      autoConfirm,
			RequestID:        requestID,
			IPAddress:        ip,
		})
		if createErr == nil {
			report.Created++
			continue
		}

		if errors.Is(createErr, ErrAlreadyRegistered) && mode == "upsert" {
			// Locate existing active registration by email/username/discord_id and update it!
			var existingRegID string
			lookupErr := r.pool.QueryRow(
				ctx,
				`SELECT reg.id::text
				   FROM registrations reg
				   JOIN users u ON u.id = reg.user_id
				  WHERE reg.tournament_id = $1 AND reg.organization_id = $2
				    AND reg.status NOT IN ('rejected', 'cancelled', 'withdrawn')
				    AND (
				        ($3 <> '' AND LOWER(u.email) = LOWER($3)) OR
				        ($4 <> '' AND LOWER(u.username) = LOWER($4)) OR
				        ($5 <> '' AND (u.discord_id = $5 OR reg.discord_id = $5))
				    )
				  LIMIT 1`,
				tournamentID, orgID, email, username, discordID,
			).Scan(&existingRegID)
			if lookupErr == nil && existingRegID != "" {
				if _, updErr := r.adminUpdateRegistrationRecord(ctx, orgID, tournamentID, existingRegID, actorUserID, AdminUpdatePlayerInput{
					EntryDisplayName: displayName,
					UmaID:            umaID,
					DiscordID:        discordID,
					DiscordUsername:  discordUser,
					TeamName:         teamName,
					AdminNotes:       notes,
					SeedNumber:       seedPtr,
					Reason:           "Bulk CSV import upsert",
					RequestID:        requestID,
					IPAddress:        ip,
				}); updErr == nil {
					report.Updated++
					continue
				}
			}
			report.Skipped++
			continue
		}
		if errors.Is(createErr, ErrAlreadyRegistered) {
			report.Skipped++
			continue
		}
		report.Errors = append(report.Errors, PlayerImportRowError{Row: rowNum, Message: createErr.Error()})
	}

	return report, nil
}

func (r *Repository) updateTournamentDiscordConfig(
	ctx context.Context,
	orgID, tournamentID, actorUserID string,
	in DiscordConfigInput,
) (Tournament, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Tournament{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tournaments WHERE id = $1 AND organization_id = $2)`, tournamentID, orgID).Scan(&exists); err != nil || !exists {
		return Tournament{}, ErrNotFound
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE tournaments
		    SET discord_guild_id = $3,
		        discord_channel_id = $4,
		        discord_role_id = $5,
		        discord_announce_enabled = $6,
		        updated_at = NOW()
		  WHERE id = $1 AND organization_id = $2`,
		tournamentID, orgID, in.GuildID, in.ChannelID, in.RoleID, in.AnnounceEnabled,
	); err != nil {
		return Tournament{}, err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:    &actorUserID,
		ScopeType:      string(identity.ScopeTournament),
		OrganizationID: &orgID,
		TournamentID:   &tournamentID,
		Action:         "tournament.discord_config_updated",
		ResourceType:   "tournament",
		ResourceID:     tournamentID,
		AfterState: map[string]any{
			"discord_channel_id":       in.ChannelID,
			"discord_announce_enabled": in.AnnounceEnabled,
		},
		RequestID: in.RequestID,
		IPAddress: in.IPAddress,
	}); err != nil {
		return Tournament{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tournament{}, err
	}
	return r.getOrgTournament(ctx, orgID, tournamentID)
}

func resolveOrCreatePlayerUserTx(
	ctx context.Context,
	tx pgx.Tx,
	rawEmail, rawUsername, displayName, umaID, discordID, discordUsername string,
) (userID, username, email string, err error) {
	email = strings.ToLower(strings.TrimSpace(rawEmail))
	username = strings.ToLower(strings.TrimSpace(rawUsername))
	discordID = strings.TrimSpace(discordID)

	// 1. Try existing user match by email, username, or discord_id.
	if email != "" || username != "" || discordID != "" {
		qErr := tx.QueryRow(
			ctx,
			`SELECT id::text, username, email FROM users
			  WHERE ($1 <> '' AND LOWER(email) = LOWER($1))
			     OR ($2 <> '' AND LOWER(username) = LOWER($2))
			     OR ($3 <> '' AND discord_id = $3)
			  LIMIT 1`,
			email, username, discordID,
		).Scan(&userID, &username, &email)
		if qErr == nil && userID != "" {
			if umaID != "" {
				_, _ = tx.Exec(ctx, `UPDATE users SET uma_id = COALESCE(NULLIF(uma_id, ''), $2), updated_at = NOW() WHERE id = $1`, userID, umaID)
			}
			return userID, username, email, nil
		}
	}

	// 2. Provision a clean player account automatically for organizer/CSV imports.
	randBytes := make([]byte, 4)
	_, _ = rand.Read(randBytes)
	suffix := hex.EncodeToString(randBytes)

	if username == "" {
		base := nonAlnumRegex.ReplaceAllString(strings.ToLower(displayName), "_")
		base = strings.Trim(base, "_")
		if len(base) < 3 {
			base = "racer"
		}
		if len(base) > 20 {
			base = base[:20]
		}
		username = base + "_" + suffix[:6]
	}
	if email == "" {
		email = fmt.Sprintf("%s+%s@import.owi.local", username, suffix[:4])
	}

	pwRand := make([]byte, 24)
	_, _ = rand.Read(pwRand)
	pwHash, err := security.HashPassword(hex.EncodeToString(pwRand))
	if err != nil {
		return "", "", "", err
	}

	err = tx.QueryRow(
		ctx,
		`INSERT INTO users (email, username, display_name, uma_id, discord_id, discord_username, password_hash, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 'active')
		 RETURNING id::text, username, email`,
		email, username, displayName, umaID, discordID, discordUsername, pwHash,
	).Scan(&userID, &username, &email)
	if err != nil {
		return "", "", "", fmt.Errorf("create imported player user: %w", err)
	}
	return userID, username, email, nil
}

func nullableUUID(cond bool, id string) any {
	if !cond || id == "" {
		return nil
	}
	return id
}
