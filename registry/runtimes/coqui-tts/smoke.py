"""Kurulum sonrası duman testi: "coqui-tts" runtime (ADR-030).

Modeli belleğe yüklemez (02.08). Paketlerin içe aktarıldığını, XTTS
yapılandırmasının okunduğunu, gereken dosyaların bulunduğunu ve
kullanılabilir hızlandırıcıları denetler. Ağ kullanmaz.

Kullanım: python smoke.py <model_dizini>
Çıktı: stdout'un son satırında tek bir JSON nesnesi. Çıkış kodu 0: geçti.
"""

import json
import platform
import sys
from pathlib import Path

REQUIRED = ("config.json", "model.pth", "dvae.pth", "mel_stats.pth", "speakers_xtts.pth", "vocab.json")


def main() -> int:
    model_dir = Path(sys.argv[1])
    checks: list[dict[str, object]] = []
    result: dict[str, object] = {"python": platform.python_version(), "checks": checks}

    def check(name: str, fn) -> object:  # noqa: ANN001
        try:
            detail = fn()
        except Exception as exc:  # noqa: BLE001 - her hata rapora girer
            checks.append({"name": name, "ok": False, "detail": f"{type(exc).__name__}: {exc}"[:300]})
            return None
        checks.append({"name": name, "ok": True, "detail": str(detail)})
        return detail

    def imports() -> str:
        from importlib.metadata import version

        import torch
        import TTS  # noqa: F401

        result["packages"] = {"torch": torch.__version__, "coqui-tts": version("coqui-tts")}
        result["devices"] = {
            "mps": bool(torch.backends.mps.is_available()),
            "cuda": bool(torch.cuda.is_available()),
        }
        return f"torch {torch.__version__}, coqui-tts {version('coqui-tts')}"

    def config() -> str:
        from TTS.tts.configs.xtts_config import XttsConfig

        cfg = XttsConfig()
        cfg.load_json(str(model_dir / "config.json"))
        return f"model={cfg.model}, {len(cfg.languages)} dil"

    def files() -> str:
        missing = [f for f in REQUIRED if not (model_dir / f).is_file()]
        if missing:
            raise FileNotFoundError(", ".join(missing))
        return f"{len(REQUIRED)} dosya"

    if check("imports", imports) is not None:
        check("config", config)
        check("files", files)
    result["ok"] = all(c["ok"] for c in checks)
    print(json.dumps(result, ensure_ascii=False))
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
