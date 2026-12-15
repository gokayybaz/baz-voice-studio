# Proje Durumu — BAZ Voice Studio

**Son güncelleme:** 2026-12-15
**Aktif faz:** Phase 02 — Model Infrastructure
**Aktif spike:** —
**Sıradaki spike:** 02.08 — Runtime Manager + JSON-RPC runtime host

## Phase 01 — Foundation

| Spike | Ad | Durum | Başlangıç | Tamamlanma | Commit | Testler | Sonraki |
|-------|----|-------|-----------|------------|--------|---------|---------|
| 01.01 | Monorepo Initialization | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `12bfdfc` | doctor ✔ · test-repo ✔ · shellcheck ✔ | 01.02 |
| 01.02 | Next.js Application Setup | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `1d7b54d` | tsc ✔ · eslint ✔ · prettier ✔ · vitest 6/6 ✔ · build ✔ · tarayıcı ✔ | 01.03 |
| 01.03 | Go Backend Bootstrap | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `d7b210e` | go test -race 39/39 ✔ · vet ✔ · golangci-lint ✔ · canlı endpoint ✔ · graceful shutdown ✔ | 01.04 |
| 01.04 | Python AI Engine Bootstrap | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `e532a36` | pytest 24/24 ✔ · ruff ✔ · mypy strict ✔ · canlı endpoint ✔ · M4 Pro: mps ✔ cuda ✘ | 01.05 |
| 01.05 | PostgreSQL Integration | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `f4c7085` | Go testleri ✔ · DB entegrasyon 6/6 ✔ · up/down/up ✔ · sqlc diff ✔ · canlı health (DB var/yok) ✔ | 01.06 |
| 01.06 | Redis Integration | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `697399c` | Go testleri ✔ · Redis entegrasyon 3/3 ✔ · uçtan uca ping ✔ · gömülü + ayrı worker ✔ · Redis kesintisi → degraded ✔ | 01.07 |
| 01.07 | Shared Configuration & Contracts | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `d1d0067` | Go/Python yanıtları sözleşmeye uyuyor ✔ · üretilen kod güncel ✔ · .env sözleşmesi ✔ · web 11/11 ✔ · canlı engine kontrolü ✔ | 01.08 |
| 01.08 | Design System | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `1668d55` | kontrast AA 17/17 ✔ · web 47/47 ✔ · ağsız build ✔ · tarayıcı: koyu/açık, dialog, odak, 375 px ✔ | 01.09 |
| 01.09 | Application Shell | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `6044cd1` | web 154/154 ✔ · Playwright 14/14 (gezinme, dil, tema, klavye, axe WCAG 2.2 AA, mobil) ✔ · statik build 75 sayfa ✔ · tarayıcı ✔ | 01.10 |
| 01.10 | Health & System Monitoring | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `5c2c54b` | Go 100/100 (sysmon, sözleşme, SSE, kapanış) ✔ · web 227/227 ✔ · Playwright 18/18 ✔ · canlı: M4 Pro ölçüm + SSE + engine MPS ✔ · API kesintisi/toparlanma ✔ | 01.11 |
| 01.11 | Overview Dashboard Foundation | ✅ Tamamlandı | 2026-12-13 | 2026-12-13 | `805f3c1` | Go 102/102 ✔ · web 260/260 ✔ · Playwright 21/21 (×5) ✔ · canlı: gerçek API + engine, koyu/açık, tr/en, 375 px ✔ | 01.12 |
| 01.12 | Phase 01 Closure | ✅ Tamamlandı | 2026-12-13 | 2026-12-14 | `17586d8`, `6b2b698` + rapor (`git log --grep "Spike 01.12"`) | GitHub Actions 7/7 ✔ (2. çalıştırma; 1.'si smoke'ta ❌) · `make smoke` 3/3 ✔ · `make dev` ✔ · `make test` ✔ · Playwright 21/21 ✔ | Phase 02 |

## Phase 02 — Model Infrastructure

| Spike | Ad | Durum | Başlangıç | Tamamlanma | Commit | Testler | Sonraki |
|-------|----|-------|-----------|------------|--------|---------|---------|
| 02.01 | Registry şeması + YAML katalog senkronu | ✅ Tamamlandı | 2026-12-14 | 2026-12-14 | `0d3e0f7`, `fc0d5d2` (`git log --grep "Spike 02.01"`) | GitHub Actions 7/7 ✔ (2. çalıştırma; 1.'si smoke'ta ❌) · registry birim 23/23 ✔ · DB senkron 4/4 (yaşam döngüsü, atomiklik, eşzamanlılık) ✔ · bozma testi 2/2 yakalandı ✔ · `make test` ✔ · `make test-integration` ✔ · `make smoke` ✔ · canlı: geçersiz katalogda API başlamadı ✔ | 02.02 |
| 02.02 | Model Explorer API (filtreler) | ✅ Tamamlandı | 2026-12-14 | 2026-12-14 | `4192ff9` | sözleşme testleri 6 ✔ · DB filtre testleri 18 durum + kaldırılan model ✔ · bozma testi 2/2 yakalandı ✔ · `make test` ✔ · `make test-integration` ✔ · `make smoke` 4/4 ✔ · canlı API ✔ | 02.03 |
| 02.03 | Model Explorer UI | ✅ Tamamlandı | 2026-12-14 | 2026-12-15 | `08a792b` | web 395/395 ✔ (yeni: filtre 15, özet 8, kaşif 13, istemci 3) · Playwright 28/28 (yeni 6: liste, filtre/adres, panel, axe ×2 tema, mobil, API kapalı) ✔ · bozma testi 2/2 yakalandı ✔ · `make test` ✔ · `make smoke` 5/5 ✔ · tarayıcı: gerçek API ✔ | 02.04 |
| 02.04 | Hugging Face Hub metadata | ✅ Tamamlandı | 2026-12-15 | 2026-12-15 | `2fcd9bc` | Go: hfhub, karşılaştırma + DB yaşam döngüsü, sözleşme ✔ · web 434/434 ✔ · Playwright 29/29 ✔ · bozma testi 2/2 yakalandı ✔ · `make test` ✔ · `make test-integration` ✔ · `make smoke` 6/6 ✔ · canlı: `registry hub-check` gerçek Hub'da 2/2 verified ✔ · tarayıcı ✔ | 02.05 |
| 02.05 | Download Manager | ✅ Tamamlandı | 2026-12-15 | 2026-12-15 | `b414c52` | Go: storage, indirici (Range, hata türleri), DB yaşam döngüsü (tamamlama/silme, duraklat-devam, iptal, hatalar, toparlama), sözleşme ✔ · web 477/477 ✔ · Playwright 30/30 ✔ · bozma testi 2/2 yakalandı ✔ · `make test` ✔ · `make test-integration` ✔ · `make smoke` 7/7 ✔ · canlı: Whisper 1,6 GB duraklat-devam ile indi, SHA-256 uyuştu; kapanış sonrası devam ✔ · tarayıcı ✔ | 02.06 |
| 02.07 | İzole runtime ortamı (uv venv) + Installation Manager | ✅ Tamamlandı | 2026-12-15 | 2026-12-15 | bu commit (`git log --grep "Spike 02.07"`) | Go: kurulum yaşam döngüsü (tamamlama/taşıma/manifest, ön koşullar, uv ve duman testi hataları, yeniden deneme, kapanış ve canlılık, geri taşıma, toparlama), gerçek uv ile kurulum, uç sözleşmesi, runtime tanımları ✔ · web 564/564 ✔ · Playwright 31/31 ✔ · bozma testi 9/9 yakalandı ✔ · `make test` ✔ · `make test-integration` ✔ · `make smoke` 8/8 ✔ · canlı: Whisper arayüzden kuruldu (777 MB ortam, duman testi 587 tensör, MPS) · tarayıcı ✔ | 02.08 |
| 02.06 | Checksum doğrulama + lisans onayı | ✅ Tamamlandı | 2026-12-15 | 2026-12-15 | `24dad1b` | Go: doğrulama (bozuk dosya → silinir → yalnızca o yeniden iner), katalog özeti farkı, doğrulamada duraklatma, yarıda kalan doğrulama, lisans (başlat/devam/geri alma/lisans değişimi/kaldırılmış model), uç sözleşmesi ✔ · web 508/508 ✔ · Playwright 30/30 ✔ · bozma testi 4/4 yakalandı ✔ · `make test` ✔ · `make test-integration` ✔ · `make smoke` 7/7 ✔ · canlı: Whisper yeniden doğrulandı, XTTS-v2 lisans onayıyla indi ve doğrulandı · tarayıcı ✔ | 02.07 |

## Fazlar

| Faz | Ad | Durum |
|-----|----|-------|
| 01 | Foundation | ✅ Tamamlandı (12/12) — [rapor](docs/reports/phase-01.md) |
| 02 | Model Infrastructure | 🔄 7/12 |
| 03 | Voice Cloning | ⬜ |
| 04 | TTS Studio | ⬜ |
| 05 | Audio Tools | ⬜ |
| 06 | Benchmark Lab | ⬜ |
| 07 | Production Readiness | ⬜ |

## CI

- GitHub Actions: `.github/workflows/ci.yml` (repo, web, e2e, api, engine, integration, smoke). Son durum: 7/7 yeşil ([çalıştırma 49427118202](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49427118202), Spike 02.06).

## Git

- Branch: `main`
- Remote: `origin` → https://github.com/gokayybaz/baz-voice-studio

## Portlar (ADR-012)

Web 3410 · API 8410 · AI engine 8420 · PostgreSQL 5442 · Redis 6389

## Açık Riskler

- Model lisansları ve Türkçe destek seviyeleri: katalogdaki 2 model için kaynaklı, diğerleri bekliyor (TD-002).
- Phase 07'ye kadar API kimlik doğrulaması yok, yalnızca localhost (TD-001).
- Dil tercihi kalıcı değil; Ayarlar sayfası Phase 02'ye alındı (TD-005). Phase 02 spike taslağında Ayarlar için ayrılmış bir spike yok; planlanması gerekiyor.
- Ölçüm nedenleri İngilizce arayüzde Türkçe görünüyor (TD-006).
- macOS'ta GPU kullanımı ölçülmüyor (yönetici yetkisi gerektirir; bilinçli karar, ADR-022).
