package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
)

// Service errors. The HTTP layer maps them to 404 / 409 / 503.
var (
	ErrNotFound         = errors.New("indirme bulunamadı")
	ErrTargetNotFound   = errors.New("model ya da sürüm katalogda yok veya etkin değil")
	ErrAlreadyExists    = errors.New("bu sürüm için zaten bir indirme var")
	ErrInvalidState     = errors.New("indirme bu durumdayken bu işlem yapılamaz")
	ErrQueueUnavailable = errors.New("indirme kuyruğa eklenemedi")
	// ErrLicenseNotAccepted: the model's current license must be accepted
	// before a download starts or continues (ADR-029).
	ErrLicenseNotAccepted = errors.New("modelin lisansı kabul edilmedi")
	// ErrAlreadyInstalled: the version is installed; its files are in place.
	ErrAlreadyInstalled = errors.New("bu sürüm zaten kurulu")
)

// Enqueuer schedules a download attempt on the task queue.
type Enqueuer interface {
	EnqueueDownload(ctx context.Context, id uuid.UUID, attempt int32) error
}

// ServiceStore is the part of *dbgen.Queries the service needs.
type ServiceStore interface {
	GetDownloadTarget(ctx context.Context, arg dbgen.GetDownloadTargetParams) (dbgen.GetDownloadTargetRow, error)
	CreateDownload(ctx context.Context, arg dbgen.CreateDownloadParams) (uuid.UUID, error)
	GetDownload(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error)
	ListDownloads(ctx context.Context, includeCancelled bool) ([]dbgen.ModelDownloadsView, error)
	PauseDownload(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	ResumeDownload(ctx context.Context, id uuid.UUID) (int32, error)
	VerifyDownloadAgain(ctx context.Context, id uuid.UUID) (int32, error)
	DownloadLicenseAccepted(ctx context.Context, id uuid.UUID) (bool, error)
	CancelDownload(ctx context.Context, id uuid.UUID) (string, error)
	DeleteDownload(ctx context.Context, id uuid.UUID) (string, error)
	FailDownload(ctx context.Context, arg dbgen.FailDownloadParams) (uuid.UUID, error)
}

// Service implements the user-facing operations on downloads.
type Service struct {
	store  ServiceStore
	queue  Enqueuer
	root   storage.Root
	notify func(ctx context.Context, id uuid.UUID)
	logger *slog.Logger
}

// NewService creates the service. notify may be nil.
func NewService(store ServiceStore, queue Enqueuer, root storage.Root, notify func(context.Context, uuid.UUID), logger *slog.Logger) *Service {
	if notify == nil {
		notify = func(context.Context, uuid.UUID) {}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{store: store, queue: queue, root: root, notify: notify, logger: logger}
}

// Get returns one download.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error) {
	d, err := s.store.GetDownload(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// List returns recent downloads.
func (s *Service) List(ctx context.Context, includeCancelled bool) ([]dbgen.ModelDownloadsView, error) {
	return s.store.ListDownloads(ctx, includeCancelled)
}

// Start creates a download for an active catalog version and queues it.
func (s *Service) Start(ctx context.Context, modelKey, version string) (dbgen.ModelDownloadsView, error) {
	t, err := s.store.GetDownloadTarget(ctx, dbgen.GetDownloadTargetParams{ModelKey: modelKey, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.ModelDownloadsView{}, ErrTargetNotFound
	}
	if err != nil {
		return dbgen.ModelDownloadsView{}, err
	}
	if t.Installed {
		return dbgen.ModelDownloadsView{}, ErrAlreadyInstalled
	}
	if !t.LicenseAccepted {
		return dbgen.ModelDownloadsView{}, ErrLicenseNotAccepted
	}
	var files []File
	if err := json.Unmarshal(t.Files, &files); err != nil {
		return dbgen.ModelDownloadsView{}, fmt.Errorf("katalogdaki dosya listesi okunamadı: %w", err)
	}
	if len(files) == 0 {
		return dbgen.ModelDownloadsView{}, errors.New("katalogdaki dosya listesi boş")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return dbgen.ModelDownloadsView{}, err
	}
	dir := StorageDir(id)
	var total int64
	for _, f := range files {
		// The catalog was validated at sync; this is the file-system guard.
		if _, err := s.root.Join(dir, f.Path); err != nil {
			return dbgen.ModelDownloadsView{}, fmt.Errorf("katalogdaki dosya yolu reddedildi: %w", err)
		}
		total += f.SizeBytes
	}
	_, err = s.store.CreateDownload(ctx, dbgen.CreateDownloadParams{
		ID: id, ModelVersionID: t.ID, SourceRepository: t.SourceRepository, SourceRevision: t.SourceRevision,
		Files: t.Files, StorageDir: dir, BytesTotal: total,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return dbgen.ModelDownloadsView{}, ErrAlreadyExists
	}
	if err != nil {
		return dbgen.ModelDownloadsView{}, err
	}
	if err := s.enqueue(ctx, id, 1); err != nil {
		return dbgen.ModelDownloadsView{}, err
	}
	return s.Get(ctx, id)
}

// Pause stops a pending or running download; bytes on disk are kept.
func (s *Service) Pause(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error) {
	if _, err := s.store.PauseDownload(ctx, id); err != nil {
		return s.stateError(ctx, id, err)
	}
	s.notify(ctx, id)
	return s.Get(ctx, id)
}

// Resume queues a paused or failed download again. The model's license must
// still be accepted (it may have been revoked or changed in the catalog).
func (s *Service) Resume(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error) {
	accepted, err := s.store.DownloadLicenseAccepted(ctx, id)
	if err != nil {
		return dbgen.ModelDownloadsView{}, err
	}
	if !accepted {
		if _, gerr := s.Get(ctx, id); gerr != nil {
			return dbgen.ModelDownloadsView{}, gerr
		}
		return dbgen.ModelDownloadsView{}, ErrLicenseNotAccepted
	}
	attempt, err := s.store.ResumeDownload(ctx, id)
	if err != nil {
		return s.stateError(ctx, id, err)
	}
	if err := s.enqueue(ctx, id, attempt); err != nil {
		return dbgen.ModelDownloadsView{}, err
	}
	return s.Get(ctx, id)
}

// Verify reads a completed download's files again and checks their SHA-256
// (downloads completed before verification existed, or doubt about the disk).
// A missing file is downloaded again first. No license check: nothing new is
// fetched unless a file is gone.
func (s *Service) Verify(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error) {
	attempt, err := s.store.VerifyDownloadAgain(ctx, id)
	if err != nil {
		return s.stateError(ctx, id, err)
	}
	if err := s.enqueue(ctx, id, attempt); err != nil {
		return dbgen.ModelDownloadsView{}, err
	}
	return s.Get(ctx, id)
}

// Cancel stops a download and deletes its files. The row stays as history.
func (s *Service) Cancel(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error) {
	dir, err := s.store.CancelDownload(ctx, id)
	if err != nil {
		return s.stateError(ctx, id, err)
	}
	// A running worker notices within a second and removes the directory
	// again in case it recreated it.
	if err := RemoveFiles(s.root, dir); err != nil {
		s.logger.WarnContext(ctx, "iptal edilen indirmenin dosyaları silinemedi", slog.String("download_id", id.String()), slog.Any("error", err))
	}
	s.notify(ctx, id)
	return s.Get(ctx, id)
}

// Delete removes a completed or cancelled download and its files.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	dir, err := s.store.DeleteDownload(ctx, id)
	if err != nil {
		_, err = s.stateError(ctx, id, err)
		return err
	}
	if err := RemoveFiles(s.root, dir); err != nil {
		return fmt.Errorf("indirme kaydı silindi ama dosyaları silinemedi: %w", err)
	}
	return nil
}

func (s *Service) enqueue(ctx context.Context, id uuid.UUID, attempt int32) error {
	if err := s.queue.EnqueueDownload(ctx, id, attempt); err != nil {
		s.logger.ErrorContext(ctx, "indirme kuyruğa eklenemedi", slog.String("download_id", id.String()), slog.Any("error", err))
		msg := "Kuyruğa eklenemedi (Redis'e ulaşılamıyor olabilir); devam ettirerek yeniden deneyin."
		// Recorded so the row does not wait forever; the user can resume it.
		if _, ferr := s.store.FailDownload(ctx, dbgen.FailDownloadParams{ID: id, Attempt: attempt, Error: &msg}); ferr != nil && !errors.Is(ferr, pgx.ErrNoRows) {
			s.logger.ErrorContext(ctx, "indirme durumu yazılamadı", slog.Any("error", ferr))
		}
		s.notify(ctx, id)
		return ErrQueueUnavailable
	}
	s.notify(ctx, id)
	return nil
}

// stateError turns "no row updated" into not-found or invalid-state.
func (s *Service) stateError(ctx context.Context, id uuid.UUID, err error) (dbgen.ModelDownloadsView, error) {
	if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.ModelDownloadsView{}, err
	}
	if _, gerr := s.store.GetDownload(ctx, id); errors.Is(gerr, pgx.ErrNoRows) {
		return dbgen.ModelDownloadsView{}, ErrNotFound
	} else if gerr != nil {
		return dbgen.ModelDownloadsView{}, gerr
	}
	return dbgen.ModelDownloadsView{}, ErrInvalidState
}

// ToAPI converts a stored download to its contract form.
func ToAPI(d dbgen.ModelDownloadsView) apigen.ModelDownload {
	var files []File
	_ = json.Unmarshal(d.Files, &files)
	out := apigen.ModelDownload{
		Id:             d.ID,
		ModelKey:       d.ModelKey,
		ModelName:      d.ModelName,
		Version:        d.Version,
		Status:         apigen.DownloadStatus(d.Status),
		SourceRevision: d.SourceRevision,
		FilesTotal:     len(files),
		BytesTotal:     d.BytesTotal,
		BytesDone:      d.BytesDone,
		BytesVerified:  d.BytesVerified,
		Error:          d.Error,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}
	for _, f := range files {
		if f.SHA256 != "" {
			out.FilesHashed++
			out.BytesToVerify += f.SizeBytes
		}
	}
	switch d.Status {
	case StatusDownloading, StatusVerifying:
		out.SpeedBps = d.SpeedBps
		out.CurrentFile = d.CurrentFile
	}
	if d.VerifiedAt.Valid {
		out.VerifiedAt = &d.VerifiedAt.Time
	}
	if d.StartedAt.Valid {
		out.StartedAt = &d.StartedAt.Time
	}
	if d.FinishedAt.Valid {
		out.FinishedAt = &d.FinishedAt.Time
	}
	return out
}
