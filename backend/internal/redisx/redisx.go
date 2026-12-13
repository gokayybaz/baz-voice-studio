// Package redisx creates the shared Redis client used by the task queue and event bus.
package redisx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/redis/go-redis/v9"
)

// Options configures the Redis client.
type Options struct {
	URL            string
	ConnectTimeout time.Duration
}

// Connect parses the URL and waits until Redis answers PING, retrying with
// backoff until ConnectTimeout elapses (the container may still be starting).
func Connect(ctx context.Context, opts Options, logger *slog.Logger) (*redis.Client, error) {
	redisOpts, err := redis.ParseURL(opts.URL)
	if err != nil {
		return nil, errors.New("BAZ_REDIS_URL geçersiz bir Redis bağlantı adresi")
	}
	redisOpts.ClientName = "baz-api"
	// Asynq uses blocking commands; keep go-redis from timing them out early.
	redisOpts.ReadTimeout = 5 * time.Second
	client := redis.NewClient(redisOpts)

	deadline := time.Now().Add(opts.ConnectTimeout)
	backoff := 250 * time.Millisecond
	for attempt := 1; ; attempt++ {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = client.Ping(pingCtx).Err()
		cancel()
		if err == nil {
			logger.InfoContext(ctx, "Redis bağlantısı kuruldu",
				slog.String("redis", RedactURL(opts.URL)), slog.Int("attempt", attempt))
			return client, nil
		}
		if ctx.Err() != nil || time.Now().Add(backoff).After(deadline) {
			_ = client.Close()
			return nil, fmt.Errorf(
				"redis'e bağlanılamadı (%s). Altyapıyı 'make infra-up' ile başlattığınızdan emin olun: %w",
				RedactURL(opts.URL), err)
		}
		logger.WarnContext(ctx, "Redis henüz hazır değil, yeniden deneniyor",
			slog.Int("attempt", attempt), slog.Duration("backoff", backoff))

		select {
		case <-ctx.Done():
			_ = client.Close()
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 2*time.Second)
	}
}

// RedactURL hides the password in a Redis URL for logs and errors.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<geçersiz-url>"
	}
	return u.Redacted()
}
