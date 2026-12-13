package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
)

type fakeActivity struct {
	rows      []dbgen.SystemEvent
	err       error
	lastLimit int32
}

func (f *fakeActivity) ListRecentSystemEvents(_ context.Context, limit int32) ([]dbgen.SystemEvent, error) {
	f.lastLimit = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

func TestActivityMatchesContract(t *testing.T) {
	lister := &fakeActivity{rows: []dbgen.SystemEvent{{
		ID: uuid.Must(uuid.NewV7()), Level: "INFO", Source: "api", Code: "api.started",
		Message: "API başlatıldı.", Payload: []byte(`{"commit":"gizli-olmayan"}`),
		CreatedAt: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC),
	}}}

	rec := serve(t, Deps{Activity: lister}, "/system/activity")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"code":"api.started"`) || lister.lastLimit != 10 {
		t.Fatalf("status=%d limit=%d body=%s", rec.Code, lister.lastLimit, body)
	}
	if strings.Contains(body, "payload") {
		t.Fatal("payload yanıta konmamalı")
	}

	serve(t, Deps{Activity: lister}, "/system/activity?limit=50")
	if lister.lastLimit != 50 {
		t.Fatalf("limit iletilmedi: %d", lister.lastLimit)
	}

	// Boş kayıt: boş dizi (null değil).
	rec = serve(t, Deps{Activity: &fakeActivity{rows: []dbgen.SystemEvent{}}}, "/system/activity")
	if !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("boş liste: %s", rec.Body.String())
	}
}

func TestActivityErrors(t *testing.T) {
	for _, q := range []string{"0", "51", "abc", "-1"} {
		rec := serve(t, Deps{Activity: &fakeActivity{}}, "/system/activity?limit="+q)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("limit=%s → %d", q, rec.Code)
		}
	}
	rec := serve(t, Deps{Activity: &fakeActivity{err: errors.New("dial tcp: bağlantı reddedildi")}}, "/system/activity")
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "dial tcp") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
