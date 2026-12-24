package discordbot

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/razenry/uma-tournament-platform/internal/platform/config"
)

func TestBuildEmbedFormatsSeverityAndLinks(t *testing.T) {
	embed := BuildEmbed(Event{
		TournamentID: "t-1",
		Slug:         "owi-cup",
		Title:        "OWI Autumn Cup",
		EventType:    "announcement.created",
		Headline:     "Room #4821 Dibuka",
		Body:         "Peserta silakan masuk lobby dalam 10 menit.",
		Severity:     "urgent",
	}, "https://owi.example.com/")

	if embed.Color != 0xE11D48 {
		t.Fatalf("expected urgent crimson color, got %#x", embed.Color)
	}
	if !strings.Contains(embed.Title, "PENGUMUMAN PENTING") || !strings.Contains(embed.Title, "Room #4821 Dibuka") {
		t.Fatalf("unexpected embed title: %q", embed.Title)
	}
	if embed.URL != "https://owi.example.com/t/owi-cup" {
		t.Fatalf("unexpected embed URL: %q", embed.URL)
	}
}

func TestEnqueueNeverBlocksWhenDisabledOrFull(t *testing.T) {
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	svc := NewService(nil, config.DiscordConfig{BotEnabled: false}, log)

	// Must return immediately even without worker running.
	for i := 0; i < 400; i++ {
		svc.Enqueue(Event{TournamentID: "t-1", Headline: "test"})
	}
	st := svc.Status()
	if st["bot_enabled"] != false {
		t.Fatalf("expected bot_enabled=false, got %v", st["bot_enabled"])
	}
}

func TestBuildSlashCommandsIncludesAllFiveOWICommands(t *testing.T) {
	cmds := BuildSlashCommands()
	if len(cmds) != 5 {
		t.Fatalf("expected 5 OWI slash commands, got %d", len(cmds))
	}
	names := make(map[string]bool)
	for _, c := range cmds {
		names[c.CommandName()] = true
	}
	for _, want := range []string{"owi-tournaments", "owi-info", "owi-status", "owi-announcements", "owi-bind"} {
		if !names[want] {
			t.Fatalf("missing slash command %q", want)
		}
	}
}

func TestFormatHTMLForDiscord(t *testing.T) {
	raw := `<h3>Jadwal Semifinal</h3><p>Masuk <strong>Room #4821</strong> sebelum <em>19:30 WIB</em>.</p><ul><li>Bawa <code>3 Uma</code></li><li>Cek <a href="https://owi.example.com/rules">Aturan Resmi</a></li></ul>`
	got := FormatHTMLForDiscord(raw)
	for _, want := range []string{"### Jadwal Semifinal", "**Room #4821**", "*19:30 WIB*", "• Bawa `3 Uma`", "[Aturan Resmi](https://owi.example.com/rules)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected Discord markdown to contain %q, got:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<") || strings.Contains(got, ">") {
		t.Fatalf("unexpected raw HTML tag left in Discord output:\n%s", got)
	}
}
