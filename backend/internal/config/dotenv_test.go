package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDotEnv(t *testing.T) {
	input := `
# yorum satırı
BAZ_ENV=development
BAZ_LOG_LEVEL=INFO                      # satır içi yorum
export BAZ_API_PORT=8410
QUOTED="değer # yorum değil"
SINGLE='tek tırnak'
EMPTY=
EMPTY_COMMENTED=                        # boş değer, satır içi yorum
HASH_FIRST=#değer
HASH_IN_VALUE=abc#def
URL=postgres://u:p@127.0.0.1:5442/db?sslmode=disable
SPACED = boşluklu
`
	got, err := ParseDotEnv(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseDotEnv: %v", err)
	}

	want := map[string]string{
		"BAZ_ENV":         "development",
		"BAZ_LOG_LEVEL":   "INFO",
		"BAZ_API_PORT":    "8410",
		"QUOTED":          "değer # yorum değil",
		"SINGLE":          "tek tırnak",
		"EMPTY":           "",
		"EMPTY_COMMENTED": "",
		"HASH_FIRST":      "#değer",
		"HASH_IN_VALUE":   "abc#def",
		"URL":             "postgres://u:p@127.0.0.1:5442/db?sslmode=disable",
		"SPACED":          "boşluklu",
	}
	if len(got) != len(want) {
		t.Errorf("anahtar sayısı = %d, want %d: %v", len(got), len(want), got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}

func TestParseDotEnvErrors(t *testing.T) {
	cases := map[string]string{
		"eşittir yok":       "JUST_A_KEY",
		"boş anahtar":       "=value",
		"boşluklu anahtar":  "MY KEY=value",
		"kapanmamış tırnak": `KEY="open`,
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseDotEnv(strings.NewReader(input))
			if err == nil || !strings.Contains(err.Error(), "satır 1") {
				t.Errorf("satır numaralı hata bekleniyordu, err = %v", err)
			}
		})
	}
}

func TestLoadDotEnvFile(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "yok.env")
	present := filepath.Join(dir, ".env")
	if err := os.WriteFile(present, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	values, path, err := LoadDotEnvFile(missing, present)
	if err != nil {
		t.Fatalf("LoadDotEnvFile: %v", err)
	}
	if path != present || values["A"] != "1" {
		t.Errorf("path = %q, values = %v", path, values)
	}

	values, path, err = LoadDotEnvFile(missing)
	if err != nil || path != "" || len(values) != 0 {
		t.Errorf("dosya yokken boş sonuç bekleniyordu: %v %q %v", values, path, err)
	}
}

func TestMergeEnvironPrefersProcessEnvironment(t *testing.T) {
	merged := MergeEnviron(
		map[string]string{"A": "dotenv", "B": "dotenv"},
		[]string{"A=process", "C=x=y", "MALFORMED"},
	)
	if merged["A"] != "process" {
		t.Errorf("A = %q, gerçek ortam değişkeni kazanmalı", merged["A"])
	}
	if merged["B"] != "dotenv" {
		t.Errorf("B = %q", merged["B"])
	}
	if merged["C"] != "x=y" {
		t.Errorf("C = %q, ilk '=' işaretinden bölünmeli", merged["C"])
	}
	if _, ok := merged["MALFORMED"]; ok {
		t.Error("biçimsiz giriş yok sayılmalı")
	}
}
