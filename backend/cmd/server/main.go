// Command baz-server runs the BAZ Voice Studio backend.
//
// Usage:
//
//	baz-server [api]   Start the HTTP API (default)
//	baz-server version Print build information
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/app"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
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
	case "version":
		_, err := fmt.Fprintf(stdout, "baz-server %s (%s)\n", version.Version, version.Commit)
		return err
	default:
		return fmt.Errorf("bilinmeyen komut %q (kullanılabilir: api, version)", cmd)
	}
}

func runAPI(ctx context.Context, logOut io.Writer) error {
	envFiles := []string{".env", "../.env"}
	if path := os.Getenv("BAZ_ENV_FILE"); path != "" {
		envFiles = []string{path}
	}
	dotenv, envFile, err := config.LoadDotEnvFile(envFiles...)
	if err != nil {
		return err
	}

	cfg, err := config.Load(config.MergeEnviron(dotenv, os.Environ()))
	if err != nil {
		return err
	}

	logger, err := logging.New(logOut, cfg)
	if err != nil {
		return err
	}
	if envFile != "" {
		logger.DebugContext(ctx, ".env dosyası yüklendi", slog.String("path", envFile))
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
	return app.New(cfg, logger).Run(ctx, ln)
}
