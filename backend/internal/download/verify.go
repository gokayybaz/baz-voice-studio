package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
)

// verifyFile compares a file's SHA-256 with the catalog digest. On mismatch
// the file is removed, so continuing the download fetches it again, and a
// permanent error is returned: the same bytes would fail the same way.
// progress receives every byte read.
func verifyFile(ctx context.Context, path, want string, progress func(int64)) error {
	f, err := os.Open(path) //nolint:gosec // path comes from storage.Root.Join
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return permanent("doğrulanacak dosya diskte yok")
		}
		return err
	}
	h := sha256.New()
	_, err = io.CopyBuffer(h, &ctxReader{ctx: ctx, r: f, progress: progress}, make([]byte, copyBufferSize))
	_ = f.Close()
	if err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != strings.ToLower(want) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return permanent("SHA-256 özeti katalogla uyuşmuyor (beklenen %s…, bulunan %s…); dosya silindi, yeniden denenirse yeniden iner", want[:12], got[:12])
	}
	return nil
}

// ctxReader stops reading when ctx ends and reports progress.
type ctxReader struct {
	ctx      context.Context
	r        io.Reader
	progress func(int64)
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	if n > 0 {
		c.progress(int64(n))
	}
	return n, err
}
