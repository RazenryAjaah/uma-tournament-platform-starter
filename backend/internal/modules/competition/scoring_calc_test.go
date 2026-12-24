package competition

import "testing"

func TestComputeRaceEntryScoreFormula(t *testing.T) {
	rules := DefaultPlacementPoints()
	score := ComputeRaceEntryScore(1, rules, 1, 2.5, 0, 1.0)
	// 10 (1st) + 2.5 (bonus) + 1 (default participation) - 1 (penalty) = 12.5
	if score.TotalPoints != 12.5 {
		t.Fatalf("expected 12.5, got %v", score.TotalPoints)
	}
}

func TestComputeIndividualStandingsDeterministicAndTieDetection(t *testing.T) {
	rows := []VerifiedScoreRow{
		{ParticipantID: "p1", DisplayName: "Special Week", Placement: 1, TotalPoints: 10},
		{ParticipantID: "p2", DisplayName: "Silence Suzuka", Placement: 2, TotalPoints: 6},
		{ParticipantID: "p2", DisplayName: "Silence Suzuka", Placement: 3, TotalPoints: 4},
		{ParticipantID: "p3", DisplayName: "Tokai Teio", Placement: 1, TotalPoints: 10},
	}

	standings := ComputeIndividualStandings(rows)
	if len(standings) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(standings))
	}

	// p1 and p3 both have 10 pts & 1 first place -> tied at Rank 1, flagged IsUnresolvedTie.
	if standings[0].Rank != 1 || standings[1].Rank != 1 {
		t.Fatalf("expected rank 1 tie for p1 & p3, got %+v", standings)
	}
	if !standings[0].IsUnresolvedTie || !standings[1].IsUnresolvedTie {
		t.Fatalf("expected unresolved tie flag on tied rows, got %+v", standings)
	}

	// p2 has 10 pts but 0 first places -> tie-broken to Rank 3!
	if standings[2].DisplayName != "Silence Suzuka" || standings[2].Rank != 3 || standings[2].IsUnresolvedTie {
		t.Fatalf("expected Silence Suzuka at rank 3 via first-place tie-break, got %+v", standings[2])
	}
}

func TestComputeTeamStandingsAllMembersVsTopN(t *testing.T) {
	teamA := "team-a"
	teamB := "team-b"
	rows := []VerifiedScoreRow{
		{ParticipantID: "a1", DisplayName: "A1", TeamID: &teamA, TeamName: "Spica", Placement: 1, TotalPoints: 10},
		{ParticipantID: "a2", DisplayName: "A2", TeamID: &teamA, TeamName: "Spica", Placement: 2, TotalPoints: 6},
		{ParticipantID: "a3", DisplayName: "A3", TeamID: &teamA, TeamName: "Spica", Placement: 5, TotalPoints: 1},
		{ParticipantID: "b1", DisplayName: "B1", TeamID: &teamB, TeamName: "Rigil", Placement: 1, TotalPoints: 10},
		{ParticipantID: "b2", DisplayName: "B2", TeamID: &teamB, TeamName: "Rigil", Placement: 4, TotalPoints: 4},
		{ParticipantID: "b3", DisplayName: "B3", TeamID: &teamB, TeamName: "Rigil", Placement: 4, TotalPoints: 4},
	}

	// All members: Rigil = 18, Spica = 17 -> Rigil wins.
	allMembers := ComputeTeamStandings(rows, "all_members", 0)
	if allMembers[0].DisplayName != "Rigil" || allMembers[0].TotalPoints != 18 {
		t.Fatalf("expected Rigil (18) first under all_members, got %+v", allMembers)
	}

	// Top 2: Spica = 10+6 = 16, Rigil = 10+4 = 14 -> Spica wins!
	top2 := ComputeTeamStandings(rows, "top_n", 2)
	if top2[0].DisplayName != "Spica" || top2[0].TotalPoints != 16 {
		t.Fatalf("expected Spica (16) first under top_n=2, got %+v", top2)
	}
	if top2[1].DisplayName != "Rigil" || top2[1].TotalPoints != 14 {
		t.Fatalf("expected Rigil (14) second under top_n=2, got %+v", top2)
	}
}
