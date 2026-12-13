"""Ortam değişkeni sözleşmesini doğrular (contracts/env.schema.json).

Kontroller:
  1. Kök .env.example anahtarları == şemadaki değişkenler; değerler şemaya uyar.
  2. Gizli (x-baz-secret) değişkenlerin örnek değeri boş ya da yer tutucudur.
  3. Sahiplik kod ile tutarlı:
     - api     → backend/internal/config içinde `env:"KEY"` etiketi (ve tersi)
     - engine  → ai-engine Settings alanı (BAZ_ + alan adı) (ve tersi)
     - compose → docker-compose.yml içinde ${KEY} (ve tersi)
  4. frontend/.env.example anahtarları == frontend/src içindeki
     process.env.NEXT_PUBLIC_* kullanımları.
  5. Planlanan değişkenler .env.example'da yer almaz.

Çalıştırma: make contracts-check (ai-engine'in uv ortamıyla).
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parents[1]
PLACEHOLDER = "change-me-local-only"


def parse_env(path: Path) -> dict[str, str]:
    values: dict[str, str] = {}
    for raw in path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        key, sep, value = line.partition("=")
        if not sep:
            raise SystemExit(f"{path}: geçersiz satır: {raw!r}")
        value = re.split(r"\s+#", value, maxsplit=1)[0].strip()
        values[key.strip()] = value
    return values


def go_env_tags() -> set[str]:
    tags: set[str] = set()
    for file in (ROOT / "backend/internal/config").glob("*.go"):
        if not file.name.endswith("_test.go"):
            tags |= set(re.findall(r'env:"([A-Z0-9_]+)"', file.read_text(encoding="utf-8")))
    return tags


def engine_settings() -> set[str]:
    sys.path.insert(0, str(ROOT / "ai-engine"))
    from app.config import Settings  # noqa: PLC0415 — the engine is not installed in this script's path

    prefix = str(Settings.model_config.get("env_prefix", ""))
    return {f"{prefix}{name}".upper() for name in Settings.model_fields}


def compose_vars() -> set[str]:
    text = (ROOT / "docker-compose.yml").read_text(encoding="utf-8")
    return set(re.findall(r"(?<!\$)\$\{([A-Z0-9_]+)", text))


def frontend_vars() -> set[str]:
    found: set[str] = set()
    for file in (ROOT / "frontend/src").rglob("*.ts*"):
        text = file.read_text(encoding="utf-8")
        found |= set(re.findall(r"process\.env\.(NEXT_PUBLIC_[A-Z0-9_]+)", text))
    return found


def main() -> int:
    schema = json.loads((ROOT / "contracts/env.schema.json").read_text(encoding="utf-8"))
    props: dict[str, dict[str, object]] = schema["properties"]
    env = parse_env(ROOT / ".env.example")
    errors: list[str] = []

    def diff(label: str, expected: set[str], actual: set[str]) -> None:
        for key in sorted(expected - actual):
            errors.append(f"{label}: eksik → {key}")
        for key in sorted(actual - expected):
            errors.append(f"{label}: şemada tanımsız → {key}")

    # 1. Anahtarlar ve değerler
    diff(".env.example ↔ şema", set(props), set(env))
    errors.extend(
        f".env.example değeri geçersiz: {'/'.join(map(str, e.path))}: {e.message}"
        for e in Draft202012Validator(schema).iter_errors(env)
    )

    # 2. Gizli değerler
    for key, spec in props.items():
        value = env.get(key, "")
        if spec.get("x-baz-secret") and value and PLACEHOLDER not in value:
            errors.append(f"{key}: gizli değişkenin örnek değeri boş ya da '{PLACEHOLDER}' olmalı")

    # 3. Sahiplik
    def owned(owner: str) -> set[str]:
        return {k for k, s in props.items() if owner in s.get("x-baz-owners", [])}  # type: ignore[operator]

    diff("api (Go config)", owned("api"), go_env_tags())
    diff("engine (Python Settings)", owned("engine"), engine_settings())
    diff("compose (docker-compose.yml)", owned("compose"), compose_vars())

    # 4. Frontend
    web_example = set(parse_env(ROOT / "frontend/.env.example"))
    diff("frontend/.env.example ↔ frontend/src", frontend_vars(), web_example)

    # 5. Planlananlar
    errors.extend(
        f"{key}: planlanan değişken .env.example'da yer almamalı"
        for key in schema.get("x-baz-planned", {}).get("variables", {})
        if key in env
    )

    if errors:
        print("Ortam değişkeni sözleşmesi ihlal edildi:")
        for err in errors:
            print(f"  ✘ {err}")
        return 1
    print(
        f"Ortam değişkeni sözleşmesi geçerli: {len(props)} kök"
        f" + {len(frontend_vars())} frontend değişkeni"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
