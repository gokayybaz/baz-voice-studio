# Spike 01.06 — Redis Integration

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- Güncel sürümler: Redis **8.4.10**, Asynq v0.26.0, go-redis v9.24.1. Asynq'in gerektirdiği en düşük go-redis sürümü 9.14.1.
- **Lisans:** Redis 8 ve sonrası RSALv2, SSPLv1 veya AGPLv3 seçeneklerinden biriyle kullanılabiliyor (kaynak: redis.io/legal/licenses). Redis'i değiştirmeden ve yalnızca yerel olarak kullandığımız için AGPLv3 seçeneği uygun.
- Asynq, dışarıdan verilen Redis istemcisini kapatmıyor. Bu sayede API, worker ve olay veriyolu tek bir bağlantı havuzunu paylaşabiliyor.
- Asynq'in **dayanıklılık şartı:** Redis'in kuyruk anahtarlarını asla silmemesi gerekiyor (`noeviction`).

## Yapılanlar

- **Redis servisi:** Docker Compose'a eklendi.
  - Parola zorunlu.
  - AOF (`everysec`), `noeviction`, 256 MB sınır.
  - Yalnızca `127.0.0.1:6389` adresine açık.
  - `make infra-up` artık PostgreSQL ile birlikte Redis'i de başlatıp bekliyor.
- **`internal/redisx`:** Açılışta artan aralıklarla yeniden deneme; parola tüm log ve hatalarda maskeleniyor.
- **`internal/queue`:**
  - Asynq istemcisi ve worker; ağırlıklı kuyruklar (`critical` / `default` / `low`).
  - Asynq'in logları slog'a yönlendiriliyor, görev hataları yapılandırılmış biçimde loglanıyor.
- **`internal/events`:** Redis Pub/Sub olay veriyolu.
  - Abonelik, Redis onay verdikten sonra dönüyor; böylece abone olunduktan sonra yayımlanan hiçbir olay kaçmıyor.
  - Bozuk mesajlar atlanıyor.
- **`system:ping` görevi:** Kuyruktan geçiyor, `system.ping.completed` olayını yayımlıyor ve ölçülen kuyruk gecikmesini olaya ekliyor. Bozuk veri gelirse görev yeniden denenmeden düşürülüyor.
- **Çalışma modları:**
  - Worker varsayılan olarak API içinde çalışıyor (`BAZ_EMBEDDED_WORKER=true`).
  - Ayrı süreç olarak çalıştırmak için `baz-server worker` var.
- **`baz-server queue ping`:** Uçtan uca tanı komutu. Görev ekliyor, worker'ın olayını bekliyor ve gecikmeyi yazıyor.
- **Sağlık kontrolü:** `redis` ve `worker` kontrolleri eklendi. İkisi de kritik değil; erişilemezlerse durum `degraded` (200) oluyor (ADR-017).
- **Kapanış sırası:** HTTP sunucusu → worker (bekleyen işleri bitirir) → Redis → PostgreSQL.

## Ölçülen performans

Asynq kuyruk boşken yeni görevleri varsayılan olarak saniyede bir kontrol ediyor. Bu aralıkla ölçülen kuyruk gecikmesi 92–1484 ms (3 ölçüm) çıktı. Aralık 200 ms'ye indirildikten sonraki ölçüm:

| Ölçüm | Değer |
|-------|-------|
| Örnek sayısı | 10 (`queue ping`, ayrı worker süreci, M4 Pro) |
| En düşük | 90,0 ms |
| Medyan | 192,0 ms |
| En yüksek | 274,6 ms |
| Ortalama | 189,3 ms |

## Değiştirilen Dosyalar

- Kök: `docker-compose.yml`, `Makefile`, `.env.example`, `README.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`, `scripts/test-repo.sh`
- `backend/`:
  - `internal/redisx/**`, `internal/queue/**`, `internal/events/**`
  - `internal/modules/system/tasks*.go`
  - `cmd/server/main.go`, `internal/app/**`, `internal/config/**`
  - `go.mod`, `go.sum`, `README.md`
- `docs/`: `architecture/{backend,infrastructure}.md`, `development/{decisions,spikes}.md`

## Test Sonuçları

| Kontrol | Sonuç |
|---------|-------|
| `go test -race ./...` | Başarılı |
| Redis entegrasyonu | 3/3: uçtan uca ping (kuyruk → worker → olay, görev kimliği eşleşiyor); bozuk Pub/Sub mesajının atlanması; erişilemeyen Redis'te zaman aşımı ve parola maskeleme |
| Birim testleri | Bozuk ping verisi → `SkipRetry`; Redis ve worker yapılandırma doğrulaması (parola sızmıyor); Redis düşünce `degraded` |
| Test izolasyonu | Yalnızca Redis DB 15 kullanılıyor; dolu ise test reddediliyor; koşu sonrası 0 anahtar |
| golangci-lint | 0 sorun |
| Redis güvenliği | Parolasız erişim → `NOAUTH`; `noeviction` ve `appendonly yes` doğrulandı |
| Canlı: gömülü worker | Health: postgres, redis ve worker `ok`; 3 ping işlendi |
| Canlı: ayrı worker | API `BAZ_EMBEDDED_WORKER=false` + `baz-server worker`; health'te worker kontrolü yok (beklenen); 10 ping işlendi |
| Canlı: Redis kesintisi | Health `degraded` (200), `error: "kontrol başarısız"`; Redis geri gelince API ve worker yeniden başlatılmadan devam etti |
| Worker yokken `queue ping` | 15 sn sonra Türkçe hata ve çözüm önerisi; görev kuyrukta kalıcı olarak bekliyor |
| Kapanış | API ve worker SIGTERM ile çıkış kodu 0, "All workers have finished" |
| Loglarda parola | Yok |

## Riskler

- Pub/Sub kalıcı değil: abone yokken yayımlanan olaylar kayboluyor. Bu bilinçli bir tercih; kalıcı durum PostgreSQL'de tutulacak (job tabloları, Phase 02+).
- Canlı doğrulamadan kalan bir `system:ping` görevi Redis'te bekliyor. Zararsız; worker'ın bir sonraki açılışında işlenecek.
- Redis lisansı (AGPLv3 seçeneği) yeniden değerlendirilirse BSD lisanslı Valkey, protokol uyumlu bir alternatif.

## Sonraki Spike

01.07 — Contracts
