# BAZ Voice Studio

> **Your Voice. Your Studio. Your AI.**

BAZ Voice Studio, tamamen kendi bilgisayarınızda çalışan bir **yerel AI ses prodüksiyon platformudur**. Kendi sesinizi klonlayabilir, açık kaynaklı TTS modellerini keşfedip indirebilir, bu modelleri yönetip karşılaştırabilir ve ses kayıtlarınızı tek bir stüdyoda işleyebilirsiniz.

**Local First · Privacy First · AI Powered · Modular Architecture · Professional Audio Experience**

Ses kayıtlarınız ve ses profilleriniz bilgisayarınızdan çıkmaz. Cloud entegrasyonları varsayılan olarak kapalıdır.

> ⚠️ **Durum:** Erken geliştirme aşaması. Phase 01 (Foundation) tamamlandı; sıradaki Phase 02 (Model Infrastructure). Henüz model indirme, ses klonlama veya TTS yok. Güncel ilerleme için [PROJECT_STATUS.md](PROJECT_STATUS.md).

## Bileşenler

| Dizin | Açıklama | Teknoloji |
|-------|----------|-----------|
| [`frontend/`](frontend) | Web arayüzü (yalnızca UI) | Next.js, React, TypeScript, Tailwind, shadcn/ui |
| [`backend/`](backend) | API, iş mantığı, job queue, model registry | Go, Chi, PostgreSQL, Redis (Asynq) |
| [`ai-engine/`](ai-engine) | Model çalıştırma ve ses işleme | Python 3.12, PyTorch (MPS/CUDA), MLX, uv |
| [`contracts/`](contracts) | Paylaşılan API sözleşmeleri | OpenAPI 3.1 |
| [`registry/`](registry) | Model kataloğu (metadata) | YAML |

## Hedef Donanım

- **Birincil:** Apple Silicon (M4 Pro, 24 GB Unified Memory) — MPS ve MLX backend'leri
- **İkincil:** NVIDIA GPU'lu Linux — CUDA

## Hızlı Başlangıç

Ön koşullar: Git, Node.js ≥ 24.15, pnpm ≥ 10, Go ≥ 1.26, uv, Docker Desktop. Opsiyonel: FFmpeg.

```bash
git clone <repo-url> baz-voice-studio
cd baz-voice-studio
make doctor
make setup      # .env oluşturur ve engine token'ı üretir
make install    # JS ve Python bağımlılıkları
make infra-up   # PostgreSQL ve Redis (Docker)
```

Tüm servisleri tek komutla başlatmak için (altyapı + engine + API + web; Ctrl+C ile durur):

```bash
make dev
```

Servisleri tek tek başlatmak da mümkündür. Web arayüzü için:

```bash
pnpm install
make web-dev
```

Ardından http://localhost:3410 adresini açın.

Go API'yi başlatmak için:

```bash
make api-dev
```

API açılırken PostgreSQL ve Redis'e bağlanır, bekleyen migration'ları uygular ve görev worker'ını aynı süreçte başlatır. Önce `make infra-up` çalışıyor olmalıdır. Kuyruğun uçtan uca çalıştığını görmek için: `cd backend && go run ./cmd/server queue ping`.

Sağlık kontrolü: http://127.0.0.1:8410/api/v1/system/health

AI engine'i başlatmak için:

```bash
make engine-dev
```

Engine yalnızca backend tarafından, `BAZ_ENGINE_TOKEN` ile çağrılır.

### Testler

```bash
make test          # birim testleri ve statik kontroller (Docker gerektirmez)
make test-all      # + sqlc tutarlılığı, entegrasyon ve uçtan uca testler
make smoke         # gerçek yığın: altyapı + API + engine + web, tarayıcıda (önce: make setup)
```

Her push ve pull request'te GitHub Actions aynı `make` hedeflerini çalıştırır ([.github/workflows/ci.yml](.github/workflows/ci.yml)).

### Portlar

| Servis | Port |
|--------|------|
| Web arayüzü | 3410 |
| Go API | 8410 |
| AI engine | 8420 |
| PostgreSQL (Docker) | 5442 |
| Redis (Docker) | 6389 |

Tüm servisler yalnızca `127.0.0.1`/`localhost` üzerinde dinler.

## Dokümantasyon

- [Sistem mimarisi](docs/architecture/overview.md)
- [Backend](docs/architecture/backend.md) · [Frontend ve design system](docs/architecture/frontend.md) · [AI Engine](docs/architecture/ai-engine.md)
- [Veritabanı](docs/architecture/database.md) · [Altyapı ve depolama](docs/architecture/infrastructure.md)
- [API sözleşme taslağı](docs/api/README.md)
- [Yol haritası](docs/development/roadmap.md) · [Fazlar](docs/development/phases.md) · [Spike'lar](docs/development/spikes.md)
- [Mimari kararlar (ADR)](docs/development/decisions.md) · [Teknik borç](docs/development/technical-debt.md)
- [Katkı rehberi](CONTRIBUTING.md) · [Değişiklik günlüğü](CHANGELOG.md)

## Sorumlu Kullanım

Ses klonlama yalnızca kendi sesiniz veya kullanım izni aldığınız sesler için yapılmalıdır. Uygulama, profil oluştururken açık onay ister.
