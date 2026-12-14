package download

import (
	"bytes"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeHub serves files like huggingface.co/{repo}/resolve/{rev}/{path},
// with Range support (http.ServeContent) and knobs for failure modes.
type fakeHub struct {
	t     *testing.T
	srv   *httptest.Server
	mu    sync.Mutex
	files map[string][]byte // "repo/rev/path" → content

	ranges      []string // Range header of every request, in order
	failNext    int      // answer the next N requests with 503
	ignoreRange bool
	sizeLie     int64         // advertise this Content-Length instead (0: off)
	chunk       int           // write in chunks of this size (0: at once)
	chunkDelay  time.Duration // pause after each chunk
	stallOnce   time.Duration // first request: send headers, then hang this long
	status      int           // fixed status for every request (0: off)
}

func newFakeHub(t *testing.T) *fakeHub {
	h := &fakeHub{t: t, files: map[string][]byte{}}
	h.srv = httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *fakeHub) add(repo, rev, path string, size int) []byte {
	b := make([]byte, size)
	_, _ = rand.Read(b)
	h.mu.Lock()
	h.files[repo+"/"+rev+"/"+path] = b
	h.mu.Unlock()
	return b
}

// set changes knobs while requests may be in flight.
func (h *fakeHub) set(f func(h *fakeHub)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f(h)
}

func (h *fakeHub) requests() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.ranges...)
}

func (h *fakeHub) serve(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	h.ranges = append(h.ranges, r.Header.Get("Range"))
	fail := h.failNext > 0
	if fail {
		h.failNext--
	}
	stall := h.stallOnce
	h.stallOnce = 0
	ignoreRange, sizeLie, chunk, delay, status := h.ignoreRange, h.sizeLie, h.chunk, h.chunkDelay, h.status
	// /{owner}/{name}/resolve/{rev}/{path...}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 5)
	var content []byte
	ok := false
	if len(parts) == 5 && parts[2] == "resolve" {
		content, ok = h.files[parts[0]+"/"+parts[1]+"/"+parts[3]+"/"+parts[4]]
	}
	h.mu.Unlock()

	switch {
	case status != 0:
		w.WriteHeader(status)
		return
	case fail:
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	case !ok:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if stall > 0 {
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(stall):
		}
		return
	}
	if sizeLie > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(sizeLie, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(content)
		return
	}
	if ignoreRange {
		r.Header.Del("Range")
	}
	if chunk > 0 {
		http.ServeContent(&slowWriter{ResponseWriter: w, chunk: chunk, delay: delay, ctx: r}, r, "", time.Time{}, bytes.NewReader(content))
		return
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
}

// slowWriter throttles the body so tests can act mid-download.
type slowWriter struct {
	http.ResponseWriter
	chunk int
	delay time.Duration
	ctx   *http.Request
}

func (s *slowWriter) Write(b []byte) (int, error) {
	written := 0
	for len(b) > 0 {
		n := min(s.chunk, len(b))
		m, err := s.ResponseWriter.Write(b[:n])
		written += m
		if err != nil {
			return written, err
		}
		s.ResponseWriter.(http.Flusher).Flush()
		b = b[n:]
		select {
		case <-s.ctx.Context().Done():
			return written, s.ctx.Context().Err()
		case <-time.After(s.delay):
		}
	}
	return written, nil
}
