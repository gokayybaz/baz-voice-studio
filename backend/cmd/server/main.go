// Command baz-server runs the BAZ Voice Studio backend.
//
// Usage:
//
//	baz-server [api]               Start the HTTP API (default)
//	baz-server migrate up          Apply all pending migrations
//	baz-server migrate down        Roll back the most recent migration
//	baz-server migrate status      List migrations and their state
//	baz-server version             Print build information
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/app"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/logging"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hata:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	cmd := "api"
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "api":
		return runAPI(ctx, stderr)
	case "migrate":
		return runMigrate(ctx, args[1:], stdout, stderr)
	case "version":
		_, err := fmt.Fprintf(stdout, "baz-server %s (%s)\n", version.Version, version.Commit)
		return err
	default:
		return fmt.Errorf("bilinmeyen komut %q (kullanılabilir: api, migrate, version)", cmd)
	}
}

// bootstrap loads configuration and builds the logger.
func bootstrap(ctx context.Context, logOut io.Writer) (config.Config, *slog.Logger, error) {
	envFiles := []string{".env", "../.env"}
	if path := os.Getenv("BAZ_ENV_FILE"); path != "" {
		envFiles = []string{path}
	}
	dotenv, envFile, err := config.LoadDotEnvFile(envFiles...)
	if err != nil {
		return config.Config{}, nil, err
	}
	cfg, err := config.Load(config.MergeEnviron(dotenv, os.Environ()))
	if err != nil {
		return config.Config{}, nil, err
	}
	logger, err := logging.New(logOut, cfg)
	if err != nil {
		return config.Config{}, nil, err
	}
	if envFile != "" {
		logger.DebugContext(ctx, ".env dosyası yüklendi", slog.String("path", envFile))
	}
	return cfg, logger, nil
}

func connectDB(ctx context.Context, cfg config.Config, logger *slog.Logger) (*pgxpool.Pool, error) {
	return database.Connect(ctx, database.Options{
		URL:            cfg.Database.URL,
		MaxConns:       cfg.Database.MaxConns,
		ConnectTimeout: cfg.Database.ConnectTimeout,
	}, logger)
}

func runAPI(ctx context.Context, logOut io.Writer) error {
	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}

	pool, err := connectDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	if cfg.Database.AutoMigrate {
		if err := migrateUp(ctx, pool, logger); err != nil {
			return err
		}
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.API.Addr())
	if err != nil {
		return fmt.Errorf("%s dinlenemedi: %w", cfg.API.Addr(), err)
	}

	logger.InfoContext(ctx, "BAZ Voice Studio API başlatıldı",
		slog.String("addr", "http://"+ln.Addr().String()),
		slog.String("env", cfg.Env),
		slog.String("version", version.Version),
	)
	recordEvent(ctx, pool, logger, "api.started", "API başlatıldı.")

	runErr := app.New(cfg, logger, app.Deps{DB: pool}).Run(ctx, ln)

	recordEvent(context.WithoutCancel(ctx), pool, logger, "api.stopped", "API kapatıldı.")
	return runErr
}

func migrateUp(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	m, err := database.NewMigrator(pool)
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()
	return m.Up(ctx, logger)
}

func runMigrate(ctx context.Context, args []string, stdout, logOut io.Writer) error {
	if len(args) != 1 {
		return errors.New("kullanım: baz-server migrate up|down|status")
	}
	cfg, logger, err := bootstrap(ctx, logOut)
	if err != nil {
		return err
	}
	pool, err := connectDB(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	m, err := database.NewMigrator(pool)
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()

	switch args[0] {
	case "up":
		return m.Up(ctx, logger)
	case "down":
		return m.Down(ctx, logger)
	case "status":
		states, err := m.Status(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "SÜRÜM\tDURUM\tDOSYA")
		for _, s := range states {
			state := "bekliyor"
			if s.Applied {
				state = "uygulandı"
			}
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\n", s.Version, state, s.Name)
		}
		return tw.Flush()
	default:
		return fmt.Errorf("bilinmeyen migrate komutu %q (up, down, status)", args[0])
	}
}

// recordEvent writes a lifecycle event. Failures are logged, never fatal.
func recordEvent(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, code, message string) {
	payload, _ := json.Marshal(map[string]string{"version": version.Version, "commit": version.Commit})
	_, err := dbgen.New(pool).InsertSystemEvent(ctx, dbgen.InsertSystemEventParams{
		Level:   "INFO",
		Source:  "api",
		Code:    code,
		Message: message,
		Payload: payload,
	})
	if err != nil {
		logger.WarnContext(ctx, "sistem olayı kaydedilemedi", slog.String("code", code), slog.Any("error", err))
	}
}
