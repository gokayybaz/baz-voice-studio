# Teknik Borç

| ID | Açıklama | Kaynak | Hedef faz | Durum |
|----|----------|--------|-----------|-------|
| TD-001 | Phase 07'ye kadar API kimlik doğrulaması yok; yalnızca localhost bağlaması ve CORS ile korunuyor | ADR-007 | 07 | Açık |
| TD-002 | Model lisansları ve Türkçe destek seviyeleri henüz doğrulanmadı | ai-engine.md §7 | 02–03 | Kısmen (02.01: Whisper large-v3-turbo ve XTTS-v2'nin lisansı ve dil listesi model kartından kaynaklı olarak katalogda; Anka TTS, F5-TTS varyantları, Qwen3-TTS ve yardımcı modeller bekliyor) |
| TD-003 | Yazı tipleri `next/font/google` ile build sırasında indiriliyor; çevrimdışı build başarısız olur. Yerel font dosyalarına geçilecek | Spike 01.02 | 01 (01.08) | Kapandı (01.08: `geist` + `@fontsource-variable/jetbrains-mono`; ağsız build doğrulandı) |
| TD-004 | `eslint-config-next` içindeki react/import/jsx-a11y eklentileri ESLint 10'u resmi olarak desteklemiyor (peer uyarısı); kurallar çalışıyor | Spike 01.02 | Eklenti güncellemesi | İzleniyor |
| TD-005 | Dil tercihi kalıcı değil; `/` her zaman Türkçe açılır. Ayarlar sayfasıyla (backend `settings`) kullanıcı tercihi olarak saklanacak | Spike 01.09 (ADR-021) | 02 | Açık |
| TD-006 | Ölçülemezlik ve backend kullanılabilirlik nedenleri (`unavailable[].reason`, engine `backends[].reason`) backend'de Türkçe metin olarak üretiliyor; İngilizce arayüzde de Türkçe görünüyor. Neden kodu + istemci çevirisi gerekiyor | Spike 01.10 (ADR-022) | 02 | Açık |
| TD-007 | Hugging Face kontrolünün (`hub.last_error`) ve model indirmenin (`download.error`, 02.05) hata metni backend'in teknik metni; İngilizce arayüzde de Türkçe başlıyor (TD-006 ile aynı çözüm: neden kodu + istemci çevirisi) | Spike 02.04 (ADR-027) | 02 | Açık |
