# Test Stratejisi

| Katman | Araçlar | Kapsam |
|--------|---------|--------|
| Frontend | Vitest, React Testing Library, Playwright | Bileşen, hook, store; E2E akışlar |
| Backend | `go test`, testcontainers veya compose PG/Redis | Unit, entegrasyon, API sözleşme testleri (OpenAPI'ye karşı) |
| AI Engine | pytest | Adapter testleri, ses doğrulama, inference smoke, cihaz uyumluluğu |
| Repo | `scripts/test-repo.sh` | Gitignore koruması, gerekli dosyalar |

## Komutlar ve CI

| Komut | Ne yapar | CI işi |
|-------|----------|--------|
| `make test-repo` + `make contracts-check` | Repo bütünlüğü, üretilen kodun sözleşmelerle güncelliği, `.env` sözleşmesi | `repo` |
| `make web-check` + `make web-build` | Tip, lint, biçim, Vitest, production build | `web` |
| `make web-e2e` | Playwright (masaüstü + mobil, axe). API sözleşme tipleriyle yazılmış örneklerle taklit edilir | `e2e` |
| `make api-check` | gofmt, vet, golangci-lint, `go test -race` | `api` |
| `make engine-check` | ruff, mypy (strict), pytest | `engine` |
| `make test-integration` + `make db-check` | Gerçek PostgreSQL + Redis (compose) ve sqlc tutarlılığı | `integration` |
| `make smoke` | **Taklit yok:** altyapı + API + engine + web production build; Playwright gerçek verilerle doğrular | `smoke` |

- Yerel = CI: her CI işi yerelde çalışan `make` hedefinin aynısını çalıştırır.
- CI Linux'ta (ubuntu-24.04) çalışır; Apple Silicon'a özgü yollar (MPS, MLX, macOS bellek baskısı) orada test edilmez. Bunlar her spike'ta M4 Pro'da canlı doğrulanır ve raporlara yazılır.
- `make smoke` 8410, 8420 veya 3410 portu doluysa hiçbir süreci durdurmadan çıkar; yalnızca kendi başlattığı süreçleri kapatır.

Kurallar:

- Başarısız test varken spike tamamlanmış sayılmaz.
- Gerçek model gerektiren testler `@pytest.mark.model` ile işaretlenir ve model kuruluysa çalışır; CI'da atlanması raporda açıkça belirtilir.
- Donanım iddiaları (ör. "MPS'te çalışıyor") yalnızca gerçek cihaz testinden sonra yazılır.

Hedef uçtan uca akış (Phase 07): uygulamayı başlat → Model Explorer → Anka TTS'i bul → indir → checksum → kur → aktive et → referans ses yükle → profil oluştur → metin gir → üret → dinle → WAV dışa aktar → benchmark oluştur → sonuçları görüntüle.
