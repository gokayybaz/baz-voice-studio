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

| Token | Dark (varsayılan) | Light |
|-------|-------------------|-------|
| `--background` | `#090B10` | `#FAFAFC` |
| `--sidebar` | `#0D1017` | `#F3F4F8` |
| `--surface` | `#121722` | `#FFFFFF` |
| `--surface-elevated` | `#191F2B` | `#FFFFFF` (+ gölge) |
| `--border` | `#252D3A` | `#E2E5EC` |
| `--primary` | `#8B7CFF` | `#6D5DF5` |
| `--secondary` | `#50C8B8` | `#2FA597` |
| `--text-primary` | `#F4F5FA` | `#0E1118` |
| `--text-secondary` | `#9299A8` | `#5B6272` |
| `--success` | `#37C991` | `#1FA874` |
| `--warning` | `#E9B65B` | `#C98F22` |
| `--danger` | `#E66C78` | `#D2475A` |

Light tema değerleri kontrast (WCAG AA, 4.5:1) için Spike 01.08'de ölçülerek kesinleştirilecek.

### Tipografi

- **Geist Sans** (UI), **JetBrains Mono** (teknik değerler, model ID, hash, log).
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
| | Ayarlar | `/settings` | 01 |

Fazı gelmemiş sayfalar route olarak vardır ancak açıkça **"Geliştirme aşamasında — Phase NN"** boş durum ekranı gösterir; sahte veri veya işlevsiz buton içermez.
