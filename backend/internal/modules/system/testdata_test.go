package system

import (
	"time"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/engine/enginegen"
)

// SampleEngineHealth is a realistic engine report for tests.
func SampleEngineHealth() *enginegen.EngineHealth {
	reason := "Bu makinede NVIDIA GPU yok."
	return &enginegen.EngineHealth{
		Status: "ok", Service: "baz-ai-engine", Version: "0.1.0", Python: "3.12.13",
		StartedAt: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC), UptimeSeconds: 5,
		Devices: enginegen.Devices{
			Preferred: "mps",
			Backends: []enginegen.BackendStatus{
				{Backend: "mps", Available: true, VerifiedBy: "platform"},
				{Backend: "cuda", Available: false, Reason: &reason, VerifiedBy: "platform"},
			},
		},
		Hardware: enginegen.HardwareInfo{
			Os: "Darwin", OsVersion: "27.2", Machine: "arm64", NativeArm64: true, CpuModel: "Apple M4 Pro",
			TotalMemoryBytes: 25769803776, UnifiedMemory: true,
			Gpus: []enginegen.GpuInfo{{Name: "Apple M4 Pro", Vendor: "Apple"}},
		},
		Runtimes: []enginegen.RuntimeInfo{},
	}
}
