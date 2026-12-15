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
	"github.com/gokayybaz/baz-voice-studio/backend/internal/download"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/install"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/apierror"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/pkg/httpx"
)

// Store reads the catalog tables (*dbgen.Queries).
type Store interface {
	ListCatalogModels(ctx context.Context, arg dbgen.ListCatalogModelsParams) ([]dbgen.ListCatalogModelsRow, error)
	ListActiveVersionsForModels(ctx context.Context, modelIDs []uuid.UUID) ([]dbgen.ListActiveVersionsForModelsRow, error)
	GetCatalogModel(ctx context.Context, modelKey string) (dbgen.Model, error)
	ListModelVersions(ctx context.Context, modelID uuid.UUID) ([]dbgen.ModelVersion, error)
	ListHubChecksForModel(ctx context.Context, modelID uuid.UUID) ([]dbgen.ListHubChecksForModelRow, error)
	ListDownloadsForModel(ctx context.Context, modelID uuid.UUID) ([]dbgen.ModelDownloadsView, error)
	ListInstallationsForModel(ctx context.Context, modelID uuid.UUID) ([]dbgen.ModelInstallationsView, error)
	GetLicenseAcceptance(ctx context.Context, modelID uuid.UUID) (dbgen.GetLicenseAcceptanceRow, error)
	AcceptLicense(ctx context.Context, modelKey string) (dbgen.AcceptLicenseRow, error)
	RevokeLicense(ctx context.Context, modelKey string) (int64, error)
}

// HubChecker compares a model's active versions with the Hugging Face Hub and
// stores the results (ADR-027). It returns an error only when storing fails;
// Hub failures are recorded per version.
type HubChecker interface {
	CheckHub(ctx context.Context, modelID uuid.UUID) error
}

// HubCheckerFunc adapts a function to HubChecker.
type HubCheckerFunc func(ctx context.Context, modelID uuid.UUID) error

// CheckHub implements HubChecker.
func (f HubCheckerFunc) CheckHub(ctx context.Context, modelID uuid.UUID) error {
	return f(ctx, modelID)
}

// Handler exposes the catalog over HTTP.
type Handler struct {
	store Store
	hub   HubChecker
	// startDownload serves POST /{key}/versions/{version}/download (downloads module).
	startDownload http.HandlerFunc
	startInstall  http.HandlerFunc
	logger        *slog.Logger
}

// NewHandler creates the models HTTP handler.
func NewHandler(store Store, logger *slog.Logger) *Handler {
	return &Handler{store: store, logger: logger}
}

// WithHubChecker enables POST /{key}/hub-check. Without it the route is not mounted.
func (h *Handler) WithHubChecker(hub HubChecker) *Handler {
	h.hub = hub
	return h
}

// WithInstallStart mounts POST /{key}/versions/{version}/install.
func (h *Handler) WithInstallStart(start http.HandlerFunc) *Handler {
	h.startInstall = start
	return h
}

// WithDownloadStart mounts POST /{key}/versions/{version}/download.
func (h *Handler) WithDownloadStart(start http.HandlerFunc) *Handler {
	h.startDownload = start
	return h
}

// Routes mounts the routes (expected under /api/v1/models).
func (h *Handler) Routes(r chi.Router) {
	r.Get("/", h.list)
	r.Get("/{key}", h.get)
	r.Put("/{key}/license-acceptance", h.acceptLicense)
	r.Delete("/{key}/license-acceptance", h.revokeLicense)
	if h.hub != nil {
		r.Post("/{key}/hub-check", h.hubCheck)
	}
	if h.startDownload != nil {
		r.Post("/{key}/versions/{version}/download", h.startDownload)
	}
	if h.startInstall != nil {
		r.Post("/{key}/versions/{version}/install", h.startInstall)
	}
}

var (
	languagePattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,8})?$`)
	keyPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}$`)

	// defaultDeviceStatus: without an explicit device_status, only models the
	// author or BAZ vouch for are "compatible". Untested is not compatible.
	defaultDeviceStatus = []string{string(apigen.DeviceStatusVerified), string(apigen.DeviceStatusClaimed)}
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
	m, ok := h.findModel(w, r)
	if !ok {
		return
	}
	h.writeDetail(w, r, m)
}

// hubCheck runs the Hub comparison for the model, then answers with the
// refreshed detail. Hub failures are part of the detail (hub.last_error).
func (h *Handler) hubCheck(w http.ResponseWriter, r *http.Request) {
	m, ok := h.findModel(w, r)
	if !ok {
		return
	}
	if err := h.hub.CheckHub(r.Context(), m.ID); err != nil {
		if r.Context().Err() != nil {
			return // istemci vazgeçti
		}
		h.unavailable(w, r, err)
		return
	}
	h.logger.InfoContext(r.Context(), "Hugging Face kontrolü yapıldı", "model", m.ModelKey)
	h.writeDetail(w, r, m)
}

// acceptLicense records that the user accepted the model's current license
// (ADR-029). Only active models can be accepted: removed ones cannot be downloaded.
func (h *Handler) acceptLicense(w http.ResponseWriter, r *http.Request) {
	m, ok := h.findModel(w, r)
	if !ok {
		return
	}
	a, err := h.store.AcceptLicense(r.Context(), m.ModelKey)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, r, h.logger, apierror.New(http.StatusConflict, apierror.CodeConflict,
			"Model katalogdan kaldırılmış; lisansı kabul edilemez."))
		return
	}
	if err != nil {
		h.unavailable(w, r, err)
		return
	}
	h.logger.InfoContext(r.Context(), "model lisansı kabul edildi", "model", m.ModelKey, "license", a.LicenseID)
	httpx.WriteData(w, r, http.StatusOK, apigen.LicenseAcceptance{
		LicenseId: a.LicenseID, LicenseName: a.LicenseName, LicenseUrl: a.LicenseUrl, AcceptedAt: a.AcceptedAt,
	})
}

func (h *Handler) revokeLicense(w http.ResponseWriter, r *http.Request) {
	m, ok := h.findModel(w, r)
	if !ok {
		return
	}
	if _, err := h.store.RevokeLicense(r.Context(), m.ModelKey); err != nil {
		h.unavailable(w, r, err)
		return
	}
	h.logger.InfoContext(r.Context(), "model lisans kabulü geri alındı", "model", m.ModelKey)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) findModel(w http.ResponseWriter, r *http.Request) (dbgen.Model, bool) {
	key := chi.URLParam(r, "key")
	notFound := apierror.NotFound(fmt.Sprintf("%q anahtarlı bir model katalogda yok.", key))
	if !keyPattern.MatchString(key) {
		httpx.WriteError(w, r, h.logger, notFound)
		return dbgen.Model{}, false
	}
	m, err := h.store.GetCatalogModel(r.Context(), key)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, r, h.logger, notFound)
		return m, false
	}
	if err != nil {
		h.unavailable(w, r, err)
		return m, false
	}
	return m, true
}

func (h *Handler) writeDetail(w http.ResponseWriter, r *http.Request, m dbgen.Model) {
	vrows, err := h.store.ListModelVersions(r.Context(), m.ID)
	if err != nil {
		h.unavailable(w, r, err)
		return
	}
	hrows, err := h.store.ListHubChecksForModel(r.Context(), m.ID)
	if err != nil {
		h.unavailable(w, r, err)
		return
	}

	drows, err := h.store.ListDownloadsForModel(r.Context(), m.ID)
	if err != nil {
		h.unavailable(w, r, err)
		return
	}

	irows, err := h.store.ListInstallationsForModel(r.Context(), m.ID)
	if err != nil {
		h.unavailable(w, r, err)
		return
	}

	detail, err := toDetail(m, vrows, hrows, drows)
	if err != nil {
		httpx.WriteError(w, r, h.logger, apierror.Internal(fmt.Errorf("%s: %w", m.ModelKey, err)))
		return
	}
	installs := make(map[uuid.UUID]dbgen.ModelInstallationsView, len(irows))
	for _, ir := range irows {
		installs[ir.ModelVersionID] = ir
	}
	for i := range detail.Versions {
		if ir, ok := installs[vrowsID(vrows, detail.Versions[i].Version)]; ok {
			api := install.ToAPI(ir)
			detail.Versions[i].Installation = &api
		}
	}
	switch a, err := h.store.GetLicenseAcceptance(r.Context(), m.ID); {
	case err == nil:
		detail.LicenseAcceptance = &apigen.LicenseAcceptance{
			LicenseId: a.LicenseID, LicenseName: a.LicenseName, LicenseUrl: a.LicenseUrl, AcceptedAt: a.AcceptedAt,
		}
	case !errors.Is(err, pgx.ErrNoRows):
		h.unavailable(w, r, err)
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

func toDetail(m dbgen.Model, vrows []dbgen.ModelVersion, hrows []dbgen.ListHubChecksForModelRow, drows []dbgen.ModelDownloadsView) (apigen.ModelDetail, error) {
	downloads := make(map[uuid.UUID]dbgen.ModelDownloadsView, len(drows))
	for _, dr := range drows {
		downloads[dr.ModelVersionID] = dr
	}
	hubs := make(map[uuid.UUID]dbgen.ListHubChecksForModelRow, len(hrows))
	for _, hr := range hrows {
		hubs[hr.ModelVersionID] = hr
	}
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
		if hr, ok := hubs[v.ID]; ok {
			hub, err := toHubCheck(hr, m.LicenseID)
			if err != nil {
				return d, fmt.Errorf("%s hub kontrolü: %w", v.Version, err)
			}
			vd.Hub = &hub
		}
		if dr, ok := downloads[v.ID]; ok {
			api := download.ToAPI(dr)
			vd.Download = &api
		}
		d.Versions = append(d.Versions, vd)
	}
	return d, nil
}

func toHubCheck(hr dbgen.ListHubChecksForModelRow, catalogLicense string) (apigen.HubCheck, error) {
	hub := apigen.HubCheck{
		Stale:         hr.Stale,
		LastAttemptAt: hr.LastAttemptAt,
		LastError:     hr.LastError,
		Downloads:     hr.Downloads,
		Likes:         hr.Likes,
		PipelineTag:   hr.PipelineTag,
		LibraryName:   hr.LibraryName,
		License:       hr.HubLicense,
	}
	if err := json.Unmarshal(hr.Issues, &hub.Issues); err != nil {
		return hub, err
	}
	if hr.Status != nil {
		st := apigen.HubCheckStatus(*hr.Status)
		hub.Status = &st
	}
	if hr.Gated != nil {
		g := apigen.HubGated(*hr.Gated)
		hub.Gated = &g
	}
	if hr.CheckedAt.Valid {
		hub.CheckedAt = &hr.CheckedAt.Time
	}
	if hr.LastModified.Valid {
		hub.LastModified = &hr.LastModified.Time
	}
	if hr.HubLicense != nil {
		hub.LicenseMatches = licenseMatches(catalogLicense, *hr.HubLicense)
	}
	return hub, nil
}

// licenseMatches compares the catalog's SPDX id with the Hub's card tag.
// nil when they cannot be compared: a LicenseRef-… id has no Hub tag, and
// "other" or an empty tag says nothing.
func licenseMatches(catalog, hub string) *bool {
	hub = strings.ToLower(strings.TrimSpace(hub))
	if strings.HasPrefix(catalog, "LicenseRef-") || hub == "" || hub == "other" || hub == "unknown" {
		return nil
	}
	match := false
	for _, tag := range strings.Split(hub, ",") {
		if strings.EqualFold(strings.TrimSpace(tag), catalog) {
			match = true
		}
	}
	return &match
}

// vrowsID finds a version's id by name.
func vrowsID(vrows []dbgen.ModelVersion, version string) uuid.UUID {
	for _, v := range vrows {
		if v.Version == version {
			return v.ID
		}
	}
	return uuid.Nil
}
