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

> Node.js ≥ 24.15 gereklidir (Vitest 5 ve jsdom 31 gereksinimi).

## Komutlar

Repo kökünden: `make web-dev`, `make web-build`, `make web-check`. Bu dizinden:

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

## Yapı

```
src/
├── app/              # Route'lar (ince kalır)
├── components/ui/    # shadcn bileşenleri
└── lib/
    ├── api/          # Tipli API istemcisi (openapi-fetch) + üretilmiş sözleşme tipleri
    └── utils.ts
```

Feature klasörleri (`features/`), i18n (`i18n/`) ve store'lar ilgili spike'larda eklenecek.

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

## Notlar

- `AGENTS.md` dosyasını `next dev` yeniden oluşturur; değiştirmeyin.
- shadcn bileşeni eklemek için: `pnpm dlx shadcn@latest add <bileşen>`
