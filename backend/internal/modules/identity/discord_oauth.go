package identity

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/security"
)

const discordOAuthStateCookie = "owi_discord_oauth_state"

var discordEndpoint = oauth2.Endpoint{
	AuthURL:  "https://discord.com/oauth2/authorize",
	TokenURL: "https://discord.com/api/oauth2/token",
}

var discordNonAlnum = regexp.MustCompile(`[^a-z0-9_]+`)

type discordUserProfile struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Email      string `json:"email"`
	Avatar     string `json:"avatar"`
}

// DiscordOAuthHandler mounts Discord OAuth2 sign-in & account-linking routes using golang.org/x/oauth2.
type DiscordOAuthHandler struct {
	service        *Service
	cfg            config.DiscordConfig
	oauthCfg       *oauth2.Config
	secureCookie   bool
	cookieSameSite http.SameSite
	cookieDomain   string
}

// NewDiscordOAuthHandler builds a DiscordOAuthHandler. Safe to construct even when OAuth is disabled.
func NewDiscordOAuthHandler(service *Service, cfg config.DiscordConfig, secureCookie bool) *DiscordOAuthHandler {
	var oc *oauth2.Config
	if cfg.OAuthEnabled && cfg.OAuthClientID != "" && cfg.OAuthClientSecret != "" {
		oc = &oauth2.Config{
			ClientID:     cfg.OAuthClientID,
			ClientSecret: cfg.OAuthClientSecret,
			RedirectURL:  cfg.OAuthRedirectURL,
			Scopes:       []string{"identify", "email"},
			Endpoint:     discordEndpoint,
		}
	}
	return &DiscordOAuthHandler{
		service:        service,
		cfg:            cfg,
		oauthCfg:       oc,
		secureCookie:   secureCookie,
		cookieSameSite: http.SameSiteLaxMode,
	}
}

// SetCookieOptions customizes SameSite and Domain attributes for session cookies issued after Discord OAuth login.
func (h *DiscordOAuthHandler) SetCookieOptions(sameSite http.SameSite, domain string) {
	if sameSite != 0 {
		h.cookieSameSite = sameSite
	}
	h.cookieDomain = strings.TrimSpace(domain)
}

func (h *DiscordOAuthHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/discord/config", h.handleConfig)
	mux.HandleFunc("GET /api/v1/auth/discord/login", h.handleLogin)
	mux.HandleFunc("GET /api/v1/auth/discord/callback", h.handleCallback)
}

func (h *DiscordOAuthHandler) handleConfig(w http.ResponseWriter, r *http.Request) {
	httpserver.WriteData(w, r, http.StatusOK, map[string]any{
		"enabled":   h.oauthCfg != nil,
		"login_url": "/api/v1/auth/discord/login",
	})
}

func (h *DiscordOAuthHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	if h.oauthCfg == nil {
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "discord_oauth_disabled", "Discord OAuth2 is not enabled; configure DISCORD_OAUTH_ENABLED=true and Discord client credentials in .env")
		return
	}
	stateBytes := make([]byte, 24)
	if _, err := rand.Read(stateBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusInternalServerError, "internal_error", "failed to generate oauth state")
		return
	}
	state := hex.EncodeToString(stateBytes)

	http.SetCookie(w, &http.Cookie{
		Name:     discordOAuthStateCookie,
		Value:    state,
		Path:     "/",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})

	authURL := h.oauthCfg.AuthCodeURL(state, oauth2.AccessTypeOnline)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *DiscordOAuthHandler) handleCallback(w http.ResponseWriter, r *http.Request) {
	frontendBase := strings.TrimRight(h.cfg.OAuthFrontendURL, "/")
	if frontendBase == "" {
		frontendBase = "http://localhost:3000"
	}
	redirectErr := func(code string) {
		http.Redirect(w, r, frontendBase+"/auth/login?discord_error="+url.QueryEscape(code), http.StatusFound)
	}

	if h.oauthCfg == nil {
		redirectErr("disabled")
		return
	}

	stateCookie, err := r.Cookie(discordOAuthStateCookie)
	if err != nil || stateCookie.Value == "" || stateCookie.Value != r.URL.Query().Get("state") {
		redirectErr("invalid_state")
		return
	}
	// Clear state cookie immediately.
	http.SetCookie(w, &http.Cookie{
		Name:     discordOAuthStateCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
	})

	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		redirectErr("missing_code")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	tok, err := h.oauthCfg.Exchange(ctx, code)
	if err != nil {
		redirectErr("exchange_failed")
		return
	}

	client := h.oauthCfg.Client(ctx, tok)
	resp, err := client.Get("https://discord.com/api/v10/users/@me")
	if err != nil {
		redirectErr("profile_fetch_failed")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		redirectErr("profile_rejected")
		return
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
	var profile discordUserProfile
	if err := json.Unmarshal(body, &profile); err != nil || profile.ID == "" {
		redirectErr("invalid_profile")
		return
	}

	avatarURL := buildDiscordAvatarURL(profile.ID, profile.Avatar)
	displayName := strings.TrimSpace(profile.GlobalName)
	if displayName == "" {
		displayName = profile.Username
	}

	reqID := httpserver.RequestIDFromContext(r.Context())
	ip := clientIP(r)

	// If user already holds an active OWI session, link Discord to their existing account!
	if existingTok := ExtractSessionToken(r); existingTok != "" {
		if principal, authErr := h.service.Authenticate(ctx, existingTok); authErr == nil {
			if err := h.service.LinkDiscordAccount(ctx, principal.User.ID, profile.ID, profile.Username, avatarURL, reqID, ip); err != nil {
				redirectErr("already_linked")
				return
			}
			http.Redirect(w, r, frontendBase+"/app?discord=linked", http.StatusFound)
			return
		}
	}

	// Otherwise sign in or auto-provision a Player account and set HttpOnly session cookie.
	authRes, err := h.service.LoginOrRegisterWithDiscord(ctx, DiscordLoginInput{
		DiscordID:       profile.ID,
		DiscordUsername: profile.Username,
		DiscordAvatar:   avatarURL,
		DisplayName:     displayName,
		Email:           profile.Email,
		UserAgent:       r.UserAgent(),
		IPAddress:       ip,
		RequestID:       reqID,
	})
	if err != nil {
		redirectErr("login_failed")
		return
	}

	sameSite := h.cookieSameSite
	if sameSite == 0 {
		sameSite = http.SameSiteLaxMode
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    authRes.SessionToken,
		Path:     "/",
		Domain:   h.cookieDomain,
		Expires:  authRes.ExpiresAt,
		MaxAge:   int(time.Until(authRes.ExpiresAt).Seconds()),
		HttpOnly: true,
		Secure:   h.secureCookie || sameSite == http.SameSiteNoneMode,
		SameSite: sameSite,
	})
	http.Redirect(w, r, frontendBase+"/app?discord=connected", http.StatusFound)
}

type DiscordLoginInput struct {
	DiscordID       string
	DiscordUsername string
	DiscordAvatar   string
	DisplayName     string
	Email           string
	UserAgent       string
	IPAddress       *netip.Addr
	RequestID       string
}

// LinkDiscordAccount links a Discord user ID & username onto an already signed-in OWI user.
func (s *Service) LinkDiscordAccount(ctx context.Context, userID, discordID, discordUsername, discordAvatar, requestID string, ip *netip.Addr) error {
	return s.repo.linkDiscordAccount(ctx, userID, discordID, discordUsername, discordAvatar, requestID, ip)
}

// LoginOrRegisterWithDiscord resolves an existing user by discord_id or email, or creates a new player account.
func (s *Service) LoginOrRegisterWithDiscord(ctx context.Context, in DiscordLoginInput) (AuthResult, error) {
	rawToken, tokenHash, err := security.GenerateSessionToken()
	if err != nil {
		return AuthResult{}, err
	}
	expiresAt := time.Now().UTC().Add(sessionTTL)

	user, roles, err := s.repo.loginOrCreateDiscordUser(ctx, in, tokenHash, expiresAt)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{
		User:         user,
		Roles:        roles,
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func (r *Repository) linkDiscordAccount(ctx context.Context, userID, discordID, discordUsername, discordAvatar, requestID string, ip *netip.Addr) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(
		ctx,
		`UPDATE users SET discord_id = $2, discord_username = $3, discord_avatar = $4, updated_at = NOW() WHERE id = $1`,
		userID, discordID, discordUsername, discordAvatar,
	); err != nil {
		return err
	}
	_ = audit.Append(ctx, tx, audit.Entry{
		ActorUserID:  &userID,
		ScopeType:    string(ScopePlatform),
		Action:       "auth.discord_linked",
		ResourceType: "user",
		ResourceID:   userID,
		AfterState:   map[string]any{"discord_id": discordID, "discord_username": discordUsername},
		RequestID:    requestID,
		IPAddress:    ip,
	})
	return tx.Commit(ctx)
}

func (r *Repository) loginOrCreateDiscordUser(ctx context.Context, in DiscordLoginInput, tokenHash string, expiresAt time.Time) (User, []RoleAssignment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return User{}, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u User
	err = tx.QueryRow(
		ctx,
		`SELECT id::text, email, username, display_name, uma_id, discord_id, discord_username, discord_avatar,
		        status, email_verified_at, last_login_at, created_at, updated_at
		   FROM users
		  WHERE discord_id = $1
		     OR ($2 <> '' AND LOWER(email) = LOWER($2))
		  LIMIT 1`,
		in.DiscordID, strings.ToLower(strings.TrimSpace(in.Email)),
	).Scan(
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.UmaID,
		&u.DiscordID, &u.DiscordUsername, &u.DiscordAvatar,
		&u.Status, &u.EmailVerifiedAt, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		randBytes := make([]byte, 4)
		_, _ = rand.Read(randBytes)
		suffix := hex.EncodeToString(randBytes)
		baseUser := discordNonAlnum.ReplaceAllString(strings.ToLower(in.DiscordUsername), "_")
		baseUser = strings.Trim(baseUser, "_")
		if len(baseUser) < 3 {
			baseUser = "owi_racer"
		}
		if len(baseUser) > 22 {
			baseUser = baseUser[:22]
		}
		username := baseUser + "_" + suffix[:6]
		email := strings.ToLower(strings.TrimSpace(in.Email))
		if email == "" {
			email = fmt.Sprintf("dc_%s@discord.owi.local", in.DiscordID)
		}
		pwRand := make([]byte, 24)
		_, _ = rand.Read(pwRand)
		pwHash, hashErr := security.HashPassword(hex.EncodeToString(pwRand))
		if hashErr != nil {
			return User{}, nil, hashErr
		}
		if err := tx.QueryRow(
			ctx,
			`INSERT INTO users (email, username, display_name, discord_id, discord_username, discord_avatar, password_hash, last_login_at)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,NOW())
			 RETURNING id::text, email, username, display_name, uma_id, discord_id, discord_username, discord_avatar,
			           status, email_verified_at, last_login_at, created_at, updated_at`,
			email, username, in.DisplayName, in.DiscordID, in.DiscordUsername, in.DiscordAvatar, pwHash,
		).Scan(
			&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.UmaID,
			&u.DiscordID, &u.DiscordUsername, &u.DiscordAvatar,
			&u.Status, &u.EmailVerifiedAt, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return User{}, nil, err
		}
	} else if err != nil {
		return User{}, nil, err
	} else {
		if u.Status != "active" {
			return User{}, nil, ErrAccountInactive
		}
		_, _ = tx.Exec(
			ctx,
			`UPDATE users SET discord_id = $2, discord_username = $3, discord_avatar = $4, last_login_at = NOW(), updated_at = NOW() WHERE id = $1`,
			u.ID, in.DiscordID, in.DiscordUsername, in.DiscordAvatar,
		)
		u.DiscordID = in.DiscordID
		u.DiscordUsername = in.DiscordUsername
		u.DiscordAvatar = in.DiscordAvatar
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO user_sessions (user_id, token_hash, user_agent, ip_address, expires_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		u.ID, tokenHash, truncateString(in.UserAgent, 255), in.IPAddress, expiresAt,
	); err != nil {
		return User{}, nil, err
	}

	_ = audit.Append(ctx, tx, audit.Entry{
		ActorUserID:  &u.ID,
		ScopeType:    string(ScopePlatform),
		Action:       "auth.discord_oauth_login",
		ResourceType: "user",
		ResourceID:   u.ID,
		AfterState:   map[string]any{"discord_id": in.DiscordID, "discord_username": in.DiscordUsername},
		RequestID:    in.RequestID,
		IPAddress:    in.IPAddress,
	})

	if err := tx.Commit(ctx); err != nil {
		return User{}, nil, err
	}

	roles, err := r.listActiveRoles(ctx, u.ID)
	if err != nil {
		return User{}, nil, err
	}
	return u, roles, nil
}

func buildDiscordAvatarURL(discordID, avatarHash string) string {
	id := strings.TrimSpace(discordID)
	hash := strings.TrimSpace(avatarHash)
	if id == "" {
		return ""
	}
	if hash != "" {
		ext := "png"
		if strings.HasPrefix(hash, "a_") {
			ext = "gif"
		}
		return fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.%s?size=128", id, hash, ext)
	}
	// Fallback to official Discord default avatar based on snowflake timestamp bits.
	idx := uint64(0)
	if n, err := strconv.ParseUint(id, 10, 64); err == nil {
		idx = (n >> 22) % 6
	}
	return fmt.Sprintf("https://cdn.discordapp.com/embed/avatars/%d.png", idx)
}
