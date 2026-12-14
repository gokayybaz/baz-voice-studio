package registry

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbtest"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/hfhub"
)

func TestCompareFiles(t *testing.T) {
	catalog := []File{
		{Path: "config.json", SizeBytes: 100},
		{Path: "model.safetensors", SizeBytes: 2000, SHA256: sha},
		{Path: "tokenizer.json", SizeBytes: 50},
		{Path: "eksik.bin", SizeBytes: 1},
	}
	hub := []hfhub.File{
		{Path: "config.json", Size: 100},
		{Path: "model.safetensors", Size: 2001, SHA256: strings.Repeat("f", 64)},
		{Path: "tokenizer.json", Size: -1}, // boyutu bilinmiyor: karşılaştırılmaz
		{Path: "README.md", Size: 10},      // katalogda yok: sorun değil
	}
	got := CompareFiles(catalog, hub)
	kinds := []string{}
	for _, i := range got {
		kinds = append(kinds, i.Path+":"+i.Kind)
	}
	want := "model.safetensors:size_mismatch model.safetensors:sha256_mismatch eksik.bin:missing_on_hub"
	if strings.Join(kinds, " ") != want {
		t.Fatalf("sorunlar = %v", kinds)
	}
	if *got[0].CatalogSize != 2000 || *got[0].HubSize != 2001 || got[1].HubSHA256 != strings.Repeat("f", 64) {
		t.Errorf("ayrıntılar: %+v %+v", got[0], got[1])
	}

	if issues := CompareFiles(catalog[:1], hub); len(issues) != 0 || issues == nil {
		t.Errorf("uyuşan dosyalar boş (nil olmayan) liste vermeli: %#v", issues)
	}
	// Büyük/küçük harf farkı aynı özettir.
	if issues := CompareFiles([]File{{Path: "a", SizeBytes: 1, SHA256: sha}},
		[]hfhub.File{{Path: "a", Size: 1, SHA256: strings.ToUpper(sha)}}); len(issues) != 0 {
		t.Errorf("özet karşılaştırması harf duyarlı: %v", issues)
	}
}

// fakeHub returns a programmed answer per revision.
type fakeHub struct {
	answers map[string]func() (hfhub.Revision, error)
	calls   int
}

func (f *fakeHub) Revision(_ context.Context, _, revision string) (hfhub.Revision, error) {
	f.calls++
	return f.answers[revision]()
}

const (
	revV1 = "0123456789abcdef0123456789abcdef01234567"
	revV2 = "89abcdef0123456789abcdef0123456789abcdef"
)

// matchingRevision is what the Hub would answer for validYAML's files.
func matchingRevision(rev string) func() (hfhub.Revision, error) {
	return func() (hfhub.Revision, error) {
		dl, likes := int64(1200), int64(30)
		mod := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		return hfhub.Revision{
			SHA: rev, Gated: "auto", Downloads: &dl, Likes: &likes, LastModified: &mod,
			PipelineTag: "text-to-speech", LibraryName: "transformers", License: "mit",
			Files: []hfhub.File{
				{Path: "config.json", Size: 100},
				{Path: "weights/model.safetensors", Size: 20971520, SHA256: sha},
			},
		}, nil
	}
}

type hubRow struct {
	Status    *string
	Gated     *string
	Downloads *int64
	LastError *string
	Stale     bool
	Issues    []HubIssue
	Attempted time.Time
	Checked   *time.Time
}

func hubRows(t *testing.T, pool *pgxpool.Pool, modelID uuid.UUID) map[string]hubRow {
	t.Helper()
	rows, err := dbgen.New(pool).ListHubChecksForModel(context.Background(), modelID)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]hubRow{}
	for _, r := range rows {
		h := hubRow{Status: r.Status, Gated: r.Gated, Downloads: r.Downloads, LastError: r.LastError,
			Stale: r.Stale, Attempted: r.LastAttemptAt}
		if r.CheckedAt.Valid {
			h.Checked = &r.CheckedAt.Time
		}
		if err := json.Unmarshal(r.Issues, &h.Issues); err != nil {
			t.Fatal(err)
		}
		out[r.Version] = h
	}
	return out
}

func modelID(t *testing.T, pool *pgxpool.Pool, key string) uuid.UUID {
	t.Helper()
	m, err := dbgen.New(pool).GetCatalogModel(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func TestCheckHubLifecycle(t *testing.T) {
	pool := dbtest.Migrated(t)
	ctx := context.Background()
	q := dbgen.New(pool)
	mustSync(t, pool, catalog(entry(t, "model-a")))
	id := modelID(t, pool, "model-a")

	// 1. Uyuşan revizyon: verified + zenginleştirme alanları.
	hub := &fakeHub{answers: map[string]func() (hfhub.Revision, error){revV1: matchingRevision(revV1)}}
	out, err := CheckHub(ctx, q, hub, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Status != HubVerified || len(out[0].Issues) != 0 {
		t.Fatalf("sonuç: %+v", out)
	}
	r := hubRows(t, pool, id)["v1"]
	if *r.Status != HubVerified || *r.Gated != "auto" || *r.Downloads != 1200 || r.Stale || r.LastError != nil {
		t.Fatalf("kayıt: %+v", r)
	}
	firstCheck := *r.Checked

	// 2. Hub'a ulaşılamıyor: son sonuç silinmez, hata ve deneme zamanı yazılır.
	hub.answers[revV1] = func() (hfhub.Revision, error) { return hfhub.Revision{}, errors.New("bağlantı reddedildi") }
	out, err = CheckHub(ctx, q, hub, id)
	if err != nil || out[0].Status != HubFailed || out[0].Error != "bağlantı reddedildi" {
		t.Fatalf("sonuç: %+v, %v", out, err)
	}
	r = hubRows(t, pool, id)["v1"]
	if *r.Status != HubVerified || !r.Checked.Equal(firstCheck) || r.LastError == nil || *r.LastError != "bağlantı reddedildi" {
		t.Fatalf("başarısız deneme son sonucu bozdu: %+v", r)
	}

	// 3. Boyut farkı: mismatch, ayrıntı kayıtta; hata temizlenir.
	hub.answers[revV1] = func() (hfhub.Revision, error) {
		rev, _ := matchingRevision(revV1)()
		rev.Files[0].Size = 101
		return rev, nil
	}
	if out, _ = CheckHub(ctx, q, hub, id); out[0].Status != HubMismatch {
		t.Fatalf("sonuç: %+v", out)
	}
	r = hubRows(t, pool, id)["v1"]
	if *r.Status != HubMismatch || r.LastError != nil || len(r.Issues) != 1 || r.Issues[0].Kind != IssueSizeMismatch {
		t.Fatalf("kayıt: %+v", r)
	}

	// 4. Revizyon yok: durum yazılır, zenginleştirme alanları boşalır.
	hub.answers[revV1] = func() (hfhub.Revision, error) { return hfhub.Revision{}, hfhub.ErrRevisionNotFound }
	if out, _ = CheckHub(ctx, q, hub, id); out[0].Status != HubRevisionNotFound {
		t.Fatalf("sonuç: %+v", out)
	}
	r = hubRows(t, pool, id)["v1"]
	if *r.Status != HubRevisionNotFound || r.Gated != nil || r.Downloads != nil || len(r.Issues) != 0 {
		t.Fatalf("kayıt: %+v", r)
	}

	// 5. Katalogda revizyon değişir: önceki sonuç "eski" sayılır.
	mustSync(t, pool, catalog(entry(t, "model-a", [2]string{revV1, revV2})))
	if r = hubRows(t, pool, id)["v1"]; !r.Stale {
		t.Fatalf("revizyon değişti ama sonuç eski sayılmadı: %+v", r)
	}
	hub.answers[revV2] = matchingRevision(revV2)
	_, _ = CheckHub(ctx, q, hub, id)
	if r = hubRows(t, pool, id)["v1"]; r.Stale || *r.Status != HubVerified {
		t.Fatalf("yeni kontrol: %+v", r)
	}

	// 6. Yalnızca dosya listesi değişir (aynı revizyon): yine eski.
	mustSync(t, pool, catalog(entry(t, "model-a", [2]string{revV1, revV2}, [2]string{"size_bytes: 100", "size_bytes: 101"})))
	if r = hubRows(t, pool, id)["v1"]; !r.Stale {
		t.Fatalf("dosya listesi değişti ama sonuç eski sayılmadı: %+v", r)
	}
}

func TestCheckHubSkipsRemovedVersions(t *testing.T) {
	pool := dbtest.Migrated(t)
	q := dbgen.New(pool)
	mustSync(t, pool, catalog(entry(t, "model-a")))
	mustSync(t, pool, catalog(entry(t, "model-a", [2]string{"  - version: v1\n", "  - version: v2\n"})))
	id := modelID(t, pool, "model-a")

	hub := &fakeHub{answers: map[string]func() (hfhub.Revision, error){revV1: matchingRevision(revV1)}}
	out, err := CheckHub(context.Background(), q, hub, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Version != "v2" || hub.calls != 1 {
		t.Fatalf("yalnızca etkin sürüm kontrol edilmeli: %+v (çağrı %d)", out, hub.calls)
	}
}
