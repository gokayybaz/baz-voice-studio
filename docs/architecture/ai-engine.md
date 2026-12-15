# AI Engine Mimarisi — Python

## 1. Rol

AI engine yalnızca şunlardan sorumludur: model yükleme/boşaltma, çıkarım (TTS, VC, STT, enhancement), ses analizi ve işleme, cihaz ve bellek yönetimi. Kalıcı durum tutmaz; veritabanına bağlanmaz. Go backend'in localhost üzerindeki dahili HTTP API'si (`contracts/engine.openapi.yaml`) ile konuşur.

| Konu | Seçim |
|------|-------|
| Python | 3.12 (orkestratör). Model runtime'ları modelin gerektirdiği sürümü kullanabilir (ör. 3.11) |
| Paket yönetimi | **uv** — hızlı, kilit dosyalı, model başına izole venv oluşturabilir |
| HTTP | FastAPI + uvicorn, SSE ile ilerleme akışı |
| Ses | soundfile, librosa, torchaudio, FFmpeg (subprocess, shell yok) |
| Log | structlog (JSON) |
| Test | pytest |

## 2. İki Katmanlı Süreç Modeli (ADR-004)

```
┌──────────────────────────── ai-engine (orkestratör, hafif venv) ───────────────────────────┐
│ FastAPI  ·  model_registry  ·  model_manager  ·  runtime_manager  ·  device_manager        │
│ resource_manager  ·  audio/ (analiz, dönüştürme — torch gerektirmeyen işler)               │
└──────────────┬─────────────────────────────┬───────────────────────────────┬───────────────┘
               │ JSON-RPC (stdio)            │                               │
   ┌───────────▼──────────┐      ┌───────────▼──────────┐        ┌───────────▼──────────┐
   │ runtime: anka        │      │ runtime: xtts        │        │ runtime: whisper     │
   │ venv: f5/anka deps   │      │ venv: coqui-tts deps │        │ venv: mlx-whisper /  │
   │ device: mps          │      │ device: mps/cpu      │        │ faster-whisper       │
   └──────────────────────┘      └──────────────────────┘        └──────────────────────┘
```

**Neden?** TTS modelleri birbiriyle çakışan bağımlılıklar ister (farklı `transformers`, `torch`, `numpy` sürümleri). Tek bir ortamda hepsini barındırmak kırılgandır. Her model:

- `baz-data/models/environments/<kurulum_id>/` altında kendi `uv` venv'ine sahip olur (kurulum başına; ortamı backend worker'ı `registry/runtimes/<runtime>/uv.lock`'tan kurar, engine hazır ortamdan süreç başlatır — 02.07, ADR-030),
- ayrı bir **süreç** olarak çalışır → bir modelin çökmesi veya bellek sızıntısı diğerlerini etkilemez,
- boşaltma (unload) gerçekten belleği iade eder (süreç sonlandırılır; PyTorch MPS önbelleği kesin olarak serbest kalır).

Runtime süreci, orkestratörle aynı repodaki küçük `runtime_host` paketini + ilgili adapter'ı çalıştırır.

## 3. Engine Bileşenleri

| Dosya | Sorumluluk |
|-------|------------|
| `engine/model_registry.py` | Kurulu modellerin manifest'lerini okur (Go backend'in yazdığı `manifest.json`) |
| `engine/model_manager.py` | Yükle/boşalt kararları, aktif modeller, LRU boşaltma |
| `engine/runtime_manager.py` | Runtime süreçlerini başlatır, health-check eder, RPC yönlendirir, çökmeyi algılar |
| `engine/device_manager.py` | Kullanılabilir backend'leri tespit eder: `mps`, `mlx`, `cuda`, `cpu`. Apple Silicon'da CUDA asla seçilmez. Orkestratörde platform düzeyinde tespit yapar (ADR-014) — **01.04'te uygulandı** |
| `engine/resource_manager.py` | Bellek bütçesi: unified memory, model başına **ölçülmüş** RSS, eşzamanlı model limiti |

### Bellek bütçesi (M4 Pro 24 GB)

- Sistem + uygulamalar için güvenlik payı: varsayılan 8 GB (ayarlanabilir).
- Model yükleme öncesi: `available = toplam - payı - yüklü modellerin ölçülmüş RSS'i`. Yetersizse en eski boşta model boşaltılır veya `MODEL_INSUFFICIENT_MEMORY` döner.
- Bir modelin bellek ihtiyacı ilk yüklemede **ölçülür** ve `model_installations.measured_memory_mb` alanına yazılır; parametre sayısından tahmin yalnızca ilk sefer için "tahmini" etiketiyle gösterilir.

## 4. Adapter Arayüzü

```python
class ModelAdapter(Protocol):
    """Tüm adapter'ların ortak sözleşmesi (runtime süreci içinde çalışır)."""

    def load(self, config: LoadConfig) -> None: ...
    def unload(self) -> None: ...
    def health_check(self) -> HealthStatus: ...
    def get_capabilities(self) -> Capabilities: ...
    def validate_request(self, request: TaskRequest) -> list[ValidationIssue]: ...
    def get_metrics(self) -> RuntimeMetrics: ...
    def get_memory_usage(self) -> MemoryUsage: ...


class TTSAdapter(ModelAdapter, Protocol):
    def synthesize(self, request: SynthesisRequest, progress: ProgressSink) -> SynthesisResult: ...
    def prepare_voice(self, reference: VoiceReference) -> VoiceConditioning: ...  # model-özel conditioning


class STTAdapter(ModelAdapter, Protocol):
    def transcribe(self, request: TranscriptionRequest, progress: ProgressSink) -> Transcript: ...


class VoiceConversionAdapter(ModelAdapter, Protocol):
    def convert(self, request: ConversionRequest, progress: ProgressSink) -> ConversionResult: ...


class EnhancementAdapter(ModelAdapter, Protocol):
    def enhance(self, request: EnhancementRequest, progress: ProgressSink) -> EnhancementResult: ...
```

`Capabilities` dinamik UI'ın kaynağıdır:

```python
@dataclass
class Capabilities:
    tasks: list[Task]                      # tts, voice_cloning, stt, vc, enhancement, separation, vad
    languages: list[LanguageSupport]       # {code: "tr", level: "official" | "experimental"}
    devices: list[DeviceBackend]           # mps, mlx, cuda, cpu
    voice_cloning: VoiceCloningSpec | None # zero-shot? transcript gerekli mi? min/max referans süresi
    parameters: list[ParameterSpec]        # temperature, speed, top_p ... (tip, aralık, varsayılan)
    output_sample_rates: list[int]
    streaming: bool
```

Frontend, TTS Studio'daki ayar panelini tamamen `parameters` listesinden üretir; desteklenmeyen parametre gösterilmez.

## 5. Voice Profile ↔ Model Conditioning Ayrımı

```
voice_profile (modelden bağımsız: ad, dil, onay, referans kayıtlar, transcript)
   └── voice_model_binding (model_id + version başına)
         ├── status: pending | ready | incompatible | failed
         ├── conditioning_path: voices/embeddings/<voice>/<model>/...
         └── compatibility_report: { language: ok, reference_duration: ok, sample_rate: resampled }
```

Bir profil birden fazla modelle kullanılabilir; her model için `prepare_voice` ayrı çalışır ve uyumluluk açıkça raporlanır.

## 6. Model Yaşam Döngüsü

```mermaid
stateDiagram-v2
    [*] --> Available
    Available --> DownloadPending: indir
    DownloadPending --> Downloading
    Downloading --> Downloading: duraklat / devam et
    Downloading --> Verifying: tamamlandı
    Downloading --> Failed: ağ hatası (yeniden denenebilir)
    Downloading --> Available: iptal
    Verifying --> Installing: checksum OK
    Verifying --> Failed: checksum uyuşmazlığı
    Installing --> Installed: venv + paketler + smoke test OK
    Installing --> Failed
    Installed --> Loading: aktive et
    Loading --> Ready: health check OK
    Loading --> Failed: yükleme hatası / bellek yetersiz
    Ready --> Running: job başladı
    Running --> Ready: job bitti
    Ready --> Stopped: deaktive et / LRU boşaltma
    Stopped --> Loading: tekrar aktive et
    Installed --> Updating: yeni sürüm
    Updating --> Installed
    Updating --> Failed
    Installed --> Removing: kaldır
    Stopped --> Removing: kaldır
    Removing --> Available
    Failed --> DownloadPending: yeniden dene
    Failed --> Removing: temizle
```

Not: `Downloading` içindeki duraklatma ayrı bir alt durum (`paused`) olarak `model_downloads.status` alanında tutulur. `Running` durumundaki bir model kaldırılmak istenirse önce kullanıcı onayı alınır ve job'lar güvenli şekilde iptal edilir.

## 7. Başlangıç Model Kataloğu ve Doğrulama Durumu

> Aşağıdaki bilgiler **ön bilgidir**. Lisans, dil desteği ve MPS uyumluluğu Phase 02/03'te model kartları ve gerçek testlerle doğrulanana kadar UI'da "doğrulanmadı" olarak gösterilecektir.

| Model | Görev | Türkçe | Lisans (doğrulanacak) | Not |
|-------|-------|--------|------------------------|-----|
| Anka TTS (`anka-tts/v0.1`) | TTS + zero-shot cloning | Hedef dil | Doğrulanacak | F5-TTS tabanlı; MPS testi gerekli |
| XTTS-v2 (idiap/coqui-ai-TTS) | Çok dilli TTS + cloning | ✅ Resmi (model kartı, 17 dil) | ✅ Coqui Public Model License (ticari kullanım yok) | Katalogda (02.01). Lisans kısıtı UI'da belirtilecek |
| F5-TTS | Flow matching TTS + cloning | Temel model EN/ZH; Türkçe varyant doğrulanacak | `SWivid/F5-TTS` ağırlıkları CC-BY-NC-4.0 (HF etiketi, 2026-12-14) | Varyant bazlı kontrol |
| Qwen3-TTS | Çok dilli TTS, voice design, cloning | Resmi listede doğrulanmadan **gösterilmeyecek**; deneysel etiketlenebilir | Doğrulanacak | |
| Whisper large-v3 / turbo | STT | ✅ Resmi (model kartı) | ✅ turbo: MIT · large-v3: Apache-2.0 (HF etiketi, 2026-12-14) | turbo katalogda (02.01). macOS'ta mlx-whisper, Linux'ta faster-whisper |
| DeepFilterNet | Gürültü giderme | Dil bağımsız | Doğrulanacak | |
| Demucs | Kaynak ayrıştırma | Dil bağımsız | Doğrulanacak | |
| Silero VAD | Ses aktivite tespiti | Dil bağımsız | Doğrulanacak | |
