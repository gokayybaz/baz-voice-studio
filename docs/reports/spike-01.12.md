# Spike 01.12 — Phase 01 Closure

**Durum:** Tamamlandı
**Tarih:** 2026-12-14

## Analiz

- **Mevcut e2e testleri API'yi taklit ediyor.** Üç servisin ve altyapının birlikte çalıştığını kanıtlayan bir test yoktu. Bunun için taklitsiz bir smoke testi gerekiyordu.
- **Faz kabul kriteri 3 karşılanmıyordu.** `make dev` ile üç servisin birlikte başlaması isteniyordu, ama `make dev` hedefi hiç yoktu. Bu spike'ta eklendi.
- **İlke: yerel = CI.** Her CI işi, yerelde de çalışan bir `make` hedefini çağırıyor. Ayrı bir CI mantığı yok.

## Yapılanlar

- **GitHub Actions** (`.github/workflows/ci.yml`), 7 iş:
  - `repo`: repo bütünlüğü + sözleşmeler
  - `web`: tip, lint, biçim, birim testleri, build
  - `e2e`: Playwright
  - `api`: gofmt, vet, golangci-lint v2.12.2, testler
  - `engine`: ruff, mypy, pytest
  - `integration`: compose ile PostgreSQL + Redis, sqlc tutarlılığı
  - `smoke`: gerçek yığın
- **CI ayarları:**
  - Ortak kurulum `.github/actions/setup`'ta toplandı (Node 24 + pnpm, Go, uv; önbellekli).
  - Action'lar tam commit SHA'sına sabitlendi.
  - İş akışı yalnızca okuma izniyle çalışıyor (`contents: read`).
  - Aynı daldaki eski çalıştırma iptal ediliyor.
  - Hata durumunda Playwright raporu ve smoke günlükleri artefakt olarak 7 gün saklanıyor.
- **`make smoke`** (`scripts/smoke.sh`):
  - Altyapıyı, AI engine'i, API'yi ve web production build'ini başlatıyor.
  - API'nin engine'e ulaştığını ve ilk ölçümü aldığını bekliyor.
  - Playwright ile taklitsiz doğruluyor: API uçları, Genel Bakış, Donanım İzleme.
  - Yalnızca kendi başlattığı süreçleri kapatıyor. 8410, 8420 veya 3410 portu doluysa hiçbir şeyi durdurmadan çıkıyor.
- **`make dev`** (`scripts/dev.sh`):
  - Altyapı, engine, API ve web'i birlikte başlatıyor; çıktılar `[engine]`, `[api]`, `[web]` önekli.
  - Bir servis çökerse diğerlerini de kapatıyor.
  - Ctrl+C temiz çıkıyor (kod 0).
  - macOS'taki bash 3.2 ile uyumlu.
- **Playwright fixture'ı:** Taklitsiz `live` modu eklendi. Ana e2e yapılandırması smoke klasörünü dışarıda bırakıyor.
- **Dokümanlar:** README'ye `make dev`, test komutları ve CI eklendi. Test stratejisine komut ↔ CI işi tablosu eklendi. Faz kapanış raporu: `docs/reports/phase-01.md`.

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| `make smoke` (M4 Pro) | 3/3; kapanışta hiçbir port açık kalmadı |
| Port koruması | 3410 doluyken betik hiçbir süreci durdurmadan çıktı; mevcut süreç çalışmaya devam etti |
| `make dev` (M4 Pro) | API ve web 200, engine `ok` (MPS). Ctrl+C sonrası tüm portlar kapandı, çıkış kodu 0 |
| shellcheck | `dev.sh` ve `smoke.sh` temiz |
| `make test` | Geçti |
| Playwright e2e | 21/21 |
| GitHub Actions, 1. çalıştırma ([49200235850](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49200235850)) | ❌ 6/7, smoke başarısız (aşağıda) |
| GitHub Actions, 2. çalıştırma ([49200771278](https://github.com/gokayybaz/baz-voice-studio/actions/runs/49200771278)) | ✅ 7/7 |

## Spike sırasında bulunan hatalar

1. **Smoke testi CI'da kırıldı (Mac'e özgü varsayım):**
   - Linux'ta tercih edilen cihaz CPU olduğu için "cpu" hem tercih rozetinde hem cihaz listesinde geçiyordu; seçici iki öğeyle eşleşti.
   - Düzeltme `6b2b698`: artık cihaz listesindeki CPU öğesinin "Kullanılabilir" olduğu doğrulanıyor. Bu her platformda geçerli.
2. **`make dev`, Ctrl+C sonrası yanlış hata veriyordu:** "Bir servis durdu" yazıp 1 koduyla çıkıyordu, çünkü kesme sinyali tuzağı temizlikten sonra betikten çıkmıyordu. Artık temiz çıkıyor.
3. **bash 3.2 (macOS):**
   - `set -u` ile boş dizi hata veriyordu.
   - `wait -n` yok; bunun yerine süreçler yoklanıyor.
4. **Smoke testinde bellek seçicisi** takas satırıyla da eşleşiyordu; tam eşleşmeye çevrildi.

## Kararlar ve notlar

- CI'da Apple Silicon'a özgü yollar (MPS, MLX, macOS bellek baskısı) test edilmiyor. Bunlar her spike'ta M4 Pro'da canlı doğrulandı.
- actionlint ile iş akışı denetimi bu oturumda çalıştırılamadı. İş akışı YAML olarak ayrıştırıldı ve asıl doğrulama GitHub'daki gerçek çalıştırmayla yapıldı (7/7).

## Sonraki adım

Phase 02 — Model Infrastructure, ilk spike: 02.01 Registry şeması + YAML katalog senkronu.
