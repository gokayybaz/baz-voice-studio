# Fazlar

## Phase 01 — Foundation

**Hedef:** Üç servisin (frontend, backend, ai-engine) ve altyapının (PostgreSQL, Redis) birlikte ayağa kalktığı, design system ve uygulama kabuğunun hazır olduğu, sistem kaynaklarının gerçek verilerle izlendiği sağlam bir temel.

**Spike'lar ve bağımlılıklar:**

```mermaid
flowchart TD
    S01["01.01 Monorepo Initialization"]
    S02["01.02 Next.js Application Setup"]
    S03["01.03 Go Backend Bootstrap"]
    S04["01.04 Python AI Engine Bootstrap"]
    S05["01.05 PostgreSQL Integration"]
    S06["01.06 Redis Integration"]
    S07["01.07 Shared Configuration & Contracts"]
    S08["01.08 Design System"]
    S09["01.09 Application Shell"]
    S10["01.10 Health & System Monitoring"]
    S11["01.11 Overview Dashboard Foundation"]
    S12["01.12 Phase 01 Closure: CI + E2E Smoke"]

    S01 --> S02 & S03 & S04
    S03 --> S05 --> S06
    S03 & S04 & S02 --> S07
    S02 --> S08 --> S09
    S06 & S07 --> S10
    S09 & S10 --> S11 --> S12
```

> Not: Örnek listede "Application Shell" Design System'den önce geliyordu. Kabuk, token ve temel bileşenlere bağımlı olduğu için sıra **01.08 Design System → 01.09 Application Shell** olarak değiştirildi.

**Kabul kriterleri:**

1. `make doctor` gerekli tüm araçları doğrular.
2. `make infra-up` ile PostgreSQL ve Redis sağlıklı başlar; migration'lar uygulanır.
3. `make dev` ile frontend (3000), backend (8080), ai-engine (8090) başlar.
4. `GET /api/v1/system/health` DB, Redis ve AI engine durumunu **gerçek** kontrollerle döner.
5. `GET /api/v1/system/resources` ve SSE akışı gerçek CPU/RAM/disk verisi verir; ölçülemeyen değerler `null` + "ölçülemiyor" olarak gösterilir.
6. AI engine `GET /v1/health` gerçek cihaz tespiti yapar (M4 Pro'da `mps: true`, `cuda: false`).
7. Uygulama kabuğu: sidebar (tüm gruplar), drawer (mobil), inspector, dark/light tema, Türkçe i18n.
8. Genel Bakış sayfası gerçek sistem verisi + boş durumlar (henüz üretim yok) gösterir.
9. Lint, type-check, unit testler, build ve Playwright smoke testi yeşil.

**Teknik riskler:**

| Risk | Etki | Önlem |
|------|------|-------|
| macOS'ta MPS/GPU kullanımının doğrudan ölçülememesi | Monitor'de eksik veri | `powermetrics` root gerektirir; ölçülemiyorsa gösterilmez, sahte değer yok |
| Node 25 (current, LTS değil) ile Next.js uyumsuzluğu | Build hataları | `engines` alanı + `.nvmrc` ile LTS (22/24) önerisi; sorun çıkarsa belgelenir |
| Docker Desktop kaynak tüketimi | 24 GB RAM baskısı | Yalnızca PG + Redis Docker'da, bellek limitleri compose'da |

**Tamamlanma:** Tüm spike'lar "Tamamlandı", kabul kriterleri doğrulandı, faz kapanış raporu `docs/reports/phase-01.md`.

## Phase 02–07

Ayrıntılı spike listeleri ilgili faz başlamadan önce bu dosyaya eklenecek (bkz. [roadmap.md](roadmap.md) ve [spikes.md](spikes.md) taslağı).
