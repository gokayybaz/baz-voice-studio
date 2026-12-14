// Package dbtest gives integration tests in other packages an isolated,
// migrated PostgreSQL database. Tests are skipped unless a database is
// configured: BAZ_TEST_DATABASE_URL, or BAZ_REQUIRE_DB_TESTS=1 (make
// test-integration) with BAZ_DATABASE_URL from the environment or .env.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database"
)

// repoRoot is the repository root, found from this file's location.
func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..")
}

// AdminURL returns a URL for the maintenance database or skips the test.
func AdminURL(t testing.TB) string {
	t.Helper()
	if raw := os.Getenv("BAZ_TEST_DATABASE_URL"); raw != "" {
		return raw
	}
	if os.Getenv("BAZ_REQUIRE_DB_TESTS") != "1" {
		t.Skip("PostgreSQL entegrasyon testleri atlandı (çalıştırmak için: make test-integration)")
	}
	root := repoRoot()
	dotenv, _, err := config.LoadDotEnvFile(filepath.Join(root, ".env"), filepath.Join(root, ".env.example"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(config.MergeEnviron(dotenv, os.Environ()))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(cfg.Database.URL)
	if err != nil {
		t.Fatal("BAZ_DATABASE_URL ayrıştırılamadı")
	}
	u.Path = "/postgres"
	return u.String()
}

// Migrated creates a throwaway database, applies every migration and drops
// the database when the test ends.
func Migrated(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	adminURL := AdminURL(t)

	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	name := "baz_test_" + hex.EncodeToString(suffix)

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("yönetici bağlantısı kurulamadı: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("test veritabanı oluşturulamadı: %v", err)
	}

	u, _ := url.Parse(adminURL)
	u.Path = "/" + name
	logger := slog.New(slog.DiscardHandler)
	pool, err := database.Connect(ctx, database.Options{URL: u.String(), MaxConns: 8, ConnectTimeout: 5 * time.Second}, logger)
	if err != nil {
		t.Fatalf("bağlantı kurulamadı: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("test veritabanı silinemedi: %v", err)
		}
		_ = admin.Close(ctx)
	})

	m, err := database.NewMigrator(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Close() }()
	if err := m.Up(ctx, logger); err != nil {
		t.Fatal(err)
	}
	return pool
}
