// Package installations serves model installations: /installations and
// POST /models/{key}/versions/{version}/install (ADR-030).
package installations

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/install"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
)

// CodeDownloadRequired means the version has no verified download to install.
const CodeDownloadRequired apierror.Code = "DOWNLOAD_REQUIRED"

// Service is satisfied by *install.Service.
type Service interface {
	Get(ctx context.Context, id uuid.UUID) (dbgen.ModelInstallationsView, error)
	List(ctx context.Context) ([]dbgen.ModelInstallationsView, error)
	Start(ctx context.Context, modelKey, version string) (dbgen.ModelInstallationsView, error)
	Retry(ctx context.Context, id uuid.UUID) (dbgen.ModelInstallationsView, error)
	Remove(ctx context.Context, id uuid.UUID) error
}

// Handler serves the installation routes.
type Handler struct {
	svc    Service
	logger *slog.Logger
}

// NewHandler creates the handler.
func NewHandler(svc Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

// Routes mounts /installations.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/", h.list)
	r.Get("/{id}", h.get)
	r.Delete("/{id}", h.remove)
	r.Post("/{id}/retry", h.retry)
}

var (
	keyPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	versionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// Start serves POST /models/{key}/versions/{version}/install.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	key, version := chi.URLParam(r, "key"), chi.URLParam(r, "version")
	if !keyPattern.MatchString(key) || !versionPattern.MatchString(version) {
		h.fail(w, r, install.ErrTargetNotFound)
		return
	}
	i, err := h.svc.Start(r.Context(), key, version)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteData(w, r, http.StatusAccepted, install.ToAPI(i))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.List(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]apigen.ModelInstallation, 0, len(rows))
	for _, i := range rows {
		out = append(out, install.ToAPI(i))
	}
	httpx.WriteData(w, r, http.StatusOK, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	i, err := h.svc.Get(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteData(w, r, http.StatusOK, install.ToAPI(i))
}

func (h *Handler) retry(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	i, err := h.svc.Retry(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteData(w, r, http.StatusOK, install.ToAPI(i))
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if err := h.svc.Remove(r.Context(), id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, install.ErrNotFound)
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	conflict := func(code apierror.Code, msg string) {
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusConflict, code, msg))
	}
	switch {
	case errors.Is(err, install.ErrNotFound):
		httpx.WriteError(w, r, h.logger, apierror.NotFound("Kurulum bulunamadı."))
	case errors.Is(err, install.ErrTargetNotFound):
		httpx.WriteError(w, r, h.logger, apierror.NotFound("Model ya da sürüm katalogda yok veya etkin değil."))
	case errors.Is(err, install.ErrNotDownloaded):
		conflict(CodeDownloadRequired, "Kurmak için önce sürümü indirip doğrulayın.")
	case errors.Is(err, install.ErrAlreadyExists):
		conflict(apierror.CodeConflict, "Bu sürüm için zaten bir kurulum var.")
	case errors.Is(err, install.ErrInvalidState):
		conflict(apierror.CodeConflict, "Kurulum bu durumdayken bu işlem yapılamaz.")
	case errors.Is(err, install.ErrRuntimeMissing):
		h.logger.ErrorContext(r.Context(), "runtime tanımı eksik", slog.Any("error", err))
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable, apierror.CodeServiceUnavailable,
			"Bu sürümün çalışma ortamı tanımı (registry/runtimes) bulunamadı."))
	case errors.Is(err, install.ErrQueueUnavailable):
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable, apierror.CodeServiceUnavailable,
			"Kurulum kuyruğa eklenemedi: görev kuyruğuna (Redis) ulaşılamıyor. Kayıt duruyor; yeniden deneyin."))
	case r.Context().Err() != nil:
	default:
		h.logger.ErrorContext(r.Context(), "kurulum işlemi başarısız", slog.Any("error", err))
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable, apierror.CodeServiceUnavailable,
			"Kurulum işlemi yapılamadı: veritabanına ya da dosya sistemine ulaşılamıyor."))
	}
}
