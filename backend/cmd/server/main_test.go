package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run(context.Background(), []string{"version"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "baz-server dev") {
		t.Errorf("çıktı = %q", out.String())
	}
}

func TestRunUnknownCommand(t *testing.T) {
	err := run(context.Background(), []string{"uç"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "bilinmeyen komut") {
		t.Errorf("err = %v", err)
	}
}

func TestRunAPIRejectsInvalidConfig(t *testing.T) {
	t.Setenv("BAZ_ENV_FILE", t.TempDir()+"/yok.env")
	t.Setenv("BAZ_API_HOST", "0.0.0.0")
	err := run(context.Background(), []string{"api"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "BAZ_API_ALLOW_REMOTE") {
		t.Errorf("geçersiz yapılandırmada başlamamalı, err = %v", err)
	}
}
