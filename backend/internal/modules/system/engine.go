package system

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine/enginegen"
)

// EngineReporter returns the AI engine's health report (*engine.Client).
type EngineReporter interface {
	Health(ctx context.Context) (*enginegen.EngineHealth, error)
}

const engineStatusTimeout = 3 * time.Second

// EngineStatus asks the engine for its health and summarises it for the UI.
// Failures are reported in Status; details go to the log only.
func EngineStatus(ctx context.Context, reporter EngineReporter, logger *slog.Logger) apigen.EngineStatus {
	out := apigen.EngineStatus{Backends: []apigen.EngineBackend{}}
	if reporter == nil {
		out.Status = apigen.EngineNotConfigured
		return out
	}

	ctx, cancel := context.WithTimeout(ctx, engineStatusTimeout)
	defer cancel()
	h, err := reporter.Health(ctx)
	switch {
	case errors.Is(err, engine.ErrNoToken):
		out.Status = apigen.EngineNotConfigured
		return out
	case errors.Is(err, engine.ErrUnauthorized):
		logger.WarnContext(ctx, "engine token'ı reddetti", slog.Any("error", err))
		out.Status = apigen.EngineUnauthorized
		return out
	case err != nil:
		logger.WarnContext(ctx, "engine durumu alınamadı", slog.Any("error", err))
		out.Status = apigen.EngineUnreachable
		return out
	}

	out.Status = apigen.EngineOK
	version := h.Version
	out.Version = &version
	preferred := apigen.DeviceBackend(h.Devices.Preferred)
	out.PreferredDevice = &preferred
	for _, b := range h.Devices.Backends {
		out.Backends = append(out.Backends, apigen.EngineBackend{
			Name:      apigen.DeviceBackend(b.Backend),
			Available: b.Available,
			Reason:    b.Reason,
		})
	}
	gpus := make([]string, 0, len(h.Hardware.Gpus))
	for _, g := range h.Hardware.Gpus {
		gpus = append(gpus, g.Name)
	}
	out.Hardware = &apigen.EngineHardware{
		Os:               h.Hardware.Os,
		OsVersion:        h.Hardware.OsVersion,
		Machine:          h.Hardware.Machine,
		CpuModel:         h.Hardware.CpuModel,
		TotalMemoryBytes: h.Hardware.TotalMemoryBytes,
		UnifiedMemory:    h.Hardware.UnifiedMemory,
		GpuNames:         gpus,
	}
	return out
}
