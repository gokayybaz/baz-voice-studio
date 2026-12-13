# Spike 01.07 — Shared Configuration & Contracts

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- Güncel sürümler: oapi-codegen v2.9.0, oapi-codegen/runtime v1.10.0, kin-openapi v0.154.0, openapi-typescript 7.13.0, openapi-fetch 0.17.0, openapi-core 0.23.1.
- Bu araçların hepsi **OpenAPI 3.1**'i destekliyor; bu yüzden 3.1 seçildi. 3.1 şemaları JSON Schema 2020-12 ile uyumlu, ve 3.1'in `type: [string, "null"]` sözdizimi Python'daki `None` değerlerini doğrudan ifade edebiliyor.
- **Go sürümü:** oapi-codegen v2.9 ve runtime ≥ v1.9 Go 1.26 gerektiriyor. Üreticiyi çalıştırmak zaten Go 1.26 istediği için en düşük Go sürümü 1.26'ya yükseltildi (ADR-018). oapi-codegen `go.mod`'a eklenmedi; sabit sürümle `go run` üzerinden çalışıyor.
- **Bulunan sorunlar:**
  - `.env.example`'daki 6 değişkeni hiçbir bileşen okumuyordu: `BAZ_DATA_DIR`, `BAZ_MEMORY_RESERVE_MB`, `BAZ_MAX_LOADED_MODELS`, `HF_TOKEN`, `BAZ_ALLOW_REMOTE_CODE`, `BAZ_CLOUD_INTEGRATIONS`. Bunları ayarlamak hiçbir şeyi değiştirmiyordu.
  - Kökteki `NEXT_PUBLIC_BAZ_API_URL` de etkisizdi, çünkü Next.js kök `.env`'i okumuyor.

## Yapılanlar

- **Sözleşmeler:**
  - `contracts/openapi.yaml` (public) ve `contracts/engine.openapi.yaml` (dahili), bugün gerçekten var olan uçlar için (`/system/health`, engine `/health`).
  - Standart yanıt ve hata zarfları tanımlandı.
  - Tüm şemalarda `additionalProperties: false` kullanıldı.
- **Go tarafı:**
  - oapi-codegen ile public API modelleri (`apigen`) ve engine istemcisi (`enginegen`) üretiliyor.
  - Sağlık yanıtı artık üretilen tipler üzerinden yazılıyor; kontrol hata metinleri de üretilen sabitlerden geliyor.
- **Engine istemcisi (`internal/engine`):**
  - Token ekliyor ve yönlendirmeleri izlemiyor; token yoksa hiç istek göndermiyor.
  - 401 yanıtını anlaşılır bir hataya çeviriyor.
  - Loopback dışı adres yalnızca açık izinle kabul ediliyor.
  - Backend sağlık kontrolüne kritik olmayan `engine` kontrolü eklendi (ADR-019).
- **Frontend:**
  - openapi-typescript ile tipler üretiliyor.
  - openapi-fetch ile tipli istemci yazıldı: `fetchSystemHealth` ve `ApiError`. 503 "down" yanıtı hata olarak değil, rapor olarak dönüyor.
- **Sözleşme testleri:**
  - **Go:** Gerçek handler yanıtları (ok, degraded, down, zaman aşımı) kin-openapi ile sözleşmeye göre doğrulanıyor. Engine istemcisinin test örneği de engine sözleşmesine göre doğrulanıyor.
  - **Python:** Gerçek engine yanıtları openapi-core ile doğrulanıyor; buna bu makinenin gerçek donanım verisi ve 401 yanıtı dahil.
- **Ortam değişkeni sözleşmesi (`contracts/env.schema.json`):** `scripts/check_env_contract.py` şunları denetliyor:
  - Değer biçimleri.
  - Gizli değişkenlerin örnek değerlerinin boş ya da yer tutucu olması.
  - Her değişkenin, sahibi olarak belirtilen bileşende (Go config, Python Settings, docker-compose) gerçekten okunması ve bunun tersi.
  - Frontend değişkenleri.
  - Planlanan değişkenlerin `.env.example`'da yer almaması.
- **Ortam dosyaları:**
  - Okunmayan 6 değişken `.env.example`'dan çıkarıldı ve şemada hangi spike'ta ekleneceğiyle birlikte `x-baz-planned` altında listelendi.
  - `NEXT_PUBLIC_BAZ_API_URL` `frontend/.env.example`'a taşındı.
- **Make hedefleri:**
  - `make contracts-generate` kodu üretiyor.
  - `make contracts-check` kodu geçici bir klasöre üretip repodakiyle karşılaştırıyor ve `.env` sözleşmesini denetliyor. Bu hedef `make test`'in parçası.

## Değiştirilen Dosyalar

- `contracts/`: `openapi.yaml`, `engine.openapi.yaml`, `env.schema.json`, `README.md`
- `backend/`:
  - `oapi/`, `internal/contracts/**`, `internal/engine/**`
  - `internal/config/**`, `internal/app/**`, `internal/modules/system/{handler,health}.go`
  - `cmd/server/main.go`, `go.mod`, `go.sum`, `README.md`
- `frontend/`: `src/lib/api/**`, `.env.example`, `package.json`, `eslint.config.mjs`, `.prettierignore`, `README.md`
- `ai-engine/`: `tests/test_contract.py`, `pyproject.toml`, `uv.lock`, `README.md`
- Kök: `.env.example`, `Makefile`, `README.md`, `CHANGELOG.md`, `PROJECT_STATUS.md`, `scripts/{check-contracts.sh,check_env_contract.py,doctor.sh,test-repo.sh}`
- `docs/`: `api/README.md`, `development/{decisions,spikes}.md`

## Test Sonuçları

| Kontrol | Sonuç |
|---------|-------|
| `make test-all` | Başarılı: repo, sözleşmeler, web, Go, engine, sqlc, entegrasyon |
| Go sözleşme testleri | Health'in 5 durumu sözleşmeye uyuyor; belgelenmemiş alan reddediliyor |
| Engine istemcisi | Token gönderimi ve yanıt çözümleme; token yok → istek yok; 401 → `ErrUnauthorized`; 500; yönlendirmede token sızmıyor; engine kapalı |
| Python sözleşme testleri | 5/5, gerçek donanım yanıtı dahil. Toplam pytest: 29/29 |
| Frontend | 11/11 test (5 yeni istemci testi); typecheck, lint, format temiz |
| Sapma tespiti | Üretilmiş Go ve TS dosyaları elle bozuldu → `contracts-check` ikisini de yakaladı |
| `.env` sözleşmesi | 6 ihlal eklendi (bilinmeyen değişken, planlanan değişken, geçersiz port, gerçek görünümlü token) → 6'sı da yakalandı |
| Canlı | Engine açıkken backend health: postgres, redis, worker ve engine `ok`. Engine kapatılınca `engine: fail`, genel durum `degraded` (200), ayrıntı yalnızca logda |
| Loglarda token | Yok |

## Riskler

- **Bulunan ve düzeltilen hata:** oapi-codegen'de yapılandırma dosyasındaki `output`, `-o` bayrağından önce geliyor. İlk sürümde kontrol betiği kodu geçici klasör yerine repodaki dosyaların üzerine yazıyordu. `output` yapılandırmadan kaldırıldı ve yol her zaman `-o` ile veriliyor. Sapma testi bu düzeltmeden sonra doğrulandı.
- `make contracts-check` ilk çalıştırmada oapi-codegen modülünü indiriyor; sonrasında Go modül önbelleğini kullanıyor.
- JSON alan sırası artık üretilen tiplerdeki gibi alfabetik. Sözleşme alan sırası tanımlamıyor, istemciler de sıraya bağlı değil.

## Sonraki Spike

01.08 — Design System
