package tournament

import "testing"

func TestTournamentStateMachine(t *testing.T) {
	validPairs := [][2]TournamentStatus{
		{StatusDraft, StatusConfigured},
		{StatusConfigured, StatusPublished},
		{StatusPublished, StatusRegistrationOpen},
		{StatusRegistrationOpen, StatusRegistrationClosed},
		{StatusRegistrationClosed, StatusCheckIn},
		{StatusCheckIn, StatusSeeding},
		{StatusSeeding, StatusDraftPhase},
		{StatusSeeding, StatusReady},
		{StatusDraftPhase, StatusReady},
		{StatusReady, StatusInProgress},
		{StatusInProgress, StatusCompleted},
		{StatusCompleted, StatusArchived},
	}
	for _, pair := range validPairs {
		if !CanTransitionTournament(pair[0], pair[1]) {
			t.Fatalf("expected valid transition %s -> %s", pair[0], pair[1])
		}
	}

	invalidPairs := [][2]TournamentStatus{
		{StatusDraft, StatusInProgress},
		{StatusDraft, StatusRegistrationOpen},
		{StatusPublished, StatusInProgress},
		{StatusInProgress, StatusDraft},
		{StatusArchived, StatusDraft},
	}
	for _, pair := range invalidPairs {
		if CanTransitionTournament(pair[0], pair[1]) {
			t.Fatalf("expected illegal transition %s -> %s to be rejected", pair[0], pair[1])
		}
	}
}

func TestPaymentStateMachine(t *testing.T) {
	if !CanTransitionPayment(PayUnpaid, PayProofSubmitted) {
		t.Fatal("expected unpaid -> proof_submitted")
	}
	if !CanTransitionPayment(PayProofSubmitted, PayApproved) {
		t.Fatal("expected proof_submitted -> approved")
	}
	if !CanTransitionPayment(PayRejected, PayProofSubmitted) {
		t.Fatal("expected rejected -> proof_submitted for resubmission")
	}
	if CanTransitionPayment(PayUnpaid, PayApproved) {
		t.Fatal("unpaid payment must NOT jump straight to approved without proof")
	}
	if CanTransitionPayment(PayRefunded, PayApproved) {
		t.Fatal("refunded payment must NOT transition back to approved")
	}
}
