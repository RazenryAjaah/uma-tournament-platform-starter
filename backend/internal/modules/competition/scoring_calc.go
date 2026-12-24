package competition

import (
	"math"
	"slices"
	"strconv"
)

// ScoreInput represents a single verified race entry input to the deterministic Scoring Engine.
type ScoreInput struct {
	ParticipantID       string
	DisplayName         string
	TeamID              *string
	TeamName            string
	Placement           int
	BonusPoints         float64
	ParticipationPoints float64
	PenaltyPoints       float64
}

// ComputedScore is the deterministic score breakdown for one race entry.
type ComputedScore struct {
	PlacementPoints     float64
	BonusPoints         float64
	ParticipationPoints float64
	PenaltyPoints       float64
	TotalPoints         float64
}

// StandingRow is a deterministic calculated rank entry (individual or team).
type StandingRow struct {
	ParticipantID   *string
	TeamID          *string
	DisplayName     string
	Rank            int
	TotalPoints     float64
	RacesCounted    int
	FirstPlaces     int
	IsUnresolvedTie bool
}

// DefaultPlacementPoints returns the default Uma Musume placement point table.
func DefaultPlacementPoints() map[string]float64 {
	return map[string]float64{
		"1": 10,
		"2": 6,
		"3": 4,
		"4": 2,
		"5": 1,
	}
}

// ComputeRaceEntryScore calculates: Placement + Bonus + Participation - Penalty deterministically.
func ComputeRaceEntryScore(
	placement int,
	placementMap map[string]float64,
	defaultParticipation float64,
	bonus, participation, penalty float64,
) ComputedScore {
	placementPts := placementMap[strconv.Itoa(placement)]
	partPts := participation
	if partPts == 0 && defaultParticipation > 0 {
		partPts = defaultParticipation
	}
	total := round2(placementPts + bonus + partPts - penalty)
	return ComputedScore{
		PlacementPoints:     round2(placementPts),
		BonusPoints:         round2(bonus),
		ParticipationPoints: round2(partPts),
		PenaltyPoints:       round2(penalty),
		TotalPoints:         total,
	}
}

// VerifiedScoreRow represents an active verified score entry used to compute standings.
type VerifiedScoreRow struct {
	ParticipantID string
	DisplayName   string
	TeamID        *string
	TeamName      string
	Placement     int
	TotalPoints   float64
}

// ComputeIndividualStandings deterministically ranks individual participants and flags unresolved ties.
func ComputeIndividualStandings(rows []VerifiedScoreRow) []StandingRow {
	type agg struct {
		id           string
		displayName  string
		totalPoints  float64
		racesCounted int
		firstPlaces  int
	}

	byParticipant := make(map[string]*agg)
	for _, r := range rows {
		cur, ok := byParticipant[r.ParticipantID]
		if !ok {
			cur = &agg{id: r.ParticipantID, displayName: r.DisplayName}
			byParticipant[r.ParticipantID] = cur
		}
		cur.totalPoints = round2(cur.totalPoints + r.TotalPoints)
		cur.racesCounted++
		if r.Placement == 1 {
			cur.firstPlaces++
		}
	}

	list := make([]StandingRow, 0, len(byParticipant))
	for _, a := range byParticipant {
		pid := a.id
		list = append(list, StandingRow{
			ParticipantID: &pid,
			DisplayName:   a.displayName,
			TotalPoints:   a.totalPoints,
			RacesCounted:  a.racesCounted,
			FirstPlaces:   a.firstPlaces,
		})
	}

	sortAndRankStandings(list)
	return list
}

// ComputeTeamStandings aggregates member totals per team using all_members (default) or top_n.
func ComputeTeamStandings(rows []VerifiedScoreRow, aggregationMode string, topN int) []StandingRow {
	type memberAgg struct {
		participantID string
		teamID        string
		teamName      string
		totalPoints   float64
		racesCounted  int
		firstPlaces   int
	}

	members := make(map[string]*memberAgg)
	for _, r := range rows {
		if r.TeamID == nil || *r.TeamID == "" {
			continue
		}
		key := *r.TeamID + ":" + r.ParticipantID
		cur, ok := members[key]
		if !ok {
			cur = &memberAgg{
				participantID: r.ParticipantID,
				teamID:        *r.TeamID,
				teamName:      r.TeamName,
			}
			members[key] = cur
		}
		cur.totalPoints = round2(cur.totalPoints + r.TotalPoints)
		cur.racesCounted++
		if r.Placement == 1 {
			cur.firstPlaces++
		}
	}

	byTeam := make(map[string][]*memberAgg)
	for _, m := range members {
		byTeam[m.teamID] = append(byTeam[m.teamID], m)
	}

	list := make([]StandingRow, 0, len(byTeam))
	for teamID, teamMembers := range byTeam {
		slices.SortFunc(teamMembers, func(a, b *memberAgg) int {
			switch {
			case a.totalPoints > b.totalPoints:
				return -1
			case a.totalPoints < b.totalPoints:
				return 1
			case a.firstPlaces > b.firstPlaces:
				return -1
			case a.firstPlaces < b.firstPlaces:
				return 1
			case a.participantID < b.participantID:
				return -1
			case a.participantID > b.participantID:
				return 1
			default:
				return 0
			}
		})

		limit := len(teamMembers)
		if aggregationMode == "top_n" && topN > 0 && topN < limit {
			limit = topN
		}

		var total float64
		var races, firsts int
		teamName := teamMembers[0].teamName
		for i := 0; i < limit; i++ {
			total = round2(total + teamMembers[i].totalPoints)
			races += teamMembers[i].racesCounted
			firsts += teamMembers[i].firstPlaces
		}

		tid := teamID
		list = append(list, StandingRow{
			TeamID:       &tid,
			DisplayName:  teamName,
			TotalPoints:  total,
			RacesCounted: races,
			FirstPlaces:  firsts,
		})
	}

	sortAndRankStandings(list)
	return list
}

func sortAndRankStandings(list []StandingRow) {
	slices.SortFunc(list, func(a, b StandingRow) int {
		switch {
		case a.TotalPoints > b.TotalPoints:
			return -1
		case a.TotalPoints < b.TotalPoints:
			return 1
		case a.FirstPlaces > b.FirstPlaces:
			return -1
		case a.FirstPlaces < b.FirstPlaces:
			return 1
		case a.DisplayName < b.DisplayName:
			return -1
		case a.DisplayName > b.DisplayName:
			return 1
		default:
			return 0
		}
	})

	for i := range list {
		if i > 0 &&
			list[i].TotalPoints == list[i-1].TotalPoints &&
			list[i].FirstPlaces == list[i-1].FirstPlaces {
			list[i].Rank = list[i-1].Rank
			list[i].IsUnresolvedTie = true
			list[i-1].IsUnresolvedTie = true
		} else {
			list[i].Rank = i + 1
		}
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
