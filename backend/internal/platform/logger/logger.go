package logger

import (
	"log/slog"
	"os"
	"strings"
)

// New creates a structured JSON logger configured for the service.
func New(level string, appEnv string) *slog.Logger {
	var slogLevel slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slogLevel,
	})

	return slog.New(handler).With(
		"service", "uma-tournament-api",
		"env", appEnv,
	)
}
