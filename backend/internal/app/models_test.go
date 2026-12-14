package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
)

type fakeModels struct {
	models   []dbgen.ListCatalogModelsRow
	versions []dbgen.ListActiveVersionsForModelsRow
	detail   *dbgen.Model
	detailV  []dbgen.ModelVersion
	err      error

	lastParams dbgen.ListCatalogModelsParams
	listCalls  int
}

func (f *fakeModels) ListCatalogModels(_ context.Context, p dbgen.ListCatalogModelsParams) ([]dbgen.ListCatalogModelsRow, error) {
	f.lastParams = p
	f.listCalls++
	return f.models, f.err
}

func (f *fakeModels) ListActiveVersionsForModels(context.Context, []uuid.UUID) ([]dbgen.ListActiveVersionsForModelsRow, error) {
	return f.versions, f.err
}

func (f *fakeModels) GetCatalogModel(_ context.Context, key string) (dbgen.Model, error) {
	if f.err != nil {
		return dbgen.Model{}, f.err
	}
	if f.detail == nil || f.detail.ModelKey != key {
		return dbgen.Model{}, pgx.ErrNoRows
	}
	return *f.detail, nil
}

func (f *fakeModels) ListModelVersions(context.Context, uuid.UUID) ([]dbgen.ModelVersion, error) {
	return f.detailV, f.err
}

var (
	modelID      = uuid.MustParse("01a27121-0000-7000-8000-0000000000aa")
	licenseSrc   = json.RawMessage(`{"url":"https://huggingface.co/coqui/XTTS-v2","checked_at":"2026-12-14"}`)
	description  = json.RawMessage(`{"tr":"Türkçe açıklama","en":"English description"}`)
	languages    = json.RawMessage(`[{"code":"tr","support":"official"},{"code":"en","support":"official"}]`)
	devices      = json.RawMessage(`{"mps":"untested","mlx":"untested","cuda":"claimed","cpu":"untested"}`)
	revision     = strings.Repeat("a", 40)
	homepage     = "https://huggingface.co/coqui/XTTS-v2"
	parameterCnt = int64(467_000_000)
)

func sampleModels() *fakeModels {
	return &fakeModels{
		models: []dbgen.ListCatalogModelsRow{{
			ID: modelID, ModelKey: "xtts-v2", Name: "XTTS-v2", Provider: "Coqui", Task: "tts",
			Description: description, LicenseID: "LicenseRef-CPML", LicenseName: "Coqui Public Model License 1.0.0",
			LicenseUrl: "https://coqui.ai/cpml", LicenseCommercialUse: "not_allowed", LicenseSource: licenseSrc,
		}},
		versions: []dbgen.ListActiveVersionsForModelsRow{{
			ModelID: modelID, Version: "v2.0", Runtime: "coqui-tts", Languages: languages, Devices: devices,
			Capabilities: []string{"voice_cloning"}, DownloadSizeBytes: 2_086_564_978, ParameterCount: &parameterCnt,
		}},
		detail: &dbgen.Model{
			ID: modelID, ModelKey: "xtts-v2", Name: "XTTS-v2", Provider: "Coqui", Task: "tts",
			Description: description, Homepage: &homepage, LicenseID: "LicenseRef-CPML", LicenseName: "CPML",
			LicenseUrl: "https://coqui.ai/cpml", LicenseCommercialUse: "not_allowed", LicenseSource: licenseSrc,
			Source: "registry", CatalogStatus: "active", CatalogFile: "xtts-v2.yaml", ContentHash: strings.Repeat("0", 64),
			SyncedAt: time.Date(2026, 12, 14, 3, 30, 0, 0, time.UTC),
		},
		detailV: []dbgen.ModelVersion{
			{
				ModelID: modelID, Version: "v1.0", SourceType: "huggingface", SourceRepository: "coqui/XTTS-v1",
				SourceRevision: revision, Files: json.RawMessage(`[{"path":"model.pth","size_bytes":10}]`),
				DownloadSizeBytes: 10, Languages: languages, Devices: devices, Runtime: "coqui-tts",
				CatalogStatus: "removed", // eski sürüm: ayrıntıda durumuyla görünür
			},
			{
				ModelID: modelID, Version: "v2.0", SourceType: "huggingface", SourceRepository: "coqui/XTTS-v2",
				SourceRevision: revision, DownloadSizeBytes: 2_086_564_978, Languages: languages, Devices: devices,
				Files:           json.RawMessage(`[{"path":"model.pth","size_bytes":1867929118,"sha256":"` + strings.Repeat("c", 64) + `"}]`),
				LanguagesSource: licenseSrc, Runtime: "coqui-tts", Capabilities: []string{"voice_cloning"},
				CatalogStatus: "active",
			},
		},
	}
}

func TestModelListMatchesContract(t *testing.T) {
	store := sampleModels()
	rec := serve(t, Deps{Models: store}, "/models")
	body := rec.Body.String()
	for _, want := range []string{`"key":"xtts-v2"`, `"commercial_use":"not_allowed"`, `"checked_at":"2026-12-14"`, `"cuda":"claimed"`} {
		if !strings.Contains(body, want) {
			t.Errorf("yanıtta %s yok: %s", want, body)
		}
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	// Boş sonuç: boş dizi (null değil).
	rec = serve(t, Deps{Models: &fakeModels{models: []dbgen.ListCatalogModelsRow{}}}, "/models?task=vad")
	if !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("boş liste: %s", rec.Body.String())
	}
}

func TestModelListPassesFilters(t *testing.T) {
	store := sampleModels()
	serve(t, Deps{Models: store}, "/models?task=tts&language=TR&language_support=official,community&commercial_use=allowed&q=50%25_x")
	p := store.lastParams
	if *p.Task != "tts" || *p.Language != "tr" || *p.CommercialUse != "allowed" ||
		!slices.Equal(p.LanguageSupport, []string{"official", "community"}) {
		t.Errorf("parametreler = %+v", p)
	}
	// Arama metni LIKE için kaçışlanır: "%" ve "_" joker değil.
	if *p.Q != `50\%\_x` {
		t.Errorf("q = %q", *p.Q)
	}
	if p.Device != nil || len(p.DeviceStatus) != 0 {
		t.Errorf("cihaz filtresi verilmedi ama: %v %v", p.Device, p.DeviceStatus)
	}

	// Cihaz verilip durum verilmezse: yalnızca doğrulanmış veya yazarın iddia ettiği.
	serve(t, Deps{Models: store}, "/models?device=mps")
	if *store.lastParams.Device != "mps" || !slices.Equal(store.lastParams.DeviceStatus, []string{"verified", "claimed"}) {
		t.Errorf("varsayılan cihaz durumu = %v", store.lastParams.DeviceStatus)
	}
	serve(t, Deps{Models: store}, "/models?device=mps&device_status=untested")
	if !slices.Equal(store.lastParams.DeviceStatus, []string{"untested"}) {
		t.Errorf("cihaz durumu = %v", store.lastParams.DeviceStatus)
	}
}

func TestModelListRejectsBadFilters(t *testing.T) {
	cases := map[string]string{
		"task=music":                     "task",
		"language=t":                     "language",
		"language=tr&language_support=x": "language_support",
		"language_support=official":      "language_support",
		"device=npu":                     "device",
		"device_status=verified":         "device_status",
		"commercial_use=maybe":           "commercial_use",
		"q=":                             "q",
		"q=" + strings.Repeat("a", 101):  "q",
		"task=tts&task=stt":              "task",
	}
	for query, field := range cases {
		store := sampleModels()
		rec := serve(t, Deps{Models: store}, "/models?"+query)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"`+field+`":`) {
			t.Errorf("%s: status=%d body=%s", query, rec.Code, rec.Body.String())
		}
		if store.listCalls != 0 {
			t.Errorf("%s: geçersiz filtreyle veritabanı sorgulandı", query)
		}
	}

	// Bozuk yüzde kodlaması: filtre sessizce düşmez, 400 döner.
	store := sampleModels()
	rec := serve(t, Deps{Models: store}, "/models?q=100%")
	if rec.Code != http.StatusBadRequest || store.listCalls != 0 {
		t.Errorf("bozuk kodlama: status=%d", rec.Code)
	}

	// Birden çok sorun tek yanıtta.
	rec = serve(t, Deps{Models: sampleModels()}, "/models?task=x&device=y")
	if b := rec.Body.String(); !strings.Contains(b, `"task":`) || !strings.Contains(b, `"device":`) {
		t.Errorf("bütün sorunlar raporlanmadı: %s", b)
	}
}

func TestModelDetailMatchesContract(t *testing.T) {
	rec := serve(t, Deps{Models: sampleModels()}, "/models/xtts-v2")
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, body)
	}
	for _, want := range []string{`"catalog_status":"removed"`, `"revision":"` + revision, `"homepage":`, `"catalog_file":"xtts-v2.yaml"`} {
		if !strings.Contains(body, want) {
			t.Errorf("yanıtta %s yok", want)
		}
	}
	// v1.0'ın dil kaynağı yok: alan hiç yazılmaz (uydurulmaz).
	if strings.Count(body, `"languages_source"`) != 1 {
		t.Errorf("languages_source sayısı = %d", strings.Count(body, `"languages_source"`))
	}
}

func TestModelDetailNotFoundAndUnavailable(t *testing.T) {
	for _, path := range []string{"/models/yok", "/models/Büyük_Harf"} {
		rec := serve(t, Deps{Models: sampleModels()}, path)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "NOT_FOUND") {
			t.Errorf("%s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}

	down := &fakeModels{err: errors.New("bağlantı reddedildi")}
	for _, path := range []string{"/models", "/models/xtts-v2"} {
		rec := serve(t, Deps{Models: down}, path)
		if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "reddedildi") {
			t.Errorf("%s: status=%d body=%s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestModelRoutesNeedStore(t *testing.T) {
	rec := serve(t, Deps{}, "/models")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("depo olmadan /models bağlanmamalı: %d", rec.Code)
	}
}
