# Spike 02.02 — Model Explorer API

**Durum:** Tamamlandı
**Tarih:** 2026-12-14
**Karar:** ADR-025

## Analiz

- **Neye dayanıyor:** Katalog 02.01'den beri `models` ve `model_versions` tablolarında. Explorer arayüzünün (02.03) ihtiyaçları belirleyici oldu.
- **Explorer'ın istediği filtreler:**
  - görev
  - dil ve destek seviyesi
  - lisans ve ticari kullanım
  - cihaz
  - metin araması
- **Dürüstlük gereği:** Hiçbir model BAZ'da henüz test edilmedi. "MPS uyumlu" gibi bir filtre, test edilmemiş modelleri döndürürse yanlış bir uyumluluk iddiası üretir.
- **Sürüm düzeyindeki koşullar:** Bir modelin farklı sürümleri farklı dilleri ve cihazları destekleyebilir. "Türkçe + MPS" sorgusu, iki koşulu sağlayan **aynı sürümü** aramalı.

## Yapılanlar

- **Sözleşme** (`contracts/openapi.yaml`):
  - `GET /models`
  - `GET /models/{key}`
  - Yeni şemalar: `ModelTask`, `LanguageSupport`, `ComputeDevice`, `DeviceStatus`, `CommercialUse`, `CatalogStatus`, `ClaimSource`, `ModelSummary`, `ModelDetail` ve sürüm/dosya/lisans şemaları.
  - Go ve TypeScript kodu bu sözleşmeden üretildi.
- **Sorgular** (`queries/models.sql`):
  - Filtreli liste: sürüm koşulları tek bir `EXISTS` içinde.
  - Etkin sürümler toplu olarak, tek sorguda çekiliyor.
  - Ayrıntı ve bütün sürümler için ayrı sorgular.
- **`internal/modules/models`:**
  - Parametre doğrulaması: bütün sorunlar tek bir 400 yanıtında, alan alan.
  - Cihaz filtresinin varsayılanı `verified,claimed`.
  - LIKE kaçışı: `%` ve `_` joker değil.
  - Hata kodları: veritabanı hatasında 503, olmayan modelde 404.
- **API:** `Deps.Models` eklendi ve `main.go`'da bağlandı.
- **Smoke testi:** Gerçek yığında katalog listesi, filtreler, ayrıntı ve 404 doğrulanıyor.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Sözleşme testleri (yanıtlar kin-openapi ile doğrulanıyor) | 6 test: liste, boş liste, filtre iletimi, 11 geçersiz filtre + bozuk kodlama, ayrıntı, 404/503, rota bağlanmaması |
| DB filtre testleri (gerçek PostgreSQL, registry senkronuyla doldurulmuş) | 18 durum + kaldırılan model: listeden çıkıyor, ayrıntıda duruyor |
| Bozma testi: LIKE kaçışı kaldırıldı | 2 durum kırıldı |
| Bozma testi: `untested` varsayılana eklendi | DB ve sözleşme testleri kırıldı |
| `make test` | ✔: Go 131 test, web 262, test-repo 93, golangci-lint 0 sorun |
| `make test-integration` | ✔ (yeni paket eklendi) |
| `make db-check` | ✔ |
| `make smoke` | ✔ 4/4 (yeni: katalog API'si) |
| Canlı API (13 istek) | Liste, `language=tr`, `task=stt`, `commercial_use=allowed`, `device=mps` → `[]`, `device_status=untested` → 2, `q=COQ`, `%` araması, 3 sorunlu tek 400, ayrıntı, 404 |

## Sorunlar ve kararlar

- **Bozuk URL kodlaması filtreyi sessizce düşürüyordu:**
  - Entegrasyon testinde `q=100%` bütün modelleri döndürdü. Go'nun `URL.Query()` fonksiyonu geçersiz yüzde kodlamasını sessizce atıyor; filtre hiç verilmemiş gibi davranılıyordu.
  - Düzeltme: Sorgu dizgesi `url.ParseQuery` ile ayrıştırılıyor ve bozuksa 400 dönüyor. Bu durum için test eklendi.
- **Test verisinde hata:** `q=a_l` durumu "Beta_Labs" içinde gerçekten "a_L" geçtiği için eşleşti; kod doğruydu. Durum `q=a_t` ile değiştirildi. Bozma testi, bu durumun kaçışı gerçekten sınadığını gösterdi.
- **`languages_source` isteğe bağlı:** Sütun veritabanında boş olabiliyor ve elle eklenen modellerde gerçekten boş kalacak. Sözleşmede zorunlu tutmak, ya yanıtın sözleşmeyi bozmasına ya da kaynak uydurulmasına yol açardı. Alan yoksa hiç yazılmıyor.
- **Sayfalama yok** (ADR-025): Katalog küçük. Gerektiğinde `cursor` eklenir; bu, mevcut istemcileri kırmaz.

## Sonraki adım

Spike 02.03 — Model Explorer UI: `/models/explore` sayfası; filtreler, model kartları, ayrıntı paneli, lisans ve "test edilmedi" etiketleri.
