//go:build !darwin

package sysmon

import "github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"

func memoryPressure() (*apigen.MemoryPressure, string) {
	return nil, "Bellek baskısı bu platformda henüz ölçülmüyor."
}

func gpuUnavailableReason() string {
	return "GPU kullanımı bu platformda henüz ölçülmüyor (NVIDIA desteği ileriki fazlarda)."
}
