-- +goose Up
-- BAZ Voice Studio — temel şema: ortak tetikleyici, kullanıcılar, ayarlar, sistem olayları.
-- Kurallar: UUIDv7 birincil anahtar, timestamptz, created_at/updated_at standardı.

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TABLE users (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    display_name  text        NOT NULL CHECK (length(btrim(display_name)) BETWEEN 1 AND 100),
    email         text        UNIQUE CHECK (email IS NULL OR position('@' IN email) > 1),
    password_hash text,
    locale        text        NOT NULL DEFAULT 'tr' CHECK (locale IN ('tr', 'en')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- user_id NULL → uygulama geneli ayar; dolu → kullanıcıya özel ayar.
CREATE TABLE settings (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid        REFERENCES users (id) ON DELETE CASCADE,
    key        text        NOT NULL CHECK (key ~ '^[a-z][a-z0-9_.]{0,99}$'),
    value      jsonb       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT settings_user_key_unique UNIQUE NULLS NOT DISTINCT (user_id, key)
);

CREATE TRIGGER settings_set_updated_at
    BEFORE UPDATE ON settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Değiştirilemez olay kaydı: updated_at yoktur.
CREATE TABLE system_events (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    level         text        NOT NULL CHECK (level IN ('DEBUG', 'INFO', 'WARN', 'ERROR')),
    source        text        NOT NULL CHECK (length(source) BETWEEN 1 AND 100),
    code          text        NOT NULL CHECK (code ~ '^[a-z][a-z0-9_.]{0,99}$'),
    message       text        NOT NULL,
    payload       jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object'),
    actor_user_id uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX system_events_created_at_idx ON system_events (created_at DESC);
CREATE INDEX system_events_code_idx ON system_events (code, created_at DESC);

-- +goose Down
DROP TABLE system_events;
DROP TABLE settings;
DROP TABLE users;
DROP FUNCTION set_updated_at();
