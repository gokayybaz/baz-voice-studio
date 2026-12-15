package registry

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const sha = "1f69422a8a8f344c4fca2f0c6b8d41d2151d6615b7321e48e6bb15ae949b119c"

// validYAML is a minimal, valid catalog entry for demo-tts.yaml.
const validYAML = `# yorum
schema_version: 1
key: demo-tts
name: Demo TTS
provider: Demo
task: tts
description:
  tr: Test modeli.
  en: Test model.
license:
  id: MIT
  name: MIT License
  url: https://opensource.org/license/mit
  commercial_use: allowed
  source:
    url: https://example.org/card
    checked_at: "2026-12-14"
versions:
  - version: v1
    source:
      type: huggingface
      repository: demo/demo-tts
      revision: 0123456789abcdef0123456789abcdef01234567
    runtime: transformers
    capabilities: [voice_cloning]
    devices: { mps: untested, mlx: untested, cuda: claimed, cpu: verified }
    languages_source:
      url: https://example.org/card
      checked_at: "2026-12-14"
    languages:
      - { code: "tr", support: official }
      - { code: "en", support: unverified }
    files:
      - path: config.json
        size_bytes: 100
      - path: weights/model.safetensors
        size_bytes: 20971520
        sha256: ` + sha + `
`

func validator(t *testing.T) *Validator {
	t.Helper()
	v, err := NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParseValidEntry(t *testing.T) {
	e, problems := validator(t).Parse("demo-tts.yaml", []byte(validYAML))
	if len(problems) > 0 {
		t.Fatalf("beklenmeyen sorunlar: %v", problems)
	}
	if e.Key != "demo-tts" || e.File != "demo-tts.yaml" || len(e.Hash) != 64 {
		t.Fatalf("entry = %+v", e)
	}
	v := e.Versions[0]
	if got, want := v.DownloadSize(), int64(100+20971520); got != want {
		t.Errorf("DownloadSize = %d, want %d", got, want)
	}
	if v.Languages[0].Code != "tr" || v.Devices.CPU != "verified" || v.TrustRemoteCode {
		t.Errorf("version = %+v", v)
	}
}

func TestParseRejectsInvalidEntries(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		mutate  func(string) string
		pointer string // expected JSON pointer of one of the problems
		message string // expected substring of that problem
	}{
		{
			name:    "dosya adı anahtarla uyuşmuyor",
			file:    "other.yaml",
			pointer: "/key",
			message: "dosya adı",
		},
		{
			name:    "dal adı commit yerine",
			mutate:  repl("revision: 0123456789abcdef0123456789abcdef01234567", "revision: main"),
			pointer: "/versions/0/source/revision",
		},
		{
			name:    "lisans eksik",
			mutate:  cut("license:", "versions:"),
			pointer: "/",
			message: "license",
		},
		{
			name:    "lisans kaynağı eksik",
			mutate:  repl("  commercial_use: allowed\n  source:\n    url: https://example.org/card\n    checked_at: \"2026-12-14\"\n", "  commercial_use: allowed\n"),
			pointer: "/license",
			message: "source",
		},
		{
			name:    "bilinmeyen alan",
			mutate:  repl("task: tts\n", "task: tts\nstars: 5\n"),
			pointer: "/",
			message: "stars",
		},
		{
			name:    "bilinmeyen cihaz durumu",
			mutate:  repl("cpu: verified", "cpu: fast"),
			pointer: "/versions/0/devices/cpu",
		},
		{
			name:    "http bağlantı",
			mutate:  repl("url: https://opensource.org/license/mit", "url: http://opensource.org/license/mit"),
			pointer: "/license/url",
		},
		{
			name:    "tırnaksız tarih",
			mutate:  repl("checked_at: \"2026-12-14\"\nversions:", "checked_at: 2026-12-14T10:00:00Z\nversions:"),
			pointer: "/license/source/checked_at",
		},
		{
			name:    "aynı dil iki kez",
			mutate:  repl(`{ code: "en", support: unverified }`, `{ code: "tr", support: unverified }`),
			pointer: "/versions/0/languages/1/code",
			message: "birden fazla",
		},
		{
			name:    "üst dizine çıkan yol",
			mutate:  repl("path: config.json", "path: a/../../etc/passwd"),
			pointer: "/versions/0/files/0/path",
			message: "göreli ve temiz",
		},
		{
			name:    "mutlak yol",
			mutate:  repl("path: config.json", "path: /etc/passwd"),
			pointer: "/versions/0/files/0/path",
		},
		{
			name:    "büyük dosyada SHA-256 yok",
			mutate:  repl("        sha256: "+sha+"\n", ""),
			pointer: "/versions/0/files/1/sha256",
			message: "SHA-256 zorunlu",
		},
		{
			name:    "aynı sürüm iki kez",
			mutate:  dupVersion,
			pointer: "/versions/1/version",
			message: "birden fazla",
		},
		{
			name:    "STT modelinde ses klonlama",
			mutate:  repl("task: tts", "task: stt"),
			pointer: "/versions/0/capabilities",
		},
		{
			name:    "YAML'da aynı anahtar iki kez",
			mutate:  repl("name: Demo TTS\n", "name: Demo TTS\nname: Başka\n"),
			message: "YAML",
		},
		{
			name:    "boş dosya",
			mutate:  func(string) string { return "# yalnızca yorum\n" },
			message: "boş",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := validYAML
			if tc.mutate != nil {
				data = tc.mutate(data)
				if data == validYAML {
					t.Fatal("test hatası: değişiklik uygulanmadı")
				}
			}
			file := tc.file
			if file == "" {
				file = "demo-tts.yaml"
			}
			_, problems := validator(t).Parse(file, []byte(data))
			if len(problems) == 0 {
				t.Fatal("geçersiz girdi kabul edildi")
			}
			t.Log(problems)
			for _, p := range problems {
				if p.File != file {
					t.Errorf("problem dosyası = %q", p.File)
				}
				if (tc.pointer == "" || p.Pointer == tc.pointer) && strings.Contains(p.Message, tc.message) {
					return
				}
			}
			t.Errorf("beklenen sorun (%q, %q) yok: %v", tc.pointer, tc.message, problems)
		})
	}
}

func TestHashIgnoresFormattingButNotContent(t *testing.T) {
	v := validator(t)
	base, _ := v.Parse("demo-tts.yaml", []byte(validYAML))

	reformatted := strings.Replace(validYAML, "# yorum\n", "# başka bir yorum\n\n", 1)
	reformatted = strings.Replace(reformatted, "devices: { mps: untested, mlx: untested, cuda: claimed, cpu: verified }",
		"devices:\n      cpu: verified\n      cuda: claimed\n      mlx: untested\n      mps: untested", 1)
	same, problems := v.Parse("demo-tts.yaml", []byte(reformatted))
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if same.Hash != base.Hash {
		t.Error("yorum ve biçim değişikliği hash'i değiştirdi")
	}

	changed, _ := v.Parse("demo-tts.yaml", []byte(strings.Replace(validYAML, "cpu: verified", "cpu: untested", 1)))
	if changed.Hash == base.Hash {
		t.Error("içerik değişikliği hash'i değiştirmedi")
	}
}

func TestLoadIsAllOrNothing(t *testing.T) {
	v := validator(t)
	fsys := fstest.MapFS{
		"demo-tts.yaml": {Data: []byte(validYAML)},
		".gitkeep":      {Data: nil},
		"broken.yaml":   {Data: []byte("key: [")},
		"notes.yml":     {Data: []byte("x: 1")},
	}
	_, err := v.Load(fsys, "test")
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, ValidationError bekleniyordu", err)
	}
	files := map[string]bool{}
	for _, p := range ve.Problems {
		files[p.File] = true
	}
	if !files["broken.yaml"] || !files["notes.yml"] || files["demo-tts.yaml"] || files[".gitkeep"] {
		t.Errorf("sorunlu dosyalar = %v", files)
	}
	if !strings.Contains(err.Error(), "model kataloğu geçersiz (2 sorun)") {
		t.Errorf("hata mesajı: %s", err)
	}

	delete(fsys, "broken.yaml")
	delete(fsys, "notes.yml")
	cat, err := v.Load(fsys, "test")
	if err != nil || len(cat.Entries) != 1 {
		t.Fatalf("cat = %+v, err = %v", cat, err)
	}
}

func TestSafeRelPath(t *testing.T) {
	for p, want := range map[string]bool{
		"model.safetensors":   true,
		"F5TTS_Base/model.pt": true,
		"":                    false,
		"/abs":                false,
		"..":                  false,
		"a/../b":              false,
		"./a":                 false,
		"a//b":                false,
		"a/":                  false,
		`a\b`:                 false,
	} {
		if got := safeRelPath(p); got != want {
			t.Errorf("safeRelPath(%q) = %v, want %v", p, got, want)
		}
	}
}

// The repository catalog must always be valid: CI fails before a broken
// catalog can reach an API that refuses to start with it.
func TestRepositoryCatalogIsValid(t *testing.T) {
	cat, err := Load(filepath.Join("..", "..", "..", "registry", "catalog"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Entries) == 0 {
		t.Fatal("katalog boş")
	}
	for _, e := range cat.Entries {
		if e.License.CommercialUse == "" || len(e.Versions) == 0 {
			t.Errorf("%s eksik", e.File)
		}
	}
}

func TestEmbeddedSchemaMatchesContract(t *testing.T) {
	contract, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "registry.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(contract, schemaJSON) {
		t.Fatal("internal/registry/schema.json, contracts/registry.schema.json ile aynı değil: make contracts-generate")
	}
}

func repl(old, new string) func(string) string {
	return func(s string) string { return strings.Replace(s, old, new, 1) }
}

// cut removes the text from the start of `from` up to (not including) `to`.
func cut(from, to string) func(string) string {
	return func(s string) string {
		i, j := strings.Index(s, from), strings.Index(s, to)
		if i < 0 || j < i {
			return s
		}
		return s[:i] + s[j:]
	}
}

func dupVersion(s string) string {
	i := strings.Index(s, "  - version: v1")
	return s + s[i:]
}

// TestEveryRuntimeHasDefinition: an installation needs registry/runtimes/<runtime>
// with a lock file and a smoke test (ADR-030).
func TestEveryRuntimeHasDefinition(t *testing.T) {
	root := filepath.Join("..", "..", "..", "registry")
	cat, err := Load(filepath.Join(root, "catalog"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range cat.Entries {
		for _, v := range e.Versions {
			for _, f := range []string{"pyproject.toml", "uv.lock", "smoke.py", ".python-version"} {
				if _, err := os.Stat(filepath.Join(root, "runtimes", v.Runtime, f)); err != nil {
					t.Errorf("%s %s: runtime %q için %s yok", e.File, v.Version, v.Runtime, f)
				}
			}
		}
	}
}
