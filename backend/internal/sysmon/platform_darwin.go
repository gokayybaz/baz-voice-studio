//go:build darwin

package sysmon

import (
	"golang.org/x/sys/unix"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
)

// memoryPressure reads kern.memorystatus_vm_pressure_level (no privileges
// needed): 1 normal, 2 warning, 4 critical.
func memoryPressure() (*apigen.MemoryPressure, string) {
	level, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	if err != nil {
		return nil, "Bellek baskısı okunamadı."
	}
	p, ok := pressureFromLevel(level)
	if !ok {
		return nil, "Bellek baskısı bilinmeyen bir değer döndürdü."
	}
	return &p, ""
}

func gpuUnavailableReason() string {
	return "macOS'ta GPU kullanımı yalnızca yönetici yetkisiyle (powermetrics) okunabilir; BAZ bu yetkiyi istemez."
}
