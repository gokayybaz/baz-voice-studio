package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/contracttest"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine/enginegen"
)

const testToken = "0123456789abcdef0123456789abcdef0123456789abcdef"

// sampleHealth mirrors a real engine response on Apple Silicon. It is checked
// against the contract below, so the fake server cannot drift from the engine.
const sampleHealth = `{"data":{"status":"ok","service":"baz-ai-engine","version":"0.1.0","python":"3.12.13",
"started_at":"2026-12-13T19:26:20.350160Z","uptime_seconds":3,
"devices":{"preferred":"mps","backends":[
 {"backend":"mps","available":true,"verified_by":"platform","reason":null},
 {"backend":"cuda","available":false,"verified_by":"platform","reason":"macOS'ta CUDA desteklenmez"},
 {"backend":"cpu","available":true,"verified_by":"platform","reason":null}]},
"hardware":{"os":"Darwin","os_version":"27.2.1","machine":"arm64","native_arm64":true,"cpu_model":"Apple M4 Pro",
 "cpu_physical_cores":12,"cpu_logical_cores":12,"performance_cores":8,"efficiency_cores":4,
 "total_memory_bytes":25769803776,"unified_memory":true,
 "gpus":[{"name":"Apple M4 Pro","vendor":"Apple","cores":16,"memory_bytes":null,"metal_family":"metal4"}]},
"runtimes":[]},"meta":{"request_id":"abc"}}`

func TestSampleHealthMatchesEngineContract(t *testing.T) {
	v := contracttest.Load(t, "../../../contracts/engine.openapi.yaml")
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8420/v1/health", nil)
	header := http.Header{"Content-Type": []string{"application/json"}}
	if err := v.Validate(req, http.StatusOK, header, []byte(sampleHealth)); err != nil {
		t.Fatalf("örnek yanıt engine sözleşmesine uymuyor: %v", err)
	}
}

func fakeEngine(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv.URL + "/v1"
}

func TestHealthSendsTokenAndDecodesResponse(t *testing.T) {
	var gotAuth, gotPath string
	url := fakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleHealth))
	})
	c, err := NewClient(url, testToken)
	if err != nil {
		t.Fatal(err)
	}
	h, err := c.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer "+testToken || gotPath != "/v1/health" {
		t.Errorf("istek yanlış: auth=%q path=%q", gotAuth, gotPath)
	}
	if h.Devices.Preferred != enginegen.Mps || h.Hardware.Gpus[0].MemoryBytes != nil || *h.Hardware.PerformanceCores != 8 {
		t.Errorf("yanıt yanlış çözüldü: %+v", h)
	}
}

func TestHealthErrors(t *testing.T) {
	t.Run("token yok", func(t *testing.T) {
		var called atomic.Bool
		url := fakeEngine(t, func(http.ResponseWriter, *http.Request) { called.Store(true) })
		c, _ := NewClient(url, "")
		if err := c.Ping(context.Background()); !errors.Is(err, ErrNoToken) {
			t.Fatalf("ErrNoToken bekleniyordu: %v", err)
		}
		if called.Load() {
			t.Error("token yokken istek gönderilmemeli")
		}
	})
	t.Run("token reddedildi", func(t *testing.T) {
		url := fakeEngine(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHORIZED","message":"x","request_id":"a"}}`))
		})
		c, _ := NewClient(url, testToken)
		if err := c.Ping(context.Background()); !errors.Is(err, ErrUnauthorized) {
			t.Fatalf("ErrUnauthorized bekleniyordu: %v", err)
		}
	})
	t.Run("sunucu hatası", func(t *testing.T) {
		url := fakeEngine(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
		c, _ := NewClient(url, testToken)
		if err := c.Ping(context.Background()); err == nil || !strings.Contains(err.Error(), "500") {
			t.Fatalf("HTTP 500 hatası bekleniyordu: %v", err)
		}
	})
	t.Run("yönlendirme izlenmez", func(t *testing.T) {
		var leaked atomic.Bool
		other := fakeEngine(t, func(_ http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				leaked.Store(true)
			}
		})
		url := fakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other+"/health", http.StatusFound)
		})
		c, _ := NewClient(url, testToken)
		if err := c.Ping(context.Background()); err == nil {
			t.Fatal("yönlendirme hata olarak dönmeli")
		}
		if leaked.Load() {
			t.Fatal("token yönlendirilen adrese gönderilmemeli")
		}
	})
	t.Run("engine kapalı", func(t *testing.T) {
		c, _ := NewClient("http://127.0.0.1:1/v1", testToken)
		if err := c.Ping(context.Background()); err == nil || strings.Contains(err.Error(), testToken) {
			t.Fatalf("bağlantı hatası bekleniyordu ve token görünmemeli: %v", err)
		}
	})
}
