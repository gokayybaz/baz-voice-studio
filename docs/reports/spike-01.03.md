# Spike 01.03 — Go Backend Bootstrap

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- Go 1.26.2 ve golangci-lint 2.12.2 kurulu. Router: chi v5.5.0, CORS: go-chi/cors v1.2.2, yapılandırma: caarlos0/env v11.4.2.
- `go.mod` `go 1.25.0` olarak işaretlendi (desteklenen minimum sürüm; doctor ile tutarlı).
- **Port çakışmaları:** bu makinede 8080 bir Docker konteyneri (modbus-simulator), 3000 başka bir Next.js projesi, 5432 başka bir PostgreSQL tarafından kullanılıyor. Kalıcı çözüm olarak projeye özgü port düzeni seçildi (ADR-012): web 3410, API 8410, engine 8420, PostgreSQL 5442, Redis 6389.
- `.env.example` satır içi yorumlar içerdiğinden Makefile `include` güvenilir değil → küçük, test edilmiş bir `.env` ayrıştırıcısı yazıldı (ADR-013).

## Yapılanlar

- Go modülü `github.com/gokayybaz/baz-voice-studio/backend`.
- `cmd/server`: `api` (varsayılan) ve `version` komutları; SIGINT/SIGTERM ile context iptali.
- `internal/config`: tip güvenli ortam değişkenleri, `.env` ayrıştırıcı (satır içi yorum, tırnak, `export`), gerçek ortamın önceliği, tüm hataları tek seferde raporlayan doğrulama, loopback dışı bağlanmaya karşı koruma (`BAZ_API_ALLOW_REMOTE`), CORS origin doğrulaması.
- `internal/logging`: slog; development'ta text, production'da JSON.
- `internal/pkg/apierror`: standart hata tipi, kodlar, Türkçe kullanıcı mesajları; iç hatalar istemciye sızmaz.
- `internal/pkg/httpx`: `{data, meta}` ve `{error}` zarfları, `Cache-Control: no-store`.
- `internal/middleware`: RequestID, AccessLog, Recoverer, SecurityHeaders, CORS.
- `internal/modules/system`: `GET /api/v1/system/health` — eşzamanlı bağımlılık kontrolleri, zaman aşımı, `ok/degraded/down` toplama (01.05+ için hazır).
- `internal/app`: router, standart 404/405, zaman aşımlı `http.Server`, graceful shutdown.
- `.golangci.yml` (v2): standard + gosec, errorlint, bodyclose, noctx, sloglint, revive, gocritic, contextcheck…
- `Makefile`: `api-dev`, `api-build` (ldflags ile sürüm/commit), `api-test`, `api-check`; `make test` artık Go kontrollerini de çalıştırıyor. `scripts/check-gofmt.sh`.
- Port düzeni `.env.example`, frontend script'leri ve tüm dokümanlarda güncellendi.

## Değiştirilen Dosyalar

- `backend/` — `go.mod`, `go.sum`, `.golangci.yml`, `README.md`, `cmd/server/*`, `internal/**`
- Kök — `Makefile`, `.env.example`, `README.md`, `scripts/check-gofmt.sh`
- `frontend/package.json`, `frontend/README.md` (port 3410)
- `docs/` — `architecture/backend.md`, `architecture/infrastructure.md`, `api/README.md`, `development/{decisions,phases,spikes}.md`

## Test Sonuçları

| Kontrol | Sonuç |
|---------|-------|
| `go test -race ./...` | Başarılı — 8 paket, 39 test (+ alt testler) |
| `.env.example` → geçerli yapılandırma testi | Başarılı |
| `go vet` | Başarılı |
| golangci-lint | 0 bulgu (ilk çalıştırmada 7 bulgu çıktı, hepsi düzeltildi) |
| gofmt | Başarılı |
| Canlı sunucu | `/api/v1/system/health` 200 + doğru zarf ve güvenlik başlıkları; bilinmeyen route 404, yanlış metot 405 (standart JSON); istemci request ID'si korunuyor; CORS izinli origin'e izin veriyor, izinsize vermiyor; yalnızca `127.0.0.1:8410` dinleniyor |
| Graceful shutdown | SIGTERM → "kapatma sinyali alındı" → "API kapatıldı", çıkış kodu 0 |
| Binary | `baz-server 0.1.0 (1d7b54d)` — sürüm/commit doğru gömülüyor |

## Riskler

- Yeni bir risk yok. Kimlik doğrulama Phase 07'ye kadar yok (TD-001); API yalnızca loopback'e bağlanıyor ve CORS ile kısıtlı.

## Sonraki Spike

01.04 — Python AI Engine Bootstrap
