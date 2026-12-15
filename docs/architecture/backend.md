# Backend Mimarisi — Go Modüler Monolit

## 1. Teknoloji Seçimleri

| Konu | Seçim | Gerekçe |
|------|-------|---------|
| Dil | Go 1.26 (kurulu kararlı sürüm) | Tek binary, düşük kaynak tüketimi |
| Router | **Chi** | `net/http` uyumlu, middleware zinciri sade, ek soyutlama yok |
| DB sürücüsü | **pgx/v5** + pgxpool | En performanslı Postgres sürücüsü |
| Sorgular | **sqlc** | Tip güvenli, el yazımı SQL, ORM yok |
| Migration | **goose** (SQL dosyaları) | Basit, embed edilebilir, up/down |
| Kuyruk | **Asynq** (Redis) | Retry, zamanlama, iptal, unique task desteği |
| Olaylar | Redis Pub/Sub → SSE | Worker ve API ayrı süreçlerde çalışsa da olaylar UI'a ulaşır |
| Kimlik | Session cookie (HttpOnly, SameSite=Strict) + API key | Yerel tek kullanıcı için JWT'den daha güvenli ve basit |
| API dokümantasyonu | OpenAPI 3.1 (`contracts/openapi.yaml`), **oapi-codegen** ile tipler | Sözleşme önce (contract-first) |
| Sistem metrikleri | gopsutil + macOS'a özel ölçümler (`vm_stat`, `memory_pressure`) | Gerçek değerler |
| Log | `log/slog` | Standart kütüphane |

## 2. Süreç Modları

Tek binary, birden fazla mod:

```
baz-server api      # HTTP API + SSE (01.03'te uygulandı)
baz-server version  # Sürüm bilgisi (01.03'te uygulandı)
baz-server migrate up|down|status  # Migration'lar (01.05'te uygulandı)
baz-server worker                  # Asynq worker, ayrı süreç (01.06'da uygulandı)
baz-server queue ping              # Kuyruk + worker + olay veriyolu tanı komutu (01.06)
```

Geliştirmede `api` modu worker'ı aynı süreçte de başlatır (`BAZ_EMBEDDED_WORKER=true`, varsayılan). `false` ise worker `baz-server worker` ile ayrı çalıştırılır; ikisi de aynı Redis kuyruğunu kullanır.

### Kuyruk ve olaylar (01.06'da uygulandı)

- `internal/redisx`: API, worker ve olay veriyolu tek bir go-redis istemcisini paylaşır.
- `internal/queue`: Asynq istemcisi ve worker. Kuyruklar ağırlıklıdır: `critical` 6, `default` 3, `low` 1. Boş kuyruk kontrol aralığı 200 ms'dir (Asynq varsayılanı 1 sn). Ölçülen kuyruk gecikmesi 90–275 ms, medyan 192 ms (10 ölçüm, M4 Pro).
- `internal/events`: Redis Pub/Sub kanalı `baz:events`. Zarf: `{id (UUIDv7), type, source, time, data}`. Pub/Sub ateşle-unut çalışır: abone yokken yayımlanan olaylar kaybolur. Kalıcı durum PostgreSQL'dedir; olaylar yalnızca değişikliği bildirir.
- Görev tipleri `modül:eylem` (`system:ping`), olay tipleri `modül.nesne.durum` (`system.ping.completed`) biçimindedir.
- Bozuk görev verisi `asynq.SkipRetry` ile yeniden denenmeden düşürülür.

### Kaynak ölçümü ve SSE (01.10'da uygulandı, ADR-022)

- `internal/sysmon`: gopsutil v4 ile CPU, bellek, takas, disk; macOS'ta `kern.memorystatus_vm_pressure_level` ile bellek baskısı. 2 sn aralıkla tek örnekleyici; aboneler tamponlu kanal (1) alır, yavaş abone ölçüm kaçırır, örnekleyiciyi bekletmez.
- Disk, API'nin çalışma dizininin bulunduğu dosya sisteminden ölçülür.
- `internal/modules/system`: `/system/resources`, `/system/engine` (3 sn zaman aşımı) ve `/events` akışı.
- SSE biçimi: `retry: 3000`, ardından `id` / `event` / `data` (olay zarfı). 15 sn'de bir `: canlı` yorumu. Akış, istemci ayrılınca ya da sunucu kapanırken biter.

### HTTP katmanı (01.03'te uygulandı)

- Middleware sırası: `RequestID → AccessLog → Recoverer → SecurityHeaders → CORS`. Recoverer AccessLog'un içinde olduğu için panic'ler de 500 olarak loglanır.
- `X-Request-ID`: istemcinin gönderdiği değer yalnızca `[A-Za-z0-9._-]{1,64}` ise kullanılır, aksi halde 128-bit rastgele ID üretilir.
- Bilinmeyen route ve metotlar standart hata zarfıyla döner (`NOT_FOUND`, `METHOD_NOT_ALLOWED`).
- `http.Server`: `ReadHeaderTimeout` 5 sn, `IdleTimeout` 120 sn. `ReadTimeout`/`WriteTimeout` bilinçli olarak ayarlanmaz — büyük ses yüklemeleri ve uzun ömürlü SSE akışları route bazlı kontrol gerektirir.
- Graceful shutdown: SIGINT/SIGTERM sonrası açık istekler `BAZ_API_SHUTDOWN_TIMEOUT` kadar beklenir.
- Health: kontroller eşzamanlı ve her biri 2 sn zaman aşımıyla çalışır. Kritik kontrol hatası → `down` (503), kritik olmayan → `degraded` (200).

## 3. Modül Yapısı

Her modül aynı iç düzene sahiptir; ek katman yalnızca gerektiğinde eklenir:

```
internal/modules/models/
├── handler.go      # HTTP katmanı (decode → service → encode)
├── service.go      # İş kuralları
├── repository.go   # sqlc sorgularını saran ince katman (gerekirse)
├── tasks.go        # Asynq task tanımları ve handler'ları
├── types.go        # Domain tipleri
└── service_test.go
```

Modüller arası bağımlılık kuralları:

- Modüller birbirinin `handler`'ını değil **service arayüzünü** kullanır.
- Döngüsel bağımlılık yasaktır; ortak ihtiyaçlar `infrastructure/` veya `pkg/` altına çıkar.
- Veritabanı transaction'ı service katmanında açılır (`database.WithTx`).

| Modül | Sorumluluk |
|-------|------------|
| `auth` | Oturum, API anahtarları, ilk kullanıcı kurulumu |
| `users` | Kullanıcı profili |
| `settings` | Uygulama ve kullanıcı ayarları (key/value JSONB) |
| `projects` | Projeler, klasörler, etiketler, proje varlıkları |
| `voices` | Ses profilleri, referanslar, onay kayıtları, model bağlamaları |
| `models` | Katalog okuma: `GET /models`, `GET /models/{key}` (02.02, ADR-025). Hugging Face karşılaştırması: `POST /models/{key}/hub-check` (02.04, ADR-027; istemci `internal/hfhub`, karşılaştırma `internal/registry/hubcheck.go`). İndirme: `POST /models/{key}/versions/{version}/download`, `/downloads` (02.05, ADR-028; Range ile devam eden indirici `internal/download`, HTTP `modules/downloads`, yollar `internal/storage`). SHA-256 doğrulaması ve lisans onayı: `PUT/DELETE /models/{key}/license-acceptance`, `POST /downloads/{id}/verify` (02.06, ADR-029). Kurulum: `POST /models/{key}/versions/{version}/install`, `/installations` (02.07, ADR-030; uv ortamı ve duman testi `internal/install`, HTTP `modules/installations`, runtime tanımları `registry/runtimes`). Sırada: aktivasyon. Katalog senkronu ayrı pakette: `internal/registry` (ADR-024) |
| `generations` | TTS / VC / STT üretim job'ları ve sonuçları |
| `audio` | Yükleme, ses varlıkları, işleme job'ları, akış/indirme |
| `benchmarks` | Benchmark tanımları, koşular, metrikler |
| `jobs` | Ortak job görünümü, iptal, SSE olay yayını |
| `system` | Health, kaynaklar, worker durumu |

## 4. Standart API Yanıt Formatı

Başarılı:

```json
{ "data": { ... }, "meta": { "request_id": "..." } }
```

Liste:

```json
{ "data": [ ... ], "meta": { "request_id": "...", "page": { "next_cursor": "...", "limit": 50 } } }
```

Hata:

```json
{
  "error": {
    "code": "MODEL_INSUFFICIENT_MEMORY",
    "message": "Bu modeli yüklemek için yeterli bellek yok. Başka bir modeli devre dışı bırakmayı deneyin.",
    "details": { "required_mb": 9200, "available_mb": 6100 },
    "request_id": "..."
  }
}
```

Hata kodları (ilk set): `VALIDATION_FAILED`, `NOT_FOUND`, `CONFLICT`, `UNAUTHORIZED`, `MODEL_NOT_FOUND`, `MODEL_INSUFFICIENT_MEMORY`, `MODEL_UNSUPPORTED_DEVICE`, `MODEL_LOAD_FAILED`, `AUDIO_INVALID_REFERENCE`, `AUDIO_INVALID_FORMAT`, `TRANSCRIPT_MISSING`, `DOWNLOAD_INTERRUPTED`, `CHECKSUM_MISMATCH`, `WORKER_UNAVAILABLE`, `LANGUAGE_UNSUPPORTED`, `GENERATION_TIMEOUT`, `INTERNAL`.

## 5. Job Modeli

Tüm uzun işlemler (indirme, kurulum, aktivasyon, üretim, işleme, benchmark) aynı durum makinesini kullanır:

```
queued → running → (succeeded | failed | cancelled)
          ↘ cancelling ↗
```

- Job satırı DB'de, task Redis'te. Redis kaybolsa bile `queued` job'lar açılışta yeniden kuyruğa alınır (reconciliation).
- İlerleme `progress` (0–1) + `stage` metni olarak saklanır ve SSE ile yayınlanır.
- Asynq `Unique` seçeneği ile aynı model için çift indirme engellenir.
