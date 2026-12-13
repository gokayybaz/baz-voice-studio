package system

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
)

// Handler exposes system endpoints over HTTP.
type Handler struct {
	service *Service
	logger  *slog.Logger
}

// NewHandler creates the system HTTP handler.
func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

// Routes mounts the system routes (expected under /api/v1/system).
func (h *Handler) Routes(r chi.Router) {
	r.Get("/health", h.health)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	report := h.service.Health(r.Context())
	httpx.WriteData(w, r, report.HTTPStatus(), report)
}
