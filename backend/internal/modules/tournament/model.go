package tournament

import (
	"errors"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

// Independent state types per docs/domain/TOURNAMENT_LIFECYCLE.md.
type TournamentStatus string
type RegistrationStatus string
type PaymentStatus string
type ParticipantStatus string
type TeamStatus string

const (
	StatusDraft              TournamentStatus = "draft"
	StatusConfigured         TournamentStatus = "configured"
	StatusPublished          TournamentStatus = "published"
	StatusRegistrationOpen   TournamentStatus = "registration_open"
	StatusRegistrationClosed TournamentStatus = "registration_closed"
	StatusCheckIn            TournamentStatus = "check_in"
	StatusSeeding            TournamentStatus = "seeding"
	StatusDraftPhase         TournamentStatus = "draft_phase"
	StatusReady              TournamentStatus = "ready"
	StatusInProgress         TournamentStatus = "in_progress"
	StatusCompleted          TournamentStatus = "completed"
	StatusArchived           TournamentStatus = "archived"
)

const (
	RegPending          RegistrationStatus = "pending"
	RegAwaitingPayment  RegistrationStatus = "awaiting_payment"
	RegPaymentSubmitted RegistrationStatus = "payment_submitted"
	RegConfirmed        RegistrationStatus = "confirmed"
	RegRejected         RegistrationStatus = "rejected"
	RegCancelled        RegistrationStatus = "cancelled"
	RegWithdrawn        RegistrationStatus = "withdrawn"
)

const (
	PayUnpaid         PaymentStatus = "unpaid"
	PayProofSubmitted PaymentStatus = "proof_submitted"
	PayUnderReview    PaymentStatus = "under_review"
	PayApproved       PaymentStatus = "approved"
	PayRejected       PaymentStatus = "rejected"
	PayRefunded       PaymentStatus = "refunded"
)

const (
	PartRegistered   ParticipantStatus = "registered"
	PartConfirmed    ParticipantStatus = "confirmed"
	PartCheckedIn    ParticipantStatus = "checked_in"
	PartActive       ParticipantStatus = "active"
	PartEliminated   ParticipantStatus = "eliminated"
	PartDisqualified ParticipantStatus = "disqualified"
	PartWithdrawn    ParticipantStatus = "withdrawn"
)

var (
	ErrNotFound               = errors.New("tournament resource not found")
	ErrSlugTaken              = errors.New("tournament slug is already taken")
	ErrForbidden              = errors.New("insufficient permissions for this tournament action")
	ErrInvalidTransition      = errors.New("invalid state transition")
	ErrRegistrationClosed     = errors.New("tournament registration is not open")
	ErrAlreadyRegistered      = errors.New("user already has an active registration for this tournament")
	ErrCapacityFull           = errors.New("tournament participant capacity is full")
	ErrPaymentNotApproved     = errors.New("paid registration requires Finance payment approval before confirmation")
	ErrCheckInNotOpen         = errors.New("check-in is not currently open for this tournament")
	ErrTargetUserNotFound     = errors.New("target user not found")
	ErrTournamentRoleAssigned = errors.New("role is already active for this user on this tournament")
	ErrTeamFull               = errors.New("selected team is already full or locked")
	ErrTeamInviteInvalid      = errors.New("team invite code or invitation is invalid or expired")
	ErrNotTeamCaptain         = errors.New("only the team captain can perform this action")
)

// RaceConditionPreset defines a complete Uma Musume race track & environment condition set.
type RaceConditionPreset struct {
	TrackName       string `json:"track_name"`
	DistanceMeters  int    `json:"distance_meters"`
	DistanceType    string `json:"distance_type,omitempty"`
	Surface         string `json:"surface"`
	Direction       string `json:"direction"`
	GroundCondition string `json:"ground_condition"`
	Weather         string `json:"weather"`
	Season          string `json:"season"`
	Notes           string `json:"notes,omitempty"`
}

// TournamentRaceConditions stores the organizer-defined race conditions for Individual tournaments
// (one main default preset plus optional per-round overrides keyed by round number e.g. "1", "2").
type TournamentRaceConditions struct {
	Default *RaceConditionPreset           `json:"default,omitempty"`
	Rounds  map[string]RaceConditionPreset `json:"rounds,omitempty"`
}

// TeamMemberInfo describes a member inside a tournament team roster.
type TeamMemberInfo struct {
	UserID             string    `json:"user_id"`
	Username           string    `json:"username"`
	DisplayName        string    `json:"display_name"`
	UmaID              string    `json:"uma_id,omitempty"`
	DiscordUsername    string    `json:"discord_username,omitempty"`
	MemberRole         string    `json:"member_role"`
	RegistrationStatus string    `json:"registration_status,omitempty"`
	ParticipantStatus  string    `json:"participant_status,omitempty"`
	JoinedAt           time.Time `json:"joined_at"`
}

// TeamDetail represents a captain-led tournament team and its roster.
type TeamDetail struct {
	ID                 string           `json:"id"`
	TournamentID       string           `json:"tournament_id"`
	Name               string           `json:"name"`
	Tag                string           `json:"tag,omitempty"`
	Status             string           `json:"status"`
	CaptainUserID      string           `json:"captain_user_id"`
	CaptainName        string           `json:"captain_name"`
	InviteCode         string           `json:"invite_code,omitempty"`
	MemberCount        int              `json:"member_count"`
	MaxSize            int              `json:"max_size"`
	RegistrationStatus string           `json:"registration_status,omitempty"`
	PaymentStatus      string           `json:"payment_status,omitempty"`
	Members            []TeamMemberInfo `json:"members"`
	CreatedAt          time.Time        `json:"created_at"`
}

// TeamInvitation represents a direct invite from a team captain to a registered user.
type TeamInvitation struct {
	ID                 string     `json:"id"`
	TeamID             string     `json:"team_id"`
	TeamName           string     `json:"team_name"`
	TournamentID       string     `json:"tournament_id"`
	TournamentTitle    string     `json:"tournament_title,omitempty"`
	TournamentSlug     string     `json:"tournament_slug,omitempty"`
	InvitedByUserID    string     `json:"invited_by_user_id"`
	InvitedByName      string     `json:"invited_by_name"`
	InvitedUserID      string     `json:"invited_user_id"`
	InvitedUsername    string     `json:"invited_username"`
	InvitedDisplayName string     `json:"invited_display_name"`
	Status             string     `json:"status"`
	CreatedAt          time.Time  `json:"created_at"`
	RespondedAt        *time.Time `json:"responded_at,omitempty"`
}

// ValidationError carries structured field validation errors.
type ValidationError struct {
	Fields []httpserver.FieldError
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

// Tournament represents the full operational tournament record (org-scoped).
type Tournament struct {
	ID                     string                    `json:"id"`
	OrganizationID         string                    `json:"organization_id"`
	Slug                   string                    `json:"slug"`
	Title                  string                    `json:"title"`
	Description            string                    `json:"description"`
	GameCode               string                    `json:"game_code"`
	Status                 TournamentStatus          `json:"status"`
	CompetitionMode        string                    `json:"competition_mode"`
	DraftMode              string                    `json:"draft_mode"`
	DraftScope             string                    `json:"draft_scope"`
	FormatType             string                    `json:"format_type"`
	RegistrationType       string                    `json:"registration_type"`
	EntryFeeAmount         int64                     `json:"entry_fee_amount"`
	EntryFeeCurrency       string                    `json:"entry_fee_currency"`
	PaymentInstructions    string                    `json:"payment_instructions"`
	MaxParticipants        int                       `json:"max_participants"`
	MaxTeams               int                       `json:"max_teams"`
	TeamSize               int                       `json:"team_size"`
	RaceConditions         *TournamentRaceConditions `json:"race_conditions,omitempty"`
	ConfirmedCount         int                       `json:"confirmed_count"`
	StartsAt               *time.Time                `json:"starts_at,omitempty"`
	RegistrationClosesAt   *time.Time                `json:"registration_closes_at,omitempty"`
	CheckInStartsAt        *time.Time                `json:"check_in_starts_at,omitempty"`
	CheckInEndsAt          *time.Time                `json:"check_in_ends_at,omitempty"`
	DraftStartsAt          *time.Time                `json:"draft_starts_at,omitempty"`
	PrizePool              string                    `json:"prize_pool,omitempty"`
	RulesSummary           string                    `json:"rules_summary,omitempty"`
	DiscordGuildID         string                    `json:"discord_guild_id,omitempty"`
	DiscordChannelID       string                    `json:"discord_channel_id,omitempty"`
	DiscordRoleID          string                    `json:"discord_role_id,omitempty"`
	DiscordAnnounceEnabled bool                      `json:"discord_announce_enabled"`
	CreatedBy              string                    `json:"created_by"`
	CreatedAt              time.Time                 `json:"created_at"`
	UpdatedAt              time.Time                 `json:"updated_at"`
}

// PublicTournament strictly exposes public-safe discovery data per DATA_ACCESS_POLICY.md.
type PublicTournament struct {
	ID                   string                    `json:"id"`
	OrganizationName     string                    `json:"organization_name"`
	Slug                 string                    `json:"slug"`
	Title                string                    `json:"title"`
	Description          string                    `json:"description"`
	GameCode             string                    `json:"game_code"`
	Status               TournamentStatus          `json:"status"`
	CompetitionMode      string                    `json:"competition_mode"`
	DraftMode            string                    `json:"draft_mode"`
	DraftScope           string                    `json:"draft_scope"`
	FormatType           string                    `json:"format_type"`
	RegistrationType     string                    `json:"registration_type"`
	EntryFeeAmount       int64                     `json:"entry_fee_amount"`
	EntryFeeCurrency     string                    `json:"entry_fee_currency"`
	MaxParticipants      int                       `json:"max_participants"`
	MaxTeams             int                       `json:"max_teams"`
	TeamSize             int                       `json:"team_size"`
	RaceConditions       *TournamentRaceConditions `json:"race_conditions,omitempty"`
	ConfirmedCount       int                       `json:"confirmed_count"`
	StartsAt             *time.Time                `json:"starts_at,omitempty"`
	RegistrationClosesAt *time.Time                `json:"registration_closes_at,omitempty"`
	CheckInStartsAt      *time.Time                `json:"check_in_starts_at,omitempty"`
	CheckInEndsAt        *time.Time                `json:"check_in_ends_at,omitempty"`
	DraftStartsAt        *time.Time                `json:"draft_starts_at,omitempty"`
	PrizePool            string                    `json:"prize_pool,omitempty"`
	RulesSummary         string                    `json:"rules_summary,omitempty"`
}

// TournamentAccess summarizes the signed-in actor's operational access to a tournament for public/draft views.
type TournamentAccess struct {
	TournamentID    string `json:"tournament_id"`
	OrganizationID  string `json:"organization_id,omitempty"`
	IsOrganizer     bool   `json:"is_organizer"`
	MyParticipantID string `json:"my_participant_id,omitempty"`
}

// PublicParticipant exposes only public-safe participant identity (no email/payment info).
type PublicParticipant struct {
	ID          string            `json:"id"`
	UserID      string            `json:"user_id"`
	DisplayName string            `json:"display_name"`
	UmaID       string            `json:"uma_id,omitempty"`
	TeamName    string            `json:"team_name,omitempty"`
	Status      ParticipantStatus `json:"status"`
	SeedNumber  *int              `json:"seed_number,omitempty"`
}

// Registration captures a player/team registration record.
type Registration struct {
	ID               string             `json:"id"`
	TournamentID     string             `json:"tournament_id"`
	TournamentTitle  string             `json:"tournament_title,omitempty"`
	TournamentSlug   string             `json:"tournament_slug,omitempty"`
	TournamentStatus TournamentStatus   `json:"tournament_status,omitempty"`
	OrganizationID   string             `json:"organization_id"`
	UserID           string             `json:"user_id"`
	Username         string             `json:"username,omitempty"`
	Email            string             `json:"email,omitempty"`
	EntryDisplayName string             `json:"entry_display_name"`
	UmaID            string             `json:"uma_id,omitempty"`
	DiscordID        string             `json:"discord_id,omitempty"`
	DiscordUsername  string             `json:"discord_username,omitempty"`
	TeamID           *string            `json:"team_id,omitempty"`
	TeamName         string             `json:"team_name,omitempty"`
	AdminNotes       string             `json:"admin_notes,omitempty"`
	Status           RegistrationStatus `json:"status"`
	RejectionReason  string             `json:"rejection_reason,omitempty"`
	Payment          *Payment           `json:"payment,omitempty"`
	Participant      *Participant       `json:"participant,omitempty"`
	CreatedAt        time.Time          `json:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at"`
}

// Payment captures manual payment evidence, Midtrans gateway metadata, and Finance verification state.
type Payment struct {
	ID                  string        `json:"id"`
	RegistrationID      string        `json:"registration_id"`
	TournamentID        string        `json:"tournament_id"`
	OrganizationID      string        `json:"organization_id"`
	UserID              string        `json:"user_id"`
	Username            string        `json:"username,omitempty"`
	EntryDisplayName    string        `json:"entry_display_name,omitempty"`
	Amount              int64         `json:"amount"`
	Currency            string        `json:"currency"`
	Status              PaymentStatus `json:"status"`
	Provider            string        `json:"provider,omitempty"`
	ProviderOrderID     string        `json:"provider_order_id,omitempty"`
	ProviderPaymentType string        `json:"provider_payment_type,omitempty"`
	ProviderStatus      string        `json:"provider_status,omitempty"`
	SnapRedirectURL     string        `json:"snap_redirect_url,omitempty"`
	RefundedAmount      int64         `json:"refunded_amount"`
	ProofReference      string        `json:"proof_reference,omitempty"`
	ProofNote           string        `json:"proof_note,omitempty"`
	SubmittedAt         *time.Time    `json:"submitted_at,omitempty"`
	VerifiedBy          *string       `json:"verified_by,omitempty"`
	VerificationReason  string        `json:"verification_reason,omitempty"`
	VerifiedAt          *time.Time    `json:"verified_at,omitempty"`
	CreatedAt           time.Time     `json:"created_at"`
	UpdatedAt           time.Time     `json:"updated_at"`
}

// Participant represents a confirmed tournament entrant.
type Participant struct {
	ID              string            `json:"id"`
	TournamentID    string            `json:"tournament_id"`
	RegistrationID  string            `json:"registration_id"`
	UserID          string            `json:"user_id"`
	TeamID          *string           `json:"team_id,omitempty"`
	DisplayName     string            `json:"display_name"`
	UmaID           string            `json:"uma_id,omitempty"`
	DiscordID       string            `json:"discord_id,omitempty"`
	DiscordUsername string            `json:"discord_username,omitempty"`
	AdminNotes      string            `json:"admin_notes,omitempty"`
	Status          ParticipantStatus `json:"status"`
	SeedNumber      *int              `json:"seed_number,omitempty"`
	CheckedInAt     *time.Time        `json:"checked_in_at,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
}

// PlayerExportRow represents a single row for organizer/finance player export (CSV/JSON).
type PlayerExportRow struct {
	PlayerID           string     `json:"id_player"`
	UmaID              string     `json:"id_uma"`
	DiscordID          string     `json:"discord_id,omitempty"`
	DiscordUsername    string     `json:"discord_username,omitempty"`
	ParticipantID      string     `json:"participant_id,omitempty"`
	Username           string     `json:"username"`
	DisplayName        string     `json:"display_name"`
	Email              string     `json:"email"`
	TeamName           string     `json:"team_name,omitempty"`
	RegistrationStatus string     `json:"registration_status"`
	PaymentStatus      string     `json:"payment_status,omitempty"`
	ParticipantStatus  string     `json:"participant_status,omitempty"`
	SeedNumber         *int       `json:"seed_number,omitempty"`
	CheckedInAt        *time.Time `json:"checked_in_at,omitempty"`
	DraftedUmas        string     `json:"drafted_umas,omitempty"`
	AdminNotes         string     `json:"admin_notes,omitempty"`
}

// PlayerImportRowError captures a per-row validation or conflict detail during CSV import.
type PlayerImportRowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// PlayerImportReport summarizes bulk CSV player import outcomes.
type PlayerImportReport struct {
	TotalRows int                    `json:"total_rows"`
	Created   int                    `json:"created"`
	Updated   int                    `json:"updated"`
	Skipped   int                    `json:"skipped"`
	Errors    []PlayerImportRowError `json:"errors"`
}

// DiscordEvent represents a lightweight asynchronous announcement event emitted after DB commit.
type DiscordEvent struct {
	TournamentID string
	Slug         string
	Title        string
	EventType    string
	Headline     string
	Body         string
	Severity     string // info | schedule | urgent | result | success
}

// DiscordAnnouncer is an optional non-blocking publisher implemented by the discordbot module.
type DiscordAnnouncer interface {
	Publish(evt DiscordEvent)
}

// StaffRoleAssignment represents a tournament-scoped role grant.
type StaffRoleAssignment struct {
	ID          string            `json:"id"`
	UserID      string            `json:"user_id"`
	Username    string            `json:"username"`
	DisplayName string            `json:"display_name"`
	RoleCode    identity.RoleCode `json:"role_code"`
	Reason      string            `json:"reason,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
}

// TeamMember represents a member on a tournament team roster.
type TeamMember struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	UmaID       string `json:"uma_id,omitempty"`
	MemberRole  string `json:"member_role"`
}

// Team represents a tournament team with its roster.
type Team struct {
	ID            string       `json:"id"`
	TournamentID  string       `json:"tournament_id"`
	Name          string       `json:"name"`
	Status        TeamStatus   `json:"status"`
	CaptainUserID *string      `json:"captain_user_id,omitempty"`
	Members       []TeamMember `json:"members"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}
