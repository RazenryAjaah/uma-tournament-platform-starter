package tournament

import "slices"

// AllowedTournamentTransitions enforces the canonical 12-state Tournament State Machine
// from docs/domain/TOURNAMENT_LIFECYCLE.md.
var allowedTournamentTransitions = map[TournamentStatus][]TournamentStatus{
	StatusDraft:              {StatusConfigured},
	StatusConfigured:         {StatusPublished, StatusDraft},
	StatusPublished:          {StatusRegistrationOpen, StatusConfigured},
	StatusRegistrationOpen:   {StatusRegistrationClosed},
	StatusRegistrationClosed: {StatusCheckIn, StatusRegistrationOpen},
	StatusCheckIn:            {StatusSeeding},
	StatusSeeding:            {StatusDraftPhase, StatusReady},
	StatusDraftPhase:         {StatusReady},
	StatusReady:              {StatusInProgress},
	StatusInProgress:         {StatusCompleted},
	StatusCompleted:          {StatusArchived},
	StatusArchived:           {},
}

// CanTransitionTournament returns true when from -> to is an allowed lifecycle transition.
func CanTransitionTournament(from, to TournamentStatus) bool {
	return slices.Contains(allowedTournamentTransitions[from], to)
}

// NextTournamentStatuses returns valid next states from current.
func NextTournamentStatuses(current TournamentStatus) []TournamentStatus {
	return slices.Clone(allowedTournamentTransitions[current])
}

// CanTransitionPayment enforces the independent Payment State Machine.
var allowedPaymentTransitions = map[PaymentStatus][]PaymentStatus{
	PayUnpaid:         {PayProofSubmitted},
	PayProofSubmitted: {PayUnderReview, PayApproved, PayRejected},
	PayUnderReview:    {PayApproved, PayRejected},
	PayRejected:       {PayProofSubmitted},
	PayApproved:       {PayRefunded},
	PayRefunded:       {},
}

// CanTransitionPayment returns true when from -> to is valid in the Payment state machine.
func CanTransitionPayment(from, to PaymentStatus) bool {
	return slices.Contains(allowedPaymentTransitions[from], to)
}
