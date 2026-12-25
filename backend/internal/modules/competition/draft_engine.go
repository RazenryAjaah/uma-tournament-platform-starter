package competition

// DraftTurn describes the deterministic active turn in an UmaDrafter / Team Track-to-Uma session.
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
// for stepIndex (0-based count of recorded actions) in an Uma-only draft session:
//  1. Pre-Ban Phase: round-robin bans across turnOrder (preBansPerPlayer rounds)
//  2. Snake Pick Phase: alternating forward/reverse snake order (picksPerPlayer rounds)
//  3. Post-Ban Phase: round-robin opponent roster bans (postBansPerPlayer rounds)
//  4. Completed
func ComputeUmaDrafterTurn(
	turnOrder []string,
	preBansPerPlayer, picksPerPlayer, postBansPerPlayer int,
	stepIndex int,
) DraftTurn {
	return ComputeTeamDraftTurn(turnOrder, false, 0, preBansPerPlayer, picksPerPlayer, postBansPerPlayer, stepIndex)
}

// ComputeTeamDraftTurn computes the exact deterministic turn across the full Team Draft pipeline:
//   - Optional Track & Condition Phase (when includeTrackDraft == true):
//     1. track_ban      (n * trackBansPerTeam steps)
//     2. track_pick     (1 step — Seed 1 / first team locks the track)
//     3. condition_pick (1 step — opposing / second team locks Season + Weather + Ground)
//   - Uma Musume Phase:
//     4. pre_ban        (n * preBansPerPlayer steps)
//     5. snake_pick     (n * picksPerPlayer steps, alternating forward/reverse per round)
//     6. post_ban       (n * postBansPerPlayer steps, reverse order)
//     7. completed
func ComputeTeamDraftTurn(
	turnOrder []string,
	includeTrackDraft bool,
	trackBansPerTeam, preBansPerPlayer, picksPerPlayer, postBansPerPlayer int,
	stepIndex int,
) DraftTurn {
	n := len(turnOrder)
	if n == 0 {
		return DraftTurn{Phase: "completed", Completed: true}
	}
	if trackBansPerTeam < 0 {
		trackBansPerTeam = 0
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

	trackBanTotal := 0
	trackPickTotal := 0
	condPickTotal := 0
	if includeTrackDraft {
		trackBanTotal = n * trackBansPerTeam
		trackPickTotal = 1
		condPickTotal = 1
	}
	trackSectionTotal := trackBanTotal + trackPickTotal + condPickTotal

	preTotal := n * preBansPerPlayer
	pickTotal := n * picksPerPlayer
	postTotal := n * postBansPerPlayer
	grandTotal := trackSectionTotal + preTotal + pickTotal + postTotal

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

	if includeTrackDraft {
		if stepIndex < trackBanTotal {
			round := (stepIndex / n) + 1
			pos := stepIndex % n
			return DraftTurn{
				Phase:               "track_ban",
				ActionType:          "track_ban",
				RoundNumber:         round,
				TurnIndex:           stepIndex + 1,
				TotalTurns:          grandTotal,
				ActiveParticipantID: turnOrder[pos],
			}
		}
		if stepIndex == trackBanTotal {
			return DraftTurn{
				Phase:               "track_pick",
				ActionType:          "track_pick",
				RoundNumber:         1,
				TurnIndex:           stepIndex + 1,
				TotalTurns:          grandTotal,
				ActiveParticipantID: turnOrder[0],
			}
		}
		if stepIndex == trackBanTotal+1 {
			condIdx := 1 % n
			return DraftTurn{
				Phase:               "condition_pick",
				ActionType:          "condition_pick",
				RoundNumber:         1,
				TurnIndex:           stepIndex + 1,
				TotalTurns:          grandTotal,
				ActiveParticipantID: turnOrder[condIdx],
			}
		}
	}

	umaStep := stepIndex - trackSectionTotal
	if umaStep < preTotal {
		round := (umaStep / n) + 1
		pos := umaStep % n
		return DraftTurn{
			Phase:               "pre_ban",
			ActionType:          "pre_ban",
			RoundNumber:         round,
			TurnIndex:           stepIndex + 1,
			TotalTurns:          grandTotal,
			ActiveParticipantID: turnOrder[pos],
		}
	}

	pickOffset := umaStep - preTotal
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

	postOffset := umaStep - preTotal - pickTotal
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
