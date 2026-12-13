# Yol Haritası

Hiyerarşi: **Project → Phase → Spike → Task**. Her spike tek bir ana amaca odaklanır, test edilir, belgelenir ve ayrı bir commit ile kapanır. Bir faz tamamlanmadan sonraki faza geçilmez.

| Faz | Ad | Hedef | Çıktı |
|-----|----|-------|-------|
| 01 | Foundation | Çalışan iskelet: monorepo, üç servis, DB, Redis, design system, uygulama kabuğu, gerçek sistem izleme | `make dev` ile açılan, gerçek health ve kaynak verisi gösteren uygulama |
| 02 | Model Infrastructure | Registry, HF entegrasyonu, Model Explorer, indirme/kurulum/aktivasyon, izole runtime'lar | Gerçek bir modeli indirip, doğrulayıp, kurup aktive edebilme |
| 03 | Voice Cloning | Ses yükleme/kayıt, analiz, transcript (Whisper), onay, ses profilleri, Anka + XTTS adapter'ları, önizleme | Kendi sesinden profil oluşturup önizleme üretme |
| 04 | TTS Studio | Editör, chunking, dinamik parametreler, job'lar, player, geçmiş, projeler, export | Uzun metinden WAV/MP3 üretip dışa aktarma |
| 05 | Audio Tools | STT, Audio Editor (FFmpeg), enhancement, analiz, VC altyapısı | Yüklenen sesi işleme ve yazıya dökme |
| 06 | Benchmark Lab | Türkçe test seti, metrikler (RTF, WER/CER, speaker similarity), MOS, karşılaştırma | Modelleri gerçek donanımda karşılaştırma |
| 07 | Production Readiness | Kimlik doğrulama, güvenlik sertleştirme, yedekleme, log, E2E, dokümantasyon | Uçtan uca test edilmiş sürüm |

Spike ayrıntıları: [spikes.md](spikes.md). Faz kabul kriterleri: [phases.md](phases.md).
