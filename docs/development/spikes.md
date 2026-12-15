# Spike Listesi

Durumlar: ⬜ Bekliyor · 🟦 Devam ediyor · ✅ Tamamlandı · ⛔ Bloke

## Phase 01 — Foundation

| ID | Spike | Kapsam (görevler) | Kabul kriteri | Bağımlılık | Durum |
|----|-------|-------------------|---------------|------------|-------|
| 01.01 | Monorepo Initialization | Klasör yapısı, pnpm workspace, `.gitignore`/`.gitattributes`/`.editorconfig`, Makefile, `.env.example`, `scripts/doctor.sh`, kök dokümanlar, git init | `make doctor` çalışır; hassas/büyük dosya türleri git tarafından yok sayılır | — | ✅ |
| 01.02 | Next.js Application Setup | Next.js + TS strict + Tailwind v4 + shadcn/ui + ESLint + Prettier + Vitest, başlangıç sayfası | `typecheck`, `lint`, `test`, `build` yeşil | 01.01 | ✅ |
| 01.03 | Go Backend Bootstrap | Go modülü, Chi, config, slog, standart yanıt/hata paketi, `/system/health` (yalnızca süreç), graceful shutdown, golangci-lint | `go test ./...`, `go vet`, lint, health endpoint 200 | 01.01 | ✅ |
| 01.04 | Python AI Engine Bootstrap | uv projesi, FastAPI, config, structlog, `device_manager` (gerçek tespit), `/v1/health`, ruff + mypy + pytest | pytest yeşil, M4 Pro'da `mps: true, cuda: false` | 01.01 | ✅ |
| 01.05 | PostgreSQL Integration | docker-compose (postgres), pgxpool, goose, ilk migration (users, settings, system_events), sqlc, health'e DB kontrolü | Migration up/down, entegrasyon testi | 01.03 | ✅ |
| 01.06 | Redis Integration | Redis compose servisi, Asynq client/server, örnek `system:ping` task, Redis Pub/Sub event bus | Task enqueue→işleme testi, health'e Redis | 01.05 | ✅ |
| 01.07 | Shared Configuration & Contracts | `contracts/openapi.yaml` + `engine.openapi.yaml`, oapi-codegen, openapi-typescript, engine client (Go), ortak env şeması | Üretilen kod derlenir; sözleşme testi | 01.02–01.04 | ✅ |
| 01.08 | Design System | Token'lar (dark/light), Geist + JetBrains Mono (yerel font dosyaları, TD-003), temel shadcn bileşenleri, Motion presetleri, reduced-motion | Kontrast ölçümü, bileşen testleri | 01.02 | ✅ |
| 01.09 | Application Shell | Sidebar (gruplar, daralma, drawer), Topbar, Inspector, tema değiştirici, next-intl (tr/en), tüm route'lar + "Geliştirme aşamasında" ekranları | Responsive + a11y kontrolü, Playwright navigasyon testi | 01.08 | ✅ |
| 01.10 | Health & System Monitoring | gopsutil + macOS memory pressure, `/system/resources`, `/events` SSE, engine durumu, Donanım İzleme sayfası, sidebar durum alanı | Gerçek değerler; ölçülemeyen değer gösterilmez | 01.06, 01.07, 01.09 | ✅ |
| 01.11 | Overview Dashboard Foundation | Dashboard düzeni, istatistik kartları (gerçek 0/boş durum), sistem kaynakları widget'ı, hızlı işlemler (yalnızca çalışan hedeflere) | Sahte veri yok, tüm durumlar uygulanmış | 01.09, 01.10 | ✅ |
| 01.12 | Phase 01 Closure | GitHub Actions CI (lint/test/build üç servis), Playwright smoke, faz raporu | CI yeşil, rapor | 01.11 | ✅ |

## Phase 02 — Model Infrastructure

| Spike | Ad | Kapsam | Kabul | Bağımlılık | Durum |
|-------|----|--------|-------|------------|-------|
| 02.01 | Registry şeması + YAML katalog senkronu | `contracts/registry.schema.json`, ilk katalog (Whisper large-v3-turbo, XTTS-v2), `models` + `model_versions`, açılışta tek işlemde senkron, `baz-server registry check/sync/status` | Geçersiz katalog reddedilir; senkron idempotent; kaldırılan model işaretlenir | 01.05 | ✅ |
| 02.02 | Model Explorer API (filtreler) | `GET /models` (görev, dil + destek seviyesi, cihaz + durum, ticari kullanım, arama), `GET /models/{key}`, sözleşme | Filtreler gerçek DB'de doğru; geçersiz filtre 400; test edilmemiş model "uyumlu" listelenmez | 02.01 | ✅ |
| 02.03 | Model Explorer UI | `/models/explore`: filtreler (adreste), model kartları, sağ panelde ayrıntı, lisans ve "test edilmedi" etiketleri | Gerçek katalog gösterilir; test edilmemiş model uyumlu görünmez; dört durum; a11y + mobil | 02.02 | ✅ |
| 02.04 | Hugging Face Hub metadata | Sabit revizyonu Hub'da sorgulama, dosya/boyut/SHA-256 karşılaştırması, erişim ve sayılar, `POST /models/{key}/hub-check`, `registry hub-check`, ayrıntı panelinde Hub bölümü | Katalog Hub'la uyuşuyor ya da farklar dosya dosya görünüyor; Hub erişilemezse son sonuç korunuyor; katalog değişince sonuç eski | 02.02 | ✅ |
| 02.05 | Download Manager | Sabit revizyondan dosya dosya indirme, HTTP Range ile devam, duraklat/devam/iptal/sil, süreçler arası durdurma, kapanış/çökme sonrası toparlama, disk alanı ve boyut kontrolü, `model_downloads`, `/downloads` uçları, `model.download.updated` olayı, ayrıntı panelinde indirme bölümü | Gerçek Hub'dan indirme duraklatılıp devam ettirilince doğru baytlar (SHA-256 uyuşuyor); iptal dosyaları siler; boyut farkı ve disk yetersizliği açık nedenle durur | 02.04 | ✅ |
| 02.06 | Checksum doğrulama + lisans onayı | İndirme sonrası SHA-256 doğrulaması (`verifying`), uyuşmayan dosyanın silinip yeniden indirilmesi, tamamlanmış indirmeyi yeniden doğrulama, model başına lisans kabulü (başlatma ve devam için zorunlu, geri alınabilir, lisans değişince geçersiz), onay penceresi | Bozulan dosya doğrulamada yakalanır ve yalnızca o dosya yeniden iner; lisans kabul edilmeden indirme başlamaz; gerçek Whisper ve XTTS dosyaları doğrulanır | 02.05 | ✅ |
| 02.07 | İzole runtime ortamı (uv venv) + Installation Manager | Kilitli runtime tanımları (`registry/runtimes`), kurulum başına uv ortamı, ağsız duman testi, dosyaların kurulum dizinine taşınması + manifest, yeniden deneme/kaldırma, toparlama, Kurulu Modeller sayfası | Doğrulanmış Whisper indirmesi arayüzden kurulur, duman testi MPS'i görür; başarısız kurulum indirmeye dokunmaz | 02.06 | ✅ |

Taslak: 02.08 Runtime Manager + JSON-RPC runtime host · 02.09 Resource Manager + donanım uyumluluğu · 02.10 Model aktivasyonu + global aktif model durumu · 02.11 Job Queue sayfası · 02.12 Faz kapanışı

## Phase 03 — Voice Cloning (taslak)

03.01 Audio upload + güvenli doğrulama · 03.02 Mikrofon kaydı · 03.03 Ses analizi (loudness, clipping, gürültü, sessizlik) · 03.04 Whisper STT runtime (transcript) · 03.05 Onay (consent) akışı · 03.06 Voice profile CRUD + wizard UI · 03.07 Anka TTS adapter (MPS doğrulaması) · 03.08 XTTS-v2 adapter · 03.09 Voice-model binding + conditioning · 03.10 Önizleme üretimi · 03.11 Faz kapanışı

## Phase 04–07

Faz başlamadan önce ayrıntılandırılacak.
