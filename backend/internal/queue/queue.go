// Package queue wraps Asynq: a client to enqueue tasks and a worker to process them.
// Both share the application's Redis client; closing it is the caller's job.
package queue

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

// Queue names and their weights. Higher weight → processed more often.
const (
	QueueCritical = "critical"
	QueueDefault  = "default"
	QueueLow      = "low"
)

// Client enqueues tasks.
type Client struct{ c *asynq.Client }

// NewClient creates a client on a shared Redis connection.
func NewClient(rdb redis.UniversalClient) *Client {
	return &Client{c: asynq.NewClientFromRedisClient(rdb)}
}

// Enqueue adds a task to the queue.
func (c *Client) Enqueue(ctx context.Context, t *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	info, err := c.c.EnqueueContext(ctx, t, opts...)
	if err != nil {
		return nil, fmt.Errorf("görev kuyruğa eklenemedi (%s): %w", t.Type(), err)
	}
	return info, nil
}

// Close releases client resources (the shared Redis connection stays open).
func (c *Client) Close() error { return c.c.Close() }

// WorkerOptions configures the worker.
type WorkerOptions struct {
	Concurrency     int
	ShutdownTimeout time.Duration
	Logger          *slog.Logger
}

// Worker processes tasks.
type Worker struct {
	srv    *asynq.Server
	mux    *asynq.ServeMux
	logger *slog.Logger
}

// NewWorker creates a worker. Register handlers on Mux() before Start.
func NewWorker(rdb redis.UniversalClient, opts WorkerOptions) *Worker {
	logger := opts.Logger.With(slog.String("component", "worker"))
	srv := asynq.NewServerFromRedisClient(rdb, asynq.Config{
		Concurrency: opts.Concurrency,
		Queues:      map[string]int{QueueCritical: 6, QueueDefault: 3, QueueLow: 1},
		// Asynq checks empty queues once a second by default; that delay is felt
		// directly in the UI. 200 ms costs a few cheap local Redis calls.
		TaskCheckInterval: 200 * time.Millisecond,
		ShutdownTimeout:   opts.ShutdownTimeout,
		Logger:            slogAdapter{logger},
		LogLevel:          asynq.InfoLevel,
		ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, t *asynq.Task, err error) {
			retried, _ := asynq.GetRetryCount(ctx)
			maxRetry, _ := asynq.GetMaxRetry(ctx)
			taskID, _ := asynq.GetTaskID(ctx)
			logger.ErrorContext(ctx, "görev başarısız",
				slog.String("type", t.Type()), slog.String("task_id", taskID),
				slog.Int("retry", retried), slog.Int("max_retry", maxRetry), slog.Any("error", err))
		}),
	})
	return &Worker{srv: srv, mux: asynq.NewServeMux(), logger: logger}
}

// Mux returns the handler registry.
func (w *Worker) Mux() *asynq.ServeMux { return w.mux }

// Start begins processing in the background.
func (w *Worker) Start() error {
	if err := w.srv.Start(w.mux); err != nil {
		return fmt.Errorf("worker başlatılamadı: %w", err)
	}
	w.logger.Info("worker başlatıldı")
	return nil
}

// Shutdown waits for in-flight tasks (up to ShutdownTimeout) and stops.
func (w *Worker) Shutdown() {
	w.srv.Shutdown()
	w.logger.Info("worker durduruldu")
}

// Ping reports whether the worker can reach Redis. Used by the health check.
func (w *Worker) Ping(context.Context) error { return w.srv.Ping() }

// slogAdapter routes Asynq's internal logs to slog.
type slogAdapter struct{ l *slog.Logger }

func (a slogAdapter) Debug(args ...any) { a.l.Debug(fmt.Sprint(args...)) }
func (a slogAdapter) Info(args ...any)  { a.l.Info(fmt.Sprint(args...)) }
func (a slogAdapter) Warn(args ...any)  { a.l.Warn(fmt.Sprint(args...)) }
func (a slogAdapter) Error(args ...any) { a.l.Error(fmt.Sprint(args...)) }

// Fatal follows Asynq's contract: log and exit.
func (a slogAdapter) Fatal(args ...any) {
	a.l.Error(fmt.Sprint(args...))
	os.Exit(1)
}
