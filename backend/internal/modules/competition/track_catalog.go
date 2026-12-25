package competition

import "strings"

// TrackCatalogItem describes an official Uma Musume racecourse + distance + surface preset.
type TrackCatalogItem struct {
	ID             string `json:"id"`
	TrackName      string `json:"track_name"`
	DistanceMeters int    `json:"distance_meters"`
	DistanceType   string `json:"distance_type"` // sprint | mile | medium | long
	Surface        string `json:"surface"`       // turf | dirt
	Direction      string `json:"direction"`     // right | left | straight
	Label          string `json:"label"`
}

// DraftedTrackCondition stores the locked track & environmental conditions chosen in a Team Draft.
type DraftedTrackCondition struct {
	TrackID         string `json:"track_id,omitempty"`
	TrackName       string `json:"track_name"`
	DistanceMeters  int    `json:"distance_meters"`
	DistanceType    string `json:"distance_type,omitempty"`
	Surface         string `json:"surface"`
	Direction       string `json:"direction"`
	GroundCondition string `json:"ground_condition,omitempty"`
	Weather         string `json:"weather,omitempty"`
	Season          string `json:"season,omitempty"`
}

// DefaultUmaMusumeTracks returns the curated official Uma Musume tournament track catalog.
func DefaultUmaMusumeTracks() []TrackCatalogItem {
	return []TrackCatalogItem{
		{ID: "tokyo-1600-turf", TrackName: "Tokyo", DistanceMeters: 1600, DistanceType: "mile", Surface: "turf", Direction: "left", Label: "Tokyo 1600m · Turf Mile (Left)"},
		{ID: "tokyo-2000-turf", TrackName: "Tokyo", DistanceMeters: 2000, DistanceType: "medium", Surface: "turf", Direction: "left", Label: "Tokyo 2000m · Turf Medium (Left)"},
		{ID: "tokyo-2400-turf", TrackName: "Tokyo", DistanceMeters: 2400, DistanceType: "medium", Surface: "turf", Direction: "left", Label: "Tokyo 2400m · Turf Medium (Left)"},
		{ID: "nakayama-1200-turf", TrackName: "Nakayama", DistanceMeters: 1200, DistanceType: "sprint", Surface: "turf", Direction: "right", Label: "Nakayama 1200m · Turf Sprint (Right)"},
		{ID: "nakayama-2000-turf", TrackName: "Nakayama", DistanceMeters: 2000, DistanceType: "medium", Surface: "turf", Direction: "right", Label: "Nakayama 2000m · Turf Medium (Right)"},
		{ID: "nakayama-2500-turf", TrackName: "Nakayama", DistanceMeters: 2500, DistanceType: "long", Surface: "turf", Direction: "right", Label: "Nakayama 2500m · Turf Long (Right)"},
		{ID: "kyoto-1600-turf", TrackName: "Kyoto", DistanceMeters: 1600, DistanceType: "mile", Surface: "turf", Direction: "right", Label: "Kyoto 1600m · Turf Mile (Right)"},
		{ID: "kyoto-3000-turf", TrackName: "Kyoto", DistanceMeters: 3000, DistanceType: "long", Surface: "turf", Direction: "right", Label: "Kyoto 3000m · Turf Long (Right)"},
		{ID: "kyoto-3200-turf", TrackName: "Kyoto", DistanceMeters: 3200, DistanceType: "long", Surface: "turf", Direction: "right", Label: "Kyoto 3200m · Turf Long (Right)"},
		{ID: "hanshin-1600-turf", TrackName: "Hanshin", DistanceMeters: 1600, DistanceType: "mile", Surface: "turf", Direction: "right", Label: "Hanshin 1600m · Turf Mile (Right)"},
		{ID: "hanshin-2200-turf", TrackName: "Hanshin", DistanceMeters: 2200, DistanceType: "medium", Surface: "turf", Direction: "right", Label: "Hanshin 2200m · Turf Medium (Right)"},
		{ID: "chukyo-1200-turf", TrackName: "Chukyo", DistanceMeters: 1200, DistanceType: "sprint", Surface: "turf", Direction: "left", Label: "Chukyo 1200m · Turf Sprint (Left)"},
		{ID: "niigata-1000-turf", TrackName: "Niigata", DistanceMeters: 1000, DistanceType: "sprint", Surface: "turf", Direction: "straight", Label: "Niigata 1000m · Turf Straight"},
		{ID: "oi-2000-dirt", TrackName: "Oi", DistanceMeters: 2000, DistanceType: "medium", Surface: "dirt", Direction: "right", Label: "Oi 2000m · Dirt Medium (Right)"},
		{ID: "tokyo-1600-dirt", TrackName: "Tokyo", DistanceMeters: 1600, DistanceType: "mile", Surface: "dirt", Direction: "left", Label: "Tokyo 1600m · Dirt Mile (Left)"},
		{ID: "funabashi-1600-dirt", TrackName: "Funabashi", DistanceMeters: 1600, DistanceType: "mile", Surface: "dirt", Direction: "left", Label: "Funabashi 1600m · Dirt Mile (Left)"},
	}
}

func findTrackInPool(pool []TrackCatalogItem, idOrLabel string) *TrackCatalogItem {
	key := strings.ToLower(strings.TrimSpace(idOrLabel))
	for i := range pool {
		if strings.ToLower(pool[i].ID) == key || strings.ToLower(pool[i].Label) == key {
			return &pool[i]
		}
	}
	return nil
}

// StandardSeedOrder returns 1-based seed positions for a power-of-2 symmetric single-elimination bracket
// so Seed 1 & Seed 2 sit on opposite sides (Left vs Right) and top seeds receive BYEs first.
// Example for 8: [1, 8, 4, 5, 2, 7, 3, 6] -> Left: (1v8, 4v5), Right: (2v7, 3v6).
func StandardSeedOrder(bracketSize int) []int {
	if bracketSize <= 2 {
		return []int{1, 2}
	}
	prev := StandardSeedOrder(bracketSize / 2)
	out := make([]int, 0, bracketSize)
	for _, seed := range prev {
		out = append(out, seed, bracketSize+1-seed)
	}
	return out
}

func nullableJSONBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

func defaultStr(v, fallback string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback
	}
	return v
}
