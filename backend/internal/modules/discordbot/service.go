package discordbot

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/tournament"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
)

var (
	ErrForbidden     = errors.New("insufficient permissions for Discord bot operation")
	ErrNotFound      = errors.New("tournament not found")
	ErrBotDisabled   = errors.New("Discord bot is not enabled; set DISCORD_BOT_ENABLED=true and DISCORD_BOT_TOKEN in .env")
	ErrNoChannelBind = errors.New("no Discord announcement channel configured for this tournament (set Channel ID or DISCORD_DEFAULT_CHANNEL_ID)")
)

// Event is an immutable asynchronous announcement dispatched to Discord without blocking HTTP handlers.
type Event struct {
	TournamentID string
	Slug         string
	Title        string
	EventType    string
	Headline     string
	Body         string
	Severity     string // info | schedule | urgent | result | success
}

// DispatchLog records every bot announcement attempt in PostgreSQL.
type DispatchLog struct {
	ID           string    `json:"id"`
	TournamentID *string   `json:"tournament_id,omitempty"`
	EventType    string    `json:"event_type"`
	ChannelID    string    `json:"channel_id"`
	MessageID    string    `json:"message_id,omitempty"`
	Title        string    `json:"title"`
	Status       string    `json:"status"`
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Service runs the lightweight OWI Discord Announcer Bot using disgoorg/disgo.
// All announcement deliveries run asynchronously on a bounded channel so REST API latency is never impacted.
type Service struct {
	pool   *pgxpool.Pool
	cfg    config.DiscordConfig
	logger *slog.Logger

	queue  chan Event
	stopCh chan struct{}
	wg     sync.WaitGroup

	mu          sync.RWMutex
	client      *bot.Client
	online      bool
	botUsername string
}

// NewService creates a lightweight Discord announcer service.
func NewService(pool *pgxpool.Pool, cfg config.DiscordConfig, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		pool:   pool,
		cfg:    cfg,
		logger: logger,
		queue:  make(chan Event, 256),
		stopCh: make(chan struct{}),
	}
}

// Publish implements tournament.DiscordAnnouncer without ever blocking the HTTP caller.
func (s *Service) Publish(evt tournament.DiscordEvent) {
	s.Enqueue(Event{
		TournamentID: evt.TournamentID,
		Slug:         evt.Slug,
		Title:        evt.Title,
		EventType:    evt.EventType,
		Headline:     evt.Headline,
		Body:         evt.Body,
		Severity:     evt.Severity,
	})
}

// PublishAnnouncement implements notification.DiscordAnnouncer without ever blocking the HTTP caller.
func (s *Service) PublishAnnouncement(tournamentID, slug, title, body, severity string) {
	s.Enqueue(Event{
		TournamentID: tournamentID,
		Slug:         slug,
		Title:        title,
		EventType:    "announcement.created",
		Headline:     title,
		Body:         body,
		Severity:     severity,
	})
}

// Enqueue submits an Event to the async buffered queue. Never blocks even if queue is saturated.
func (s *Service) Enqueue(evt Event) {
	if !s.cfg.BotEnabled {
		return
	}
	select {
	case s.queue <- evt:
	default:
		s.logger.Warn("discord announcer queue full; dropping event to protect API latency",
			"event_type", evt.EventType,
			"tournament_id", evt.TournamentID,
		)
	}
}

// Start launches the async dispatcher worker and connects the lightweight Disgo gateway when enabled.
// It returns immediately and never prevents the API server from starting even if Discord is unreachable.
func (s *Service) Start(ctx context.Context) {
	if !s.cfg.BotEnabled || s.cfg.BotToken == "" {
		s.logger.Info("OWI Discord bot disabled (set DISCORD_BOT_ENABLED=true and DISCORD_BOT_TOKEN to activate)")
		return
	}

	s.wg.Add(1)
	go s.runWorker(ctx)

	s.wg.Add(1)
	go s.connectGateway(ctx)
}

// Close gracefully drains/stops the worker and closes the Disgo client.
func (s *Service) Close(ctx context.Context) {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	s.mu.Lock()
	cl := s.client
	s.online = false
	s.mu.Unlock()
	if cl != nil {
		cl.Close(ctx)
	}
	s.wg.Wait()
}

// Status returns public-safe operational status and dynamic community invite link for OWI UI.
func (s *Service) Status() map[string]any {
	return s.StatusWithContext(context.Background())
}

// StatusWithContext returns public-safe operational status plus dynamic Discord server invite link from DB/env.
func (s *Service) StatusWithContext(ctx context.Context) map[string]any {
	s.mu.RLock()
	online := s.online
	botUser := s.botUsername
	s.mu.RUnlock()

	inviteURL := strings.TrimSpace(s.cfg.ServerInviteURL)
	serverName := strings.TrimSpace(s.cfg.ServerName)
	if serverName == "" {
		serverName = "Discord Server"
	}

	if s.pool != nil {
		qCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		rows, err := s.pool.Query(
			qCtx,
			`SELECT key, value FROM platform_settings WHERE key IN ('discord_invite_url', 'discord_server_name')`,
		)
		if err == nil {
			for rows.Next() {
				var k, v string
				if rows.Scan(&k, &v) == nil {
					v = strings.TrimSpace(v)
					if k == "discord_invite_url" && v != "" {
						inviteURL = v
					}
					if k == "discord_server_name" && v != "" {
						serverName = v
					}
				}
			}
			rows.Close()
		}
	}

	return map[string]any{
		"bot_enabled":                s.cfg.BotEnabled,
		"bot_online":                 online,
		"bot_username":               botUser,
		"default_channel_configured": s.cfg.DefaultChannelID != "",
		"oauth_enabled":              s.cfg.OAuthEnabled,
		"server_invite_url":          inviteURL,
		"server_name":                serverName,
		"slash_commands":             []string{"/owi-tournaments", "/owi-info", "/owi-status", "/owi-announcements", "/owi-bind"},
	}
}

// UpdateServerInvite saves the dynamic community Discord server invite URL & label shown in the Top Bar.
func (s *Service) UpdateServerInvite(ctx context.Context, actor identity.Principal, inviteURL, serverName string) (map[string]string, error) {
	allowed := actor.HasPlatformAdmin()
	if !allowed {
		for _, r := range actor.Roles {
			if r.ScopeType == identity.ScopeOrganization &&
				(r.RoleCode == identity.RoleOrgOwner || r.RoleCode == identity.RoleOrgAdmin) {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		return nil, ErrForbidden
	}

	inviteURL = strings.TrimSpace(inviteURL)
	serverName = strings.TrimSpace(serverName)
	if serverName == "" {
		serverName = "Discord Server"
	}
	if len(serverName) > 40 {
		return nil, fmt.Errorf("server_name must be at most 40 characters")
	}
	if inviteURL != "" &&
		!strings.HasPrefix(inviteURL, "https://discord.gg/") &&
		!strings.HasPrefix(inviteURL, "https://discord.com/invite/") &&
		!strings.HasPrefix(inviteURL, "https://discordapp.com/invite/") {
		return nil, fmt.Errorf("invite URL must start with https://discord.gg/ or https://discord.com/invite/")
	}

	if s.pool == nil {
		return nil, fmt.Errorf("database unavailable")
	}
	for k, v := range map[string]string{
		"discord_invite_url":  inviteURL,
		"discord_server_name": serverName,
	} {
		if _, err := s.pool.Exec(
			ctx,
			`INSERT INTO platform_settings (key, value, updated_by, updated_at)
			 VALUES ($1, $2, $3, NOW())
			 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = NOW()`,
			k, v, actor.User.ID,
		); err != nil {
			return nil, fmt.Errorf("save platform setting %s: %w", k, err)
		}
	}
	return map[string]string{
		"server_invite_url": inviteURL,
		"server_name":       serverName,
	}, nil
}

func (s *Service) connectGateway(ctx context.Context) {
	defer s.wg.Done()

	cl, err := disgo.New(
		s.cfg.BotToken,
		bot.WithLogger(s.logger),
		// Minimal intents: ONLY IntentGuilds (zero heavy Member/Presence/MessageContent cache overhead).
		bot.WithGatewayConfigOpts(gateway.WithIntents(gateway.IntentGuilds)),
		bot.WithEventListenerFunc(s.onReady),
		bot.WithEventListenerFunc(s.onApplicationCommand),
	)
	if err != nil {
		s.logger.Error("failed to initialize OWI disgo client", "error", err.Error())
		return
	}

	s.mu.Lock()
	s.client = cl
	s.mu.Unlock()

	openCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := cl.OpenGateway(openCtx); err != nil {
		s.logger.Error("failed to open OWI Discord gateway (API continues unaffected)", "error", err.Error())
		return
	}

	s.syncSlashCommands(ctx, cl)
	s.logger.Info("OWI lightweight Discord announcer bot connected")

	select {
	case <-ctx.Done():
	case <-s.stopCh:
	}
}

func (s *Service) onReady(e *events.Ready) {
	s.mu.Lock()
	s.online = true
	s.botUsername = e.User.Username
	s.mu.Unlock()
	s.logger.Info("OWI Discord bot ready", "bot_user", e.User.Username, "bot_id", e.User.ID.String())
}

// BuildSlashCommands returns the lightweight slash command definitions registered by OWI.
func BuildSlashCommands() []discord.ApplicationCommandCreate {
	manageChannels := discord.PermissionManageChannels
	return []discord.ApplicationCommandCreate{
		discord.SlashCommandCreate{
			Name:        "owi-tournaments",
			Description: "Lihat daftar turnamen OWI yang sedang aktif atau buka pendaftaran",
		},
		discord.SlashCommandCreate{
			Name:        "owi-info",
			Description: "Lihat detail jadwal, biaya, prize pool, dan link pendaftaran turnamen",
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "slug",
					Description: "Slug turnamen OWI (contoh: autumn-cup-2026)",
					Required:    true,
				},
			},
		},
		discord.SlashCommandCreate{
			Name:        "owi-status",
			Description: "Cek status pendaftaran & pembayaran kamu (berdasarkan akun Discord atau ID Uma)",
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "id_uma",
					Description: "Opsional: masukkan ID Uma untuk cek status peserta tertentu",
					Required:    false,
				},
			},
		},
		discord.SlashCommandCreate{
			Name:        "owi-announcements",
			Description: "Lihat 5 pengumuman resmi terbaru dari suatu turnamen OWI",
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "slug",
					Description: "Slug turnamen OWI",
					Required:    true,
				},
			},
		},
		discord.SlashCommandCreate{
			Name:                     "owi-bind",
			Description:              "[Panitia] Ikat channel Discord ini sebagai channel pengumuman resmi turnamen OWI",
			DefaultMemberPermissions: omit.NewPtr(manageChannels),
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        "slug",
					Description: "Slug turnamen OWI yang akan dihubungkan ke channel ini",
					Required:    true,
				},
			},
		},
	}
}

func (s *Service) syncSlashCommands(ctx context.Context, cl *bot.Client) {
	cmds := BuildSlashCommands()
	syncCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if s.cfg.GuildID != "" {
		if gid, err := snowflake.Parse(s.cfg.GuildID); err == nil {
			if _, err := cl.Rest.SetGuildCommands(cl.ApplicationID, gid, cmds, rest.WithCtx(syncCtx)); err != nil {
				s.logger.Warn("sync guild slash commands failed", "error", err.Error())
				return
			}
			s.logger.Info("synced OWI guild slash commands", "guild_id", s.cfg.GuildID, "count", len(cmds))
			return
		}
	}
	if _, err := cl.Rest.SetGlobalCommands(cl.ApplicationID, cmds, rest.WithCtx(syncCtx)); err != nil {
		s.logger.Warn("sync global slash commands failed", "error", err.Error())
		return
	}
	s.logger.Info("synced OWI global slash commands", "count", len(cmds))
}

func (s *Service) runWorker(ctx context.Context) {
	defer s.wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stopCh:
			return
		case evt := <-s.queue:
			dCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			_, _ = s.dispatchEvent(dCtx, evt, false)
			cancel()
		}
	}
}

// BuildEmbed constructs a rich Discord announcement embed with severity colors and direct OWI links.
func BuildEmbed(evt Event, publicBaseURL string) discord.Embed {
	color := 0x06B6D4 // cyan (info)
	badge := "INFO RESMI"
	switch strings.ToLower(evt.Severity) {
	case "urgent":
		color = 0xE11D48 // rose/red
		badge = "PENGUMUMAN PENTING"
	case "schedule":
		color = 0x0284C7 // sky blue
		badge = "JADWAL TURNAMEN"
	case "success":
		color = 0x10B981 // emerald
		badge = "PENDAFTARAN & STATUS"
	case "result":
		color = 0xF59E0B // amber/gold
		badge = "UPDATE KOMPETISI"
	}

	now := time.Now().UTC()
	link := strings.TrimRight(publicBaseURL, "/")
	if evt.Slug != "" {
		link = link + "/t/" + evt.Slug
	}

	headline := strings.TrimSpace(evt.Headline)
	if headline == "" {
		headline = evt.Title
	}
	desc := FormatHTMLForDiscord(evt.Body)
	if len(desc) > 3500 {
		desc = desc[:3500] + "..."
	}

	embed := discord.Embed{
		Title:       fmt.Sprintf("[%s] %s", badge, headline),
		Description: desc,
		URL:         link,
		Color:       color,
		Timestamp:   &now,
		Footer: &discord.EmbedFooter{
			Text: "OWI — Uma Tournament Platform · Official Announcer Bot",
		},
	}
	if evt.Title != "" && evt.Title != headline {
		embed.Fields = append(embed.Fields, discord.EmbedField{
			Name:   "Turnamen",
			Value:  evt.Title,
			Inline: ptrBool(true),
		})
	}
	if evt.Slug != "" {
		embed.Fields = append(embed.Fields, discord.EmbedField{
			Name:   "Link Resmi OWI",
			Value:  fmt.Sprintf("[Buka Halaman Turnamen](%s)", link),
			Inline: ptrBool(true),
		})
	}
	return embed
}

func (s *Service) dispatchEvent(ctx context.Context, evt Event, force bool) (string, error) {
	if s.pool == nil {
		return "", ErrBotDisabled
	}

	var channelID, roleID, tournTitle, slug string
	var announceEnabled bool
	err := s.pool.QueryRow(
		ctx,
		`SELECT title, slug, discord_channel_id, discord_role_id, discord_announce_enabled
		   FROM tournaments WHERE id = $1`,
		evt.TournamentID,
	).Scan(&tournTitle, &slug, &channelID, &roleID, &announceEnabled)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}

	if evt.Title == "" {
		evt.Title = tournTitle
	}
	if evt.Slug == "" {
		evt.Slug = slug
	}

	targetChannel := strings.TrimSpace(channelID)
	if targetChannel == "" {
		targetChannel = strings.TrimSpace(s.cfg.DefaultChannelID)
	}
	if targetChannel == "" {
		s.recordLog(ctx, evt.TournamentID, evt.EventType, "", "", evt.Headline, "skipped", "no channel configured")
		return "", ErrNoChannelBind
	}
	if !force && !announceEnabled && channelID != "" {
		s.recordLog(ctx, evt.TournamentID, evt.EventType, targetChannel, "", evt.Headline, "skipped", "tournament discord_announce_enabled is false")
		return "", nil
	}
	if !force && !announceEnabled && s.cfg.DefaultChannelID == "" {
		return "", nil
	}

	s.mu.RLock()
	cl := s.client
	s.mu.RUnlock()
	if cl == nil {
		s.recordLog(ctx, evt.TournamentID, evt.EventType, targetChannel, "", evt.Headline, "failed", "discord client not connected")
		return "", ErrBotDisabled
	}

	chSnowflake, parseErr := snowflake.Parse(targetChannel)
	if parseErr != nil {
		s.recordLog(ctx, evt.TournamentID, evt.EventType, targetChannel, "", evt.Headline, "failed", "invalid channel snowflake ID")
		return "", fmt.Errorf("invalid Discord channel ID %q: %w", targetChannel, parseErr)
	}

	embed := BuildEmbed(evt, s.cfg.PublicBaseURL)
	content := ""
	if strings.TrimSpace(roleID) != "" && (evt.Severity == "urgent" || evt.EventType == "announcement.created" || evt.EventType == "tournament.status_changed") {
		content = fmt.Sprintf("<@&%s>", strings.TrimSpace(roleID))
	}

	msgCreate := discord.MessageCreate{
		Content: content,
		Embeds:  []discord.Embed{embed},
	}

	msg, sendErr := cl.Rest.CreateMessage(chSnowflake, msgCreate)
	if sendErr != nil {
		s.logger.Warn("discord announcement delivery failed",
			"channel_id", targetChannel,
			"event_type", evt.EventType,
			"error", sendErr.Error(),
		)
		s.recordLog(ctx, evt.TournamentID, evt.EventType, targetChannel, "", evt.Headline, "failed", sendErr.Error())
		return "", sendErr
	}

	msgID := msg.ID.String()
	s.recordLog(ctx, evt.TournamentID, evt.EventType, targetChannel, msgID, evt.Headline, "sent", "")
	return msgID, nil
}

// SendTestAnnouncement sends an immediate test embed to the tournament's configured Discord channel.
func (s *Service) SendTestAnnouncement(ctx context.Context, actor identity.Principal, orgID, tournamentID string) (string, error) {
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return "", ErrForbidden
	}
	if !s.cfg.BotEnabled {
		return "", ErrBotDisabled
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tournaments WHERE id = $1 AND organization_id = $2)`, tournamentID, orgID).Scan(&exists); err != nil || !exists {
		return "", ErrNotFound
	}
	return s.dispatchEvent(ctx, Event{
		TournamentID: tournamentID,
		EventType:    "bot.test",
		Headline:     "Test Koneksi OWI Discord Announcer Bot",
		Body:         "Halo Panitia & Peserta! Channel ini telah terhubung dengan **OWI — Uma Tournament Platform**. Seluruh pengumuman resmi dan update turnamen akan dikirim otomatis ke sini.",
		Severity:     "success",
	}, true)
}

// ListDispatchLogs returns the latest 25 bot dispatch audit entries for a tournament.
func (s *Service) ListDispatchLogs(ctx context.Context, actor identity.Principal, orgID, tournamentID string) ([]DispatchLog, error) {
	if !actor.CanInTournament(orgID, tournamentID, identity.PermTournamentOps) &&
		!actor.CanInTournament(orgID, tournamentID, identity.PermTournamentConfig) {
		return nil, ErrForbidden
	}
	rows, err := s.pool.Query(
		ctx,
		`SELECT l.id::text, l.tournament_id::text, l.event_type, l.channel_id, l.message_id,
		        l.title, l.status, l.error_message, l.created_at
		   FROM discord_dispatch_logs l
		   JOIN tournaments t ON t.id = l.tournament_id
		  WHERE l.tournament_id = $1 AND t.organization_id = $2
		  ORDER BY l.created_at DESC
		  LIMIT 25`,
		tournamentID, orgID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]DispatchLog, 0)
	for rows.Next() {
		var item DispatchLog
		if err := rows.Scan(
			&item.ID, &item.TournamentID, &item.EventType, &item.ChannelID,
			&item.MessageID, &item.Title, &item.Status, &item.ErrorMessage, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		logs = append(logs, item)
	}
	return logs, rows.Err()
}

func (s *Service) recordLog(ctx context.Context, tournID, eventType, channelID, msgID, title, status, errMsg string) {
	if s.pool == nil {
		return
	}
	var tid any
	if tournID != "" {
		tid = tournID
	}
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	_, _ = s.pool.Exec(
		ctx,
		`INSERT INTO discord_dispatch_logs (tournament_id, event_type, channel_id, message_id, title, status, error_message)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		tid, eventType, channelID, msgID, title, status, errMsg,
	)
}

func (s *Service) onApplicationCommand(e *events.ApplicationCommandInteractionCreate) {
	data, ok := e.Data.(discord.SlashCommandInteractionData)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	switch data.CommandName() {
	case "owi-tournaments":
		s.cmdListTournaments(ctx, e)
	case "owi-info":
		s.cmdTournamentInfo(ctx, e, strings.TrimSpace(data.String("slug")))
	case "owi-status":
		umaID, _ := data.OptString("id_uma")
		s.cmdPlayerStatus(ctx, e, strings.TrimSpace(umaID))
	case "owi-announcements":
		s.cmdAnnouncements(ctx, e, strings.TrimSpace(data.String("slug")))
	case "owi-bind":
		s.cmdBindChannel(ctx, e, strings.TrimSpace(data.String("slug")))
	}
}

func (s *Service) cmdListTournaments(ctx context.Context, e *events.ApplicationCommandInteractionCreate) {
	rows, err := s.pool.Query(
		ctx,
		`SELECT slug, title, status, registration_type, entry_fee_amount, entry_fee_currency, max_participants,
		        (SELECT COUNT(*) FROM participants p WHERE p.tournament_id = t.id AND p.status NOT IN ('disqualified','withdrawn'))
		   FROM tournaments t
		  WHERE status NOT IN ('draft', 'configured', 'archived')
		  ORDER BY created_at DESC
		  LIMIT 8`,
	)
	if err != nil {
		_ = e.CreateMessage(discord.MessageCreate{Content: "Gagal mengambil daftar turnamen OWI.", Flags: discord.MessageFlagEphemeral})
		return
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var slug, title, status, regType, curr string
		var fee int64
		var maxP, conf int
		if err := rows.Scan(&slug, &title, &status, &regType, &fee, &curr, &maxP, &conf); err != nil {
			continue
		}
		price := "Gratis"
		if regType == "paid" {
			price = fmt.Sprintf("%s %d", curr, fee)
		}
		lines = append(lines, fmt.Sprintf("• **%s** (`%s`) — `%s` | %s | Slot: %d/%d | [Daftar](%s/t/%s)",
			title, slug, status, price, conf, maxP, s.cfg.PublicBaseURL, slug))
	}
	body := "Belum ada turnamen aktif saat ini."
	if len(lines) > 0 {
		body = strings.Join(lines, "\n")
	}
	_ = e.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title:       "Daftar Turnamen Resmi OWI",
			Description: body,
			Color:       0x10B981,
			Footer:      &discord.EmbedFooter{Text: "Gunakan /owi-info slug:<slug> untuk detail lengkap"},
		}},
	})
}

func (s *Service) cmdTournamentInfo(ctx context.Context, e *events.ApplicationCommandInteractionCreate, slug string) {
	var title, desc, status, compMode, regType, curr, prize, rules string
	var fee int64
	var maxP, conf int
	var startsAt *time.Time
	err := s.pool.QueryRow(
		ctx,
		`SELECT t.title, t.description, t.status, t.competition_mode, t.registration_type,
		        t.entry_fee_amount, t.entry_fee_currency, t.max_participants,
		        (SELECT COUNT(*) FROM participants p WHERE p.tournament_id = t.id AND p.status NOT IN ('disqualified','withdrawn')),
		        t.starts_at, t.prize_pool, t.rules_summary
		   FROM tournaments t
		  WHERE LOWER(t.slug) = LOWER($1) AND t.status NOT IN ('draft', 'configured', 'archived')`,
		slug,
	).Scan(&title, &desc, &status, &compMode, &regType, &fee, &curr, &maxP, &conf, &startsAt, &prize, &rules)
	if err != nil {
		_ = e.CreateMessage(discord.MessageCreate{Content: fmt.Sprintf("Turnamen dengan slug `%s` tidak ditemukan.", slug), Flags: discord.MessageFlagEphemeral})
		return
	}

	price := "Gratis"
	if regType == "paid" {
		price = fmt.Sprintf("%s %d (Midtrans / Manual)", curr, fee)
	}
	startStr := "Menunggu jadwal resmi"
	if startsAt != nil {
		startStr = fmt.Sprintf("<t:%d:F>", startsAt.Unix())
	}
	if prize == "" {
		prize = "—"
	}
	link := fmt.Sprintf("%s/t/%s", s.cfg.PublicBaseURL, strings.ToLower(slug))
	fields := []discord.EmbedField{
		{Name: "Status", Value: "`" + status + "`", Inline: ptrBool(true)},
		{Name: "Mode", Value: compMode, Inline: ptrBool(true)},
		{Name: "Biaya Daftar", Value: price, Inline: ptrBool(true)},
		{Name: "Slot Peserta", Value: fmt.Sprintf("%d / %d", conf, maxP), Inline: ptrBool(true)},
		{Name: "Prize Pool", Value: prize, Inline: ptrBool(true)},
		{Name: "Jadwal Mulai", Value: startStr, Inline: ptrBool(true)},
		{Name: "Link Pendaftaran", Value: fmt.Sprintf("[Daftar / Lihat Detail di OWI](%s)", link)},
	}
	if rules != "" {
		if len(rules) > 300 {
			rules = rules[:300] + "..."
		}
		fields = append(fields, discord.EmbedField{Name: "Ringkasan Aturan", Value: rules})
	}
	_ = e.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title:       title,
			Description: desc,
			URL:         link,
			Color:       0x06B6D4,
			Fields:      fields,
		}},
	})
}

func (s *Service) cmdPlayerStatus(ctx context.Context, e *events.ApplicationCommandInteractionCreate, umaID string) {
	callerDiscordID := e.User().ID.String()
	rows, err := s.pool.Query(
		ctx,
		`SELECT t.title, t.slug, reg.entry_display_name, COALESCE(NULLIF(reg.uma_id,''), u.uma_id, ''),
		        reg.status, COALESCE(pay.status, 'free'), COALESCE(part.status, 'belum dikonfirmasi')
		   FROM registrations reg
		   JOIN tournaments t ON t.id = reg.tournament_id
		   JOIN users u ON u.id = reg.user_id
		   LEFT JOIN payments pay ON pay.registration_id = reg.id
		   LEFT JOIN participants part ON part.registration_id = reg.id
		  WHERE ($1 <> '' AND (reg.uma_id = $1 OR u.uma_id = $1))
		     OR ($1 = '' AND (reg.discord_id = $2 OR u.discord_id = $2))
		  ORDER BY reg.created_at DESC
		  LIMIT 6`,
		umaID, callerDiscordID,
	)
	if err != nil {
		_ = e.CreateMessage(discord.MessageCreate{Content: "Gagal memeriksa status peserta.", Flags: discord.MessageFlagEphemeral})
		return
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var tTitle, slug, name, uma, regSt, paySt, partSt string
		if err := rows.Scan(&tTitle, &slug, &name, &uma, &regSt, &paySt, &partSt); err != nil {
			continue
		}
		lines = append(lines, fmt.Sprintf("• **%s** — %s (ID Uma: `%s`)\n  Registrasi: `%s` | Pembayaran: `%s` | Peserta: `%s`",
			tTitle, name, nonEmptyOr(uma, "-"), regSt, paySt, partSt))
	}
	if len(lines) == 0 {
		msg := "Belum ada data pendaftaran ditemukan. Pastikan kamu sudah menghubungkan akun Discord di OWI Player Portal atau isi parameter `id_uma`."
		_ = e.CreateMessage(discord.MessageCreate{Content: msg, Flags: discord.MessageFlagEphemeral})
		return
	}
	_ = e.CreateMessage(discord.MessageCreate{
		Flags: discord.MessageFlagEphemeral,
		Embeds: []discord.Embed{{
			Title:       "Status Pendaftaran OWI",
			Description: strings.Join(lines, "\n\n"),
			Color:       0x10B981,
		}},
	})
}

func (s *Service) cmdAnnouncements(ctx context.Context, e *events.ApplicationCommandInteractionCreate, slug string) {
	rows, err := s.pool.Query(
		ctx,
		`SELECT a.title, a.body, a.severity, a.created_at
		   FROM tournament_announcements a
		   JOIN tournaments t ON t.id = a.tournament_id
		  WHERE LOWER(t.slug) = LOWER($1) AND t.status NOT IN ('draft', 'configured', 'archived')
		  ORDER BY a.is_pinned DESC, a.created_at DESC
		  LIMIT 5`,
		slug,
	)
	if err != nil {
		_ = e.CreateMessage(discord.MessageCreate{Content: "Gagal memuat pengumuman.", Flags: discord.MessageFlagEphemeral})
		return
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var title, body, sev string
		var createdAt time.Time
		if err := rows.Scan(&title, &body, &sev, &createdAt); err != nil {
			continue
		}
		plainBody := FormatHTMLForDiscord(body)
		if len(plainBody) > 220 {
			plainBody = plainBody[:220] + "..."
		}
		lines = append(lines, fmt.Sprintf("**[%s] %s** (<t:%d:R>)\n%s", strings.ToUpper(sev), title, createdAt.Unix(), plainBody))
	}
	if len(lines) == 0 {
		_ = e.CreateMessage(discord.MessageCreate{Content: fmt.Sprintf("Belum ada pengumuman resmi untuk `%s`.", slug), Flags: discord.MessageFlagEphemeral})
		return
	}
	_ = e.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title:       "Pengumuman Resmi — " + slug,
			Description: strings.Join(lines, "\n\n"),
			Color:       0x0284C7,
		}},
	})
}

func (s *Service) cmdBindChannel(ctx context.Context, e *events.ApplicationCommandInteractionCreate, slug string) {
	chID := e.Channel().ID().String()
	guildID := ""
	if gid := e.GuildID(); gid != nil {
		guildID = gid.String()
	}
	var tournTitle string
	err := s.pool.QueryRow(
		ctx,
		`UPDATE tournaments
		    SET discord_guild_id = $2, discord_channel_id = $3, discord_announce_enabled = TRUE, updated_at = NOW()
		  WHERE LOWER(slug) = LOWER($1)
		 RETURNING title`,
		slug, guildID, chID,
	).Scan(&tournTitle)
	if err != nil {
		_ = e.CreateMessage(discord.MessageCreate{
			Content: fmt.Sprintf("Turnamen dengan slug `%s` tidak ditemukan di OWI.", slug),
			Flags:   discord.MessageFlagEphemeral,
		})
		return
	}
	_ = e.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title:       "Channel Pengumuman OWI Terhubung!",
			Description: fmt.Sprintf("Channel <#%s> kini aktif sebagai channel pengumuman resmi untuk **%s** (`%s`).\nSetiap pengumuman & update jadwal dari OWI Staff Console akan dikirim otomatis ke sini.", chID, tournTitle, slug),
			Color:       0x10B981,
		}},
	})
}

func ptrBool(v bool) *bool { return &v }

func nonEmptyOr(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}

// ValidateSnowflake validates a Discord numeric ID string.
func ValidateSnowflake(id string) bool {
	if strings.TrimSpace(id) == "" {
		return true
	}
	_, err := strconv.ParseUint(strings.TrimSpace(id), 10, 64)
	return err == nil
}

var (
	reAnchor     = regexp.MustCompile(`(?is)<a\s+[^>]*href=["'](https?://[^"']+)["'][^>]*>(.*?)</a>`)
	reHeading    = regexp.MustCompile(`(?is)<h[1-3][^>]*>(.*?)</h[1-3]>`)
	reStrong     = regexp.MustCompile(`(?is)<(?:strong|b)[^>]*>(.*?)</(?:strong|b)>`)
	reEm         = regexp.MustCompile(`(?is)<(?:em|i)[^>]*>(.*?)</(?:em|i)>`)
	reUnderline  = regexp.MustCompile(`(?is)<u[^>]*>(.*?)</u>`)
	reStrike     = regexp.MustCompile(`(?is)<(?:s|del|strike)[^>]*>(.*?)</(?:s|del|strike)>`)
	reCode       = regexp.MustCompile(`(?is)<code[^>]*>(.*?)</code>`)
	reBlockquote = regexp.MustCompile(`(?is)<blockquote[^>]*>(.*?)</blockquote>`)
	reListItem   = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	reBreak      = regexp.MustCompile(`(?is)<br\s*/?>`)
	reHR         = regexp.MustCompile(`(?is)<hr\s*/?>`)
	reBlockEnd   = regexp.MustCompile(`(?is)</(?:p|div|ul|ol)>`)
	reAnyTag     = regexp.MustCompile(`(?is)<[^>]+>`)
	reMultiNL    = regexp.MustCompile(`\n{3,}`)
)

// FormatHTMLForDiscord converts sanitized WYSIWYG announcement HTML into crisp native Discord Markdown.
// Plain text and existing Markdown strings pass through cleanly untouched.
func FormatHTMLForDiscord(input string) string {
	s := strings.TrimSpace(input)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "<") {
		return s
	}

	s = reHR.ReplaceAllString(s, "\n──────────\n")
	s = reBreak.ReplaceAllString(s, "\n")
	s = reAnchor.ReplaceAllString(s, "[$2]($1)")
	s = reHeading.ReplaceAllString(s, "\n### $1\n")
	s = reStrong.ReplaceAllString(s, "**$1**")
	s = reEm.ReplaceAllString(s, "*$1*")
	s = reUnderline.ReplaceAllString(s, "__$1__")
	s = reStrike.ReplaceAllString(s, "~~$1~~")
	s = reCode.ReplaceAllString(s, "`$1`")
	s = reBlockquote.ReplaceAllStringFunc(s, func(m string) string {
		inner := reBlockquote.FindStringSubmatch(m)
		if len(inner) < 2 {
			return ""
		}
		lines := strings.Split(strings.TrimSpace(inner[1]), "\n")
		for i, l := range lines {
			lines[i] = "> " + strings.TrimSpace(l)
		}
		return "\n" + strings.Join(lines, "\n") + "\n"
	})
	s = reListItem.ReplaceAllString(s, "• $1\n")
	s = reBlockEnd.ReplaceAllString(s, "\n")
	s = reAnyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = reMultiNL.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}
