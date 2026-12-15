package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
)

// Service errors. The HTTP layer maps them to 404 / 409 / 503.
var (
	ErrNotFound         = errors.New("kurulum bulunamadı")
	ErrTargetNotFound   = errors.New("model ya da sürüm katalogda yok veya etkin değil")
	ErrNotDownloaded    = errors.New("sürümün doğrulanmış bir indirmesi yok")
	ErrAlreadyExists    = errors.New("bu sürüm için zaten bir kurulum var")
	ErrInvalidState     = errors.New("kurulum bu durumdayken bu işlem yapılamaz")
	ErrQueueUnavailable = errors.New("kurulum kuyruğa eklenemedi")
	ErrRuntimeMissing   = errors.New("runtime tanımı bulunamadı")
)

// Enqueuer schedules an installation attempt.
type Enqueuer interface {
	EnqueueInstall(ctx context.Context, id uuid.UUID, attempt int32) error
}

// ServiceStore is the part of *dbgen.Queries the service needs.
type ServiceStore interface {
	GetInstallTarget(ctx context.Context, arg dbgen.GetInstallTargetParams) (dbgen.GetInstallTargetRow, error)
	CreateInstallation(ctx context.Context, arg dbgen.CreateInstallationParams) (uuid.UUID, error)
	GetInstallation(ctx context.Context, id uuid.UUID) (dbgen.ModelInstallationsView, error)
	ListInstallations(ctx context.Context) ([]dbgen.ModelInstallationsView, error)
	RetryInstallation(ctx context.Context, id uuid.UUID) (int32, error)
	FailInstallation(ctx context.Context, arg dbgen.FailInstallationParams) (uuid.UUID, error)
	BeginRemoveInstallation(ctx context.Context, id uuid.UUID) (dbgen.BeginRemoveInstallationRow, error)
	DeleteInstallation(ctx context.Context, id uuid.UUID) error
}

// Service implements the user-facing operations on installations.
type Service struct {
	store       ServiceStore
	queue       Enqueuer
	root        storage.Root
	runtimesDir string
	notify      func(ctx context.Context, id uuid.UUID)
	logger      *slog.Logger
}

// NewService creates the service. notify and logger may be nil.
func NewService(store ServiceStore, queue Enqueuer, root storage.Root, runtimesDir string, notify func(context.Context, uuid.UUID), logger *slog.Logger) *Service {
	if notify == nil {
		notify = func(context.Context, uuid.UUID) {}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{store: store, queue: queue, root: root, runtimesDir: runtimesDir, notify: notify, logger: logger}
}

// Get returns one installation.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (dbgen.ModelInstallationsView, error) {
	i, err := s.store.GetInstallation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

// List returns the installations, newest first.
func (s *Service) List(ctx context.Context) ([]dbgen.ModelInstallationsView, error) {
	return s.store.ListInstallations(ctx)
}

// Start creates an installation from the version's verified download.
func (s *Service) Start(ctx context.Context, modelKey, version string) (dbgen.ModelInstallationsView, error) {
	t, err := s.store.GetInstallTarget(ctx, dbgen.GetInstallTargetParams{ModelKey: modelKey, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.ModelInstallationsView{}, ErrTargetNotFound
	}
	if err != nil {
		return dbgen.ModelInstallationsView{}, err
	}
	if t.DownloadID == nil || t.SourceRevision == nil {
		return dbgen.ModelInstallationsView{}, ErrNotDownloaded
	}
	if _, err := RuntimeDir(s.runtimesDir, t.Runtime); err != nil {
		return dbgen.ModelInstallationsView{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return dbgen.ModelInstallationsView{}, err
	}
	_, err = s.store.CreateInstallation(ctx, dbgen.CreateInstallationParams{
		ID: id, ModelVersionID: t.VersionID, Runtime: t.Runtime, DownloadID: t.DownloadID,
		SourceRevision: *t.SourceRevision, Files: t.Files,
		ModelDir: storage.DirInstalled + "/" + id.String(), EnvDir: storage.DirEnvironments + "/" + id.String(),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return dbgen.ModelInstallationsView{}, ErrAlreadyExists
	}
	if err != nil {
		return dbgen.ModelInstallationsView{}, err
	}
	if err := s.enqueue(ctx, id, 1); err != nil {
		return dbgen.ModelInstallationsView{}, err
	}
	return s.Get(ctx, id)
}

// Retry queues a failed installation again.
func (s *Service) Retry(ctx context.Context, id uuid.UUID) (dbgen.ModelInstallationsView, error) {
	attempt, err := s.store.RetryInstallation(ctx, id)
	if err != nil {
		return s.stateError(ctx, id, err)
	}
	if err := s.enqueue(ctx, id, attempt); err != nil {
		return dbgen.ModelInstallationsView{}, err
	}
	return s.Get(ctx, id)
}

// Remove deletes an installed or failed installation: its environment and
// installed files. A failed installation's download stays (its files were
// never moved).
func (s *Service) Remove(ctx context.Context, id uuid.UUID) error {
	dirs, err := s.store.BeginRemoveInstallation(ctx, id)
	if err != nil {
		_, err = s.stateError(ctx, id, err)
		return err
	}
	s.notify(ctx, id)
	if err := RemoveFiles(s.root, dirs.ModelDir, dirs.EnvDir); err != nil {
		return fmt.Errorf("kurulum dosyaları silinemedi; kaldırma yeniden denenebilir: %w", err)
	}
	return s.store.DeleteInstallation(ctx, id)
}

// RemoveFiles deletes an installation's model and environment directories.
func RemoveFiles(root storage.Root, modelDir, envDir string) error {
	for _, rel := range []string{envDir, modelDir} {
		dir, err := root.Join(rel)
		if err != nil {
			return err
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) enqueue(ctx context.Context, id uuid.UUID, attempt int32) error {
	if err := s.queue.EnqueueInstall(ctx, id, attempt); err != nil {
		s.logger.ErrorContext(ctx, "kurulum kuyruğa eklenemedi", slog.String("installation_id", id.String()), slog.Any("error", err))
		msg := "Kuyruğa eklenemedi (Redis'e ulaşılamıyor olabilir); yeniden deneyin."
		if _, ferr := s.store.FailInstallation(ctx, dbgen.FailInstallationParams{ID: id, Attempt: attempt, Error: &msg}); ferr != nil && !errors.Is(ferr, pgx.ErrNoRows) {
			s.logger.ErrorContext(ctx, "kurulum durumu yazılamadı", slog.Any("error", ferr))
		}
		s.notify(ctx, id)
		return ErrQueueUnavailable
	}
	s.notify(ctx, id)
	return nil
}

func (s *Service) stateError(ctx context.Context, id uuid.UUID, err error) (dbgen.ModelInstallationsView, error) {
	if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.ModelInstallationsView{}, err
	}
	if _, gerr := s.store.GetInstallation(ctx, id); errors.Is(gerr, pgx.ErrNoRows) {
		return dbgen.ModelInstallationsView{}, ErrNotFound
	} else if gerr != nil {
		return dbgen.ModelInstallationsView{}, gerr
	}
	return dbgen.ModelInstallationsView{}, ErrInvalidState
}

// ToAPI converts a stored installation to its contract form.
func ToAPI(i dbgen.ModelInstallationsView) apigen.ModelInstallation {
	out := apigen.ModelInstallation{
		Id:             i.ID,
		ModelKey:       i.ModelKey,
		ModelName:      i.ModelName,
		Version:        i.Version,
		Status:         apigen.InstallationStatus(i.Status),
		Runtime:        i.Runtime,
		SourceRevision: i.SourceRevision,
		PythonVersion:  i.PythonVersion,
		Error:          i.Error,
		CreatedAt:      i.CreatedAt,
		UpdatedAt:      i.UpdatedAt,
	}
	if i.Status == StatusInstalling && i.Phase != nil {
		p := apigen.InstallationPhase(*i.Phase)
		out.Phase = &p
	}
	if len(i.Packages) > 0 {
		var pkgs []apigen.InstalledPackage
		if json.Unmarshal(i.Packages, &pkgs) == nil {
			out.Packages = &pkgs
		}
	}
	if len(i.SmokeTest) > 0 {
		var smoke apigen.SmokeTest
		if json.Unmarshal(i.SmokeTest, &smoke) == nil {
			out.SmokeTest = &smoke
		}
	}
	if i.StartedAt.Valid {
		out.StartedAt = &i.StartedAt.Time
	}
	if i.InstalledAt.Valid {
		out.InstalledAt = &i.InstalledAt.Time
	}
	return out
}
