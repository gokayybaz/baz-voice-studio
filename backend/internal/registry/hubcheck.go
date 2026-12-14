package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/gokayybaz/baz-voice-studio/backend/internal/database/dbgen"
	"github.com/gokayybaz/baz-voice-studio/backend/internal/hfhub"
)

// Hub check statuses (model_version_hub_checks.status, ADR-027).
const (
	HubVerified              = "verified"
	HubMismatch              = "mismatch"
	HubRevisionNotFound      = "revision_not_found"
	HubRepositoryUnavailable = "repository_unavailable"
	// HubFailed is not stored as a status: the attempt did not complete
	// (network, rate limit) and the previous result stays.
	HubFailed = "failed"
)

// Issue kinds: how a catalog file differs from the Hub.
const (
	IssueMissingOnHub   = "missing_on_hub"
	IssueSizeMismatch   = "size_mismatch"
	IssueSHA256Mismatch = "sha256_mismatch"
)

// HubIssue is one difference between a catalog file and the pinned revision.
type HubIssue struct {
	Path          string `json:"path"`
	Kind          string `json:"kind"`
	CatalogSize   *int64 `json:"catalog_size,omitempty"`
	HubSize       *int64 `json:"hub_size,omitempty"`
	CatalogSHA256 string `json:"catalog_sha256,omitempty"`
	HubSHA256     string `json:"hub_sha256,omitempty"`
}

// CompareFiles checks every catalog file against the Hub revision. Files on
// the Hub that the catalog does not list are not issues: the catalog names
// only what BAZ downloads. A SHA-256 is compared when both sides have one
// (the Hub reports it for LFS files only).
func CompareFiles(catalog []File, hub []hfhub.File) []HubIssue {
	byPath := make(map[string]hfhub.File, len(hub))
	for _, f := range hub {
		byPath[f.Path] = f
	}
	issues := []HubIssue{}
	for _, f := range catalog {
		h, ok := byPath[f.Path]
		if !ok {
			issues = append(issues, HubIssue{Path: f.Path, Kind: IssueMissingOnHub})
			continue
		}
		if h.Size >= 0 && h.Size != f.SizeBytes {
			cs, hs := f.SizeBytes, h.Size
			issues = append(issues, HubIssue{Path: f.Path, Kind: IssueSizeMismatch, CatalogSize: &cs, HubSize: &hs})
		}
		if f.SHA256 != "" && h.SHA256 != "" && !strings.EqualFold(f.SHA256, h.SHA256) {
			issues = append(issues, HubIssue{Path: f.Path, Kind: IssueSHA256Mismatch, CatalogSHA256: f.SHA256, HubSHA256: h.SHA256})
		}
	}
	return issues
}

// HubStore persists hub check results (*dbgen.Queries).
type HubStore interface {
	ListHubCheckTargets(ctx context.Context, modelID uuid.UUID) ([]dbgen.ListHubCheckTargetsRow, error)
	SaveHubCheckResult(ctx context.Context, arg dbgen.SaveHubCheckResultParams) error
	SaveHubCheckFailure(ctx context.Context, arg dbgen.SaveHubCheckFailureParams) error
}

// HubClient reads revision metadata (*hfhub.Client).
type HubClient interface {
	Revision(ctx context.Context, repo, revision string) (hfhub.Revision, error)
}

// HubOutcome is what happened to one version.
type HubOutcome struct {
	Version string     `json:"version"`
	Status  string     `json:"status"`
	Issues  []HubIssue `json:"issues"`
	Error   string     `json:"error,omitempty"`
}

const maxStoredError = 500

// CheckHub checks every active version of a model against the Hub and stores
// the results. An error is returned only when the database fails; Hub
// failures are recorded per version (HubFailed) without erasing the last result.
func CheckHub(ctx context.Context, store HubStore, client HubClient, modelID uuid.UUID) ([]HubOutcome, error) {
	targets, err := store.ListHubCheckTargets(ctx, modelID)
	if err != nil {
		return nil, err
	}
	out := make([]HubOutcome, 0, len(targets))
	for _, t := range targets {
		o, err := checkVersion(ctx, store, client, t)
		if err != nil {
			return out, fmt.Errorf("%s: %w", t.Version, err)
		}
		out = append(out, o)
	}
	return out, nil
}

func checkVersion(ctx context.Context, store HubStore, client HubClient, t dbgen.ListHubCheckTargetsRow) (HubOutcome, error) {
	o := HubOutcome{Version: t.Version, Issues: []HubIssue{}}
	var files []File
	if err := json.Unmarshal(t.Files, &files); err != nil {
		return o, fmt.Errorf("katalog dosyaları: %w", err)
	}

	params := dbgen.SaveHubCheckResultParams{
		ModelVersionID:  t.ID,
		CheckedRevision: &t.SourceRevision,
		CheckedFiles:    t.Files,
		Issues:          json.RawMessage("[]"),
	}
	rev, err := client.Revision(ctx, t.SourceRepository, t.SourceRevision)
	switch {
	case errors.Is(err, hfhub.ErrRevisionNotFound):
		o.Status = HubRevisionNotFound
	case errors.Is(err, hfhub.ErrRepositoryUnavailable):
		o.Status = HubRepositoryUnavailable
	case err != nil:
		if ctx.Err() != nil {
			return o, ctx.Err()
		}
		o.Status, o.Error = HubFailed, truncate(err.Error(), maxStoredError)
		return o, store.SaveHubCheckFailure(ctx, dbgen.SaveHubCheckFailureParams{ModelVersionID: t.ID, LastError: &o.Error})
	default:
		o.Issues = CompareFiles(files, rev.Files)
		o.Status = HubVerified
		if len(o.Issues) > 0 {
			o.Status = HubMismatch
		}
		issues, err := json.Marshal(o.Issues)
		if err != nil {
			return o, err
		}
		params.Issues = issues
		params.Gated = &rev.Gated
		params.Downloads = rev.Downloads
		params.Likes = rev.Likes
		if rev.LastModified != nil {
			params.LastModified = pgtype.Timestamptz{Time: *rev.LastModified, Valid: true}
		}
		params.PipelineTag = optional(rev.PipelineTag)
		params.LibraryName = optional(rev.LibraryName)
		params.HubLicense = optional(rev.License)
	}
	params.Status = &o.Status
	return o, store.SaveHubCheckResult(ctx, params)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
