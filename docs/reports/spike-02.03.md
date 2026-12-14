# Spike 02.03 — Model Explorer UI

**Durum:** Tamamlandı
**Tarih:** 2026-12-14 – 2026-12-15
**Karar:** ADR-026

## Analiz

- **Neye dayanıyor:** 02.02'deki `GET /models` ve `GET /models/{key}`. Tipler sözleşmeden üretiliyor; sözleşme değişmedi.
- **Dürüstlük gereği:** Katalogdaki iki modelin de bütün cihazları `untested`. Arayüz bir modeli "uyumlu" gibi gösterirse kanıtsız bir iddia üretir. Lisans da aynı ağırlıkta: XTTS-v2 ticari kullanıma izin vermiyor ve bu, model seçilmeden önce görünmeli.
- **Sayfa hazırlığı modeli:** `isPageReady` faz numarasına bakıyordu. `ACTIVE_PHASE` 2 yapılınca Phase 02'nin henüz yapılmamış sayfaları (Kurulu Modeller, İş Kuyruğu, Ayarlar) da "hazır" sayılacaktı.

## Yapılanlar

- **API istemcisi:** `fetchModels` ve `fetchModel`. Liste parametreleri sözleşmedeki gibi virgülle ayrılmış tek parametre (`explode: false`); openapi-fetch varsayılanı tekrar eden parametreydi ve API bunu 400 ile reddederdi.
- **`src/features/models/`:**
  - `filters.ts`: adres ↔ filtre dönüşümü. Geçersiz değer ve bağımlı parametresi eksik değer atılır.
  - `summary.ts`: sürümler arasında en güçlü Türkçe destek seviyesi ve cihaz durumu, katalogdaki diller, dil adları (`Intl.DisplayNames`).
  - `badges.tsx`, `model-card.tsx`, `model-detail.tsx`, `model-explorer.tsx`, `queries.ts`.
- **Sayfa:** `/models/explore` başlığı statik; filtre bölümü `Suspense` içinde istemcide çiziliyor.
- **Filtreler:** arama (300 ms duraksama ile), görev, dil + "yalnızca resmi destek", cihaz + "test edilmemişleri de göster", ticari kullanım. Hepsi ve seçili model adres çubuğunda.
- **Kart:** ticari kullanım, Türkçe destek seviyesi (ya da "Türkçe yok"), "BAZ'da test edilmedi" ya da "Doğrulandı: …", "Yazara göre: …", uzak kod uyarısı, lisans adı, dil sayısı, indirme boyutu.
- **Ayrıntı (sağ panel):** açıklama, model sayfası, lisans + metni + iddianın kaynağı ve kontrol tarihi; her sürüm için çalışma ortamı, depo ve commit (Hugging Face'te o commit'e bağlantı), parametre sayısı, indirme boyutu, uzak kod, yetenekler, dört cihazın durumu ve anlamı, diller ve destek seviyeleri (kaynağıyla), dosyalar ve SHA-256; kaldırılmış sürümler etkinlerin ardından işaretli; katalog dosyası ve son eşitleme zamanı.
- **Durumlar:** yükleniyor (iskelet), boş (katalog boş / eşleşme yok / cihaz için kanıt yok — üç ayrı açıklama), hata (mesaj + istek kimliği + tekrar dene; olmayan modelde tekrar dene yok), başarılı. Filtre değişirken önceki sonuç soluk olarak kalır.
- **Gezinme:** `ACTIVE_PHASE = 2`; Model Kaşifi `ready: true`. Kurulu Modeller (02.07), Model Yöneticisi (02.08) ve İş Kuyruğu (02.11) yer tutucuları spike numarasını gösteriyor. Model Kaşifi Genel Bakış'taki hızlı işlemlere eklendi.
- **Çeviriler:** `models.*` (tr/en).

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Birim testleri (web) | 395/395 ✔. Yeni: filtre dönüşümü 15, özetler 8, Model Kaşifi 13, API istemcisi 3 |
| Model Kaşifi bileşen testleri | Kart etiketleri (3 model), filtre → adres → API, dil seçenekleri ve bağımlı parametre, cihaz boş durumu + test edilmemişleri göster, arama duraksaması, adresten açılış, ayrıntı içeriği, kaldırılmış sürüm sırası, 404, boş katalog, API hatası + tekrar dene, İngilizce |
| Playwright (taklit API) | 28/28 ✔. Yeni 6: liste, filtreler + adres + yenileme, panel + paylaşılan bağlantı, axe WCAG 2.2 AA (koyu ve açık, panel açık), mobil (taşma yok, çekmece, axe), API kapalı |
| Bozma testi: cihaz varsayılanına `untested` eklendi | 2 test kırıldı |
| Bozma testi: liste parametreleri tekrar eden biçime döndü | 1 test kırıldı |
| `make test` | ✔ (web, Go, engine, sözleşmeler, test-repo) |
| `make smoke` | ✔ 5/5 (yeni: Model Kaşifi gerçek katalog, ayrıntıda commit, `device=mps` boş durumu) |
| Tarayıcı (production build + gerçek API) | Liste, XTTS-v2 ayrıntısı (sabit sağ panel, 1440 px), `device=mps` açıklaması, "Test edilmemişleri de göster" → 2 model; konsol hatası yok |

## Sorunlar ve kararlar

- **openapi-fetch dizi biçimi:** Varsayılan `device_status=a&device_status=b` gönderiyordu; API "en fazla bir kez" diye 400 verirdi. İstek başına `querySerializer` ile sözleşmedeki biçime çekildi; bir test bunu sınıyor.
- **Çeviri testi ve ICU çoğul biçimi:** Yer tutucu karşılaştırma testi `=0 {Model yok}` içindeki "Model" sözcüğünü yer tutucu sandı. Türkçede çoğul eki olmadığından metin `{count, number} model` yapıldı; İngilizce `{count, plural, …}` kaldı.
- **Panel açıkken liste erişilebilirlik ağacından çıkıyor:** Dar ekranda çekmece modal; testler kartları erişilebilirlik rolüyle değil DOM'dan sayıyor.
- **Geliştirme önizlemesi açılmadı:** Uygulamanın önizleme aracı proje klasörüne erişemedi (macOS dizin izni). Tarayıcı kontrolü production build (`next start`) üzerinde yapıldı.
- **Ayarlar sayfasının spike'ı yok:** Phase 02'ye alınmıştı (TD-005), ama taslak spike listesinde yeri yok. Yer tutucu "Phase 02" diyor; planlanması gerekiyor (Açık Riskler'e eklendi).

## Sonraki adım

Spike 02.04 — Hugging Face Hub metadata entegrasyonu.
