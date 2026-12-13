package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(map[string]string{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Env != EnvDevelopment {
		t.Errorf("Env = %q, want %q", cfg.Env, EnvDevelopment)
	}
	if cfg.LogLevel != "INFO" {
		t.Errorf("LogLevel = %q, want INFO", cfg.LogLevel)
	}
	if got := cfg.API.Addr(); got != "127.0.0.1:8410" {
		t.Errorf("Addr = %q, want 127.0.0.1:8410", got)
	}
	if len(cfg.API.WebOrigins) != 1 || cfg.API.WebOrigins[0] != "http://localhost:3410" {
		t.Errorf("WebOrigins = %v", cfg.API.WebOrigins)
	}
	if cfg.API.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v", cfg.API.ShutdownTimeout)
	}
	if cfg.API.AllowRemote {
		t.Error("AllowRemote varsayılan olarak kapalı olmalı")
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(map[string]string{
		"BAZ_ENV":                  "production",
		"BAZ_LOG_LEVEL":            " debug ",
		"BAZ_API_HOST":             "::1",
		"BAZ_API_PORT":             "9000",
		"BAZ_WEB_ORIGIN":           "http://localhost:3410,http://127.0.0.1:3410",
		"BAZ_API_SHUTDOWN_TIMEOUT": "3s",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Env != EnvProduction || cfg.LogLevel != "DEBUG" {
		t.Errorf("Env/LogLevel = %q/%q", cfg.Env, cfg.LogLevel)
	}
	if got := cfg.API.Addr(); got != "[::1]:9000" {
		t.Errorf("Addr = %q", got)
	}
	if len(cfg.API.WebOrigins) != 2 {
		t.Errorf("WebOrigins = %v", cfg.API.WebOrigins)
	}
	if cfg.API.ShutdownTimeout != 3*time.Second {
		t.Errorf("ShutdownTimeout = %v", cfg.API.ShutdownTimeout)
	}
}

func TestLoadRejectsNonLoopbackHostUnlessAllowed(t *testing.T) {
	_, err := Load(map[string]string{"BAZ_API_HOST": "0.0.0.0"})
	if err == nil || !strings.Contains(err.Error(), "BAZ_API_ALLOW_REMOTE") {
		t.Fatalf("0.0.0.0 reddedilmeliydi, err = %v", err)
	}

	cfg, err := Load(map[string]string{"BAZ_API_HOST": "0.0.0.0", "BAZ_API_ALLOW_REMOTE": "true"})
	if err != nil {
		t.Fatalf("açık izinle kabul edilmeliydi: %v", err)
	}
	if cfg.API.Host != "0.0.0.0" {
		t.Errorf("Host = %q", cfg.API.Host)
	}
}

func TestLoadReportsAllValidationErrors(t *testing.T) {
	_, err := Load(map[string]string{
		"BAZ_ENV":                  "staging",
		"BAZ_LOG_LEVEL":            "TRACE",
		"BAZ_API_PORT":             "70000",
		"BAZ_WEB_ORIGIN":           "localhost:3410",
		"BAZ_API_SHUTDOWN_TIMEOUT": "0s",
	})
	if err == nil {
		t.Fatal("hata bekleniyordu")
	}
	for _, want := range []string{"BAZ_ENV", "BAZ_LOG_LEVEL", "BAZ_API_PORT", "BAZ_WEB_ORIGIN", "BAZ_API_SHUTDOWN_TIMEOUT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("hata mesajı %q içermeli: %v", want, err)
		}
	}
}

func TestLoadRejectsMalformedValues(t *testing.T) {
	if _, err := Load(map[string]string{"BAZ_API_PORT": "abc"}); err == nil {
		t.Error("sayısal olmayan port reddedilmeli")
	}
}

func TestValidateOrigin(t *testing.T) {
	valid := []string{"http://localhost:3410", "https://studio.local", "http://127.0.0.1:3410/"}
	invalid := []string{"localhost:3410", "ftp://x", "http://", "http://localhost:3410/app", "http://x?y=1"}

	for _, o := range valid {
		if err := validateOrigin(o); err != nil {
			t.Errorf("%q geçerli olmalı: %v", o, err)
		}
	}
	for _, o := range invalid {
		if err := validateOrigin(o); err == nil {
			t.Errorf("%q geçersiz olmalı", o)
		}
	}
}

func TestParseLogLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"DEBUG": slog.LevelDebug, "info": slog.LevelInfo, "Warn": slog.LevelWarn, "ERROR": slog.LevelError,
	}
	for in, want := range cases {
		got, err := ParseLogLevel(in)
		if err != nil || got != want {
			t.Errorf("ParseLogLevel(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := ParseLogLevel("TRACE"); err == nil {
		t.Error("TRACE reddedilmeli")
	}
}

// The repository's .env.example must always produce a valid configuration.
func TestEnvExampleIsValid(t *testing.T) {
	values, path, err := LoadDotEnvFile("../../../.env.example")
	if err != nil {
		t.Fatalf(".env.example ayrıştırılamadı: %v", err)
	}
	if path == "" {
		t.Fatal(".env.example bulunamadı")
	}
	cfg, err := Load(values)
	if err != nil {
		t.Fatalf(".env.example geçerli bir yapılandırma üretmeli: %v", err)
	}
	if cfg.Database.URL == "" || !cfg.Database.AutoMigrate {
		t.Errorf("veritabanı ayarları eksik: %+v", cfg.Database)
	}
	if cfg.API.Port != 8410 || cfg.API.WebOrigins[0] != "http://localhost:3410" {
		t.Errorf("beklenmeyen değerler: port=%d origins=%v", cfg.API.Port, cfg.API.WebOrigins)
	}
}

func TestDatabaseConfigValidation(t *testing.T) {
	const secret = "cok-gizli-parola"
	cases := map[string]map[string]string{
		"şema yanlış":     {"BAZ_DATABASE_URL": "mysql://u:" + secret + "@h:1/db"},
		"veritabanı yok":  {"BAZ_DATABASE_URL": "postgres://u:" + secret + "@127.0.0.1:5442"},
		"bozuk url":       {"BAZ_DATABASE_URL": "postgres://u:" + secret + "@%zz/db"},
		"bağlantı sınırı": {"BAZ_DATABASE_MAX_CONNS": "0"},
		"zaman aşımı":     {"BAZ_DATABASE_CONNECT_TIMEOUT": "0s"},
		"redis şeması":    {"BAZ_REDIS_URL": "http://:" + secret + "@127.0.0.1:6389/0"},
		"redis host yok":  {"BAZ_REDIS_URL": "redis://:" + secret + "@"},
		"worker sayısı":   {"BAZ_WORKER_CONCURRENCY": "0"},
		"engine uzak":     {"BAZ_ENGINE_URL": "http://192.168.1.5:8420/v1"},
		"engine şeması":   {"BAZ_ENGINE_URL": "ftp://127.0.0.1/v1"},
		"kısa token":      {"BAZ_ENGINE_TOKEN": secret},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(env)
			if err == nil {
				t.Fatal("hata bekleniyordu")
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("hata mesajı parolayı içermemeli: %v", err)
			}
		})
	}

	cfg, err := Load(map[string]string{})
	if err != nil {
		t.Fatalf("varsayılanlar geçerli olmalı: %v", err)
	}
	if cfg.Database.MaxConns != 10 || cfg.Database.ConnectTimeout != 15*time.Second {
		t.Errorf("beklenmeyen varsayılanlar: %+v", cfg.Database)
	}
}

func TestEngineRemoteRequiresOptIn(t *testing.T) {
	env := map[string]string{"BAZ_ENGINE_URL": "https://engine.example:8420/v1", "BAZ_ENGINE_ALLOW_REMOTE": "true"}
	if _, err := Load(env); err != nil {
		t.Fatalf("açıkça izin verilen uzak engine kabul edilmeli: %v", err)
	}
	cfg, err := Load(map[string]string{})
	if err != nil || cfg.Engine.URL != "http://127.0.0.1:8420/v1" || cfg.Engine.Token != "" {
		t.Fatalf("varsayılan engine ayarları beklenmedik: %+v (%v)", cfg.Engine, err)
	}
}
