package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
)

// Download statuses (model_downloads.status).
const (
	StatusPending     = "pending"
	StatusDownloading = "downloading"
	StatusVerifying   = "verifying"
	StatusPaused      = "paused"
	StatusCompleted   = "completed"
	StatusFailed      = "failed"
	StatusCancelled   = "cancelled"
)

// File is one entry of the catalog file list stored with the download.
type File struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256,omitempty"`
}

// Store is the part of *dbgen.Queries the runner needs.
type Store interface {
	GetDownload(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error)
	StartDownload(ctx context.Context, arg dbgen.StartDownloadParams) (uuid.UUID, error)
	UpdateDownloadProgress(ctx context.Context, arg dbgen.UpdateDownloadProgressParams) (string, error)
	BeginVerification(ctx context.Context, arg dbgen.BeginVerificationParams) (uuid.UUID, error)
	CompleteDownload(ctx context.Context, arg dbgen.CompleteDownloadParams) (uuid.UUID, error)
	FailDownload(ctx context.Context, arg dbgen.FailDownloadParams) (uuid.UUID, error)
	RecordPausedProgress(ctx context.Context, arg dbgen.RecordPausedProgressParams) error
}

// Options configure a Runner. Zero values take the defaults.
type Options struct {
	Endpoint  string // Hugging Face base URL
	UserAgent string
	Client    *http.Client
	// Notify is called after every state or progress change (event bus).
	Notify func(ctx context.Context, id uuid.UUID)
	Logger *slog.Logger

	ProgressInterval time.Duration // progress write + stop check; default 1 s
	StallTimeout     time.Duration // no byte for this long → retry; default 60 s
	Retries          int           // transient failures per file; default 3
	Backoff          func(attempt int) time.Duration
	// DiskReserve is the free space kept on top of the remaining bytes
	// (fraction of the remaining bytes); default 0.1.
	DiskReserve float64
	FreeBytes   func() (uint64, error)
}

// Runner executes downloads. Safe for concurrent use.
type Runner struct {
	store Store
	root  storage.Root
	opt   Options
	// beforeVerify runs before each file is hashed (tests).
	beforeVerify func(path string)
}

// NewRunner creates a runner writing under root.
func NewRunner(store Store, root storage.Root, opt Options) *Runner {
	if opt.Client == nil {
		// No overall timeout: files are gigabytes. Stalls are caught by StallTimeout.
		opt.Client = &http.Client{}
	}
	if opt.ProgressInterval <= 0 {
		opt.ProgressInterval = time.Second
	}
	if opt.StallTimeout <= 0 {
		opt.StallTimeout = 60 * time.Second
	}
	if opt.Retries <= 0 {
		opt.Retries = 3
	}
	if opt.Backoff == nil {
		opt.Backoff = func(attempt int) time.Duration { return time.Duration(attempt*attempt) * 2 * time.Second }
	}
	if opt.DiskReserve <= 0 {
		opt.DiskReserve = 0.1
	}
	if opt.FreeBytes == nil {
		opt.FreeBytes = root.FreeBytes
	}
	if opt.Notify == nil {
		opt.Notify = func(context.Context, uuid.UUID) {}
	}
	if opt.Logger == nil {
		opt.Logger = slog.New(slog.DiscardHandler)
	}
	return &Runner{store: store, root: root, opt: opt}
}

var (
	errStopped = errors.New("indirme duraklatıldı ya da iptal edildi")
	errStalled = errors.New("bağlantı yanıt vermiyor")
)

// Run downloads every file of a download and verifies the SHA-256 of every
// file the catalog has a digest for. It returns nil when the download
// completed, failed (recorded on the row) or was paused/cancelled meanwhile.
// It returns the context error when ctx ends (worker shutdown): the row stays
// "downloading" and the requeued task continues from the partial files.
func (r *Runner) Run(ctx context.Context, id uuid.UUID, attempt int32) error {
	if _, err := r.store.StartDownload(ctx, dbgen.StartDownloadParams{ID: id, Attempt: attempt}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // paused, cancelled or superseded by a newer attempt
		}
		return err
	}
	r.opt.Notify(ctx, id)

	d, err := r.store.GetDownload(ctx, id)
	if err != nil {
		return err
	}
	logger := r.opt.Logger.With(slog.String("download_id", id.String()), slog.String("model", d.ModelKey), slog.String("version", d.Version))
	err = r.download(ctx, d, attempt, logger)
	switch {
	case err == nil:
		verified := ToAPI(d).BytesToVerify
		if _, err := r.store.CompleteDownload(ctx, dbgen.CompleteDownloadParams{ID: id, Attempt: attempt, BytesVerified: verified}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		logger.InfoContext(ctx, "model indirildi ve doğrulandı", slog.Int64("bytes", d.BytesTotal))
	case errors.Is(err, errStopped):
		// The API changed the status; on cancel the files go too (the API also
		// removes them, but this worker may have recreated a directory meanwhile).
		if cur, gerr := r.store.GetDownload(ctx, id); gerr == nil && cur.Status == StatusCancelled {
			r.removeFiles(d.StorageDir, logger)
		}
	case ctx.Err() != nil:
		return ctx.Err()
	default:
		msg := err.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		logger.WarnContext(ctx, "model indirilemedi", slog.Any("error", err))
		// What is on disk now: a file that failed verification was removed.
		onDisk := r.bytesOnDisk(d)
		if _, ferr := r.store.FailDownload(ctx, dbgen.FailDownloadParams{ID: id, Attempt: attempt, Error: &msg, BytesDone: onDisk}); ferr != nil && !errors.Is(ferr, pgx.ErrNoRows) {
			return ferr
		}
	}
	r.opt.Notify(ctx, id)
	return nil
}

func (r *Runner) download(ctx context.Context, d dbgen.ModelDownloadsView, attempt int32, logger *slog.Logger) error {
	var files []File
	if err := json.Unmarshal(d.Files, &files); err != nil || len(files) == 0 {
		return permanent("indirme kaydındaki dosya listesi okunamadı")
	}
	dir, err := r.root.Join(d.StorageDir)
	if err != nil {
		return permanent("%v", err)
	}
	targets := make([]string, len(files))
	for i, f := range files {
		if targets[i], err = r.root.Join(d.StorageDir, f.Path); err != nil {
			return permanent("%v", err)
		}
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	unlock, err := lockDir(ctx, filepath.Join(dir, ".lock"))
	if err != nil {
		return err
	}
	defer unlock()
	var done int64
	for i, f := range files {
		done += existingBytes(targets[i], f.SizeBytes)
	}
	if err := r.checkDisk(d.BytesTotal - done); err != nil {
		return err
	}

	var progress atomic.Int64
	progress.Store(done)
	var current atomic.Pointer[string]
	// ph is the phase the row is in; the watcher writes progress for it. The
	// switch to verification holds ph.mu so no progress write sees a stale phase.
	ph := &phase{status: StatusDownloading}
	// attempt is cancelled by the watcher when the connection stalls; runCtx
	// when the row is no longer "downloading" (pause/cancel).
	var attemptCancel atomic.Pointer[context.CancelCauseFunc]
	runCtx, stop := context.WithCancelCause(ctx)
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		r.watch(runCtx, stop, d.ID, attempt, ph, &progress, &current, func() {
			if c := attemptCancel.Load(); c != nil {
				(*c)(errStalled)
			}
		})
	}()
	defer func() {
		stop(nil)
		<-watchDone
		if errors.Is(context.Cause(runCtx), errStopped) && ph.get() == StatusDownloading {
			// Paused: store what is on disk (the last tick may be a second old).
			// A no-op unless the row is paused with this attempt.
			_ = r.store.RecordPausedProgress(context.WithoutCancel(ctx), dbgen.RecordPausedProgressParams{ID: d.ID, Attempt: attempt, BytesDone: progress.Load()})
		}
	}()

	for i, f := range files {
		current.Store(&f.Path)
		if err := os.MkdirAll(filepath.Dir(targets[i]), 0o750); err != nil {
			return err
		}
		src := FileURL(r.opt.Endpoint, d.SourceRepository, d.SourceRevision, f.Path)
		for try := 1; ; try++ {
			actx, acancel := context.WithCancelCause(runCtx)
			attemptCancel.Store(&acancel)
			err := fetchFile(actx, r.opt.Client, r.opt.UserAgent, src, targets[i], f.SizeBytes, func(n int64) { progress.Add(n) })
			stalled := errors.Is(context.Cause(actx), errStalled)
			attemptCancel.Store(nil)
			acancel(nil)
			if err == nil {
				break
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if cause := context.Cause(runCtx); cause != nil {
				return cause // errStopped
			}
			if stalled {
				err = fmt.Errorf("%w: %s boyunca veri gelmedi", errStalled, r.opt.StallTimeout)
			}
			if IsPermanent(err) || try > r.opt.Retries {
				return fmt.Errorf("%s: %w", f.Path, err)
			}
			logger.WarnContext(ctx, "dosya indirilemedi; yeniden deneniyor", slog.String("file", f.Path), slog.Int("try", try), slog.Any("error", err))
			select {
			case <-runCtx.Done():
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return context.Cause(runCtx)
			case <-time.After(r.opt.Backoff(try)):
			}
		}
	}

	// Every byte is on disk: verify.
	ph.mu.Lock()
	_, err = r.store.BeginVerification(ctx, dbgen.BeginVerificationParams{ID: d.ID, Attempt: attempt})
	if err == nil {
		ph.status = StatusVerifying
		progress.Store(0)
		current.Store(nil)
	}
	ph.mu.Unlock()
	if errors.Is(err, pgx.ErrNoRows) {
		stop(errStopped)
		return errStopped
	}
	if err != nil {
		return err
	}
	r.opt.Notify(ctx, d.ID)
	for i, f := range files {
		if f.SHA256 == "" {
			continue // small files without a catalog digest: the size was checked
		}
		current.Store(&f.Path)
		if r.beforeVerify != nil {
			r.beforeVerify(f.Path)
		}
		if err := verifyFile(runCtx, targets[i], f.SHA256, func(n int64) { progress.Add(n) }); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if cause := context.Cause(runCtx); cause != nil {
				return cause
			}
			return fmt.Errorf("%s: %w", f.Path, err)
		}
	}
	return nil
}

// phase is the row status the runner is writing progress for.
type phase struct {
	mu     sync.Mutex
	status string
}

func (p *phase) get() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

// bytesOnDisk is the download's progress as the files on disk show it.
func (r *Runner) bytesOnDisk(d dbgen.ModelDownloadsView) *int64 {
	var files []File
	if err := json.Unmarshal(d.Files, &files); err != nil {
		return nil
	}
	var n int64
	for _, f := range files {
		target, err := r.root.Join(d.StorageDir, f.Path)
		if err != nil {
			return nil
		}
		n += existingBytes(target, f.SizeBytes)
	}
	return &n
}

// watch records progress every interval and stops the download when the row
// is no longer "downloading" (paused or cancelled by the API, possibly from
// another process). When no byte arrived for StallTimeout it calls stall,
// which aborts the current request so it is retried.
func (r *Runner) watch(ctx context.Context, stop context.CancelCauseFunc, id uuid.UUID, attempt int32, ph *phase, progress *atomic.Int64, current *atomic.Pointer[string], stall func()) {
	ticker := time.NewTicker(r.opt.ProgressInterval)
	defer ticker.Stop()
	last := progress.Load()
	lastMove := time.Now()
	lastPhase := StatusDownloading
	var speed float64
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			ph.mu.Lock()
			status := ph.status
			cur := progress.Load()
			if status != lastPhase {
				// Verification started: its counter starts from zero.
				lastPhase, last, speed, lastMove = status, 0, 0, now
			}
			delta := cur - last
			if delta > 0 {
				lastMove = now
			} else if status == StatusDownloading && now.Sub(lastMove) >= r.opt.StallTimeout {
				stall()
				lastMove = now // the retry gets a full StallTimeout of its own
			}
			last = cur
			// Exponential smoothing keeps the number readable on a bursty CDN.
			inst := float64(max(delta, 0)) / r.opt.ProgressInterval.Seconds()
			if speed == 0 {
				speed = inst
			} else {
				speed = 0.3*inst + 0.7*speed
			}
			bps := int64(speed)
			_, err := r.store.UpdateDownloadProgress(ctx, dbgen.UpdateDownloadProgressParams{
				ID: id, Attempt: attempt, Status: status, Bytes: cur, SpeedBps: &bps, CurrentFile: current.Load(),
			})
			ph.mu.Unlock()
			if errors.Is(err, pgx.ErrNoRows) {
				stop(errStopped)
				return
			}
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				r.opt.Logger.WarnContext(ctx, "indirme ilerlemesi kaydedilemedi", slog.Any("error", err))
				continue
			}
			r.opt.Notify(ctx, id)
		}
	}
}

func (r *Runner) checkDisk(remaining int64) error {
	if remaining <= 0 {
		return nil
	}
	free, err := r.opt.FreeBytes()
	if err != nil {
		return nil //nolint:nilerr // unknown free space must not block downloads
	}
	need := uint64(float64(remaining) * (1 + r.opt.DiskReserve))
	if free < need {
		return permanent("yetersiz disk alanı: %s gerekli, %s boş", humanBytes(need), humanBytes(free))
	}
	return nil
}

func (r *Runner) removeFiles(storageDir string, logger *slog.Logger) {
	if err := RemoveFiles(r.root, storageDir); err != nil {
		logger.Warn("indirme dosyaları silinemedi", slog.Any("error", err))
	}
}

// RemoveFiles deletes a download's directory. A missing directory is fine.
func RemoveFiles(root storage.Root, storageDir string) error {
	dir, err := root.Join(storageDir)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// existingBytes counts what is already on disk for one file.
func existingBytes(target string, size int64) int64 {
	if st, err := os.Stat(target); err == nil && st.Size() == size {
		return size
	}
	if st, err := os.Stat(target + PartSuffix); err == nil && st.Size() <= size {
		return st.Size()
	}
	return 0
}

func humanBytes(n uint64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "kMGTPE"[exp])
}

// StorageDir is the relative directory of a download.
func StorageDir(id uuid.UUID) string { return storage.DirDownloads + "/" + id.String() }
