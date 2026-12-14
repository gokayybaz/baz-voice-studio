# Frontend Mimarisi, Design System ve Sayfa Haritası

## 1. Teknoloji

Next.js (App Router) · React · TypeScript (strict) · Tailwind CSS v4 · shadcn/ui + Radix · Zustand · TanStack Query · React Hook Form + Zod · Motion · Lucide · Wavesurfer.js · Recharts · next-intl (i18n, varsayılan `tr`).

Next.js yalnızca UI katmanıdır: Route Handler'lar veya Server Action'lar iş mantığı içermez. Veriler Go API'sinden `lib/api` istemcisi ile alınır; tipler `contracts/openapi.yaml`'dan `openapi-typescript` ile üretilir.

## 2. Feature-Based Yapı

```
src/
├── app/(studio)/…            # Route'lar ince kalır: yalnızca feature bileşenlerini birleştirir
├── features/
│   ├── overview/  models/  voices/  tts/  audio-editor/  stt/
│   ├── benchmarks/  projects/  system/  jobs/  settings/
│   │   └── <feature>/{components,hooks,api.ts,schemas.ts,store.ts}
├── components/
│   ├── ui/        # shadcn bileşenleri (kopyalanmış, düzenlenebilir)
│   ├── layout/    # AppShell, Sidebar, Inspector, Topbar
│   └── audio/     # Waveform, AudioPlayer, LevelMeter
├── lib/           # api client, sse client, query keys, format (tabular sayılar)
├── stores/        # Global Zustand (ui: sidebar/inspector, active model)
└── i18n/          # messages/tr.json, messages/en.json
```

Durum yönetimi kuralı: **sunucu durumu TanStack Query**, **istemci UI durumu Zustand**. SSE olayları Query cache'ini günceller (ör. `job.progress` → ilgili job sorgusu).

Her ekran dört durumu uygular: **loading** (skeleton), **empty**, **error** (Türkçe mesaj + tekrar dene), **success**.

## 3. Design System

### Renk token'ları

| Token | Dark (varsayılan) | Light | Kullanım |
|-------|-------------------|-------|----------|
| `--background` | `#090B10` | `#FAFAFC` | Sayfa zemini |
| `--sidebar` | `#0D1017` | `#F3F4F8` | Kenar çubuğu |
| `--card` (surface) | `#121722` | `#FFFFFF` | Kart |
| `--popover` (surface-elevated) | `#191F2B` | `#FFFFFF` | Menü, dialog, ipucu |
| `--border` | `#252D3A` | `#E2E5EC` | Dekoratif ayırıcı |
| `--input` | `#636E83` | `#7D8597` | Form alanı sınırı (≥ 3:1) |
| `--primary` | `#8B7CFF` | `#6453F4` | Birincil eylem, odak halkası |
| `--highlight` | `#50C8B8` | `#237B71` | İkincil vurgu (teal) |
| `--foreground` | `#F4F5FA` | `#0E1118` | Birincil metin |
| `--muted-foreground` | `#9299A8` | `#5B6272` | İkincil metin |
| `--success` | `#37C991` | `#177D56` | Başarılı |
| `--warning` | `#E9B65B` | `#906718` | Uyarı |
| `--destructive` | `#E66C78` | `#CB3247` | Tehlike |

Kurallar (`src/lib/design/contrast.test.ts` her çalıştırmada `globals.css`'ten okuyup doğrular):

- Tüm metin renkleri tüm yüzeylerde **≥ 4.5:1** (WCAG AA).
- Dolgulu renklerin üzerindeki metin (`*-foreground`) **≥ 4.5:1**. Koyu temada dolgular açık tonlu olduğundan üzerlerinde beyaz değil koyu metin (`#090B10`) kullanılır.
- Form alanı sınırı ve odak halkası **≥ 3:1** (WCAG 1.4.11). `--border` dekoratiftir ve bu kurala tabi değildir.
- Durum rozetleri dolgulu değil, çerçeve + renkli metindir; durum ayrıca simge ve metinle iletilir (WCAG 1.4.1).
- Renkler hex olarak tutulur (testin ölçebilmesi için); `oklch()`/`rgb()` kullanımı testi kırar.

Ölçümler ve açık tema ayarlamaları: ADR-020.

### Tipografi

- **Geist Sans** (UI), **JetBrains Mono** (teknik değerler, model ID, hash, log). İkisi de npm paketlerinden **yerel dosya** olarak paketlenir (`geist`, `@fontsource-variable/jetbrains-mono`, OFL-1.1); build ve çalışma sırasında ağ erişimi gerekmez.
- Ölçek sınıfları: `text-xs` 12 · `text-ui` 13 · `text-sm` 14 · `text-base` 16 · `text-xl` 20 · `text-2xl` 24 · `text-3xl` 32.
- Ölçek: 12 / 13 / 14 (gövde) / 16 / 20 / 24 / 32. Başlıklar `font-weight 600`, `letter-spacing -0.01em`.
- Tüm sayısal değerler `font-variant-numeric: tabular-nums`.

### Boşluk, kenar, gölge

- 4 px tabanlı boşluk ölçeği. Kart iç boşluğu 16–20 px.
- Kenarlık 1 px `--border`; radius 6 (kontrol) / 10 (kart) / 14 (modal).
- Gradient ve glow yok; derinlik yüzey tonu farkı ile verilir.

### Hareket (Motion)

| Kullanım | Süre | Eğri |
|----------|------|------|
| Hover / basma | 120 ms | `ease-out` |
| Panel / sidebar | 200 ms | `[0.2, 0, 0, 1]` |
| Modal | 220 ms (giriş) / 160 ms (çıkış) | spring, düşük sekme |
| Sayfa geçişi | 180 ms opacity + 4 px translate | |

Yalnızca `transform` ve `opacity` animasyonu (60 FPS). `prefers-reduced-motion` → süreler 0, waveform animasyonları durağan.

Uygulama: presetler `src/lib/design/motion.ts`'te (`transitions`, `pageVariants`, `modalVariants`, `listVariants`). `MotionProvider` (`reducedMotion="user"`) Motion animasyonlarını, `globals.css`'teki medya sorgusu CSS geçişlerini kapatır.

### Bileşenler ve vitrin

- shadcn: button, badge, card, dialog, input, label, progress, separator, skeleton, switch, tabs, tooltip, sonner.
- Proje bileşenleri: `StatusBadge`, `EmptyState`, `ErrorState` (`components/feedback`), `Metric` (`components/data`). `Metric` değer yoksa sayı uydurmaz, "Ölçülemiyor" gösterir.
- `/design` sayfası tüm token ve bileşenleri, tema geçişiyle gösterir (geliştirici sayfası; Spike 01.09'da gezinmede yer almaz).

## 4. Uygulama Düzeni

```
┌────────────┬──────────────────────────────────────────┬──────────────┐
│  Sidebar   │  Topbar (arama · bildirim · aktif model)  │              │
│  (daralır) ├──────────────────────────────────────────┤  Inspector   │
│            │                                          │  (ihtiyaçta  │
│  …         │            Çalışma alanı                 │   açılır)    │
│ ────────── │                                          │              │
│ Engine ●   │                                          │              │
│ Model      │                                          │              │
│ MPS · RAM  │                                          │              │
│ v0.1 · 👤  │                                          │              │
└────────────┴──────────────────────────────────────────┴──────────────┘
```

< 1024 px: sidebar drawer'a dönüşür; inspector tam ekran sheet olur.

Uygulama (Spike 01.09, `src/components/layout/`):

- **Kenar çubuğu:** 240 px; daraltılınca 64 px, yalnızca simgeler. Adlar ipucunda ve erişilebilir adda kalır. Daraltma tercihi `localStorage`'da tutulur (`baz-ui`). Etkin öğe en uzun eşleşen önekle bulunur (`/voices/new` → Ses Klonlama, `/voices/abc` → Ses Kütüphanesi) ve `aria-current="page"` ile işaretlenir.
- **Üst çubuk:** Mobil menü düğmesi, konum (grup / sayfa), sağ panel düğmesi (yalnızca sayfada sağ panel varsa), dil ve tema. Arama, bildirimler ve aktif model göstergesi ilgili özellikler gelince eklenecek; işlevsiz düğme gösterilmez.
- **Sağ panel (inspector):** Sayfa `<InspectorPanel>` render ettiğinde kullanılabilir olur. Sayfadan ayrılınca kapanır.
- **Erişilebilirlik:** İlk Tab ile "İçeriğe geç" bağlantısı; her sayfada tek `h1`; Playwright + axe ile WCAG 2.2 AA taraması (iki tema, masaüstü ve mobil).
- **Durum:** İstemci arayüz durumu Zustand'da (`src/stores/ui.ts`).

### Sistem durumu ve canlı veri (Spike 01.10, ADR-022)

- `src/features/system/`: sorgular (`queries.ts`), tek SSE bağlantısı (`event-stream.tsx`), Donanım İzleme (`hardware-monitor.tsx`), kenar çubuğu durum alanı (`sidebar-status.tsx`).
- `QueryProvider` kök düzende, `EventStreamProvider` stüdyo düzeninde. `system.resources` olayları sorgu önbelleğine yazılır; akış koparsa ölçüm 10 sn'de bir yoklanır.
- Kenar çubuğu durumu: genel sistem durumu, engine'in tercih ettiği cihaz, RAM yüzdesi. API'ye ulaşılamıyorsa yalnızca "API'ye ulaşılamıyor" yazar; eski değer gösterilmez.
- Veri bağımlı arayüz bileşen bağlandıktan sonra çizilir (`useMounted`). Sayfa içeriği kabuktan sonra hidrasyona girdiği için önbellek o arada dolmuş olabilir; sunucu HTML'i ile uyuşmazlık böyle önlenir.
- Biçimlendirme: bellek ikili tabanla (24,0 GB), disk ondalık tabanla (494 GB), sayılar arayüz diline göre.

### Genel Bakış panosu (Spike 01.11, ADR-023)

- `src/features/overview/dashboard.tsx`: Sistem (API, engine + cihaz, servis kontrolleri), Kaynaklar (CPU, bellek, disk, GPU; canlı), Son etkinlik (`/system/activity`), Hızlı işlemler, Kütüphane.
- Kütüphane kartları sayı göstermez; ilgili fazı söyler. Hızlı işlemler `isPageReady` ile sayfa kaydından türetilir.
- Göreli zamanlar ("2 dakika önce") 30 sn'de bir ilerler.

### Model Kaşifi (Spike 02.03, ADR-026)

- `src/features/models/`: adres ↔ filtre dönüşümü (`filters.ts`), kart özetleri (`summary.ts`: en güçlü Türkçe desteği, cihaz durumu), sorgular (`queries.ts`), rozetler, kart, ayrıntı paneli, sayfa bileşeni (`model-explorer.tsx`).
- Filtreler ve seçili model adres çubuğunda; bölüm `Suspense` içinde istemcide çizilir.
- Ayrıntı sağ panelde (`InspectorPanel`): masaüstünde sabit, dar ekranda çekmece.
- Test verisi: `src/test/models.ts` (birim ve uçtan uca testler ortak kullanır; ilk iki model repodaki katalogdan).

### Dil ve adresler (ADR-021)

- `tr` varsayılan ve öneksiz (`/models/explore`), `en` önekli (`/en/models/explore`).
- Tarayıcı diline göre otomatik yönlendirme yok. Dil, üst çubuktaki seçiciyle değişir. Kalıcı tercih Ayarlar sayfasıyla gelecek (TD-005).
- Tüm metinler `src/i18n/messages/{tr,en}.json`'da. Anahtarlar `tr.json`'dan tiplenir; iki dosyanın anahtar ve yer tutucu eşliği test edilir.

## 5. Sayfa Haritası

| Grup | Sayfa | Route | Faz |
|------|-------|-------|-----|
| Çalışma Alanı | Genel Bakış | `/` | 01 |
| | Projeler | `/projects`, `/projects/[id]` | 04 |
| | Geçmiş | `/history` | 04 |
| Ses Stüdyosu | Ses Klonlama | `/voices/new` (wizard) | 03 |
| | Metinden Sese | `/tts` | 04 |
| | Ses Kütüphanesi | `/voices`, `/voices/[id]` | 03 |
| | Ses Dönüştürme | `/voice-conversion` | 05 |
| Ses Araçları | Ses Editörü | `/audio/editor/[id]` | 05 |
| | Konuşmadan Metne | `/stt` | 05 |
| | Ses İyileştirme | `/audio/enhance` | 05 |
| | Ses Analizi | `/audio/analysis` | 05 |
| AI Modelleri | Model Kaşifi | `/models/explore` | 02 |
| | Kurulu Modeller | `/models/installed` | 02 |
| | Model Yöneticisi | `/models/manager` | 02 |
| | Benchmark Lab | `/benchmarks` | 06 |
| Sistem | Donanım İzleme | `/system/hardware` | 01 |
| | İş Kuyruğu | `/system/jobs` | 02 |
| | API ve Entegrasyonlar | `/system/api` | 07 |
| | Ayarlar | `/settings` | 02 |

Fazı gelmemiş sayfalar route olarak vardır ancak açıkça **"Geliştirme aşamasında — Phase NN"** boş durum ekranı gösterir; sahte veri veya işlevsiz buton içermez.

Faz bilgisinin tek kaynağı `src/components/layout/nav.ts`'teki `pages` kaydıdır. Etkin fazın sayfaları tamamlandıkça `ready: true` ile işaretlenir; planlanmış spike'ı olan yer tutucular spike numarasını gösterir. Ayarlar sayfası, backend ayar uçları gerektirdiği ve Phase 01'de buna ayrılmış bir spike olmadığı için Phase 02'ye alındı (Spike 01.09). Dil ve tema bu sırada üst çubuktan değiştirilebiliyor.
