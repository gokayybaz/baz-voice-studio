-- name: GetDownloadTarget :one
-- İndirilecek sürüm: etkin bir modelin etkin sürümü.
SELECT v.id, v.version, v.source_repository, v.source_revision, v.files, v.download_size_bytes
FROM model_versions v
JOIN models m ON m.id = v.model_id
WHERE m.model_key = sqlc.arg(model_key) AND v.version = sqlc.arg(version)
  AND m.catalog_status = 'active' AND v.catalog_status = 'active';

-- name: CreateDownload :one
INSERT INTO model_downloads (
    id, model_version_id, source_repository, source_revision, files, storage_dir, bytes_total
) VALUES (
    sqlc.arg(id), sqlc.arg(model_version_id), sqlc.arg(source_repository), sqlc.arg(source_revision),
    sqlc.arg(files), sqlc.arg(storage_dir), sqlc.arg(bytes_total)
)
RETURNING id;

-- name: GetDownload :one
SELECT * FROM model_downloads_view
WHERE id = sqlc.arg(id);

-- name: ListDownloads :many
-- En yeniden eskiye; iptal edilenler isteğe bağlı.
SELECT * FROM model_downloads_view
WHERE sqlc.arg(include_cancelled)::boolean OR status <> 'cancelled'
ORDER BY created_at DESC
LIMIT 200;

-- name: ListDownloadsForModel :many
-- Modelin sürümlerinin güncel (iptal edilmemiş) indirmeleri.
SELECT * FROM model_downloads_view
WHERE model_id = sqlc.arg(model_id) AND status <> 'cancelled';

-- name: StartDownload :one
-- Görev işlenmeye başladı. Yalnızca bekleyen ya da (yeniden kuyruğa alınmış)
-- süren indirme başlar; duraklatılmış/iptal edilmiş olan başlamaz.
UPDATE model_downloads
SET status = 'downloading', error = NULL, speed_bps = NULL,
    started_at = COALESCE(started_at, now())
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status IN ('pending', 'downloading')
RETURNING id;

-- name: UpdateDownloadProgress :one
-- İlerleme kaydı; satır dönmezse indirme bu arada duraklatıldı ya da iptal edildi.
UPDATE model_downloads
SET bytes_done = sqlc.arg(bytes_done), speed_bps = sqlc.narg(speed_bps), current_file = sqlc.narg(current_file)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'downloading'
RETURNING status;

-- name: RecordPausedProgress :exec
-- Duraklatılan denemenin son baytları: worker durduğunda diskteki değeri yazar.
UPDATE model_downloads
SET bytes_done = sqlc.arg(bytes_done)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'paused';

-- name: CompleteDownload :one
UPDATE model_downloads
SET status = 'completed', bytes_done = bytes_total, speed_bps = NULL, current_file = NULL,
    error = NULL, finished_at = now()
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'downloading'
RETURNING id;

-- name: FailDownload :one
UPDATE model_downloads
SET status = 'failed', speed_bps = NULL, error = sqlc.arg(error)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status IN ('pending', 'downloading')
RETURNING id;

-- name: PauseDownload :one
UPDATE model_downloads
SET status = 'paused', speed_bps = NULL
WHERE id = sqlc.arg(id) AND status IN ('pending', 'downloading')
RETURNING id;

-- name: ResumeDownload :one
-- Duraklatılmış ya da başarısız indirme yeniden kuyruğa alınır; attempt artar.
UPDATE model_downloads
SET status = 'pending', attempt = attempt + 1, error = NULL, speed_bps = NULL
WHERE id = sqlc.arg(id) AND status IN ('paused', 'failed')
RETURNING attempt;

-- name: CancelDownload :one
UPDATE model_downloads
SET status = 'cancelled', speed_bps = NULL, current_file = NULL, finished_at = now()
WHERE id = sqlc.arg(id) AND status IN ('pending', 'downloading', 'paused', 'failed')
RETURNING storage_dir;

-- name: DeleteDownload :one
-- Tamamlanmış ya da iptal edilmiş indirmenin kaydı silinir (dosyaları çağıran siler).
DELETE FROM model_downloads
WHERE id = sqlc.arg(id) AND status IN ('completed', 'cancelled')
RETURNING storage_dir;

-- name: PauseOrphanedDownloads :many
-- Worker açılışı: uzun süredir ilerleme yazmayan "süren" indirmeler sahipsiz
-- kalmıştır (süreç çöktü, kuyruk kaybedildi). Duraklatılır; kullanıcı devam ettirir.
UPDATE model_downloads
SET status = 'paused', speed_bps = NULL, error = sqlc.arg(error)
WHERE status = 'downloading' AND updated_at < now() - make_interval(secs => sqlc.arg(stale_after_seconds)::double precision)
RETURNING id;

-- name: ListPendingDownloads :many
-- Worker açılışı: kuyruğa alınmış ama görevi kaybolmuş olabilecek indirmeler.
SELECT id, attempt FROM model_downloads WHERE status = 'pending';
