package sysmon

import "github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"

// pressureFromLevel maps the macOS kernel pressure level to the contract enum.
func pressureFromLevel(level uint32) (apigen.MemoryPressure, bool) {
	switch level {
	case 1:
		return apigen.MemoryPressureNormal, true
	case 2:
		return apigen.MemoryPressureWarning, true
	case 4:
		return apigen.MemoryPressureCritical, true
	default:
		return "", false
	}
}
