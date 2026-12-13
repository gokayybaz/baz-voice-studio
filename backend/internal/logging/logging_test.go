package logging

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/config"
)

func TestProductionUsesJSON(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, config.Config{Env: config.EnvProduction, LogLevel: "INFO"})
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("merhaba")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("JSON log bekleniyordu: %q", buf.String())
	}
	if entry["msg"] != "merhaba" || entry["service"] != "baz-api" {
		t.Errorf("entry = %v", entry)
	}
}

func TestLevelFiltering(t *testing.T) {
	var buf bytes.Buffer
	logger, err := New(&buf, config.Config{Env: config.EnvDevelopment, LogLevel: "WARN"})
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("görünmemeli")
	logger.Warn("görünmeli")

	if strings.Contains(buf.String(), "görünmemeli") || !strings.Contains(buf.String(), "görünmeli") {
		t.Errorf("seviye filtresi hatalı: %q", buf.String())
	}
}

func TestInvalidLevel(t *testing.T) {
	if _, err := New(&bytes.Buffer{}, config.Config{LogLevel: "TRACE"}); err == nil {
		t.Error("geçersiz seviye reddedilmeli")
	}
}
