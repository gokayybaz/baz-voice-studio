-- name: ListModelSyncState :many
-- Senkron karşılaştırması için mevcut modellerin anahtar, hash ve durumu.
SELECT id, model_key, content_hash, catalog_status, source
FROM models;

-- name: InsertModel :one
INSERT INTO models (
    model_key, name, provider, task, description, homepage,
    license_id, license_name, license_url, license_commercial_use, license_source,
    catalog_file, content_hash
) VALUES (
    sqlc.arg(model_key), sqlc.arg(name), sqlc.arg(provider), sqlc.arg(task), sqlc.arg(description), sqlc.narg(homepage),
    sqlc.arg(license_id), sqlc.arg(license_name), sqlc.arg(license_url), sqlc.arg(license_commercial_use), sqlc.arg(license_source),
    sqlc.arg(catalog_file), sqlc.arg(content_hash)
)
RETURNING id;

-- name: UpdateModel :exec
UPDATE models SET
    name = sqlc.arg(name),
    provider = sqlc.arg(provider),
    task = sqlc.arg(task),
    description = sqlc.arg(description),
    homepage = sqlc.narg(homepage),
    license_id = sqlc.arg(license_id),
    license_name = sqlc.arg(license_name),
    license_url = sqlc.arg(license_url),
    license_commercial_use = sqlc.arg(license_commercial_use),
    license_source = sqlc.arg(license_source),
    catalog_file = sqlc.arg(catalog_file),
    content_hash = sqlc.arg(content_hash),
    catalog_status = 'active',
    synced_at = now()
WHERE id = sqlc.arg(id);

-- name: MarkModelRemoved :exec
UPDATE models SET catalog_status = 'removed', synced_at = now()
WHERE id = sqlc.arg(id);

-- name: MarkModelVersionsRemoved :exec
-- Modelin, katalogda artık bulunmayan sürümleri (keep: kalan sürüm adları).
UPDATE model_versions SET catalog_status = 'removed'
WHERE model_id = sqlc.arg(model_id)
  AND catalog_status = 'active'
  AND NOT (version = ANY (sqlc.arg(keep)::text[]));

-- name: UpsertModelVersion :exec
INSERT INTO model_versions (
    model_id, version, source_type, source_repository, source_revision,
    files, download_size_bytes, languages, languages_source, devices,
    runtime, capabilities, parameter_count, trust_remote_code
) VALUES (
    sqlc.arg(model_id), sqlc.arg(version), sqlc.arg(source_type), sqlc.arg(source_repository), sqlc.arg(source_revision),
    sqlc.arg(files), sqlc.arg(download_size_bytes), sqlc.arg(languages), sqlc.narg(languages_source), sqlc.arg(devices),
    sqlc.arg(runtime), sqlc.arg(capabilities), sqlc.narg(parameter_count), sqlc.arg(trust_remote_code)
)
ON CONFLICT (model_id, version) DO UPDATE SET
    source_type = excluded.source_type,
    source_repository = excluded.source_repository,
    source_revision = excluded.source_revision,
    files = excluded.files,
    download_size_bytes = excluded.download_size_bytes,
    languages = excluded.languages,
    languages_source = excluded.languages_source,
    devices = excluded.devices,
    runtime = excluded.runtime,
    capabilities = excluded.capabilities,
    parameter_count = excluded.parameter_count,
    trust_remote_code = excluded.trust_remote_code,
    catalog_status = 'active';

-- name: ListCatalogSummary :many
-- CLI ve testler için: aktif/kaldırılmış modeller ve aktif sürüm sayıları.
SELECT m.model_key, m.task, m.catalog_status, m.license_commercial_use,
       count(v.id) FILTER (WHERE v.catalog_status = 'active')::int AS active_versions
FROM models m
LEFT JOIN model_versions v ON v.model_id = m.id
GROUP BY m.id
ORDER BY m.model_key;

-- name: ListCatalogModels :many
-- Model Explorer listesi (ADR-025). Sürüm düzeyindeki filtreler: modelin en az
-- bir etkin sürümü koşulu sağlamalı. q, çağıran tarafından LIKE için kaçışlanır.
SELECT m.id, m.model_key, m.name, m.provider, m.task, m.description,
       m.license_id, m.license_name, m.license_url, m.license_commercial_use, m.license_source
FROM models m
WHERE m.catalog_status = 'active'
  AND (sqlc.narg(task)::text IS NULL OR m.task = sqlc.narg(task)::text)
  AND (sqlc.narg(commercial_use)::text IS NULL OR m.license_commercial_use = sqlc.narg(commercial_use)::text)
  AND (sqlc.narg(q)::text IS NULL
       OR m.model_key ILIKE '%' || sqlc.narg(q)::text || '%'
       OR m.name ILIKE '%' || sqlc.narg(q)::text || '%'
       OR m.provider ILIKE '%' || sqlc.narg(q)::text || '%')
  AND EXISTS (
      SELECT 1 FROM model_versions v
      WHERE v.model_id = m.id
        AND v.catalog_status = 'active'
        AND (sqlc.narg(language)::text IS NULL OR EXISTS (
              SELECT 1 FROM jsonb_array_elements(v.languages) l
              WHERE l ->> 'code' = sqlc.narg(language)::text
                AND (sqlc.narg(language_support)::text[] IS NULL
                     OR l ->> 'support' = ANY (sqlc.narg(language_support)::text[]))))
        AND (sqlc.narg(device)::text IS NULL
             OR v.devices ->> sqlc.narg(device)::text = ANY (sqlc.arg(device_status)::text[])))
ORDER BY lower(m.name), m.model_key;

-- name: ListActiveVersionsForModels :many
SELECT model_id, version, runtime, languages, devices, capabilities,
       download_size_bytes, parameter_count, trust_remote_code
FROM model_versions
WHERE model_id = ANY (sqlc.arg(model_ids)::uuid[])
  AND catalog_status = 'active'
ORDER BY model_id, version;

-- name: GetCatalogModel :one
SELECT * FROM models WHERE model_key = sqlc.arg(model_key);

-- name: ListModelVersions :many
-- Bir modelin bütün sürümleri (kaldırılmışlar dahil).
SELECT * FROM model_versions WHERE model_id = sqlc.arg(model_id) ORDER BY version;
