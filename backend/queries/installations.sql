-- name: GetInstallTarget :one
-- Kurulacak sürüm: etkin modelin etkin sürümü ve varsa doğrulanmış indirmesi.
SELECT v.id AS version_id, v.runtime,
       d.id AS download_id, d.source_revision, d.files
FROM model_versions v
JOIN models m ON m.id = v.model_id
LEFT JOIN model_downloads d
       ON d.model_version_id = v.id AND d.status = 'completed' AND d.verified_at IS NOT NULL
WHERE m.model_key = sqlc.arg(model_key) AND v.version = sqlc.arg(version)
  AND m.catalog_status = 'active' AND v.catalog_status = 'active';

-- name: CreateInstallation :one
INSERT INTO model_installations (
    id, model_version_id, runtime, download_id, source_revision, files, model_dir, env_dir
) VALUES (
    sqlc.arg(id), sqlc.arg(model_version_id), sqlc.arg(runtime), sqlc.arg(download_id),
    sqlc.arg(source_revision), sqlc.arg(files), sqlc.arg(model_dir), sqlc.arg(env_dir)
)
RETURNING id;

-- name: GetInstallation :one
SELECT * FROM model_installations_view WHERE id = sqlc.arg(id);

-- name: ListInstallations :many
SELECT * FROM model_installations_view ORDER BY created_at DESC LIMIT 200;

-- name: ListInstallationsForModel :many
SELECT * FROM model_installations_view WHERE model_id = sqlc.arg(model_id);

-- name: GetInstallationSource :one
-- Kurulumun kaynak indirmesinin dizini (kurulum bitince indirme yoktur).
SELECT d.storage_dir
FROM model_installations i
JOIN model_downloads d ON d.id = i.download_id
WHERE i.id = sqlc.arg(id);

-- name: StartInstallation :one
-- Görev başladı. Bekleyen ya da (kapanışta yeniden kuyruğa alınmış) süren kurulum başlar.
UPDATE model_installations
SET status = 'installing', phase = 'environment', error = NULL,
    started_at = COALESCE(started_at, now())
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status IN ('pending', 'installing')
RETURNING id;

-- name: SetInstallationPhase :one
-- Adım değişti ya da canlılık sinyali (updated_at yenilenir).
UPDATE model_installations
SET phase = sqlc.arg(phase)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'installing'
RETURNING id;

-- name: RecordInstallationEnvironment :exec
UPDATE model_installations
SET python_version = sqlc.narg(python_version), packages = sqlc.narg(packages), smoke_test = sqlc.narg(smoke_test)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'installing';

-- name: CompleteInstallation :one
-- Kurulum bitti: kaynak indirme kaydı aynı ifadede silinir (dosyalar taşındı).
WITH consumed AS (
    DELETE FROM model_downloads d
    USING model_installations src
    WHERE src.id = sqlc.arg(id) AND src.attempt = sqlc.arg(attempt) AND src.status = 'installing'
      AND d.id = src.download_id
)
UPDATE model_installations i
SET status = 'installed', phase = NULL, download_id = NULL, error = NULL, installed_at = now()
WHERE i.id = sqlc.arg(id) AND i.attempt = sqlc.arg(attempt) AND i.status = 'installing'
RETURNING i.id;

-- name: FailInstallation :one
UPDATE model_installations
SET status = 'failed', error = sqlc.arg(error)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status IN ('pending', 'installing')
RETURNING id;

-- name: RetryInstallation :one
UPDATE model_installations
SET status = 'pending', attempt = attempt + 1, phase = NULL, error = NULL
WHERE id = sqlc.arg(id) AND status = 'failed'
RETURNING attempt;

-- name: BeginRemoveInstallation :one
-- Kaldırma başlar; dosyaları çağıran siler, sonra DeleteInstallation.
UPDATE model_installations
SET status = 'removing', phase = NULL, installed_at = NULL
WHERE id = sqlc.arg(id) AND status IN ('installed', 'failed', 'removing')
RETURNING model_dir, env_dir;

-- name: DeleteInstallation :exec
DELETE FROM model_installations WHERE id = sqlc.arg(id) AND status = 'removing';

-- name: FailOrphanedInstallations :many
-- Worker açılışı: canlılık sinyali kesilmiş kurulumlar yarıda kalmıştır.
UPDATE model_installations
SET status = 'failed', error = sqlc.arg(error)
WHERE status = 'installing' AND updated_at < now() - make_interval(secs => sqlc.arg(stale_after_seconds)::double precision)
RETURNING id;

-- name: ListPendingInstallations :many
SELECT id, attempt FROM model_installations WHERE status = 'pending';

-- name: ListRemovingInstallations :many
SELECT id, model_dir, env_dir FROM model_installations WHERE status = 'removing';
