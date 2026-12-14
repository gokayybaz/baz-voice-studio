package registry

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbtest"
)

// entry builds a catalog entry from validYAML with the given key and edits.
func entry(t *testing.T, key string, edits ...[2]string) Entry {
	t.Helper()
	data := strings.ReplaceAll(validYAML, "key: demo-tts", "key: "+key)
	for _, e := range edits {
		if !strings.Contains(data, e[0]) {
			t.Fatalf("test hatası: %q bulunamadı", e[0])
		}
		data = strings.Replace(data, e[0], e[1], 1)
	}
	got, problems := validator(t).Parse(key+".yaml", []byte(data))
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return got
}

func catalog(entries ...Entry) Catalog { return Catalog{Dir: "test", Entries: entries} }

func mustSync(t *testing.T, pool *pgxpool.Pool, cat Catalog) SyncResult {
	t.Helper()
	res, err := Sync(context.Background(), pool, cat)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func expectKeys(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) && (len(got) != 0 || len(want) != 0) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

type modelRow struct {
	Status   string
	Name     string
	Versions map[string]string // version → catalog_status
}

func state(t *testing.T, pool *pgxpool.Pool) map[string]modelRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT m.model_key, m.catalog_status, m.name, v.version, v.catalog_status
		FROM models m LEFT JOIN model_versions v ON v.model_id = m.id
		ORDER BY 1, 4`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]modelRow{}
	for rows.Next() {
		var key, status, name string
		var version, vstatus *string
		if err := rows.Scan(&key, &status, &name, &version, &vstatus); err != nil {
			t.Fatal(err)
		}
		m, ok := out[key]
		if !ok {
			m = modelRow{Status: status, Name: name, Versions: map[string]string{}}
		}
		if version != nil {
			m.Versions[*version] = *vstatus
		}
		out[key] = m
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func syncEvents(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM system_events WHERE code = $1", SyncedEventCode).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSyncLifecycle(t *testing.T) {
	pool := dbtest.Migrated(t)
	a, b := entry(t, "model-a"), entry(t, "model-b")

	// 1. İlk senkron: ikisi de eklenir, bir olay yazılır.
	res := mustSync(t, pool, catalog(a, b))
	expectKeys(t, "added", res.Added, "model-a", "model-b")
	if got := syncEvents(t, pool); got != 1 {
		t.Fatalf("olay sayısı = %d, want 1", got)
	}

	// 2. Aynı katalog: hiçbir şey değişmez, yeni olay yazılmaz.
	res = mustSync(t, pool, catalog(a, b))
	expectKeys(t, "unchanged", res.Unchanged, "model-a", "model-b")
	if res.Changed() || syncEvents(t, pool) != 1 {
		t.Fatalf("değişmeyen katalog veritabanını değiştirdi: %+v", res)
	}

	// 3. İçerik değişikliği + yeni sürüm.
	a2 := entry(t, "model-a",
		[2]string{"name: Demo TTS", "name: Demo TTS 2"},
		[2]string{"  - version: v1\n", "  - version: v2\n"})
	res = mustSync(t, pool, catalog(a2, b))
	expectKeys(t, "updated", res.Updated, "model-a")
	expectKeys(t, "unchanged", res.Unchanged, "model-b")
	st := state(t, pool)
	if st["model-a"].Name != "Demo TTS 2" {
		t.Errorf("ad güncellenmedi: %+v", st["model-a"])
	}
	// v1 katalogdan çıktı: silinmez, kaldırıldı olarak işaretlenir.
	if v := st["model-a"].Versions; v["v1"] != "removed" || v["v2"] != "active" {
		t.Errorf("sürümler = %v", v)
	}

	// 4. model-b katalogdan çıkar: satır kalır, kaldırıldı olarak işaretlenir.
	res = mustSync(t, pool, catalog(a2))
	expectKeys(t, "removed", res.Removed, "model-b")
	st = state(t, pool)
	if st["model-b"].Status != "removed" || st["model-b"].Versions["v1"] != "removed" {
		t.Errorf("model-b = %+v", st["model-b"])
	}
	// Zaten kaldırılmış model bir daha raporlanmaz.
	res = mustSync(t, pool, catalog(a2))
	if res.Changed() {
		t.Errorf("ikinci kaldırma senkronu değişiklik raporladı: %+v", res)
	}

	// 5. model-b geri gelir: aynı satır yeniden etkinleşir.
	res = mustSync(t, pool, catalog(a2, b))
	expectKeys(t, "updated", res.Updated, "model-b")
	st = state(t, pool)
	if st["model-b"].Status != "active" || st["model-b"].Versions["v1"] != "active" {
		t.Errorf("model-b yeniden etkinleşmedi: %+v", st["model-b"])
	}
	if got := syncEvents(t, pool); got != 4 {
		t.Errorf("olay sayısı = %d, want 4 (yalnızca değişen senkronlar)", got)
	}
}

func TestSyncStoresCatalogFields(t *testing.T) {
	pool := dbtest.Migrated(t)
	mustSync(t, pool, catalog(entry(t, "model-a")))

	var (
		task, commercial, revision, mps string
		size                            int64
		files, langs                    int
		hasTR, remote                   bool
		caps                            []string
	)
	err := pool.QueryRow(context.Background(), `
		SELECT m.task, m.license_commercial_use, v.source_revision, v.devices->>'mps',
		       v.download_size_bytes, jsonb_array_length(v.files), jsonb_array_length(v.languages),
		       v.languages @> '[{"code":"tr","support":"official"}]', v.trust_remote_code, v.capabilities
		FROM models m JOIN model_versions v ON v.model_id = m.id`).
		Scan(&task, &commercial, &revision, &mps, &size, &files, &langs, &hasTR, &remote, &caps)
	if err != nil {
		t.Fatal(err)
	}
	if task != "tts" || commercial != "allowed" || revision != "0123456789abcdef0123456789abcdef01234567" ||
		mps != "untested" || size != 100+20971520 || files != 2 || langs != 2 || !hasTR || remote ||
		!slices.Equal(caps, []string{"voice_cloning"}) {
		t.Errorf("kayıt = %s %s %s %s %d %d %d %v %v %v", task, commercial, revision, mps, size, files, langs, hasTR, remote, caps)
	}
}

func TestSyncIsAtomic(t *testing.T) {
	pool := dbtest.Migrated(t)
	ctx := context.Background()

	// Elle eklenmiş bir model, katalogdaki aynı anahtarla çakışır.
	if _, err := pool.Exec(ctx, `
		INSERT INTO models (model_key, name, provider, task, description, license_id, license_name,
		                    license_url, license_commercial_use, license_source, source, catalog_file, content_hash)
		VALUES ('model-b', 'El ile', 'Ben', 'tts', '{"tr":"x","en":"x"}', 'MIT', 'MIT', 'https://x', 'allowed',
		        '{}', 'manual', '-', repeat('0', 64))`); err != nil {
		t.Fatal(err)
	}

	_, err := Sync(ctx, pool, catalog(entry(t, "model-a"), entry(t, "model-b")))
	if err == nil || !strings.Contains(err.Error(), "elle eklenmiş") {
		t.Fatalf("err = %v", err)
	}
	// model-a, hatadan önce eklenmişti; işlem geri alındığı için yok.
	st := state(t, pool)
	if _, ok := st["model-a"]; ok || len(st) != 1 || syncEvents(t, pool) != 0 {
		t.Errorf("başarısız senkron iz bıraktı: %+v", st)
	}
}

func TestConcurrentSyncsAgree(t *testing.T) {
	pool := dbtest.Migrated(t)
	cat := catalog(entry(t, "model-a"), entry(t, "model-b"))

	const n = 4
	results := make([]SyncResult, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { results[i], errs[i] = Sync(context.Background(), pool, cat) })
	}
	wg.Wait()

	added := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("senkron %d: %v", i, errs[i])
		}
		added += len(results[i].Added)
	}
	// Kilit sayesinde modeller tam bir kez eklenir; diğerleri "değişmedi" görür.
	if added != 2 || syncEvents(t, pool) != 1 || len(state(t, pool)) != 2 {
		t.Errorf("eklenen = %d, olay = %d", added, syncEvents(t, pool))
	}
}
