# frontend — BAZ Voice Studio Web Arayüzü

Next.js (App Router) tabanlı kullanıcı arayüzü. **Yalnızca UI katmanıdır**: iş mantığı, veri kalıcılığı ve ses işleme Go backend ile AI engine'dedir.

Mimari: [docs/architecture/frontend.md](../docs/architecture/frontend.md)

## Teknoloji

| Konu      | Sürüm / Araç                                                                              |
| --------- | ----------------------------------------------------------------------------------------- |
| Framework | Next.js 16.5 (App Router, Turbopack, Cache Components)                                    |
| UI        | React 19.3, TypeScript 5 (strict + `noUncheckedIndexedAccess`)                            |
| Stil      | Tailwind CSS 4.3 (`@tailwindcss/turbopack` loader), shadcn/ui (Radix tabanı), Lucide      |
| Kalite    | ESLint 10 (next core-web-vitals + typescript + prettier), Prettier 3 + tailwind eklentisi |
| Test      | Vitest 5, React Testing Library, jsdom                                                    |
| Tasarım   | Geist + JetBrains Mono (yerel), Motion 15, next-themes, sonner                            |

> Node.js ≥ 24.15 gereklidir (Vitest 5 ve jsdom 31 gereksinimi).

## Komutlar

Repo kökünden: `make web-dev`, `make web-build`, `make web-check`, `make web-e2e`. Bu dizinden:

| Komut                          | Açıklama                                                         |
| ------------------------------ | ---------------------------------------------------------------- |
| `pnpm dev`                     | Geliştirme sunucusu — http://localhost:3410 (yalnızca localhost) |
| `pnpm build`                   | Production build                                                 |
| `pnpm typecheck`               | Route tiplerini üretir + `tsc --noEmit`                          |
| `pnpm lint`                    | ESLint (uyarı da hata sayılır)                                   |
| `pnpm format` / `format:check` | Prettier                                                         |
| `pnpm test` / `test:watch`     | Vitest                                                           |
| `pnpm check`                   | typecheck + lint + format kontrolü + test                        |
| `pnpm api:generate`            | `contracts/openapi.yaml` → `src/lib/api/schema.gen.ts`           |
| `pnpm test:e2e`                | Playwright (önce `pnpm build`; port 3419'da `next start`)        |

## Yapı

```
src/
├── app/
│   ├── [locale]/
│   │   ├── layout.tsx          # <html lang>, sağlayıcılar
│   │   ├── (studio)/           # Uygulama kabuğu içindeki tüm sayfalar
│   │   │   ├── layout.tsx      # AppShell
│   │   │   ├── page.tsx        # Genel Bakış
│   │   │   ├── <route>/page.tsx  # Yer tutucular: placeholderRoute("<anahtar>")
│   │   │   ├── [...rest]/      # Tanımsız adres → 404
│   │   │   └── not-found.tsx
│   │   └── design/             # /design — token ve bileşen vitrini (kabuk dışı)
│   └── globals.css             # Design token'ları (koyu/açık)
├── components/
│   ├── layout/       # AppShell, kenar çubuğu, üst çubuk, sağ panel, nav.ts (sayfa kaydı)
│   ├── ui/           # shadcn bileşenleri
│   ├── feedback/     # StatusBadge, EmptyState, ErrorState
│   ├── data/         # Metric
│   └── providers/    # Tema ve hareket sağlayıcıları
├── features/         # Özellik bileşenleri (ör. overview)
├── hooks/            # useMediaQuery, useMounted
├── i18n/             # routing, request (next/root-params), navigation, messages/{tr,en}.json
├── stores/           # Zustand (ui: kenar çubuğu, çekmece, sağ panel)
├── lib/
│   ├── api/          # Tipli API istemcisi (openapi-fetch) + üretilmiş sözleşme tipleri
│   ├── design/       # Kontrast ölçümü ve Motion presetleri
│   └── utils.ts
└── proxy.ts          # next-intl: / → /tr yeniden yazımı, /en önekli
e2e/                  # Playwright testleri
```

## Yeni sayfa eklemek

1. `src/components/layout/nav.ts`: `PageKey`, `pages` (faz) ve gerekiyorsa `navGroups`.
2. `src/i18n/messages/tr.json` ve `en.json`: `pages.<anahtar>.title` / `description`.
3. `src/app/[locale]/(studio)/<adres>/page.tsx`. Özellik hazır değilse `placeholderRoute("<anahtar>")`.

`nav.test.ts` her menü öğesinin bir route dosyası olduğunu, `messages.test.ts` iki dilin eşleştiğini denetler.

## Dil

- Türkçe varsayılan ve öneksiz, İngilizce `/en` önekli. Tarayıcı diline göre yönlendirme yok (ADR-021).
- Kullanıcıya görünen her metin çeviri dosyasından gelir. Olmayan bir anahtar derleme hatası verir.
- Sunucu bileşenlerinde `params` okumayın; dil `next/root-params` ile gelir. `params` okumak sayfanın statik üretilmesini engeller.

## API istemcisi

Tipler `contracts/openapi.yaml`'dan üretilir; elle yazılmaz. Sözleşme değişince repo kökünde `make contracts-generate` çalıştırın.

```ts
import { fetchSystemHealth } from "@/lib/api/client";

const health = await fetchSystemHealth(); // 503 "down" raporu da hata değil, rapor olarak döner
```

Hatalar `ApiError` olarak gelir (`status`, `code`, `requestId`). Ağ hatasında `code` değeri `NETWORK_ERROR` olur.

## Ortam değişkenleri

Next.js yalnızca bu klasördeki `.env*` dosyalarını okur. Kök `.env` bilerek yüklenmez; böylece backend sırları Next sürecine taşınmaz.

```bash
cp .env.example .env.local   # isteğe bağlı
```

| Değişken                  | Varsayılan                     | Açıklama                                    |
| ------------------------- | ------------------------------ | ------------------------------------------- |
| `NEXT_PUBLIC_BAZ_API_URL` | `http://127.0.0.1:8410/api/v1` | Go API adresi; build sırasında koda gömülür |

## Design system

Kurallar: [docs/architecture/frontend.md §3](../docs/architecture/frontend.md). Kısaca:

- Renkleri `globals.css`'te hex olarak değiştirin; `contrast.test.ts` her metin/zemin çiftini WCAG AA'ya göre ölçer.
- Durum yalnızca renkle iletilmez: `StatusBadge` simge + metin kullanır.
- Ölçülmemiş bir değeri göstermeyin: `Metric` değer yoksa "Ölçülemiyor" yazar.
- Animasyonlar için `src/lib/design/motion.ts` presetlerini kullanın; yalnızca `transform` ve `opacity`.
- Tüm bileşenleri görmek için: `pnpm dev` → http://localhost:3410/design

## Notlar

- `AGENTS.md` dosyasını `next dev` yeniden oluşturur; değiştirmeyin.
- shadcn bileşeni eklemek için: `pnpm dlx shadcn@latest add <bileşen>`. Eklenen bileşende `text-white` gibi sabit renkler varsa token'a (`text-*-foreground`) çevirin.
