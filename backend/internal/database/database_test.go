package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
)

// testAdminURL returns a URL for the maintenance database of a running
// PostgreSQL (make infra-up). Order: BAZ_TEST_DATABASE_URL, then — only with
// BAZ_REQUIRE_DB_TESTS=1 (make test-integration) — BAZ_DATABASE_URL from the
// environment, .env or .env.example. Otherwise the integration tests are skipped.
func testAdminURL(t *testing.T) string {
	t.Helper()
	if raw := os.Getenv("BAZ_TEST_DATABASE_URL"); raw != "" {
		return raw
	}
	if os.Getenv("BAZ_REQUIRE_DB_TESTS") != "1" {
		t.Skip("PostgreSQL entegrasyon testleri atlandı (çalıştırmak için: make test-integration)")
	}
	dotenv, _, err := config.LoadDotEnvFile("../../../.env", "../../../.env.example")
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

// newTestDB creates an isolated, throwaway database and drops it after the test.
func newTestDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	ctx := context.Background()
	adminURL := testAdminURL(t)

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
	dbURL := u.String()

	pool, err := Connect(ctx, Options{URL: dbURL, MaxConns: 4, ConnectTimeout: 5 * time.Second},
		slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("bağlantı kurulamadı: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		_, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		if err != nil {
			t.Errorf("test veritabanı silinemedi: %v", err)
		}
		_ = admin.Close(ctx)
	})
	return pool, dbURL
}

func migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, _ := newTestDB(t)
	m, err := NewMigrator(pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if err := m.Up(context.Background(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	return pool
}

func tableNames(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_name <> 'goose_db_version' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestMigrationsUpDownUpRoundTrip(t *testing.T) {
	ctx := context.Background()
	pool, _ := newTestDB(t)
	logger := slog.New(slog.DiscardHandler)

	m, err := NewMigrator(pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = m.Close() }()

	if err := m.Up(ctx, logger); err != nil {
		t.Fatalf("up: %v", err)
	}
	want := "model_downloads,model_downloads_view,model_installations,model_installations_view,model_license_acceptances,model_version_hub_checks,model_versions,models,settings,system_events,users"
	if got := strings.Join(tableNames(t, pool), ","); got != want {
		t.Fatalf("up sonrası tablolar = %q, beklenen %q", got, want)
	}
	v, err := m.Version(ctx)
	if err != nil || v != 6 {
		t.Fatalf("sürüm = %d (%v), beklenen 6", v, err)
	}

	// İkinci Up hiçbir şey yapmamalı (idempotent).
	if err := m.Up(ctx, logger); err != nil {
		t.Fatalf("ikinci up: %v", err)
	}

	if err := m.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	if got := tableNames(t, pool); len(got) != 0 {
		t.Fatalf("down sonrası tablo kalmamalı: %v", got)
	}
	var fnCount int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM pg_proc WHERE proname = 'set_updated_at'`).Scan(&fnCount)
	if fnCount != 0 {
		t.Fatal("down sonrası set_updated_at fonksiyonu kalmamalı")
	}

	if err := m.Up(ctx, logger); err != nil {
		t.Fatalf("yeniden up: %v", err)
	}
	states, err := m.Status(ctx)
	allApplied := err == nil && len(states) == 6
	for _, st := range states {
		allApplied = allApplied && st.Applied
	}
	if !allApplied {
		t.Fatalf("durum = %+v (%v)", states, err)
	}
}

func TestSystemEventQueries(t *testing.T) {
	ctx := context.Background()
	q := dbgen.New(migrated(t))

	first, err := q.InsertSystemEvent(ctx, dbgen.InsertSystemEventParams{
		Level: "INFO", Source: "test", Code: "test.first", Message: "ilk", Payload: json.RawMessage(`{"a":1}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID.Version() != 7 {
		t.Errorf("birincil anahtar UUIDv7 olmalı, sürüm = %d", first.ID.Version())
	}
	if first.CreatedAt.IsZero() {
		t.Error("created_at dolu olmalı")
	}
	if first.ActorUserID != nil {
		t.Error("actor_user_id boş olmalı")
	}

	second, err := q.InsertSystemEvent(ctx, dbgen.InsertSystemEventParams{
		Level: "WARN", Source: "test", Code: "test.second", Message: "ikinci", Payload: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	events, err := q.ListRecentSystemEvents(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].ID != second.ID || events[1].ID != first.ID {
		t.Fatalf("olaylar en yeniden eskiye sıralanmalı: %+v", events)
	}
	if got, _ := q.ListRecentSystemEvents(ctx, 1); len(got) != 1 {
		t.Fatalf("limit uygulanmalı, %d satır döndü", len(got))
	}
}

func TestSchemaConstraints(t *testing.T) {
	ctx := context.Background()
	pool := migrated(t)
	q := dbgen.New(pool)

	cases := map[string]dbgen.InsertSystemEventParams{
		"geçersiz seviye": {Level: "FATAL", Source: "t", Code: "x.y", Message: "m", Payload: json.RawMessage(`{}`)},
		"geçersiz kod":    {Level: "INFO", Source: "t", Code: "Kötü Kod", Message: "m", Payload: json.RawMessage(`{}`)},
		"nesne olmayan payload": {
			Level: "INFO", Source: "t", Code: "x.y", Message: "m", Payload: json.RawMessage(`[1,2]`),
		},
		"var olmayan kullanıcı": {
			Level: "INFO", Source: "t", Code: "x.y", Message: "m", Payload: json.RawMessage(`{}`),
			ActorUserID: ptr(uuid.Must(uuid.NewV7())),
		},
	}
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := q.InsertSystemEvent(ctx, params)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || (pgErr.Code != "23514" && pgErr.Code != "23503") {
				t.Fatalf("kısıt ihlali bekleniyordu, alınan: %v", err)
			}
		})
	}

	// updated_at tetikleyicisi ve ayarlarda (NULL kullanıcı, key) tekilliği.
	var id uuid.UUID
	var created, updated time.Time
	err := pool.QueryRow(ctx,
		`INSERT INTO users (display_name) VALUES ('Deneme') RETURNING id, created_at, updated_at`).
		Scan(&id, &created, &updated)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	var after time.Time
	if err := pool.QueryRow(ctx,
		`UPDATE users SET display_name = 'Yeni' WHERE id = $1 RETURNING updated_at`, id).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !after.After(updated) {
		t.Errorf("updated_at güncellenmeli: önce %v, sonra %v", updated, after)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ('ui.theme', '"dark"')`); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ('ui.theme', '"light"')`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("uygulama geneli ayar tekil olmalı, alınan: %v", err)
	}
}

func TestConnectFailsFastWithRedactedURL(t *testing.T) {
	ctx := context.Background()
	start := time.Now()
	_, err := Connect(ctx, Options{
		URL:            "postgres://baz:cok-gizli-parola@127.0.0.1:1/yok?sslmode=disable",
		ConnectTimeout: 600 * time.Millisecond,
	}, slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("bağlantı hatası bekleniyordu")
	}
	if strings.Contains(err.Error(), "cok-gizli-parola") {
		t.Fatalf("hata mesajı parolayı içermemeli: %v", err)
	}
	if !strings.Contains(err.Error(), "make infra-up") {
		t.Errorf("hata mesajı çözüm önermeli: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("zaman aşımına uyulmalı, geçen süre %v", elapsed)
	}
}

func TestConnectRejectsInvalidURLWithoutEcho(t *testing.T) {
	_, err := Connect(context.Background(), Options{URL: "postgres://a:gizli@%zz", ConnectTimeout: time.Second},
		slog.New(slog.DiscardHandler))
	if err == nil || strings.Contains(err.Error(), "gizli") {
		t.Fatalf("geçersiz URL reddedilmeli ve parola gösterilmemeli: %v", err)
	}
}

func TestRedactURL(t *testing.T) {
	got := RedactURL("postgres://baz:parola@127.0.0.1:5442/db?sslmode=disable")
	if strings.Contains(got, "parola") || !strings.Contains(got, "127.0.0.1:5442/db") {
		t.Fatalf("RedactURL = %q", got)
	}
}

func ptr[T any](v T) *T { return &v }
