package system

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hibiken/asynq"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/events"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/queue"
)

// Task types and event types of the system module.
const (
	TypePing               = "system:ping"
	EventPingCompleted     = "system.ping.completed"
	maxPingNoteLength      = 200
	pingTaskTimeout        = 10 * time.Second
	pingCompletedRetention = 10 * time.Minute
)

// PingPayload is the payload of a system:ping task.
type PingPayload struct {
	RequestedAt time.Time `json:"requested_at"`
	Note        string    `json:"note,omitempty"`
}

// PingCompleted is the data of a system.ping.completed event.
type PingCompleted struct {
	TaskID         string    `json:"task_id"`
	Queue          string    `json:"queue"`
	RequestedAt    time.Time `json:"requested_at"`
	ProcessedAt    time.Time `json:"processed_at"`
	QueueLatencyMS float64   `json:"queue_latency_ms"`
	Note           string    `json:"note,omitempty"`
}

// NewPingTask builds a diagnostic task that travels the whole queue path:
// enqueue → Redis → worker → event bus.
func NewPingTask(note string, now time.Time) (*asynq.Task, error) {
	if len(note) > maxPingNoteLength {
		return nil, fmt.Errorf("not en fazla %d bayt olabilir", maxPingNoteLength)
	}
	payload, err := json.Marshal(PingPayload{RequestedAt: now.UTC(), Note: note})
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(TypePing, payload,
		asynq.Queue(queue.QueueLow),
		asynq.MaxRetry(1),
		asynq.Timeout(pingTaskTimeout),
		asynq.Retention(pingCompletedRetention),
	), nil
}

// TaskHandlers processes system tasks.
type TaskHandlers struct {
	bus *events.Bus
	now func() time.Time
}

// NewTaskHandlers creates handlers that report results on the event bus.
func NewTaskHandlers(bus *events.Bus) *TaskHandlers {
	return &TaskHandlers{bus: bus, now: time.Now}
}

// Register adds the system task handlers to the worker mux.
func (h *TaskHandlers) Register(mux *asynq.ServeMux) {
	mux.HandleFunc(TypePing, h.HandlePing)
}

// HandlePing answers a ping by publishing system.ping.completed.
func (h *TaskHandlers) HandlePing(ctx context.Context, t *asynq.Task) error {
	var p PingPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil || p.RequestedAt.IsZero() {
		// A malformed payload never becomes valid: do not retry.
		return fmt.Errorf("geçersiz ping verisi: %w", asynq.SkipRetry)
	}
	taskID, _ := asynq.GetTaskID(ctx)
	queueName, _ := asynq.GetQueueName(ctx)
	processedAt := h.now().UTC()

	_, err := h.bus.Publish(ctx, EventPingCompleted, PingCompleted{
		TaskID:         taskID,
		Queue:          queueName,
		RequestedAt:    p.RequestedAt,
		ProcessedAt:    processedAt,
		QueueLatencyMS: float64(processedAt.Sub(p.RequestedAt).Microseconds()) / 1000,
		Note:           p.Note,
	})
	return err
}
