// Package database manages the PostgreSQL connection pool and schema migrations.
package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Options configures the connection pool.
type Options struct {
	URL            string
	MaxConns       int32
	ConnectTimeout time.Duration
}

// Connect creates a pool and waits until PostgreSQL answers, retrying with
// backoff until ConnectTimeout elapses (the container may still be starting).
func Connect(ctx context.Context, opts Options, logger *slog.Logger) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(opts.URL)
	if err != nil {
		return nil, errors.New("BAZ_DATABASE_URL geçersiz bir PostgreSQL bağlantı adresi")
	}
	if opts.MaxConns > 0 {
		poolCfg.MaxConns = opts.MaxConns
	}
	poolCfg.ConnConfig.RuntimeParams["application_name"] = "baz-api"
	poolCfg.ConnConfig.RuntimeParams["timezone"] = "UTC"

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("bağlantı havuzu oluşturulamadı: %w", err)
	}

	deadline := time.Now().Add(opts.ConnectTimeout)
	backoff := 250 * time.Millisecond
	for attempt := 1; ; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = pool.Ping(pingCtx)
		cancel()
		if err == nil {
			logger.InfoContext(ctx, "PostgreSQL bağlantısı kuruldu",
				slog.String("database", RedactURL(opts.URL)), slog.Int("attempt", attempt))
			return pool, nil
		}
		if ctx.Err() != nil || time.Now().Add(backoff).After(deadline) {
			pool.Close()
			return nil, fmt.Errorf(
				"PostgreSQL'e bağlanılamadı (%s). Altyapıyı 'make infra-up' ile başlattığınızdan emin olun: %w",
				RedactURL(opts.URL), err)
		}
		logger.WarnContext(ctx, "PostgreSQL henüz hazır değil, yeniden deneniyor",
			slog.Int("attempt", attempt), slog.Duration("backoff", backoff))

		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 2*time.Second)
	}
}

// RedactURL hides the password in a connection URL for logs and errors.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<geçersiz-url>"
	}
	return u.Redacted()
}
