package competition

import (
	"reflect"
	"testing"
)

func TestComputeTeamDraftTurnTrackToUmaPipeline(t *testing.T) {
	order := []string{"teamA", "teamB"}
	// 1 track ban each (2) + 1 track pick + 1 condition pick + 1 pre-ban each (2) + 3 snake picks each (6) + 0 post-ban = 12 turns
	wantPhases := []string{
		"track_ban", "track_ban",
		"track_pick", "condition_pick",
		"pre_ban", "pre_ban",
		"snake_pick", "snake_pick", "snake_pick", "snake_pick", "snake_pick", "snake_pick",
	}
	wantActors := []string{
		"teamA", "teamB",
		"teamA", "teamB",
		"teamA", "teamB",
		"teamA", "teamB", "teamB", "teamA", "teamA", "teamB",
	}

	for i := range wantPhases {
		turn := ComputeTeamDraftTurn(order, true, 1, 1, 3, 0, i)
		if turn.Phase != wantPhases[i] {
			t.Fatalf("step %d: expected phase %q, got %q", i, wantPhases[i], turn.Phase)
		}
		if turn.ActiveParticipantID != wantActors[i] {
			t.Fatalf("step %d: expected actor %q, got %q", i, wantActors[i], turn.ActiveParticipantID)
		}
		if turn.TotalTurns != len(wantPhases) {
			t.Fatalf("step %d: expected total turns %d, got %d", i, len(wantPhases), turn.TotalTurns)
		}
	}
	done := ComputeTeamDraftTurn(order, true, 1, 1, 3, 0, len(wantPhases))
	if !done.Completed || done.Phase != "completed" {
		t.Fatalf("expected completed at step %d, got %+v", len(wantPhases), done)
	}
}

func TestStandardSeedOrderBalancesLeftAndRightHalves(t *testing.T) {
	got8 := StandardSeedOrder(8)
	want8 := []int{1, 8, 4, 5, 2, 7, 3, 6}
	if !reflect.DeepEqual(got8, want8) {
		t.Fatalf("StandardSeedOrder(8) = %v, want %v", got8, want8)
	}
	got64 := StandardSeedOrder(64)
	if len(got64) != 64 || got64[0] != 1 || got64[32] != 2 {
		t.Fatalf("StandardSeedOrder(64) should place Seed 1 on left [0] and Seed 2 on right [32], got len=%d [0]=%d [32]=%d", len(got64), got64[0], got64[32])
	}
}

func TestComputeUmaDrafterTurnSnakeOrder(t *testing.T) {
	order := []string{"p1", "p2", "p3"}
	// 1 pre-ban each (3), 2 snake picks each (6), 1 post-ban each (3) => 12 total turns.
	expected := []struct {
		phase string
		act   string
		round int
		part  string
	}{
		{"pre_ban", "pre_ban", 1, "p1"},
		{"pre_ban", "pre_ban", 1, "p2"},
		{"pre_ban", "pre_ban", 1, "p3"},
		// Snake pick round 1: p1 -> p2 -> p3
		{"snake_pick", "pick", 1, "p1"},
		{"snake_pick", "pick", 1, "p2"},
		{"snake_pick", "pick", 1, "p3"},
		// Snake pick round 2 (reversed!): p3 -> p2 -> p1
		{"snake_pick", "pick", 2, "p3"},
		{"snake_pick", "pick", 2, "p2"},
		{"snake_pick", "pick", 2, "p1"},
		// Post-ban round 1 (reverse order fairness): p3 -> p2 -> p1
		{"post_ban", "post_ban", 1, "p3"},
		{"post_ban", "post_ban", 1, "p2"},
		{"post_ban", "post_ban", 1, "p1"},
	}

	for i, exp := range expected {
		got := ComputeUmaDrafterTurn(order, 1, 2, 1, i)
		if got.Completed || got.Phase != exp.phase || got.ActionType != exp.act || got.RoundNumber != exp.round || got.ActiveParticipantID != exp.part {
			t.Fatalf("step %d: expected %+v, got %+v", i, exp, got)
		}
	}

	done := ComputeUmaDrafterTurn(order, 1, 2, 1, 12)
	if !done.Completed || done.Phase != "completed" {
		t.Fatalf("expected completed at step 12, got %+v", done)
	}
}
