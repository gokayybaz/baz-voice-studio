package models

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbtest"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/registry"
)

// spec describes one catalog entry for the test catalog.
type spec struct {
	key, name, provider, task, commercial string
	versions                              []versionSpec
}

type versionSpec struct {
	version   string
	languages string // YAML flow list, e.g. {code: "tr", support: official}
	mps       string
}

func (s spec) yaml() string {
	var b strings.Builder
	fmt.Fprintf(&b, `schema_version: 1
key: %s
name: %s
provider: %s
task: %s
description: {tr: "Açıklama", en: "Description"}
license:
  id: MIT
  name: MIT
  url: https://opensource.org/license/mit
  commercial_use: %s
  source: {url: "https://example.org", checked_at: "2026-12-14"}
versions:
`, s.key, s.name, s.provider, s.task, s.commercial)
	for _, v := range s.versions {
		fmt.Fprintf(&b, `  - version: %s
    source: {type: huggingface, repository: demo/%s, revision: %s}
    runtime: transformers
    devices: {mps: %s, mlx: untested, cuda: untested, cpu: untested}
    languages_source: {url: "https://example.org", checked_at: "2026-12-14"}
    languages: [%s]
    files: [{path: config.json, size_bytes: 10}]
`, v.version, s.key, strings.Repeat("a", 40), v.mps, v.languages)
	}
	return b.String()
}

func seed(t *testing.T, specs ...spec) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Migrated(t)
	v, err := registry.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	cat := registry.Catalog{Dir: "test"}
	for _, s := range specs {
		e, problems := v.Parse(s.key+".yaml", []byte(s.yaml()))
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		cat.Entries = append(cat.Entries, e)
	}
	if _, err := registry.Sync(context.Background(), pool, cat); err != nil {
		t.Fatal(err)
	}
	return pool
}

const (
	trOfficial = `{code: "tr", support: official}`
	trExp      = `{code: "tr", support: experimental}`
	enOfficial = `{code: "en", support: official}`
)

func explorerCatalog() []spec {
	return []spec{
		{key: "alpha-tts", name: "Alpha TTS", provider: "Acme", task: "tts", commercial: "allowed",
			versions: []versionSpec{{"v1", trOfficial + ", " + enOfficial, "verified"}}},
		{key: "beta-stt", name: "beta STT", provider: "Beta_Labs", task: "stt", commercial: "not_allowed",
			// İki sürüm: yalnızca v2 Türkçe (deneysel) ve MPS'de iddia edilmiş.
			versions: []versionSpec{{"v1", enOfficial, "untested"}, {"v2", trExp, "claimed"}}},
		{key: "gamma-vad", name: "Gamma 100% VAD", provider: "Gamma", task: "vad", commercial: "unknown",
			versions: []versionSpec{{"v1", `{code: "und", support: official}`, "unsupported"}}},
	}
}

func list(t *testing.T, h http.Handler, query string) []string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/models?"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status=%d body=%s", query, rec.Code, rec.Body.String())
	}
	var body struct {
		Data []apigen.ModelSummary `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, m := range body.Data {
		keys = append(keys, m.Key)
	}
	return keys
}

func router(store Store) http.Handler {
	r := chi.NewRouter()
	r.Route("/models", NewHandler(store, slog.New(slog.DiscardHandler)).Routes)
	return r
}

func TestExplorerFiltersAgainstDatabase(t *testing.T) {
	h := router(dbgen.New(seed(t, explorerCatalog()...)))

	cases := map[string][]string{
		"":                                       {"alpha-tts", "beta-stt", "gamma-vad"}, // ada göre, büyük/küçük harf duyarsız
		"task=stt":                               {"beta-stt"},
		"commercial_use=allowed":                 {"alpha-tts"},
		"language=tr":                            {"alpha-tts", "beta-stt"},
		"language=tr&language_support=official":  {"alpha-tts"},
		"language=tr&language_support=community": {},
		"language=en&task=stt":                   {"beta-stt"},
		"device=mps":                             {"alpha-tts", "beta-stt"}, // verified + claimed
		"device=mps&device_status=verified":      {"alpha-tts"},
		"device=mps&device_status=unsupported":   {"gamma-vad"},
		"device=cuda":                            {}, // hiçbiri test edilmedi
		"q=ACME":                                 {"alpha-tts"},
		"q=beta_":                                {"beta-stt"},
		"q=a_t":                                  {}, // "_" joker değil ("alpha-tts" eşleşmez)
		"q=100%25":                               {"gamma-vad"},
		"q=0%25v":                                {}, // "%" joker değil
		// Aynı sürüm iki koşulu birden sağlamalı mı? Hayır: koşullar sürüm düzeyinde
		// birlikte aranır. beta-stt'nin Türkçe sürümü (v2) MPS'de iddia edilmiş → var.
		"language=tr&device=mps&device_status=claimed": {"beta-stt"},
		// beta-stt'nin İngilizce sürümü (v1) MPS'de test edilmedi → yok.
		"language=en&device=mps&device_status=claimed": {},
	}
	for query, want := range cases {
		if got := list(t, h, query); !slices.Equal(got, want) {
			t.Errorf("%q → %v, want %v", query, got, want)
		}
	}
}

func TestRemovedModelsLeaveListButKeepDetail(t *testing.T) {
	ctx := context.Background()
	pool := seed(t, explorerCatalog()...)
	h := router(dbgen.New(pool))

	// beta-stt katalogdan çıkarılır.
	v, _ := registry.NewValidator()
	var cat registry.Catalog
	for _, s := range explorerCatalog() {
		if s.key == "beta-stt" {
			continue
		}
		e, _ := v.Parse(s.key+".yaml", []byte(s.yaml()))
		cat.Entries = append(cat.Entries, e)
	}
	if _, err := registry.Sync(ctx, pool, cat); err != nil {
		t.Fatal(err)
	}

	if got := list(t, h, ""); slices.Contains(got, "beta-stt") {
		t.Errorf("kaldırılan model listede: %v", got)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/models/beta-stt", nil))
	var body struct {
		Data apigen.ModelDetail `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status=%d err=%v", rec.Code, err)
	}
	d := body.Data
	if d.CatalogStatus != apigen.CatalogRemoved || len(d.Versions) != 2 ||
		d.Versions[0].CatalogStatus != apigen.CatalogRemoved || d.Versions[1].LanguagesSource == nil {
		t.Errorf("ayrıntı = %+v", d)
	}
}
