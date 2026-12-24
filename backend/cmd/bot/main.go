package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/discordbot"
	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/logger"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
)

// Optional standalone entrypoint if you prefer running the OWI Discord Announcer Bot as a separate process.
func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "owi bot error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		return err
	}
	if !cfg.Discord.BotEnabled {
		return fmt.Errorf("set DISCORD_BOT_ENABLED=true and DISCORD_BOT_TOKEN to run standalone bot")
	}
	log := logger.New(cfg.LogLevel, cfg.AppEnv)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	botSvc := discordbot.NewService(pool, cfg.Discord, log)
	botSvc.Start(ctx)
	log.Info("OWI standalone Discord announcer bot running (press Ctrl+C to stop)")

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	botSvc.Close(shutdownCtx)
	return nil
}
