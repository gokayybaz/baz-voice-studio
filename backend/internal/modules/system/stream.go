package system

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/events"
)

// EventTypeResources is the SSE event carrying a resources snapshot.
const EventTypeResources = "system.resources"

// ResourceFeed delivers resource snapshots (*sysmon.Sampler).
type ResourceFeed interface {
	Latest() (apigen.Resources, bool)
	Subscribe() (<-chan apigen.Resources, func())
}

// EventSubscriber subscribes to the event bus (*events.Bus).
type EventSubscriber interface {
	Subscribe(ctx context.Context) (*events.Subscription, error)
}

// Stream serves GET /api/v1/events as Server-Sent Events.
type Stream struct {
	resources ResourceFeed
	bus       EventSubscriber // optional
	logger    *slog.Logger
	heartbeat time.Duration
	// done closes all streams when the server shuts down: http.Server.Shutdown
	// does not cancel the contexts of long-lived requests.
	done <-chan struct{}
}

// NewStream creates the SSE handler. bus may be nil.
func NewStream(resources ResourceFeed, bus EventSubscriber, logger *slog.Logger, done <-chan struct{}) *Stream {
	return &Stream{resources: resources, bus: bus, logger: logger, heartbeat: 15 * time.Second, done: done}
}

// WithHeartbeat overrides the keep-alive interval (tests).
func (s *Stream) WithHeartbeat(d time.Duration) *Stream { s.heartbeat = d; return s }

func (s *Stream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	ctx := r.Context()
	// Tell the browser how long to wait before reconnecting.
	if _, err := io.WriteString(w, "retry: 3000\n\n"); err != nil || rc.Flush() != nil {
		return
	}

	snapshots, unsubscribe := s.resources.Subscribe()
	defer unsubscribe()
	if latest, ok := s.resources.Latest(); ok {
		if !s.send(w, rc, resourcesEvent(latest)) {
			return
		}
	}

	var busEvents <-chan events.Event
	if s.bus != nil {
		sub, err := s.bus.Subscribe(ctx)
		if err != nil {
			// Resources still flow; only bus events are missing.
			s.logger.WarnContext(ctx, "olay veriyoluna abone olunamadı; yalnızca kaynak ölçümleri gönderilecek", slog.Any("error", err))
		} else {
			defer func() { _ = sub.Close() }()
			busEvents = sub.C
		}
	}

	ticker := time.NewTicker(s.heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case snap := <-snapshots:
			if !s.send(w, rc, resourcesEvent(snap)) {
				return
			}
		case ev, ok := <-busEvents:
			if !ok {
				busEvents = nil // bus closed: keep streaming resources
				continue
			}
			if !s.send(w, rc, fromBus(ev)) {
				return
			}
		case <-ticker.C:
			if _, err := io.WriteString(w, ": canlı\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func (s *Stream) send(w io.Writer, rc *http.ResponseController, ev apigen.StreamEvent) bool {
	payload, err := json.Marshal(ev)
	if err != nil {
		s.logger.Error("olay serileştirilemedi", slog.String("type", ev.Type), slog.Any("error", err))
		return true
	}
	if _, err := fmt.Fprintf(w, "id: %s\nevent: %s\ndata: %s\n\n", ev.Id, ev.Type, payload); err != nil {
		return false
	}
	return rc.Flush() == nil
}

func resourcesEvent(r apigen.Resources) apigen.StreamEvent {
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	return apigen.StreamEvent{Id: id.String(), Type: EventTypeResources, Source: "api", Time: r.MeasuredAt, Data: r}
}

func fromBus(ev events.Event) apigen.StreamEvent {
	var data any = ev.Data
	if len(ev.Data) == 0 {
		data = nil
	}
	return apigen.StreamEvent{Id: ev.ID, Type: ev.Type, Source: ev.Source, Time: ev.Time, Data: data}
}
