-- +goose Up
-- BAZ Voice Studio — model kurulumları (Spike 02.07, ADR-030).
-- Kurulum, doğrulanmış bir indirmeden başlar: runtime'ın kilitli paketleriyle
-- izole bir venv kurulur (models/environments/<id>), duman testi geçerse indirilen
-- dosyalar models/installed/<id> altına taşınır ve indirme kaydı silinir.
-- Bir sürümün tek kurulumu olur; başarısız olan yeniden denenir ya da kaldırılır.

CREATE TABLE model_installations (
    id                 uuid        PRIMARY KEY DEFAULT uuidv7(),
    model_version_id   uuid        NOT NULL UNIQUE REFERENCES model_versions (id) ON DELETE CASCADE,
    status             text        NOT NULL DEFAULT 'pending'
                                   CHECK (status IN ('pending', 'installing', 'installed', 'failed', 'removing')),
    attempt            integer     NOT NULL DEFAULT 1 CHECK (attempt >= 1),
    -- Kurulurken adım: environment (uv sync) → smoke (duman testi) → finalize (taşıma).
    phase              text        CHECK (phase IS NULL OR phase IN ('environment', 'smoke', 'finalize')),
    runtime            text        NOT NULL,
    -- Kaynak indirme; kurulum bitince indirme kaydı silinir ve bu alan boşalır.
    download_id        uuid        REFERENCES model_downloads (id),
    source_revision    text        NOT NULL CHECK (source_revision ~ '^[0-9a-f]{40}$'),
    files              jsonb       NOT NULL CHECK (jsonb_typeof(files) = 'array'),
    model_dir          text        NOT NULL,
    env_dir            text        NOT NULL,
    python_version     text,
    packages           jsonb       CHECK (packages IS NULL OR jsonb_typeof(packages) = 'array'),
    smoke_test         jsonb,
    error              text,
    measured_memory_mb integer     CHECK (measured_memory_mb IS NULL OR measured_memory_mb > 0),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    started_at         timestamptz,
    installed_at       timestamptz,
    CONSTRAINT model_installations_installed CHECK (
        (status = 'installed') = (installed_at IS NOT NULL)
    ),
    CONSTRAINT model_installations_source CHECK (
        status IN ('installed', 'removing') OR download_id IS NOT NULL
    )
);

CREATE INDEX model_installations_download ON model_installations (download_id) WHERE download_id IS NOT NULL;

CREATE TRIGGER model_installations_set_updated_at
    BEFORE UPDATE ON model_installations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE VIEW model_installations_view AS
SELECT i.*, m.model_key, m.name AS model_name, v.version, v.model_id
FROM model_installations i
JOIN model_versions v ON v.id = i.model_version_id
JOIN models m ON m.id = v.model_id;

-- +goose Down
DROP VIEW model_installations_view;
DROP TABLE model_installations;
