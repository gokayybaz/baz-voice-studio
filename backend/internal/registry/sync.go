package registry

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
)

// syncLockKey serialises concurrent syncs (two API processes starting at once).
const syncLockKey int64 = 0x62617a_7265_6731 // "baz" "reg1"

// SyncedEventCode is recorded in system_events when a sync changed anything.
const SyncedEventCode = "registry.synced"

// TxBeginner is satisfied by *pgxpool.Pool and pgx.Conn.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// SyncResult lists model keys by what the sync did to them.
type SyncResult struct {
	Added     []string `json:"added"`
	Updated   []string `json:"updated"`
	Unchanged []string `json:"unchanged"`
	Removed   []string `json:"removed"`
}

// Changed reports whether the database was modified.
func (r SyncResult) Changed() bool {
	return len(r.Added)+len(r.Updated)+len(r.Removed) > 0
}

// Sync writes the catalog into the database in one transaction.
//
//   - New keys are inserted; changed entries (different hash) are updated.
//   - Models that left the catalog are not deleted: they are marked removed,
//     because downloads and installations will reference them (Phase 02).
//     The same applies to versions that left an entry.
//   - A model added by hand (source = manual) is never overwritten by the
//     catalog: a key clash is an error.
//
// Either everything is applied or nothing is.
func Sync(ctx context.Context, db TxBeginner, cat Catalog) (SyncResult, error) {
	var res SyncResult

	tx, err := db.Begin(ctx)
	if err != nil {
		return res, fmt.Errorf("katalog senkronu başlatılamadı: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", syncLockKey); err != nil {
		return res, fmt.Errorf("katalog senkron kilidi alınamadı: %w", err)
	}
	q := dbgen.New(tx)

	rows, err := q.ListModelSyncState(ctx)
	if err != nil {
		return res, fmt.Errorf("mevcut modeller okunamadı: %w", err)
	}
	existing := make(map[string]dbgen.ListModelSyncStateRow, len(rows))
	for _, r := range rows {
		existing[r.ModelKey] = r
	}

	inCatalog := make(map[string]bool, len(cat.Entries))
	for _, e := range cat.Entries {
		inCatalog[e.Key] = true
		cur, ok := existing[e.Key]
		switch {
		case !ok:
			id, err := q.InsertModel(ctx, insertParams(e))
			if err != nil {
				return res, fmt.Errorf("%s eklenemedi: %w", e.File, err)
			}
			if err := syncVersions(ctx, q, id, e); err != nil {
				return res, err
			}
			res.Added = append(res.Added, e.Key)
		case cur.Source != "registry":
			return res, fmt.Errorf("%s: %q anahtarı elle eklenmiş bir modele ait; katalog bu modeli değiştiremez", e.File, e.Key)
		case cur.ContentHash == e.Hash && cur.CatalogStatus == "active":
			res.Unchanged = append(res.Unchanged, e.Key)
		default:
			if err := q.UpdateModel(ctx, updateParams(cur.ID, e)); err != nil {
				return res, fmt.Errorf("%s güncellenemedi: %w", e.File, err)
			}
			if err := syncVersions(ctx, q, cur.ID, e); err != nil {
				return res, err
			}
			res.Updated = append(res.Updated, e.Key)
		}
	}

	for _, r := range rows {
		if inCatalog[r.ModelKey] || r.Source != "registry" || r.CatalogStatus == "removed" {
			continue
		}
		if err := q.MarkModelRemoved(ctx, r.ID); err != nil {
			return res, fmt.Errorf("%s kaldırıldı olarak işaretlenemedi: %w", r.ModelKey, err)
		}
		if err := q.MarkModelVersionsRemoved(ctx, dbgen.MarkModelVersionsRemovedParams{ModelID: r.ID, Keep: []string{}}); err != nil {
			return res, fmt.Errorf("%s sürümleri kaldırıldı olarak işaretlenemedi: %w", r.ModelKey, err)
		}
		res.Removed = append(res.Removed, r.ModelKey)
	}

	if res.Changed() {
		payload, _ := json.Marshal(res)
		if _, err := q.InsertSystemEvent(ctx, dbgen.InsertSystemEventParams{
			Level:   "INFO",
			Source:  "api",
			Code:    SyncedEventCode,
			Message: fmt.Sprintf("Model kataloğu senkronlandı: %d eklendi, %d güncellendi, %d kaldırıldı.", len(res.Added), len(res.Updated), len(res.Removed)),
			Payload: payload,
		}); err != nil {
			return res, fmt.Errorf("senkron olayı kaydedilemedi: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return SyncResult{}, fmt.Errorf("katalog senkronu tamamlanamadı: %w", err)
	}
	return res, nil
}

func syncVersions(ctx context.Context, q *dbgen.Queries, modelID uuid.UUID, e Entry) error {
	keep := make([]string, 0, len(e.Versions))
	for _, v := range e.Versions {
		if err := q.UpsertModelVersion(ctx, versionParams(modelID, v)); err != nil {
			return fmt.Errorf("%s (%s) yazılamadı: %w", e.File, v.Version, err)
		}
		keep = append(keep, v.Version)
	}
	if err := q.MarkModelVersionsRemoved(ctx, dbgen.MarkModelVersionsRemovedParams{ModelID: modelID, Keep: keep}); err != nil {
		return fmt.Errorf("%s: eski sürümler işaretlenemedi: %w", e.File, err)
	}
	return nil
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		// Only plain structs of strings and numbers are marshalled here.
		panic(err)
	}
	return b
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func insertParams(e Entry) dbgen.InsertModelParams {
	return dbgen.InsertModelParams{
		ModelKey:             e.Key,
		Name:                 e.Name,
		Provider:             e.Provider,
		Task:                 e.Task,
		Description:          mustJSON(e.Description),
		Homepage:             optional(e.Homepage),
		LicenseID:            e.License.ID,
		LicenseName:          e.License.Name,
		LicenseUrl:           e.License.URL,
		LicenseCommercialUse: e.License.CommercialUse,
		LicenseSource:        mustJSON(e.License.Source),
		CatalogFile:          e.File,
		ContentHash:          e.Hash,
	}
}

func updateParams(id uuid.UUID, e Entry) dbgen.UpdateModelParams {
	p := insertParams(e)
	return dbgen.UpdateModelParams{
		ID:                   id,
		Name:                 p.Name,
		Provider:             p.Provider,
		Task:                 p.Task,
		Description:          p.Description,
		Homepage:             p.Homepage,
		LicenseID:            p.LicenseID,
		LicenseName:          p.LicenseName,
		LicenseUrl:           p.LicenseUrl,
		LicenseCommercialUse: p.LicenseCommercialUse,
		LicenseSource:        p.LicenseSource,
		CatalogFile:          p.CatalogFile,
		ContentHash:          p.ContentHash,
	}
}

func versionParams(modelID uuid.UUID, v Version) dbgen.UpsertModelVersionParams {
	caps := v.Capabilities
	if caps == nil {
		caps = []string{}
	}
	return dbgen.UpsertModelVersionParams{
		ModelID:           modelID,
		Version:           v.Version,
		SourceType:        v.Source.Type,
		SourceRepository:  v.Source.Repository,
		SourceRevision:    v.Source.Revision,
		Files:             mustJSON(v.Files),
		DownloadSizeBytes: v.DownloadSize(),
		Languages:         mustJSON(v.Languages),
		LanguagesSource:   mustJSON(v.LanguagesSource),
		Devices:           mustJSON(v.Devices),
		Runtime:           v.Runtime,
		Capabilities:      caps,
		ParameterCount:    v.ParameterCount,
		TrustRemoteCode:   v.TrustRemoteCode,
	}
}
