package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/competition"
	"github.com/razenry/uma-tournament-platform/internal/modules/discordbot"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/modules/notification"
	"github.com/razenry/uma-tournament-platform/internal/modules/organization"
	"github.com/razenry/uma-tournament-platform/internal/modules/payment"
	"github.com/razenry/uma-tournament-platform/internal/modules/tournament"
	"github.com/razenry/uma-tournament-platform/internal/modules/umapyoi"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/httpserver"
	"github.com/razenry/uma-tournament-platform/internal/platform/logger"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
	"github.com/razenry/uma-tournament-platform/internal/platform/realtime"
	"github.com/razenry/uma-tournament-platform/internal/platform/redis"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "startup error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log := logger.New(cfg.LogLevel, cfg.AppEnv)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dbPool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer dbPool.Close()

	var redisProbe httpserver.Pinger
	if cfg.RedisAddr != "" {
		redisProbe = redis.New(cfg.RedisAddr, cfg.RedisPassword)
	}

	// Explicit manual constructor injection for domain modules.
	secureCookie := cfg.AppEnv == "production" || cfg.AppEnv == "staging"
	cookieSameSite := identity.ParseSameSite(cfg.CookieSameSite)
	identityRepo := identity.NewRepository(dbPool)
	identitySvc := identity.NewService(identityRepo)
	identityHandler := identity.NewHandler(identitySvc, log, secureCookie)
	identityHandler.SetCookieOptions(cookieSameSite, cfg.CookieDomain)
	discordOAuthHandler := identity.NewDiscordOAuthHandler(identitySvc, cfg.Discord, secureCookie)
	discordOAuthHandler.SetCookieOptions(cookieSameSite, cfg.CookieDomain)

	botSvc := discordbot.NewService(dbPool, cfg.Discord, log)
	botSvc.Start(ctx)
	defer func() {
		botShutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		botSvc.Close(botShutdownCtx)
	}()
	botHandler := discordbot.NewHandler(botSvc, identitySvc, log)

	orgRepo := organization.NewRepository(dbPool)
	orgSvc := organization.NewService(orgRepo)
	orgHandler := organization.NewHandler(orgSvc, identitySvc, log)

	tournRepo := tournament.NewRepository(dbPool)
	tournSvc := tournament.NewService(tournRepo)
	tournSvc.SetDiscordAnnouncer(botSvc)
	tournHandler := tournament.NewHandler(tournSvc, identitySvc, log)

	wsHub := realtime.NewHub(log, cfg.CORSAllowedOrigins)
	umaClient := umapyoi.NewClient("")
	umaHandler := umapyoi.NewHandler(umaClient)

	compRepo := competition.NewRepository(dbPool)
	compSvc := competition.NewService(compRepo, wsHub, umaClient)
	compHandler := competition.NewHandler(compSvc, identitySvc, wsHub, log)

	notifRepo := notification.NewRepository(dbPool)
	notifSvc := notification.NewService(notifRepo, wsHub)
	notifSvc.SetDiscordAnnouncer(botSvc)
	notifHandler := notification.NewHandler(notifSvc, identitySvc, log)

	mtClient := payment.NewMidtransClient(cfg.Midtrans)
	paySvc := payment.NewService(dbPool, mtClient, log)
	payHandler := payment.NewHandler(paySvc, identitySvc, log)

	handler := httpserver.NewHandler(cfg, httpserver.Dependencies{
		Logger: log,
		DB:     dbPool,
		Redis:  redisProbe,
		Registrars: []httpserver.RouteRegistrar{
			identityHandler.RegisterRoutes,
			discordOAuthHandler.RegisterRoutes,
			botHandler.RegisterRoutes,
			orgHandler.RegisterRoutes,
			tournHandler.RegisterRoutes,
			compHandler.RegisterRoutes,
			umaHandler.RegisterRoutes,
			notifHandler.RegisterRoutes,
			payHandler.RegisterRoutes,
		},
	})
	server := httpserver.NewServer(cfg, handler)

	errCh := make(chan error, 1)
	go func() {
		log.Info("API server starting", "addr", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
		log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	log.Info("API server stopped cleanly")
	return nil
}
