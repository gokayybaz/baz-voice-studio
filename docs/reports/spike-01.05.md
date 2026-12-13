# Spike 01.05 — PostgreSQL Integration

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- Güncel sürümler: PostgreSQL **18.7**, pgx v5.13.0, goose v3.30.2, sqlc 1.31.1, google/uuid v1.6.0. Hepsi doğrudan kaynağından ya da imajından doğrulandı.
- PostgreSQL 18 imajı veriyi `/var/lib/postgresql/18/docker` altında tutuyor. Volume bu nedenle `/var/lib/postgresql`'e bağlandı; eski `/var/lib/postgresql/data` yolu PG 18'de çalışmaz.
- PostgreSQL 18 yerleşik bir `uuidv7()` fonksiyonu sunuyor. Bu, tasarımdaki sıralanabilir ID ihtiyacını ek kod yazmadan karşılıyor (ADR-016).
- sqlc ve goose CLI'ları makinede kurulu değil. goose, Go kütüphanesi olarak binary'ye gömüldü; sqlc ise sabitlenmiş Docker imajıyla çalışıyor. Bu sayede geliştiricinin ek bir araç kurması gerekmiyor.

## Yapılanlar

- **`docker-compose.yml`:** `postgres:18.7-alpine`; yalnızca `127.0.0.1:5442`; healthcheck, 1 GB bellek sınırı, UTF-8 ve UTC ayarları. `make infra-up`, servis sağlıklı olana kadar bekliyor.
- **İlk migration (`00001_foundation.sql`):**
  - `set_updated_at()` tetikleyicisi
  - `users`, `settings` ve değiştirilemez `system_events` tabloları
  - UUIDv7 birincil anahtarlar
  - `CHECK` kısıtları: seviye, kod biçimi, `jsonb` nesne tipi, e-posta biçimi
  - Yabancı anahtar kuralları ve sorgu indeksleri
  - Eksiksiz `Down` bölümü
- **`internal/database`:**
  - `pgxpool` havuzu; `application_name` ve UTC ayarlı.
  - Açılışta, artan aralıklarla yeniden deneme. Hata mesajında `make infra-up` önerisi yer alıyor.
  - Bağlantı adresindeki parola tüm log ve hatalarda maskeleniyor.
  - goose `Provider` ile gömülü migration'lar. PostgreSQL advisory lock, iki sürecin aynı anda migration çalıştırmasını engelliyor.
- **sqlc:** `InsertSystemEvent` ve `ListRecentSystemEvents` sorguları.
  - `uuid` → `uuid.UUID`, `jsonb` → `json.RawMessage`.
  - `users.password_hash` alanı `json:"-"` etiketli; JSON'a hiçbir koşulda serileştirilmiyor.
- **`baz-server migrate up|down|status`:** API açılışında bekleyen migration'lar otomatik uygulanıyor (`BAZ_DATABASE_AUTO_MIGRATE`).
- **Sağlık kontrolü:** Kritik `postgres` kontrolü eklendi. DB erişilemezse `503 down` dönüyor.
- **Olay kaydı:** API açılış ve kapanışında `system_events` tablosuna `api.started` / `api.stopped` yazılıyor. Kayıt başarısız olursa API çalışmayı sürdürüyor; sorun yalnızca loglanıyor.
- **Makefile:** `infra-up/down/logs/ps`, `migrate`, `migrate-down`, `migrate-status`, `db-generate`, `db-check`, `test-integration`, `test-all`.

### Spike içinde bulunan güvenlik sorunu

Sağlık kontrolü, kontrol hatalarının ham metnini JSON yanıtına koyuyordu. pgx hataları kullanıcı adını, veritabanı adını ve adresleri içeriyor. Bu endpoint Phase 07'ye kadar kimlik doğrulamasız (TD-001), dolayısıyla bu bilgiler herkese açıktı. Yanıt artık yalnızca genel bir neden içeriyor (`kontrol başarısız` / `zaman aşımı`); ayrıntılar loga yazılıyor. Bir test bunu güvence altına alıyor.

## Değiştirilen Dosyalar

- Kök: `docker-compose.yml`, `Makefile`, `.env.example`, `README.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`, `scripts/test-repo.sh`
- `backend/`:
  - `sqlc.yaml`, `migrations/**`, `queries/**`
  - `internal/database/**`
  - `cmd/server/main.go`, `internal/app/**`, `internal/config/**`, `internal/modules/system/health.go`
  - `go.mod`, `go.sum`, `README.md`
- `docs/`: `architecture/database.md`, `development/{decisions,spikes}.md`

## Test Sonuçları

| Kontrol | Sonuç |
|---------|-------|
| `go test -race ./...` | Başarılı |
| PostgreSQL entegrasyon (`make test-integration`) | 6/6. Kapsam: up → tekrar up (idempotent) → down (tablo ve fonksiyon kalmıyor) → up; UUIDv7 doğrulaması; sıralama ve limit; 4 kısıt ihlali; `updated_at` tetikleyicisi; genel ayar tekilliği; erişilemeyen DB'de zaman aşımı ve parola maskeleme |
| Test veritabanı temizliği | Koşu sonrası `baz_test_*` veritabanı kalmadı |
| `make db-check` (`sqlc diff` + `vet`) | Başarılı |
| golangci-lint | 0 sorun |
| Canlı: açılış | Bağlantı → migration 1 uygulandı (20 ms) → API `127.0.0.1:8410` |
| Canlı: health | DB açık: `200 ok`; DB durdurulunca `503 down`, `error: "kontrol başarısız"`; DB yeniden açılınca `200 ok` (API yeniden başlatılmadan) |
| Canlı: olaylar | `api.started`, `api.stopped` kaydedildi; SIGTERM ile çıkış kodu 0 |
| DB erişilemezken başlatma | Yeniden denemeler → Türkçe hata + `make infra-up` önerisi, parola maskeli, çıkış kodu 1 |
| Loglarda parola | Yok |

## Riskler

- `make test` Docker gerektirmediği için entegrasyon testleri orada atlanıyor; bunlar `make test-all` içinde çalışıyor. CI'da PostgreSQL servisiyle çalıştırılması Spike 01.12'de ele alınacak.
- `uuidv7()` PostgreSQL 18'e özgü; daha eski sürümlere geçiş gerekirse ID üretimi uygulamaya taşınmalı (ADR-016).
- Varsayılan parola (`change-me-local-only`) yalnızca yerel geliştirme içindir. Port yalnızca loopback'e açık.

## Sonraki Spike

01.06 — Redis Integration
