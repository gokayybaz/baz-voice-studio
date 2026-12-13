package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
)

func testApp(t *testing.T) *App {
	t.Helper()
	cfg, err := config.Load(map[string]string{"BAZ_ENV": "test", "BAZ_API_SHUTDOWN_TIMEOUT": "2s"})
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, slog.New(slog.DiscardHandler))
}

func TestHealthEndpoint(t *testing.T) {
	rec := httptest.NewRecorder()
	testApp(t).Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			Status  string `json:"status"`
			Service string `json:"service"`
			Checks  []any  `json:"checks"`
		} `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Status != "ok" || body.Data.Service != "baz-api" || body.Data.Checks == nil {
		t.Errorf("data = %+v", body.Data)
	}
	if body.Meta.RequestID == "" || body.Meta.RequestID != rec.Header().Get("X-Request-ID") {
		t.Errorf("request_id meta ve başlıkta aynı olmalı: %q / %q", body.Meta.RequestID, rec.Header().Get("X-Request-ID"))
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("güvenlik başlıkları eksik")
	}
}

func TestUnknownRouteAndMethodReturnStandardErrors(t *testing.T) {
	a := testApp(t)
	cases := []struct {
		method, path string
		status       int
		code         string
	}{
		{http.MethodGet, "/api/v1/yok", http.StatusNotFound, "NOT_FOUND"},
		{http.MethodPost, "/api/v1/system/health", http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))

		var body struct {
			Error struct {
				Code      string `json:"code"`
				Message   string `json:"message"`
				RequestID string `json:"request_id"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s %s: JSON değil: %s", tc.method, tc.path, rec.Body.String())
		}
		if rec.Code != tc.status || body.Error.Code != tc.code || body.Error.Message == "" || body.Error.RequestID == "" {
			t.Errorf("%s %s: %d %+v", tc.method, tc.path, rec.Code, body.Error)
		}
	}
}

func TestRunServesAndShutsDownGracefully(t *testing.T) {
	a := testApp(t)
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx, ln) }()

	url := "http://" + ln.Addr().String() + "/api/v1/system/health"
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("istek başarısız: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run hata döndü: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("sunucu zamanında kapanmadı")
	}

	if resp, err := http.DefaultClient.Do(req.Clone(context.Background())); err == nil {
		_ = resp.Body.Close()
		t.Error("kapatmadan sonra bağlantı reddedilmeli")
	}
}
