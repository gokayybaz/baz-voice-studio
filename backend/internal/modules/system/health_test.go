package system

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func okCheck(name string, critical bool) Check {
	return Check{Name: name, Critical: critical, Run: func(context.Context) error { return nil }}
}

func failCheck(name string, critical bool) Check {
	return Check{Name: name, Critical: critical, Run: func(context.Context) error { return errors.New("bağlantı reddedildi") }}
}

func TestHealthWithoutChecksIsOK(t *testing.T) {
	started := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	s := NewService("0.1.0", "abc123", started)
	s.now = func() time.Time { return started.Add(90 * time.Second) }

	h := s.Health(context.Background())

	if h.Status != StatusOK || h.HTTPStatus() != http.StatusOK {
		t.Errorf("status = %s (%d)", h.Status, h.HTTPStatus())
	}
	if h.UptimeSeconds != 90 || h.Version != "0.1.0" || h.Commit != "abc123" || h.Service != "baz-api" {
		t.Errorf("health = %+v", h)
	}
	if h.Checks == nil || len(h.Checks) != 0 {
		t.Errorf("checks boş dizi olmalı (null değil), got %#v", h.Checks)
	}
}

func TestHealthAggregation(t *testing.T) {
	cases := []struct {
		name       string
		checks     []Check
		wantStatus string
		wantHTTP   int
	}{
		{"hepsi sağlıklı", []Check{okCheck("db", true), okCheck("engine", false)}, StatusOK, http.StatusOK},
		{"kritik olmayan hata", []Check{okCheck("db", true), failCheck("engine", false)}, StatusDegraded, http.StatusOK},
		{"kritik hata", []Check{failCheck("db", true), failCheck("engine", false)}, StatusDown, http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewService("v", "c", time.Now(), tc.checks...).Health(context.Background())
			if h.Status != tc.wantStatus || h.HTTPStatus() != tc.wantHTTP {
				t.Errorf("got %s/%d, want %s/%d", h.Status, h.HTTPStatus(), tc.wantStatus, tc.wantHTTP)
			}
			if len(h.Checks) != len(tc.checks) {
				t.Fatalf("checks = %d", len(h.Checks))
			}
			for i, r := range h.Checks {
				if r.Name != tc.checks[i].Name {
					t.Errorf("sıra korunmalı: %d = %s", i, r.Name)
				}
				if r.Status == StatusFail && r.Error == "" {
					t.Errorf("%s: başarısız kontrol hata mesajı içermeli", r.Name)
				}
			}
		})
	}
}

func TestHealthCheckTimeout(t *testing.T) {
	slow := Check{Name: "yavaş", Critical: true, Run: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	s := NewService("v", "c", time.Now(), slow)
	s.checkTimeout = 20 * time.Millisecond

	start := time.Now()
	h := s.Health(context.Background())

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("zaman aşımı uygulanmadı: %v", elapsed)
	}
	if h.Status != StatusDown || h.Checks[0].Status != StatusFail {
		t.Errorf("health = %+v", h)
	}
}

func TestHealthRunsChecksConcurrently(t *testing.T) {
	var running, peak atomic.Int32
	block := func(context.Context) error {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
		running.Add(-1)
		return nil
	}
	s := NewService("v", "c", time.Now(),
		Check{Name: "a", Run: block}, Check{Name: "b", Run: block}, Check{Name: "c", Run: block})

	s.Health(context.Background())

	if peak.Load() < 2 {
		t.Errorf("kontroller eşzamanlı çalışmalı, eşzamanlı tepe = %d", peak.Load())
	}
}
