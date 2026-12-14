package hfhub

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const xttsRev = "6c2b0d75eae4b7047358e3b6bd9325f857d43f77"

// serve answers every request with handler and records the request URL.
func serve(t *testing.T, handler http.HandlerFunc) (*Client, *[]*http.Request) {
	t.Helper()
	var seen []*http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, "test", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return c, &seen
}

func TestRevisionParsesRealResponse(t *testing.T) {
	// testdata: Hub'ın 2026-12-14'teki gerçek yanıtından kısaltıldı.
	body, err := os.ReadFile("testdata/xtts-v2-revision.json")
	if err != nil {
		t.Fatal(err)
	}
	c, seen := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})

	rev, err := c.Revision(context.Background(), "coqui/XTTS-v2", xttsRev)
	if err != nil {
		t.Fatal(err)
	}
	req := (*seen)[0]
	if got := req.URL.RequestURI(); got != "/api/models/coqui/XTTS-v2/revision/"+xttsRev+"?blobs=true" {
		t.Errorf("istek adresi: %s", got)
	}
	if ua := req.Header.Get("User-Agent"); ua != "baz-voice-studio/test" {
		t.Errorf("User-Agent: %q", ua)
	}
	if req.Header.Get("Authorization") != "" {
		t.Error("token gönderilmemeli")
	}

	if rev.SHA != xttsRev || rev.Gated != "none" || rev.License != "other" ||
		rev.PipelineTag != "text-to-speech" || rev.LibraryName != "coqui" {
		t.Errorf("üst veri: %+v", rev)
	}
	if rev.Downloads == nil || *rev.Downloads <= 0 || rev.Likes == nil || rev.LastModified == nil {
		t.Errorf("sayılar/tarih eksik: %+v", rev)
	}
	if !rev.LastModified.Equal(time.Date(2023, 12, 11, 17, 50, 0, 0, time.UTC)) {
		t.Errorf("lastModified: %v", rev.LastModified)
	}
	files := map[string]File{}
	for _, f := range rev.Files {
		files[f.Path] = f
	}
	if f := files["model.pth"]; f.Size != 1867929118 ||
		f.SHA256 != "c7ea20001c6a0a841c77e252d8409f6a74fb423e79b3206a0771ba5989776187" {
		t.Errorf("LFS dosyası: %+v", f)
	}
	if f := files["config.json"]; f.Size != 4368 || f.SHA256 != "" {
		t.Errorf("LFS olmayan dosya: %+v", f)
	}
}

func TestRevisionErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		headers map[string]string
		want    error
		wantMsg string
	}{
		{"olmayan revizyon", 404, map[string]string{"X-Error-Code": "RevisionNotFound"}, ErrRevisionNotFound, ""},
		{"olmayan ya da özel depo (Hub 401 döner)", 401, map[string]string{"X-Error-Message": "Invalid username or password."}, ErrRepositoryUnavailable, ""},
		{"aynada olmayan depo", 404, nil, ErrRepositoryUnavailable, ""},
		{"hız sınırı", 429, map[string]string{"X-Error-Message": "Too many requests"}, nil, "HTTP 429: Too many requests"},
		{"sunucu hatası", 502, nil, nil, "HTTP 502: Bad Gateway"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.status)
			})
			_, err := c.Revision(context.Background(), "a/b", xttsRev)
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("hata %v, beklenen %v", err, tc.want)
			}
			if tc.wantMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantMsg) ||
					errors.Is(err, ErrRepositoryUnavailable) || errors.Is(err, ErrRevisionNotFound) {
					t.Fatalf("geçici hata bekleniyordu: %v", err)
				}
			}
		})
	}
}

func TestRevisionRejectsOtherCommit(t *testing.T) {
	c, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sha":"` + strings.Repeat("b", 40) + `","siblings":[]}`))
	})
	if _, err := c.Revision(context.Background(), "a/b", xttsRev); err == nil ||
		!strings.Contains(err.Error(), "başka bir revizyon") {
		t.Fatalf("hata: %v", err)
	}
}

func TestRevisionParsesGatedAndLicenseVariants(t *testing.T) {
	c, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sha":"` + xttsRev + `","gated":"manual","cardData":{"license":["MIT","apache-2.0"]},"siblings":[{"rfilename":"x.bin","lfs":{"sha256":"ABC","size":7}}]}`))
	})
	rev, err := c.Revision(context.Background(), "a/b", xttsRev)
	if err != nil {
		t.Fatal(err)
	}
	if rev.Gated != "manual" || rev.License != "mit,apache-2.0" || rev.Downloads != nil {
		t.Errorf("%+v", rev)
	}
	if rev.Files[0] != (File{Path: "x.bin", Size: 7, SHA256: "abc"}) {
		t.Errorf("boyut LFS'ten, özet küçük harfle: %+v", rev.Files[0])
	}
}

func TestRevisionEscapesPathAndValidatesRepo(t *testing.T) {
	c, seen := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	_, _ = c.Revision(context.Background(), "o w/n?x", xttsRev)
	if got := (*seen)[0].URL.EscapedPath(); got != "/api/models/o%20w/n%3Fx/revision/"+xttsRev {
		t.Errorf("kaçışlanmamış yol: %s", got)
	}
	for _, repo := range []string{"tek", "/b", "a/", "a/b/c"} {
		if _, err := c.Revision(context.Background(), repo, xttsRev); err == nil {
			t.Errorf("%q kabul edilmemeli", repo)
		}
	}
	if len(*seen) != 1 {
		t.Errorf("geçersiz depo adıyla istek gönderildi")
	}
}

func TestRevisionNetworkError(t *testing.T) {
	c, err := New("http://127.0.0.1:1", "test", &http.Client{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Revision(context.Background(), "a/b", xttsRev); err == nil ||
		!strings.Contains(err.Error(), "ulaşılamadı") {
		t.Fatalf("hata: %v", err)
	}
}

func TestNewValidatesEndpoint(t *testing.T) {
	for _, ep := range []string{"ftp://x", "huggingface.co", "http://"} {
		if _, err := New(ep, "v", nil); err == nil {
			t.Errorf("%q kabul edilmemeli", ep)
		}
	}
	c, err := New("", "v", nil)
	if err != nil || c.endpoint != DefaultEndpoint {
		t.Errorf("varsayılan: %v %v", c, err)
	}
}
