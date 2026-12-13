package queue_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/events"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/modules/system"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/queue"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/redisx"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/redisx/redistest"
)

const repoRoot = "../../.."

func TestPingTaskEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rdb := redistest.Client(t, repoRoot)
	logger := slog.New(slog.DiscardHandler)
	channel := "baz:test:" + uuid.NewString()

	worker := queue.NewWorker(rdb, queue.WorkerOptions{Concurrency: 2, ShutdownTimeout: 2 * time.Second, Logger: logger})
	system.NewTaskHandlers(events.NewBusOnChannel(rdb, channel, "worker", logger)).Register(worker.Mux())
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	defer worker.Shutdown()
	if err := worker.Ping(ctx); err != nil {
		t.Fatalf("worker ping: %v", err)
	}

	sub, err := events.NewBusOnChannel(rdb, channel, "test", logger).Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sub.Close() }()

	client := queue.NewClient(rdb)
	defer func() { _ = client.Close() }()

	task, err := system.NewPingTask("test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	info, err := client.Enqueue(ctx, task)
	if err != nil {
		t.Fatal(err)
	}
	if info.Queue != queue.QueueLow {
		t.Errorf("ping düşük öncelikli kuyruğa gitmeli, gitti: %s", info.Queue)
	}

	select {
	case <-ctx.Done():
		t.Fatal("ping olayı zamanında gelmedi")
	case ev := <-sub.C:
		if ev.Type != system.EventPingCompleted || ev.Source != "worker" {
			t.Fatalf("beklenmeyen olay: %+v", ev)
		}
		var done system.PingCompleted
		if err := json.Unmarshal(ev.Data, &done); err != nil {
			t.Fatal(err)
		}
		if done.TaskID != info.ID || done.Queue != queue.QueueLow || done.Note != "test" {
			t.Errorf("olay verisi yanlış: %+v (görev %s)", done, info.ID)
		}
		if done.QueueLatencyMS < 0 || done.ProcessedAt.Before(done.RequestedAt) {
			t.Errorf("gecikme negatif olamaz: %+v", done)
		}
	}
}

func TestBusSkipsMalformedMessages(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rdb := redistest.Client(t, repoRoot)
	logger := slog.New(slog.DiscardHandler)
	channel := "baz:test:" + uuid.NewString()
	bus := events.NewBusOnChannel(rdb, channel, "test", logger)

	sub, err := bus.Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sub.Close() }()

	if err := rdb.Publish(ctx, channel, "{bozuk json").Err(); err != nil {
		t.Fatal(err)
	}
	sent, err := bus.Publish(ctx, "test.event", map[string]int{"n": 1})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
		t.Fatal("olay gelmedi")
	case ev := <-sub.C:
		if ev.ID != sent.ID || ev.Type != "test.event" || string(ev.Data) != `{"n":1}` {
			t.Fatalf("bozuk mesaj atlanmalı ve geçerli olay gelmeli: %+v", ev)
		}
		if id, err := uuid.Parse(ev.ID); err != nil || id.Version() != 7 {
			t.Errorf("olay kimliği UUIDv7 olmalı: %s", ev.ID)
		}
	}
}

func TestRedisConnectFailsFastWithRedactedURL(t *testing.T) {
	start := time.Now()
	_, err := redisx.Connect(context.Background(), redisx.Options{
		URL:            "redis://:cok-gizli-parola@127.0.0.1:1/0",
		ConnectTimeout: 600 * time.Millisecond,
	}, slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("bağlantı hatası bekleniyordu")
	}
	if strings.Contains(err.Error(), "cok-gizli-parola") || !strings.Contains(err.Error(), "make infra-up") {
		t.Fatalf("hata parolasız olmalı ve çözüm önermeli: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Error("zaman aşımına uyulmalı")
	}
}
