# Test Stratejisi

| Katman | Araçlar | Kapsam |
|--------|---------|--------|
| Frontend | Vitest, React Testing Library, Playwright | Bileşen, hook, store; E2E akışlar |
| Backend | `go test`, testcontainers veya compose PG/Redis | Unit, entegrasyon, API sözleşme testleri (OpenAPI'ye karşı) |
| AI Engine | pytest | Adapter testleri, ses doğrulama, inference smoke, cihaz uyumluluğu |
| Repo | `scripts/test-repo.sh` | Gitignore koruması, gerekli dosyalar |

Kurallar:

- Başarısız test varken spike tamamlanmış sayılmaz.
- Gerçek model gerektiren testler `@pytest.mark.model` ile işaretlenir ve model kuruluysa çalışır; CI'da atlanması raporda açıkça belirtilir.
- Donanım iddiaları (ör. "MPS'te çalışıyor") yalnızca gerçek cihaz testinden sonra yazılır.

Hedef uçtan uca akış (Phase 07): uygulamayı başlat → Model Explorer → Anka TTS'i bul → indir → checksum → kur → aktive et → referans ses yükle → profil oluştur → metin gir → üret → dinle → WAV dışa aktar → benchmark oluştur → sonuçları görüntüle.
