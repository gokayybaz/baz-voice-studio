# Spike 02.06 — Checksum doğrulama + lisans onayı

**Durum:** Tamamlandı
**Tarih:** 2026-12-15
**Karar:** ADR-029

## Analiz

- **Neye dayanıyor:** 02.01 kataloğu (10 MiB'tan büyük her dosya için SHA-256, lisans kimliği ve ticari kullanım bilgisi), 02.05 indiricisi (görev, dizin kilidi, koşullu ilerleme yazımı, duraklat/devam).
- **Zorluklar:**
  - Doğrulama yeni bir durum (`verifying`): duraklatma, iptal, kapanış ve çökme sonrası toparlama bu durumda da çalışmalı.
  - Durum geçişi (iniyor → doğrulanıyor) ile saniyelik ilerleme yazımı yarışırsa worker kendi indirmesini "duraklatıldı" sanıp durabilir.
  - 02.05'te doğrulamadan tamamlanmış indirmeler var (Whisper, 1,6 GB): yeniden indirmeden doğrulanabilmeli.
  - Lisans kabulü hangi işlemleri kapsamalı; katalogdaki lisans değişirse ne olur.
- **Kapsam sınırı:** Kurulum (izole ortam, kuruluma taşıma) 02.07'de. Erişim kısıtlı depolar için token desteği yok.

## Yapılanlar

- **Veritabanı:** `00005_download_verification_and_licenses.sql`. `model_downloads`'a `verifying` durumu, `bytes_verified`, `verified_at` (yalnızca tamamlanmışta). Görünüm yeni sütunlar için yeniden kuruldu. `model_license_acceptances`: model ve lisans kimliği başına kabul, kabul anındaki lisans adı ve adresiyle.
- **İndirici (`internal/download`):**
  - Bütün baytlar inince `BeginVerification`; SHA-256'sı olan her dosya okunur (`verify.go`), ilerleme `bytes_verified`'a yazılır.
  - Uyuşmayan dosya silinir; kalıcı hata, nedeninde dosya adı ve beklenen/bulunan özetin başı. Kayıttaki bayt sayısı diskteki duruma düşürülür. "Yeniden dene" yalnızca silinen dosyayı indirip doğrulamayı tekrarlar.
  - Durum geçişi ve ilerleme yazımı aynı kilidi tutar; doğrulamada duraklatılınca indirilen bayt sayısının üzerine doğrulanan yazılmaz.
  - Yarıda kalan doğrulama yeniden başlayan görevde baştan yapılır; sahipsiz kalan `verifying` satırları açılışta duraklatılır.
- **Servis:** Başlatma ve devam lisans kabulü ister (`ErrLicenseNotAccepted`). `Verify`: tamamlanmış indirmeyi yeniden kuyruğa alır.
- **API:** `PUT/DELETE /models/{key}/license-acceptance`, `POST /downloads/{id}/verify`, 409 `LICENSE_NOT_ACCEPTED`. Model ayrıntısında `license_acceptance`; indirmede `files_hashed`, `bytes_to_verify`, `bytes_verified`, `verified_at`.
- **Arayüz:**
  - Lisans onay penceresi: lisans adı ve kimliği, ticari kullanım rozeti, kapalı ya da belirsizse uyarı, lisans metni bağlantısı, işaretlenmeden onaylanamayan kutu. "Kabul et ve indir" / "Kabul et ve devam et".
  - Lisans bloğunda kabul tarihi ve "Kabulü geri al".
  - "Doğrulanıyor": okunan bayt, okuma hızı, doğrulanan dosya; duraklatılabilir.
  - "Doğrulandı": kaç dosyanın özetle, kaçının boyutla denetlendiği. "Doğrulanmadı" (02.05'ten kalan) ve "Doğrula" düğmesi.
- **Belgeler:** ADR-029; veritabanı, backend ve altyapı mimarisi.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Go DB (`download`, yarış denetimiyle, 3 tekrar) | ✔ Tamamlanınca `verified_at` ve doğrulanan bayt; bozulan dosya yeniden doğrulamada yakalanır, silinir, kayıttaki bayt düşer, devamda yalnızca o dosya iner (1 istek) ve doğrulama geçer; katalog özeti farklıysa tek istekte başarısız; doğrulamada duraklatma ve devam (yeni istek yok); yarıda kalan doğrulama; lisans: kabulsüz başlatma kayıt açmaz, geri alınan kabulle devam yok, lisans kimliği değişince eski kabul geçmez, kaldırılmış modelin lisansı kabul edilmez; toparlama `verifying` satırını da duraklatır |
| Go sözleşme (`internal/app`) | ✔ Doğrulama ucu, lisans kabul/geri alma (kabul yokken de 204, olmayan model 404, kaldırılmış 409, iç hata sızmaz), `LICENSE_NOT_ACCEPTED` kodu, ayrıntıda kabul |
| Birim testleri (web) | 508/508 ✔. Yeni: doğrulanıyor görünümü, doğrulanmamış + Doğrula, doğrulandı özeti, lisans penceresi (kutu, bağlantı, sıra: önce kabul sonra indirme), ticari kullanım uyarısı + vazgeç, devamda lisans, kabulü geri alma |
| Playwright (taklit API) | 30/30 ✔. İndirme testi lisans penceresinden geçiyor (uyarı, kapalı onay, axe); 5 tekrar kararlı |
| Bozma testleri | 4/4 yakalandı: doğrulamada duraklatma koruması, özet karşılaştırması, başlatmada ve devamda lisans kontrolü |
| `make test`, `make test-integration` (migration 1→5 ve geri), `make db-check`, `make contracts-check` | ✔ |
| `make smoke` | ✔ 7/7 (yeni: kabulsüz 409 `LICENSE_NOT_ACCEPTED` → kabul → başlat → duraklat → iptal → kabulü geri al) |
| Canlı: Whisper (02.05'ten kalan) | Arayüzden "Doğrula": 1,6 GB'lık `model.safetensors` bir saniyenin altında okundu, özet katalogla uyuştu → "Doğrulandı" |
| Canlı: XTTS-v2 | Lisans penceresi (ticari kullanım uyarısı) → kabul → gerçek Hub'dan 2,1 GB, 3 dk 27 sn'de indi ve 4 dosyanın SHA-256'sı (2,09 GB) doğrulandı; ardından arayüzden silindi. Konsolda hata yok |

## Sorunlar ve kararlar

- **Kısa doğrulamada sayaç yazılmıyordu:** Doğrulama bir ilerleme aralığından (1 sn) kısa sürünce `bytes_verified` 0 kalıyordu. Testte yakalandı; tamamlama sorgusu son değeri de yazıyor.
- **Geçiş ile yazım yarışı:** Worker durumu "doğrulanıyor"a geçirirken izleyici aynı anda eski durumla ilerleme yazarsa satır dönmez ve indirme kendini durdurur. Geçiş ve yazım aynı kilidi tutuyor; doğrulamada duraklatma testi test kancasıyla (`beforeVerify`) bu yolu sınıyor.
- **Otomatik yeniden indirme yok:** Özet farkında dosya bir kez yeniden indirilebilirdi; ama aynı fark büyük olasılıkla katalog hatası, sessizce gigabaytlarca tekrar indirmek yerine kullanıcı nedeni görüp "Yeniden dene"yi seçiyor.
- **MIT dahil her lisans onay istiyor:** Ticari kullanıma açık lisansın da koşulları (atıf) var; tutarlılık için her model en az bir kez soruluyor. Pencere ticari kullanıma açık lisansta uyarı yerine düz bilgi gösteriyor.
- **Smoke ile dev veritabanı:** Smoke testi XTTS indirmesini gerçek yığında başlattığı için tamamlanmış XTTS indirmesi kalırsa çakışır; canlı denemeden sonra silindi. Whisper indirmesi (doğrulanmış) 02.07 için yerinde.

## Sonraki adım

Spike 02.07 — İzole runtime ortamı (uv venv) + Installation Manager.
