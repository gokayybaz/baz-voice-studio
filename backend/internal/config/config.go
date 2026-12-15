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
	Database DatabaseConfig
	Redis    RedisConfig
	Worker   WorkerConfig
	Engine   EngineConfig
	Registry RegistryConfig
	Storage  StorageConfig
}

// StorageConfig locates the local data directory (models, voices, audio).
type StorageConfig struct {
	// DataDir is the data root. Empty: <repository>/baz-data in development.
	DataDir string `env:"BAZ_DATA_DIR"`
	// UVPath is the uv executable that builds model environments (ADR-030).
	// Empty: looked up in PATH and ~/.local/bin.
	UVPath string `env:"BAZ_UV_PATH"`
}

// RegistryConfig locates the curated model catalog (ADR-008).
type RegistryConfig struct {
	// Dir is the catalog directory. Empty: registry/catalog is looked up from
	// the working directory and its parent.
	Dir string `env:"BAZ_REGISTRY_DIR"`
	// HFEndpoint is the Hugging Face Hub used to cross-check the catalog
	// (ADR-027). Empty: https://huggingface.co. Only public metadata is read.
	HFEndpoint string `env:"BAZ_HF_ENDPOINT"`
}

// EngineConfig configures access to the Python AI engine.
type EngineConfig struct {
	URL string `env:"BAZ_ENGINE_URL" envDefault:"http://127.0.0.1:8420/v1"`
	// Token is shared with the engine (ADR-015). Empty → the engine check fails
	// (degraded) until 'make setup' generates one.
	Token string `env:"BAZ_ENGINE_TOKEN"`
	// AllowRemote permits a non-loopback engine URL. The token travels in a
	// header, over plain HTTP unless the URL is https.
	AllowRemote bool `env:"BAZ_ENGINE_ALLOW_REMOTE" envDefault:"false"`
}

// minEngineTokenLength matches the engine's own requirement.
const minEngineTokenLength = 32

// RedisConfig configures Redis (task queue and event bus).
type RedisConfig struct {
	URL            string        `env:"BAZ_REDIS_URL"             envDefault:"redis://:change-me-local-only@127.0.0.1:6389/0"`
	ConnectTimeout time.Duration `env:"BAZ_REDIS_CONNECT_TIMEOUT" envDefault:"15s"`
}

// WorkerConfig configures the Asynq task worker.
type WorkerConfig struct {
	// Embedded runs the worker inside the API process (development default).
	Embedded    bool `env:"BAZ_EMBEDDED_WORKER"    envDefault:"true"`
	Concurrency int  `env:"BAZ_WORKER_CONCURRENCY" envDefault:"4"`
}

// DatabaseConfig configures PostgreSQL access. The default URL matches the
// docker-compose defaults in .env.example.
type DatabaseConfig struct {
	URL            string        `env:"BAZ_DATABASE_URL"             envDefault:"postgres://baz:change-me-local-only@127.0.0.1:5442/baz_voice_studio?sslmode=disable"`
	MaxConns       int32         `env:"BAZ_DATABASE_MAX_CONNS"       envDefault:"10"`
	ConnectTimeout time.Duration `env:"BAZ_DATABASE_CONNECT_TIMEOUT" envDefault:"15s"`
	// AutoMigrate applies pending migrations when the API starts.
	AutoMigrate bool `env:"BAZ_DATABASE_AUTO_MIGRATE" envDefault:"true"`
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

	if err := validateDatabaseURL(c.Database.URL); err != nil {
		errs = append(errs, err)
	}
	if c.Database.MaxConns < 1 || c.Database.MaxConns > 100 {
		errs = append(errs, fmt.Errorf("BAZ_DATABASE_MAX_CONNS 1-100 arasında olmalı: %d", c.Database.MaxConns))
	}
	if c.Database.ConnectTimeout <= 0 {
		errs = append(errs, errors.New("BAZ_DATABASE_CONNECT_TIMEOUT pozitif olmalı"))
	}

	if err := validateRedisURL(c.Redis.URL); err != nil {
		errs = append(errs, err)
	}
	if c.Redis.ConnectTimeout <= 0 {
		errs = append(errs, errors.New("BAZ_REDIS_CONNECT_TIMEOUT pozitif olmalı"))
	}
	if err := c.Engine.validate(); err != nil {
		errs = append(errs, err...)
	}

	if c.Worker.Concurrency < 1 || c.Worker.Concurrency > 64 {
		errs = append(errs, fmt.Errorf("BAZ_WORKER_CONCURRENCY 1-64 arasında olmalı: %d", c.Worker.Concurrency))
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

// validateDatabaseURL checks the shape of the URL without ever echoing it,
// since it contains the password.
func validateDatabaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" ||
		strings.Trim(u.Path, "/") == "" {
		return errors.New("BAZ_DATABASE_URL geçersiz (biçim: postgres://kullanıcı:parola@host:port/veritabanı)")
	}
	return nil
}

// validateRedisURL checks the shape of the URL without echoing it (it may hold a password).
func validateRedisURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "redis" && u.Scheme != "rediss") || u.Host == "" {
		return errors.New("BAZ_REDIS_URL geçersiz (biçim: redis://:parola@host:port/db)")
	}
	return nil
}

func (e EngineConfig) validate() []error {
	var errs []error
	u, err := url.Parse(e.URL)
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "":
		errs = append(errs, errors.New("BAZ_ENGINE_URL geçersiz (biçim: http://127.0.0.1:8420/v1)"))
	case !e.AllowRemote && !isLoopbackHost(u.Hostname()):
		errs = append(errs, fmt.Errorf(
			"BAZ_ENGINE_URL %q bir loopback adresi değil; engine token'ı ağ üzerinden gönderileceği için BAZ_ENGINE_ALLOW_REMOTE=true gerekir",
			u.Host))
	}
	if e.Token != "" && len(e.Token) < minEngineTokenLength {
		errs = append(errs, fmt.Errorf("BAZ_ENGINE_TOKEN en az %d karakter olmalı ('make setup' üretir)", minEngineTokenLength))
	}
	return errs
}
