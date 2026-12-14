package download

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
)

// Task and event types.
const (
	TypeDownload = "model:download"
	// EventUpdated carries an apigen.ModelDownload after every change.
	EventUpdated = "model.download.updated"

	// taskTimeout bounds one attempt. Large models over a slow line take
	// hours; a paused or failed download continues in a new attempt.
	taskTimeout = 48 * time.Hour
	// orphanAfter: a "downloading" row without a progress write for this long
	// has no live worker.
	orphanAfter = 2 * time.Minute
)

type taskPayload struct {
	DownloadID uuid.UUID `json:"download_id"`
	Attempt    int32     `json:"attempt"`
}

// QueueEnqueuer puts download attempts on the Asynq queue.
type QueueEnqueuer struct{ Client *queue.Client }

// EnqueueDownload implements Enqueuer. The task id is unique per attempt, so
// re-enqueueing the same attempt (worker recovery) is a no-op.
func (q QueueEnqueuer) EnqueueDownload(ctx context.Context, id uuid.UUID, attempt int32) error {
	payload, err := json.Marshal(taskPayload{DownloadID: id, Attempt: attempt})
	if err != nil {
		return err
	}
	t := asynq.NewTask(TypeDownload, payload,
		asynq.TaskID(fmt.Sprintf("download:%s:%d", id, attempt)),
		asynq.Queue(queue.QueueDefault),
		// Retries happen inside the runner (per file, resuming); a failed
		// attempt is recorded on the row and resumed by the user.
		asynq.MaxRetry(0),
		asynq.Timeout(taskTimeout),
		asynq.Retention(time.Hour),
	)
	_, err = q.Client.Enqueue(ctx, t)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

// Register adds the download handler to the worker mux.
func (r *Runner) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypeDownload, r.handle)
}

func (r *Runner) handle(ctx context.Context, t *asynq.Task) error {
	var p taskPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil || p.DownloadID == uuid.Nil || p.Attempt < 1 {
		return fmt.Errorf("geçersiz indirme görevi: %w", asynq.SkipRetry)
	}
	return r.Run(ctx, p.DownloadID, p.Attempt)
}

// RecoveryStore is the part of *dbgen.Queries Recover needs.
type RecoveryStore interface {
	PauseOrphanedDownloads(ctx context.Context, arg dbgen.PauseOrphanedDownloadsParams) ([]uuid.UUID, error)
	ListPendingDownloads(ctx context.Context) ([]dbgen.ListPendingDownloadsRow, error)
}

// Recover runs when a worker starts. Rows left "downloading" by a process
// that died are paused with a reason (the user resumes them); pending rows
// are queued again in case their task was lost with Redis.
func Recover(ctx context.Context, store RecoveryStore, q Enqueuer, logger *slog.Logger) error {
	msg := "Uygulama indirme sürerken kapandı; kaldığı yerden devam ettirebilirsiniz."
	paused, err := store.PauseOrphanedDownloads(ctx, dbgen.PauseOrphanedDownloadsParams{
		Error: &msg, StaleAfterSeconds: orphanAfter.Seconds(),
	})
	if err != nil {
		return err
	}
	pending, err := store.ListPendingDownloads(ctx)
	if err != nil {
		return err
	}
	for _, p := range pending {
		if err := q.EnqueueDownload(ctx, p.ID, p.Attempt); err != nil {
			return err
		}
	}
	if len(paused) > 0 || len(pending) > 0 {
		logger.InfoContext(ctx, "indirmeler toparlandı", slog.Int("paused", len(paused)), slog.Int("requeued", len(pending)))
	}
	return nil
}
