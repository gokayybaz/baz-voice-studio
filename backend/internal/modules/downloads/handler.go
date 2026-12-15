// Package downloads serves model downloads: /downloads and
// POST /models/{key}/versions/{version}/download (ADR-028).
package downloads

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/download"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
)

// Service is satisfied by *download.Service.
type Service interface {
	Get(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error)
	List(ctx context.Context, includeCancelled bool) ([]dbgen.ModelDownloadsView, error)
	Start(ctx context.Context, modelKey, version string) (dbgen.ModelDownloadsView, error)
	Pause(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error)
	Resume(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error)
	Verify(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error)
	Cancel(ctx context.Context, id uuid.UUID) (dbgen.ModelDownloadsView, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// Handler serves the download routes.
type Handler struct {
	svc    Service
	logger *slog.Logger
}

// NewHandler creates the handler.
func NewHandler(svc Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

// Routes mounts /downloads.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/", h.list)
	r.Get("/{id}", h.get)
	r.Delete("/{id}", h.delete)
	r.Post("/{id}/pause", h.action(h.svc.Pause))
	r.Post("/{id}/resume", h.action(h.svc.Resume))
	r.Post("/{id}/verify", h.action(h.svc.Verify))
	r.Post("/{id}/cancel", h.action(h.svc.Cancel))
}

var (
	keyPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)
	versionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// Start serves POST /models/{key}/versions/{version}/download; the models
// router mounts it.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	key, version := chi.URLParam(r, "key"), chi.URLParam(r, "version")
	if !keyPattern.MatchString(key) || !versionPattern.MatchString(version) {
		h.fail(w, r, download.ErrTargetNotFound)
		return
	}
	d, err := h.svc.Start(r.Context(), key, version)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteData(w, r, http.StatusAccepted, download.ToAPI(d))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	include := false
	if v := r.URL.Query().Get("include_cancelled"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			httpx.WriteError(w, r, h.logger, apierror.New(http.StatusBadRequest, apierror.CodeBadRequest,
				"include_cancelled true ya da false olmalı."))
			return
		}
		include = b
	}
	rows, err := h.svc.List(r.Context(), include)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]apigen.ModelDownload, 0, len(rows))
	for _, d := range rows {
		out = append(out, download.ToAPI(d))
	}
	httpx.WriteData(w, r, http.StatusOK, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	d, err := h.svc.Get(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteData(w, r, http.StatusOK, download.ToAPI(d))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) action(op func(context.Context, uuid.UUID) (dbgen.ModelDownloadsView, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.id(w, r)
		if !ok {
			return
		}
		d, err := op(r.Context(), id)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.WriteData(w, r, http.StatusOK, download.ToAPI(d))
	}
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.fail(w, r, download.ErrNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// CodeLicenseNotAccepted means the model's license must be accepted first (ADR-029).
const CodeLicenseNotAccepted apierror.Code = "LICENSE_NOT_ACCEPTED"

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, download.ErrNotFound):
		httpx.WriteError(w, r, h.logger, apierror.NotFound("İndirme bulunamadı."))
	case errors.Is(err, download.ErrTargetNotFound):
		httpx.WriteError(w, r, h.logger, apierror.NotFound("Model ya da sürüm katalogda yok veya etkin değil."))
	case errors.Is(err, download.ErrAlreadyExists):
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusConflict, apierror.CodeConflict,
			"Bu sürüm için zaten bir indirme var."))
	case errors.Is(err, download.ErrAlreadyInstalled):
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusConflict, apierror.CodeConflict,
			"Bu sürüm zaten kurulu; yeniden indirmek için önce kurulumu kaldırın."))
	case errors.Is(err, download.ErrLicenseNotAccepted):
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusConflict, CodeLicenseNotAccepted,
			"Modelin lisansı kabul edilmedi. İndirmeden önce lisans koşullarını okuyup kabul edin."))
	case errors.Is(err, download.ErrInvalidState):
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusConflict, apierror.CodeConflict,
			"İndirme bu durumdayken bu işlem yapılamaz."))
	case errors.Is(err, download.ErrQueueUnavailable):
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable, apierror.CodeServiceUnavailable,
			"İndirme kuyruğa eklenemedi: görev kuyruğuna (Redis) ulaşılamıyor. Kayıt duruyor; devam ettirerek yeniden deneyin."))
	case r.Context().Err() != nil:
		// Client went away.
	default:
		h.logger.ErrorContext(r.Context(), "indirme işlemi başarısız", slog.Any("error", err))
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable, apierror.CodeServiceUnavailable,
			"İndirme işlemi yapılamadı: veritabanına ulaşılamıyor."))
	}
}
