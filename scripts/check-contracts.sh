#!/usr/bin/env bash
# Sözleşmelerden kodu geçici bir klasöre üretir ve repodaki üretilmiş dosyalarla
# karşılaştırır. Fark varsa: 'make contracts-generate' çalıştırıp commit edin.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
OAPI=(go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0)

cd "$ROOT/backend"
"${OAPI[@]}" -config oapi/api.yaml -o "$TMP/apigen.gen.go" ../contracts/openapi.yaml
"${OAPI[@]}" -config oapi/engine.yaml -o "$TMP/enginegen.gen.go" ../contracts/engine.openapi.yaml
cd "$ROOT/frontend"
pnpm exec openapi-typescript ../contracts/openapi.yaml -o "$TMP/schema.gen.ts" --silent

status=0
compare() {
  if ! diff -q "$1" "$2" >/dev/null 2>&1; then
    echo "✘ güncel değil: ${2#"$ROOT"/}"
    status=1
  fi
}
compare "$TMP/apigen.gen.go" "$ROOT/backend/internal/contracts/apigen/apigen.gen.go"
compare "$TMP/enginegen.gen.go" "$ROOT/backend/internal/engine/enginegen/enginegen.gen.go"
compare "$TMP/schema.gen.ts" "$ROOT/frontend/src/lib/api/schema.gen.ts"
compare "$ROOT/contracts/registry.schema.json" "$ROOT/backend/internal/registry/schema.json"

if [ "$status" -ne 0 ]; then
  echo "Üretilmiş kod sözleşmelerle uyuşmuyor. Çalıştırın: make contracts-generate"
  exit 1
fi
echo "Üretilmiş kod sözleşmelerle güncel (Go: 2 dosya, TypeScript: 1 dosya, katalog şeması kopyası)"
