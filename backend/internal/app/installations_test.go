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
	"github.com/gokayybaz/baz-voice-studio/backend/internal/install"
)

var instID = uuid.MustParse("01a27121-0000-7000-8000-0000000000e1")

func sampleInstallation(status string) dbgen.ModelInstallationsView {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	i := dbgen.ModelInstallationsView{
		ID: instID, ModelVersionID: v2ID, ModelID: modelID, Status: status, Attempt: 1, Runtime: "coqui-tts",
		SourceRevision: strings.Repeat("a", 40), Files: json.RawMessage(`[]`),
		ModelDir: "models/installed/" + instID.String(), EnvDir: "models/environments/" + instID.String(),
		CreatedAt: now, UpdatedAt: now, ModelKey: "xtts-v2", ModelName: "XTTS-v2", Version: "v2.0",
	}
	phase := install.PhaseSmoke
	i.Phase = &phase // shown only while installing
	switch status {
	case install.StatusInstalled:
		py := "3.12.13"
		i.PythonVersion = &py
		i.Packages = []byte(`[{"name":"torch","version":"2.15.0"}]`)
		i.SmokeTest = []byte(`{"ok":true,"python":"3.12.13","devices":{"mps":true},"checks":[{"name":"imports","ok":true,"detail":"ok"}]}`)
		i.InstalledAt = pgtype.Timestamptz{Time: now, Valid: true}
	case install.StatusFailed:
		i.Error = ptr("duman testi geçmedi")
	}
	return i
}

type fakeInstalls struct {
	i     dbgen.ModelInstallationsView
	err   error
	calls []string
}

func (f *fakeInstalls) result(call string) (dbgen.ModelInstallationsView, error) {
	f.calls = append(f.calls, call)
	return f.i, f.err
}
func (f *fakeInstalls) Get(context.Context, uuid.UUID) (dbgen.ModelInstallationsView, error) {
	return f.result("get")
}
func (f *fakeInstalls) List(context.Context) ([]dbgen.ModelInstallationsView, error) {
	f.calls = append(f.calls, "list")
	return []dbgen.ModelInstallationsView{f.i}, f.err
}
func (f *fakeInstalls) Start(_ context.Context, key, version string) (dbgen.ModelInstallationsView, error) {
	return f.result("start " + key + " " + version)
}
func (f *fakeInstalls) Retry(context.Context, uuid.UUID) (dbgen.ModelInstallationsView, error) {
	return f.result("retry")
}
func (f *fakeInstalls) Remove(context.Context, uuid.UUID) error {
	f.calls = append(f.calls, "remove")
	return f.err
}

func TestInstallationRoutesMatchContract(t *testing.T) {
	base := "/installations/" + instID.String()
	cases := []struct {
		method, path, call, status string
		code                       int
		body                       []string
		absent                     []string
	}{
		{http.MethodPost, "/models/xtts-v2/versions/v2.0/install", "start xtts-v2 v2.0", install.StatusInstalling, http.StatusAccepted,
			[]string{`"status":"installing"`, `"phase":"smoke"`, `"runtime":"coqui-tts"`}, nil},
		{http.MethodGet, "/installations", "list", install.StatusInstalled, http.StatusOK,
			[]string{`"python_version":"3.12.13"`, `"packages":[{"name":"torch","version":"2.15.0"}]`, `"devices":{"mps":true}`, `"installed_at"`},
			[]string{`"phase"`}},
		{http.MethodGet, base, "get", install.StatusFailed, http.StatusOK, []string{`"error":"duman testi geçmedi"`}, []string{`"phase"`}},
		{http.MethodPost, base + "/retry", "retry", install.StatusPending, http.StatusOK, nil, nil},
		{http.MethodDelete, base, "remove", install.StatusInstalled, http.StatusNoContent, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			svc := &fakeInstalls{i: sampleInstallation(tc.status)}
			rec := serveMethod(t, Deps{Models: sampleModels(), Installations: svc}, tc.method, tc.path)
			if rec.Code != tc.code {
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
			for _, no := range tc.absent {
				if strings.Contains(rec.Body.String(), no) {
					t.Errorf("gövdede %s olmamalı: %s", no, rec.Body.String())
				}
			}
		})
	}
}

func TestInstallationRouteErrors(t *testing.T) {
	cases := map[string]struct {
		err    error
		status int
		code   string
	}{
		"bulunamadı":        {install.ErrNotFound, http.StatusNotFound, "NOT_FOUND"},
		"hedef yok":         {install.ErrTargetNotFound, http.StatusNotFound, "NOT_FOUND"},
		"indirme yok":       {install.ErrNotDownloaded, http.StatusConflict, "DOWNLOAD_REQUIRED"},
		"zaten var":         {install.ErrAlreadyExists, http.StatusConflict, "CONFLICT"},
		"geçersiz durum":    {install.ErrInvalidState, http.StatusConflict, "CONFLICT"},
		"runtime yok":       {install.ErrRuntimeMissing, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE"},
		"kuyruk yok":        {install.ErrQueueUnavailable, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE"},
		"veritabanı hatası": {errors.New("gizli ayrıntı"), http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc := &fakeInstalls{err: tc.err}
			rec := serveMethod(t, Deps{Models: sampleModels(), Installations: svc}, http.MethodPost, "/models/xtts-v2/versions/v2.0/install")
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), `"code":"`+tc.code+`"`) || strings.Contains(rec.Body.String(), "gizli") {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
	svc := &fakeInstalls{}
	if rec := serveMethod(t, Deps{Models: sampleModels(), Installations: svc}, http.MethodGet, "/installations/olmayan"); rec.Code != http.StatusNotFound {
		t.Errorf("geçersiz kimlik: %d", rec.Code)
	}
	if rec := serveMethod(t, Deps{Models: sampleModels(), Installations: svc}, http.MethodPost, "/models/XTTS/versions/v2.0/install"); rec.Code != http.StatusNotFound {
		t.Errorf("geçersiz anahtar: %d", rec.Code)
	}
	if len(svc.calls) != 0 {
		t.Errorf("servis çağrıldı: %v", svc.calls)
	}
	if rec := serveMethod(t, Deps{Models: sampleModels()}, http.MethodPost, "/models/xtts-v2/versions/v2.0/install"); rec.Code == http.StatusAccepted {
		t.Error("servis olmadan kurulum ucu bağlandı")
	}
}

func TestModelDetailIncludesInstallation(t *testing.T) {
	store := sampleModels()
	store.installs = []dbgen.ModelInstallationsView{sampleInstallation(install.StatusInstalled)}
	rec := serve(t, Deps{Models: store}, "/models/xtts-v2")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			Versions []struct {
				Version      string `json:"version"`
				Installation *struct {
					Status string `json:"status"`
				} `json:"installation"`
			} `json:"versions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, v := range body.Data.Versions {
		if (v.Version == "v2.0") != (v.Installation != nil) {
			t.Errorf("%s kurulumu: %+v", v.Version, v.Installation)
		}
		if v.Installation != nil && v.Installation.Status != "installed" {
			t.Errorf("durum: %s", v.Installation.Status)
		}
	}
}
