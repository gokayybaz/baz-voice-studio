package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/queue"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/storage"
)

// Task and event types.
const (
	TypeInstall = "model:install"
	// EventUpdated carries an apigen.ModelInstallation after every change.
	EventUpdated = "model.installation.updated"

	taskTimeout = time.Hour
	// orphanAfter: an "installing" row without a heartbeat for this long has
	// no live worker.
	orphanAfter = 2 * time.Minute
)

type taskPayload struct {
	InstallationID uuid.UUID `json:"installation_id"`
	Attempt        int32     `json:"attempt"`
}

// QueueEnqueuer puts installation attempts on the Asynq queue.
type QueueEnqueuer struct{ Client *queue.Client }

// EnqueueInstall implements Enqueuer; the task id is unique per attempt.
func (q QueueEnqueuer) EnqueueInstall(ctx context.Context, id uuid.UUID, attempt int32) error {
	payload, err := json.Marshal(taskPayload{InstallationID: id, Attempt: attempt})
	if err != nil {
		return err
	}
	t := asynq.NewTask(TypeInstall, payload,
		asynq.TaskID(fmt.Sprintf("install:%s:%d", id, attempt)),
		asynq.Queue(queue.QueueDefault),
		asynq.MaxRetry(0), // a failed attempt is recorded; the user retries
		asynq.Timeout(taskTimeout),
		asynq.Retention(time.Hour),
	)
	_, err = q.Client.Enqueue(ctx, t)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

// Register adds the installation handler to the worker mux.
func (r *Runner) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeInstall, r.handle)
}

func (r *Runner) handle(ctx context.Context, t *asynq.Task) error {
	var p taskPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil || p.InstallationID == uuid.Nil || p.Attempt < 1 {
		return fmt.Errorf("geçersiz kurulum görevi: %w", asynq.SkipRetry)
	}
	return r.Run(ctx, p.InstallationID, p.Attempt)
}

// RecoveryStore is the part of *dbgen.Queries Recover needs.
type RecoveryStore interface {
	FailOrphanedInstallations(ctx context.Context, arg dbgen.FailOrphanedInstallationsParams) ([]uuid.UUID, error)
	ListPendingInstallations(ctx context.Context) ([]dbgen.ListPendingInstallationsRow, error)
	ListRemovingInstallations(ctx context.Context) ([]dbgen.ListRemovingInstallationsRow, error)
	DeleteInstallation(ctx context.Context, id uuid.UUID) error
}

// Recover runs when a worker starts: installations left "installing" by a
// dead process fail with a reason, pending ones are queued again and
// interrupted removals are finished.
func Recover(ctx context.Context, store RecoveryStore, root storage.Root, q Enqueuer, logger *slog.Logger) error {
	msg := "Uygulama kurulum sürerken kapandı; yeniden deneyebilirsiniz."
	failed, err := store.FailOrphanedInstallations(ctx, dbgen.FailOrphanedInstallationsParams{
		Error: &msg, StaleAfterSeconds: orphanAfter.Seconds(),
	})
	if err != nil {
		return err
	}
	pending, err := store.ListPendingInstallations(ctx)
	if err != nil {
		return err
	}
	for _, p := range pending {
		if err := q.EnqueueInstall(ctx, p.ID, p.Attempt); err != nil {
			return err
		}
	}
	removing, err := store.ListRemovingInstallations(ctx)
	if err != nil {
		return err
	}
	for _, rm := range removing {
		if err := RemoveFiles(root, rm.ModelDir, rm.EnvDir); err != nil {
			logger.WarnContext(ctx, "kaldırılan kurulumun dosyaları silinemedi", slog.String("installation_id", rm.ID.String()), slog.Any("error", err))
			continue
		}
		if err := store.DeleteInstallation(ctx, rm.ID); err != nil {
			return err
		}
	}
	if len(failed)+len(pending)+len(removing) > 0 {
		logger.InfoContext(ctx, "kurulumlar toparlandı", slog.Int("failed", len(failed)), slog.Int("requeued", len(pending)), slog.Int("removed", len(removing)))
	}
	return nil
}
