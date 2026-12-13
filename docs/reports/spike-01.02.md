# Spike 01.02 — Next.js Application Setup

**Durum:** Tamamlandı
**Tarih:** 2026-12-13

## Analiz

- Güncel sürümler: Next.js 16.5.1, React 19.3.1, Tailwind 4.3, shadcn 4.24, ESLint 10, Vitest 5.1.
- Next.js 16.5 şablonu Tailwind'i PostCSS yerine `@tailwindcss/turbopack` loader'ı ile kuruyor ve `cacheComponents` + `partialPrefetching` varsayılan açık geliyor. Kurulum, paketle gelen `node_modules/next/dist/docs` belgelerine göre yapıldı.
- `create-next-app`, `frontend/` dizinini bağımsız bir pnpm projesi olarak oluşturdu (kendi lockfile ve workspace dosyası). Bunlar kaldırılıp kök pnpm workspace'ine bağlandı.
- Vitest 5 + jsdom 31, Node ≥ 24.15 istiyor → minimum Node sürümü 22'den 24.15'e yükseltildi (doctor, README, `engines`).

## Yapılanlar

- Next.js App Router + TypeScript strict (`noUncheckedIndexedAccess`, `noImplicitOverride`, `noFallthroughCasesInSwitch`, `allowJs: false`).
- Tailwind CSS 4 (Turbopack loader).
- shadcn/ui: Radix tabanı, `components.json`, `Button` bileşeni. Yeni `cn` paketi (shadcn-ui/cn, MIT) kaynağı kontrol edilerek kabul edildi.
- ESLint: next core-web-vitals + typescript + prettier uyumu, `consistent-type-imports`, kullanılmayan değişken kuralı, `--max-warnings=0`.
- Prettier + `prettier-plugin-tailwindcss` (`cn` ve `cva` içinde sınıf sıralaması).
- Vitest + React Testing Library + jest-dom; Vite'ın yerleşik `resolve.tsconfigPaths` özelliği (ek eklenti yok).
- Türkçe başlangıç sayfası (`lang="tr"`, karanlık tema, `latin-ext` alt kümesi). Sayfada işlevsiz buton yok; geliştirme durumu açıkça yazıyor.
- `next.config.ts`: `poweredByHeader: false`. Dev sunucusu yalnızca `localhost`'a bağlanıyor.
- Kök `package.json` ve `Makefile`: `web-dev`, `web-build`, `web-check`; `make test` artık web kontrollerini de çalıştırıyor.

## Değiştirilen Dosyalar

- `frontend/` — `package.json`, `tsconfig.json`, `next.config.ts`, `eslint.config.mjs`, `.prettierrc.json`, `.prettierignore`, `vitest.config.mts`, `vitest.setup.ts`, `components.json`, `AGENTS.md`, `src/app/{layout,page,page.test,globals.css,favicon.ico}`, `src/components/ui/{button,button.test}.tsx`, `src/lib/utils.ts`, `README.md`
- Kök — `package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml`, `Makefile`, `.gitignore`, `README.md`, `scripts/doctor.sh`

## Test Sonuçları

| Kontrol | Sonuç |
|---------|-------|
| TypeScript (`next typegen && tsc --noEmit`) | Başarılı |
| ESLint | Başarılı (0 hata, 0 uyarı) |
| ESLint kural doğrulaması | Bilinçli hatalı dosya ile react-hooks, TS, Next ve jsx-a11y kurallarının çalıştığı doğrulandı |
| Prettier | Başarılı |
| Vitest | 6/6 başarılı (2 dosya) |
| `next build` | Başarılı — `/` statik olarak önceden oluşturuldu |
| Tarayıcı | Masaüstü ve mobil (375 px) doğru; konsol hatası yok, yatay taşma yok, Türkçe karakterler doğru |
| `make test-repo` | Başarılı |

## Riskler

- **Yazı tipleri build sırasında Google'dan indiriliyor** (`next/font/google`). Çevrimdışı build başarısız olur → Spike 01.08'de yerel font dosyalarına geçilecek (TD-003).
- **ESLint 10 peer uyarıları:** `eslint-config-next` içindeki `eslint-plugin-react`, `-import` ve `-jsx-a11y` resmi olarak ESLint ≤ 9 bildiriyor. Kurallar çalışıyor (doğrulandı); eklentiler güncellendiğinde uyarılar kalkacak (TD-004).
- Bu makinede 3000 portu başka bir proje tarafından kullanılıyor; tarayıcı kontrolü 3100 portunda yapıldı.

## Sonraki Spike

01.03 — Go Backend Bootstrap
