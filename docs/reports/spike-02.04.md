# Spike 02.04 — Hugging Face Hub metadata

**Durum:** Tamamlandı
**Tarih:** 2026-12-15
**Karar:** ADR-027

## Analiz

- **Sorun:** Katalog (ADR-008) her dosya için ad, boyut ve büyük dosyalarda SHA-256 içeriyor. 02.05'teki indirme bunlara güvenecek; ama bu değerlerin Hub'daki sabit revizyonla uyuştuğu hiç denetlenmedi. Elle yazılmış bir boyut ya da özet, indirmenin sonunda hata olarak çıkardı.
- **Hub'ın gerçek davranışı (canlı istekle ölçüldü):**
  - `GET /api/models/{owner}/{name}/revision/{sha}?blobs=true`: sha, gated (`false` / `"auto"` / `"manual"`), downloads, likes, lastModified, pipeline_tag, library_name, `cardData.license` (dize ya da liste), siblings (ad, boyut, LFS dosyalarında sha256).
  - Olmayan depo ile özel depo aynı yanıtı alıyor (401 "Invalid username or password."). Ayırt edilemiyor.
  - Olmayan revizyon: 404 + `X-Error-Code: RevisionNotFound`.
- **Sınırlar:** Hub doğruluk kaynağı değil (ADR-008). Uygulama Hub'a erişmeden de açılmalı. Token kullanılmıyor.

## Yapılanlar

- **Veritabanı:** `00003_model_hub_checks.sql` → `model_version_hub_checks` (sürüm başına bir satır). Son sonuç (durum, farklar, kontrol zamanı, kontrol edilen revizyon ve dosya listesi) ve son deneme (zaman + hata) ayrı. Bir kısıt, sonuç alanlarının birlikte boş ya da birlikte dolu olmasını zorunlu kılıyor. Sorgu `stale` alanını hesaplıyor: katalogdaki revizyon ya da dosya listesi kontrolden sonra değiştiyse sonuç eski.
- **`internal/hfhub`:** Hub istemcisi. Depo adı doğrulaması ve yol kaçışı, 8 MiB yanıt sınırı, 20 sn zaman aşımı, `User-Agent: baz-voice-studio/<sürüm>`. Hata eşlemesi: `ErrRevisionNotFound`, `ErrRepositoryUnavailable`, diğerleri HTTP kodu + mesaj. Hub istenenden farklı bir commit döndürürse hata.
- **`internal/registry/hubcheck.go`:** `CompareFiles` (eksik dosya, boyut farkı, iki tarafta da özet varsa SHA-256 farkı; Hub'daki fazla dosyalar sorun değil) ve `CheckHub`. Sürümler sırayla kontrol edilir. Tamamlanamayan kontrol önceki sonucu korur, yalnızca deneme zamanını ve hatayı (500 karakterle sınırlı) yazar.
- **API:** `POST /api/v1/models/{key}/hub-check` (eşzamanlı; yanıt güncel `ModelDetail`). `GET /models/{key}` artık her sürümde `hub` alanını döndürüyor: durum, `stale`, farklar, erişim, sayılar, Hub lisans etiketi ve `license_matches` (katalogdaki SPDX kimliğiyle; `LicenseRef-…` ve `other` karşılaştırılmıyor).
- **CLI:** `baz-server registry hub-check [anahtar]`. Anahtar verilmezse bütün etkin modeller. Fark ya da tamamlanmamış kontrol varsa çıkış kodu sıfırdan farklı.
- **Yapılandırma:** `BAZ_HF_ENDPOINT` (boşsa `https://huggingface.co`). `env.schema.json` ve `.env.example` güncellendi.
- **Arayüz:** Model ayrıntısında "Hugging Face" bölümü ve "Hugging Face ile karşılaştır" düğmesi; her etkin sürümde durum rozeti (Hub ile uyuşuyor / Hub ile uyuşmuyor / Revizyon bulunamadı / Depoya erişilemiyor / Kontrol edilmedi / Sonuç eski), açıklaması, son kontrol zamanı, farklar listesi, erişim (onay gerekiyorsa uyarı rengiyle), Hub lisans etiketi ve uyuşmazlık uyarısı, indirme, beğeni, son değişiklik, son denemenin hatası. Sonuç ayrıntı önbelleğine yazılıyor; ek istek yok.
- **Belgeler:** ADR-027, `registry/README.md` (katalog bakımcısı için 6. adım), backend ve veritabanı mimarisi, TD-007.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Go birim (`hfhub`) | ✔ Gerçek yanıttan kırpılmış örnek, revizyon/depo yok eşlemesi, farklı commit, bozuk depo adı, yanıt sınırı |
| Go DB (`registry`, `BAZ_REQUIRE_DB_TESTS=1`) | ✔ Yaşam döngüsü: verified → başarısız deneme önceki sonucu korur → mismatch → revision_not_found zenginleştirmeyi temizler → katalog revizyonu değişince eski → yeniden kontrol taze → yalnızca dosya listesi değişince eski; kaldırılmış sürümler atlanır |
| Go sözleşme (`internal/app`) | ✔ Ayrıntıda `hub` alanı, `POST` ucu (başarılı, 404, 503, denetleyici yokken uç yok) |
| Birim testleri (web) | 434/434 ✔. Yeni: Hugging Face bölümü 4 (kontrol edilmedi → karşılaştır → sonuç; farklar + erişim + lisans + son hata; eski sonuç; istek hatası), API istemcisi 1 |
| Playwright (taklit API) | 29/29 ✔. Yeni: karşılaştırma sonucu panelde + axe |
| Bozma testi: SHA-256 karşılaştırması devre dışı | 1 test kırıldı |
| Bozma testi: `stale` yok sayıldı | 1 test kırıldı |
| `make test` | ✔ (web, Go + golangci-lint 0 sorun, engine, sözleşmeler, test-repo) |
| `make test-integration` | ✔ (migration 1→3 ve geri; database, queue, registry, models) |
| `make smoke` | ✔ 6/6 (yeni: gerçek uç bir sonuç ya da kayıtlı bir hata üretiyor; sonuç varsa `verified`) |
| Canlı: `registry hub-check` | whisper-large-v3-turbo ve xtts-v2: ikisi de `verified` (gerçek Hub, 2026-12-15) |
| Canlı: Hub'a ulaşılamıyor (`BAZ_HF_ENDPOINT=http://127.0.0.1:1`) | `failed` + neden, çıkış kodu 1 |
| Tarayıcı (production build + gerçek API + gerçek Hub) | Whisper: "Hub ile uyuşuyor", erişim "Herkese açık", `mit`, indirme ve beğeni sayıları; konsol hatası yok |

## Sorunlar ve kararlar

- **Olmayan ve özel depo ayırt edilemiyor:** Hub ikisine de 401 veriyor. Tek durum (`repository_unavailable`) ve açıklaması bunu söylüyor; "depo silinmiş" diye kanıtsız bir iddia üretilmiyor.
- **Kontrol açılışta ya da CI'da çalışmıyor:** Açılışta çalışsa uygulama ağa bağımlı olurdu; CI'da çalışsa testler Hub'ın durumuna bağlı kalırdı. Smoke testi ağ yokken de geçecek biçimde yazıldı.
- **oapi-codegen sabit adları:** `HubCheckStatus` içindeki `verified`, `DeviceStatus` ile çakıştı ve üretilen adlar `DeviceStatusVerified` biçimine geçti; handler buna göre güncellendi. `HubGated` için `x-enum-varnames` kullanıldı.
- **Hata metni Türkçe:** `last_error` backend'in teknik metni; İngilizce arayüzde de Türkçe başlıyor (TD-007, TD-006 ile birlikte çözülecek).
- **Migration tablosu:** `database.md`'de 02.01'in `00002` satırı eksikti; bu spike'ta eklendi.

## Sonraki adım

Spike 02.05 — Download Manager (streaming, resume, pause, cancel).
