# Mimari Karar Kayıtları (ADR)

Biçim: Bağlam → Karar → Sonuçlar. Kararlar yalnızca yeni bir ADR ile değiştirilir.

## ADR-001 — Monorepo, pnpm workspace, kökte `contracts/`

- **Bağlam:** Üç dilde (TS, Go, Python) üç servis; API sözleşmesinin iki taraf arasında kaymaması gerekiyor.
- **Karar:** Tek repo. Kökte `frontend/`, `backend/`, `ai-engine/`, `contracts/`, `registry/`, `infra/`, `scripts/`, `docs/`. JS tarafı pnpm workspace; görev orkestrasyonu Makefile (dil bağımsız).
- **Sonuç:** Tek commit ile uçtan uca değişiklik; Turborepo gibi ek araç gerekmiyor.

## ADR-002 — Go modüler monolit: Chi + pgx + sqlc + goose + Asynq

- **Bağlam:** Gin veya Chi; ORM ya da SQL.
- **Karar:** Chi (`net/http` uyumlu, ek soyutlama yok), pgx/v5, sqlc, goose, Asynq. Tek binary; `api`, `worker`, `migrate` modları.
- **Sonuç:** Tip güvenli SQL, mikroservis karmaşıklığı yok.

## ADR-003 — AI engine macOS'ta Docker dışında, yerel çalışır

- **Bağlam:** Docker Desktop on macOS, Linux VM içinde çalışır ve Metal/MPS'e erişemez.
- **Karar:** PostgreSQL ve Redis Docker Compose'da; AI engine her zaman yerel (`uv`). Linux + NVIDIA'da opsiyonel Docker imajı.
- **Sonuç:** Apple Silicon GPU tam kullanılır; geliştirme komutu `make dev` bunları birlikte yönetir.

## ADR-004 — Model başına izole uv ortamı ve ayrı runtime süreci

- **Bağlam:** XTTS, F5/Anka, Qwen3-TTS ve Whisper çakışan bağımlılıklar ister; tek süreçte bir modelin çökmesi hepsini düşürür; PyTorch MPS belleği süreç içinde tam iade edilmez.
- **Karar:** Hafif bir orkestratör (FastAPI) + her model için `baz-data/models/environments/<model>` altında uv venv ve ayrı runtime süreci. Orkestratör ↔ runtime: stdio üzerinden JSON-RPC; ses verisi yalnızca dosya yolu olarak taşınır.
- **Sonuç:** Hata ve bağımlılık izolasyonu, gerçek bellek iadesi. Bedeli: model başına ilk yükleme süreci başlatma maliyeti (~1–3 sn) ve disk kullanımı (torch tekrarları; uv hardlink cache ile azaltılır).

## ADR-005 — Go ↔ Python iletişimi: localhost REST + SSE

- **Bağlam:** REST veya gRPC.
- **Karar:** Phase 01–06'da REST/JSON + SSE (FastAPI ile en az sürtünme, curl ile test edilebilir). Sözleşme `contracts/engine.openapi.yaml`. Paylaşılan token ile kimlik doğrulama.
- **Sonuç:** gRPC'ye geçiş gerekirse yalnızca `infrastructure/python` istemcisi ve engine API katmanı değişir.

## ADR-006 — Python veritabanına bağlanmaz

- **Karar:** Tüm kalıcı durum Go backend'de. Engine sonuçları dosya yolu + metrik olarak döner, Go yazar.
- **Sonuç:** Tek veri sahibi; şema değişiklikleri tek yerde.

## ADR-007 — Kimlik doğrulama: yerel oturum + API anahtarı

- **Bağlam:** JWT veya session.
- **Karar:** Tek kullanıcılı yerel uygulama için HttpOnly + SameSite=Strict session cookie; harici entegrasyonlar için kapsamlı API anahtarları. Phase 01–06'da API yalnızca `127.0.0.1`'e bağlı ve varsayılan yerel kullanıcı ile çalışır; Phase 07'de login zorunlu hale gelir.
- **Sonuç:** Token sızıntısı riski düşük; erken fazlarda sürtünme yok. **Risk:** Phase 07'ye kadar yerel makinedeki diğer süreçler API'ye erişebilir → teknik borç olarak kayıtlı.

## ADR-008 — Model metadata registry YAML'da, ağırlıklar ayrı

- **Karar:** `registry/catalog/*.yaml` küratörlü metadata (lisans, diller + destek seviyesi, cihazlar, dosyalar + SHA-256). Backend açılışta DB'ye senkronlar. HF Hub verisi zenginleştirme içindir, doğruluk kaynağı değildir. Ağırlıklar `baz-data/models/installed/`.
- **Sonuç:** Hardcoded liste yok; yeni model = yeni YAML + adapter.

## ADR-009 — `trust_remote_code` varsayılan kapalı

- **Karar:** Hiçbir model reposundaki Python kodu otomatik çalıştırılmaz. Adapter kodu bu repodadır ve gözden geçirilmiştir. Bir model uzak kod gerektirirse, kullanıcıya açık uyarı + model başına onay gerekir ve bu onay DB'de kaydedilir.

## ADR-010 — i18n: next-intl, varsayılan Türkçe

- **Karar:** Kullanıcıya görünen tüm metinler `i18n/messages/tr.json` üzerinden; `en` ikinci dil. Backend hata mesajları `code` ile döner, Türkçe mesaj varsayılandır, frontend gerekirse `code` üzerinden çevirir.

## ADR-011 — Python 3.12 orkestratör

- **Bağlam:** Sistemde 3.9 (eski), uv ile 3.12/3.13 mevcut. PyTorch ve ses kütüphanelerinin en geniş desteği 3.11–3.12'de.
- **Karar:** Orkestratör 3.12. Runtime'lar model gereksinimine göre 3.11 veya 3.12 kullanabilir (uv otomatik indirir).

## ADR-012 — Çakışmayan port düzeni

- **Bağlam:** Geliştirme makinesinde başka projeler yaygın portları kullanıyor (3000 Next.js, 5432 PostgreSQL, 8080 bir Docker servisi). Yaygın portlar seçilirse kurulum ilk günden çakışır.
- **Karar:** BAZ Voice Studio kendine ait bir port düzeni kullanır: web **3410**, Go API **8410**, AI engine **8420**, PostgreSQL **5442** (host → konteyner 5432), Redis **6389** (host → konteyner 6379). Hepsi yalnızca `127.0.0.1`/`localhost` üzerinde dinler ve `.env` ile değiştirilebilir.
- **Sonuç:** Diğer yerel projelerle birlikte çalışabilir. `.env.example`'ın geçerli bir yapılandırma ürettiği bir Go testiyle sürekli doğrulanır.

## ADR-013 — Backend yapılandırması: ortam değişkenleri + kendi .env ayrıştırıcımız

- **Bağlam:** `.env.example` satır içi yorumlar içeriyor (`KEY=value   # açıklama`). Makefile `include` bu yorumları ve sondaki boşlukları değere katar; ek bir dotenv kütüphanesi ise davranışı gizler.
- **Karar:** `caarlos0/env` ile tip güvenli okuma; `.env` için küçük, test edilmiş bir ayrıştırıcı (`internal/config/dotenv.go`). Gerçek ortam değişkenleri her zaman `.env`'den önceliklidir. Doğrulama tüm hataları tek seferde döndürür; geçersiz yapılandırmada sunucu başlamaz.
- **Sonuç:** Tek bir ortam dosyası hem Go hem diğer servisler için kullanılabilir; `.env` dosyası olmadan da varsayılanlarla çalışır.

## ADR-014 — Orkestratörde platform düzeyinde cihaz tespiti

- **Bağlam:** Kabul kriteri M4 Pro'da `mps: true, cuda: false`. Ancak ADR-004 gereği orkestratör PyTorch/MLX yüklemiyor; `torch.backends.mps.is_available()` burada çağrılamaz.
- **Karar:** `device_manager` desteği sistem sorgularıyla belirler: `sysctl`, `system_profiler SPDisplaysDataType` (Metal ailesi, GPU çekirdekleri), macOS sürümü, sürecin yerel arm64 olup olmadığı (Rosetta tespiti) ve Linux'ta `nvidia-smi`. Her backend `verified_by: "platform"` alanıyla döner. Framework düzeyindeki doğrulama Phase 02'de model runtime ortamlarında yapılacak ve `verified_by: "framework"` olarak raporlanacak. Komutlar yalnızca sabit argüman listeleriyle ve zaman aşımıyla çalıştırılır; shell kullanılmaz.
- **Sonuç:** Orkestratör hafif kalır (~0,2 sn tespit, açılışta bir kez). "Kullanılabilir" ifadesinin hangi düzeyde doğrulandığı API'de açıkça görünür.

## ADR-015 — Backend ↔ engine kimlik doğrulaması: paylaşılan token

- **Karar:** Engine'in tüm `/v1` uçları `Authorization: Bearer <BAZ_ENGINE_TOKEN>` ister (sabit zamanlı karşılaştırma). Token en az 32 karakterdir. `make setup` 256 bitlik rastgele bir token üretir ve `.env` dosyasına (izin 600) yazar. Token yoksa engine başlamaz. Hata mesajları girilen değerleri hiçbir zaman göstermez.
- **Sonuç:** Engine yalnızca loopback'e bağlı olsa bile aynı makinedeki başka bir süreç token olmadan model çalıştıramaz.

## ADR-016 — PostgreSQL 18, yerleşik UUIDv7 ve gömülü goose migration'ları

- **Bağlam:** Tasarım, sıralanabilir UUIDv7 birincil anahtarları öngörüyordu. PostgreSQL 18 `uuidv7()` fonksiyonunu yerleşik olarak sunuyor.
- **Karar:**
  - Veritabanı `postgres:18.7-alpine`; birincil anahtarlar `DEFAULT uuidv7()`. Uygulamanın ayrıca ID üretmesine gerek kalmıyor.
  - Migration'lar goose v3 `Provider` API'si ile, `embed.FS` üzerinden binary'ye gömülü çalışır. Ayrı bir CLI kurulumu gerekmez: `baz-server migrate up|down|status`.
  - API açılışında bekleyen migration'lar uygulanır; bu davranış `BAZ_DATABASE_AUTO_MIGRATE=false` ile kapatılabilir.
  - sqlc, ek kurulum gerektirmemesi için sabitlenmiş Docker imajıyla (`sqlc/sqlc:1.31.1`) çalıştırılır. Üretilen kod repoya eklenir; `make db-check`, kodun SQL ile uyumlu olduğunu doğrular.
- **Sonuç:** Veritabanı tarafı tek bir binary ve Docker ile çalışır. PostgreSQL 17 ve öncesine geri dönmek için `uuidv7()` yerine uygulama tarafında ID üretmek gerekir.

## ADR-017 — Redis 8: kuyruk güvenliği, parola ve kritik olmayan sağlık durumu

- **Bağlam:** Asynq görevleri Redis'te tutar. Redis bellek dolunca anahtar silerse kuyruktaki işler sessizce kaybolur.
- **Karar:**
  - İmaj `redis:8.4.10-alpine`. Redis 8 ve sonrası RSALv2, SSPLv1 veya AGPLv3 seçeneklerinden biriyle kullanılabilir (redis.io/legal/licenses). Değiştirmeden ve yerel olarak kullandığımız için AGPLv3 (OSI onaylı) seçeneği yeterlidir.
  - `maxmemory-policy noeviction` ve AOF (`appendfsync everysec`): kuyruktaki işler silinmez ve yeniden başlatmada korunur.
  - Port yalnızca loopback'e açık olsa da parola zorunludur. Kuyruğa yazabilen herhangi bir yerel süreç, ileride model çalıştıran görevler ekleyebilirdi.
  - Sağlık kontrolünde `redis` ve `worker` **kritik değildir**: Redis düşerse API `degraded` (200) döner ve UI/veritabanı okumalarına hizmet etmeyi sürdürür. Açılışta ise Redis zorunludur; erişilemezse API anlaşılır bir hatayla başlamaz.
  - Asynq boş kuyruk kontrol aralığı 1 sn yerine 200 ms; ölçülen gecikme 92–1484 ms'den 90–275 ms'ye indi.
- **Sonuç:** Lisans tercihi yeniden değerlendirilirse BSD lisanslı Valkey, Asynq ile protokol uyumlu bir alternatiftir.

## ADR-018 — Sözleşme önce: OpenAPI 3.1, üretilen kod ve yanıt doğrulaması

- **Bağlam:** Üç dil (TypeScript, Go, Python) aynı veri yapılarını kullanıyor. Elle senkron tutulan tipler sessizce birbirinden ayrışır.
- **Karar:**
  - `contracts/openapi.yaml` (public) ve `contracts/engine.openapi.yaml` (dahili) **OpenAPI 3.1** ile yazılır ve tek doğruluk kaynağıdır. 3.1, JSON Schema 2020-12 ile uyumludur; oapi-codegen 2.9, kin-openapi, openapi-typescript 7 ve openapi-core bu sürümü destekler.
  - Üretim: oapi-codegen v2.9.0 (Go modelleri + engine istemcisi), openapi-typescript 7.13 (TS tipleri) ve openapi-fetch (tipli fetch istemcisi). Go'daki sağlık yanıtı üretilen `apigen` tipleri üzerinden yazılır; alan uyumu derleme zamanında denetlenir.
  - Doğrulama: Go handler yanıtları (kin-openapi) ve gerçek engine yanıtları (openapi-core, gerçek donanım verisi dahil) testlerde sözleşmeye göre doğrulanır. Şemalar `additionalProperties: false` kullanır.
  - `make contracts-check` kodu geçici bir klasöre üretip repodakiyle karşılaştırır ve `make test`'in parçasıdır.
  - **En düşük Go sürümü 1.26'ya yükseltildi:** oapi-codegen v2.9 ve üretilen kodun kullandığı `oapi-codegen/runtime` ≥ v1.9 Go 1.26 gerektiriyor. Üreticiyi çalıştırmak zaten Go 1.26 istediğinden, eski bir runtime'a sabitlemek yalnızca karmaşıklık eklerdi. oapi-codegen `go.mod`'a eklenmez; Makefile'dan sabit sürümle `go run ...@v2.9.0` olarak çalışır.
  - **Ortam değişkenleri:** `contracts/env.schema.json`, kök `.env`'deki her değişkenin biçimini, gizli olup olmadığını ve hangi bileşenin okuduğunu (`api`, `engine`, `compose`) tanımlar; `scripts/check_env_contract.py` bunu kodla karşılaştırır. Hiçbir bileşenin okumadığı değişkenler `.env.example`'dan çıkarıldı ve `x-baz-planned` altında listelendi. Böylece işe yaramayan bir ayar, çalışıyormuş izlenimi vermez.
  - **Frontend değişkenleri** `frontend/.env.example`'dadır. Kök `.env` Next.js'e yüklenmez; aksi halde veritabanı parolası ve engine token'ı gibi sırlar Next sunucu sürecine taşınırdı.
- **Sonuç:** Bir alanı değiştirmek; sözleşmeyi değiştirmek, kodu yeniden üretmek ve testleri geçirmek demektir. Bunlardan biri atlanırsa `make test` başarısız olur.

## ADR-019 — Backend → AI engine istemcisi

- **Karar:**
  - Backend engine'i sözleşmeden üretilen istemciyle, `BAZ_ENGINE_URL` (varsayılan `http://127.0.0.1:8420/v1`) ve `BAZ_ENGINE_TOKEN` ile çağırır.
  - Token düz HTTP başlığında gittiği için loopback dışı adres yalnızca `BAZ_ENGINE_ALLOW_REMOTE=true` ile kabul edilir. Yönlendirmeler izlenmez. Token yoksa hiç istek gönderilmez.
  - Sağlık kontrolünde `engine` kritik değildir: engine kapalıysa API `degraded` (200) döner; veri ve arayüz çalışmaya devam eder.
- **Sonuç:** Backend engine olmadan da başlar; AI özellikleri engine gelene kadar kullanılamaz.

## ADR-020 — Design system: ölçülmüş renkler, yerel yazı tipleri, Motion

- **Durum:** Kabul edildi (Spike 01.08)
- **Bağlam:**
  - Belgelenen açık tema renklerinin çoğu WCAG AA'yı geçmiyordu. Ölçümler: teal 2.90:1, başarılı 2.91:1, uyarı 2.71:1, tehlike 4.21:1, birincil 4.44:1 (açık zeminde, metin olarak).
  - Koyu temada mor, kırmızı ve yeşil dolguların üzerindeki beyaz metin 3.3:1 ve altında kalıyordu.
  - Yazı tipleri build sırasında Google'dan indiriliyordu; ağ yoksa build başarısız oluyordu (TD-003).
  - JetBrains Mono'nun `latin` alt kümesinde ğ, Ş, İ yok; Türkçe için `latin-ext` de gerekiyor.
- **Karar:**
  - Açık tema renkleri, tonu korunarak ve yalnızca açıklık düşürülerek ≥ 4.6:1'e getirildi: birincil `#6453F4`, teal `#237B71`, başarılı `#177D56`, uyarı `#906718`, tehlike `#CB3247`.
  - Koyu tema renkleri değişmedi (hepsi zaten ≥ 5:1); dolguların üzerindeki metin koyu (`#090B10`).
  - Form alanı sınırı için ayrı `--input` token'ı (≥ 3:1); `--border` dekoratif kalır.
  - Kontrast, `globals.css`'teki gerçek değerlerden otomatik test edilir. Renkler bu yüzden hex olarak tutulur.
  - Yazı tipleri npm paketlerinden yerel dosya olarak paketlenir: `geist` (next/font/local) ve `@fontsource-variable/jetbrains-mono` (unicode-range ile alt kümeler). İkisi de OFL-1.1.
  - Animasyon kütüphanesi `motion` (MIT). Presetler tek dosyada; `reducedMotion="user"` ve CSS medya sorgusu hareketi azalt tercihine uyar.
  - Tema `next-themes` ile `<html class>` üzerinden; varsayılan koyu, sistem teması izlenmez (dark-first).
- **Sonuç:** Açık tema renkleri belgedekinden biraz koyu. Bir rengi değiştiren, kontrast testini geçmek zorunda. Build artık ağ erişimi gerektirmiyor.

## ADR-021 — Dil adresleri, `next/root-params` ve uygulama kabuğu

- **Durum:** Kabul edildi (Spike 01.09)
- **Bağlam:**
  - next-intl ile iki dil (tr, en) gerekiyor. Proje Next 16'nın `cacheComponents` modunu kullanıyor; sayfaların statik üretilebilmesi için istek başlığı okunmamalı.
  - next-intl'in `setRequestLocale` API'si eskimiş; kendi sağlayıcısı bu modda yine istek başlığına düşüyor ve build başarısız oluyordu.
  - Varsayılan dile geçişte next-intl `/tr/...` adresine gidip sunucu yönlendirmesine güveniyor. İstemci yönlendiricisi statik sayfayı önbellekten açtığı için adres `/tr/...` kalıyordu (Playwright ile her seferinde tekrarlandı).
- **Karar:**
  - Adresler: `localePrefix: "as-needed"`. Türkçe öneksiz; böylece belgelenen sayfa haritası adresleri aynen geçerli. İngilizce `/en` önekli.
  - `localeDetection: false`: Türkçe öncelikli üründe tarayıcı dili Türkçeyi geçersiz kılmaz.
  - Dil, kök segmentten `next/root-params` ile okunur (`src/i18n/request.ts`). Hiçbir sayfa istek başlığına bakmaz; sabit sayfalar tamamen statik, `[id]` içerenler kısmi ön üretimli.
  - Dil değiştirici hedef adresi kendisi hesaplar (`localizedPath`) ve doğrudan oraya gider.
  - Adresi okuyan kabuk parçaları (etkin menü öğesi, konum, dil seçici) `<Suspense>` içindedir; adresi build sırasında bilinmeyen sayfalarda önce işaretsiz çizilir.
  - İstemci arayüz durumu Zustand'da; yalnızca kenar çubuğu daraltma tercihi kalıcıdır.
- **Sonuç:** Build ağ ve istek verisi olmadan tüm sayfaları üretiyor. Dil tercihi şimdilik kalıcı değil: yeni bir sekmede `/` her zaman Türkçe açılır (TD-005).

## ADR-022 — Kaynak ölçümü, SSE akışı ve "ölçülemiyor" politikası

- **Durum:** Kabul edildi (Spike 01.10)
- **Bağlam:**
  - Donanım İzleme sayfası ve kenar çubuğu canlı CPU, bellek, disk ve GPU değerleri gösterecek. Kural: ölçülmemiş ya da sahte değer gösterilmez.
  - macOS'ta GPU kullanımı yalnızca `powermetrics` ile (root yetkisi) okunabiliyor. Bellek baskısı ise yetkisiz okunabiliyor (`sysctl kern.memorystatus_vm_pressure_level`).
  - CPU kullanımı iki ölçüm arasındaki farktır; ilk ölçümde anlamlı değer yoktur.
- **Karar:**
  - **Tek örnekleyici:** API, kaynakları 2 sn aralıkla bir kez ölçer (`internal/sysmon`, gopsutil v4). HTTP ve SSE aynı son ölçümü paylaşır; istemci sayısı ölçüm maliyetini artırmaz.
  - **Ölçülemeyen alan `null` + neden:** Değer yoksa alan `null` olur ve `unavailable` listesine `{metric, reason}` eklenir. Arayüz "Ölçülemiyor" yazar ve nedeni gösterir; çubuk ya da sayı çizmez.
    - İlk ölçümden önce `/system/resources` 503 `SERVICE_UNAVAILABLE` döner.
    - macOS'ta GPU kullanımı ölçülmez. BAZ yönetici yetkisi istemez.
  - **`/events` SSE:** Bağlanınca son ölçüm hemen gönderilir, sonra her yeni ölçüm. Redis olay veriyolundaki olaylar (`system.ping.completed` vb.) aynı akışa aktarılır. Redis yoksa akış yalnızca ölçümlerle devam eder. 15 sn'de bir yorum satırı ile bağlantı canlı tutulur. Sunucu kapanırken açık akışlar kapatılır; graceful shutdown beklemez.
  - **Engine durumu `/system/engine`:** Engine kapalı ya da yapılandırılmamışken de 200 döner; `status` (`ok`, `unreachable`, `unauthorized`, `not_configured`) nedeni söyler. Ham hata metni yanıta konmaz.
  - **Frontend:** Sunucu durumu TanStack Query'de. Uygulama başına tek `EventSource`; `system.resources` olayları sorgu önbelleğine yazılır. Akış koparsa 10 sn'lik yoklama devreye girer. API'ye ulaşılamıyorsa önbellekteki eski değerler gösterilmez.
- **Sonuç:** Gösterilen her sayı bu makinede ölçülmüş bir değer. Ölçüm nedenleri backend'de Türkçe üretiliyor; İngilizce arayüzde de Türkçe görünüyor (TD-006).

## ADR-023 — Genel Bakış: yalnızca var olan veri, hedefler sayfa kaydından

- **Durum:** Kabul edildi (Spike 01.11)
- **Bağlam:**
  - Spike planı "gerçek 0 / boş durum" gösteren istatistik kartları istiyor. Ancak ses profili, üretim ve model tabloları henüz yok (Phase 02–04).
  - Hızlı işlemler yalnızca çalışan sayfalara gitmeli; sayfalar fazlar ilerledikçe çalışır hale gelecek.
- **Karar:**
  - **Sayı yok:** Var olmayan bir tablo için "0" yazmak ölçülmemiş bir değerdir. Kütüphane kartları sayı göstermez; özelliğin hangi fazda geleceğini söyler. Faz numarası sayfa kaydından (`nav.ts`) gelir. Sayaçlar, tablolar oluştuğunda gerçek sorgularla eklenecek.
  - **Kalıcı etkinlik:** 01.05'ten beri kaydedilen `system_events`, `GET /system/activity` ile okunur (1–50, varsayılan 10; `payload` dışarı verilmez). Arayüz olay koduna göre çevirir, bilinmeyen kodda kayıttaki metni gösterir.
  - **Hızlı işlemler:** `isPageReady(key)` = fazı `ACTIVE_PHASE`'e gelmiş ve bekleyen spike'ı olmayan sayfa. Hızlı işlemler bu kayıttan türetilir; elle liste tutulmaz. Bir sayfa tamamlanıp kayıttan spike'ı kaldırıldığında kendiliğinden görünür.
  - Durum ve kaynak kartları Donanım İzleme ile aynı sorguları ve SSE akışını kullanır. API'ye ulaşılamıyorsa eski değer gösterilmez (ADR-022).
- **Sonuç:** Panodaki her değer ölçülmüş ya da kaydedilmiş. Phase 01 sonunda hızlı işlemlerde yalnızca Donanım İzleme var.

## ADR-024 — Model kataloğu: şema, kaynaklı iddialar ve açılış senkronu

- **Bağlam:** ADR-008 katalogu YAML'da tutmayı seçti. Dosya biçimi, doğrulama kuralları ve veritabanına nasıl yazılacağı tanımlı değildi.
- **Karar:**
  - **Şema:** `contracts/registry.schema.json` (JSON Schema 2020-12, `additionalProperties: false`). Backend bunun birebir kopyasını gömer (`internal/registry/schema.json`). `make contracts-generate` kopyalar; `make contracts-check` ve bir Go testi farkı yakalar.
  - **Her iddianın kaynağı var:** Lisans ve dil listesi, kaynak URL'si ve kontrol tarihiyle yazılır. Dil destek seviyeleri: `official`, `community`, `experimental`, `unverified`. Cihaz durumları: `verified` (BAZ'da test edildi), `claimed` (yazar destekliyor diyor), `untested`, `unsupported`. Test edilmemiş bir cihaz desteği `untested` yazılır, tahmin edilmez.
  - **İndirilen içerik sabit:** `source.revision` 40 karakterlik commit olmalı; dal adı kabul edilmez. 10 MiB'tan büyük her dosya SHA-256 taşır (02.06'da doğrulanacak). Dosya yolları göreli ve temiz olmalı (`..` yok).
  - **Senkron her API açılışında, tek işlemde:** Katalog bütünüyle geçerli değilse hiçbir şey yazılmaz ve API başlamaz; hata, dosya ve alan yolunu söyler. Değişiklik, YAML'ın normalleştirilmiş JSON halinin SHA-256'sı ile tespit edilir; yorum ve biçim değişikliği güncelleme sayılmaz. Eşzamanlı açılışlar PostgreSQL advisory lock ile sıraya girer.
  - **Silme yok:** Katalogdan çıkan model veya sürüm `catalog_status = 'removed'` olur, çünkü indirme ve kurulum kayıtları (02.05+) bu satırlara bağlanacak. Geri gelen model aynı satırda yeniden etkinleşir.
  - **Elle eklenmiş model korunur:** `source = 'manual'` olan bir modelin anahtarı katalogda da varsa senkron hata verir; katalog onu ezmez.
  - **Değişiklik olayı:** Bir şey değiştiyse `system_events`'e `registry.synced` yazılır; Genel Bakış'ta "Model kataloğu güncellendi" olarak görünür.
  - **Konum:** `BAZ_REGISTRY_DIR` ya da çalışma dizininde veya üst dizinde `registry/catalog` (`.env` aramasıyla aynı kural).
- **Sonuç:** Katalog, CI'da (`TestRepositoryCatalogIsValid`) ve her açılışta doğrulanıyor. Yanlış bir dosya sessizce atlanmıyor; yarım katalog veritabanına girmiyor.

## ADR-025 — Model Explorer API: filtreler, sayfalama yok, "uyumlu" yalnızca kanıtla

- **Bağlam:** Model Explorer (02.03) katalogu görev, dil, lisans ve cihaza göre süzecek. Katalog 02.01'den beri veritabanında.
- **Karar:**
  - `GET /api/v1/models` ve `GET /api/v1/models/{key}`. Okuma `internal/modules/models`'ta; yazma yalnızca registry senkronunda (ADR-024).
  - **Filtreleme SQL'de.** Dil filtresi `model_versions.languages` GIN dizinini kullanır. Sürüm düzeyindeki koşullar (`language`, `language_support`, `device`, `device_status`) **aynı sürümde birlikte** aranır: bir modelin Türkçe sürümü ile MPS'de iddia edilmiş sürümü farklıysa, "Türkçe + MPS" sorgusu o modeli döndürmez.
  - **Cihaz filtresi kanıt ister.** `device` tek başına verildiğinde yalnızca `verified` (BAZ'da test edildi) ve `claimed` (yazar destekliyor) sürümler döner. Test edilmemiş bir model "MPS uyumlu" diye listelenmez; istenirse `device_status=untested` açıkça verilir.
  - **Sayfalama yok.** Katalog elle düzenlenir ve onlarca kayıtla sınırlıdır. Büyürse (ör. HF Hub keşfi, 02.04) sözleşmeye `cursor` eklenir; mevcut istemciler kırılmaz.
  - **Geçersiz filtre sessizce yok sayılmaz:** Bütün sorunlar tek bir 400 yanıtında alan alan döner. Bozuk URL kodlaması (`q=100%`) da 400 olur. Go'nun `URL.Query()` fonksiyonu bunu sessizce atıyordu; filtre düşüyor ve bütün modeller dönüyordu.
  - **Arama metni joker değildir:** `q` içindeki `%` ve `_` karakterleri kaçışlanır.
  - **Kaldırılmış modeller** listede görünmez, ayrıntıda `catalog_status: removed` ile döner. Ayrıntı, kaldırılmış sürümleri de durumlarıyla listeler.
- **Sonuç:** Explorer'da görünen her "uyumlu" ve "Türkçe" etiketi katalogdaki kaynaklı bir iddiaya dayanır.

## ADR-026 — Model Kaşifi: filtreler adreste, kanıtsız uyumluluk yok

- **Bağlam:** 02.02'deki API'nin arayüzü. Katalogdaki hiçbir model BAZ'da henüz test edilmedi; arayüz bunu gizlememeli.
- **Karar:**
  - **Adres çubuğu tek kaynak.** Filtreler ve seçili model (`?model=`) API parametreleriyle aynı adlarla adreste tutulur; bağlantı paylaşılabilir, yenilemede korunur. Güncelleme `history.replaceState` ile yapılır (Next.js yönlendiricisiyle eşgüdümlü). Elle bozulmuş bir adres API'den 400 almaz: geçersiz değer ve bağımlı parametresi eksik olan (`device_status` tek başına) değer atılır.
  - **Sayfa önceden üretilir, filtre bölümü istemcide çizilir.** `useSearchParams` bir `Suspense` sınırı içinde; başlık ve açıklama statik HTML'de.
  - **Kanıtsız uyumluluk yok.** Kartta doğrulanmış cihaz yoksa "BAZ'da test edilmedi" uyarısı görünür; yazarın beyanı "Yazara göre: …" diye ayrı gösterilir. Cihaz filtresi boş döndüğünde neden boş olduğu yazılır ve "Test edilmemişleri de göster" seçeneği sunulur; varsayılan değişmez.
  - **Lisans önce gelir.** Ticari kullanım her kartta renk + simge + metinle; ayrıntıda lisans metni ve iddianın kaynağı, kontrol tarihiyle.
  - **Dil seçenekleri katalogdan.** Filtresiz liste (aynı sorgu önbelleği) dil kodlarını verir; adlar `Intl.DisplayNames` ile arayüz dilinde.
  - **Sayfa hazırlığı:** `ACTIVE_PHASE = 2`. Etkin fazın sayfaları `ready: true` işaretlenene kadar yer tutucudur; önceki fazların sayfaları hazırdır.
- **Sonuç:** Kullanıcı bir modeli seçmeden önce lisansını, Türkçe desteğinin kaynağını ve cihazında test edilmediğini görüyor.

## ADR-027 — Hugging Face Hub: katalogu doğrular, yerine geçmez

- **Bağlam:** ADR-008 Hub verisini "zenginleştirme, doğruluk kaynağı değil" diye tanımladı. İndirme (02.05) katalogdaki dosya adı, boyut ve SHA-256'ya güvenecek; bunların Hub'daki sabit revizyonla uyuştuğu hiç denetlenmedi.
- **Karar:**
  - **Ne sorgulanır:** Her etkin sürüm için `GET {BAZ_HF_ENDPOINT}/api/models/{repo}/revision/{commit}?blobs=true`. Token gönderilmez; yalnızca herkese açık üst veri okunur.
  - **Karşılaştırma:** Katalogdaki her dosya revizyonda var mı, boyutu aynı mı, iki tarafta da özet varsa (Hub yalnızca LFS dosyaları için verir) SHA-256 aynı mı. Hub'da olup katalogda olmayan dosyalar sorun değildir; katalog yalnızca BAZ'ın indireceklerini listeler. Sonuç `verified` ya da `mismatch` (farklar dosya dosya).
  - **Hub katalogu değiştirmez.** Lisans etiketi yalnızca gösterilir; SPDX kimliğiyle uyuşmazsa uyarı çıkar, katalog esas kalır. `LicenseRef-…` ve `other` karşılaştırılmaz.
  - **Hub yanıtları:** Sabit commit yoksa (404 `RevisionNotFound`) `revision_not_found`. Olmayan ve özel depolar Hub'da aynı yanıtı alır (401), bu yüzden tek durum var: `repository_unavailable`. Ağ hatası, hız sınırı ve 5xx kontrolü tamamlamaz: son sonuç korunur, `last_error` ve deneme zamanı yazılır. Hub başka bir commit döndürürse karşılaştırma yapılmaz.
  - **Eski sonuç:** Kontrol, o anki revizyon ve dosya listesinin kopyasıyla saklanır. Katalog değişirse sonuç silinmez, `stale` olarak döner; arayüz "Sonuç eski" gösterir.
  - **Ne zaman çalışır:** Elle: Model Kaşifi'ndeki düğme (`POST /models/{key}/hub-check`, eşzamanlı, yanıt güncel ayrıntı) ve `baz-server registry hub-check [anahtar]` (fark ya da tamamlanmamış kontrol varsa sıfırdan farklı çıkış). Açılışta çalışmaz: uygulama Hub'a erişmeden de çalışmalı. CI'da çalışmaz: ağa bağlı test kararsız olur; smoke testi yalnızca ucun bir sonuç ya da kayıtlı bir hata ürettiğini doğrular.
  - **Zenginleştirme:** erişim (`none`/`auto`/`manual` onay), son 30 gün indirme, beğeni, deponun son değişikliği, `pipeline_tag`, `library_name`.
- **Sonuç:** Katalogdaki iki model, sabit revizyonlarında Hub ile birebir uyuşuyor (2026-12-15). Yanlış yazılmış bir boyut ya da özet indirmeden önce görünür.

## ADR-028 — Model indirme: Range ile devam, durum veritabanında, doğrulama ayrı

- **Bağlam:** Model dosyaları gigabayt boyutunda (Whisper large-v3-turbo 1,6 GB, XTTS-v2 2,1 GB). İndirme uzun sürer; bağlantı kopabilir, kullanıcı duraklatmak ya da vazgeçmek isteyebilir, uygulama arada kapanabilir. Worker API'den ayrı bir süreçte de çalışabilir (ADR-002).
- **Karar:**
  - **Kaynak:** Katalogdaki sabit revizyon, dosya dosya: `{BAZ_HF_ENDPOINT}/{repo}/resolve/{commit}/{yol}`. Token gönderilmez; erişim kısıtlı depolar 401/403 ile açık bir hatayla durur (`HF_TOKEN` planlı değişken olarak kalır).
  - **Hedef:** `baz-data/models/downloads/<id>/<yol>`. İnen dosya `<yol>.part`; tamamlanınca ada taşınır. Bütün yollar `internal/storage` üzerinden: mutlak yol, `..` ve kök dışına bağlanan symlink reddedilir.
  - **Devam:** `.part` boyutundan `Range: bytes=N-`. Sunucu aralığı yok sayarsa (200) kısmi dosya atılır, baştan inilir; 206'nın başlangıcı ve toplamı denetlenir.
  - **Boyut katalogla uyuşmalı:** Yanıtın bildirdiği boyut katalogdakinden farklıysa tek bayt yazılmadan durur; fazla bayt gelirse dosya atılır. Kalıcı hatalar (boyut, 401/403, 404, disk alanı) yeniden denenmez; geçici olanlar (ağ, 5xx, 60 sn veri gelmemesi) dosya başına 3 kez, kaldığı yerden denenir.
  - **Disk alanı:** Kalan bayt × 1,1 kadar boş alan yoksa başlamaz.
  - **Durum veritabanında:** `model_downloads` (`pending → downloading → completed | failed | paused | cancelled`). İndirme oluşturulurken revizyon ve dosya listesi kopyalanır; katalog sonradan değişse de aynı dosyalar iner. Sürüm başına tek iptal edilmemiş indirme (kısmi tekil indeks); iptal edilenler geçmişte kalır.
  - **Duraklatma ve iptal süreçler arası:** API yalnızca satırın durumunu değiştirir. Worker saniyede bir ilerlemeyi koşullu bir `UPDATE … WHERE status = 'downloading' AND attempt = $n` ile yazar; satır dönmezse durur. İptalde dosyaları API siler, worker da durduğunda bir kez daha siler.
  - **Denemeler:** Her devam ettirme `attempt`'i artırır; kuyruk görevinin kimliği `download:<id>:<attempt>`. Eski deneme yeni denemenin satırına yazamaz. Aynı indirmenin iki denemesi aynı `.part` dosyasına aynı anda yazmasın diye indirme dizininde `flock` kilidi alınır.
  - **Kapanış ve çökme:** Asynq kapanışta süren görevi kuyruğa geri koyar; açılışta indirme kaldığı yerden sürer. Worker açılışında iki dakikadır ilerleme yazmayan "iniyor" satırları nedeniyle birlikte duraklatılır, "sırada" olanlar yeniden kuyruğa eklenir (aynı görev kimliği tekrarı engeller).
  - **Canlı durum:** Her değişiklik `model.download.updated` olayıyla (`data`: `ModelDownload`) SSE akışına gider; arayüz ayrıntı önbelleğini günceller, eski olay yenisinin üzerine yazmaz.
  - **Doğrulama ayrı:** "İndirildi" yalnızca bütün baytların indiği ve boyutların uyuştuğu anlamına gelir. SHA-256 doğrulaması, lisans onayı ve kuruluma taşıma 02.06'dadır; arayüz bunu açıkça yazar.
- **Sonuç:** Whisper large-v3-turbo gerçek Hub'dan ortada duraklatılıp devam ettirilerek indi; `model.safetensors`'ın SHA-256'sı katalogla birebir uyuştu (2026-12-15).

## ADR-029 — İndirme bütünlüğü (SHA-256) ve lisans onayı

- **Bağlam:** 02.05'te "indirildi" yalnızca boyutların tuttuğunu söylüyordu; ağda ya da diskte bozulan bayt fark edilmezdi. Katalogdaki modellerin lisansları farklı (MIT, ticari kullanıma kapalı CPML); kullanıcı lisansı görmeden gigabaytlarca model indirebiliyordu.
- **Karar — doğrulama:**
  - Bütün baytlar inince indirme `verifying` durumuna geçer; SHA-256'sı katalogda olan her dosya okunup özeti karşılaştırılır (katalog 10 MiB'tan büyük her dosya için özet ister, ADR-024; küçük dosyalar boyutla denetlenir). "Tamamlandı" artık doğrulanmış demektir (`verified_at`).
  - Özet uyuşmazsa dosya silinir ve indirme nedeniyle birlikte başarısız olur; "Yeniden dene" yalnızca silinen dosyayı yeniden indirip doğrulamayı tekrarlar. Otomatik yeniden indirme yok: aynı özet farkı büyük olasılıkla katalog hatasıdır, sessizce tekrar indirmek bant genişliği harcar.
  - Doğrulama aynı görevin içinde, aynı dizin kilidiyle yapılır; ilerleme (`bytes_verified`) ve duraklatma/iptal inmeyle aynı koşullu yazımla çalışır. Durum geçişi ile ilerleme yazımı arasında yarış olmasın diye geçiş ve yazım aynı kilidi tutar. Yarıda kalan doğrulama (kapanış, çökme) baştan yapılır.
  - 02.05'te doğrulamadan tamamlanmış indirmeler "doğrulanmadı" olarak gösterilir; `POST /downloads/{id}/verify` dosyaları yeniden okur (eksik dosya önce yeniden iner).
  - Özeti indirme sırasında hesaplamak yerine ayrı okuma: kaldığı yerden devam eden indirmede yarım dosyanın özeti yeniden okunmadan sürdürülemez; ayrı adım basit ve diskten okuma hızlı (Apple silicon'da 1,6 GB bir saniyenin altında).
- **Karar — lisans onayı:**
  - İndirme başlatmak ve devam ettirmek, modelin katalogdaki güncel lisansının kabulünü ister; yoksa 409 `LICENSE_NOT_ACCEPTED`. Lisans türünden bağımsız (MIT dahil): kullanıcı her modelin lisansını en az bir kez görür.
  - Kabul model başına ve lisans kimliğine bağlı (`model_license_acceptances`): katalogdaki lisans değişirse eski kabul geçmez. Kabul edildiği andaki lisans adı ve adresi saklanır. Geri alınabilir; süren indirme durmaz, yeni indirme ve devam yeniden sorar. Doğrulama kabul istemez (yeni bir şey indirmez).
  - Arayüzde onay penceresi lisans adını, ticari kullanım durumunu (kapalı ya da belirsizse uyarıyla), lisans metninin bağlantısını ve işaretlenmeden onaylanamayan bir kutuyu gösterir; "Kabul et ve indir" kabulü kaydedip indirmeyi başlatır.
- **Sonuç:** Whisper'ın 02.05'te inen dosyaları arayüzden yeniden doğrulandı (1,6 GB, bir saniyenin altında); XTTS-v2 lisans onayıyla indirilip 4 dosyanın SHA-256'sı gerçek veriyle doğrulandı (2026-12-15).

## ADR-030 — İzole model ortamı (uv) ve kurulum yöneticisi

- **Bağlam:** 02.06'dan sonra model dosyaları doğrulanmış ama çalıştırılamaz durumda. TTS/STT modelleri birbiriyle çakışan paketler istiyor (farklı `torch`, `transformers`, `coqui-tts` sürümleri); orkestratörün ortamına kurmak kırılgan. Runtime süreçleri (02.08) bir modeli ancak hazır bir ortam ve bilinen bir dosya düzeniyle başlatabilir.
- **Karar — runtime tanımları:**
  - Katalogdaki her `runtime` için `registry/runtimes/<runtime>/` dizini: `pyproject.toml` (paket değil, yalnızca bağımlılık), `.python-version` (3.12), kilitli `uv.lock` ve `smoke.py`. İlk iki runtime: `transformers` (torch, transformers, safetensors) ve `coqui-tts`. Tanım depoda ve kilitli: aynı katalog her makinede aynı sürümleri kurar; sürüm yükseltmek bir commit'tir.
  - Bir test, katalogdaki her sürümün runtime'ının tanımı olduğunu denetler.
- **Karar — kurulum:**
  - Kurulum doğrulanmış (SHA-256) bir indirmeden başlar; yoksa 409 `DOWNLOAD_REQUIRED`. Sürüm başına tek kurulum (`model_installations`, `unique(model_version_id)`).
  - Kurulum başına ayrı ortam: `baz-data/models/environments/<kurulum_id>/`, `uv sync --frozen --no-dev --no-install-project`. Model başına değil kurulum başına: kaldırılıp yeniden kurulan sürüm eski ortamı devralmaz; paketler uv önbelleğinden bağlandığı için ikinci kurulum disk ve zaman açısından ucuz.
  - Ortamı Go worker'ı kurar (Asynq görevi `model:install`), AI engine değil: indirme, kuyruk, ilerleme ve toparlama zaten orada; engine (02.08) yalnızca hazır ortamdan süreç başlatır. uv yolu `BAZ_UV_PATH`; boşsa PATH ve `~/.local/bin`.
  - Duman testi ortamın Python'uyla, ağ kapalı (`HF_HUB_OFFLINE=1`, `TRANSFORMERS_OFFLINE=1`), yalıtılmış (`python -I`, kullanıcının Python ortam değişkenleri aktarılmaz) çalışır: paketler yükleniyor mu, model yapılandırması okunuyor mu, ağırlık dosyaları açılıyor mu (safetensors başlıkları) ya da gerekli dosyalar var mı, hangi hızlandırıcılar görünüyor (MPS, CUDA). Modeli belleğe yüklemez: kurulumu dakikalar sürmesin, bellek ölçümü 02.09'da. Sonuç son stdout satırında tek JSON nesnesi; kontrollerin hepsi geçmezse kurulum başarısız ve neden kontrol adıyla gösterilir.
  - Geçerse indirme dizini kurulum dizinine taşınır (`models/installed/<kurulum_id>/`, aynı dosya sistemi, kopya yok), yanına `manifest.json` (şema 1: model, sürüm, runtime, revizyon, dosyalar, ortam ve Python yolu) yazılır ve aynı SQL ifadesinde kurulum `installed` olur, indirme kaydı silinir. Kayıt yazılamazsa dosyalar geri taşınır. Önceki deneme dosyaları taşıyıp kaydı yazamadıysa yeniden başlayan görev dosyaları kurulum dizininde bulur.
  - Başarısız kurulum indirmeye dokunmaz; yeniden denenebilir ya da kaldırılabilir (yalnızca ortam silinir, indirme kalır). Kurulu sürümü kaldırmak ortamı ve dosyaları siler; yeniden kurmak yeniden indirmek demektir. Kurulumun kaynağı olan indirme silinemez ve yeniden doğrulanamaz; kurulu sürüm yeniden indirilemez (409).
  - Canlılık: görev 15 sn'de bir yazar; iki dakikadır yazılmamış `installing` satırı açılışta başarısız sayılır (kurulum yarıda kalan ortamı baştan kurar, uv bunu ucuza yapar). Yarıda kalan kaldırmalar açılışta tamamlanır. Komutlar kendi süreç grubunda çalışır; iptalde uv ve başlattığı Python birlikte durur. Çıktı `baz-data/logs/install-<id>.log`'a yazılır; hata mesajında stderr'in son satırları görünür.
  - Arayüz durum değişikliklerini `model.installation.updated` SSE olayıyla alır; olay kaçarsa (Redis koptu) süren kurulum 3 sn'de bir yeniden okunur.
- **Sonuç:** Whisper large-v3-turbo arayüzden kuruldu: 777 MB ortam (40 paket, torch 2.15.0, transformers 5.27.1, Python 3.12.13), duman testinde 587 tensör okundu, MPS görünür; dosyalar taşındı ve manifest yazıldı, toplam 10 sn (paketler uv önbelleğindeydi) (2026-12-15).
