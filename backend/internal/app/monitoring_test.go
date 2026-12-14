package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/contracttest"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine/enginegen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/events"
)

// fakeFeed is a ResourceFeed that hands out snapshots on demand.
type fakeFeed struct {
	latest *apigen.Resources
	ch     chan apigen.Resources
}

func (f *fakeFeed) Latest() (apigen.Resources, bool) {
	if f.latest == nil {
		return apigen.Resources{}, false
	}
	return *f.latest, true
}
func (f *fakeFeed) Subscribe() (<-chan apigen.Resources, func()) { return f.ch, func() {} }

func sampleResources() apigen.Resources {
	pct := 12.5
	phys := 12
	pressure := apigen.MemoryPressureNormal
	return apigen.Resources{
		MeasuredAt: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC), SampleIntervalMs: 2000,
		Cpu: apigen.CpuStats{UsagePercent: &pct, LogicalCores: 12, PhysicalCores: &phys, Model: "Apple M4 Pro",
			LoadAverage: &apigen.LoadAverage{One: 2.1, Five: 1.8, Fifteen: 1.5}},
		Memory: apigen.MemoryStats{TotalBytes: 100, UsedBytes: 60, AvailableBytes: 40, UsedPercent: 60,
			SwapTotalBytes: 10, SwapUsedBytes: 1, Pressure: &pressure},
		Disk: &apigen.DiskStats{Path: "/veri", TotalBytes: 1000, FreeBytes: 400, UsedPercent: 60},
		Gpu:  apigen.GpuStats{},
		Unavailable: []apigen.UnavailableMetric{
			{Metric: "gpu.usage_percent", Reason: "macOS'ta GPU kullanımı yalnızca yönetici yetkisiyle okunabilir."},
		},
	}
}

type engineFunc func(context.Context) (*enginegen.EngineHealth, error)

func (f engineFunc) Health(ctx context.Context) (*enginegen.EngineHealth, error) { return f(ctx) }

func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load(map[string]string{"BAZ_ENV": "test"})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func serve(t *testing.T, deps Deps, path string) *httptest.ResponseRecorder {
	t.Helper()
	return serveMethod(t, deps, http.MethodGet, path)
}

func serveMethod(t *testing.T, deps Deps, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:8410/api/v1"+path, nil)
	rec := httptest.NewRecorder()
	New(testConfig(t), slog.New(slog.DiscardHandler), deps).Handler().ServeHTTP(rec, req)
	v := contracttest.Load(t, publicContract)
	if err := v.Validate(req, rec.Code, rec.Header(), rec.Body.Bytes()); err != nil {
		t.Fatalf("%s yanıtı sözleşmeye uymuyor: %v\n%s", path, err, rec.Body.String())
	}
	return rec
}

func TestResourcesMatchContract(t *testing.T) {
	r := sampleResources()
	rec := serve(t, Deps{Resources: &fakeFeed{latest: &r}}, "/system/resources")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"usage_percent":null`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	// İlk ölçümden önce: uydurma değer yerine 503 + açıklama.
	rec = serve(t, Deps{Resources: &fakeFeed{}}, "/system/resources")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "SERVICE_UNAVAILABLE") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestEngineStatusMatchesContract(t *testing.T) {
	health := &enginegen.EngineHealth{
		Status: "ok", Service: "baz-ai-engine", Version: "0.1.0",
		Devices: enginegen.Devices{Preferred: "mps", Backends: []enginegen.BackendStatus{{Backend: "mps", Available: true, VerifiedBy: "platform"}}},
		Hardware: enginegen.HardwareInfo{Os: "Darwin", OsVersion: "27.2", Machine: "arm64", CpuModel: "Apple M4 Pro",
			TotalMemoryBytes: 1, UnifiedMemory: true, Gpus: []enginegen.GpuInfo{{Name: "Apple M4 Pro"}}},
	}
	cases := map[string]struct {
		reporter engineFunc
		want     string
	}{
		"çalışıyor":    {func(context.Context) (*enginegen.EngineHealth, error) { return health, nil }, `"status":"ok"`},
		"token yok":    {func(context.Context) (*enginegen.EngineHealth, error) { return nil, engine.ErrNoToken }, `"status":"not_configured"`},
		"ulaşılamıyor": {func(context.Context) (*enginegen.EngineHealth, error) { return nil, errors.New("refused") }, `"status":"unreachable"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rec := serve(t, Deps{EngineInfo: tc.reporter}, "/system/engine")
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "refused") {
				t.Fatal("ham hata yanıta sızmamalı")
			}
		})
	}
}

type fakeBus struct{ ch chan events.Event }

func (b fakeBus) Subscribe(context.Context) (*events.Subscription, error) {
	return &events.Subscription{C: b.ch}, nil
}

type failingBus struct{}

func (failingBus) Subscribe(context.Context) (*events.Subscription, error) {
	return nil, errors.New("redis yok")
}

// readEvent reads one SSE message (skipping comments and retry lines).
func readEvent(t *testing.T, sc *bufio.Scanner) (event string, data []byte) {
	t.Helper()
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = []byte(strings.TrimPrefix(line, "data: "))
		case line == "" && event != "":
			return event, data
		}
	}
	t.Fatalf("akış beklenmedik şekilde bitti: %v", sc.Err())
	return "", nil
}

func TestEventStream(t *testing.T) {
	v := contracttest.Load(t, publicContract)
	r := sampleResources()
	feed := &fakeFeed{latest: &r, ch: make(chan apigen.Resources, 1)}
	bus := fakeBus{ch: make(chan events.Event, 1)}

	srv := httptest.NewServer(New(testConfig(t), slog.New(slog.DiscardHandler),
		Deps{Resources: feed, Events: bus}).Handler())
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type: %s", ct)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)

	check := func(wantType string, data []byte, inner string) {
		t.Helper()
		if err := v.ValidateSchema("StreamEvent", data); err != nil {
			t.Fatalf("zarf sözleşmeye uymuyor: %v\n%s", err, data)
		}
		var env struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(data, &env)
		if env.Type != wantType {
			t.Fatalf("tür %q, beklenen %q", env.Type, wantType)
		}
		if inner != "" {
			if err := v.ValidateSchema(inner, env.Data); err != nil {
				t.Fatalf("%s verisi sözleşmeye uymuyor: %v\n%s", inner, err, env.Data)
			}
		}
	}

	// 1) Bağlanır bağlanmaz son ölçüm.
	ev, data := readEvent(t, sc)
	if ev != "system.resources" {
		t.Fatalf("ilk olay: %s", ev)
	}
	check("system.resources", data, "Resources")

	// 2) Yeni ölçüm.
	next := sampleResources()
	next.MeasuredAt = next.MeasuredAt.Add(2 * time.Second)
	feed.ch <- next
	ev, data = readEvent(t, sc)
	check(ev, data, "Resources")

	// 3) Olay veriyolundan gelen olay aynen iletilir.
	bus.ch <- events.Event{ID: "0193-test", Type: "system.ping.completed", Source: "worker",
		Time: time.Now().UTC(), Data: json.RawMessage(`{"message":"pong"}`)}
	ev, data = readEvent(t, sc)
	if ev != "system.ping.completed" {
		t.Fatalf("veriyolu olayı: %s", ev)
	}
	check("system.ping.completed", data, "")
}

func TestEventStreamWithoutBusStillSendsResources(t *testing.T) {
	r := sampleResources()
	srv := httptest.NewServer(New(testConfig(t), slog.New(slog.DiscardHandler),
		Deps{Resources: &fakeFeed{latest: &r, ch: make(chan apigen.Resources)}, Events: failingBus{}}).Handler())
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ev, _ := readEvent(t, bufio.NewScanner(resp.Body)); ev != "system.resources" {
		t.Fatalf("Redis yokken de kaynak ölçümü gelmeli: %s", ev)
	}
}

func TestShutdownClosesEventStreams(t *testing.T) {
	r := sampleResources()
	cfg := testConfig(t)
	cfg.API.ShutdownTimeout = 5 * time.Second
	a := New(cfg, slog.New(slog.DiscardHandler), Deps{Resources: &fakeFeed{latest: &r, ch: make(chan apigen.Resources)}})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx, ln) }()

	resp, err := http.Get("http://" + ln.Addr().String() + "/api/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	readEvent(t, bufio.NewScanner(resp.Body))

	start := time.Now()
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("kapanış hatası: %v", err)
		}
		if time.Since(start) > 2*time.Second {
			t.Fatalf("açık SSE bağlantısı kapanışı geciktirdi: %v", time.Since(start))
		}
	case <-time.After(4 * time.Second):
		t.Fatal("açık SSE bağlantısı varken sunucu kapanmadı")
	}
}
