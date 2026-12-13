# ai-engine — BAZ Voice Studio AI Execution Engine

Python orkestratörü. Model yükleme, çıkarım, ses işleme ve cihaz/bellek yönetiminden sorumludur. Veritabanına bağlanmaz; yalnızca Go backend tarafından, localhost üzerinden ve paylaşılan bir token ile çağrılır.

macOS'ta **Docker dışında, yerel** çalışır: Docker, Apple GPU'suna (Metal/MPS) erişemez (ADR-003).

Mimari: [docs/architecture/ai-engine.md](../docs/architecture/ai-engine.md)

## Gereksinimler

- [uv](https://docs.astral.sh/uv/) — Python 3.12'yi ve bağımlılıkları kendisi yönetir; sistem Python'una dokunulmaz.

## Komutlar

Repo kökünden:

```bash
make setup         # .env oluşturur ve BAZ_ENGINE_TOKEN üretir (bir kez)
make install       # pnpm + uv bağımlılıkları
make engine-dev    # http://127.0.0.1:8420
make engine-check  # ruff + format + mypy (strict) + pytest
```

## Yapılandırma

Ortam değişkenleri `BAZ_` ön ekiyle okunur. Başlangıçta `../.env` ve `.env` dosyaları okunur; gerçek ortam değişkenleri önceliklidir.

| Değişken | Varsayılan | Açıklama |
|----------|------------|----------|
| `BAZ_ENGINE_TOKEN` | — (zorunlu) | Backend ile paylaşılan anahtar, en az 32 karakter. `make setup` üretir |
| `BAZ_ENGINE_HOST` | `127.0.0.1` | Loopback dışı adres için `BAZ_ENGINE_ALLOW_REMOTE=true` gerekir |
| `BAZ_ENGINE_PORT` | `8420` | |
| `BAZ_ENV` | `development` | `production`'da `/docs` ve `/openapi.json` kapalıdır |
| `BAZ_LOG_LEVEL` | `INFO` | `DEBUG`, `INFO`, `WARN`, `ERROR` |

Geçersiz yapılandırmada engine başlamaz. Hata mesajları girilen değerleri (ör. token) asla göstermez.

## API

Tüm uçlar `Authorization: Bearer $BAZ_ENGINE_TOKEN` ister.

| Metot | Yol | Açıklama |
|-------|-----|----------|
| GET | `/v1/health` | Engine durumu, donanım ve execution backend tespiti |

Yanıt ve hata biçimi Go backend ile aynıdır (`{data, meta}` / `{error}`). Kesin şema: [contracts/engine.openapi.yaml](../contracts/engine.openapi.yaml). `tests/test_contract.py`, gerçek yanıtları (bu makinenin gerçek donanım verisi dahil) bu sözleşmeye göre doğrular; sözleşmede olmayan bir alan eklenirse test başarısız olur.

### Cihaz tespiti

| Backend | Koşul |
|---------|-------|
| `mps` | macOS ≥ 12.3, yerel arm64 Python (Rosetta değil), Metal destekli GPU |
| `mlx` | macOS ≥ 13.5, yerel arm64 Python |
| `cuda` | `nvidia-smi` bir NVIDIA GPU raporluyor. **macOS'ta asla seçilmez** |
| `cpu` | Her zaman |

Orkestratör PyTorch/MLX yüklemez (ADR-004). Bu yüzden `verified_by: "platform"`, desteğin **donanım ve işletim sistemi** düzeyinde doğrulandığını gösterir. Framework düzeyindeki doğrulama (`torch.backends.mps.is_available()` gibi) Phase 02'de model runtime ortamlarında yapılacak.

## Yapı

```
app/
├── main.py              # FastAPI fabrikası, middleware, hata yakalayıcılar, giriş noktası
├── config.py            # pydantic-settings
├── logging.py           # structlog (production: JSON)
├── api/                 # health, güvenlik (token), standart yanıtlar
└── engine/
    └── device_manager.py
tests/                   # pytest (sahte probe, gerçek Apple Silicon testi, sözleşme testleri)
```
