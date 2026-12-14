# contracts — Paylaşılan Sözleşmeler

Bileşenler arasındaki sözleşmelerin **tek doğruluk kaynağı**. Kod buradan üretilir; servislerin gerçek yanıtları testlerde bu dosyalara göre doğrulanır (ADR-018).

| Dosya | Sözleşme | Üretilen kod | Doğrulama |
|-------|----------|--------------|-----------|
| `openapi.yaml` | Public API (frontend ↔ Go backend), OpenAPI 3.1 | Go modelleri `backend/internal/contracts/apigen` · TypeScript `frontend/src/lib/api/schema.gen.ts` | Go testleri gerçek handler yanıtlarını doğrular (kin-openapi) |
| `engine.openapi.yaml` | Dahili API (Go backend ↔ Python AI engine), OpenAPI 3.1 | Go istemcisi `backend/internal/engine/enginegen` | pytest gerçek engine yanıtlarını doğrular (openapi-core) |
| `env.schema.json` | Kök `.env` değişkenleri, JSON Schema 2020-12 | — | `scripts/check_env_contract.py`: değerler, gizli değerler, hangi bileşenin okuduğu |
| `registry.schema.json` | Model kataloğu girdisi (`registry/catalog/*.yaml`), JSON Schema 2020-12 (ADR-024) | Birebir kopya `backend/internal/registry/schema.json` (gömülü) | Backend her açılışta ve `registry check` ile; Go testi repodaki katalogu doğrular |

## Kurallar

- Şemalar `additionalProperties: false` kullanır: belgelenmemiş bir alan döndüren servis testte başarısız olur.
- Sözleşmeyi değiştirdikten sonra kodu yeniden üretin ve birlikte commit edin:

  ```bash
  make contracts-generate
  make contracts-check   # üretilmiş kod güncel mi + .env sözleşmesi
  ```

- Üretilmiş dosyalar (`*.gen.go`, `schema.gen.ts`) elle düzenlenmez.
- Yeni bir ortam değişkeni: önce `env.schema.json`'a (`x-baz-owners`: `api` / `engine` / `compose`), sonra `.env.example`'a ve koda eklenir. Henüz okunmayan değişkenler yalnızca `x-baz-planned` altında listelenir.
- Hata kodları `^[A-Z][A-Z_]*$` biçimindedir. İstemciler bilinmeyen kodları genel hata olarak ele alır; böylece yeni kodlar sözleşmeyi kırmaz.
