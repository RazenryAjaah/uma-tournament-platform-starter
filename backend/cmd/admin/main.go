package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/razenry/uma-tournament-platform/internal/modules/audit"
	"github.com/razenry/uma-tournament-platform/internal/modules/identity"
	"github.com/razenry/uma-tournament-platform/internal/platform/postgres"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: admin promote --email <user@example.com> [--reason \"...\"]")
		os.Exit(1)
	}

	subcmd := os.Args[1]
	switch subcmd {
	case "promote", "grant-platform-admin":
		fs := flag.NewFlagSet(subcmd, flag.ExitOnError)
		email := fs.String("email", "", "email or username of user to promote to platform_admin")
		reason := fs.String("reason", "promoted via admin CLI", "audit reason for platform_admin grant")
		_ = fs.Parse(os.Args[2:])
		if strings.TrimSpace(*email) == "" {
			fmt.Fprintln(os.Stderr, "error: --email is required")
			os.Exit(1)
		}
		cleanReason := strings.TrimSpace(*reason)
		if cleanReason == "" {
			cleanReason = "promoted via admin CLI"
		}
		if err := promotePlatformAdmin(strings.TrimSpace(*email), cleanReason); err != nil {
			fmt.Fprintf(os.Stderr, "promote failed: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q (supported: promote, grant-platform-admin)\n", subcmd)
		os.Exit(1)
	}
}

func promotePlatformAdmin(identifier, reason string) error {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return fmt.Errorf("DATABASE_URL environment variable is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := postgres.NewPool(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID, email, username string
	if err := tx.QueryRow(
		ctx,
		`SELECT id::text, email, username FROM users WHERE LOWER(email) = LOWER($1) OR LOWER(username) = LOWER($1)`,
		identifier,
	).Scan(&userID, &email, &username); err != nil {
		return fmt.Errorf("user %q not found: %w", identifier, err)
	}

	var exists int
	if err := tx.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM role_assignments WHERE user_id = $1 AND role_code = 'platform_admin' AND scope_type = 'platform' AND revoked_at IS NULL`,
		userID,
	).Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		fmt.Printf("already platform_admin: %s (@%s)\n", email, username)
		return nil
	}

	var raID string
	if err := tx.QueryRow(
		ctx,
		`INSERT INTO role_assignments (user_id, role_code, scope_type, granted_by, reason)
		 VALUES ($1, 'platform_admin', 'platform', $1, $2)
		 RETURNING id::text`,
		userID, reason,
	).Scan(&raID); err != nil {
		return err
	}

	if err := audit.Append(ctx, tx, audit.Entry{
		ActorUserID:  &userID,
		ScopeType:    string(identity.ScopePlatform),
		Action:       "platform.admin_promoted",
		ResourceType: "role_assignment",
		ResourceID:   raID,
		Reason:       reason,
		AfterState:   map[string]any{"user_id": userID, "email": email, "role_code": "platform_admin"},
	}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("promoted to platform_admin: %s (@%s)\n", email, username)
	return nil
}
