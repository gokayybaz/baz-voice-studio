// Package events is a small Redis Pub/Sub event bus. Workers and the API may run
// in different processes; events published by either reach every subscriber
// (later: the SSE stream to the UI).
//
// Pub/Sub is fire-and-forget: events published while nobody is subscribed are
// lost. Durable state belongs in PostgreSQL; events only signal changes.
package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// DefaultChannel is the Redis channel all BAZ events go through.
const DefaultChannel = "baz:events"

// Event is the envelope sent over the bus.
type Event struct {
	ID     string          `json:"id"`
	Type   string          `json:"type"`
	Source string          `json:"source"`
	Time   time.Time       `json:"time"`
	Data   json.RawMessage `json:"data"`
}

// Bus publishes and subscribes to events.
type Bus struct {
	rdb     redis.UniversalClient
	channel string
	source  string
	logger  *slog.Logger
}

// NewBus creates a bus on DefaultChannel. source identifies the publisher (e.g. "api", "worker").
func NewBus(rdb redis.UniversalClient, source string, logger *slog.Logger) *Bus {
	return NewBusOnChannel(rdb, DefaultChannel, source, logger)
}

// NewBusOnChannel is NewBus with a custom channel (used by tests for isolation).
func NewBusOnChannel(rdb redis.UniversalClient, channel, source string, logger *slog.Logger) *Bus {
	return &Bus{rdb: rdb, channel: channel, source: source, logger: logger}
}

// Publish sends an event and returns it as sent.
func (b *Bus) Publish(ctx context.Context, eventType string, data any) (Event, error) {
	payload, err := json.Marshal(data)
	if err != nil {
		return Event{}, fmt.Errorf("olay verisi serileştirilemedi: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Event{}, err
	}
	ev := Event{ID: id.String(), Type: eventType, Source: b.source, Time: time.Now().UTC(), Data: payload}
	msg, err := json.Marshal(ev)
	if err != nil {
		return Event{}, err
	}
	if err := b.rdb.Publish(ctx, b.channel, msg).Err(); err != nil {
		return Event{}, fmt.Errorf("olay yayımlanamadı: %w", err)
	}
	return ev, nil
}

// Subscription delivers events until Close is called or its context ends.
type Subscription struct {
	C      <-chan Event
	pubsub *redis.PubSub
}

// Close stops the subscription.
func (s *Subscription) Close() error {
	if s.pubsub == nil { // test subscriptions built from a plain channel
		return nil
	}
	return s.pubsub.Close()
}

// Subscribe returns once Redis has confirmed the subscription, so no event
// published after Subscribe returns is missed.
func (b *Bus) Subscribe(ctx context.Context) (*Subscription, error) {
	pubsub := b.rdb.Subscribe(ctx, b.channel)
	if _, err := pubsub.Receive(ctx); err != nil {
		_ = pubsub.Close()
		return nil, fmt.Errorf("olay kanalına abone olunamadı: %w", err)
	}

	out := make(chan Event, 64)
	go func() {
		defer close(out)
		for msg := range pubsub.Channel() {
			var ev Event
			if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil {
				b.logger.WarnContext(ctx, "geçersiz olay atlandı", slog.Any("error", err))
				continue
			}
			select {
			case out <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		<-ctx.Done()
		_ = pubsub.Close()
	}()
	return &Subscription{C: out, pubsub: pubsub}, nil
}
