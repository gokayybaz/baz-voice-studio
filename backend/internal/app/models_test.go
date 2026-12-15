package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
)

type fakeModels struct {
	models   []dbgen.ListCatalogModelsRow
	versions []dbgen.ListActiveVersionsForModelsRow
	detail   *dbgen.Model
	detailV  []dbgen.ModelVersion
	hubs     []dbgen.ListHubChecksForModelRow
	dls      []dbgen.ModelDownloadsView
	installs []dbgen.ModelInstallationsView
	accepted *dbgen.GetLicenseAcceptanceRow
	removed  bool // AcceptLicense finds no active model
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

func (f *fakeModels) ListHubChecksForModel(context.Context, uuid.UUID) ([]dbgen.ListHubChecksForModelRow, error) {
	if f.hubs == nil {
		return []dbgen.ListHubChecksForModelRow{}, f.err
	}
	return f.hubs, f.err
}

func (f *fakeModels) GetLicenseAcceptance(context.Context, uuid.UUID) (dbgen.GetLicenseAcceptanceRow, error) {
	if f.accepted == nil {
		return dbgen.GetLicenseAcceptanceRow{}, pgx.ErrNoRows
	}
	return *f.accepted, f.err
}

func (f *fakeModels) AcceptLicense(context.Context, string) (dbgen.AcceptLicenseRow, error) {
	if f.err != nil {
		return dbgen.AcceptLicenseRow{}, f.err
	}
	if f.removed {
		return dbgen.AcceptLicenseRow{}, pgx.ErrNoRows
	}
	a := dbgen.GetLicenseAcceptanceRow{
		LicenseID: "LicenseRef-CPML", LicenseName: "Coqui Public Model License 1.0.0",
		LicenseUrl: "https://coqui.ai/cpml", AcceptedAt: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC),
	}
	f.accepted = &a
	return dbgen.AcceptLicenseRow(a), nil
}

func (f *fakeModels) RevokeLicense(context.Context, string) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	n := int64(0)
	if f.accepted != nil {
		n = 1
	}
	f.accepted = nil
	return n, nil
}

func (f *fakeModels) ListInstallationsForModel(context.Context, uuid.UUID) ([]dbgen.ModelInstallationsView, error) {
	return f.installs, f.err
}

func (f *fakeModels) ListDownloadsForModel(context.Context, uuid.UUID) ([]dbgen.ModelDownloadsView, error) {
	if f.dls == nil {
		return []dbgen.ModelDownloadsView{}, f.err
	}
	return f.dls, f.err
}

var (
	modelID      = uuid.MustParse("01a27121-0000-7000-8000-0000000000aa")
	v2ID         = uuid.MustParse("01a27121-0000-7000-8000-0000000000bb")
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
				ID:      v2ID,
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

func ptr[T any](v T) *T { return &v }

type modelsHubFunc func(ctx context.Context, id uuid.UUID) error

func (f modelsHubFunc) CheckHub(ctx context.Context, id uuid.UUID) error { return f(ctx, id) }

func TestModelDetailIncludesHubCheck(t *testing.T) {
	store := sampleModels()
	checked := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	store.hubs = []dbgen.ListHubChecksForModelRow{{
		ModelVersionID: v2ID, Version: "v2.0",
		Status:        ptr("mismatch"),
		CheckedAt:     pgtype.Timestamptz{Time: checked, Valid: true},
		Issues:        json.RawMessage(`[{"path":"model.pth","kind":"size_mismatch","catalog_size":1,"hub_size":2}]`),
		Gated:         ptr("manual"),
		Downloads:     ptr(int64(4_334_955)),
		HubLicense:    ptr("other"),
		LastAttemptAt: checked.Add(time.Hour),
		LastError:     ptr("hub HTTP 429: Too many requests"),
	}}
	rec := serve(t, Deps{Models: store}, "/models/xtts-v2")
	body := rec.Body.String()
	for _, want := range []string{`"status":"mismatch"`, `"kind":"size_mismatch"`, `"gated":"manual"`,
		`"last_error":"hub HTTP 429`, `"stale":false`, `"license":"other"`} {
		if !strings.Contains(body, want) {
			t.Errorf("yanıtta %s yok: %s", want, body)
		}
	}
	// "other" katalogla karşılaştırılamaz: alan yazılmaz.
	if strings.Contains(body, "license_matches") {
		t.Errorf("karşılaştırılamayan lisans için license_matches yazıldı")
	}
	// Kontrol edilmemiş sürüm (v1.0): hub alanı yok.
	if strings.Count(body, `"hub":`) != 1 {
		t.Errorf("hub sayısı = %d", strings.Count(body, `"hub":`))
	}

	// Yalnızca başarısız deneme: durum yok, hata var — yine sözleşmeye uyar.
	store.hubs = []dbgen.ListHubChecksForModelRow{{ModelVersionID: v2ID, Version: "v2.0",
		Issues: json.RawMessage(`[]`), LastAttemptAt: checked, LastError: ptr("ulaşılamadı")}}
	if rec = serve(t, Deps{Models: store}, "/models/xtts-v2"); strings.Contains(rec.Body.String(), `"status":`) {
		t.Errorf("tamamlanmamış kontrolde durum yazıldı: %s", rec.Body.String())
	}
}

func TestModelHubCheckRoute(t *testing.T) {
	store := sampleModels()
	var checked []uuid.UUID
	hub := modelsHubFunc(func(_ context.Context, id uuid.UUID) error {
		checked = append(checked, id)
		store.hubs = []dbgen.ListHubChecksForModelRow{{ModelVersionID: v2ID, Version: "v2.0",
			Status: ptr("verified"), CheckedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			Issues: json.RawMessage(`[]`), LastAttemptAt: time.Now()}}
		return nil
	})

	rec := serveMethod(t, Deps{Models: store, ModelHub: hub}, http.MethodPost, "/models/xtts-v2/hub-check")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"verified"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(checked) != 1 || checked[0] != modelID {
		t.Errorf("kontrol edilen = %v", checked)
	}

	// Olmayan model: kontrol çalışmaz.
	rec = serveMethod(t, Deps{Models: store, ModelHub: hub}, http.MethodPost, "/models/yok/hub-check")
	if rec.Code != http.StatusNotFound || len(checked) != 1 {
		t.Errorf("olmayan model: status=%d, kontrol=%d", rec.Code, len(checked))
	}

	// Kayıt yazılamazsa 503, iç hata metni sızmaz.
	failing := modelsHubFunc(func(context.Context, uuid.UUID) error { return errors.New("gizli ayrıntı") })
	rec = serveMethod(t, Deps{Models: store, ModelHub: failing}, http.MethodPost, "/models/xtts-v2/hub-check")
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "gizli") {
		t.Errorf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Denetleyici yoksa uç bağlanmaz; GET ile çağrılamaz.
	if rec = serveMethod(t, Deps{Models: store}, http.MethodPost, "/models/xtts-v2/hub-check"); rec.Code == http.StatusOK {
		t.Errorf("denetleyici olmadan uç bağlandı")
	}
	// GET sözleşmede yok: doğrulayıcı olmadan, doğrudan çağrılır.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8410/api/v1/models/xtts-v2/hub-check", nil)
	raw := httptest.NewRecorder()
	New(testConfig(t), slog.New(slog.DiscardHandler), Deps{Models: store, ModelHub: hub}).Handler().ServeHTTP(raw, req)
	if raw.Code != http.StatusMethodNotAllowed || len(checked) != 1 {
		t.Errorf("GET: status=%d, kontrol=%d", raw.Code, len(checked))
	}
}
