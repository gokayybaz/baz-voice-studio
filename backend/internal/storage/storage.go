// Package storage resolves paths inside the local data directory (baz-data/).
// Every path that reaches the file system from a catalog entry or a database
// row goes through Join: absolute paths, ".." segments and symlinked escapes
// are rejected, so a malformed catalog cannot write outside the root.
package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Well-known directories under the root (docs/architecture/infrastructure.md).
const (
	DirDownloads    = "models/downloads"
	DirInstalled    = "models/installed"
	DirEnvironments = "models/environments"
	DirLogs         = "logs"
	DirTemp         = "temp"
)

// ErrUnsafePath reports a relative path that would leave the root.
var ErrUnsafePath = errors.New("güvensiz yol")

// Root is the absolute data directory.
type Root struct{ dir string }

// Open resolves dir (relative paths against the working directory), creates
// it if needed and returns the root. Empty dir: <repository>/baz-data when the
// working directory is the repository or one of its direct children (backend/),
// else ./baz-data.
func Open(dir string) (Root, error) {
	if dir == "" {
		dir = defaultDir()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Root{}, fmt.Errorf("BAZ_DATA_DIR çözümlenemedi: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return Root{}, fmt.Errorf("veri dizini oluşturulamadı (%s): %w", abs, err)
	}
	// Symlinked roots (e.g. /tmp on macOS) are resolved once, so the escape
	// check in Join compares real paths.
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Root{}, fmt.Errorf("veri dizini çözümlenemedi (%s): %w", abs, err)
	}
	st, err := os.Stat(real)
	if err != nil || !st.IsDir() {
		return Root{}, fmt.Errorf("BAZ_DATA_DIR bir dizin değil: %s", real)
	}
	return Root{dir: real}, nil
}

func defaultDir() string {
	// The repository root is recognised by its model catalog.
	for _, c := range []string{".", ".."} {
		if st, err := os.Stat(filepath.Join(c, "registry", "catalog")); err == nil && st.IsDir() {
			return filepath.Join(c, "baz-data")
		}
	}
	return "baz-data"
}

// Dir is the absolute root.
func (r Root) Dir() string { return r.dir }

// Join returns the absolute path of rel inside the root. rel uses forward
// slashes (catalog and database form) and must stay inside the root.
func (r Root) Join(rel ...string) (string, error) {
	if r.dir == "" {
		return "", errors.New("veri dizini açılmadı")
	}
	parts := make([]string, 0, len(rel)+1)
	parts = append(parts, r.dir)
	for _, p := range rel {
		if err := checkRelative(p); err != nil {
			return "", err
		}
		parts = append(parts, filepath.FromSlash(p))
	}
	full := filepath.Join(parts...)
	if !within(r.dir, full) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, strings.Join(rel, "/"))
	}
	// An existing symlink on the way must not point outside the root.
	if real, err := evalExisting(full); err == nil && !within(r.dir, real) {
		return "", fmt.Errorf("%w: %q kök dışına bağlanıyor", ErrUnsafePath, strings.Join(rel, "/"))
	}
	return full, nil
}

func checkRelative(p string) error {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || filepath.IsAbs(p) {
		return fmt.Errorf("%w: %q", ErrUnsafePath, p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: %q", ErrUnsafePath, p)
		}
	}
	return nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// evalExisting resolves symlinks of the longest existing prefix of path.
func evalExisting(path string) (string, error) {
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest), nil
		}
		if filepath.Dir(p) == p {
			return "", errors.New("yol çözümlenemedi")
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

// FreeBytes reports the space available to unprivileged writers on the file
// system holding the root.
func (r Root) FreeBytes() (uint64, error) { return freeBytes(r.dir) }
