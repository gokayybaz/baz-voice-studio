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

Binary komutları:

```bash
baz-server          # = baz-server api
baz-server api      # HTTP API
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

Geçersiz yapılandırmada sunucu başlamaz ve tüm hataları tek seferde listeler.

## Yapı

```
cmd/server/            # Giriş noktası (api, version)
internal/
├── app/               # Router, middleware zinciri, HTTP sunucusu, graceful shutdown
├── config/            # Ortam değişkenleri + .env ayrıştırıcı + doğrulama
├── logging/           # slog (development: text, production: JSON)
├── middleware/        # RequestID, AccessLog, Recoverer, SecurityHeaders, CORS
├── modules/system/    # GET /api/v1/system/health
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
{ "data": { "status": "ok", "service": "baz-api", "version": "0.1.0", "checks": [] }, "meta": { "request_id": "..." } }
```

Hata biçimi:

```json
{ "error": { "code": "NOT_FOUND", "message": "İstenen kaynak bulunamadı.", "request_id": "..." } }
```

`status`: `ok` · `degraded` (kritik olmayan bir bağımlılık hatalı, HTTP 200) · `down` (kritik bağımlılık hatalı, HTTP 503). Bağımlılık kontrolleri (PostgreSQL, Redis, AI engine) sonraki spike'larda eklenecek.
