package tournament

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,62}$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Service enforces domain invariants and RBAC_MATRIX.md permissions for tournament operations.
type Service struct {
	repo      *Repository
	announcer DiscordAnnouncer
}

// NewService constructs a tournament Service.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// SetDiscordAnnouncer attaches an optional non-blocking Discord announcer publisher.
func (s *Service) SetDiscordAnnouncer(a DiscordAnnouncer) {
	s.announcer = a
}

// CreateInput holds parameters to create a tournament in draft status.
type CreateInput struct {
	Slug                 string
	Title                string
	Description          string
	CompetitionMode      string
	DraftMode            string
	FormatType           string
	RegistrationType     string
	EntryFeeAmount       int64
	EntryFeeCurrency     string
	PaymentInstructions  string
	MaxParticipants      int
	TeamSize             int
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

func (s *Service) Create(ctx context.Context, actor identity.Principal, orgID string, input CreateInput) (Tournament, error) {
	if !isUUID(orgID) {
		return Tournament{}, ErrNotFound
	}
	if !actor.CanInOrg(orgID, identity.PermTournamentConfig) {
		return Tournament{}, ErrForbidden
	}

	slug := strings.ToLower(strings.TrimSpace(input.Slug))
	title := strings.TrimSpace(input.Title)
	desc := strings.TrimSpace(input.Description)
	compMode := defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.CompetitionMode)), "individual")
	draftMode := defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.DraftMode)), "none")
	formatType := defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.FormatType)), "single_elimination")
	regType := defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.RegistrationType)), "free")
	currency := defaultIfEmpty(strings.ToUpper(strings.TrimSpace(input.EntryFeeCurrency)), "IDR")
	payInstr := strings.TrimSpace(input.PaymentInstructions)
	maxPart := input.MaxParticipants
	if maxPart == 0 {
		maxPart = 32
	}
	teamSize := input.TeamSize
	if compMode == "individual" {
		teamSize = 1
	} else if teamSize == 0 {
		teamSize = 3
	}

	var fields []httpserver.FieldError
	if !slugPattern.MatchString(slug) {
		fields = append(fields, httpserver.FieldError{Field: "slug", Message: "must be 3-63 lowercase letters, digits, or hyphens"})
	}
	if len(title) < 3 || len(title) > 160 {
		fields = append(fields, httpserver.FieldError{Field: "title", Message: "must be between 3 and 160 characters"})
	}
	if compMode != "individual" && compMode != "team" {
		fields = append(fields, httpserver.FieldError{Field: "competition_mode", Message: "must be individual or team"})
	}
	if draftMode != "none" && draftMode != "organizer_draft" && draftMode != "player_draft" {
		fields = append(fields, httpserver.FieldError{Field: "draft_mode", Message: "must be none, organizer_draft, or player_draft"})
	}
	if formatType != "single_elimination" && formatType != "double_elimination" && formatType != "round_robin" && formatType != "swiss" && formatType != "points_league" {
		fields = append(fields, httpserver.FieldError{Field: "format_type", Message: "invalid competition format"})
	}
	if regType != "free" && regType != "paid" {
		fields = append(fields, httpserver.FieldError{Field: "registration_type", Message: "must be free or paid"})
	}
	if regType == "free" && input.EntryFeeAmount != 0 {
		fields = append(fields, httpserver.FieldError{Field: "entry_fee_amount", Message: "must be 0 for free tournaments"})
	}
	if regType == "paid" && input.EntryFeeAmount <= 0 {
		fields = append(fields, httpserver.FieldError{Field: "entry_fee_amount", Message: "must be greater than 0 for paid tournaments"})
	}
	if maxPart < 2 || maxPart > 2048 {
		fields = append(fields, httpserver.FieldError{Field: "max_participants", Message: "must be between 2 and 2048"})
	}
	if compMode == "team" && (teamSize < 2 || teamSize > 20) {
		fields = append(fields, httpserver.FieldError{Field: "team_size", Message: "must be between 2 and 20 for team tournaments"})
	}
	if len(fields) > 0 {
		return Tournament{}, &ValidationError{Fields: fields}
	}

	return s.repo.createTournament(ctx, createTournamentParams{
		OrganizationID:       orgID,
		Slug:                 slug,
		Title:                title,
		Description:          desc,
		CompetitionMode:      compMode,
		DraftMode:            draftMode,
		FormatType:           formatType,
		RegistrationType:     regType,
		EntryFeeAmount:       input.EntryFeeAmount,
		EntryFeeCurrency:     currency,
		PaymentInstructions:  payInstr,
		MaxParticipants:      maxPart,
		TeamSize:             teamSize,
		StartsAt:             input.StartsAt,
		RegistrationClosesAt: input.RegistrationClosesAt,
		CheckInStartsAt:      input.CheckInStartsAt,
		CheckInEndsAt:        input.CheckInEndsAt,
		DraftStartsAt:        input.DraftStartsAt,
		PrizePool:            strings.TrimSpace(input.PrizePool),
		RulesSummary:         strings.TrimSpace(input.RulesSummary),
		ActorUserID:          actor.User.ID,
		RequestID:            input.RequestID,
		IPAddress:            input.IPAddress,
	})
}

func (s *Service) ListByOrg(ctx context.Context, actor identity.Principal, orgID string, params httpserver.PaginationParams) ([]Tournament, int64, error) {
	if !isUUID(orgID) {
		return nil, 0, ErrNotFound
	}
	if err := s.requireOrgAccess(ctx, actor, orgID); err != nil {
		return nil, 0, err
	}
	return s.repo.listOrgTournaments(ctx, orgID, params.PerPage, params.Offset)
}

func (s *Service) GetByOrg(ctx context.Context, actor identity.Principal, orgID, tournamentID string) (Tournament, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Tournament{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermRaceManage) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermRaceVerifyResult) {
		if err := s.requireOrgAccess(ctx, actor, orgID); err != nil {
			return Tournament{}, err
		}
	}
	return s.repo.getOrgTournament(ctx, orgID, tournamentID)
}

func (s *Service) TransitionStatus(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID string,
	targetStatus TournamentStatus,
	reason, requestID string,
	ip *netip.Addr,
) (Tournament, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Tournament{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return Tournament{}, ErrForbidden
	}
	t, err := s.repo.transitionTournamentStatus(ctx, orgID, tournamentID, actor.User.ID, targetStatus, strings.TrimSpace(reason), requestID, ip)
	if err != nil {
		return Tournament{}, err
	}
	if s.announcer != nil {
		switch targetStatus {
		case StatusRegistrationOpen:
			s.announcer.Publish(DiscordEvent{
				TournamentID: t.ID, Slug: t.Slug, Title: t.Title,
				EventType: "tournament.status_changed", Severity: "success",
				Headline: "Pendaftaran Turnamen DIBUKA!",
				Body:     fmt.Sprintf("Pendaftaran resmi untuk **%s** sekarang telah dibuka! Segera daftarkan ID Uma kamu di OWI.", t.Title),
			})
		case StatusRegistrationClosed:
			s.announcer.Publish(DiscordEvent{
				TournamentID: t.ID, Slug: t.Slug, Title: t.Title,
				EventType: "tournament.status_changed", Severity: "info",
				Headline: "Pendaftaran Ditutup",
				Body:     fmt.Sprintf("Pendaftaran untuk **%s** telah resmi ditutup. Panitia sedang memfinalisasi daftar peserta.", t.Title),
			})
		case StatusCheckIn:
			s.announcer.Publish(DiscordEvent{
				TournamentID: t.ID, Slug: t.Slug, Title: t.Title,
				EventType: "tournament.status_changed", Severity: "urgent",
				Headline: "Check-In Peserta DIBUKA!",
				Body:     fmt.Sprintf("Seluruh peserta terkonfirmasi **%s**, silakan segera melakukan Check-In melalui OWI Player Portal.", t.Title),
			})
		case StatusDraftPhase:
			s.announcer.Publish(DiscordEvent{
				TournamentID: t.ID, Slug: t.Slug, Title: t.Title,
				EventType: "tournament.status_changed", Severity: "schedule",
				Headline: "Fase UmaDrafter Dimulai!",
				Body:     fmt.Sprintf("Ruang Draft resmi untuk **%s** telah dibuka.", t.Title),
			})
		case StatusInProgress:
			s.announcer.Publish(DiscordEvent{
				TournamentID: t.ID, Slug: t.Slug, Title: t.Title,
				EventType: "tournament.status_changed", Severity: "result",
				Headline: "Turnamen Resmi Dimulai (LIVE)!",
				Body:     fmt.Sprintf("Kompetisi **%s** sedang berlangsung! Pantau jadwal race dan klasemen langsung di OWI.", t.Title),
			})
		case StatusCompleted:
			s.announcer.Publish(DiscordEvent{
				TournamentID: t.ID, Slug: t.Slug, Title: t.Title,
				EventType: "tournament.status_changed", Severity: "result",
				Headline: "Turnamen Selesai — Terima Kasih!",
				Body:     fmt.Sprintf("Seluruh rangkaian **%s** telah selesai. Hasil resmi dapat dilihat di halaman turnamen OWI.", t.Title),
			})
		}
	}
	return t, nil
}

func (s *Service) ListPublic(ctx context.Context, params httpserver.PaginationParams) ([]PublicTournament, int64, error) {
	return s.repo.listPublicTournaments(ctx, params.PerPage, params.Offset)
}

func (s *Service) GetPublicBySlug(ctx context.Context, slug string) (PublicTournament, []PublicParticipant, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if !slugPattern.MatchString(slug) {
		return PublicTournament{}, nil, ErrNotFound
	}
	return s.repo.getPublicTournamentBySlug(ctx, slug)
}

func (s *Service) RegisterPlayer(
	ctx context.Context,
	actor identity.Principal,
	tournamentID, entryDisplayName, umaID, teamName, requestID string,
	ip *netip.Addr,
) (Registration, error) {
	if !isUUID(tournamentID) {
		return Registration{}, ErrNotFound
	}
	name := strings.TrimSpace(entryDisplayName)
	if name == "" {
		name = actor.User.DisplayName
	}
	uma := strings.TrimSpace(umaID)
	if uma == "" {
		uma = strings.TrimSpace(actor.User.UmaID)
	}
	var fields []httpserver.FieldError
	if len(name) > 80 {
		fields = append(fields, httpserver.FieldError{Field: "entry_display_name", Message: "must be at most 80 characters"})
	}
	if len(uma) > 32 {
		fields = append(fields, httpserver.FieldError{Field: "uma_id", Message: "ID Uma must be at most 32 characters"})
	}
	if len(fields) > 0 {
		return Registration{}, &ValidationError{Fields: fields}
	}
	return s.repo.registerPlayer(ctx, tournamentID, actor.User.ID, name, uma, strings.TrimSpace(teamName), requestID, ip)
}

func (s *Service) ListMyRegistrations(ctx context.Context, actor identity.Principal) ([]Registration, error) {
	return s.repo.listMyRegistrations(ctx, actor.User.ID)
}

func (s *Service) SubmitPaymentProof(
	ctx context.Context,
	actor identity.Principal,
	registrationID, proofRef, proofNote, idempotencyKey, requestID string,
	ip *netip.Addr,
) (Payment, error) {
	if !isUUID(registrationID) {
		return Payment{}, ErrNotFound
	}
	proofRef = strings.TrimSpace(proofRef)
	proofNote = strings.TrimSpace(proofNote)
	var fields []httpserver.FieldError
	if len(proofRef) < 3 || len(proofRef) > 300 {
		fields = append(fields, httpserver.FieldError{Field: "proof_reference", Message: "payment reference or proof URL must be 3-300 characters"})
	}
	if len(proofNote) > 500 {
		fields = append(fields, httpserver.FieldError{Field: "proof_note", Message: "must be at most 500 characters"})
	}
	if len(fields) > 0 {
		return Payment{}, &ValidationError{Fields: fields}
	}
	return s.repo.submitPaymentProof(ctx, registrationID, actor.User.ID, proofRef, proofNote, strings.TrimSpace(idempotencyKey), requestID, ip)
}

func (s *Service) UpdateSchedule(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID string,
	in ScheduleUpdateInput,
) (Tournament, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Tournament{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Tournament{}, ErrForbidden
	}
	in.PrizePool = strings.TrimSpace(in.PrizePool)
	in.RulesSummary = strings.TrimSpace(in.RulesSummary)
	t, err := s.repo.updateTournamentSchedule(ctx, orgID, tournamentID, actor.User.ID, in)
	if err != nil {
		return Tournament{}, err
	}
	if s.announcer != nil {
		s.announcer.Publish(DiscordEvent{
			TournamentID: t.ID, Slug: t.Slug, Title: t.Title,
			EventType: "tournament.schedule_updated", Severity: "schedule",
			Headline: "Jadwal & Informasi Resmi Diperbarui",
			Body:     fmt.Sprintf("Panitia memperbarui jadwal resmi / prize pool / aturan untuk **%s**. Cek halaman turnamen untuk detail terbaru.", t.Title),
		})
	}
	return t, nil
}

func (s *Service) ResolveMyAccess(ctx context.Context, actor identity.Principal, tournamentID string) (TournamentAccess, error) {
	if !isUUID(tournamentID) {
		return TournamentAccess{}, ErrNotFound
	}
	orgID, partID, err := s.repo.resolveActorTournamentAccess(ctx, tournamentID, actor.User.ID)
	if err != nil {
		return TournamentAccess{}, err
	}
	isOrg := actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps)
	access := TournamentAccess{
		TournamentID:    tournamentID,
		IsOrganizer:     isOrg,
		MyParticipantID: partID,
	}
	if isOrg {
		access.OrganizationID = orgID
	}
	return access, nil
}

func (s *Service) ExportPlayers(ctx context.Context, actor identity.Principal, orgID, tournamentID string) (string, []PlayerExportRow, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return "", nil, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) {
		return "", nil, ErrForbidden
	}
	return s.repo.exportTournamentPlayers(ctx, orgID, tournamentID)
}

func (s *Service) ListRegistrations(ctx context.Context, actor identity.Principal, orgID, tournamentID string) ([]Registration, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return nil, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) {
		return nil, ErrForbidden
	}
	return s.repo.listTournamentRegistrations(ctx, orgID, tournamentID)
}

func (s *Service) ConfirmRegistration(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, registrationID, reason, requestID string,
	ip *netip.Addr,
) (Registration, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(registrationID) {
		return Registration{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Registration{}, ErrForbidden
	}
	return s.repo.confirmRegistration(ctx, orgID, tournamentID, registrationID, actor.User.ID, strings.TrimSpace(reason), requestID, ip)
}

func (s *Service) ListPayments(ctx context.Context, actor identity.Principal, orgID, tournamentID string) ([]Payment, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return nil, ErrNotFound
	}
	// Strict separation of duties: ONLY platform_admin, org_owner, and scoped finance.
	if !actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) {
		return nil, ErrForbidden
	}
	return s.repo.listTournamentPayments(ctx, orgID, tournamentID)
}

func (s *Service) VerifyPayment(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, paymentID string,
	decision PaymentStatus,
	reason, requestID string,
	ip *netip.Addr,
) (Payment, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(paymentID) {
		return Payment{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermFinanceVerify) {
		return Payment{}, ErrForbidden
	}

	reason = strings.TrimSpace(reason)
	var fields []httpserver.FieldError
	if decision != PayUnderReview && decision != PayApproved && decision != PayRejected && decision != PayRefunded {
		fields = append(fields, httpserver.FieldError{Field: "decision", Message: "must be under_review, approved, rejected, or refunded"})
	}
	if len(reason) < 3 || len(reason) > 300 {
		fields = append(fields, httpserver.FieldError{Field: "reason", Message: "verification reason must be between 3 and 300 characters"})
	}
	if len(fields) > 0 {
		return Payment{}, &ValidationError{Fields: fields}
	}

	return s.repo.verifyPayment(ctx, orgID, tournamentID, paymentID, actor.User.ID, decision, reason, requestID, ip)
}

func (s *Service) CheckInParticipant(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, participantID, requestID string,
	ip *netip.Addr,
) (Participant, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(participantID) {
		return Participant{}, ErrNotFound
	}
	isStaff := actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps)
	return s.repo.checkInParticipant(ctx, orgID, tournamentID, participantID, actor.User.ID, isStaff, requestID, ip)
}

func (s *Service) GrantTournamentRole(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, identifier string,
	role identity.RoleCode,
	reason, requestID string,
	ip *netip.Addr,
) (StaffRoleAssignment, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return StaffRoleAssignment{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return StaffRoleAssignment{}, ErrForbidden
	}

	identifier = strings.TrimSpace(identifier)
	reason = strings.TrimSpace(reason)
	var fields []httpserver.FieldError
	if identifier == "" {
		fields = append(fields, httpserver.FieldError{Field: "identifier", Message: "email or username is required"})
	}
	if !identity.IsValidTournamentRole(role) {
		fields = append(fields, httpserver.FieldError{Field: "role_code", Message: "must be a valid tournament-scoped role"})
	}
	if len(reason) < 3 || len(reason) > 300 {
		fields = append(fields, httpserver.FieldError{Field: "reason", Message: "reason must be between 3 and 300 characters"})
	}
	if len(fields) > 0 {
		return StaffRoleAssignment{}, &ValidationError{Fields: fields}
	}

	// Only org_owner / platform_admin may assign finance role (enforces Finance vs Tournament Admin separation).
	if role == identity.RoleFinance && !actor.CanInOrg(orgID, identity.PermFinanceVerify) {
		return StaffRoleAssignment{}, ErrForbidden
	}

	return s.repo.grantTournamentRole(ctx, orgID, tournamentID, actor.User.ID, identifier, role, reason, requestID, ip)
}

func (s *Service) ListTournamentRoles(ctx context.Context, actor identity.Principal, orgID, tournamentID string) ([]StaffRoleAssignment, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return nil, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return nil, ErrForbidden
	}
	return s.repo.listTournamentRoles(ctx, orgID, tournamentID)
}

func (s *Service) Update(ctx context.Context, actor identity.Principal, orgID, tournamentID string, input UpdateTournamentInput) (Tournament, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Tournament{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return Tournament{}, ErrForbidden
	}

	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)
	input.CompetitionMode = defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.CompetitionMode)), "individual")
	input.DraftMode = defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.DraftMode)), "none")
	input.FormatType = defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.FormatType)), "single_elimination")
	input.RegistrationType = defaultIfEmpty(strings.ToLower(strings.TrimSpace(input.RegistrationType)), "free")
	input.EntryFeeCurrency = defaultIfEmpty(strings.ToUpper(strings.TrimSpace(input.EntryFeeCurrency)), "IDR")
	input.PaymentInstructions = strings.TrimSpace(input.PaymentInstructions)
	input.PrizePool = strings.TrimSpace(input.PrizePool)
	input.RulesSummary = strings.TrimSpace(input.RulesSummary)
	if input.MaxParticipants == 0 {
		input.MaxParticipants = 32
	}
	if input.CompetitionMode == "individual" {
		input.TeamSize = 1
	} else if input.TeamSize == 0 {
		input.TeamSize = 3
	}

	var fields []httpserver.FieldError
	if len(input.Title) < 3 || len(input.Title) > 160 {
		fields = append(fields, httpserver.FieldError{Field: "title", Message: "must be between 3 and 160 characters"})
	}
	if input.CompetitionMode != "individual" && input.CompetitionMode != "team" {
		fields = append(fields, httpserver.FieldError{Field: "competition_mode", Message: "must be individual or team"})
	}
	if input.DraftMode != "none" && input.DraftMode != "organizer_draft" && input.DraftMode != "player_draft" {
		fields = append(fields, httpserver.FieldError{Field: "draft_mode", Message: "must be none, organizer_draft, or player_draft"})
	}
	if input.FormatType != "single_elimination" && input.FormatType != "double_elimination" && input.FormatType != "round_robin" && input.FormatType != "swiss" && input.FormatType != "points_league" {
		fields = append(fields, httpserver.FieldError{Field: "format_type", Message: "invalid competition format"})
	}
	if input.RegistrationType != "free" && input.RegistrationType != "paid" {
		fields = append(fields, httpserver.FieldError{Field: "registration_type", Message: "must be free or paid"})
	}
	if input.RegistrationType == "free" && input.EntryFeeAmount != 0 {
		fields = append(fields, httpserver.FieldError{Field: "entry_fee_amount", Message: "must be 0 for free tournaments"})
	}
	if input.RegistrationType == "paid" && input.EntryFeeAmount <= 0 {
		fields = append(fields, httpserver.FieldError{Field: "entry_fee_amount", Message: "must be greater than 0 for paid tournaments"})
	}
	if input.MaxParticipants < 2 || input.MaxParticipants > 2048 {
		fields = append(fields, httpserver.FieldError{Field: "max_participants", Message: "must be between 2 and 2048"})
	}
	if input.CompetitionMode == "team" && (input.TeamSize < 2 || input.TeamSize > 20) {
		fields = append(fields, httpserver.FieldError{Field: "team_size", Message: "must be between 2 and 20 for team tournaments"})
	}
	if len(fields) > 0 {
		return Tournament{}, &ValidationError{Fields: fields}
	}
	return s.repo.updateTournament(ctx, orgID, tournamentID, actor.User.ID, input)
}

func (s *Service) DeleteTournament(ctx context.Context, actor identity.Principal, orgID, tournamentID string, force bool, reason, requestID string, ip *netip.Addr) error {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if force {
		if !actor.HasOrgRole(orgID, identity.RoleOrgOwner, identity.RoleOrgAdmin) {
			return ErrForbidden
		}
		if len(reason) < 3 || len(reason) > 300 {
			return &ValidationError{Fields: []httpserver.FieldError{{Field: "reason", Message: "audit reason (3-300 characters) is required to permanently delete tournament data"}}}
		}
	} else {
		if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
			return ErrForbidden
		}
		if reason == "" {
			reason = "Deleted draft tournament"
		}
	}
	return s.repo.deleteTournament(ctx, orgID, tournamentID, actor.User.ID, force, reason, requestID, ip)
}

func (s *Service) RejectRegistration(ctx context.Context, actor identity.Principal, orgID, tournamentID, registrationID, reason, requestID string, ip *netip.Addr) (Registration, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(registrationID) {
		return Registration{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Registration{}, ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if len(reason) < 3 || len(reason) > 300 {
		return Registration{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "reason", Message: "rejection reason must be 3-300 characters"}}}
	}
	return s.repo.rejectRegistration(ctx, orgID, tournamentID, registrationID, actor.User.ID, reason, requestID, ip)
}

func (s *Service) WithdrawMyRegistration(ctx context.Context, actor identity.Principal, registrationID, reason, requestID string, ip *netip.Addr) (Registration, error) {
	if !isUUID(registrationID) {
		return Registration{}, ErrNotFound
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Player self-withdrew registration"
	}
	return s.repo.withdrawRegistration(ctx, registrationID, actor.User.ID, reason, requestID, ip)
}

func (s *Service) UpdateParticipant(
	ctx context.Context,
	actor identity.Principal,
	orgID, tournamentID, participantID string,
	seedNumber *int,
	status *ParticipantStatus,
	reason, requestID string,
	ip *netip.Addr,
) (Participant, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(participantID) {
		return Participant{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Participant{}, ErrForbidden
	}
	if status != nil && *status != "" {
		switch *status {
		case PartConfirmed, PartCheckedIn, PartActive, PartEliminated, PartDisqualified, PartWithdrawn:
		default:
			return Participant{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "status", Message: "invalid participant status"}}}
		}
	}
	if reason = strings.TrimSpace(reason); reason == "" {
		reason = "Organizer participant update"
	}
	return s.repo.updateParticipant(ctx, orgID, tournamentID, participantID, actor.User.ID, seedNumber, status, reason, requestID, ip)
}

func (s *Service) ListTeams(ctx context.Context, actor identity.Principal, orgID, tournamentID string) ([]Team, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return nil, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return nil, ErrForbidden
	}
	return s.repo.listTournamentTeams(ctx, orgID, tournamentID)
}

func (s *Service) UpdateTeam(ctx context.Context, actor identity.Principal, orgID, tournamentID, teamID, name string, status TeamStatus, requestID string, ip *netip.Addr) (Team, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(teamID) {
		return Team{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Team{}, ErrForbidden
	}
	if status != "" && status != "forming" && status != "complete" && status != "locked" && status != "disqualified" {
		return Team{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "status", Message: "must be forming, complete, locked, or disqualified"}}}
	}
	return s.repo.updateTournamentTeam(ctx, orgID, tournamentID, teamID, actor.User.ID, name, status, requestID, ip)
}

func (s *Service) RevokeTournamentRole(ctx context.Context, actor identity.Principal, orgID, tournamentID, assignmentID, reason, requestID string, ip *netip.Addr) error {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(assignmentID) {
		return ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Revoked tournament staff role"
	}
	return s.repo.revokeTournamentRole(ctx, orgID, tournamentID, assignmentID, actor.User.ID, reason, requestID, ip)
}

func (s *Service) AdminCreatePlayer(ctx context.Context, actor identity.Principal, orgID, tournamentID string, in AdminCreatePlayerInput) (Registration, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Registration{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Registration{}, ErrForbidden
	}
	in.EntryDisplayName = strings.TrimSpace(in.EntryDisplayName)
	in.UmaID = strings.TrimSpace(in.UmaID)
	in.DiscordID = strings.TrimSpace(in.DiscordID)
	in.DiscordUsername = strings.TrimSpace(in.DiscordUsername)
	in.TeamName = strings.TrimSpace(in.TeamName)
	in.AdminNotes = strings.TrimSpace(in.AdminNotes)
	if len(in.EntryDisplayName) < 1 || len(in.EntryDisplayName) > 80 {
		return Registration{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "entry_display_name", Message: "display name must be 1-80 characters"}}}
	}
	if len(in.UmaID) > 32 {
		return Registration{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "uma_id", Message: "ID Uma must be at most 32 characters"}}}
	}
	return s.repo.adminCreatePlayerRegistration(ctx, orgID, tournamentID, actor.User.ID, in)
}

func (s *Service) AdminUpdateRegistration(ctx context.Context, actor identity.Principal, orgID, tournamentID, registrationID string, in AdminUpdatePlayerInput) (Registration, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(registrationID) {
		return Registration{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Registration{}, ErrForbidden
	}
	in.EntryDisplayName = strings.TrimSpace(in.EntryDisplayName)
	in.UmaID = strings.TrimSpace(in.UmaID)
	in.DiscordID = strings.TrimSpace(in.DiscordID)
	in.DiscordUsername = strings.TrimSpace(in.DiscordUsername)
	in.TeamName = strings.TrimSpace(in.TeamName)
	in.AdminNotes = strings.TrimSpace(in.AdminNotes)
	if in.Reason = strings.TrimSpace(in.Reason); in.Reason == "" {
		in.Reason = "Admin updated player record"
	}
	return s.repo.adminUpdateRegistrationRecord(ctx, orgID, tournamentID, registrationID, actor.User.ID, in)
}

func (s *Service) AdminDeleteRegistration(ctx context.Context, actor identity.Principal, orgID, tournamentID, registrationID, reason, requestID string, ip *netip.Addr) error {
	if !isUUID(orgID) || !isUUID(tournamentID) || !isUUID(registrationID) {
		return ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Admin removed registration record"
	}
	return s.repo.adminDeleteRegistrationRecord(ctx, orgID, tournamentID, registrationID, actor.User.ID, reason, requestID, ip)
}

func (s *Service) BulkImportPlayers(ctx context.Context, actor identity.Principal, orgID, tournamentID, csvContent, mode string, autoConfirm bool, requestID string, ip *netip.Addr) (PlayerImportReport, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return PlayerImportReport{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return PlayerImportReport{}, ErrForbidden
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "upsert" && mode != "insert_only" {
		mode = "upsert"
	}
	if strings.TrimSpace(csvContent) == "" {
		return PlayerImportReport{}, &ValidationError{Fields: []httpserver.FieldError{{Field: "csv_content", Message: "CSV content is required"}}}
	}
	return s.repo.bulkImportPlayersCSV(ctx, orgID, tournamentID, actor.User.ID, csvContent, mode, autoConfirm, requestID, ip)
}

func (s *Service) UpdateDiscordConfig(ctx context.Context, actor identity.Principal, orgID, tournamentID string, in DiscordConfigInput) (Tournament, error) {
	if !isUUID(orgID) || !isUUID(tournamentID) {
		return Tournament{}, ErrNotFound
	}
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) {
		return Tournament{}, ErrForbidden
	}
	in.GuildID = strings.TrimSpace(in.GuildID)
	in.ChannelID = strings.TrimSpace(in.ChannelID)
	in.RoleID = strings.TrimSpace(in.RoleID)
	return s.repo.updateTournamentDiscordConfig(ctx, orgID, tournamentID, actor.User.ID, in)
}

func (s *Service) requireOrgAccess(ctx context.Context, actor identity.Principal, orgID string) error {
	if actor.HasPlatformAdmin() || actor.HasAnyOrgRole(orgID) {
		return nil
	}
	ok, err := s.repo.isOrgMember(ctx, orgID, actor.User.ID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

func isUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

func defaultIfEmpty(val, fallback string) string {
	if val == "" {
		return fallback
	}
	return val
}
