-- name: GetLicenseAcceptance :one
-- Modelin güncel lisansının kabulü (katalogdaki lisans kimliği değiştiyse satır dönmez).
SELECT a.license_id, a.license_name, a.license_url, a.accepted_at
FROM model_license_acceptances a
JOIN models m ON m.id = a.model_id AND m.license_id = a.license_id
WHERE m.id = sqlc.arg(model_id);

-- name: AcceptLicense :one
-- Etkin modelin güncel lisansı kabul edilir; yeniden kabul tarihi yeniler.
INSERT INTO model_license_acceptances (model_id, license_id, license_name, license_url)
SELECT m.id, m.license_id, m.license_name, m.license_url
FROM models m
WHERE m.model_key = sqlc.arg(model_key) AND m.catalog_status = 'active'
ON CONFLICT (model_id, license_id) DO UPDATE
SET license_name = EXCLUDED.license_name, license_url = EXCLUDED.license_url, accepted_at = now()
RETURNING license_id, license_name, license_url, accepted_at;

-- name: RevokeLicense :execrows
-- Modelin bütün lisans kabulleri geri alınır. Süren indirmeler durmaz;
-- yeni indirme ve devam ettirme yeniden kabul ister.
DELETE FROM model_license_acceptances a
USING models m
WHERE m.id = a.model_id AND m.model_key = sqlc.arg(model_key);
