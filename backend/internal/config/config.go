// Package config loads and validates backend configuration from environment
// variables (optionally seeded from a .env file).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Environment names.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
	EnvTest        = "test"
)

// Config is the full backend configuration.
type Config struct {
	Env      string `env:"BAZ_ENV"       envDefault:"development"`
	LogLevel string `env:"BAZ_LOG_LEVEL" envDefault:"INFO"`
	API      APIConfig
}

// APIConfig configures the HTTP API server.
type APIConfig struct {
	Host string `env:"BAZ_API_HOST" envDefault:"127.0.0.1"`
	Port int    `env:"BAZ_API_PORT" envDefault:"8410"`
	// AllowRemote must be explicitly enabled to bind to a non-loopback address.
	AllowRemote     bool          `env:"BAZ_API_ALLOW_REMOTE"     envDefault:"false"`
	WebOrigins      []string      `env:"BAZ_WEB_ORIGIN"           envDefault:"http://localhost:3410" envSeparator:","`
	ShutdownTimeout time.Duration `env:"BAZ_API_SHUTDOWN_TIMEOUT" envDefault:"10s"`
}

// Addr returns the host:port listen address.
func (c APIConfig) Addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// Load parses configuration from the given environment map and validates it.
func Load(environment map[string]string) (Config, error) {
	var cfg Config
	if err := env.ParseWithOptions(&cfg, env.Options{Environment: environment}); err != nil {
		return Config{}, fmt.Errorf("yapılandırma okunamadı: %w", err)
	}
	cfg.LogLevel = strings.ToUpper(strings.TrimSpace(cfg.LogLevel))
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks semantic constraints and returns all problems at once.
func (c Config) Validate() error {
	var errs []error

	switch c.Env {
	case EnvDevelopment, EnvProduction, EnvTest:
	default:
		errs = append(errs, fmt.Errorf("BAZ_ENV geçersiz: %q (development, production, test)", c.Env))
	}

	if _, err := ParseLogLevel(c.LogLevel); err != nil {
		errs = append(errs, err)
	}

	if c.API.Port < 1 || c.API.Port > 65535 {
		errs = append(errs, fmt.Errorf("BAZ_API_PORT geçersiz: %d", c.API.Port))
	}

	if !c.API.AllowRemote && !isLoopbackHost(c.API.Host) {
		errs = append(errs, fmt.Errorf(
			"BAZ_API_HOST %q bir loopback adresi değil; dış ağa açmak için BAZ_API_ALLOW_REMOTE=true gerekir",
			c.API.Host))
	}

	if len(c.API.WebOrigins) == 0 {
		errs = append(errs, errors.New("BAZ_WEB_ORIGIN en az bir origin içermeli"))
	}
	for _, origin := range c.API.WebOrigins {
		if err := validateOrigin(origin); err != nil {
			errs = append(errs, err)
		}
	}

	if c.API.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("BAZ_API_SHUTDOWN_TIMEOUT pozitif olmalı"))
	}

	return errors.Join(errs...)
}

// ParseLogLevel converts DEBUG/INFO/WARN/ERROR into a slog level.
func ParseLogLevel(s string) (slog.Level, error) {
	switch strings.ToUpper(s) {
	case "DEBUG":
		return slog.LevelDebug, nil
	case "INFO":
		return slog.LevelInfo, nil
	case "WARN":
		return slog.LevelWarn, nil
	case "ERROR":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("BAZ_LOG_LEVEL geçersiz: %q (DEBUG, INFO, WARN, ERROR)", s)
	}
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func validateOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" {
		return fmt.Errorf("BAZ_WEB_ORIGIN geçersiz origin: %q (ör. http://localhost:3410)", origin)
	}
	return nil
}
