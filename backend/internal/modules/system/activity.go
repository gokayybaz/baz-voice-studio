package system

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
)

// ActivityLister reads the persistent system event log (*dbgen.Queries).
type ActivityLister interface {
	ListRecentSystemEvents(ctx context.Context, rowLimit int32) ([]dbgen.SystemEvent, error)
}

const (
	defaultActivityLimit = 10
	maxActivityLimit     = 50
)

// WithActivity enables GET /activity. Without a lister the route is not mounted.
func (h *Handler) WithActivity(l ActivityLister) *Handler {
	h.activity = l
	return h
}

func (h *Handler) listActivity(w http.ResponseWriter, r *http.Request) {
	limit := defaultActivityLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxActivityLimit {
			httpx.WriteError(w, r, h.logger, apierror.New(http.StatusBadRequest, apierror.CodeBadRequest,
				"limit 1 ile 50 arasında bir tam sayı olmalı."))
			return
		}
		limit = n
	}

	rows, err := h.activity.ListRecentSystemEvents(r.Context(), int32(limit)) //nolint:gosec // 1..50 above
	if err != nil {
		h.logger.WarnContext(r.Context(), "sistem olayları okunamadı", "error", err)
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable,
			apierror.CodeServiceUnavailable, "Sistem olayları okunamadı: veritabanına ulaşılamıyor."))
		return
	}

	out := make([]apigen.ActivityEvent, 0, len(rows))
	for _, e := range rows {
		out = append(out, apigen.ActivityEvent{
			Id:        e.ID,
			Level:     apigen.ActivityLevel(e.Level),
			Source:    e.Source,
			Code:      e.Code,
			Message:   e.Message,
			CreatedAt: e.CreatedAt,
		})
	}
	httpx.WriteData(w, r, http.StatusOK, out)
}
