// Package logger initializes zerolog and provides context-based logger retrieval.
package logger

import (
	"context"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Config holds logger initialization parameters.
type Config struct {
	Level  string // zerolog level string: "debug", "info", "warn", "error" (default: "info")
	Format string // "json" or "console" (default: "console")
}

// Init configures the global zerolog logger and sets it as the default context logger.
// Call this early in main(). Safe to call multiple times (e.g., once with defaults before
// config is parsed, then again with config values).
func Init(cfg Config) {
	lvl, err := zerolog.ParseLevel(cfg.Level)
	if err != nil {
		lvl = zerolog.InfoLevel
	}

	var logger zerolog.Logger
	if cfg.Format == "json" {
		logger = zerolog.New(os.Stdout).With().Timestamp().Logger().Level(lvl)
	} else {
		writer := zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}
		logger = zerolog.New(writer).With().Timestamp().Logger().Level(lvl)
	}

	log.Logger = logger
	zerolog.DefaultContextLogger = &logger
}

// FromContext returns the request-scoped logger from ctx.
// Falls back to zerolog.DefaultContextLogger if none was injected.
func FromContext(ctx context.Context) *zerolog.Logger {
	return zerolog.Ctx(ctx)
}
