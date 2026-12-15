# registry/runtimes — Model çalışma ortamları

Katalogdaki her sürümün `runtime` alanı buradaki bir dizine karşılık gelir. Kurulumda (ADR-030) backend her model sürümü için `baz-data/models/environments/<kurulum>/` altına ayrı bir venv kurar:

```bash
UV_PROJECT_ENVIRONMENT=<venv> uv sync --frozen --no-dev --project registry/runtimes/<runtime>
```

Ardından `smoke.py`'yi o venv'in Python'uyla ve ağ kapalıyken çalıştırır.

| Dosya | Görev |
|-------|-------|
| `pyproject.toml` | Python sürümü ve doğrudan bağımlılıklar |
| `uv.lock` | Bütün paketlerin kesin sürümleri ve özetleri. Kurulum yalnızca buradan yapılır (`--frozen`) |
| `.python-version` | uv'nin kullanacağı Python |
| `smoke.py` | Kurulum sonrası duman testi: paketler, model yapılandırması, ağırlık dosyaları, hızlandırıcılar. Modeli belleğe yüklemez. stdout'un son satırı JSON |

## Ortamı değiştirmek

1. `pyproject.toml`'u düzenleyin.
2. Kilidi yenileyin: `uv lock` (bu dizinde).
3. `go test ./internal/install/...` ve gerçek bir kurulumla deneyin.

Kurulu modeller eski kilitle kurulmuş kalır. Yeniden kurmak için modeli kaldırıp kurun.
