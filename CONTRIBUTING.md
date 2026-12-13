# Katkı Rehberi

## Geliştirme Yöntemi

Proje **Project → Phase → Spike → Task** hiyerarşisiyle yürütülür (bkz. [docs/development/spikes.md](docs/development/spikes.md)).

Her spike şu adımlarla ilerler:

1. **Analiz** — mevcut kod, bağımlılıklar, riskler
2. **Planlama** — hedef, görevler, etkilenen dosyalar, kabul kriterleri, test planı
3. **Uygulama** — yalnızca spike kapsamı; gereksiz refactoring yok
4. **Doğrulama** — unit + entegrasyon testleri, lint, type-check, build, endpoint ve tarayıcı kontrolü
5. **Dokümantasyon** — ilgili belgeler, `PROJECT_STATUS.md`, `CHANGELOG.md`, spike raporu (`docs/reports/`)
6. **Commit** — spike başına bir commit
7. **Push**

Testi başarısız olan spike tamamlanmış sayılmaz.

## Commit Mesajları

[Conventional Commits](https://www.conventionalcommits.org/) biçimi, **Türkçe** açıklama:

```
<tür>(<kapsam>): <kısa açıklama>
```

Türler: `feat`, `fix`, `refactor`, `docs`, `test`, `chore`, `build`, `ci`, `perf`.
Kapsamlar: `repo`, `frontend`, `backend`, `ai-engine`, `models`, `voices`, `tts`, `audio`, `benchmarks`, `system`, `infra`, `docs`.

Örnekler:

```
feat(backend): temel Go API altyapısı eklendi
fix(tts): MPS model yükleme hatası giderildi
docs(architecture): sistem mimarisi belgelendi
```

## Asla Commit Edilmeyecekler

- `.env` ve her türlü secret, API anahtarı, token
- Kişisel ses kayıtları (`*.wav`, `*.mp3`, ...) — test için yalnızca programla üretilmiş sentetik sesler `tests/fixtures/synthetic/` altında
- Model ağırlıkları (`*.safetensors`, `*.pt`, `*.bin`, ...)
- `baz-data/` dizini

`make test-repo` bu korumaları doğrular. Commit öncesi çalıştırın.

## Kod Standartları

- **TypeScript:** strict mode, ESLint + Prettier
- **Go:** idiomatic Go, `gofmt`, `go vet`, golangci-lint
- **Python:** type hint zorunlu, ruff + mypy
- Kod içi isimler İngilizce; kullanıcıya görünen metinler, dokümantasyon ve commit mesajları Türkçe.
- Geri döndürülemez işlemler (force push, geçmişi yeniden yazma) ekip onayı olmadan yapılmaz.
