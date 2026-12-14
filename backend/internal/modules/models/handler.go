// Package models serves the model catalog to the Model Explorer (ADR-025).
// The data is what the registry sync wrote from registry/catalog (ADR-024);
// this package only reads it.
package models

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/contracts/apigen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
)

// Store reads the catalog tables (*dbgen.Queries).
type Store interface {
	ListCatalogModels(ctx context.Context, arg dbgen.ListCatalogModelsParams) ([]dbgen.ListCatalogModelsRow, error)
	ListActiveVersionsForModels(ctx context.Context, modelIDs []uuid.UUID) ([]dbgen.ListActiveVersionsForModelsRow, error)
	GetCatalogModel(ctx context.Context, modelKey string) (dbgen.Model, error)
	ListModelVersions(ctx context.Context, modelID uuid.UUID) ([]dbgen.ModelVersion, error)
}

// Handler exposes the catalog over HTTP.
type Handler struct {
	store  Store
	logger *slog.Logger
}

// NewHandler creates the models HTTP handler.
func NewHandler(store Store, logger *slog.Logger) *Handler {
	return &Handler{store: store, logger: logger}
}

// Routes mounts the routes (expected under /api/v1/models).
func (h *Handler) Routes(r chi.Router) {
	r.Get("/", h.list)
	r.Get("/{key}", h.get)
}

var (
	languagePattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,8})?$`)
	keyPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

	// defaultDeviceStatus: without an explicit device_status, only models the
	// author or BAZ vouch for are "compatible". Untested is not compatible.
	defaultDeviceStatus = []string{string(apigen.Verified), string(apigen.Claimed)}
)

const maxQueryLen = 100

// parseListParams validates the query string. Every problem is reported at once.
func parseListParams(r *http.Request) (dbgen.ListCatalogModelsParams, error) {
	var p dbgen.ListCatalogModelsParams
	// r.URL.Query() bozuk kodlamayı (ör. "q=100%") sessizce atar ve filtre
	// kaybolurdu; yanlış sonuç yerine hata döndürülür.
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return p, apierror.New(http.StatusBadRequest, apierror.CodeBadRequest,
			"Sorgu dizgesi çözümlenemedi; özel karakterleri URL kodlamasıyla gönderin (ör. % → %25).")
	}
	fields := map[string]string{}

	single := func(name string) (string, bool) {
		vals, ok := query[name]
		if !ok {
			return "", false
		}
		if len(vals) != 1 {
			fields[name] = "en fazla bir kez verilebilir"
			return "", false
		}
		return strings.TrimSpace(vals[0]), true
	}
	enum := func(name string, valid func(string) bool, allowed string) *string {
		v, ok := single(name)
		if !ok {
			return nil
		}
		if !valid(v) {
			fields[name] = "geçerli değerler: " + allowed
			return nil
		}
		return &v
	}
	list := func(name string, valid func(string) bool, allowed string) []string {
		v, ok := single(name)
		if !ok {
			return nil
		}
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if !valid(part) {
				fields[name] = "virgülle ayrılmış liste; geçerli değerler: " + allowed
				return nil
			}
			out = append(out, part)
		}
		return out
	}

	p.Task = enum("task", func(s string) bool { return apigen.ModelTask(s).Valid() },
		"tts, stt, voice_conversion, enhancement, separation, vad")
	p.CommercialUse = enum("commercial_use", func(s string) bool { return apigen.CommercialUse(s).Valid() },
		"allowed, not_allowed, unknown")
	p.Device = enum("device", func(s string) bool { return apigen.ComputeDevice(s).Valid() },
		"mps, mlx, cuda, cpu")
	p.LanguageSupport = list("language_support", func(s string) bool { return apigen.LanguageSupport(s).Valid() },
		"official, community, experimental, unverified")
	p.DeviceStatus = list("device_status", func(s string) bool { return apigen.DeviceStatus(s).Valid() },
		"verified, claimed, untested, unsupported")

	if v, ok := single("language"); ok {
		v = strings.ToLower(v)
		if languagePattern.MatchString(v) {
			p.Language = &v
		} else {
			fields["language"] = "BCP 47 dil kodu olmalı (ör. tr, en, zh-cn)"
		}
	}
	if v, ok := single("q"); ok {
		switch n := len([]rune(v)); {
		case n == 0:
			fields["q"] = "boş olamaz"
		case n > maxQueryLen:
			fields["q"] = fmt.Sprintf("en fazla %d karakter olabilir", maxQueryLen)
		default:
			escaped := likeEscaper.Replace(v)
			p.Q = &escaped
		}
	}

	if _, given := query["language_support"]; given && !has(query, "language") {
		fields["language_support"] = "yalnızca language ile birlikte kullanılabilir"
	}
	if _, given := query["device_status"]; given && !has(query, "device") {
		fields["device_status"] = "yalnızca device ile birlikte kullanılabilir"
	}
	if p.Device != nil && p.DeviceStatus == nil {
		p.DeviceStatus = defaultDeviceStatus
	}
	if p.DeviceStatus == nil {
		p.DeviceStatus = []string{} // device yokken sorguda kullanılmaz
	}

	if len(fields) > 0 {
		details := make(map[string]any, len(fields))
		for k, v := range fields {
			details[k] = v
		}
		return p, apierror.New(http.StatusBadRequest, apierror.CodeBadRequest, "Filtre parametreleri geçersiz.").
			WithDetails(map[string]any{"fields": details})
	}
	return p, nil
}

func has(q map[string][]string, name string) bool {
	_, ok := q[name]
	return ok
}

// likeEscaper escapes LIKE wildcards: a search for "50%" means the text "50%".
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (h *Handler) unavailable(w http.ResponseWriter, r *http.Request, err error) {
	h.logger.WarnContext(r.Context(), "model kataloğu okunamadı", "error", err)
	httpx.WriteError(w, r, h.logger, apierror.New(http.StatusServiceUnavailable,
		apierror.CodeServiceUnavailable, "Model kataloğu okunamadı: veritabanına ulaşılamıyor."))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	params, err := parseListParams(r)
	if err != nil {
		httpx.WriteError(w, r, h.logger, err)
		return
	}

	rows, err := h.store.ListCatalogModels(r.Context(), params)
	if err != nil {
		h.unavailable(w, r, err)
		return
	}
	ids := make([]uuid.UUID, 0, len(rows))
	for _, m := range rows {
		ids = append(ids, m.ID)
	}
	versions := map[uuid.UUID][]apigen.ModelVersionSummary{}
	if len(ids) > 0 {
		vrows, err := h.store.ListActiveVersionsForModels(r.Context(), ids)
		if err != nil {
			h.unavailable(w, r, err)
			return
		}
		for _, v := range vrows {
			s, err := toVersionSummary(v)
			if err != nil {
				httpx.WriteError(w, r, h.logger, apierror.Internal(err))
				return
			}
			versions[v.ModelID] = append(versions[v.ModelID], s)
		}
	}

	out := make([]apigen.ModelSummary, 0, len(rows))
	for _, m := range rows {
		s := apigen.ModelSummary{
			Key:      m.ModelKey,
			Name:     m.Name,
			Provider: m.Provider,
			Task:     apigen.ModelTask(m.Task),
			Versions: versions[m.ID],
		}
		if s.Versions == nil {
			s.Versions = []apigen.ModelVersionSummary{}
		}
		lic, err := toLicense(m.LicenseID, m.LicenseName, m.LicenseUrl, m.LicenseCommercialUse, m.LicenseSource)
		if err == nil {
			s.License = lic
			err = json.Unmarshal(m.Description, &s.Description)
		}
		if err != nil {
			httpx.WriteError(w, r, h.logger, apierror.Internal(fmt.Errorf("%s: %w", m.ModelKey, err)))
			return
		}
		out = append(out, s)
	}
	httpx.WriteData(w, r, http.StatusOK, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	notFound := apierror.NotFound(fmt.Sprintf("%q anahtarlı bir model katalogda yok.", key))
	if !keyPattern.MatchString(key) {
		httpx.WriteError(w, r, h.logger, notFound)
		return
	}

	m, err := h.store.GetCatalogModel(r.Context(), key)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, r, h.logger, notFound)
		return
	}
	if err != nil {
		h.unavailable(w, r, err)
		return
	}
	vrows, err := h.store.ListModelVersions(r.Context(), m.ID)
	if err != nil {
		h.unavailable(w, r, err)
		return
	}

	detail, err := toDetail(m, vrows)
	if err != nil {
		httpx.WriteError(w, r, h.logger, apierror.Internal(fmt.Errorf("%s: %w", key, err)))
		return
	}
	httpx.WriteData(w, r, http.StatusOK, detail)
}

func toLicense(id, name, url, commercial string, source json.RawMessage) (apigen.ModelLicense, error) {
	lic := apigen.ModelLicense{Id: id, Name: name, Url: url, CommercialUse: apigen.CommercialUse(commercial)}
	return lic, json.Unmarshal(source, &lic.Source)
}

func toVersionSummary(v dbgen.ListActiveVersionsForModelsRow) (apigen.ModelVersionSummary, error) {
	s := apigen.ModelVersionSummary{
		Version:           v.Version,
		Runtime:           v.Runtime,
		Capabilities:      v.Capabilities,
		DownloadSizeBytes: v.DownloadSizeBytes,
		ParameterCount:    v.ParameterCount,
		TrustRemoteCode:   v.TrustRemoteCode,
	}
	if s.Capabilities == nil {
		s.Capabilities = []string{}
	}
	if err := json.Unmarshal(v.Languages, &s.Languages); err != nil {
		return s, fmt.Errorf("%s dilleri: %w", v.Version, err)
	}
	if err := json.Unmarshal(v.Devices, &s.Devices); err != nil {
		return s, fmt.Errorf("%s cihazları: %w", v.Version, err)
	}
	return s, nil
}

func toDetail(m dbgen.Model, vrows []dbgen.ModelVersion) (apigen.ModelDetail, error) {
	d := apigen.ModelDetail{
		Key:           m.ModelKey,
		Name:          m.Name,
		Provider:      m.Provider,
		Task:          apigen.ModelTask(m.Task),
		Homepage:      m.Homepage,
		CatalogStatus: apigen.CatalogStatus(m.CatalogStatus),
		CatalogFile:   m.CatalogFile,
		SyncedAt:      m.SyncedAt,
		Versions:      make([]apigen.ModelVersionDetail, 0, len(vrows)),
	}
	lic, err := toLicense(m.LicenseID, m.LicenseName, m.LicenseUrl, m.LicenseCommercialUse, m.LicenseSource)
	if err != nil {
		return d, fmt.Errorf("lisans: %w", err)
	}
	d.License = lic
	if err := json.Unmarshal(m.Description, &d.Description); err != nil {
		return d, fmt.Errorf("açıklama: %w", err)
	}

	for _, v := range vrows {
		vd := apigen.ModelVersionDetail{
			Version:       v.Version,
			CatalogStatus: apigen.CatalogStatus(v.CatalogStatus),
			Source: apigen.ModelVersionSource{
				Type:       apigen.ModelVersionSourceType(v.SourceType),
				Repository: v.SourceRepository,
				Revision:   v.SourceRevision,
			},
			Runtime:           v.Runtime,
			Capabilities:      v.Capabilities,
			DownloadSizeBytes: v.DownloadSizeBytes,
			ParameterCount:    v.ParameterCount,
			TrustRemoteCode:   v.TrustRemoteCode,
		}
		if vd.Capabilities == nil {
			vd.Capabilities = []string{}
		}
		for name, pair := range map[string]struct {
			raw []byte
			dst any
		}{
			"dosyalar": {v.Files, &vd.Files},
			"diller":   {v.Languages, &vd.Languages},
			"cihazlar": {v.Devices, &vd.Devices},
		} {
			if err := json.Unmarshal(pair.raw, pair.dst); err != nil {
				return d, fmt.Errorf("%s %s: %w", v.Version, name, err)
			}
		}
		if len(v.LanguagesSource) > 0 && string(v.LanguagesSource) != "null" {
			var src apigen.ClaimSource
			if err := json.Unmarshal(v.LanguagesSource, &src); err != nil {
				return d, fmt.Errorf("%s dil kaynağı: %w", v.Version, err)
			}
			vd.LanguagesSource = &src
		}
		d.Versions = append(d.Versions, vd)
	}
	return d, nil
}
