// Package logging builds the application's structured logger.
package logging

import (
	"io"
	"log/slog"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
)

// New returns a slog logger. Production uses JSON; other environments use
// human-readable text output.
func New(w io.Writer, cfg config.Config) (*slog.Logger, error) {
	level, err := config.ParseLogLevel(cfg.LogLevel)
	if err != nil {
		return nil, err
	}
	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	if cfg.Env == config.EnvProduction {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}
	return slog.New(handler).With(slog.String("service", "baz-api")), nil
}
