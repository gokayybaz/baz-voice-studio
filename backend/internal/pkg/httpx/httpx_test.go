package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/requestid"
)

func newRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	return r.WithContext(requestid.WithContext(r.Context(), "req-123"))
}

func TestWriteData(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteData(rec, newRequest(), http.StatusCreated, map[string]string{"name": "Ses"})

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}

	var body struct {
		Data map[string]string `json:"data"`
		Meta Meta              `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data["name"] != "Ses" || body.Meta.RequestID != "req-123" {
		t.Errorf("body = %+v", body)
	}
}

func TestWriteErrorAPIError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	rec := httptest.NewRecorder()

	WriteError(rec, newRequest(), logger, apierror.Validation(map[string]string{"name": "zorunlu"}))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d", rec.Code)
	}
	var body ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != apierror.CodeValidationFailed || body.Error.RequestID != "req-123" {
		t.Errorf("error = %+v", body.Error)
	}
	if body.Error.Details == nil {
		t.Error("details bekleniyordu")
	}
	if logs.Len() != 0 {
		t.Errorf("4xx hataları loglanmamalı: %s", logs.String())
	}
}

func TestWriteErrorHidesInternalCause(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	rec := httptest.NewRecorder()

	WriteError(rec, newRequest(), logger, errors.New("pq: password authentication failed"))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Errorf("iç hata istemciye sızdı: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"code":"INTERNAL"`) {
		t.Errorf("INTERNAL kodu bekleniyordu: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "password authentication failed") || !strings.Contains(logs.String(), "req-123") {
		t.Errorf("iç hata request_id ile loglanmalı: %s", logs.String())
	}
}
