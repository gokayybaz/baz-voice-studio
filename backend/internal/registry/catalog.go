// Package registry loads the curated model catalog (registry/catalog/*.yaml),
// validates it and synchronises it into the database (ADR-008, ADR-024).
//
// The catalog is the source of truth for model metadata. Every claim it makes
// (licence, language, device) carries its source, and anything not verified is
// recorded as such ("untested", "unverified") rather than guessed.
package registry

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v4"
)

// schemaJSON is a copy of contracts/registry.schema.json, kept identical by
// 'make contracts-generate' and checked by 'make contracts-check'.
//
//go:embed schema.json
var schemaJSON []byte

const (
	// FileExt is the only extension accepted in the catalog directory.
	FileExt = ".yaml"
	// maxEntryBytes guards against accidentally committing something huge.
	maxEntryBytes = 1 << 20
	// LargeFileBytes is the size above which a file must declare a SHA-256.
	LargeFileBytes = 10 << 20
)

// Source records where a claim was taken from and when it was checked.
type Source struct {
	URL       string `json:"url"`
	CheckedAt string `json:"checked_at"`
}

// License is the model licence as stated by its authors.
type License struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	CommercialUse string `json:"commercial_use"`
	Source        Source `json:"source"`
}

// Language is a language and how well its support is established.
type Language struct {
	Code    string `json:"code"`
	Support string `json:"support"`
}

// File is one file to download for a model version.
type File struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256,omitempty"`
}

// VersionSource pins the upstream repository and commit.
type VersionSource struct {
	Type       string `json:"type"`
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
}

// Devices is the support status per compute backend.
type Devices struct {
	MPS  string `json:"mps"`
	MLX  string `json:"mlx"`
	CUDA string `json:"cuda"`
	CPU  string `json:"cpu"`
}

// Version is one installable version of a model.
type Version struct {
	Version         string        `json:"version"`
	Source          VersionSource `json:"source"`
	Files           []File        `json:"files"`
	Languages       []Language    `json:"languages"`
	LanguagesSource Source        `json:"languages_source"`
	Devices         Devices       `json:"devices"`
	Runtime         string        `json:"runtime"`
	Capabilities    []string      `json:"capabilities"`
	ParameterCount  *int64        `json:"parameter_count,omitempty"`
	TrustRemoteCode bool          `json:"trust_remote_code"`
}

// DownloadSize is the total size of the version's files.
func (v Version) DownloadSize() int64 {
	var total int64
	for _, f := range v.Files {
		total += f.SizeBytes
	}
	return total
}

// Description holds the model description in every UI language.
type Description struct {
	TR string `json:"tr"`
	EN string `json:"en"`
}

// Entry is one catalog file: a model and its versions.
type Entry struct {
	SchemaVersion int         `json:"schema_version"`
	Key           string      `json:"key"`
	Name          string      `json:"name"`
	Provider      string      `json:"provider"`
	Task          string      `json:"task"`
	Description   Description `json:"description"`
	Homepage      string      `json:"homepage,omitempty"`
	License       License     `json:"license"`
	Versions      []Version   `json:"versions"`

	// File is the catalog file name (e.g. xtts-v2.yaml); not part of the YAML.
	File string `json:"-"`
	// Hash is the SHA-256 of the entry's normalised JSON form, so that
	// comments and formatting in the YAML do not count as changes.
	Hash string `json:"-"`
}

// Catalog is a validated set of entries, sorted by key.
type Catalog struct {
	Dir     string
	Entries []Entry
}

// Problem is one validation failure in a catalog file.
type Problem struct {
	File    string // catalog file name
	Pointer string // JSON pointer inside the entry; empty for whole-file problems
	Message string
}

func (p Problem) String() string {
	if p.Pointer == "" {
		return p.File + ": " + p.Message
	}
	return p.File + ": " + p.Pointer + ": " + p.Message
}

// ValidationError lists every problem found in the catalog. Loading is
// all-or-nothing: one invalid file rejects the whole catalog.
type ValidationError struct {
	Problems []Problem
}

func (e *ValidationError) Error() string {
	lines := make([]string, 0, len(e.Problems)+1)
	lines = append(lines, fmt.Sprintf("model kataloğu geçersiz (%d sorun)", len(e.Problems)))
	for _, p := range e.Problems {
		lines = append(lines, "  - "+p.String())
	}
	return strings.Join(lines, "\n")
}

// Validator checks catalog entries against the JSON Schema and the rules the
// schema cannot express.
type Validator struct {
	schema *jsonschema.Schema
}

// NewValidator compiles the embedded catalog schema.
func NewValidator() (*Validator, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, fmt.Errorf("katalog şeması okunamadı: %w", err)
	}
	c := jsonschema.NewCompiler()
	const url = "https://baz.local/registry.schema.json"
	if err := c.AddResource(url, doc); err != nil {
		return nil, fmt.Errorf("katalog şeması eklenemedi: %w", err)
	}
	s, err := c.Compile(url)
	if err != nil {
		return nil, fmt.Errorf("katalog şeması derlenemedi: %w", err)
	}
	return &Validator{schema: s}, nil
}

// Load reads and validates every catalog file in dir.
func Load(dir string) (Catalog, error) {
	v, err := NewValidator()
	if err != nil {
		return Catalog{}, err
	}
	return v.Load(os.DirFS(dir), dir)
}

// Load reads and validates every catalog file in fsys. name is used in messages.
func (v *Validator) Load(fsys fs.FS, name string) (Catalog, error) {
	items, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return Catalog{}, fmt.Errorf("model kataloğu okunamadı (%s): %w", name, err)
	}

	cat := Catalog{Dir: name}
	var problems []Problem
	for _, it := range items {
		file := it.Name()
		if strings.HasPrefix(file, ".") {
			continue
		}
		if it.IsDir() || filepath.Ext(file) != FileExt {
			problems = append(problems, Problem{File: file, Message: "katalogda yalnızca " + FileExt + " dosyaları bulunabilir"})
			continue
		}
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			problems = append(problems, Problem{File: file, Message: err.Error()})
			continue
		}
		entry, errs := v.Parse(file, data)
		if len(errs) > 0 {
			problems = append(problems, errs...)
			continue
		}
		cat.Entries = append(cat.Entries, entry)
	}
	if len(problems) > 0 {
		return Catalog{}, &ValidationError{Problems: problems}
	}
	sort.Slice(cat.Entries, func(i, j int) bool { return cat.Entries[i].Key < cat.Entries[j].Key })
	return cat, nil
}

// Parse validates one catalog file. file is its base name (<key>.yaml).
func (v *Validator) Parse(file string, data []byte) (Entry, []Problem) {
	fail := func(ptr, msg string) (Entry, []Problem) {
		return Entry{}, []Problem{{File: file, Pointer: ptr, Message: msg}}
	}
	if len(data) > maxEntryBytes {
		return fail("", fmt.Sprintf("dosya çok büyük (en fazla %d bayt)", maxEntryBytes))
	}

	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fail("", "YAML ayrıştırılamadı: "+err.Error())
	}
	if doc == nil {
		return fail("", "dosya boş")
	}
	// YAML → JSON: the schema validates exactly what the typed decode will see.
	raw, err := json.Marshal(doc)
	if err != nil {
		return fail("", "YAML, JSON'a dönüştürülemedi (desteklenmeyen değer türü): "+err.Error())
	}
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fail("", err.Error())
	}
	if err := v.schema.Validate(inst); err != nil {
		var ve *jsonschema.ValidationError
		if !errors.As(err, &ve) {
			return fail("", err.Error())
		}
		return Entry{}, schemaProblems(file, ve)
	}

	var e Entry
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return fail("", "beklenmeyen yapı: "+err.Error())
	}
	e.File = file

	if problems := semanticProblems(e); len(problems) > 0 {
		return Entry{}, problems
	}

	norm, err := json.Marshal(e)
	if err != nil {
		return fail("", err.Error())
	}
	sum := sha256.Sum256(norm)
	e.Hash = hex.EncodeToString(sum[:])
	return e, nil
}

// schemaProblems flattens the leaf errors of a schema validation.
func schemaProblems(file string, ve *jsonschema.ValidationError) []Problem {
	var out []Problem
	var walk func(u *jsonschema.OutputUnit)
	walk = func(u *jsonschema.OutputUnit) {
		if len(u.Errors) == 0 && u.Error != nil {
			ptr := u.InstanceLocation
			if ptr == "" {
				ptr = "/"
			}
			out = append(out, Problem{File: file, Pointer: ptr, Message: "şema: " + u.Error.String()})
			return
		}
		for i := range u.Errors {
			walk(&u.Errors[i])
		}
	}
	walk(ve.DetailedOutput())
	if len(out) == 0 {
		out = append(out, Problem{File: file, Message: "şema: " + ve.Error()})
	}
	return out
}

// semanticProblems checks the rules JSON Schema cannot express.
func semanticProblems(e Entry) []Problem {
	var out []Problem
	add := func(ptr, msg string) { out = append(out, Problem{File: e.File, Pointer: ptr, Message: msg}) }

	if want := e.Key + FileExt; e.File != want {
		add("/key", fmt.Sprintf("dosya adı anahtarla aynı olmalı (beklenen: %s)", want))
	}

	versions := map[string]bool{}
	for i, v := range e.Versions {
		vp := fmt.Sprintf("/versions/%d", i)
		if versions[v.Version] {
			add(vp+"/version", fmt.Sprintf("%q sürümü birden fazla kez tanımlı", v.Version))
		}
		versions[v.Version] = true

		langs := map[string]bool{}
		for j, l := range v.Languages {
			if langs[l.Code] {
				add(fmt.Sprintf("%s/languages/%d/code", vp, j), fmt.Sprintf("%q dili birden fazla kez tanımlı", l.Code))
			}
			langs[l.Code] = true
		}

		paths := map[string]bool{}
		for j, f := range v.Files {
			fp := fmt.Sprintf("%s/files/%d", vp, j)
			if paths[f.Path] {
				add(fp+"/path", fmt.Sprintf("%q dosyası birden fazla kez tanımlı", f.Path))
			}
			paths[f.Path] = true
			if !safeRelPath(f.Path) {
				add(fp+"/path", "yol göreli ve temiz olmalı ('..', '.', boş parça veya sonda '/' olamaz)")
			}
			if f.SizeBytes > LargeFileBytes && f.SHA256 == "" {
				add(fp+"/sha256", fmt.Sprintf("%d MiB'tan büyük dosyalar için SHA-256 zorunlu", LargeFileBytes>>20))
			}
		}

		if slices.Contains(v.Capabilities, "voice_cloning") && e.Task != "tts" && e.Task != "voice_conversion" {
			add(vp+"/capabilities", "voice_cloning yalnızca tts ve voice_conversion modellerinde olabilir")
		}
	}
	return out
}

// safeRelPath reports whether p is a clean, relative, slash-separated path
// that cannot escape the model directory.
func safeRelPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return false
	}
	if path.Clean(p) != p {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// FindDir resolves the catalog directory. An explicit path (BAZ_REGISTRY_DIR)
// must exist; otherwise registry/catalog is looked up from the working
// directory and its parent — the same places the .env file is looked for.
func FindDir(explicit string) (string, error) {
	if explicit != "" {
		if st, err := os.Stat(explicit); err != nil || !st.IsDir() {
			return "", fmt.Errorf("BAZ_REGISTRY_DIR bir dizin değil: %s", explicit)
		}
		return explicit, nil
	}
	for _, c := range []string{"registry/catalog", "../registry/catalog"} {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c, nil
		}
	}
	return "", errors.New("model kataloğu bulunamadı (registry/catalog); BAZ_REGISTRY_DIR ile belirtin")
}
