# Spike 01.10 — Health & System Monitoring

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- **Neler ölçülebiliyor (macOS, M4 Pro):**
  - CPU, bellek, takas ve disk gopsutil ile yetkisiz okunabiliyor.
  - Bellek baskısı `sysctl kern.memorystatus_vm_pressure_level` ile okunabiliyor (1 normal, 2 uyarı, 4 kritik).
  - GPU kullanımı yalnızca `powermetrics` ile, yani yönetici yetkisiyle okunabiliyor. BAZ bu yetkiyi istemiyor; GPU kullanımı "Ölçülemiyor" olarak, nedeniyle gösteriliyor.
- **CPU kullanımı** iki ölçüm arasındaki farktan hesaplanıyor. İlk ölçümde değer yok; sıfır yerine `null` + neden dönüyor.
- **Tek örnekleyici:** Her istemci için ayrı ölçüm yapmak yerine API 2 sn'de bir ölçüyor. HTTP ve SSE aynı son değeri paylaşıyor.

## Yapılanlar

- **Sözleşme:** `GET /system/resources`, `GET /system/engine`, `GET /events` (`text/event-stream`) ve şemaları `contracts/openapi.yaml`'a eklendi. Go ve TypeScript tipleri üretildi.
- **Backend:**
  - `internal/sysmon`: örnekleyici, gopsutil kaynağı, macOS bellek baskısı, platforma göre GPU nedeni.
  - `/system/resources`: son ölçüm; ilk ölçümden önce 503 `SERVICE_UNAVAILABLE`.
  - `/system/engine`: engine sürümü, tercih edilen cihaz, backend'ler (kullanılamayanlar nedeniyle) ve donanım.
    - Engine kapalı, token yok ya da token reddedilmişse de 200 döner; `status` nedeni söyler.
    - Ham hata metni yanıta konmaz.
  - `/events`:
    - Bağlanınca son ölçüm gönderiliyor, ardından her yeni ölçüm.
    - Redis olay veriyolundaki olaylar aynı akışa aktarılıyor; Redis yoksa akış yalnızca ölçümlerle sürüyor.
    - 15 sn'de bir canlı tutma satırı gidiyor.
    - Sunucu kapanırken açık akışlar kapanıyor.
- **Frontend:**
  - TanStack Query (5.108.7) eklendi. Uygulamada tek `EventSource` var ve canlı ölçümleri sorgu önbelleğine yazıyor; akış koparsa 10 sn'lik yoklama devreye giriyor.
  - **Donanım İzleme** (`/system/hardware`) iki dilde:
    - İşlemci: kullanım, çekirdekler, yük ortalaması.
    - Bellek: kullanım, kullanılabilir, takas, bellek baskısı.
    - Disk.
    - GPU: ölçülemiyorsa nedeniyle.
    - Servis kontrolleri ve gecikmeleri.
    - AI engine cihazları.
    - "Canlı" göstergesi ve son ölçüm saati.
  - **Kenar çubuğu durum alanı:** sistem durumu, tercih edilen cihaz (MPS), RAM yüzdesi. Donanım İzleme'ye bağlanıyor; daraltılınca nokta + ipucu oluyor.
  - API'ye ulaşılamıyorsa sayfa hata ve "Tekrar dene" gösteriyor, kenar çubuğu yalnızca "API'ye ulaşılamıyor" yazıyor.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Go testleri | 100/100 (`-race`): sahte kaynakla ölçüm (ilk CPU `null`, 0–100 sınırı, bellek hesabı, disk hatası, abonelik), gerçek makinede ölçüm, bellek baskısı eşlemesi, engine hata eşlemeleri |
| Sözleşme testleri | `/system/resources` (200 ve 503), `/system/engine` (ok, not_configured, unreachable) ve SSE olaylarının verisi `openapi.yaml` şemalarıyla doğrulandı |
| SSE testleri | İlk ölçüm, yeni ölçüm, veriyolu olayı iletimi, Redis yokken akış, kapanışta akışın kapanması |
| Kapanış testinin işe yaradığı | Akışın kapanma sinyali kaldırılınca test kırıldı, geri gelince geçti |
| golangci-lint | 0 sorun |
| Web birim testleri | 227/227: Donanım İzleme (ölçülen değerler, GPU ölçülemiyor, servisler, engine, hata, SSE güncellemesi), kenar çubuğu, biçimlendiriciler |
| Playwright | 18/18, üst üste 3 çalıştırma. API, sözleşme tipleriyle yazılmış örneklerle taklit ediliyor. Kapsam: Donanım İzleme, kenar çubuğu, SSE isteği, API kapalı durumu, axe (iki tema) |
| `make test` | Geçti |
| Canlı (M4 Pro) | Yanıtlar: CPU %14,3 · bellek %68,2 · baskı normal · disk %76,5 · GPU `null` + neden. Engine `ok`, tercih MPS; MLX ve CPU var, CUDA yok ("macOS'ta CUDA desteklenmez"). SSE 2 sn'de bir ölçüm gönderdi |
| Tarayıcı | Koyu ve açık tema, Türkçe ve İngilizce. "Son ölçüm" saati canlı güncelleniyor. API durdurulunca hata ve "API'ye ulaşılamıyor", API dönünce kendiliğinden "Canlı". Konsol hatası yok |

## Spike sırasında bulunan hatalar

1. **Eski değerin güncel gibi gösterilmesi:** API oturum ortasında durunca kenar çubuğu "API'ye ulaşılamıyor · MPS · RAM 72,8%" yazıyordu; değerler son bilinenlerdi. Tarayıcıda görüldü.
   - Düzeltme: API'ye ulaşılamıyorsa ayrıntılar gizleniyor.
   - Test eklendi; düzeltme geri alınınca test kırılıyor.
2. **Hidrasyon uyuşmazlığı (yalnızca `/system/hardware`):** Playwright'ta 4 denemede 4 kez görüldü.
   - Nedeni: sayfa içeriği kabuktan sonra hidrasyona giriyor; o arada kenar çubuğunun sorguları önbelleği dolduruyor.
   - Düzeltme: veri bağımlı arayüz bileşen bağlandıktan sonra çiziliyor.
3. **gosec G115:** Bayt değerleri `uint64 → int64` dönüşümünde taşabilirdi. Artık taşma yerine üst sınırda kalıyor.
4. **Engine başlamadı:** `.env` olmadığı için `BAZ_ENGINE_TOKEN` yoktu. API bunu doğru biçimde `not_configured` olarak raporladı. Canlı doğrulama için iki sürece oturuma özel geçici bir token verildi; repoya `.env` yazılmadı.

## Kararlar

- ADR-022: tek örnekleyici, `null` + neden politikası, SSE tasarımı, engine durumu.
- TD-006: ölçülemezlik nedenleri İngilizce arayüzde de Türkçe (neden kodu + istemci çevirisi, Phase 02).
- macOS'ta GPU kullanımı ölçülmüyor: yönetici yetkisi istemek yerine bilinçli olarak "Ölçülemiyor".

## Bilinen sınırlar

- Disk, API'nin çalışma dizininin bulunduğu dosya sisteminden ölçülüyor. Model ve ses dizinleri tanımlanınca (Phase 02) onların diski ölçülecek.
- Linux/NVIDIA'da bellek baskısı ve GPU kullanımı henüz ölçülmüyor ("henüz ölçülmüyor" nedeniyle dönüyor).

## Sonraki spike

01.11 — Overview Dashboard Foundation: dashboard düzeni, gerçek boş durumlu istatistik kartları, sistem kaynakları widget'ı, yalnızca çalışan hedeflere giden hızlı işlemler.
