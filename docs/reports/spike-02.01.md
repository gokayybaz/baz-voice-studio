# Spike 02.01 — Registry şeması + YAML katalog senkronu

**Durum:** Tamamlandı
**Tarih:** 2026-12-14
**Karar:** ADR-024 (ADR-008'i ayrıntılandırır)

## Analiz

- **ADR-008:** Model metadata'sı `registry/catalog/*.yaml`'da tutuluyor ve backend açılışta DB'ye senkronluyor. Dosya biçimi, doğrulama kuralları ve senkron davranışı tanımlı değildi; `registry/catalog/` boştu.
- **Veritabanı tasarımı:** `models` ve `model_versions` tabloları vardı. Sonraki spike'ların ihtiyaçları da hesaba katıldı:
  - 02.02 Explorer: dil ve görev filtreleri.
  - 02.05 indirme: sabit revizyon ve dosya listesi.
  - 02.06 doğrulama: SHA-256 ve lisans.
- **Dürüstlük kuralları kataloğa da uygulanmalıydı:**
  - Lisans ve dil iddiaları kaynaklı olmalı.
  - Test edilmemiş cihaz desteği "destekleniyor" yazılmamalı.
- **İlk modeller:** Bilgileri birincil kaynaktan doğrulanabilen iki model seçildi.
  - Kaynaklar: Hugging Face model kartları ve API'si (dosya boyutları, LFS SHA-256, commit).
  - Seçilenler: Whisper large-v3-turbo (STT, MIT) ve XTTS-v2 (TTS, Coqui Public Model License).
  - Anka TTS, F5-TTS ve Qwen3-TTS'in Türkçe ve lisans bilgileri henüz doğrulanmadığı için kataloğa eklenmedi (TD-002).

## Yapılanlar

- **Şema** (`contracts/registry.schema.json`, JSON Schema 2020-12):
  - Model: anahtar, görev, iki dilli açıklama, lisans (SPDX, ticari kullanım, kaynak).
  - Sürüm:
    - Hugging Face deposu ve 40 karakterlik commit.
    - Dosyalar (yol, boyut, SHA-256).
    - Diller (destek seviyesi) ve dil kaynağı.
    - Cihaz durumları: mps, mlx, cuda, cpu.
    - Runtime, yetenekler, `trust_remote_code`.
- **Ek kurallar (Go):**
  - Dosya adı anahtarla aynı olmalı.
  - Aynı sürüm, dil veya dosya iki kez tanımlanamaz.
  - Dosya yolu göreli ve temiz olmalı; `..` ile model dizininden kaçamaz.
  - 10 MiB üstü dosyada SHA-256 zorunlu.
  - Ses klonlama yalnızca TTS ve VC modellerinde olabilir.
- **Katalog:**
  - `whisper-large-v3-turbo.yaml`: 99 dil, 11 dosya, 1,62 GB.
  - `xtts-v2.yaml`: 17 dil, 6 dosya, 2,09 GB, ticari kullanım yok.
  - Diller, dosya boyutları ve SHA-256'lar elle yazılmadı. Hugging Face API'sinden ve model kartından programla aktarıldı.
  - Cihazların tümü `untested`.
- **Migration `00002_model_registry.sql`:**
  - `models` ve `model_versions` tabloları.
  - CHECK kısıtları ve `updated_at` tetikleyicileri.
  - Dil filtresi için GIN dizini.
- **`internal/registry`:**
  - YAML → JSON → şema → tipli çözümleme → anlamsal kurallar.
  - Normalleştirilmiş içerik hash'i.
  - Tek işlemde ve advisory lock altında senkron:
    - Ekle, güncelle, kaldırıldı olarak işaretle, yeniden etkinleştir.
    - Elle eklenmiş modeli koru.
    - Değişiklik varsa `registry.synced` olayı yaz.
- **API açılışı:** Migration'lardan sonra katalog senkronlanıyor; geçersiz katalogda API başlamıyor.
- **CLI:** `baz-server registry check` (DB'siz), `registry sync`, `registry status`.
- **Ayar:** `BAZ_REGISTRY_DIR` (isteğe bağlı) `.env` sözleşmesine ve `.env.example`'a eklendi.
- **Arayüz:** Genel Bakış'ta "Model kataloğu güncellendi" olayı (tr/en).
- **Altyapı:**
  - `internal/database/dbtest`: diğer paketler için yalıtılmış, migration'ı uygulanmış test veritabanı.
  - `make test-integration` artık registry'yi de çalıştırıyor.
  - `make smoke`, katalogun gerçek açılıştan sonra veritabanında olduğunu doğruluyor.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Registry birim testleri | 23/23 |
| Geçersiz girdi durumları | 16/16, her biri beklenen alan ve nedenle reddedildi (çıktı tek tek incelendi) |
| Repodaki katalog | Geçerli (Go testi + `registry check`: 2 model, 2 sürüm) |
| Gömülü şema = sözleşme | Go testi + `contracts-check` |
| DB senkron testleri | 4/4: yaşam döngüsü, alanlar, atomiklik, 4 eşzamanlı senkron |
| Bozma testi: advisory lock kaldırıldı | Eşzamanlılık testi 3/3 denemede kırıldı (unique ihlali) |
| Bozma testi: yeniden etkinleştirme kaldırıldı | Yaşam döngüsü testi kırıldı |
| Migration up → down → up | ✔ (00002'nin geri alınması dahil) |
| `make test` | ✔: Go 125 test, web 262, test-repo 93, golangci-lint 0 sorun |
| `make test-integration` | ✔ |
| `make db-check` (sqlc) | ✔ |
| Canlı DB | 1. senkron 2 ekledi, 2. senkron 2 değişmedi. `languages @> [{"code":"tr"}]` iki modeli buldu |
| Canlı: geçersiz katalog | API başlamadı, port açılmadı. Hata 2 sorunu dosya ve alan yoluyla listeledi |
| `make smoke` | ✔: "Model kataloğu veritabanında (2 model)" + Playwright 3/3 |
| GitHub Actions, 1. çalıştırma ([49206591023](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49206591023)) | ❌ 6/7, smoke (`.env` ayrıştırıcı hatası, aşağıda) |
| GitHub Actions, 2. çalıştırma ([49207191010](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49207191010)) | ✅ 7/7 |

## Sorunlar ve kararlar

- **CI'da smoke kırıldı ([49206591023](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49206591023), 6/7):**
  - Belirti: API 60 saniyede ayağa kalkmadı.
  - Neden: 01.03'ten beri duran bir `.env` ayrıştırıcı hatası. `KEY=   # yorum` satırında değer önce kırpılıyor, `#` başa geliyor ve yorum tanınmıyordu. Yorum metni değer sanılıyordu.
  - Ortaya çıkışı: `.env.example`'daki ilk boş ve yorumlu değişken `BAZ_REGISTRY_DIR` oldu. CI `.env`'i `.env.example`'dan ürettiği için API "BAZ_REGISTRY_DIR bir dizin değil" diyerek başlamadı. Yereldeki `.env` daha eskiydi ve bu satırı içermiyordu; bu yüzden yerel smoke geçti.
  - Düzeltme: Başta boşluktan sonra gelen `#` yorum sayılıyor (shell, docker compose ve python-dotenv ile aynı davranış). Teste iki durum eklendi; düzeltme geri alınınca test kırılıyor.
- **CI günlük artefaktı boştu:** `upload-artifact` gizli dizinleri (`.smoke-logs`) varsayılan olarak atlıyor; bu yüzden 01.12'den beri smoke günlükleri hiç yüklenmiyordu. `include-hidden-files: true` eklendi.
- **Testlerin geçmesi yetmez:** Geçersiz girdi testlerinin hepsi ilk denemede geçti. Her durumun doğru nedenle reddedildiği tek tek kontrol edildi, ardından iki bilinçli bozma ile testlerin gerçek hataları yakaladığı gösterildi.
- **Migration sayısı:** Mevcut migration testi sürüm sayısını 1 olarak sabit yazmıştı; yeni migration ile kırıldı ve 2'ye güncellendi.
- **Şema hata mesajları İngilizce:** Mesajlar JSON Schema kütüphanesinden İngilizce geliyor ("şema:" önekiyle). Dosya ve alan yolu Türkçe bağlamla verildiği için geliştirici açısından anlaşılır. Bu mesajlar yalnızca katalog düzenleyen geliştiriciye görünüyor, kullanıcı arayüzünde görünmüyor.
- **Hata durumunda API başlamıyor:** Bu bilinçli bir seçim. Geçersiz katalogla eski veriyi göstermek, Explorer'da yanlış bilgi demek olurdu. Repodaki katalog CI'da doğrulandığı için bu durum yalnızca elle düzenlemede ortaya çıkar ve hata nedeni açıkça söylenir.

## Sonraki adım

Spike 02.02 — Model Explorer API: katalogu `GET /api/v1/models` ile filtrelerle (görev, dil, destek seviyesi, lisans/ticari kullanım, cihaz) sunmak.
