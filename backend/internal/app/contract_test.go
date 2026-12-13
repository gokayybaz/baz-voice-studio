package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/contracttest"
)

const publicContract = "../../../contracts/openapi.yaml"

func TestHealthResponsesMatchContract(t *testing.T) {
	v := contracttest.Load(t, publicContract)
	cfg, err := config.Load(map[string]string{"BAZ_ENV": "test"})
	if err != nil {
		t.Fatal(err)
	}
	ok := PingFunc(func(context.Context) error { return nil })
	fail := PingFunc(func(context.Context) error { return errors.New("bağlantı reddedildi") })
	slow := PingFunc(func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() })

	cases := map[string]struct {
		deps       Deps
		wantStatus int
		wantBody   string
	}{
		"bağımlılık yok": {Deps{}, http.StatusOK, `"status":"ok"`},
		"hepsi sağlıklı": {Deps{DB: ok, Redis: ok, Worker: ok, Engine: ok}, http.StatusOK, `"status":"ok"`},
		"engine kapalı":  {Deps{DB: ok, Redis: ok, Engine: fail}, http.StatusOK, `"status":"degraded"`},
		"veritabanı yok": {Deps{DB: fail, Redis: ok}, http.StatusServiceUnavailable, `"status":"down"`},
		"zaman aşımı":    {Deps{DB: ok, Engine: slow}, http.StatusOK, `"error":"zaman aşımı"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8410/api/v1/system/health", nil)
			req.Header.Set("X-Request-ID", "contract-test.1")
			rec := httptest.NewRecorder()
			New(cfg, slog.New(slog.DiscardHandler), tc.deps).Handler().ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus || !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if err := v.Validate(req, rec.Code, rec.Header(), rec.Body.Bytes()); err != nil {
				t.Fatalf("yanıt sözleşmeye uymuyor: %v\n%s", err, rec.Body.String())
			}
		})
	}
}

func TestContractRejectsUndocumentedFields(t *testing.T) {
	v := contracttest.Load(t, publicContract)
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8410/api/v1/system/health", nil)
	body := `{"data":{"status":"ok","service":"baz-api","version":"0.1.0","commit":"x",` +
		`"started_at":"2026-01-01T00:00:00Z","uptime_seconds":1,"checks":[],"extra":1},` +
		`"meta":{"request_id":"a"}}`
	header := http.Header{"Content-Type": []string{"application/json; charset=utf-8"}}
	err := v.Validate(req, http.StatusOK, header, []byte(body))
	if err == nil || !strings.Contains(err.Error(), "extra") {
		t.Fatalf("belgelenmemiş alan reddedilmeli, alınan: %v", err)
	}
}
