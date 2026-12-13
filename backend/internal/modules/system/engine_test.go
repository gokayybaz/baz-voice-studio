package system

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine/enginegen"
)

type reporterFunc func(ctx context.Context) (*enginegen.EngineHealth, error)

func (f reporterFunc) Health(ctx context.Context) (*enginegen.EngineHealth, error) { return f(ctx) }

func TestEngineStatusErrors(t *testing.T) {
	cases := map[string]struct {
		err  error
		want apigen.EngineReachability
	}{
		"token yok":    {engine.ErrNoToken, apigen.EngineNotConfigured},
		"token reddi":  {fmt.Errorf("sarılı: %w", engine.ErrUnauthorized), apigen.EngineUnauthorized},
		"ulaşılamıyor": {errors.New("connection refused"), apigen.EngineUnreachable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := EngineStatus(context.Background(), reporterFunc(func(context.Context) (*enginegen.EngineHealth, error) {
				return nil, tc.err
			}), slog.New(slog.DiscardHandler))
			if got.Status != tc.want || got.Hardware != nil || got.PreferredDevice != nil || got.Backends == nil {
				t.Fatalf("%+v", got)
			}
		})
	}
	if got := EngineStatus(context.Background(), nil, slog.New(slog.DiscardHandler)); got.Status != apigen.EngineNotConfigured {
		t.Fatalf("istemci yoksa not_configured: %+v", got)
	}
}

func TestEngineStatusMapsDevices(t *testing.T) {
	got := EngineStatus(context.Background(), reporterFunc(func(context.Context) (*enginegen.EngineHealth, error) {
		return SampleEngineHealth(), nil
	}), slog.New(slog.DiscardHandler))
	if got.Status != apigen.EngineOK || *got.PreferredDevice != apigen.DeviceMPS || *got.Version != "0.1.0" {
		t.Fatalf("%+v", got)
	}
	if len(got.Backends) != 2 || got.Backends[1].Available || *got.Backends[1].Reason == "" {
		t.Fatalf("backendler: %+v", got.Backends)
	}
	if got.Hardware == nil || got.Hardware.GpuNames[0] != "Apple M4 Pro" || !got.Hardware.UnifiedMemory {
		t.Fatalf("donanım: %+v", got.Hardware)
	}
}
