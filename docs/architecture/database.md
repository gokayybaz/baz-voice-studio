# Veritabanı Tasarımı — PostgreSQL

## Kurallar

- Tüm birincil anahtarlar `uuid DEFAULT uuidv7()` — PostgreSQL 18'in yerleşik, zamana göre sıralanabilir UUIDv7 üreticisi (ADR-016).
- Her tabloda `created_at timestamptz not null default now()` ve `updated_at timestamptz not null default now()` (trigger ile güncellenir).
- Değişken metadata için `jsonb` (ör. model capability'leri, üretim ayarları).
- Ses dosyaları DB'de **tutulmaz**; `storage_path` (baz-data köküne göre göreli yol) + metadata tutulur.
- Silme: kullanıcı verisinde `deleted_at` ile yumuşak silme + arka planda dosya temizliği; ilişkiler `ON DELETE` kuralları ile açıkça tanımlanır.
- Migration: goose, `backend/migrations/NNNNN_ad.sql`. Dosyalar binary'ye gömülür; her migration'ın `Down` bölümü zorunludur ve testte up → down → up döngüsü doğrulanır.
- Sorgular: `backend/queries/*.sql` → sqlc → `internal/database/dbgen` (elle düzenlenmez; `make db-generate`).
- `CHECK` kısıtları geçersiz veriyi veritabanı düzeyinde de reddeder (seviye, kod biçimi, `jsonb` nesne tipi gibi).
- Python AI engine veritabanına bağlanmaz (ADR-006).

## ER Diyagramı

```mermaid
erDiagram
    users ||--o{ settings : has
    users ||--o{ api_keys : owns
    users ||--o{ projects : owns
    users ||--o{ voice_profiles : owns

    projects ||--o{ project_assets : contains
    projects }o--o| voice_profiles : "default voice"
    projects }o--o| models : "default model"
    project_folders ||--o{ projects : groups

    voice_profiles ||--o{ voice_references : has
    voice_profiles ||--o{ voice_consents : "consent records"
    voice_profiles ||--o{ voice_model_bindings : "per-model conditioning"
    voice_references }o--|| audio_assets : "file"
    voice_model_bindings }o--|| model_versions : for

    models ||--o{ model_versions : has
    models ||--o{ model_license_acceptances : "license accepted"
    model_versions ||--o{ model_downloads : "download attempts"
    model_versions ||--o| model_installations : installed_as
    model_installations ||--o{ model_activations : "activation history"

    generation_jobs }o--|| model_versions : uses
    generation_jobs }o--o| voice_profiles : uses
    generation_jobs }o--o| projects : in
    generation_jobs ||--o{ generation_results : produces
    generation_results }o--|| audio_assets : file

    audio_assets ||--o{ audio_processing_jobs : input
    audio_processing_jobs }o--o| audio_assets : output

    benchmarks ||--o{ benchmark_runs : has
    benchmark_runs }o--|| model_versions : tests
    benchmark_runs ||--o{ benchmark_metrics : records
    benchmark_runs }o--o| audio_assets : output

    system_events }o--o| users : actor
```

## Uygulanan şema

| Migration | Spike | İçerik |
|-----------|-------|--------|
| `00001_foundation.sql` | 01.05 | `set_updated_at()` tetikleyici fonksiyonu, `users`, `settings`, `system_events` |
| `00002_model_registry.sql` | 02.01 | `models`, `model_versions`: YAML kataloğun veritabanı kopyası; katalogdan çıkan kayıt `catalog_status = 'removed'` olur (ADR-024) |
| `00003_model_hub_checks.sql` | 02.04 | `model_version_hub_checks`: sürüm başına son Hugging Face kontrolü (durum, farklar, erişim, sayılar), son deneme ve hatası; `checked_revision` + `checked_files` ile eski sonuç tespiti (ADR-027) |
| `00004_model_downloads.sql` | 02.05 | `model_downloads` (+ `model_downloads_view`): indirme durumu, deneme sayacı, oluşturulduğu andaki revizyon ve dosya listesi, bayt ilerlemesi, hız; sürüm başına tek canlı ya da tamamlanmış indirme (kısmi tekil indeks, ADR-028) |
| `00005_download_verification_and_licenses.sql` | 02.06 | `model_downloads`: `verifying` durumu, `bytes_verified`, `verified_at`; `model_license_acceptances`: model başına güncel lisansın kabulü (ADR-029). Görünüm yeni sütunlar için yeniden kurulur |
| `00006_model_installations.sql` | 02.07 | `model_installations` (+ `model_installations_view`): sürüm başına tek kurulum; durum, adım, deneme, runtime, kaynak indirme (kurulana kadar), revizyon ve dosyalar, ortam ve model dizini, Python sürümü, paketler, duman testi (ADR-030) |

- `settings.user_id` boşsa ayar uygulama genelidir. `UNIQUE NULLS NOT DISTINCT (user_id, key)` sayesinde aynı anahtar için birden fazla genel kayıt oluşamaz.
- `system_events` değiştirilemez bir olay kaydıdır, `updated_at` alanı yoktur. API açılış ve kapanışını (`api.started`, `api.stopped`) buraya yazar.
- `users.password_hash` üretilen Go modelinde `json:"-"` etiketi taşır; hiçbir koşulda JSON'a serileştirilmez.

## Yerel ortam

| | |
|---|---|
| İmaj | `postgres:18.7-alpine` (Docker Compose, yalnızca `127.0.0.1:5442`) |
| Veri | `baz_pg_data` volume'u (`make infra-down` veriyi silmez) |
| Bağlantı | `pgxpool` (varsayılan 10 bağlantı), `application_name=baz-api`, `timezone=UTC` |
| Açılış | Bağlantı 15 sn boyunca artan aralıklarla yeniden denenir; ardından bekleyen migration'lar uygulanır (`BAZ_DATABASE_AUTO_MIGRATE`). Eşzamanlı migration'ı PostgreSQL advisory lock engeller |
| Sağlık | `postgres` kritik kontrolü: erişilemezse `GET /api/v1/system/health` → `503 down`. Sürücü hata ayrıntıları yalnızca loga yazılır |

## Tablolar (hedef model, özet)

| Tablo | Önemli alanlar |
|-------|----------------|
| `users` | `id, display_name, email?, password_hash, locale (tr), created_at` |
| `api_keys` | `id, user_id, name, prefix, hash, scopes text[], last_used_at, revoked_at` |
| `settings` | `id, user_id?, key, value jsonb` — `unique(user_id, key)` |
| `project_folders` | `id, user_id, parent_id?, name` |
| `projects` | `id, user_id, folder_id?, name, description, kind, language, default_voice_id?, default_model_id?, generation_settings jsonb, tags text[], deleted_at` |
| `project_assets` | `id, project_id, kind (text_document/audio), title, content text?, audio_asset_id?, position` |
| `voice_profiles` | `id, user_id, name, description, language, accent, gender_presentation?, tags text[], avatar_path?, status (draft/ready/archived), metadata jsonb, deleted_at` |
| `voice_consents` | `id, voice_profile_id, consent_type (self/third_party), statement_version, confirmed_at, ip/agent metadata` |
| `voice_references` | `id, voice_profile_id, audio_asset_id, transcript, transcript_source (manual/asr), analysis jsonb (duration, sr, loudness, clipping...), is_primary` |
| `voice_model_bindings` | `id, voice_profile_id, model_version_id, status, conditioning_path?, compatibility jsonb, error?` — `unique(voice_profile_id, model_version_id)` |
| `models` ✅ 02.01 | `id, model_key unique, name, provider, task, description jsonb {tr, en}, homepage?, license_id, license_name, license_url, license_commercial_use (allowed/not_allowed/unknown), license_source jsonb, source (registry/manual), catalog_status (active/removed), catalog_file, content_hash, synced_at` |
| `model_versions` ✅ 02.01 | `id, model_id, version, source_type, source_repository, source_revision (commit), files jsonb [{path, size_bytes, sha256?}], download_size_bytes, languages jsonb [{code, support}] (GIN), languages_source jsonb, devices jsonb {mps, mlx, cuda, cpu}, runtime, capabilities text[], parameter_count?, trust_remote_code, catalog_status` — `unique(model_id, version)` |
| `model_downloads` ✅ 02.05–02.06 | `id, model_version_id, status (pending/downloading/verifying/paused/completed/failed/cancelled), attempt, source_repository, source_revision, files jsonb, storage_dir, bytes_total, bytes_done, bytes_verified, speed_bps?, current_file?, error?, started_at?, finished_at?, verified_at?` — sürüm başına tek iptal edilmemiş indirme; `verified_at` yalnızca tamamlanmışta (02.05'ten kalanlarda boş) |
| `model_license_acceptances` ✅ 02.06 | `id, model_id, license_id, license_name, license_url, accepted_at` — `unique(model_id, license_id)`; katalogdaki lisans kimliği değişirse eski kabul geçmez. Kullanıcı kimliği Phase 07'de (TD-001) |
| `model_installations` ✅ 02.07 | `id, model_version_id unique, status (pending/installing/installed/failed/removing), attempt, phase (environment/smoke/finalize)?, runtime, download_id?, source_revision, files jsonb, model_dir, env_dir, python_version?, packages jsonb, smoke_test jsonb?, error?, measured_memory_mb? (02.09), started_at?, installed_at?` — `installed_at` yalnızca kurulda; kaynak indirme kurulana kadar zorunlu, kurulumu tamamlayan ifade indirme kaydını siler |
| `model_activations` | `id, installation_id, state (loading/ready/running/stopped/failed), device, load_time_ms?, memory_mb?, started_at, stopped_at, error?` |
| `generation_jobs` | `id, user_id, project_id?, kind (tts/vc/stt/preview), status, model_version_id, voice_profile_id?, input jsonb (metin/ayarlar), progress, stage, error jsonb?, queued_at, started_at, finished_at` |
| `generation_results` | `id, job_id, audio_asset_id?, transcript jsonb?, metrics jsonb (rtf, first_audio_ms, total_ms, peak_mem_mb)` |
| `audio_assets` | `id, user_id, origin (upload/generated/processed/recording), storage_path, original_name, mime, format, duration_ms, sample_rate, channels, bit_depth?, size_bytes, sha256, waveform_path?, analysis jsonb, deleted_at` |
| `audio_processing_jobs` | `id, input_asset_id, output_asset_id?, operations jsonb, status, progress, error?` |
| `benchmarks` | `id, user_id, name, test_set jsonb, reference_asset_id, repetitions (>=3), status` |
| `benchmark_runs` | `id, benchmark_id, model_version_id, sentence_index, repetition, status, output_asset_id?` |
| `benchmark_metrics` | `id, run_id, metric (load_time_ms/first_audio_ms/total_ms/rtf/peak_ram_mb/cpu_pct/gpu_pct/speaker_similarity/wer/cer/mos), value double, kind (automatic/human), metadata jsonb` |
| `system_events` | `id, level, source, code, message, payload jsonb, actor_user_id?` |

> Not: Prompt'taki `jobs` ihtiyacı için ayrı genel bir tablo yerine görev tiplerine özgü tablolar (`generation_jobs`, `audio_processing_jobs`, `model_downloads`, ...) kullanılır; Job Queue ekranı bunları bir SQL view (`v_jobs`) üzerinden birleşik gösterir.
