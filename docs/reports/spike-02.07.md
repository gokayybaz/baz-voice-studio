# Spike 02.07 — İzole runtime ortamı (uv venv) + Installation Manager

**Durum:** Tamamlandı
**Tarih:** 2026-12-15
**Karar:** ADR-030

## Analiz

- **Neye dayanıyor:** 02.01 kataloğu (sürüm başına `runtime`), 02.05–02.06 indiricisi (doğrulanmış dosyalar, Asynq görevi, koşullu durum yazımı, açılışta toparlama), SSE olay veriyolu.
- **Zorluklar:**
  - Modellerin paketleri birbiriyle çakışıyor; her makinede aynı sürümler kurulmalı.
  - Kurulumun doğrulaması modeli belleğe yüklemeden yapılmalı (dakikalar sürmesin, bellek 02.09'da).
  - Kurulum birkaç dosya sistemi adımı ve bir veritabanı yazımı: yarıda kalırsa (kapanış, çökme, DB kopması) dosyalar ve kayıt tutarlı kalmalı.
  - İndirme ile kurulum arasındaki ilişki: kurulum kaynağını silmemeli, kurulu sürüm yeniden indirilmemeli.
- **Kapsam sınırı:** Runtime süreci ve modeli yükleme 02.08'de, bellek ölçümü ve donanım uyumluluğu 02.09'da. CUDA tekerlekleri ve Python sürümü dışı runtime'lar yok.

## Yapılanlar

- **Runtime tanımları (`registry/runtimes/`):** `transformers` (torch 2.15.0, transformers 5.27.1; 62 paket kilitli) ve `coqui-tts` (coqui-tts 0.28.0; 123 paket kilitli). Her biri `pyproject.toml`, `.python-version`, `uv.lock`, `smoke.py`. `smoke.py` modeli yüklemeden paketleri, yapılandırmayı (`AutoConfig` / `XttsConfig`, yalnızca yerel dosyalar) ve ağırlıkları (safetensors başlıkları) ya da gerekli dosyaları denetler, MPS/CUDA'yı raporlar.
- **Veritabanı:** `00006_model_installations.sql`: `model_installations` (+ görünüm): durum, deneme, adım, runtime, kaynak indirme, revizyon ve dosyalar, ortam ve model dizini, Python sürümü, paket listesi, duman testi sonucu. Kurulu satırda `installed_at` zorunlu; kaynak indirme kurulana kadar zorunlu. Kurulumu tamamlayan ifade indirme kaydını da siler. İndirme sorguları: kurulu sürüm işaretli, kurulumun kaynağı olan indirme silinmez ve yeniden doğrulanmaz.
- **Kurulum yöneticisi (`internal/install`):**
  - Görev `model:install` (deneme başına tekil görev kimliği, Asynq yeniden denemesi yok).
  - Adımlar: `environment` (`uv sync --frozen`, `uv pip list`), `smoke` (ortamın Python'u, ağ kapalı, yalıtılmış), `finalize` (taşıma, kilit dosyasını silme, `manifest.json`, tamamlama; başarısızsa geri taşıma).
  - `Commander` arayüzü: testlerde sahte, gerçekte süreç grubunda çalışan komut (iptal hepsini durdurur, çıktının son 1 MiB'ı tutulur). Kurulum günlüğü `logs/install-<id>.log`.
  - Canlılık sinyali, sahipsiz kurulumların başarısız sayılması, bekleyenlerin yeniden kuyruğa alınması, yarıda kalan kaldırmaların bitirilmesi.
  - Servis: başlat (doğrulanmış indirme ve runtime tanımı şartı), yeniden dene, kaldır, liste.
- **API:** `POST /models/{key}/versions/{version}/install` (202), `GET /installations`, `GET /installations/{id}`, `POST /installations/{id}/retry`, `DELETE /installations/{id}`, 409 `DOWNLOAD_REQUIRED`, `model.installation.updated` olayı, sürüm ayrıntısında `installation`. Kurulu sürümü indirmek 409. Yeni değişken `BAZ_UV_PATH`.
- **Arayüz:**
  - Sürüm ayrıntısında "Kurulum" bloğu: doğrulanmış indirmede "Kur"; adımlar (süren adım `aria-current="step"`); kurulu: tarih, runtime, Python, ana paketler, toplam paket, hızlandırıcılar, duman testi kontrolleri, onaylı "Kaldır"; başarısız: neden, başarısız kontrolün ayrıntısı, "Yeniden dene". Kurulum varken indirme bloğu gizli.
  - "Kurulu Modeller" sayfası (yer tutucu değil): kurulumlar canlı durumlarıyla, ortam özeti, ayrıntıya bağlantı; boşken Model Kaşifi'ne yönlendirme.
- **Belgeler:** ADR-030; veritabanı, backend, altyapı ve AI engine mimarisi; `registry/runtimes/README.md`; backend README ve `.env.example` (`BAZ_UV_PATH`).

## Doğrulama

| Kontrol | Sonuç |
|---|---|
| Go DB (`install`, yarış denetimiyle) | ✔ Tamamlanma: dosyalar taşınır, kilit dosyası silinir, manifest, indirme kaydı silinir, komut argümanları ve ortamı (kilitli kurulum, ortam yönlendirmesi, ağsız ve yalıtılmış duman testi), günlük; kaldırma ve sonrasında yeniden indirme şartı · ön koşullar (indirme yok/duraklatılmış/doğrulanmamış, runtime yok, geçersiz runtime adı) kayıt açmaz · uv hatası, başarısız duman testi, okunamayan çıktı, uv yok, kuyruk yok → başarısız, indirme yerinde, yeniden denenince kurulur · kapanışta bağlam hatası ve canlılık sinyali, taşınmış dosyalarla devam · kayıt yazılamazsa geri taşıma · toparlama |
| Gerçek uv | ✔ Bağımlılıksız bir runtime çevrimdışı kilitlenip gerçek `uv sync` + duman testiyle kuruldu (`pyvenv.cfg`) |
| Go sözleşme (`internal/app`) ve katalog | ✔ Kurulum uçları, hata kodları (iç hata sızmaz), ayrıntıda kurulum, adım yalnızca kurulurken; kurulu sürümü indirme 409; her runtime'ın tanımı var |
| Birim testleri (web) | 564/564 ✔ (`--maxWorkers=4`; aşağıya bakın). Yeni: blok görünürlüğü, Kur → adımlar, `DOWNLOAD_REQUIRED`, kurulu görünüm + kaldırma, başarısız + yeniden deneme, SSE ile adım ve kurulu geçişi, eski olay koruması, Kurulu Modeller listesi, boş ve hata durumları |
| Playwright (taklit API) | 31/31 ✔. Yeni: kur → Kurulu Modeller → ayrıntı → onayla kaldır, axe |
| Bozma testleri | 9/9 yakalandı (2'si ilk denemede kaçtı, testler eklendi): ağsız duman testi, kilit dosyası, başarısız duman testi, geri taşıma; kurulunca indirmenin kalkması, hızlandırıcı sırası, indirme bloğunun gizlenmesi, eski olay koruması |
| `make test`, `make test-integration` (migration 1→6 ve geri), `make db-check`, `make contracts-check`, `make api-check`, `make test-repo` | ✔ |
| `make smoke` | ✔ 8/8 (yeni: süren indirme 409 `DOWNLOAD_REQUIRED`; kurulum listesi, olmayan kurulum 404, olmayan sürüm 404) |
| Canlı: Whisper large-v3-turbo | Arayüzden "Kur": adımlar SSE ile canlı ilerledi; 10 sn'de kurulu (paketler uv önbelleğinde). Ortam 777 MB, 40 paket, Python 3.12.13; duman testi: torch 2.15.0 + transformers 5.27.1 yüklendi, `model_type=whisper`, 587 tensör, MPS var. Dosyalar `models/installed/<id>/` altında, manifest yazıldı, indirme kaydı ve dizini kalktı. Kurulu Modeller sayfası ve ayrıntıya dönüş ✔ |

## Sorunlar ve kararlar

- **Kurulu Modeller'den ayrıntıya dönünce panel kapalı kalıyordu (02.03'ten kalma hata):** Next 16 önceki sayfayı gizleyip geri getiriyor (Activity); Model Kaşifi'nin "adresteki modeli yalnızca ilk açılışta göster" ref'i geri dönüşte `true` kaldığı için panel açılmıyordu. Playwright testinde yakalandı; efekt adreste seçili model varsa her seferinde paneli açıyor.
- **Eski önbellek:** Kurulumu başlatıp sayfadan ayrılınca dönüşte önbellekteki "Sırada" görünüyordu (taklit API'de SSE yok). Gerçekte SSE günceller; yine de olay kaçarsa takılı kalmasın diye süren kurulumda ayrıntı ve liste 3 sn'de bir yeniden okunuyor.
- **Hızlandırıcı sırası:** jsonb anahtarları sıralı sakladığı için "CUDA: yok · MPS: var" görünüyordu; bilinen cihazlar sabit sırada (MPS önce).
- **Kaçan bozma testleri:** Kayıt yazılamayınca geri taşıma hiç sınanmıyordu (test eklendi). Eski olay testi DOM'u, React Query bildirimi bir sonraki tick'te çizdiği için güncellenmeden denetliyordu; artık önbelleği denetliyor.
- **Ortam kurulum başına:** Model başına paylaşılan ortam daha az disk kullanırdı; ama kaldırılıp yeniden kurulan sürümün eski, belki yarım ortamı devralması ve iki kurulumun aynı ortamı değiştirmesi riskli. uv paketleri önbellekten bağladığı için ek maliyet düşük.
- **Vitest bu makinede:** Varsayılan 12 iş parçacığıyla her dosyanın ilk testi zaman zaman 25 sn bekleyip düşüyor; değişiklikle ilgisiz dosyalarda da (saf fonksiyon testleri) oluyor ve tek başına ya da 4 iş parçacığıyla hepsi 7 sn'de geçiyor. Docker VM'i açıkken bellek baskısına bağlı görünüyor; CI etkilenmiyor. Yapılandırma değiştirilmedi.

## Sonraki adım

Spike 02.08 — Runtime Manager + JSON-RPC runtime host.
