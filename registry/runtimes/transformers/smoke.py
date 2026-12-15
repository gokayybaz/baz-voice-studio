"""Kurulum sonrası duman testi: "transformers" runtime (ADR-030).

Modeli belleğe yüklemez (02.08). Paketlerin içe aktarıldığını, model
yapılandırmasının ve ağırlık dosyalarının başlığının okunduğunu ve
kullanılabilir hızlandırıcıları denetler. Ağ kullanmaz.

Kullanım: python smoke.py <model_dizini>
Çıktı: stdout'un son satırında tek bir JSON nesnesi. Çıkış kodu 0: geçti.
"""

import json
import platform
import sys
from pathlib import Path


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
        import torch
        import transformers

        result["packages"] = {"torch": torch.__version__, "transformers": transformers.__version__}
        result["devices"] = {
            "mps": bool(torch.backends.mps.is_available()),
            "cuda": bool(torch.cuda.is_available()),
        }
        return f"torch {torch.__version__}, transformers {transformers.__version__}"

    def config() -> str:
        from transformers import AutoConfig

        cfg = AutoConfig.from_pretrained(model_dir, local_files_only=True)
        return f"model_type={cfg.model_type}"

    def weights() -> str:
        from safetensors import safe_open

        files = sorted(model_dir.glob("*.safetensors"))
        if not files:
            raise FileNotFoundError("*.safetensors dosyası yok")
        tensors = 0
        for f in files:
            with safe_open(f, framework="pt") as h:
                tensors += len(list(h.keys()))
        return f"{len(files)} dosya, {tensors} tensör"

    if check("imports", imports) is not None:
        check("config", config)
        check("weights", weights)
    result["ok"] = all(c["ok"] for c in checks)
    print(json.dumps(result, ensure_ascii=False))
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
