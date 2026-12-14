# Spike 02.05 — Download Manager

**Durum:** Tamamlandı
**Tarih:** 2026-12-15
**Karar:** ADR-028

## Analiz

- **Neye dayanıyor:** 02.01 kataloğu (sabit commit, dosya listesi, boyutlar), 02.04 Hub istemcisi (adres ayarı), 01.x Asynq kuyruğu ve Redis olay yolu, SSE akışı.
- **Zorluklar:**
  - Dosyalar gigabayt boyutunda; bağlantı kopabilir, uygulama arada kapanabilir.
  - Worker ayrı bir süreç olabilir: duraklatma ve iptal süreçler arası çalışmalı.
  - Hızlı duraklat → devam iki denemenin aynı kısmi dosyaya yazmasına yol açabilir.
  - Katalogdaki boyut yanlışsa saatlerce yanlış bayt indirilmemeli.
- **Kapsam sınırı:** SHA-256 doğrulaması, lisans onayı ve kuruluma taşıma 02.06'da. Bu spike'ta "İndirildi" yalnızca bütün baytların indiği ve boyutların uyuştuğu anlamına geliyor; arayüz bunu açıkça yazıyor.

## Yapılanlar

- **Veritabanı:** `00004_model_downloads.sql` → `model_downloads` + `model_downloads_view`. Durum, deneme sayacı, oluşturulduğu andaki revizyon ve dosya listesi, bayt ilerlemesi, hız, inen dosya, hata. Sürüm başına tek iptal edilmemiş indirme (kısmi tekil indeks). Kısıtlar: tamamlanan indirmede `bytes_done = bytes_total`; bitiş zamanı yalnızca tamamlanan ve iptal edilende.
- **`internal/storage`:** Veri kökü (`BAZ_DATA_DIR`, boşsa depo kökündeki `baz-data/`). Güvenli yol birleştirme: mutlak yol, `..`, boş parça ve kök dışına bağlanan symlink reddedilir. Boş disk alanı.
- **`internal/download`:**
  - `fetchFile`: `.part` dosyasından Range ile devam; 206'nın başlangıç ve toplamı denetlenir; Range yok sayılırsa baştan. Bildirilen boyut katalogdan farklıysa bayt yazılmadan kalıcı hata; fazla bayt gelirse dosya atılır. 401/403/404 kalıcı; ağ ve 5xx geçici.
  - `Runner`: görev başlangıcında durum `downloading`; saniyede bir koşullu ilerleme yazımı (satır dönmezse duraklatıldı/iptal edildi → durur); 60 sn veri gelmezse istek iptal edilip yeniden denenir; dosya başına 3 deneme; disk alanı kontrolü (kalan × 1,1); indirme dizininde `flock` kilidi; duraklatılınca diskteki son bayt sayısı yazılır.
  - `Service`: başlat (409: zaten var, 404: sürüm yok/etkin değil), duraklat, devam (deneme artar), iptal (dosyalar silinir, kayıt geçmişte), sil (tamamlanmış/iptal edilmiş). Kuyruğa eklenemezse kayıt "başarısız" olur ve devam ettirilebilir.
  - Asynq görevi `model:download` (kimlik `download:<id>:<deneme>`, 48 sa zaman aşımı, yeniden deneme runner içinde). `Recover`: worker açılışında sahipsiz "iniyor" kayıtları nedeniyle duraklatılır, "sırada" olanlar yeniden kuyruğa eklenir.
- **API:** `POST /models/{key}/versions/{version}/download` (202), `GET /downloads[?include_cancelled]`, `GET/DELETE /downloads/{id}`, `POST /downloads/{id}/pause|resume|cancel`. Model ayrıntısında her sürümün güncel indirmesi (`download`). Her değişiklik `model.download.updated` olayı olarak SSE'ye gider.
- **CLI:** `baz-server downloads` (iptal edilenler dahil liste).
- **Arayüz:** Model ayrıntısında her etkin sürüm için "İndirme" bölümü:
  - İndirme yokken: boyutuyla "İndir" düğmesi ve ne yapılacağının açıklaması.
  - Sürerken: ilerleme çubuğu, bayt, yüzde, hız, kalan süre, inen dosya; Duraklat.
  - Duraklatılmış/başarısızken: neden; Devam et / Yeniden dene.
  - İptal ve silme onay penceresiyle.
  - Tamamlanınca: "İndirildi" ve SHA-256'nın henüz doğrulanmadığı.
  - Canlı güncelleme SSE ile; sıra dışı gelen eski olay yenisinin üzerine yazmaz.
- **Belgeler:** ADR-028; veritabanı, backend ve altyapı mimarisi; `backend/README.md` değişken tablosu (`BAZ_DATA_DIR`, `BAZ_HF_ENDPOINT`); TD-007 genişletildi.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Go birim (`storage`, `download`) | ✔ Yol kaçışları ve symlink; Range ile devam; Range yok sayılınca baştan; boyut farkı, yanlış Content-Length, 401, 404 kalıcı, 503 geçici; bağlantı kopunca baytlar korunur ve devam eder |
| Go DB (`download`, yarış denetimiyle) | ✔ Tamamlama + içerik + silme + yeniden başlatma; duraklat → `.part` korunur, kayıttaki bayt diskle aynı → eski deneme etkisiz → devam Range ile → içerik doğru; iptal dizini siler; boyut farkı tek istekte başarısız + devam; 503 ve duran bağlantı yeniden denenir; disk yetersiz; kuyruk yok → başarısız + devam; toparlama |
| Go sözleşme (`internal/app`) | ✔ Bütün indirme uçları sözleşmeye karşı; hata eşlemesi (404/409/503, iç hata sızmaz); ayrıntıda `download` |
| Birim testleri (web) | 477/477 ✔. Yeni: indirme bölümü 7 (başlat, ilerleme + hız + kalan süre, duraklat, başarısız + yeniden dene, iptal onayı, tamamlanan + silme, hata, SSE), önbellek güncelleme 1 |
| Playwright (taklit API) | 30/30 ✔. Yeni: başlat → duraklat → yenile → iptal onayı + axe (5 tekrar kararlı) |
| Bozma testi: Range başlığı gönderilmedi | 2 test kırıldı |
| Bozma testi: duraklatılmışken hız gösterildi | 1 test kırıldı (ilk denemede yakalanmadı; test sıkılaştırıldı) |
| `make test` | ✔ (web, Go + golangci-lint 0 sorun, engine, sözleşmeler, test-repo) |
| `make test-integration` | ✔ (migration 1→4 ve geri; database, queue, registry, models, download) |
| `make db-check`, `make contracts-check` | ✔ |
| `make smoke` | ✔ 7/7 (yeni: gerçek yığında başlat → ikinci başlatma 409 → duraklat → iptal → listeler ve ayrıntı) |
| Canlı: Whisper large-v3-turbo (1,6 GB) | Gerçek Hub'dan ~8–10 MB/sn; ortada duraklatıldı (`.part` sabit kaldı), devam ettirildi, 2 dk 34 sn'de tamamlandı. 11 dosyanın boyutu katalogla, `model.safetensors`'ın SHA-256'sı katalogla birebir uyuştu |
| Canlı: kapanış sırasında indirme | API SIGTERM ile kapatıldı (39 MB'ta), yeniden açılınca indirme kendiliğinden sürdü; sonra iptal edildi, dizin silindi |
| Tarayıcı (production build + gerçek API + gerçek Hub) | Tamamlanan Whisper bölümü; XTTS-v2 arayüzden başlatıldı, ilerleme ve hız sayfa yenilenmeden güncellendi, duraklatıldı, onay penceresiyle iptal edildi |

## Sorunlar ve kararlar

- **Radix `Progress` değeri iletilmiyordu:** Ortak bileşen `value`'yu yalnızca görsel için kullanıyordu; ilerleme çubukları ekran okuyuculara hiç bildirilmiyordu. Düzeltildi; Donanım İzleme çubukları da etkilendi.
- **Duraklatılan kayıttaki bayt sayısı:** Son ilerleme yazımından sonra inen baytlar kayda geçmiyordu (canlıda 124,9 MB gösterirken diskte 137 MB). Worker artık durduğunda diskteki değeri yazıyor; test kayıt ile dosya boyutunun eşitliğini sınıyor.
- **İki deneme aynı dosyaya:** Duraklatıp bir saniye içinde devam ettirmek, eski görev durmadan yenisinin başlamasına yol açabiliyordu. Deneme sayacı (eski deneme yazamaz) ve dizin kilidi (`flock`) birlikte çözüyor.
- **Axe ve açılış animasyonu:** Onay penceresi açılırken axe yarı saydam rengi ölçüp kontrast ihlali bildirdi (gerçek renkler `contrast.test.ts`'te ölçülü). Test, animasyon bitince denetliyor.
- **TanStack bildirimleri:** Önbellek güncellemesi bir sonraki tikte çizime yansıyor; SSE testi `waitFor` ile bekliyor.
- **Erişim kısıtlı depolar:** Token desteği yok; 401/403 açık bir nedenle duruyor. `HF_TOKEN` planlı değişken olarak kaldı.
- **Tamamlanan Whisper indirmesi yerinde bırakıldı:** `baz-data/models/downloads/01a276eb-…` (1,6 GB, git dışı). 02.06'nın doğrulama adımı için gerçek veri; arayüzdeki "Dosyaları sil" ile silinebilir.

## Sonraki adım

Spike 02.06 — Checksum doğrulama + lisans onayı.
