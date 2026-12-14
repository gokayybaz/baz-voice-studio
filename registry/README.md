# registry — Model Kataloğu

`catalog/*.yaml` dosyaları küratörlü model metadata'sıdır: lisans, diller ve destek seviyesi, cihazlar, indirilecek dosyalar ve SHA-256 özetleri. Backend her açılışta bunları doğrulayıp veritabanına senkronlar. Model ağırlıkları burada **tutulmaz**.

Kararlar: ADR-008, ADR-024 · Şema: [`contracts/registry.schema.json`](../contracts/registry.schema.json)

## Katalogdaki modeller

| Dosya | Görev | Lisans | Ticari kullanım | Türkçe |
|-------|-------|--------|-----------------|--------|
| `whisper-large-v3-turbo.yaml` | STT | MIT | İzin veriyor | Resmi (model kartı) |
| `xtts-v2.yaml` | TTS + ses klonlama | Coqui Public Model License | **İzin vermiyor** | Resmi (model kartı) |

Bilgiler model kartlarından ve Hugging Face API'sinden 2026-12-14'te alındı. Hiçbir modelin cihaz uyumluluğu BAZ'da henüz test edilmedi; hepsi `untested`.

## Yeni model eklemek

1. `catalog/<anahtar>.yaml` dosyasını oluşturun. Dosya adı `key` ile aynı olmalı.
2. Her iddianın kaynağını yazın: `license.source` ve `languages_source` (URL + kontrol tarihi).
3. Bilmediğinizi tahmin etmeyin:
   - Dil: yazar listelemiyorsa `experimental` ya da `unverified`.
   - Cihaz: BAZ'da test edilmediyse `untested`. Yazar destekliyor diyorsa `claimed`.
   - Lisans: ticari kullanım belirsizse `unknown`.
4. `source.revision` tam commit SHA'sı olmalı (dal adı değil). 10 MiB'tan büyük dosyalar için `sha256` zorunlu; Hugging Face'te dosya sayfasındaki LFS özetidir.
5. Doğrulayın:

   ```bash
   cd backend && go run ./cmd/server registry check
   ```

6. Hugging Face ile karşılaştırın (ağ gerekir; katalogu değiştirmez). Dosya eksik ya da boyut/SHA-256 farklıysa komut hata ile çıkar:

   ```bash
   cd backend && go run ./cmd/server registry hub-check <anahtar>
   ```

API bir sonraki açılışta modeli veritabanına ekler. Elle senkron ve durum:

```bash
cd backend && go run ./cmd/server registry sync
cd backend && go run ./cmd/server registry status
```

## Kurallar

- Katalogda yalnızca `.yaml` dosyaları bulunabilir. `.yml` veya başka bir dosya hata verir; sessizce atlanmaz.
- Tek bir geçersiz dosya bütün katalogu reddeder ve API başlamaz. Hata mesajı dosya ve alan yolunu verir.
- Dosyayı silmek modeli veritabanından silmez; model "kaldırıldı" olarak işaretlenir.
- `trust_remote_code: true` olan bir model kurulmadan önce kullanıcıdan açık onay alınır (ADR-009).
