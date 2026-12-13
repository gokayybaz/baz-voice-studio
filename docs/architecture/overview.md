# BAZ Voice Studio — Sistem Mimarisi (Genel Bakış)

> **Your Voice. Your Studio. Your AI.**
> Local First · Privacy First · AI Powered · Modular Architecture · Professional Audio Experience

## 1. Ürün Vizyonu

BAZ Voice Studio, kullanıcının kendi bilgisayarında çalışan kişisel bir **AI ses prodüksiyon platformudur**. Basit bir TTS arayüzü değil; açık kaynaklı ses modellerini keşfetme, indirme, kurma, çalıştırma, karşılaştırma ve bunlarla ses üretme/işleme işlerini tek merkezden yöneten, genişletilebilir bir yerel stüdyodur.

Temel yetenekler:

| Alan | Yetenek |
|------|---------|
| Voice Studio | Kendi sesini klonlama, çoklu ses profili, TTS, Voice Conversion |
| Audio Tools | Audio Editor, Speech-to-Text, Audio Enhancement, Audio Analysis |
| AI Models | Model Explorer, indirme/kurulum, aktivasyon, Benchmark Lab |
| System | Donanım izleme, Job Queue, yerel API, ayarlar |

İlkeler:

1. **Local First** — Tüm çıkarım (inference) yerelde. Ağ erişimi yalnızca kullanıcı model indirirken veya açıkça etkinleştirdiği bir entegrasyonda kullanılır.
2. **Privacy First** — Ses kayıtları ve ses profilleri hiçbir zaman otomatik olarak dışarı gönderilmez. Cloud entegrasyonları varsayılan olarak kapalıdır.
3. **Modular AI** — Her model bir adapter arkasındadır; bir modelin desteklenmemesi veya çökmesi platformu durdurmaz.
4. **Dürüst UI** — Ölçülmeyen değer gösterilmez, çalışmayan buton bırakılmaz; tamamlanmamış özellik açıkça "Geliştirme aşamasında" olarak işaretlenir.

Birincil hedef donanım: **Apple Silicon MacBook Pro M4 Pro, 24 GB Unified Memory**. İkincil hedef: NVIDIA GPU'lu Linux.

## 2. Üst Düzey Mimari

```mermaid
flowchart LR
    subgraph Client["Tarayıcı"]
        WEB["frontend/ (Next.js App Router)<br/>Yalnızca UI katmanı"]
    end

    subgraph Host["Kullanıcının makinesi (127.0.0.1)"]
        API["backend/ (Go modüler monolit)<br/>REST + SSE · iş mantığı · kaynak sahibi"]
        WORKER["backend jobs worker<br/>(Asynq, aynı binary)"]
        ENGINE["ai-engine/ (Python orkestratör)<br/>FastAPI · device/resource manager"]
        RT1["Model runtime: anka<br/>(izole uv venv, ayrı süreç)"]
        RT2["Model runtime: xtts<br/>(izole uv venv, ayrı süreç)"]
        RT3["Model runtime: whisper<br/>(izole uv venv, ayrı süreç)"]
        FS[("baz-data/<br/>dosya sistemi")]
    end

    subgraph Docker["Docker Compose"]
        PG[("PostgreSQL")]
        RD[("Redis")]
    end

    HF["Hugging Face Hub /<br/>GitHub Releases"]

    WEB -- "HTTP/JSON + SSE" --> API
    API -- "pgx" --> PG
    API -- "enqueue" --> RD
    WORKER -- "dequeue" --> RD
    WORKER -- "HTTP/JSON + SSE (localhost)" --> ENGINE
    ENGINE -- "JSON-RPC (stdio)" --> RT1 & RT2 & RT3
    API --- FS
    ENGINE --- FS
    API -. "yalnızca model indirme" .-> HF
```

### Neden bu ayrım?

| Katman | Sorumluluk | Sorumlu olmadığı |
|--------|------------|------------------|
| **frontend** | Sunum, etkileşim, istemci tarafı önizleme (waveform, oynatma) | İş kuralları, veri kalıcılığı, ses işleme |
| **backend (Go)** | Tek doğruluk kaynağı: DB, dosya referansları, job yaşam döngüsü, model registry, indirme yöneticisi, kimlik doğrulama, sistem izleme, SSE olay yayını | ML çıkarımı |
| **ai-engine (Python)** | Model yükleme/boşaltma, çıkarım, ses analizi/işleme (FFmpeg, librosa), cihaz/bellek yönetimi | Veritabanı, kullanıcı, kalıcı job durumu |
| **model runtime** | Tek bir modelin bağımlılıkları ve çıkarımı | Başka modeller |

**Kural:** Python katmanı PostgreSQL'e bağlanmaz. Her kalıcı durum Go backend üzerinden yazılır. Böylece tek bir veri sahibi olur ve AI engine çökse bile veri tutarlı kalır.

## 3. Modüller Arası İletişim

```mermaid
sequenceDiagram
    autonumber
    participant UI as Frontend
    participant API as Go API
    participant Q as Redis (Asynq)
    participant W as Go Worker
    participant E as AI Engine
    participant R as Model Runtime

    UI->>API: POST /api/v1/tts/generate
    API->>API: Doğrulama + generation_jobs kaydı (queued)
    API->>Q: Enqueue tts:generate {job_id}
    API-->>UI: 202 Accepted {job_id}
    UI->>API: GET /api/v1/events (SSE)
    W->>Q: Dequeue
    W->>E: POST /v1/tasks/synthesize
    E->>R: rpc synthesize(request)
    R-->>E: progress / chunk / result (WAV yolu)
    E-->>W: SSE progress + completed
    W->>API: Job durumu güncelle (DB) + olay yayınla
    API-->>UI: event: job.progress / job.completed
    UI->>API: GET /api/v1/audio/:id/stream
```

İletişim kuralları:

- **Uzun işlemler asla açık HTTP isteğinde beklenmez.** API `202 + job_id` döner; ilerleme SSE (`/api/v1/events`) veya polling ile takip edilir.
- **Go → Python:** localhost HTTP/JSON (FastAPI). Senkron uçlar yalnızca hızlı işlemler için (health, capabilities); çıkarım `task` olarak başlatılır ve SSE ile izlenir. İleride gRPC'ye geçiş, sözleşme `contracts/engine.openapi.yaml` ile sabit tutulduğu için yerel bir değişikliktir.
- **Python orkestratör → Model runtime:** her model kendi `uv` sanal ortamında ayrı bir süreç olarak çalışır; stdin/stdout üzerinden satır bazlı JSON-RPC. Ses verisi asla bu kanaldan geçmez, yalnızca dosya yolları.
- **İptal:** API job'u `cancelling` yapar → worker engine'e `DELETE /v1/tasks/{id}` gönderir → orkestratör runtime'a `cancel` RPC'si yollar; yanıt vermezse süreç sonlandırılır (SIGTERM → SIGKILL) ve model `stopped` durumuna geçer.

## 4. Donanım ve Çalışma Ortamı

| Bileşen | macOS (M4 Pro) | Linux + NVIDIA |
|---------|----------------|----------------|
| PostgreSQL, Redis | Docker Compose | Docker Compose |
| Go backend | Yerel binary (Docker opsiyonel) | Yerel veya Docker |
| Next.js | Yerel (`pnpm dev`) | Yerel veya Docker |
| AI engine | **Yerel (zorunlu)** — Docker, macOS'ta Metal/MPS'e erişemez | Yerel veya Docker + `nvidia-container-toolkit` |

Execution backend'leri ayrı kavramlardır: `mps` (PyTorch Metal), `mlx` (Apple MLX), `cuda`, `cpu`. Apple Silicon'da CUDA hiçbir zaman seçilmez. Her adapter desteklediği backend'leri bildirir; `device_manager` donanım + model uyumluluğuna göre seçer.

## 5. Ayrıntılı Belgeler

- [backend.md](backend.md) — Go modüler monolit
- [frontend.md](frontend.md) — Next.js, design system, sayfa haritası
- [ai-engine.md](ai-engine.md) — Python engine, adapter mimarisi, model yaşam döngüsü
- [database.md](database.md) — ER diyagramı ve tablolar
- [infrastructure.md](infrastructure.md) — Monorepo, depolama, Docker, güvenlik
- [../api/README.md](../api/README.md) — API sözleşme taslağı
- [../development/roadmap.md](../development/roadmap.md) — Faz ve spike yol haritası
