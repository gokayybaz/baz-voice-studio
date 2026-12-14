-- +goose Up
-- BAZ Voice Studio — Hugging Face Hub kontrolleri (Spike 02.04, ADR-027).
-- Hub verisi katalogu doğrulamak ve zenginleştirmek içindir; katalogun yerine
-- geçmez (ADR-008). Her sürüm için son kontrolün sonucu tutulur. Kontrol, o
-- anki katalog revizyonu ve dosya listesiyle yapılır; katalog değişirse sonuç
-- "eski" sayılır (checked_revision / checked_files karşılaştırması).

CREATE TABLE model_version_hub_checks (
    model_version_id  uuid        PRIMARY KEY REFERENCES model_versions (id) ON DELETE CASCADE,
    -- Son tamamlanan kontrol (Hub yanıt verdi). Hiç tamamlanmadıysa status NULL.
    status            text        CHECK (status IN ('verified', 'mismatch', 'revision_not_found', 'repository_unavailable')),
    checked_at        timestamptz,
    checked_revision  text        CHECK (checked_revision ~ '^[0-9a-f]{40}$'),
    checked_files     jsonb,
    issues            jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(issues) = 'array'),
    gated             text        CHECK (gated IN ('none', 'auto', 'manual')),
    downloads         bigint      CHECK (downloads IS NULL OR downloads >= 0),
    likes             bigint      CHECK (likes IS NULL OR likes >= 0),
    last_modified     timestamptz,
    pipeline_tag      text,
    library_name      text,
    hub_license       text,
    -- Son deneme: ağ hatası gibi tamamlanamayan denemeler son sonucu silmez.
    last_attempt_at   timestamptz NOT NULL DEFAULT now(),
    last_error        text,
    CONSTRAINT model_version_hub_checks_completed CHECK (
        (status IS NULL) = (checked_at IS NULL)
        AND (status IS NULL) = (checked_revision IS NULL)
        AND (status IS NULL) = (checked_files IS NULL)
    )
);

-- +goose Down
DROP TABLE model_version_hub_checks;
