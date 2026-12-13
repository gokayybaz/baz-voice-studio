# Spike 01.04 — Python AI Engine Bootstrap

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- Sistem Python'u 3.9.6. Engine, uv ile yönetilen **Python 3.12.13** kullanıyor (ADR-011); sistem Python'una dokunulmuyor.
- Güncel sürümler: FastAPI 0.168, uvicorn 0.56, pydantic-settings 2.16, structlog 26.1, psutil 7.2, ruff 0.17, mypy 2.4, pytest 9.2.
- Gerçek donanım sorguları: `sysctl` (CPU modeli, 8 performans + 4 verimlilik çekirdeği, arm64) ve `system_profiler SPDisplaysDataType -json` (16 çekirdekli GPU, Metal 4). Sorgu süresi ~0,2 sn.
- **Mimari kısıt:** orkestratör PyTorch yüklemiyor (ADR-004). Bu nedenle MPS/MLX desteği platform düzeyinde doğrulanıyor ve API'de `verified_by: "platform"` olarak açıkça belirtiliyor (ADR-014).

## Yapılanlar

- `pyproject.toml` + `uv.lock` + `.python-version` (3.12); `baz-engine` giriş komutu.
- `app/config.py`: `BAZ_` ön ekli ayarlar, `../.env` desteği (satır içi yorumlar dahil), gerçek ortamın önceliği, loopback koruması, zorunlu ≥32 karakter token (`SecretStr`).
- `app/logging.py`: structlog; production'da JSON, request ID bağlamı.
- `app/engine/device_manager.py`: `mps`/`mlx`/`cuda`/`cpu` tespiti, Rosetta tespiti, macOS sürüm eşikleri, Metal GPU kontrolü, Linux'ta `nvidia-smi`, tercih sırası ve `select()`. Sistem sorguları test edilebilir bir `SystemProbe` arayüzü arkasında; sabit argüman listeleri, shell yok, 5 sn zaman aşımı.
- `app/main.py`: FastAPI fabrikası; tespit açılışta bir kez, event loop dışında. Request ID ve erişim logu, standart hata yakalayıcıları (401/404/405/422/500), production'da `/docs` kapalı, `Server` başlığı gizli, 10 sn graceful shutdown.
- `GET /v1/health`: sürüm, Python sürümü, uptime, backend listesi, donanım bilgisi. Token zorunlu.
- **Güvenlik düzeltmesi (spike içinde bulundu):** Pydantic'in varsayılan hata çıktısı girilen değerleri (`input_value`) gösteriyordu; kısa bir token terminale ve loglara sızabilirdi. Hatalar artık girdi değerleri olmadan biçimlendiriliyor; bunu bir test güvence altına alıyor.
- `scripts/setup-env.sh` / `make setup`: `.env` yoksa oluşturur (izin 600), boş token'ı `openssl rand -hex 32` ile doldurur, mevcut değerlere dokunmaz, token'ı ekrana yazmaz. Tekrar çalıştırılması güvenlidir.
- `make install` (pnpm + `uv sync --frozen`), `make engine-dev`, `make engine-test`, `make engine-check`; `make test` artık engine kontrollerini de çalıştırıyor.
- Starlette'in kullanım dışı uyarısı nedeniyle test istemcisi `httpx` yerine `httpx2` (pydantic/httpx2) ile çalışıyor.

## Değiştirilen Dosyalar

- `ai-engine/` — `pyproject.toml`, `uv.lock`, `.python-version`, `README.md`, `app/**`, `tests/**`
- Kök — `Makefile`, `.env.example`, `README.md`, `scripts/setup-env.sh`, `scripts/test-repo.sh`
- `docs/` — `architecture/ai-engine.md`, `development/{decisions,spikes}.md`

## Test Sonuçları

| Kontrol | Sonuç |
|---------|-------|
| pytest | 24/24 başarılı (gerçek Apple Silicon testi dahil) |
| ruff (lint + format) | Başarılı |
| mypy `--strict` (app + tests) | Başarılı |
| Kabul kriteri | M4 Pro'da gerçek tespit: `mps: true`, `mlx: true`, `cuda: false` ("macOS'ta CUDA desteklenmez"), tercih: `mps` |
| Canlı sunucu | Token yok/yanlış → 401 standart hata; doğru token → 200 ve gerçek donanım raporu; 404 standart; yalnızca `127.0.0.1:8420` dinleniyor |
| Graceful shutdown | SIGTERM → "Application shutdown complete", lifespan kapanış logu |
| Token olmadan başlatma | Türkçe hata + `make setup` önerisi, çıkış kodu 1, değer sızıntısı yok |
| `make setup` | Oluşturma, tekrar çalıştırma (değişiklik yok), izin 600, yorumlar korunuyor (scratch dosyada test edildi) |
| `make test-repo` | 74/74 |

## Riskler

- MPS/MLX "kullanılabilir" bilgisi şu an platform düzeyinde. Framework düzeyindeki doğrulama Phase 02'deki runtime ortamlarına bağlı.
- uvicorn'un kendi logları stdlib biçiminde; structlog çıktısıyla aynı biçimde değil (küçük, kozmetik).

## Sonraki Spike

01.05 — PostgreSQL Integration
