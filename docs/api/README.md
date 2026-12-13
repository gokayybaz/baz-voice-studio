# API Sözleşme Taslağı

Public API: `http://127.0.0.1:8410/api/v1`. **Uygulanan uçların kesin sözleşmesi [contracts/openapi.yaml](../../contracts/openapi.yaml)** dosyasındadır (engine için [contracts/engine.openapi.yaml](../../contracts/engine.openapi.yaml)). Aşağıdaki liste henüz uygulanmamış uçlar için taslaktır; her uç uygulandığı spike'ta önce sözleşmeye eklenir. Yanıt ve hata formatı için bkz. [backend.md](../architecture/backend.md#4-standart-api-yanıt-formatı).

Uzun işlemler `202 Accepted` + `{ "data": { "job_id": "..." } }` döner; ilerleme `GET /api/v1/events` (SSE) üzerinden yayınlanır.

## System

| Metot | Yol | Açıklama | Faz |
|-------|-----|----------|-----|
| GET | `/system/health` | Backend, DB, Redis, AI engine durumu | 01 ✅ |
| GET | `/system/activity?limit=` | Kalıcı sistem olay kaydı, yeniden eskiye (1–50, varsayılan 10; `payload` dışarıda). DB yoksa 503 (ADR-023) | 01 ✅ |
| GET | `/system/resources` | CPU, RAM, bellek baskısı, disk, GPU. Ölçülemeyen alan `null` + `unavailable[].reason`; ilk ölçümden önce 503 (ADR-022) | 01 ✅ |
| GET | `/system/engine` | AI engine durumu, tercih edilen cihaz, backend'ler, donanım. Engine kapalıyken de 200 (`status` nedeni söyler) | 01 ✅ |
| GET | `/system/workers` | Worker ve engine runtime süreçleri | 02 |
| GET | `/system/jobs` | Birleşik job listesi (filtrelenebilir) | 02 |
| GET | `/events` | SSE akışı. Uygulanan: `system.resources` (2 sn), olay veriyolundaki olaylar (`system.ping.completed`). Planlanan: `job.*`, `model.*`, `download.*` | 01 ✅ |

## Auth & Settings

| Metot | Yol | Açıklama | Faz |
|-------|-----|----------|-----|
| POST | `/auth/setup` | İlk kullanıcıyı oluştur (yalnızca kullanıcı yoksa) | 07* |
| POST | `/auth/login` · `/auth/logout` | Oturum | 07* |
| GET | `/auth/me` | Oturum bilgisi | 07* |
| GET/PATCH | `/settings` | Ayarlar | 01 |

\* Phase 01–06 boyunca API yalnızca localhost'a bağlıdır ve tek yerel kullanıcı otomatik oluşturulur; tam kimlik doğrulama Phase 07'de zorunlu hale gelir (bkz. ADR-007).

## Models

| Metot | Yol | Açıklama |
|-------|-----|----------|
| GET | `/models` | Katalog (filtre: task, language, device, cloning, license, size, architecture) |
| GET | `/models/{id}` | Model kartı + sürümler |
| GET | `/models/installed` | Kurulu modeller + aktivasyon durumu |
| POST | `/models/download` | `{model_version_id, accept_license: true}` → job |
| POST | `/models/downloads/{id}/pause` · `/resume` · `/cancel` · `/retry` | İndirme kontrolü |
| POST | `/models/{id}/activate` · `/deactivate` | Aktivasyon (job) |
| DELETE | `/models/{id}` | Kaldır (çalışan job varsa `409` + `force` onayı) |
| GET | `/models/{id}/status` | Yaşam döngüsü durumu |
| POST | `/models/import` | Manuel model içe aktarma |

## Voices

| Metot | Yol | Açıklama |
|-------|-----|----------|
| GET/POST | `/voices` | Liste / oluştur (onay kaydı zorunlu) |
| GET/PATCH/DELETE | `/voices/{id}` | Profil |
| POST | `/voices/{id}/references` | Referans ses ekle (audio_asset_id) |
| POST | `/voices/{id}/bindings` | Model için conditioning hazırla (job) |
| POST | `/voices/{id}/preview` | Önizleme üretimi (job) |
| GET | `/voices/{id}/export` | Profili dışa aktar (zip) |

## TTS / Generations

| Metot | Yol | Açıklama |
|-------|-----|----------|
| POST | `/tts/generate` | `{text, voice_id, model_version_id, language, settings, project_id?}` → job |
| GET | `/tts/jobs/{id}` | Job durumu + sonuçlar |
| POST | `/tts/jobs/{id}/cancel` | İptal |
| GET | `/tts/history` | Geçmiş (cursor sayfalama) |

## Audio

| Metot | Yol | Açıklama |
|-------|-----|----------|
| POST | `/audio/upload` | multipart; doğrulama + analiz job'u |
| GET | `/audio/{id}` | Metadata + analiz |
| GET | `/audio/{id}/stream` | Range destekli akış |
| GET | `/audio/{id}/waveform` | Önceden hesaplanmış peak verisi |
| POST | `/audio/{id}/process` | `{operations: [...]}` → job |
| GET | `/audio/{id}/download?format=wav` | Dışa aktarma |
| POST | `/stt/transcribe` | → job; çıktı TXT/SRT/VTT/JSON |

## Benchmarks

| Metot | Yol | Açıklama |
|-------|-----|----------|
| POST/GET | `/benchmarks` | Oluştur (job) / listele |
| GET | `/benchmarks/{id}` | Sonuçlar |
| GET | `/benchmarks/compare?ids=` | Karşılaştırma |
| POST | `/benchmarks/{id}/ratings` | İnsan MOS değerlendirmesi |

## Dahili Engine API (backend ↔ ai-engine)

`http://127.0.0.1:8420/v1` — `Authorization: Bearer $BAZ_ENGINE_TOKEN`

| Metot | Yol | Açıklama |
|-------|-----|----------|
| GET | `/health` | Engine + cihaz bilgisi (`mps`, `mlx`, `cuda`, `cpu`) |
| GET | `/runtimes` | Çalışan model runtime'ları, bellek |
| POST | `/runtimes/{model}/load` · `/unload` | Model yükle/boşalt |
| POST | `/tasks/{kind}` | `synthesize`, `transcribe`, `convert`, `enhance`, `analyze`, `process`, `prepare_voice` |
| GET | `/tasks/{id}/events` | SSE ilerleme |
| DELETE | `/tasks/{id}` | İptal |
| POST | `/environments/{model}/install` | İzole venv + bağımlılık kurulumu + smoke test |
