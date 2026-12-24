package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/platform/config"
	"github.com/razenry/uma-tournament-platform/internal/platform/migrate"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
	"github.com/razenry/uma-tournament-platform/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "migrate error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "status"
	if len(args) > 0 {
		cmd = args[0]
	}

	if cmd != "up" && cmd != "status" {
		return fmt.Errorf("unsupported command %q (expected 'up' or 'status')", cmd)
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	runner, err := migrate.NewRunner(pool, migrations.FS)
	if err != nil {
		return err
	}

	switch cmd {
	case "up":
		applied, err := runner.Up(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("migrations applied: %d\n", applied)
		return nil
	case "status":
		entries, err := runner.Status(ctx)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			state := "PENDING"
			timestamp := "-"
			if entry.Applied && entry.AppliedAt != nil {
				state = "APPLIED"
				timestamp = entry.AppliedAt.UTC().Format(time.RFC3339)
			}
			fmt.Printf("%06d  %-7s  %-25s  %s\n", entry.Version, state, timestamp, entry.Name)
		}
		return nil
	default:
		return nil
	}
}
