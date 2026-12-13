# Spike 01.09 — Application Shell

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- **Dil adresleri:** Belgedeki sayfa haritası öneksiz adresler kullanıyor (`/models/explore`). next-intl'in `as-needed` modu Türkçeyi öneksiz, İngilizceyi `/en` önekli tutarak bunu koruyor.
- **`cacheComponents` ile next-intl:** İlk build başarısız oldu. next-intl'in sağlayıcısı, `setRequestLocale` kullanılsa bile istek başlığını okuyordu. next-intl bu API'yi eskimiş sayıyor ve `next/root-params`'a geçişi öneriyor. Geçişle tüm sabit sayfalar statik üretilebildi.
- **`[id]` içeren adresler:** Kabuktaki adres okuyan bileşenler (etkin menü, konum, dil seçici) bu sayfaların ön üretimini engelliyordu. `<Suspense>` içine alındılar.
- **Ayarlar sayfası:** Sayfa haritasında Phase 01'de görünüyordu, ama backend ayar uçları gerektiriyor ve Phase 01'de buna ayrılmış bir spike yok. Phase 02'ye alındı; dil ve tema şimdilik üst çubuktan değiştiriliyor.

## Yapılanlar

- **Kenar çubuğu:** Beş grup, 19 sayfa. 240 px; daraltılınca 64 px, yalnızca simgeler ve ipuçları. Daraltma tercihi kalıcı. 1024 px altında soldan açılan çekmece; sayfa seçilince kapanıyor.
- **Üst çubuk:** Mobil menü, konum (grup / sayfa), sağ panel düğmesi (yalnızca sayfada panel varsa), dil seçici, tema düğmesi.
  - Arama, bildirimler ve aktif model eklenmedi: arkalarında çalışan bir özellik yok, işlevsiz düğme gösterilmez.
- **Sağ panel (inspector):** Sayfa `<InspectorPanel>` render edince düğme beliriyor. Masaüstünde sağda sabit, dar ekranda tam ekran çekmece. Sayfadan ayrılınca kapanıyor. Henüz kullanan bir sayfa yok.
- **Dil:** next-intl; tüm kabuk ve sayfa metinleri `tr.json` / `en.json`'da. Anahtarlar `tr.json`'dan tipleniyor. shadcn'in sabit İngilizce "Close" etiketi çevrilebilir yapıldı.
- **Sayfalar:**
  - Sayfa haritasındaki 21 adres oluşturuldu; Ses Editörü için ayrıca `/audio/editor` adresi eklendi.
  - Fazı gelmemiş sayfalar başlık, açıklama ve "Geliştirme aşamasında · Phase NN" gösteriyor; düğme ya da sahte veri yok.
  - Faz bilgisinin tek kaynağı `nav.ts`.
- **Diğer:** Yerelleştirilmiş 404 (kabuk içinde), "İçeriğe geç" bağlantısı, sürüm numarası `package.json`'dan.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Birim testleri | 154/154: çeviri eşliği, yer tutucular, etkin öğe eşleştirme, her menü öğesinin route dosyası, kabuk bileşenleri |
| Playwright | 14/14, üst üste 3 çalıştırma |
| Playwright kapsamı | Her menü sayfası (başlık, adres, `aria-current`), detay sayfası, 404, dil geçişi ve geri dönüş, İngilizce tarayıcıda Türkçe varsayılan, daraltma kalıcılığı, tema, klavye, mobil çekmece, yatay taşma, axe WCAG 2.2 AA (iki tema, masaüstü ve mobil), her testte konsol hatası yok |
| Konsol kuralının işe yaradığı | Tema düzeltmesi geri alınınca hidrasyon testi kırıldı, düzeltme geri gelince geçti |
| Build | 75 sayfa; sabit adresler statik, `[id]` adresleri kısmi ön üretimli |
| `make test` | Geçti |
| Tarayıcı | Koyu/açık tema, daraltılmış kenar çubuğu, İngilizce detay sayfası, 375 px mobil çekmece; konsol hatası yok |

## Spike sırasında bulunan hatalar

1. **Varsayılan dile geri dönüşte yanlış adres:** Adres `/tr/tts` olarak kalıyordu.
   - Sunucu doğru yönlendiriyordu (307 → `/tts`), ama istemci yönlendiricisi statik sayfayı önbellekten açıyordu.
   - Düzeltme: dil seçici hedef adresi kendisi hesaplıyor.
2. **Hidrasyon uyuşmazlığı:** Açık tema kayıtlıyken yenilemede tema düğmesi ve bildirim bileşeni sunucuyla farklı çiziliyordu. Playwright bunu kaçırmıştı; tarayıcıda görüldü.
   - Düzeltme: hidrasyon bitene kadar sunucuyla aynı çiziliyor.
   - Uçtan uca testlere her testte konsol hatası kontrolü eklendi.
3. **Detay sayfalarının başlığı:** `generateMetadata` adres parametresini okuyordu ve ön yüklemeyi engelliyordu. Artık dili kök segmentten okuyor.

## Kararlar

- ADR-021: dil adresleri, `next/root-params`, kabuk durumu.
- TD-005: dil tercihi kalıcı değil (Ayarlar ile, Phase 02).
- Playwright'ın tarayıcısı (Chrome Headless Shell 160) resmi Playwright sunucusundan indirildi; yalnızca yerel önbellekte, repoda değil.

## Sonraki spike

01.10 — Health & System Monitoring: gerçek sistem ölçümleri, `/system/resources`, SSE olayları, Donanım İzleme sayfası, kenar çubuğu durum alanı.
