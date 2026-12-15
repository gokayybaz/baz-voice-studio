-- name: GetDownloadTarget :one
-- İndirilecek sürüm: etkin bir modelin etkin sürümü; modelin güncel lisansı kabul edilmiş mi.
SELECT v.id, v.version, v.source_repository, v.source_revision, v.files, v.download_size_bytes,
       EXISTS (
           SELECT 1 FROM model_license_acceptances a
           WHERE a.model_id = m.id AND a.license_id = m.license_id
       ) AS license_accepted,
       EXISTS (SELECT 1 FROM model_installations i WHERE i.model_version_id = v.id) AS installed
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
-- süren/doğrulanan indirme başlar; duraklatılmış/iptal edilmiş olan başlamaz.
-- Yeniden başlayan doğrulama baştan yapılır.
UPDATE model_downloads
SET status = 'downloading', error = NULL, speed_bps = NULL, bytes_verified = 0,
    started_at = COALESCE(started_at, now())
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status IN ('pending', 'downloading', 'verifying')
RETURNING id;

-- name: UpdateDownloadProgress :one
-- İlerleme kaydı. İnerken bytes_done, doğrulanırken bytes_verified yazılır.
-- Satır dönmezse indirme bu arada duraklatıldı ya da iptal edildi.
UPDATE model_downloads
SET bytes_done = CASE WHEN status = 'downloading' THEN sqlc.arg(bytes)::bigint ELSE bytes_done END,
    bytes_verified = CASE WHEN status = 'verifying' THEN sqlc.arg(bytes)::bigint ELSE bytes_verified END,
    speed_bps = sqlc.narg(speed_bps), current_file = sqlc.narg(current_file)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = sqlc.arg(status)::text
RETURNING status;

-- name: BeginVerification :one
-- Bütün baytlar indi; SHA-256 doğrulaması başlıyor.
UPDATE model_downloads
SET status = 'verifying', bytes_done = bytes_total, bytes_verified = 0, speed_bps = NULL, current_file = NULL
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'downloading'
RETURNING id;

-- name: RecordPausedProgress :exec
-- Duraklatılan denemenin son baytları: worker durduğunda diskteki değeri yazar.
UPDATE model_downloads
SET bytes_done = sqlc.arg(bytes_done)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'paused';

-- name: CompleteDownload :one
-- Doğrulama geçti.
UPDATE model_downloads
SET status = 'completed', bytes_done = bytes_total, speed_bps = NULL, current_file = NULL,
    error = NULL, finished_at = now(), verified_at = now(), bytes_verified = sqlc.arg(bytes_verified)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status = 'verifying'
RETURNING id;

-- name: FailDownload :one
UPDATE model_downloads
SET status = 'failed', speed_bps = NULL, current_file = NULL, error = sqlc.arg(error),
    bytes_done = COALESCE(sqlc.narg(bytes_done)::bigint, bytes_done)
WHERE id = sqlc.arg(id) AND attempt = sqlc.arg(attempt) AND status IN ('pending', 'downloading', 'verifying')
RETURNING id;

-- name: PauseDownload :one
UPDATE model_downloads
SET status = 'paused', speed_bps = NULL
WHERE id = sqlc.arg(id) AND status IN ('pending', 'downloading', 'verifying')
RETURNING id;

-- name: ResumeDownload :one
-- Duraklatılmış ya da başarısız indirme yeniden kuyruğa alınır; attempt artar.
UPDATE model_downloads
SET status = 'pending', attempt = attempt + 1, error = NULL, speed_bps = NULL
WHERE id = sqlc.arg(id) AND status IN ('paused', 'failed')
RETURNING attempt;

-- name: VerifyDownloadAgain :one
-- Tamamlanmış indirmenin dosyaları yeniden okunup doğrulanır (02.05'ten kalan
-- doğrulanmamış indirmeler ya da diskteki dosyalardan şüphe). Eksik dosya yeniden iner.
UPDATE model_downloads
SET status = 'pending', attempt = attempt + 1, error = NULL, finished_at = NULL,
    verified_at = NULL, bytes_verified = 0
WHERE model_downloads.id = sqlc.arg(id) AND status = 'completed'
  AND NOT EXISTS (SELECT 1 FROM model_installations i WHERE i.download_id = model_downloads.id)
RETURNING attempt;

-- name: DownloadLicenseAccepted :one
-- İndirmenin modelinin güncel lisansı kabul edilmiş mi (devam ettirmeden önce).
SELECT EXISTS (
    SELECT 1
    FROM model_downloads d
    JOIN model_versions v ON v.id = d.model_version_id
    JOIN models m ON m.id = v.model_id
    JOIN model_license_acceptances a ON a.model_id = m.id AND a.license_id = m.license_id
    WHERE d.id = sqlc.arg(id)
);

-- name: CancelDownload :one
UPDATE model_downloads
SET status = 'cancelled', speed_bps = NULL, current_file = NULL, finished_at = now()
WHERE id = sqlc.arg(id) AND status IN ('pending', 'downloading', 'verifying', 'paused', 'failed')
RETURNING storage_dir;

-- name: DeleteDownload :one
-- Tamamlanmış ya da iptal edilmiş indirmenin kaydı silinir (dosyaları çağıran siler).
-- Bir kurulumun kaynağı olan indirme silinemez.
DELETE FROM model_downloads
WHERE model_downloads.id = sqlc.arg(id) AND status IN ('completed', 'cancelled')
  AND NOT EXISTS (SELECT 1 FROM model_installations i WHERE i.download_id = model_downloads.id)
RETURNING storage_dir;

-- name: PauseOrphanedDownloads :many
-- Worker açılışı: uzun süredir ilerleme yazmayan "süren" indirmeler sahipsiz
-- kalmıştır (süreç çöktü, kuyruk kaybedildi). Duraklatılır; kullanıcı devam ettirir.
UPDATE model_downloads
SET status = 'paused', speed_bps = NULL, error = sqlc.arg(error)
WHERE status IN ('downloading', 'verifying') AND updated_at < now() - make_interval(secs => sqlc.arg(stale_after_seconds)::double precision)
RETURNING id;

-- name: ListPendingDownloads :many
-- Worker açılışı: kuyruğa alınmış ama görevi kaybolmuş olabilecek indirmeler.
SELECT id, attempt FROM model_downloads WHERE status = 'pending';
