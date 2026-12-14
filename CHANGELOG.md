# Değişiklik Günlüğü

Biçim [Keep a Changelog](https://keepachangelog.com/tr-TR/1.1.0/) temellidir; sürümleme [SemVer](https://semver.org/lang/tr/) kurallarına uyar.

## [Yayımlanmamış]

### Eklendi

- **Spike 02.03 — Model Explorer UI:** `/models/explore` sayfası: arama, görev, dil (+ yalnızca resmi destek), cihaz (+ test edilmemişleri dahil et) ve ticari kullanım filtreleri; filtreler ve seçili model adres çubuğunda (paylaşılabilir). Model kartları ticari kullanım, Türkçe destek seviyesi, "BAZ'da test edilmedi" ve uzak kod uyarısını gösterir. Sağ panelde ayrıntı: lisans ve kaynağı, depo ve commit, cihaz durumları, diller, dosyalar ve sağlama toplamları, kaldırılmış sürümler. Cihaz filtresi boş döndüğünde neden boş olduğu açıklanır.
- **Spike 02.02 — Model Explorer API:** `GET /api/v1/models` (görev, dil ve destek seviyesi, cihaz ve durum, ticari kullanım, metin araması; geçersiz filtrede alan alan 400), `GET /api/v1/models/{key}` (kaynak depo ve commit, dosyalar, iddia kaynakları, kaldırılmış sürümler). Cihaz filtresi yalnızca doğrulanmış veya yazarın iddia ettiği desteği "uyumlu" sayar.
- **Spike 02.01 — Registry şeması + YAML katalog senkronu:** model kataloğu şeması (`contracts/registry.schema.json`), ilk katalog (Whisper large-v3-turbo, XTTS-v2; lisans ve diller kaynaklı, cihazlar `untested`), `models` ve `model_versions` tabloları, API açılışında tek işlemde ve kilitli senkron (geçersiz katalogda API başlamaz, kaldırılan model silinmez), `baz-server registry check|sync|status`, `BAZ_REGISTRY_DIR`, Genel Bakış'ta "Model kataloğu güncellendi" olayı.
- **Spike 01.12 — Phase 01 Closure:** GitHub Actions CI (7 iş, action'lar SHA'ya sabit), gerçek yığın smoke testi (`make smoke`: PostgreSQL, Redis, API, engine, web + Playwright, taklit yok), tüm servisleri birlikte başlatan `make dev`, Phase 01 kapanış raporu.
- **Spike 01.11 — Overview Dashboard Foundation:** Genel Bakış panosu (sistem ve servis durumu, engine cihazı, canlı kaynaklar, son etkinlik, hızlı işlemler, kütüphane), kalıcı sistem olay kaydı için `GET /api/v1/system/activity`, sayfa kaydından türetilen hızlı işlemler (`isPageReady`).
- **Spike 01.10 — Health & System Monitoring:** gopsutil ile gerçek CPU, bellek, takas, disk ölçümü ve macOS bellek baskısı (`GET /api/v1/system/resources`), AI engine durumu ve cihazları (`GET /api/v1/system/engine`), `GET /api/v1/events` SSE akışı (canlı ölçüm + olay veriyolu), ölçülemeyen değerler için `null` + neden politikası, TanStack Query, Donanım İzleme sayfası, kenar çubuğu sistem durumu alanı.
- **Spike 01.09 — Application Shell:** gruplu ve daraltılabilir kenar çubuğu (mobilde çekmece), üst çubuk (konum, dil, tema), sağ panel altyapısı, next-intl ile Türkçe/İngilizce (`/en` önekli), sayfa haritasındaki tüm adresler ve "Geliştirme aşamasında — Phase NN" ekranları, yerelleştirilmiş 404, "İçeriğe geç" bağlantısı, Playwright uçtan uca testleri (gezinme, dil, tema, klavye, axe WCAG 2.2 AA, mobil, konsol hatası), `make web-e2e`.
- **Spike 01.08 — Design System:** koyu/açık tema token'ları (WCAG AA için ölçülmüş), yerel Geist ve JetBrains Mono yazı tipleri, Motion presetleri, hareketi azalt desteği, temel shadcn bileşenleri, `StatusBadge` / `EmptyState` / `ErrorState` / `Metric` bileşenleri, `/design` vitrin sayfası ve otomatik kontrast testi.
- **Spike 01.07 — Shared Configuration & Contracts:** OpenAPI 3.1 sözleşmeleri (`contracts/openapi.yaml`, `contracts/engine.openapi.yaml`), oapi-codegen ile Go modelleri ve engine istemcisi, openapi-typescript + openapi-fetch ile tipli frontend istemcisi, Go ve Python yanıtlarının sözleşmeye göre doğrulanması, `contracts/env.schema.json` ile ortam değişkeni sözleşmesi, backend sağlık kontrolüne `engine`, `make contracts-generate` / `make contracts-check`.
- **Spike 01.06 — Redis Integration:** Docker Compose ile Redis 8.4 (parola, AOF, `noeviction`, yalnızca loopback), paylaşılan go-redis istemcisi, Asynq kuyruğu ve worker (API içinde gömülü ya da `baz-server worker` ile ayrı), örnek `system:ping` görevi, Redis Pub/Sub olay veriyolu, `baz-server queue ping` tanı komutu, health'e `redis` ve `worker` kontrolleri (kritik değil → `degraded`).
- **Spike 01.05 — PostgreSQL Integration:** Docker Compose ile PostgreSQL 18.7 (yalnızca loopback), `pgxpool` bağlantı havuzu ve açılışta yeniden deneme, gömülü goose migration'ları (`baz-server migrate up|down|status`, açılışta otomatik), ilk şema (`users`, `settings`, `system_events`, UUIDv7), sqlc ile tip güvenli sorgular, health'e kritik `postgres` kontrolü, API açılış/kapanış olay kaydı, `make infra-*`, `make migrate*`, `make db-*`, `make test-integration`.
- **Spike 01.04 — Python AI Engine Bootstrap:** uv ile yönetilen Python 3.12 orkestratörü, FastAPI, pydantic-settings, structlog, gerçek donanım/backend tespiti (`mps`, `mlx`, `cuda`, `cpu`), token korumalı `GET /v1/health`, Go ile aynı yanıt/hata biçimi, `make setup` (token üretimi), `make engine-*` komutları.
- **Spike 01.03 — Go Backend Bootstrap:** Go modüler monolit iskeleti (chi), `.env` destekli ve doğrulamalı yapılandırma, slog, standart yanıt/hata zarfları, RequestID/AccessLog/Recoverer/SecurityHeaders/CORS middleware'leri, `GET /api/v1/system/health`, graceful shutdown, golangci-lint, `make api-*` komutları.
- **Spike 01.02 — Next.js Application Setup:** Next.js 16.5 (App Router, Turbopack), TypeScript strict, Tailwind CSS 4, shadcn/ui (Radix), ESLint + Prettier, Vitest + React Testing Library, Türkçe başlangıç sayfası, `make web-dev/web-build/web-check`.
- **Spike 01.01 — Monorepo Initialization:** monorepo klasör yapısı (`frontend/`, `backend/`, `ai-engine/`, `contracts/`, `registry/`, `infra/`, `scripts/`, `docs/`), pnpm workspace, `.gitignore` (secret, ses kaydı ve model ağırlığı korumaları), `.gitattributes`, `.editorconfig`, `.env.example`, `Makefile`, `scripts/doctor.sh` ortam kontrolü, `scripts/test-repo.sh` repo bütünlük testleri.
- Mimari dokümantasyon: sistem mimarisi, modüller arası iletişim, ER diyagramı, API sözleşme taslağı, AI engine adapter tasarımı, model yaşam döngüsü, design system, sayfa haritası, ADR-001…011, Phase 01 spike planı.

### Değişti

- Etkin faz Phase 02 oldu. Sayfa hazırlığı artık etkin fazda sayfa sayfa işaretleniyor (`ready`); Kurulu Modeller, Model Yöneticisi ve İş Kuyruğu yer tutucuları ilgili spike'ı gösteriyor. Genel Bakış'taki hızlı işlemlere Model Kaşifi eklendi.
- Ayarlar sayfası Phase 01'den Phase 02'ye alındı (backend ayar uçları gerektiriyor).
- `make test-all` artık uçtan uca testleri de çalıştırıyor.
- Açık tema renkleri AA kontrastı için koyulaştırıldı (ADR-020).
- Yazı tipleri artık Google'dan indirilmiyor; build ağ erişimi olmadan çalışıyor (TD-003 kapandı).
- En düşük Go sürümü 1.26 (ADR-018).
- Hiçbir bileşenin okumadığı ortam değişkenleri `.env.example`'dan çıkarıldı (`x-baz-planned`); `NEXT_PUBLIC_BAZ_API_URL` `frontend/.env.example`'a taşındı.
- Varsayılan portlar çakışmayan bir düzene taşındı: web 3410, API 8410, AI engine 8420, PostgreSQL 5442, Redis 6389 (ADR-012).
- Minimum Node.js sürümü 22'den 24.15'e yükseltildi (Vitest 5 / jsdom 31 gereksinimi).
