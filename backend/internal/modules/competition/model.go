package competition

import (
	"errors"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
)

var (
	ErrNotFound                  = errors.New("competition resource not found")
	ErrForbidden                 = errors.New("insufficient permissions for competition operation")
	ErrSelfVerificationForbidden = errors.New("separation of duties: users cannot verify their own submitted race result")
	ErrScoringLocked             = errors.New("scoring rules are locked while tournament is in_progress; elevated permission and reason required")
	ErrInsufficientParticipants  = errors.New("at least 2 confirmed participants are required to generate a bracket")
	ErrInvalidState              = errors.New("invalid competition state for this operation")
	ErrStageAlreadyExists        = errors.New("single elimination stage already exists for this tournament")
	ErrCharacterUnavailable      = errors.New("selected umamusume character is already banned or drafted")
	ErrNotYourDraftTurn          = errors.New("it is not your turn in this draft session")
)

// ValidationError carries structured field validation failures.
type ValidationError struct {
	Fields []httpserver.FieldError
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

type DraftTurnEntry struct {
	ParticipantID string `json:"participant_id"`
	UserID        string `json:"user_id,omitempty"`
	TeamID        string `json:"team_id,omitempty"`
	TeamName      string `json:"team_name,omitempty"`
	DisplayName   string `json:"display_name"`
	UmaID         string `json:"uma_id,omitempty"`
}

type DraftSession struct {
	ID                     string                 `json:"id"`
	TournamentID           string                 `json:"tournament_id"`
	MatchID                *string                `json:"match_id,omitempty"`
	DraftScope             string                 `json:"draft_scope"`
	DraftMode              string                 `json:"draft_mode"`
	FormatStyle            string                 `json:"format_style"`
	Status                 string                 `json:"status"`
	CurrentPhase           string                 `json:"current_phase"`
	IncludeTrackDraft      bool                   `json:"include_track_draft"`
	TrackBansPerTeam       int                    `json:"track_bans_per_team"`
	TrackPool              []TrackCatalogItem     `json:"track_pool,omitempty"`
	SelectedTrack          *DraftedTrackCondition `json:"selected_track,omitempty"`
	PreBansPerPlayer       int                    `json:"pre_bans_per_player"`
	PicksPerPlayer         int                    `json:"picks_per_player"`
	PostBansPerPlayer      int                    `json:"post_bans_per_player"`
	TurnSeconds            int                    `json:"turn_seconds"`
	TurnStartedAt          *time.Time             `json:"turn_started_at,omitempty"`
	TurnDeadlineAt         *time.Time             `json:"turn_deadline_at,omitempty"`
	PausedRemainingSeconds *int                   `json:"paused_remaining_seconds,omitempty"`
	ServerNow              time.Time              `json:"server_now"`
	TurnOrder              []DraftTurnEntry       `json:"turn_order"`
	CurrentTurn            *DraftTurn             `json:"current_turn,omitempty"`
	CurrentRound           int                    `json:"current_round"`
	CurrentPickNo          int                    `json:"current_pick_no"`
	CreatedAt              time.Time              `json:"created_at"`
}

type DraftPick struct {
	ID                  string         `json:"id"`
	DraftSessionID      string         `json:"draft_session_id"`
	PickNumber          int            `json:"pick_number"`
	RoundNumber         int            `json:"round_number"`
	ActionType          string         `json:"action_type"`
	ItemCategory        string         `json:"item_category"`
	ParticipantID       string         `json:"participant_id"`
	TeamID              *string        `json:"team_id,omitempty"`
	ParticipantName     string         `json:"participant_name"`
	TargetParticipantID *string        `json:"target_participant_id,omitempty"`
	PickedItem          string         `json:"picked_item"`
	UmapyoiCharaID      *int           `json:"umapyoi_chara_id,omitempty"`
	UmaGameID           *int           `json:"uma_game_id,omitempty"`
	UmaNameEN           string         `json:"uma_name_en,omitempty"`
	UmaNameJP           string         `json:"uma_name_jp,omitempty"`
	UmaThumbImg         string         `json:"uma_thumb_img,omitempty"`
	UmaColorMain        string         `json:"uma_color_main,omitempty"`
	Metadata            map[string]any `json:"metadata,omitempty"`
	PickedBy            string         `json:"picked_by"`
	Notes               string         `json:"notes,omitempty"`
	CreatedAt           time.Time      `json:"created_at"`
}

type Stage struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	FormatType string    `json:"format_type"`
	OrderIndex int       `json:"order_index"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

type MatchParticipant struct {
	ParticipantID string `json:"participant_id"`
	DisplayName   string `json:"display_name"`
	TeamName      string `json:"team_name,omitempty"`
	SeedNumber    *int   `json:"seed_number,omitempty"`
	SlotNumber    int    `json:"slot_number"`
}

type Match struct {
	ID                  string             `json:"id"`
	StageID             string             `json:"stage_id"`
	RoundNumber         int                `json:"round_number"`
	MatchNumber         int                `json:"match_number"`
	Title               string             `json:"title"`
	Status              string             `json:"status"`
	RequiredRaces       int                `json:"required_races"`
	WinnerParticipantID *string            `json:"winner_participant_id,omitempty"`
	NextMatchID         *string            `json:"next_match_id,omitempty"`
	ScheduledAt         *time.Time         `json:"scheduled_at,omitempty"`
	Participants        []MatchParticipant `json:"participants"`
	Races               []Race             `json:"races"`
}

type Race struct {
	ID              string `json:"id"`
	MatchID         string `json:"match_id"`
	RaceNumber      int    `json:"race_number"`
	Title           string `json:"title"`
	TrackName       string `json:"track_name"`
	DistanceMeters  int    `json:"distance_meters"`
	Surface         string `json:"surface"`
	Direction       string `json:"direction"`
	GroundCondition string `json:"ground_condition"`
	Weather         string `json:"weather"`
	Season          string `json:"season"`
	Status          string `json:"status"`
}

type RaceResultEntry struct {
	ParticipantID       string  `json:"participant_id"`
	DisplayName         string  `json:"display_name,omitempty"`
	Placement           int     `json:"placement"`
	FinishTime          string  `json:"finish_time,omitempty"`
	BonusPoints         float64 `json:"bonus_points"`
	PenaltyPoints       float64 `json:"penalty_points"`
	ParticipationPoints float64 `json:"participation_points"`
}

type RaceResult struct {
	ID                 string            `json:"id"`
	RaceID             string            `json:"race_id"`
	RaceTitle          string            `json:"race_title,omitempty"`
	Version            int               `json:"version"`
	ResultStatus       string            `json:"result_status"`
	VerificationStatus string            `json:"verification_status"`
	EvidenceURL        string            `json:"evidence_url,omitempty"`
	Notes              string            `json:"notes,omitempty"`
	SubmittedBy        string            `json:"submitted_by"`
	SubmittedByName    string            `json:"submitted_by_name,omitempty"`
	SubmittedAt        time.Time         `json:"submitted_at"`
	VerifiedBy         *string           `json:"verified_by,omitempty"`
	VerificationReason string            `json:"verification_reason,omitempty"`
	VerifiedAt         *time.Time        `json:"verified_at,omitempty"`
	CorrectionReason   string            `json:"correction_reason,omitempty"`
	Entries            []RaceResultEntry `json:"entries"`
}

type ScoringConfig struct {
	ID                 string             `json:"id"`
	TeamAggregation    string             `json:"team_aggregation"`
	TeamTopN           *int               `json:"team_top_n,omitempty"`
	IsLocked           bool               `json:"is_locked"`
	ActiveVersion      int                `json:"active_version"`
	PlacementPoints    map[string]float64 `json:"placement_points"`
	ParticipationPoint float64            `json:"participation_point"`
}

type Standing struct {
	StandingType    string    `json:"standing_type"`
	ParticipantID   *string   `json:"participant_id,omitempty"`
	TeamID          *string   `json:"team_id,omitempty"`
	DisplayName     string    `json:"display_name"`
	Rank            int       `json:"rank"`
	TotalPoints     float64   `json:"total_points"`
	RacesCounted    int       `json:"races_counted"`
	FirstPlaces     int       `json:"first_places"`
	IsUnresolvedTie bool      `json:"is_unresolved_tie"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type CompetitionSnapshot struct {
	DraftSession        *DraftSession  `json:"draft_session,omitempty"`
	DraftSessions       []DraftSession `json:"draft_sessions,omitempty"`
	DraftPicks          []DraftPick    `json:"draft_picks"`
	Stages              []Stage        `json:"stages"`
	Matches             []Match        `json:"matches"`
	Results             []RaceResult   `json:"results,omitempty"`
	ScoringConfig       *ScoringConfig `json:"scoring_config,omitempty"`
	IndividualStandings []Standing     `json:"individual_standings"`
	TeamStandings       []Standing     `json:"team_standings"`
}

type CorrectionOutcome struct {
	Result                   RaceResult `json:"result"`
	AdvancementImpactWarning bool       `json:"advancement_impact_warning"`
}
