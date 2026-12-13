// Package version exposes build metadata injected via -ldflags.
package version

// These values are overridden at build time:
//
//	-ldflags "-X .../internal/version.Version=0.1.0 -X .../internal/version.Commit=abc123"
var (
	Version = "dev"
	Commit  = "unknown"
)
