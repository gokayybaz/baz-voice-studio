# backend — BAZ Voice Studio Go API

Go modüler monolit: REST API, SSE, job queue (Asynq), model registry ve indirme yöneticisi. Tüm kalıcı durumun tek sahibidir.

Mimari: [docs/architecture/backend.md](../docs/architecture/backend.md)

## Komutlar

Repo kökünden:

| Komut | Açıklama |
|-------|----------|
| `make api-dev` | API'yi başlatır — http://127.0.0.1:8410 |
| `make api-build` | `backend/bin/baz-server` binary'sini sürüm bilgisiyle derler |
| `make api-test` | `go test -race ./...` |
| `make api-check` | gofmt kontrolü + `go vet` + golangci-lint + testler |
| `make infra-up` / `infra-down` | PostgreSQL ve Redis'i başlatır / durdurur (veri korunur) |
| `make migrate` / `migrate-down` / `migrate-status` | Migration'ları uygular / sonuncuyu geri alır / listeler |
| `make db-generate` | `queries/*.sql` → `internal/database/dbgen` (sqlc, Docker ile) |
| `make db-check` | Üretilmiş kodun güncel olduğunu doğrular (`sqlc diff` + `vet`) |
| `make contracts-generate` | `contracts/*.yaml` → `internal/contracts/apigen` ve `internal/engine/enginegen` (oapi-codegen v2.9.0) |
| `make test-integration` | PostgreSQL ve Redis entegrasyon testleri. PostgreSQL'de geçici bir veritabanı oluşturulur ve sonunda silinir. Redis'te yalnızca 15 numaralı veritabanı kullanılır; boş değilse testler çalışmaz |

Binary komutları:

```bash
baz-server          # = baz-server api
baz-server api      # HTTP API (açılışta DB bağlantısı + migration)
baz-server migrate up|down|status
baz-server worker   # görev worker'ı, ayrı süreç
baz-server queue ping  # görev ekler, worker'ın olayını bekler, gecikmeyi yazar
baz-server version  # sürüm ve commit
```

## Yapılandırma

Ortam değişkenleri ile yapılır (bkz. kökteki [.env.example](../.env.example)). Başlangıçta `.env` veya `../.env` okunur (`BAZ_ENV_FILE` ile değiştirilebilir); **gerçek ortam değişkenleri her zaman `.env` değerlerinden önceliklidir.**

| Değişken | Varsayılan | Açıklama |
|----------|------------|----------|
| `BAZ_ENV` | `development` | `development`, `production`, `test` |
| `BAZ_LOG_LEVEL` | `INFO` | `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `BAZ_API_HOST` | `127.0.0.1` | Loopback dışı adres için `BAZ_API_ALLOW_REMOTE=true` gerekir |
| `BAZ_API_PORT` | `8410` | |
| `BAZ_WEB_ORIGIN` | `http://localhost:3410` | CORS izinli origin'ler (virgülle ayrılır) |
| `BAZ_API_SHUTDOWN_TIMEOUT` | `10s` | Kapanışta açık istekler için bekleme süresi |
| `BAZ_DATABASE_URL` | yerel compose adresi | PostgreSQL bağlantı adresi. Loglarda ve hatalarda parola maskelenir |
| `BAZ_DATABASE_MAX_CONNS` | `10` | Havuzdaki en fazla bağlantı (1–100) |
| `BAZ_DATABASE_CONNECT_TIMEOUT` | `15s` | Açılışta PostgreSQL'in hazır olması için beklenecek süre |
| `BAZ_DATABASE_AUTO_MIGRATE` | `true` | Açılışta bekleyen migration'ları uygular |
| `BAZ_REDIS_URL` | yerel compose adresi | Redis bağlantı adresi; parola maskelenir |
| `BAZ_REDIS_CONNECT_TIMEOUT` | `15s` | Açılışta Redis için beklenecek süre |
| `BAZ_EMBEDDED_WORKER` | `true` | Worker'ı API süreci içinde çalıştırır |
| `BAZ_WORKER_CONCURRENCY` | `4` | Aynı anda işlenecek en fazla görev (1–64) |
| `BAZ_ENGINE_URL` | `http://127.0.0.1:8420/v1` | AI engine adresi; loopback dışı için `BAZ_ENGINE_ALLOW_REMOTE=true` gerekir |
| `BAZ_DATA_DIR` | depo kökündeki `baz-data/` | Yerel veri dizini (modeller, ses profilleri, üretimler). Göreli yol çalışma dizinine göre çözümlenir |
| `BAZ_HF_ENDPOINT` | `https://huggingface.co` | Katalog kontrolü ve model indirme için Hugging Face adresi. Token gönderilmez |
| `BAZ_UV_PATH` | PATH'teki `uv`, yoksa `~/.local/bin/uv` | Model kurulumunda izole Python ortamını kuran uv (ADR-030) |
| `BAZ_ENGINE_TOKEN` | — | Engine ile paylaşılan anahtar (`make setup`). Yoksa engine kontrolü başarısız olur ve durum `degraded` döner |

Geçersiz yapılandırmada sunucu başlamaz ve tüm hataları tek seferde listeler.

## Yapı

```
cmd/server/            # Giriş noktası (api, migrate, version)
migrations/            # goose SQL migration'ları (binary'ye gömülü)
queries/               # sqlc sorguları
sqlc.yaml
oapi/                  # oapi-codegen yapılandırmaları (contracts/ → Go)
internal/
├── app/               # Router, middleware zinciri, HTTP sunucusu, graceful shutdown
├── config/            # Ortam değişkenleri + .env ayrıştırıcı + doğrulama
├── contracts/
│   ├── apigen/        # contracts/openapi.yaml'dan üretilen modeller — elle düzenlenmez
│   └── contracttest/  # Yanıtları sözleşmeye göre doğrulayan test yardımcısı
├── engine/            # AI engine istemcisi
│   └── enginegen/     # contracts/engine.openapi.yaml'dan üretilen istemci — elle düzenlenmez
├── database/          # pgxpool bağlantısı, goose migrator, entegrasyon testleri
│   └── dbgen/         # sqlc üretimi — elle düzenlenmez
├── redisx/            # Paylaşılan Redis istemcisi (+ redistest: izole test DB'si)
├── queue/             # Asynq istemcisi ve worker
├── events/            # Redis Pub/Sub olay veriyolu
├── logging/           # slog (development: text, production: JSON)
├── middleware/        # RequestID, AccessLog, Recoverer, SecurityHeaders, CORS
├── modules/system/    # GET /api/v1/system/health, system:ping görevi
├── pkg/
│   ├── apierror/      # Standart hata tipi ve kodları
│   ├── httpx/         # Standart yanıt zarfları
│   └── requestid/     # İstek kimliği
└── version/           # -ldflags ile gömülen sürüm bilgisi
```

## API

| Metot | Yol | Açıklama |
|-------|-----|----------|
| GET | `/api/v1/system/health` | Servis durumu, sürüm, uptime, bağımlılık kontrolleri |

Yanıt biçimi:

```json
{ "data": { "status": "ok", "service": "baz-api", "version": "0.1.0",
            "checks": [{ "name": "postgres", "status": "ok", "critical": true, "latency_ms": 0.77 }] },
  "meta": { "request_id": "..." } }
```

PostgreSQL erişilemezse `status: "down"` ve HTTP `503` döner. Redis, worker veya AI engine erişilemezse `status: "degraded"` ve HTTP `200` döner. Yanıtın kesin şeması: [contracts/openapi.yaml](../contracts/openapi.yaml). Kontrolün `error` alanı yalnızca genel bir neden içerir; sürücü ayrıntıları loga yazılır.

Hata biçimi:

```json
{ "error": { "code": "NOT_FOUND", "message": "İstenen kaynak bulunamadı.", "request_id": "..." } }
```

`status`: `ok` · `degraded` (kritik olmayan bir bağımlılık hatalı, HTTP 200) · `down` (kritik bağımlılık hatalı, HTTP 503). Bağımlılık kontrolleri (PostgreSQL, Redis, AI engine) sonraki spike'larda eklenecek.
