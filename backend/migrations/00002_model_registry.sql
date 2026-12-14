-- +goose Up
-- BAZ Voice Studio — model kataloğu (ADR-008, ADR-024).
-- Kaynak: registry/catalog/*.yaml. Backend açılışta tek bir işlemde senkronlar.
-- Katalogdan çıkan kayıt silinmez, catalog_status = 'removed' olur: ileride
-- indirme ve kurulum kayıtları bu satırlara bağlanacak.

CREATE TABLE models (
    id                      uuid        PRIMARY KEY DEFAULT uuidv7(),
    model_key               text        NOT NULL UNIQUE CHECK (model_key ~ '^[a-z0-9][a-z0-9-]{1,62}$'),
    name                    text        NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    provider                text        NOT NULL CHECK (length(btrim(provider)) BETWEEN 1 AND 100),
    task                    text        NOT NULL CHECK (task IN ('tts', 'stt', 'voice_conversion', 'enhancement', 'separation', 'vad')),
    description             jsonb       NOT NULL CHECK (jsonb_typeof(description) = 'object' AND description ? 'tr' AND description ? 'en'),
    homepage                text,
    license_id              text        NOT NULL,
    license_name            text        NOT NULL,
    license_url             text        NOT NULL,
    license_commercial_use  text        NOT NULL CHECK (license_commercial_use IN ('allowed', 'not_allowed', 'unknown')),
    license_source          jsonb       NOT NULL CHECK (jsonb_typeof(license_source) = 'object'),
    source                  text        NOT NULL DEFAULT 'registry' CHECK (source IN ('registry', 'manual')),
    catalog_status          text        NOT NULL DEFAULT 'active' CHECK (catalog_status IN ('active', 'removed')),
    catalog_file            text        NOT NULL,
    content_hash            text        NOT NULL CHECK (content_hash ~ '^[0-9a-f]{64}$'),
    synced_at               timestamptz NOT NULL DEFAULT now(),
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER models_set_updated_at
    BEFORE UPDATE ON models
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE model_versions (
    id                   uuid        PRIMARY KEY DEFAULT uuidv7(),
    model_id             uuid        NOT NULL REFERENCES models (id) ON DELETE RESTRICT,
    version              text        NOT NULL CHECK (version ~ '^[a-z0-9][a-z0-9._-]{0,63}$'),
    source_type          text        NOT NULL CHECK (source_type IN ('huggingface')),
    source_repository    text        NOT NULL,
    source_revision      text        NOT NULL CHECK (source_revision ~ '^[0-9a-f]{40}$'),
    files                jsonb       NOT NULL CHECK (jsonb_typeof(files) = 'array' AND jsonb_array_length(files) > 0),
    download_size_bytes  bigint      NOT NULL CHECK (download_size_bytes > 0),
    languages            jsonb       NOT NULL CHECK (jsonb_typeof(languages) = 'array' AND jsonb_array_length(languages) > 0),
    languages_source     jsonb,
    devices              jsonb       NOT NULL CHECK (jsonb_typeof(devices) = 'object'),
    runtime              text        NOT NULL,
    capabilities         text[]      NOT NULL DEFAULT '{}',
    parameter_count      bigint      CHECK (parameter_count IS NULL OR parameter_count > 0),
    trust_remote_code    boolean     NOT NULL DEFAULT false,
    catalog_status       text        NOT NULL DEFAULT 'active' CHECK (catalog_status IN ('active', 'removed')),
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT model_versions_model_version_unique UNIQUE (model_id, version)
);

CREATE TRIGGER model_versions_set_updated_at
    BEFORE UPDATE ON model_versions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Model Explorer dil filtresi (02.02): languages @> '[{"code":"tr"}]'
CREATE INDEX model_versions_languages_idx ON model_versions USING gin (languages jsonb_path_ops);
CREATE INDEX models_task_idx ON models (task) WHERE catalog_status = 'active';

-- +goose Down
DROP TABLE model_versions;
DROP TABLE models;
