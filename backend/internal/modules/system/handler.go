package system

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
)

// Handler exposes system endpoints over HTTP.
type Handler struct {
	service   *Service
	resources ResourceFeed   // optional: /resources is not mounted without it
	engine    EngineReporter // optional: reported as not_configured
	activity  ActivityLister // optional: /activity is not mounted without it
	logger    *slog.Logger
}

// NewHandler creates the system HTTP handler.
func NewHandler(service *Service, resources ResourceFeed, engine EngineReporter, logger *slog.Logger) *Handler {
	return &Handler{service: service, resources: resources, engine: engine, logger: logger}
}

// Routes mounts the system routes (expected under /api/v1/system).
func (h *Handler) Routes(r chi.Router) {
	r.Get("/health", h.health)
	r.Get("/engine", h.engineStatus)
	if h.activity != nil {
		r.Get("/activity", h.listActivity)
	}
	if h.resources != nil {
		r.Get("/resources", h.resourcesSnapshot)
	}
}

func (h *Handler) resourcesSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, ok := h.resources.Latest()
	if !ok {
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable,
			apierror.CodeServiceUnavailable, "İlk kaynak ölçümü henüz alınmadı; birkaç saniye sonra tekrar deneyin."))
		return
	}
	httpx.WriteData(w, r, http.StatusOK, snap)
}

func (h *Handler) engineStatus(w http.ResponseWriter, r *http.Request) {
	httpx.WriteData(w, r, http.StatusOK, EngineStatus(r.Context(), h.engine, h.logger))
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	report := h.service.Health(r.Context())
	httpx.WriteData(w, r, report.HTTPStatus(), toAPIHealth(report))
}

// toAPIHealth maps the domain report to the contract type generated from
// contracts/openapi.yaml, so field names and types are checked at compile time.
func toAPIHealth(h Health) apigen.Health {
	checks := make([]apigen.CheckResult, 0, len(h.Checks))
	for _, c := range h.Checks {
		out := apigen.CheckResult{
			Name:      c.Name,
			Status:    apigen.CheckResultStatus(c.Status),
			Critical:  c.Critical,
			LatencyMs: c.LatencyMS,
		}
		if c.Error != "" {
			e := apigen.CheckResultError(c.Error)
			out.Error = &e
		}
		checks = append(checks, out)
	}
	return apigen.Health{
		Status:        apigen.HealthStatus(h.Status),
		Service:       apigen.HealthService(h.Service),
		Version:       h.Version,
		Commit:        h.Commit,
		StartedAt:     h.StartedAt,
		UptimeSeconds: h.UptimeSeconds,
		Checks:        checks,
	}
}
