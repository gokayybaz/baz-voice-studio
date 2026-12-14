-- name: ListHubCheckTargets :many
-- Hub kontrolü yapılacak sürümler: modelin etkin sürümleri.
SELECT id, version, source_repository, source_revision, files
FROM model_versions
WHERE model_id = sqlc.arg(model_id) AND catalog_status = 'active'
ORDER BY version;

-- name: SaveHubCheckResult :exec
-- Tamamlanan kontrol: önceki sonucun yerine geçer, son hatayı temizler.
INSERT INTO model_version_hub_checks (
    model_version_id, status, checked_at, checked_revision, checked_files, issues,
    gated, downloads, likes, last_modified, pipeline_tag, library_name, hub_license,
    last_attempt_at, last_error
) VALUES (
    sqlc.arg(model_version_id), sqlc.arg(status), now(), sqlc.arg(checked_revision), sqlc.arg(checked_files), sqlc.arg(issues),
    sqlc.narg(gated), sqlc.narg(downloads), sqlc.narg(likes), sqlc.narg(last_modified),
    sqlc.narg(pipeline_tag), sqlc.narg(library_name), sqlc.narg(hub_license),
    now(), NULL
)
ON CONFLICT (model_version_id) DO UPDATE SET
    status = excluded.status,
    checked_at = excluded.checked_at,
    checked_revision = excluded.checked_revision,
    checked_files = excluded.checked_files,
    issues = excluded.issues,
    gated = excluded.gated,
    downloads = excluded.downloads,
    likes = excluded.likes,
    last_modified = excluded.last_modified,
    pipeline_tag = excluded.pipeline_tag,
    library_name = excluded.library_name,
    hub_license = excluded.hub_license,
    last_attempt_at = excluded.last_attempt_at,
    last_error = NULL;

-- name: SaveHubCheckFailure :exec
-- Tamamlanamayan deneme (ağ hatası, Hub hatası): son sonuç korunur.
INSERT INTO model_version_hub_checks (model_version_id, last_attempt_at, last_error)
VALUES (sqlc.arg(model_version_id), now(), sqlc.arg(last_error))
ON CONFLICT (model_version_id) DO UPDATE SET
    last_attempt_at = excluded.last_attempt_at,
    last_error = excluded.last_error;

-- name: ListHubChecksForModel :many
-- Modelin bütün sürümlerinin son Hub kontrolü. stale: kontrolden sonra
-- katalogdaki revizyon ya da dosya listesi değişti.
SELECT h.*, v.version,
       (h.status IS NOT NULL AND (h.checked_revision <> v.source_revision OR h.checked_files <> v.files))::bool AS stale
FROM model_version_hub_checks h
JOIN model_versions v ON v.id = h.model_version_id
WHERE v.model_id = sqlc.arg(model_id);
