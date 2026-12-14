package download

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const testRev = "0123456789abcdef0123456789abcdef01234567"

func fetchFromHub(t *testing.T, h *fakeHub, dest string, size int64) (int64, error) {
	t.Helper()
	var total int64
	err := fetchFile(context.Background(), http.DefaultClient, "test", FileURL(h.srv.URL, "org/model", testRev, "w/model.bin"), dest, size, func(n int64) { total += n })
	return total, err
}

func TestFetchFileResumesFromPartialFile(t *testing.T) {
	h := newFakeHub(t)
	content := h.add("org/model", testRev, "w/model.bin", 10_000)
	dest := filepath.Join(t.TempDir(), "model.bin")
	if err := os.WriteFile(dest+PartSuffix, content[:4000], 0o644); err != nil {
		t.Fatal(err)
	}
	progress, err := fetchFromHub(t, h, dest, int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, content) {
		t.Fatal("birleştirilen dosya içerikle aynı değil")
	}
	if _, err := os.Stat(dest + PartSuffix); !os.IsNotExist(err) {
		t.Fatal(".part dosyası kalmamalı")
	}
	if progress != 6000 {
		t.Fatalf("ilerleme = %d, beklenen 6000", progress)
	}
	if reqs := h.requests(); len(reqs) != 1 || reqs[0] != "bytes=4000-" {
		t.Fatalf("Range başlıkları = %q", reqs)
	}

	// Tamamlanmış dosya yeniden istenmez.
	if _, err := fetchFromHub(t, h, dest, int64(len(content))); err != nil || len(h.requests()) != 1 {
		t.Fatalf("tamamlanmış dosya yeniden indirildi: %v %q", err, h.requests())
	}
}

func TestFetchFileRestartsWhenRangeIgnored(t *testing.T) {
	h := newFakeHub(t)
	h.ignoreRange = true
	content := h.add("org/model", testRev, "w/model.bin", 5000)
	dest := filepath.Join(t.TempDir(), "model.bin")
	if err := os.WriteFile(dest+PartSuffix, content[:1000], 0o644); err != nil {
		t.Fatal(err)
	}
	progress, err := fetchFromHub(t, h, dest, 5000)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dest); !bytes.Equal(got, content) {
		t.Fatal("Range yok sayıldığında dosya yinelenmiş baytlarla birleşti")
	}
	if progress != 4000 { // -1000 + 5000
		t.Fatalf("net ilerleme = %d, beklenen 4000", progress)
	}
}

func TestFetchFileErrors(t *testing.T) {
	cases := map[string]struct {
		setup     func(h *fakeHub)
		size      int64
		permanent bool
	}{
		"Hub'daki boyut farklı": {setup: func(*fakeHub) {}, size: 999, permanent: true},
		"yanlış Content-Length": {setup: func(h *fakeHub) { h.sizeLie = 2000 }, size: 1000, permanent: true},
		"erişim kısıtlı":        {setup: func(h *fakeHub) { h.status = http.StatusUnauthorized }, size: 1000, permanent: true},
		"dosya yok":             {setup: func(h *fakeHub) { h.status = http.StatusNotFound }, size: 1000, permanent: true},
		"sunucu hatası":         {setup: func(h *fakeHub) { h.failNext = 1 }, size: 1000, permanent: false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newFakeHub(t)
			h.add("org/model", testRev, "w/model.bin", 1000)
			tc.setup(h)
			dest := filepath.Join(t.TempDir(), "model.bin")
			progress, err := fetchFromHub(t, h, dest, tc.size)
			if err == nil {
				t.Fatal("hata bekleniyordu")
			}
			if IsPermanent(err) != tc.permanent {
				t.Fatalf("kalıcı = %v, beklenen %v (%v)", IsPermanent(err), tc.permanent, err)
			}
			if progress != 0 {
				t.Fatalf("hatalı yanıtta %d bayt yazıldı", progress)
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatal("hatalı yanıtta hedef dosya oluştu")
			}
		})
	}
}

func TestFetchFileKeepsBytesWhenConnectionDrops(t *testing.T) {
	h := newFakeHub(t)
	content := h.add("org/model", testRev, "w/model.bin", 64_000)
	h.chunk, h.chunkDelay = 8000, 5*time.Millisecond
	dest := filepath.Join(t.TempDir(), "model.bin")
	ctx, cancel := context.WithCancel(context.Background())
	var got int64
	err := fetchFile(ctx, http.DefaultClient, "test", FileURL(h.srv.URL, "org/model", testRev, "w/model.bin"), dest, int64(len(content)), func(n int64) {
		got += n
		if got >= 16_000 {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("iptal edilen indirme başarılı döndü")
	}
	st, serr := os.Stat(dest + PartSuffix)
	if serr != nil || st.Size() != got || got == 0 {
		t.Fatalf(".part boyutu = %v (%v), ilerleme %d", st, serr, got)
	}
	// Devam: kalan baytlar istenir ve dosya tamamlanır.
	h.chunk = 0
	if _, err := fetchFromHub(t, h, dest, int64(len(content))); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); !bytes.Equal(b, content) {
		t.Fatal("devam eden dosya bozuk")
	}
}

func TestParseContentRange(t *testing.T) {
	for in, want := range map[string][3]int64{
		"bytes 10-99/100": {10, 100, 1},
		"bytes 0-0/*":     {0, -1, 1},
		"bytes */100":     {0, 0, 0},
		"items 1-2/3":     {0, 0, 0},
		"":                {0, 0, 0},
	} {
		start, total, ok := parseContentRange(in)
		if ok != (want[2] == 1) || (ok && (start != want[0] || total != want[1])) {
			t.Errorf("%q → %d %d %v", in, start, total, ok)
		}
	}
}

func TestFileURLEscapesSegments(t *testing.T) {
	got := FileURL("https://huggingface.co/", "org/model", testRev, "sub dir/a+b.bin")
	want := "https://huggingface.co/org/model/resolve/" + testRev + "/sub%20dir/a+b.bin"
	if got != want {
		t.Fatalf("%s != %s", got, want)
	}
}

func testLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
