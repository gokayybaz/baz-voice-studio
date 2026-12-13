package system

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hibiken/asynq"
)

func TestHandlePingRejectsMalformedPayloadWithoutRetry(t *testing.T) {
	h := NewTaskHandlers(nil) // must fail before touching the bus
	for _, payload := range []string{"{bozuk", `{"note":"tarih yok"}`} {
		err := h.HandlePing(context.Background(), asynq.NewTask(TypePing, []byte(payload)))
		if !errors.Is(err, asynq.SkipRetry) {
			t.Errorf("%q için SkipRetry bekleniyordu, alınan: %v", payload, err)
		}
	}
}

func TestNewPingTaskValidatesNote(t *testing.T) {
	if _, err := NewPingTask(strings.Repeat("a", maxPingNoteLength+1), time.Now()); err == nil {
		t.Error("uzun not reddedilmeli")
	}
	task, err := NewPingTask("ok", time.Now())
	if err != nil || task.Type() != TypePing {
		t.Fatalf("geçerli görev oluşturulmalı: %v", err)
	}
}
