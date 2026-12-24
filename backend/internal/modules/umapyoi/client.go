package umapyoi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultEndpoint = "https://umapyoi.net/api/v1/character/list"

// Character represents an official Umamusume character record from Umapyoi.
type Character struct {
	ID            int    `json:"id"`
	GameID        int    `json:"game_id"`
	NameEN        string `json:"name_en"`
	NameJP        string `json:"name_jp"`
	PreferredURL  string `json:"preferred_url"`
	ThumbImg      string `json:"thumb_img"`
	ColorMain     string `json:"color_main"`
	ColorSub      string `json:"color_sub"`
	CategoryLabel string `json:"category_label_en"`
}

// Client caches the Umapyoi Umamusume character list in memory with graceful fallback.
type Client struct {
	endpoint   string
	httpClient *http.Client
	ttl        time.Duration

	mu        sync.RWMutex
	cached    []Character
	fetchedAt time.Time
	source    string
}

// NewClient creates a Umapyoi catalog client with a 6-hour in-memory cache.
func NewClient(endpoint string) *Client {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = defaultEndpoint
	}
	return &Client{
		endpoint: endpoint,
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
		},
		ttl: 6 * time.Hour,
	}
}

// ListCharacters returns cached Umamusume characters filtered by optional search query.
func (c *Client) ListCharacters(ctx context.Context, query string) ([]Character, string) {
	all, src := c.loadAll(ctx)
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out := make([]Character, len(all))
		copy(out, all)
		return out, src
	}

	filtered := make([]Character, 0, 24)
	for _, ch := range all {
		if strings.Contains(strings.ToLower(ch.NameEN), q) ||
			strings.Contains(strings.ToLower(ch.NameJP), q) ||
			strings.Contains(strings.ToLower(ch.PreferredURL), q) ||
			strconv.Itoa(ch.GameID) == q ||
			strconv.Itoa(ch.ID) == q {
			filtered = append(filtered, ch)
		}
	}
	return filtered, src
}

// FindByID resolves a single character from the cached catalog by Umapyoi ID or Game ID.
func (c *Client) FindByID(ctx context.Context, id int) (Character, bool) {
	if id <= 0 {
		return Character{}, false
	}
	all, _ := c.loadAll(ctx)
	for _, ch := range all {
		if ch.ID == id || ch.GameID == id {
			return ch, true
		}
	}
	return Character{}, false
}

func (c *Client) loadAll(ctx context.Context) ([]Character, string) {
	c.mu.RLock()
	if len(c.cached) > 0 && time.Since(c.fetchedAt) < c.ttl {
		out := c.cached
		src := c.source
		c.mu.RUnlock()
		return out, src
	}
	stale := c.cached
	c.mu.RUnlock()

	fresh, err := c.fetchRemote(ctx)
	if err == nil && len(fresh) > 0 {
		c.mu.Lock()
		c.cached = fresh
		c.fetchedAt = time.Now().UTC()
		c.source = "umapyoi.net"
		c.mu.Unlock()
		return fresh, "umapyoi.net"
	}

	if len(stale) > 0 {
		return stale, "umapyoi.net (cached)"
	}

	// Offline / rate-limited graceful fallback so draft flows remain operational in air-gapped environments.
	return fallbackCharacters, "fallback"
}

func (c *Client) fetchRemote(ctx context.Context) ([]Character, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "uma-tournament-platform/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("umapyoi upstream returned HTTP %d", resp.StatusCode)
	}

	var raw []Character
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	umas := make([]Character, 0, len(raw))
	for _, ch := range raw {
		if strings.TrimSpace(ch.NameEN) == "" {
			continue
		}
		// Keep playable/racer Umamusume characters (exclude NPC/related parties when label is present).
		if ch.CategoryLabel != "" && !strings.EqualFold(ch.CategoryLabel, "Umamusume") {
			continue
		}
		if ch.ColorMain == "" {
			ch.ColorMain = "#10b981"
		}
		if ch.ColorSub == "" {
			ch.ColorSub = "#06b6d4"
		}
		umas = append(umas, ch)
	}

	sort.Slice(umas, func(i, j int) bool {
		return strings.ToLower(umas[i].NameEN) < strings.ToLower(umas[j].NameEN)
	})
	return umas, nil
}

// Curated fallback set used ONLY if umapyoi.net cannot be reached (e.g. offline test environments).
var fallbackCharacters = []Character{
	{ID: 5001, GameID: 1001, NameEN: "Special Week", NameJP: "スペシャルウィーク", PreferredURL: "special-week", ColorMain: "#E869A5", ColorSub: "#963FA8", CategoryLabel: "Umamusume"},
	{ID: 5002, GameID: 1002, NameEN: "Silence Suzuka", NameJP: "サイレンススズカ", PreferredURL: "silence-suzuka", ColorMain: "#37B46E", ColorSub: "#F5C642", CategoryLabel: "Umamusume"},
	{ID: 5003, GameID: 1003, NameEN: "Tokai Teio", NameJP: "トウカイテイオー", PreferredURL: "tokai-teio", ColorMain: "#346AC5", ColorSub: "#F06097", CategoryLabel: "Umamusume"},
	{ID: 5004, GameID: 1004, NameEN: "Maruzensky", NameJP: "マルゼンスキー", PreferredURL: "maruzensky", ColorMain: "#E64646", ColorSub: "#F7B538", CategoryLabel: "Umamusume"},
	{ID: 5005, GameID: 1005, NameEN: "Fuji Kiseki", NameJP: "フジキセキ", PreferredURL: "fuji-kiseki", ColorMain: "#2D3748", ColorSub: "#A0AEC0", CategoryLabel: "Umamusume"},
	{ID: 5006, GameID: 1006, NameEN: "Oguri Cap", NameJP: "オグリキャップ", PreferredURL: "oguri-cap", ColorMain: "#4C73C9", ColorSub: "#CBD5E1", CategoryLabel: "Umamusume"},
	{ID: 5007, GameID: 1007, NameEN: "Gold Ship", NameJP: "ゴールドシップ", PreferredURL: "gold-ship", ColorMain: "#D9383A", ColorSub: "#EAB308", CategoryLabel: "Umamusume"},
	{ID: 5008, GameID: 1008, NameEN: "Vodka", NameJP: "ウオッカ", PreferredURL: "vodka", ColorMain: "#EAB308", ColorSub: "#1E293B", CategoryLabel: "Umamusume"},
	{ID: 5009, GameID: 1009, NameEN: "Daiwa Scarlet", NameJP: "ダイワスカーレット", PreferredURL: "daiwa-scarlet", ColorMain: "#E11D48", ColorSub: "#3B82F6", CategoryLabel: "Umamusume"},
	{ID: 5010, GameID: 1010, NameEN: "Taiki Shuttle", NameJP: "タイキシャトル", PreferredURL: "taiki-shuttle", ColorMain: "#16A34A", ColorSub: "#F97316", CategoryLabel: "Umamusume"},
	{ID: 5011, GameID: 1013, NameEN: "Mejiro McQueen", NameJP: "メジロマックイーン", PreferredURL: "mejiro-mcqueen", ColorMain: "#6366F1", ColorSub: "#A78BFA", CategoryLabel: "Umamusume"},
	{ID: 5012, GameID: 1017, NameEN: "Symboli Rudolf", NameJP: "シンボリルドルフ", PreferredURL: "symboli-rudolf", ColorMain: "#15803D", ColorSub: "#DC2626", CategoryLabel: "Umamusume"},
	{ID: 5013, GameID: 1030, NameEN: "Rice Shower", NameJP: "ライスシャワー", PreferredURL: "rice-shower", ColorMain: "#3B4B8C", ColorSub: "#94A3B8", CategoryLabel: "Umamusume"},
	{ID: 5014, GameID: 1068, NameEN: "Kitasan Black", NameJP: "キタサンブラック", PreferredURL: "kitasan-black", ColorMain: "#DC2626", ColorSub: "#F59E0B", CategoryLabel: "Umamusume"},
	{ID: 5015, GameID: 1067, NameEN: "Satono Diamond", NameJP: "サトノダイヤモンド", PreferredURL: "satono-diamond", ColorMain: "#10B981", ColorSub: "#FBBF24", CategoryLabel: "Umamusume"},
	{ID: 5016, GameID: 1052, NameEN: "Haru Urara", NameJP: "ハルウララ", PreferredURL: "haru-urara", ColorMain: "#F472B6", ColorSub: "#FDE047", CategoryLabel: "Umamusume"},
}
