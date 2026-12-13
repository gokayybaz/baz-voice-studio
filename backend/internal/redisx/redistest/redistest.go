// Package redistest provides an isolated Redis database for integration tests.
package redistest

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
)

// testDB is the Redis logical database reserved for tests. Development uses 0.
const testDB = "15"

// Client returns a client on Redis database 15. The test is skipped unless
// BAZ_TEST_REDIS_URL is set or BAZ_REQUIRE_DB_TESTS=1 (make test-integration).
// It refuses to run on a non-empty database, and flushes only that database
// when the test ends.
func Client(t *testing.T, repoRoot string) *redis.Client {
	t.Helper()
	raw := os.Getenv("BAZ_TEST_REDIS_URL")
	if raw == "" {
		if os.Getenv("BAZ_REQUIRE_DB_TESTS") != "1" {
			t.Skip("Redis entegrasyon testleri atlandı (çalıştırmak için: make test-integration)")
		}
		dotenv, _, err := config.LoadDotEnvFile(repoRoot+"/.env", repoRoot+"/.env.example")
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(config.MergeEnviron(dotenv, os.Environ()))
		if err != nil {
			t.Fatal(err)
		}
		raw = cfg.Redis.URL
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal("redis adresi ayrıştırılamadı")
	}
	u.Path = "/" + testDB

	opts, err := redis.ParseURL(u.String())
	if err != nil {
		t.Fatal("redis adresi ayrıştırılamadı")
	}
	rdb := redis.NewClient(opts)
	ctx := context.Background()

	size, err := rdb.DBSize(ctx).Result()
	if err != nil {
		_ = rdb.Close()
		t.Fatalf("redis'e bağlanılamadı (make infra-up?): %v", err)
	}
	if size != 0 {
		_ = rdb.Close()
		t.Fatalf("redis test veritabanı (%s) boş değil (%d anahtar); veri kaybını önlemek için test durduruldu", testDB, size)
	}
	t.Cleanup(func() {
		if err := rdb.FlushDB(context.Background()).Err(); err != nil {
			t.Errorf("redis test veritabanı temizlenemedi: %v", err)
		}
		_ = rdb.Close()
	})
	return rdb
}
