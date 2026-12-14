-- +goose Up
-- BAZ Voice Studio — model indirmeleri (Spike 02.05, ADR-028).
-- Bir indirme, oluşturulduğu andaki katalog revizyonunu ve dosya listesini
-- saklar: katalog sonradan değişse de aynı dosyalar indirilir. Dosyalar
-- baz-data/models/downloads/<id>/ altına yazılır (storage_dir, veri köküne
-- göre göreli). Bütünlük (SHA-256) doğrulaması ve kuruluma taşıma 02.06'dadır.

CREATE TABLE model_downloads (
    id                uuid        PRIMARY KEY DEFAULT uuidv7(),
    model_version_id  uuid        NOT NULL REFERENCES model_versions (id) ON DELETE CASCADE,
    status            text        NOT NULL DEFAULT 'pending'
                                  CHECK (status IN ('pending', 'downloading', 'paused', 'completed', 'failed', 'cancelled')),
    -- Her devam ettirmede artar; kuyruk görevinin kimliği buna bağlıdır.
    attempt           integer     NOT NULL DEFAULT 1 CHECK (attempt >= 1),
    source_repository text        NOT NULL,
    source_revision   text        NOT NULL CHECK (source_revision ~ '^[0-9a-f]{40}$'),
    files             jsonb       NOT NULL CHECK (jsonb_typeof(files) = 'array' AND jsonb_array_length(files) > 0),
    storage_dir       text        NOT NULL,
    bytes_total       bigint      NOT NULL CHECK (bytes_total > 0),
    bytes_done        bigint      NOT NULL DEFAULT 0 CHECK (bytes_done >= 0 AND bytes_done <= bytes_total),
    speed_bps         bigint      CHECK (speed_bps IS NULL OR speed_bps >= 0),
    current_file      text,
    error             text,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    started_at        timestamptz,
    finished_at       timestamptz,
    CONSTRAINT model_downloads_finished CHECK (
        (status IN ('completed', 'cancelled')) = (finished_at IS NOT NULL)
    ),
    CONSTRAINT model_downloads_completed_bytes CHECK (
        status <> 'completed' OR bytes_done = bytes_total
    )
);

-- Bir sürümün aynı anda tek bir canlı ya da tamamlanmış indirmesi olur.
-- İptal edilenler geçmiş olarak kalır.
CREATE UNIQUE INDEX model_downloads_one_per_version
    ON model_downloads (model_version_id) WHERE status <> 'cancelled';

CREATE INDEX model_downloads_created_at ON model_downloads (created_at DESC);

CREATE TRIGGER model_downloads_set_updated_at
    BEFORE UPDATE ON model_downloads
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- API ve worker'ın okuduğu biçim: indirme + model anahtarı, adı, sürümü.
CREATE VIEW model_downloads_view AS
SELECT d.*, m.model_key, m.name AS model_name, v.version, v.model_id
FROM model_downloads d
JOIN model_versions v ON v.id = d.model_version_id
JOIN models m ON m.id = v.model_id;

-- +goose Down
DROP VIEW model_downloads_view;
DROP TABLE model_downloads;
