# Phase 01 — Foundation: Kapanış Raporu

**Durum:** Tamamlandı
**Tarih:** 2026-12-14
**Spike'lar:** 12/12

## Özet

Üç servis (Next.js web, Go API, Python AI engine) ve altyapı (PostgreSQL, Redis) birlikte çalışıyor. Ekranlarda yalnızca ölçülmüş ya da kaydedilmiş veri var:

- sistem durumu ve servis kontrolleri,
- donanım kaynakları ve canlı akış,
- engine'in tespit ettiği cihazlar,
- kalıcı sistem olayları.

Henüz ses klonlama, TTS ya da model indirme yok. Bu sayfalar fazlarını açıkça belirten yer tutucular olarak duruyor.

## Kabul kriterleri

| # | Kriter | Durum | Kanıt |
|---|--------|-------|-------|
| 1 | `make doctor` gerekli araçları doğrular | ✅ | Spike 01.01 |
| 2 | `make infra-up` ile PostgreSQL ve Redis sağlıklı başlar; migration'lar uygulanır | ✅ | Spike 01.05–01.06; CI `integration` işi |
| 3 | `make dev` ile web (3410), API (8410), engine (8420) başlar | ✅ | Spike 01.12'de eklendi. M4 Pro'da üç servis yanıt verdi; Ctrl+C ile tümü kapandı |
| 4 | `GET /api/v1/system/health` DB, Redis ve engine durumunu gerçek kontrollerle döner | ✅ | Spike 01.03–01.07; smoke testi |
| 5 | `/system/resources` ve SSE gerçek CPU/RAM/disk verir; ölçülemeyenler `null` + neden | ✅ | Spike 01.10 (ADR-022) |
| 6 | Engine gerçek cihaz tespiti yapar (M4 Pro'da `mps: true`, `cuda: false`) | ✅ | Spike 01.04; canlı: tercih MPS, CUDA yok |
| 7 | Kabuk: kenar çubuğu, mobil çekmece, inspector, koyu/açık tema, Türkçe | ✅ | Spike 01.08–01.09; İngilizce de eklendi |
| 8 | Genel Bakış gerçek sistem verisi + boş durumlar | ✅ | Spike 01.11 (ADR-023) |
| 9 | Lint, tip kontrolü, birim testleri, build ve Playwright smoke yeşil | ✅ | Bu raporun "CI" bölümü |

## Sayılarla

| Ölçüt | Değer |
|-------|-------|
| Go testleri (`-race`) | 102 |
| Web birim testleri (Vitest) | 260 |
| Playwright uçtan uca | 21 (masaüstü + mobil, axe WCAG 2.2 AA, iki tema) |
| Playwright smoke (gerçek yığın) | 3 |
| Python testleri (pytest) | 29 |
| Repo bütünlük kontrolleri | 93 |
| Mimari kararlar | ADR-001 … ADR-023 |
| Uygulanan API uçları | `/system/health`, `/system/resources`, `/system/engine`, `/system/activity`, `/events` (SSE) |

## Ölçülmüş değerler (M4 Pro, 24 GB)

- Kuyruk gecikmesi 90–275 ms, medyan 192 ms (10 ölçüm, Spike 01.06).
- Kaynak ölçümü 2 sn aralıkla. CPU, bellek, takas, disk ve bellek baskısı okunuyor.
- GPU kullanımı macOS'ta ölçülmüyor: yönetici yetkisi gerektiriyor ve BAZ bu yetkiyi istemiyor.

## Bilinçli sınırlar ve açık teknik borç

| ID | Konu | Hedef |
|----|------|-------|
| TD-001 | API kimlik doğrulaması yok; yalnızca localhost ve CORS | Phase 07 |
| TD-002 | Model lisansları ve Türkçe destek doğrulanmadı | Phase 02–03 |
| TD-004 | ESLint 10 eklenti uyumu (uyarı, kurallar çalışıyor) | İzleniyor |
| TD-005 | Dil tercihi kalıcı değil | Phase 02 (Ayarlar) |
| TD-006 | Ölçülemezlik nedenleri İngilizce arayüzde Türkçe | Phase 02 |

Ek sınırlar:

- **CI Linux'ta çalışıyor.** MPS, MLX ve macOS bellek baskısı orada test edilmiyor. Bunlar her spike'ta M4 Pro'da canlı doğrulandı.
- **Disk ölçümü**, API'nin çalışma dizinindeki dosya sisteminden yapılıyor. Model ve ses dizinleri Phase 02'de tanımlanınca onlarınki ölçülecek.

## CI

GitHub Actions, `main` dalına her push'ta ve her pull request'te 7 iş çalıştırıyor (ubuntu-24.04).

| Çalıştırma | Commit | Sonuç |
|------------|--------|-------|
| [49200235850](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49200235850) | `17586d8` | ❌ 6/7. Smoke testindeki bir seçici Mac'e özgü varsayım içeriyordu (bkz. spike-01.12) |
| [49200771278](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49200771278) | `6b2b698` | ✅ 7/7 |

Yeşil çalıştırmadaki işler: repo 38 sn · web 55 sn · e2e 94 sn · api 173 sn · engine 19 sn · entegrasyon 85 sn · smoke 126 sn.

## Phase 02'ye devredilenler

- Model registry, keşif ve indirme yöneticisi (02.01–02.06).
- İzole runtime ortamları (ADR-004) ve aktif model (02.07–02.10).
- İş Kuyruğu sayfası (02.11).
- Ayarlar sayfası ve dil tercihinin kalıcı olması (TD-005).
- Ölçülemezlik nedenlerinin neden kodu + istemci çevirisine geçmesi (TD-006).
