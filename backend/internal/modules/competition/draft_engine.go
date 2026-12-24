package competition

// DraftTurn describes the deterministic active turn in an UmaDrafter session.
type DraftTurn struct {
	Phase               string `json:"phase"`
	ActionType          string `json:"action_type"`
	RoundNumber         int    `json:"round_number"`
	TurnIndex           int    `json:"turn_index"`
	TotalTurns          int    `json:"total_turns"`
	ActiveParticipantID string `json:"active_participant_id,omitempty"`
	Completed           bool   `json:"completed"`
}

// ComputeUmaDrafterTurn calculates the exact phase, action type, and active participant
// for stepIndex (0-based count of recorded actions) in an UmaDrafter session:
//  1. Pre-Ban Phase: round-robin bans across turnOrder (preBansPerPlayer rounds)
//  2. Snake Pick Phase: alternating forward/reverse snake order (picksPerPlayer rounds)
//  3. Post-Ban Phase: round-robin opponent roster bans (postBansPerPlayer rounds)
//  4. Completed
func ComputeUmaDrafterTurn(
	turnOrder []string,
	preBansPerPlayer, picksPerPlayer, postBansPerPlayer int,
	stepIndex int,
) DraftTurn {
	n := len(turnOrder)
	if n == 0 {
		return DraftTurn{Phase: "completed", Completed: true}
	}
	if preBansPerPlayer < 0 {
		preBansPerPlayer = 0
	}
	if picksPerPlayer < 1 {
		picksPerPlayer = 1
	}
	if postBansPerPlayer < 0 {
		postBansPerPlayer = 0
	}

	preTotal := n * preBansPerPlayer
	pickTotal := n * picksPerPlayer
	postTotal := n * postBansPerPlayer
	grandTotal := preTotal + pickTotal + postTotal

	if stepIndex < 0 {
		stepIndex = 0
	}
	if stepIndex >= grandTotal {
		return DraftTurn{
			Phase:      "completed",
			TurnIndex:  grandTotal,
			TotalTurns: grandTotal,
			Completed:  true,
		}
	}

	if stepIndex < preTotal {
		round := (stepIndex / n) + 1
		pos := stepIndex % n
		return DraftTurn{
			Phase:               "pre_ban",
			ActionType:          "pre_ban",
			RoundNumber:         round,
			TurnIndex:           stepIndex + 1,
			TotalTurns:          grandTotal,
			ActiveParticipantID: turnOrder[pos],
		}
	}

	pickOffset := stepIndex - preTotal
	if pickOffset < pickTotal {
		round := (pickOffset / n) + 1
		pos := pickOffset % n
		// Snake draft reverses order on even rounds (round 2, 4, 6...).
		if round%2 == 0 {
			pos = (n - 1) - pos
		}
		return DraftTurn{
			Phase:               "snake_pick",
			ActionType:          "pick",
			RoundNumber:         round,
			TurnIndex:           stepIndex + 1,
			TotalTurns:          grandTotal,
			ActiveParticipantID: turnOrder[pos],
		}
	}

	postOffset := stepIndex - preTotal - pickTotal
	round := (postOffset / n) + 1
	// Reverse order on post-ban so later drafters ban first for fairness.
	pos := (n - 1) - (postOffset % n)
	return DraftTurn{
		Phase:               "post_ban",
		ActionType:          "post_ban",
		RoundNumber:         round,
		TurnIndex:           stepIndex + 1,
		TotalTurns:          grandTotal,
		ActiveParticipantID: turnOrder[pos],
	}
}
