# Altyapı, Monorepo ve Depolama

## 1. Monorepo Klasör Yapısı

```
baz-voice-studio/
├── frontend/                 # Next.js (App Router) — yalnızca UI
│   ├── src/
│   │   ├── app/              # Route'lar (App Router)
│   │   ├── features/         # Feature-based modüller (models, voices, tts, ...)
│   │   ├── components/       # Paylaşılan UI (ui/ = shadcn, layout/, audio/)
│   │   ├── lib/              # api client, query client, utils
│   │   ├── stores/           # Zustand store'ları
│   │   ├── i18n/             # next-intl mesajları (tr varsayılan, en)
│   │   └── styles/           # Design token'ları
│   └── tests/                # Vitest + Playwright
├── backend/                  # Go modüler monolit
│   ├── cmd/server/           # Giriş noktası (api + worker modları)
│   ├── internal/
│   │   ├── app/              # Bağımlılık kurulumu, router
│   │   ├── config/
│   │   ├── database/         # pgx pool, sqlc üretilmiş kod
│   │   ├── modules/          # auth, users, projects, voices, models, generations,
│   │   │                     # audio, benchmarks, jobs, system, settings
│   │   ├── infrastructure/   # storage, queue, events, python (engine client)
│   │   ├── middleware/
│   │   └── pkg/              # apierror, response, validation...
│   ├── migrations/           # goose SQL migration'ları
│   ├── queries/              # sqlc SQL sorguları
│   └── tests/
├── ai-engine/                # Python AI execution engine
│   ├── app/
│   │   ├── main.py
│   │   ├── api/              # FastAPI router'ları
│   │   ├── engine/           # registry, model/runtime/device/resource manager
│   │   ├── adapters/         # base + model adapter'ları
│   │   ├── runtime_host/     # İzole venv içinde çalışan runtime süreç kodu
│   │   ├── audio/            # analiz, dönüştürme (FFmpeg/librosa)
│   │   ├── voice/
│   │   ├── benchmark/
│   │   └── workers/
│   ├── environments/         # Model başına bağımlılık tanımları (pyproject parçaları)
│   ├── requirements/
│   └── tests/
├── contracts/                # Paylaşılan sözleşmeler (tek doğruluk kaynağı)
│   ├── openapi.yaml          # Public API (frontend ↔ backend)
│   └── engine.openapi.yaml   # Dahili API (backend ↔ ai-engine)
├── registry/                 # Küratörlü model kataloğu (YAML metadata)
│   └── catalog/
├── infra/
│   └── docker/               # Dockerfile'lar, compose ek dosyaları
├── scripts/                  # doctor, dev, setup betikleri
├── docs/                     # Mimari, geliştirme, API, test, raporlar
├── docker-compose.yml
├── Makefile
├── package.json / pnpm-workspace.yaml
├── .env.example
├── PROJECT_STATUS.md · CHANGELOG.md · CONTRIBUTING.md · README.md
```

**Neden `contracts/` kökte?** OpenAPI şeması hem Go (oapi-codegen ile tipler) hem TypeScript (openapi-typescript) tarafından tüketilir. Tek dosyadan iki tarafa kod üretmek, sözleşme kaymasını (drift) derleme zamanında yakalar.

**Neden `registry/` ayrı?** Model metadata'sı koddan bağımsız, gözden geçirilebilir YAML dosyalarıdır. Backend açılışta bunları `models` / `model_versions` tablolarına senkronize eder; model ağırlıkları ise tamamen ayrı yönetilir (`baz-data/models/`).

## 2. Yerel Depolama (`baz-data/`)

Konum `BAZ_DATA_DIR` ile değiştirilebilir. Geliştirmede varsayılan `./baz-data` (git'e girmez); paketlenmiş kullanımda `~/Library/Application Support/BAZ Voice Studio`.

```
baz-data/
├── models/
│   ├── installed/<installation_id>/      # Kurulu model dosyaları + manifest.json (02.07)
│   ├── cache/                            # HF cache (HF_HOME buraya yönlenir)
│   ├── downloads/<download_id>/          # İndirilen dosyalar; inmekte olan <dosya>.part (02.05)
│   └── environments/<installation_id>/   # Kurulum başına uv sanal ortamı (02.07, ADR-030)
├── voices/
│   ├── references/<voice_id>/            # Orijinal referans kayıtlar
│   ├── processed/<voice_id>/             # Normalize edilmiş referanslar
│   └── embeddings/<voice_id>/<model_id>/ # Model-özel conditioning verisi
├── projects/<project_id>/
├── audio/
│   ├── generated/  uploads/  processed/  exports/
├── benchmarks/<benchmark_id>/
├── logs/                             # install-<id>.log: uv ve duman testi çıktısı (02.07)
└── temp/
```

Kurallar:

- Kullanıcı verisi (`voices/`, `audio/`, `projects/`) ile model verisi (`models/`) ayrıdır; model silmek kullanıcı verisine dokunmaz.
- Veritabanında yalnızca **göreli yol** ve metadata tutulur; ses dosyaları PostgreSQL'e konmaz.
- Tüm yol birleştirmeleri `storage` modülünden geçer; `filepath.Clean` + kök dizin kontrolü ile path traversal engellenir.
- Büyük yazmalar önce `temp/` altına yapılır, sonra atomik `rename` ile yerine taşınır.
- İşlem öncesi disk alanı kontrolü (model indirme: `download_size * 1.1` + kurulum payı).

## 3. Docker Compose

| Servis | İmaj | Port (yalnızca 127.0.0.1) | Not |
|--------|------|---------------------------|-----|
| `postgres` | `postgres:18.7-alpine` | 5442 → 5432 | Named volume `baz_pg_data` (ADR-016) |
| `redis` | `redis:8.4.10-alpine` | 6389 → 6379 | AOF (everysec), `noeviction`, 256 MB, parola zorunlu (ADR-017) |
| `backend` (profil: `full`) | `infra/docker/backend.Dockerfile` | 8410 | Opsiyonel |
| `frontend` (profil: `full`) | `infra/docker/frontend.Dockerfile` | 3410 | Opsiyonel |

AI engine macOS'ta Docker'a konmaz (bkz. ADR-003).

## 4. Güvenlik Varsayılanları

| Konu | Uygulama |
|------|----------|
| Ağ | Tüm servisler `127.0.0.1`'e bağlanır; `0.0.0.0` yalnızca açık ayarla |
| CORS | Yalnızca `BAZ_WEB_ORIGIN` (varsayılan `http://localhost:3410`) |
| Kimlik doğrulama | Yerel tek kullanıcı; ilk açılışta oluşturulan kullanıcı + HttpOnly session cookie. Yerel API entegrasyonları için kapsamlı (scoped) API anahtarları |
| Backend ↔ Engine | Paylaşılan rastgele token (`BAZ_ENGINE_TOKEN`), engine yalnızca localhost |
| Dosya yükleme | Uzantı + magic-byte doğrulaması, boyut limiti, rastgele dosya adı, ffprobe ile içerik doğrulama |
| Komut çalıştırma | FFmpeg vb. her zaman argüman dizisiyle çağrılır; shell yok |
| Model indirme | Yalnızca katalogdaki sabit revizyon, `BAZ_HF_ENDPOINT` üzerinden (ADR-028); SHA-256 doğrulaması ve indirmeden önce model başına lisans onayı (ADR-029) |
| Uzak kod | `trust_remote_code=False` varsayılan; açmak için model başına açık kullanıcı onayı + uyarı |
| Ses verisi | Kullanıcı izni olmadan dışarı gönderilmez; opsiyonel şifreli depolama (Phase 07) |

## 5. Gözlemlenebilirlik

- Go: `log/slog` JSON log, seviye `BAZ_LOG_LEVEL` (DEBUG/INFO/WARN/ERROR).
- Python: `structlog` JSON log, aynı seviye adları.
- Her istekte `X-Request-ID`; job'larda `job_id` tüm katmanlarda log alanı olarak taşınır.
- Loglar `baz-data/logs/` altına döner (rotate) — kullanıcıya traceback gösterilmez, standart hata kodu + Türkçe mesaj gösterilir.
