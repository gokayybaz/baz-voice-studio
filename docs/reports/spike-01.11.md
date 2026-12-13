# Spike 01.11 — Overview Dashboard Foundation

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- **Gerçek veri kaynakları:**
  - Sistem ve servis durumu, engine cihazı ve kaynak ölçümü 01.10'dan hazır.
  - Veritabanındaki `system_events` tablosu 01.05'ten beri API başlatma ve kapatma olaylarını kaydediyor, ama okuyan bir uç yoktu.
- **İstatistik kartları:** Ses profili, üretim ve model tabloları henüz yok (Phase 02–04). Bu kartlarda "0" yazmak ölçülmemiş bir değer olurdu; kartlar sayı göstermiyor, özelliğin hangi fazda geleceğini söylüyor (ADR-023).
- **Hızlı işlemler:** Şu an çalışan tek hedef Donanım İzleme. Hedefler elle listelenmiyor, sayfa kaydından türetiliyor.

## Yapılanlar

- **Sözleşme ve backend:** `GET /system/activity?limit=`:
  - En yeni sistem olaylarını döndürüyor (1–50, varsayılan 10).
  - `payload` dışarı verilmiyor.
  - Geçersiz `limit` → 400. Veritabanı hatası → 503; ham hata metni yanıta konmuyor.
- **Genel Bakış panosu** (`/`, iki dilde):
  - **Sistem:** API ve engine durumu, tercih edilen cihaz, servis kontrolleri (PostgreSQL, Redis, worker, engine).
  - **Kaynaklar:** CPU, bellek, disk, GPU. Canlı akışla güncelleniyor; GPU "Ölçülemiyor" ve nedeni.
  - **Son etkinlik:**
    - Olaylar koda göre çevriliyor; bilinmeyen kodda kayıttaki metin gösteriliyor.
    - Düzey rozeti ve göreli zaman ("3 dakika önce", 30 sn'de bir ilerliyor).
    - Boş ve hata durumları var.
  - **Hızlı işlemler:** yalnızca çalışan sayfalar (`isPageReady`).
  - **Kütüphane:** ses profilleri, üretimler, kurulu modeller; sayı yok, faz bilgisi var.
- **Sayfa kaydı:** `ACTIVE_PHASE` ve `isPageReady` eklendi. Genel Bakış artık yer tutucu değil.
- **Test yardımcıları:** Sistem test verileri ve sahte `EventSource` `src/test/system.tsx`'te toplandı.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Go testleri | 102/102 (`-race`). `/system/activity` sözleşme testleri: dolu liste, boş liste, `limit` iletimi, `payload`'ın sızmaması, geçersiz `limit` (0, 51, abc, -1) → 400, DB hatası → 503 |
| golangci-lint | 0 sorun |
| Web birim testleri | 260/260. Pano: durum, cihaz, servisler, kaynaklar (GPU için çubuk yok), etkinlik çevirisi, boş ve hata durumu, kütüphanede sayı yok, hızlı işlemler, API kapalıyken değer yok. Ayrıca `isPageReady` |
| Playwright | 21/21, 5 tur. Genel Bakış verileri, hızlı işlem gezinmesi, kütüphane, API kapalı durumu, axe (iki tema) |
| `make test` | Geçti |
| Canlı | `make setup` ile oluşan `.env` ile API + engine. `/system/activity` gerçek 8 olayı döndürdü; `limit=99` → 400. Engine `ok`, MPS |
| Tarayıcı (başsız Chromium, üretim derlemesi, gerçek API) | Koyu ve açık tema, Türkçe ve İngilizce, 375 px'te yatay taşma yok, konsol hatası yok |

## Spike sırasında bulunan sorunlar

1. **Olay kodu çevirisi:** next-intl, `api.started` anahtarındaki noktayı iç içe yol olarak okuyor; çeviri bulunamıyordu. Mesajlar `codes.api.started` biçiminde iç içe yazıldı.
2. **Durmuş göreli zaman:** "2 dakika önce", veri değişmedikçe güncellenmiyordu. Artık 30 sn'de bir ilerliyor.
3. **Boş Sistem kartı:** Kart, yanındaki Kaynaklar kartının yüksekliğine uzayıp boş kalıyordu. Servis kontrolleri listesi eklendi.
4. **Uygulama içi önizleme başlamadı:** Önizleme sunucusunun günlüğünde macOS'un Desktop klasörüne erişimi reddettiği görüldü (`getcwd: Operation not permitted`). Tarayıcı kontrolü, üretim derlemesi ve gerçek API ile başsız Chromium'da yapıldı.

## Kararlar

- ADR-023: Panoda yalnızca var olan veri; kütüphane kartlarında sayı yok; hızlı işlemler sayfa kaydından.

## Sonraki spike

01.12 — Phase 01 Closure: GitHub Actions CI (üç servis için lint, test, build), Playwright smoke, faz raporu.
