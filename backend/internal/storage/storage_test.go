package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestJoinRejectsEscapes(t *testing.T) {
	root, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "/etc/passwd", "../x", "a/../../x", "a//b", "./a", "a/.", `a\b`} {
		if _, err := root.Join(bad); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("Join(%q) hatası = %v, beklenen ErrUnsafePath", bad, err)
		}
	}
	got, err := root.Join(DirDownloads, "abc", "sub/model.bin")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root.Dir(), "models", "downloads", "abc", "sub", "model.bin"); got != want {
		t.Fatalf("Join = %q, beklenen %q", got, want)
	}
}

func TestJoinRejectsSymlinkOutsideRoot(t *testing.T) {
	outside := t.TempDir()
	root, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root.Dir(), "link")); err != nil {
		t.Skip("symlink oluşturulamadı:", err)
	}
	if _, err := root.Join("link/x.bin"); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("kök dışına bağlanan symlink kabul edildi: %v", err)
	}
}

func TestOpenCreatesAndResolves(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "data")
	root, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(root.Dir()); err != nil || !st.IsDir() {
		t.Fatalf("dizin oluşturulmadı: %v", err)
	}
	if free, err := root.FreeBytes(); err != nil || free == 0 {
		t.Fatalf("FreeBytes = %d, %v", free, err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(file); err == nil {
		t.Fatal("dosya veri dizini olarak kabul edildi")
	}
}
