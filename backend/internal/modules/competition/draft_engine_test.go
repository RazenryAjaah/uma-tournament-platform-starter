package competition

import "testing"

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
