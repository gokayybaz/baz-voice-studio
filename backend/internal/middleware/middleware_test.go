package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/requestid"
)

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestRequestIDGeneratesWhenMissing(t *testing.T) {
	var seen string
	h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = requestid.FromContext(r.Context())
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if len(seen) != 32 {
		t.Errorf("32 karakterlik hex ID bekleniyordu, got %q", seen)
	}
	if rec.Header().Get(requestid.Header) != seen {
		t.Error("yanıt başlığı bağlamdaki ID ile aynı olmalı")
	}
}

func TestRequestIDReusesValidAndReplacesInvalid(t *testing.T) {
	cases := map[string]bool{
		"client-abc.123":        true,
		"bad id with spaces":    false,
		"<script>":              false,
		strings.Repeat("a", 65): false,
	}
	for incoming, reuse := range cases {
		var seen string
		h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			seen = requestid.FromContext(r.Context())
		}))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(requestid.Header, incoming)
		h.ServeHTTP(httptest.NewRecorder(), req)

		if (seen == incoming) != reuse {
			t.Errorf("incoming %q: seen %q, reuse beklenen %v", incoming, seen, reuse)
		}
	}
}

func TestRecovererReturnsStandardError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := RequestID(Recoverer(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("beklenmeyen durum")
	})))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"code":"INTERNAL"`) {
		t.Errorf("body = %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "beklenmeyen durum") {
		t.Error("panic değeri istemciye sızmamalı")
	}
	if !strings.Contains(logs.String(), "beklenmeyen durum") || !strings.Contains(logs.String(), "stack") {
		t.Errorf("panic ve stack loglanmalı: %s", logs.String())
	}
}

func TestRecovererRepanicsAbortHandler(t *testing.T) {
	h := Recoverer(discardLogger())(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler { //nolint:errorlint // Identity check is intended.
			t.Errorf("ErrAbortHandler yeniden fırlatılmalı, got %v", rec)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestAccessLogRecordsStatus(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := RequestID(AccessLog(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/v1/x", nil))

	out := logs.String()
	for _, want := range []string{"status=418", "method=POST", "path=/api/v1/x", "request_id="} {
		if !strings.Contains(out, want) {
			t.Errorf("log %q içermeli: %s", want, out)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	SecurityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	want := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "no-referrer",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestCORSAllowsOnlyConfiguredOrigins(t *testing.T) {
	h := CORS([]string{"http://localhost:3410"})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	preflight := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/system/health", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	allowed := preflight("http://localhost:3410")
	if got := allowed.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3410" {
		t.Errorf("izinli origin için Allow-Origin = %q", got)
	}
	if got := allowed.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("Allow-Credentials = %q", got)
	}

	denied := preflight("http://evil.example")
	if got := denied.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("izinsiz origin için Allow-Origin boş olmalı, got %q", got)
	}
}
