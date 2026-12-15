-- +goose Up
-- BAZ Voice Studio — indirme bütünlük doğrulaması ve lisans onayı (Spike 02.06, ADR-029).
-- İndirme artık "verifying" adımından geçer: SHA-256'sı katalogda olan her dosya
-- okunup özeti karşılaştırılır. "completed" doğrulanmış demektir (verified_at);
-- 02.05'te tamamlanmış eski kayıtlarda verified_at boştur ve yeniden doğrulanabilir.

ALTER TABLE model_downloads DROP CONSTRAINT model_downloads_status_check;
ALTER TABLE model_downloads ADD CONSTRAINT model_downloads_status_check
    CHECK (status IN ('pending', 'downloading', 'verifying', 'paused', 'completed', 'failed', 'cancelled'));

-- Doğrulama sırasında okunan bayt (yalnızca SHA-256'sı bilinen dosyalar).
ALTER TABLE model_downloads ADD COLUMN bytes_verified bigint NOT NULL DEFAULT 0
    CHECK (bytes_verified >= 0 AND bytes_verified <= bytes_total);
ALTER TABLE model_downloads ADD COLUMN verified_at timestamptz;
ALTER TABLE model_downloads ADD CONSTRAINT model_downloads_verified
    CHECK (verified_at IS NULL OR status = 'completed');

-- Görünüm d.* ile oluşturulduğu için yeni sütunları görmesi yeniden kurulmasını gerektirir.
DROP VIEW model_downloads_view;
CREATE VIEW model_downloads_view AS
SELECT d.*, m.model_key, m.name AS model_name, v.version, v.model_id
FROM model_downloads d
JOIN model_versions v ON v.id = d.model_version_id
JOIN models m ON m.id = v.model_id;

-- Bir modelin lisansının kabulü. Katalogdaki lisans kimliği değişirse eski kabul
-- geçmez (yeni lisans yeniden kabul edilir). Kabul edildiği andaki ad ve adres saklanır.
-- Tek yerel kullanıcı (TD-001); kullanıcı kimliği Phase 07'de eklenir.
CREATE TABLE model_license_acceptances (
    id           uuid        PRIMARY KEY DEFAULT uuidv7(),
    model_id     uuid        NOT NULL REFERENCES models (id) ON DELETE CASCADE,
    license_id   text        NOT NULL CHECK (length(license_id) BETWEEN 1 AND 100),
    license_name text        NOT NULL,
    license_url  text        NOT NULL,
    accepted_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (model_id, license_id)
);

-- +goose Down
DROP TABLE model_license_acceptances;
DROP VIEW model_downloads_view;
-- Doğrulama adımındaki indirmeler 02.05 düzeninde "iniyor"a döner (worker yeniden doğrulamaz).
UPDATE model_downloads SET status = 'downloading' WHERE status = 'verifying';
ALTER TABLE model_downloads DROP CONSTRAINT model_downloads_verified;
ALTER TABLE model_downloads DROP COLUMN verified_at;
ALTER TABLE model_downloads DROP COLUMN bytes_verified;
ALTER TABLE model_downloads DROP CONSTRAINT model_downloads_status_check;
ALTER TABLE model_downloads ADD CONSTRAINT model_downloads_status_check
    CHECK (status IN ('pending', 'downloading', 'paused', 'completed', 'failed', 'cancelled'));
CREATE VIEW model_downloads_view AS
SELECT d.*, m.model_key, m.name AS model_name, v.version, v.model_id
FROM model_downloads d
JOIN model_versions v ON v.id = d.model_version_id
JOIN models m ON m.id = v.model_id;
