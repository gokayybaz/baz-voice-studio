package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/download"
)

var dlID = uuid.MustParse("01a27121-0000-7000-8000-0000000000d1")

func sampleDownload(status string) dbgen.ModelDownloadsView {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	d := dbgen.ModelDownloadsView{
		ID: dlID, ModelVersionID: v2ID, ModelID: modelID, Status: status, Attempt: 1,
		SourceRepository: "coqui/XTTS-v2", SourceRevision: strings.Repeat("a", 40),
		Files:      json.RawMessage(`[{"path":"config.json","size_bytes":10},{"path":"model.pth","size_bytes":990}]`),
		StorageDir: "models/downloads/" + dlID.String(), BytesTotal: 1000, BytesDone: 250,
		CreatedAt: now, UpdatedAt: now, ModelKey: "xtts-v2", ModelName: "XTTS-v2", Version: "v2.0",
	}
	if status == download.StatusDownloading {
		speed, file := int64(1_000_000), "model.pth"
		d.SpeedBps, d.CurrentFile = &speed, &file
		d.StartedAt = pgtype.Timestamptz{Time: now, Valid: true}
	}
	if status == download.StatusFailed {
		d.Error = ptr("model.pth: boyut uyuşmuyor")
	}
	return d
}

type fakeDownloads struct {
	d     dbgen.ModelDownloadsView
	err   error
	calls []string
}

func (f *fakeDownloads) result(call string) (dbgen.ModelDownloadsView, error) {
	f.calls = append(f.calls, call)
	return f.d, f.err
}
func (f *fakeDownloads) Get(context.Context, uuid.UUID) (dbgen.ModelDownloadsView, error) {
	return f.result("get")
}
func (f *fakeDownloads) List(_ context.Context, all bool) ([]dbgen.ModelDownloadsView, error) {
	f.calls = append(f.calls, map[bool]string{true: "list-all", false: "list"}[all])
	return []dbgen.ModelDownloadsView{f.d}, f.err
}
func (f *fakeDownloads) Start(_ context.Context, key, version string) (dbgen.ModelDownloadsView, error) {
	return f.result("start " + key + " " + version)
}
func (f *fakeDownloads) Pause(context.Context, uuid.UUID) (dbgen.ModelDownloadsView, error) {
	return f.result("pause")
}
func (f *fakeDownloads) Resume(context.Context, uuid.UUID) (dbgen.ModelDownloadsView, error) {
	return f.result("resume")
}
func (f *fakeDownloads) Verify(context.Context, uuid.UUID) (dbgen.ModelDownloadsView, error) {
	return f.result("verify")
}
func (f *fakeDownloads) Cancel(context.Context, uuid.UUID) (dbgen.ModelDownloadsView, error) {
	return f.result("cancel")
}
func (f *fakeDownloads) Delete(context.Context, uuid.UUID) error {
	f.calls = append(f.calls, "delete")
	return f.err
}

func TestDownloadRoutesMatchContract(t *testing.T) {
	base := "/downloads/" + dlID.String()
	cases := []struct {
		method, path, call string
		status             int
		body               []string
	}{
		{http.MethodPost, "/models/xtts-v2/versions/v2.0/download", "start xtts-v2 v2.0", http.StatusAccepted,
			[]string{`"status":"downloading"`, `"speed_bps":1000000`, `"current_file":"model.pth"`, `"files_total":2`}},
		{http.MethodGet, "/downloads", "list", http.StatusOK, []string{`"model_key":"xtts-v2"`}},
		{http.MethodGet, "/downloads?include_cancelled=true", "list-all", http.StatusOK, nil},
		{http.MethodGet, base, "get", http.StatusOK, []string{`"bytes_done":250`}},
		{http.MethodPost, base + "/pause", "pause", http.StatusOK, nil},
		{http.MethodPost, base + "/resume", "resume", http.StatusOK, nil},
		{http.MethodPost, base + "/verify", "verify", http.StatusOK, nil},
		{http.MethodPost, base + "/cancel", "cancel", http.StatusOK, nil},
		{http.MethodDelete, base, "delete", http.StatusNoContent, nil},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			svc := &fakeDownloads{d: sampleDownload(download.StatusDownloading)}
			rec := serveMethod(t, Deps{Models: sampleModels(), Downloads: svc}, tc.method, tc.path)
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if len(svc.calls) != 1 || svc.calls[0] != tc.call {
				t.Fatalf("çağrılar = %v", svc.calls)
			}
			for _, want := range tc.body {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("gövdede %s yok: %s", want, rec.Body.String())
				}
			}
		})
	}
}

func TestDownloadRouteErrors(t *testing.T) {
	cases := map[string]struct {
		err    error
		status int
	}{
		"bulunamadı":        {download.ErrNotFound, http.StatusNotFound},
		"hedef yok":         {download.ErrTargetNotFound, http.StatusNotFound},
		"zaten var":         {download.ErrAlreadyExists, http.StatusConflict},
		"geçersiz durum":    {download.ErrInvalidState, http.StatusConflict},
		"kuyruk yok":        {download.ErrQueueUnavailable, http.StatusServiceUnavailable},
		"lisans kabul yok":  {download.ErrLicenseNotAccepted, http.StatusConflict},
		"zaten kurulu":      {download.ErrAlreadyInstalled, http.StatusConflict},
		"veritabanı hatası": {errors.New("gizli ayrıntı"), http.StatusServiceUnavailable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc := &fakeDownloads{err: tc.err}
			rec := serveMethod(t, Deps{Models: sampleModels(), Downloads: svc}, http.MethodPost, "/downloads/"+dlID.String()+"/resume")
			if rec.Code != tc.status || strings.Contains(rec.Body.String(), "gizli") {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
	// Geçersiz kimlik ve parametre: servis çağrılmaz.
	svc := &fakeDownloads{}
	if rec := serveMethod(t, Deps{Models: sampleModels(), Downloads: svc}, http.MethodGet, "/downloads/olmayan"); rec.Code != http.StatusNotFound {
		t.Errorf("geçersiz kimlik: %d", rec.Code)
	}
	if rec := serveMethod(t, Deps{Models: sampleModels(), Downloads: svc}, http.MethodGet, "/downloads?include_cancelled=belki"); rec.Code != http.StatusBadRequest {
		t.Errorf("geçersiz parametre: %d", rec.Code)
	}
	if len(svc.calls) != 0 {
		t.Errorf("servis çağrıldı: %v", svc.calls)
	}
	// Servis yoksa uçlar bağlanmaz.
	if rec := serveMethod(t, Deps{Models: sampleModels()}, http.MethodPost, "/models/xtts-v2/versions/v2.0/download"); rec.Code == http.StatusAccepted {
		t.Error("servis olmadan indirme ucu bağlandı")
	}
}

func TestModelDetailIncludesDownload(t *testing.T) {
	store := sampleModels()
	store.dls = []dbgen.ModelDownloadsView{sampleDownload(download.StatusFailed)}
	rec := serve(t, Deps{Models: store}, "/models/xtts-v2")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			Versions []struct {
				Version  string `json:"version"`
				Download *struct {
					Status string `json:"status"`
					Error  string `json:"error"`
					Speed  *int64 `json:"speed_bps"`
				} `json:"download"`
			} `json:"versions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, v := range body.Data.Versions {
		switch v.Version {
		case "v2.0":
			if v.Download == nil || v.Download.Status != "failed" || v.Download.Error == "" || v.Download.Speed != nil {
				t.Errorf("v2.0 indirmesi: %+v", v.Download)
			}
		default:
			if v.Download != nil {
				t.Errorf("%s sürümünde indirme olmamalı", v.Version)
			}
		}
	}
}

func TestDownloadLicenseErrorHasOwnCode(t *testing.T) {
	svc := &fakeDownloads{err: download.ErrLicenseNotAccepted}
	rec := serveMethod(t, Deps{Models: sampleModels(), Downloads: svc}, http.MethodPost, "/models/xtts-v2/versions/v2.0/download")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"LICENSE_NOT_ACCEPTED"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLicenseAcceptanceRoutes(t *testing.T) {
	store := sampleModels()
	deps := Deps{Models: store}

	rec := serve(t, deps, "/models/xtts-v2")
	if strings.Contains(rec.Body.String(), "license_acceptance") {
		t.Fatalf("kabul yokken alan dönmemeli: %s", rec.Body.String())
	}
	rec = serveMethod(t, deps, http.MethodPut, "/models/xtts-v2/license-acceptance")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"license_id":"LicenseRef-CPML"`) {
		t.Fatalf("kabul: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = serve(t, deps, "/models/xtts-v2")
	if !strings.Contains(rec.Body.String(), `"license_acceptance":{"accepted_at":"2026-12-15T09:00:00Z"`) {
		t.Fatalf("ayrıntıda kabul yok: %s", rec.Body.String())
	}
	if rec := serveMethod(t, deps, http.MethodDelete, "/models/xtts-v2/license-acceptance"); rec.Code != http.StatusNoContent {
		t.Fatalf("geri alma: %d", rec.Code)
	}
	if store.accepted != nil {
		t.Fatal("kabul geri alınmadı")
	}
	// Kabul yokken geri almak da 204.
	if rec := serveMethod(t, deps, http.MethodDelete, "/models/xtts-v2/license-acceptance"); rec.Code != http.StatusNoContent {
		t.Fatalf("ikinci geri alma: %d", rec.Code)
	}
	if rec := serveMethod(t, deps, http.MethodPut, "/models/olmayan/license-acceptance"); rec.Code != http.StatusNotFound {
		t.Fatalf("olmayan model: %d", rec.Code)
	}
	store.removed = true
	if rec := serveMethod(t, deps, http.MethodPut, "/models/xtts-v2/license-acceptance"); rec.Code != http.StatusConflict {
		t.Fatalf("kaldırılmış model: %d", rec.Code)
	}
	store.removed, store.err = false, errors.New("gizli ayrıntı")
	if rec := serveMethod(t, deps, http.MethodPut, "/models/xtts-v2/license-acceptance"); rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "gizli") {
		t.Fatalf("veritabanı hatası: %d %s", rec.Code, rec.Body.String())
	}
}
