# Spike 01.08 — Design System

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- **Kontrast ölçümü:** Belgelenen paletin her metin/zemin çifti WCAG formülüyle ölçüldü.
  - Koyu tema metin renklerinin hepsi tüm yüzeylerde ≥ 5:1, yani sorun yok.
  - Koyu temada dolgulu düğmelerdeki **beyaz metin** geçmiyor: mor 3.27:1, kırmızı 3.10:1, yeşil 2.12:1.
  - Açık temada beş vurgu rengi AA'nın altında: teal 2.90, başarılı 2.91, uyarı 2.71, tehlike 4.21, birincil 4.44.
  - Form alanı sınırı (`--border`) iki temada da ~1.3:1; WCAG 1.4.11'in istediği 3:1'in çok altında.
- **Yazı tipleri:** JetBrains Mono'nun `latin` alt kümesinde **ğ, Ğ, İ, ş, Ş yok**; Türkçe için `latin-ext` de gerekiyor. Geist'in tek değişken dosyası Türkçe karakterlerin hepsini içeriyor. Bu, fonttools ile glif tablosu okunarak doğrulandı.
- **shadcn bileşenleri:** Bazıları sabit `text-white` ve `dark:bg-destructive/60` kullanıyor; bu, koyu temada kontrastı daha da düşürüyordu.

## Yapılanlar

- **Token'lar (`globals.css`):**
  - Koyu (varsayılan) ve açık tema; renkler hex.
  - Yeni token'lar: `--highlight`, `--success`, `--warning` ve her birinin `-foreground`'u; ayrı `--input` (form sınırı).
  - Tipografi ölçeği 12/13/14/16/20/24/32, `tabular-nums`, başlıklarda `-0.01em`.
  - Radius 6/10/14; hareket süreleri ve eğrisi.
  - Hareketi azalt medya sorgusu.
- **Açık tema renkleri** tonu korunarak koyulaştırıldı, hepsi ≥ 4.6:1 (ADR-020). Koyu tema dolgularında koyu metin kullanılıyor.
- **Otomatik kontrast testi** (`src/lib/design/contrast.test.ts`): `globals.css`'teki gerçek değerleri okuyup her çifti ölçüyor. Renk değişikliği bu testi geçmek zorunda.
- **Yazı tipleri yerel (TD-003 kapandı):** `geist` ve `@fontsource-variable/jetbrains-mono`, ikisi de OFL-1.1.
- **Motion:** `motion` 15 ile presetler (`fast`, `panel`, `page`, `modal`, liste); `MotionProvider` hareketi azalt tercihine uyuyor.
- **Tema:** `next-themes`; varsayılan koyu, sistem teması izlenmiyor. Tema değiştirici arayüzü 01.09'da.
- **Bileşenler:**
  - shadcn: badge, card, dialog, input, label, progress, separator, skeleton, switch, tabs, tooltip, sonner.
  - Sabit renkler token'lara çevrildi; Badge'e `success`/`warning`/`danger`/`info`/`neutral` varyantları eklendi.
  - Proje bileşenleri: `StatusBadge` (simge + metin), `EmptyState`, `ErrorState` (`role="alert"`, istek kimliği, tekrar dene), `Metric` (değer yoksa "Ölçülemiyor").
- **`/design` vitrin sayfası:** Tüm token ve bileşenler, tema geçişi. Sayfada değerlerin örnek olduğu ve gerçek ölçüm göstermediği yazıyor.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Kontrast testi | 17/17 (iki tema × tüm yüzeyler, dolgular, form sınırı ve odak halkası) |
| Testin işe yaradığı | İlk yazdığım koyu `--input` (`#5C677B`) yükseltilmiş yüzeyde 2.89:1 çıktı, test yakaladı; `#636E83` (3.21:1) yapıldı |
| Frontend testleri | 47/47 (bileşen ve vitrin testleri dahil) |
| `pnpm check` | lint, tsc, prettier, test temiz |
| Ağsız build | Proxy ile ağ engellenerek `pnpm build` başarılı; yazı tipleri `.next/static/media` altında |
| Tarayıcı | Koyu ve açık tema, Türkçe karakterler, iletişim kutusu (odak "Vazgeç"te, Esc kapatıyor), klavye odak halkası, 375 px'te yatay taşma yok, konsol hatası yok, sayfa dış bir adrese istek atmıyor |

**Doğrulanmayan:** Hareketi azalt tercihi tarayıcıda gerçekten açılarak denenmedi; davranış `MotionConfig reducedMotion="user"` ve CSS medya sorgusuna dayanıyor.

## Kararlar

- ADR-020: Ölçülmüş renkler, yerel yazı tipleri, Motion, next-themes.

## Ek düzeltme

- `PROJECT_STATUS.md`'de 01.07 satırı yanlışlıkla 01.06 satırının sonuna eklenmiş, eski "Bekliyor" satırı da kalmıştı. Düzeltildi; 01.07'nin commit'i `d1d0067` olarak yazıldı.

## Sonraki spike

01.09 — Application Shell: sidebar, topbar, inspector, tema değiştirici, next-intl (tr/en), route'lar.
