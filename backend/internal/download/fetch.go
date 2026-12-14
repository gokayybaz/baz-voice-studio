// Package download fetches model files from the Hugging Face Hub into the data
// directory (ADR-028). Downloads resume from partial files with HTTP Range
// requests, can be paused and cancelled from another process through the
// database row, and stop with a clear error when the Hub disagrees with the
// catalog about a file's size.
package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// PartSuffix marks a file that is still being downloaded.
const PartSuffix = ".part"

const copyBufferSize = 1 << 20

// permanentError stops a download without retrying: the same request would
// fail the same way.
type permanentError struct{ msg string }

func (e *permanentError) Error() string { return e.msg }

func permanent(format string, args ...any) error {
	return &permanentError{msg: fmt.Sprintf(format, args...)}
}

// IsPermanent reports whether err will not go away by retrying.
func IsPermanent(err error) bool {
	var p *permanentError
	return errors.As(err, &p)
}

// FileURL is the Hub address of one file at a fixed revision. Each path
// segment is escaped; the catalog schema already restricts the characters.
func FileURL(endpoint, repo, revision, path string) string {
	segs := strings.Split(path, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.TrimRight(endpoint, "/") + "/" + repo + "/resolve/" + revision + "/" + strings.Join(segs, "/")
}

// fetchFile downloads src into dest, resuming from dest+".part". size is the
// catalog size; a response that disagrees is rejected before any byte is
// written. progress receives every byte written; a negative value means the
// partial file was discarded (the server ignored the Range header).
func fetchFile(ctx context.Context, client *http.Client, userAgent, src, dest string, size int64, progress func(int64)) error {
	if st, err := os.Stat(dest); err == nil {
		if st.Size() == size {
			return nil
		}
		// A finished file with the wrong size: start over.
		if err := os.Remove(dest); err != nil {
			return err
		}
	}
	part := dest + PartSuffix
	offset := int64(0)
	if st, err := os.Stat(part); err == nil {
		offset = st.Size()
	}
	if offset > size {
		if err := os.Truncate(part, 0); err != nil {
			return err
		}
		progress(-offset)
		offset = 0
	}
	if offset == size {
		return os.Rename(part, dest)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return permanent("geçersiz indirme adresi: %v", err)
	}
	req.Header.Set("User-Agent", userAgent)
	// Compression would make Content-Length and Range refer to encoded bytes.
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("hub'a ulaşılamadı: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusPartialContent:
		start, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || start != offset {
			return fmt.Errorf("sunucu beklenmeyen bir aralık döndürdü: %q", resp.Header.Get("Content-Range"))
		}
		if total >= 0 && total != size {
			return permanent("boyut uyuşmuyor: katalog %d bayt, Hub %d bayt", size, total)
		}
	case http.StatusOK:
		if resp.ContentLength >= 0 && resp.ContentLength != size {
			return permanent("boyut uyuşmuyor: katalog %d bayt, Hub %d bayt", size, resp.ContentLength)
		}
		if offset > 0 {
			// Range ignored: the whole file follows.
			if err := os.Truncate(part, 0); err != nil {
				return err
			}
			progress(-offset)
			offset = 0
		}
	case http.StatusRequestedRangeNotSatisfiable:
		// The partial file does not fit the remote one: start over next try.
		if err := os.Truncate(part, 0); err != nil {
			return err
		}
		progress(-offset)
		return errors.New("kısmi dosya sunucudakiyle uyuşmadı; baştan indirilecek")
	case http.StatusUnauthorized, http.StatusForbidden:
		return permanent("dosyaya erişilemiyor (HTTP %d): depo erişim kısıtlı ya da herkese açık değil", resp.StatusCode)
	case http.StatusNotFound:
		return permanent("dosya bu revizyonda yok (HTTP 404)")
	default:
		return fmt.Errorf("hub HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	want := size - offset
	// One byte more than expected reveals an oversized body.
	written, copyErr := io.CopyBuffer(&progressWriter{w: f, progress: progress}, io.LimitReader(resp.Body, want+1), make([]byte, copyBufferSize))
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("indirme kesildi: %w", copyErr)
	}
	if written > want {
		_ = os.Truncate(part, 0)
		progress(-(offset + written))
		return permanent("Hub katalogdakinden büyük bir dosya gönderdi (%d bayttan fazla)", size)
	}
	if written < want {
		return fmt.Errorf("bağlantı erken kapandı: %d/%d bayt", offset+written, size)
	}
	if syncErr != nil {
		return syncErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(part, dest)
}

type progressWriter struct {
	w        io.Writer
	progress func(int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if n > 0 {
		p.progress(int64(n))
	}
	return n, err
}

// parseContentRange reads "bytes start-end/total"; total is -1 for "*".
func parseContentRange(v string) (start, total int64, ok bool) {
	rest, found := strings.CutPrefix(v, "bytes ")
	if !found {
		return 0, 0, false
	}
	rng, tot, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, false
	}
	s, _, found := strings.Cut(rng, "-")
	if !found {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(s, 10, 64)
	if err != nil || start < 0 {
		return 0, 0, false
	}
	if tot == "*" {
		return start, -1, true
	}
	total, err = strconv.ParseInt(tot, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return start, total, true
}
