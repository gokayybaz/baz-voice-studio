#!/usr/bin/env bash
# BAZ Voice Studio — repo bütünlük testleri.
# 1) Gerekli dosyalar mevcut mu?
# 2) Hassas / büyük dosya türleri git tarafından gerçekten yok sayılıyor mu?
set -uo pipefail

cd "$(git rev-parse --show-toplevel 2>/dev/null || pwd)" || exit 1

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "HATA: git deposu değil." >&2
  exit 1
fi

pass=0; fail=0
check() { if "$@"; then pass=$((pass + 1)); else fail=$((fail + 1)); fi; }

must_exist() {
  if [[ -e "$1" ]]; then return 0; fi
  echo "  ✘ eksik dosya: $1"; return 1
}

must_ignore() {
  if git check-ignore -q --no-index "$1"; then return 0; fi
  echo "  ✘ yok sayılmalı ama sayılmıyor: $1"; return 1
}

must_track() {
  if ! git check-ignore -q --no-index "$1"; then return 0; fi
  echo "  ✘ izlenmeli ama yok sayılıyor: $1"; return 1
}

echo "Gerekli dosyalar"
for f in README.md PROJECT_STATUS.md CHANGELOG.md CONTRIBUTING.md .gitignore .gitattributes \
         .editorconfig .env.example Makefile package.json pnpm-workspace.yaml scripts/doctor.sh \
         docs/architecture/overview.md docs/architecture/backend.md docs/architecture/frontend.md \
         docs/architecture/ai-engine.md docs/architecture/database.md docs/architecture/infrastructure.md \
         docs/development/roadmap.md docs/development/phases.md docs/development/spikes.md \
         docs/development/decisions.md docs/development/technical-debt.md docs/api/README.md \
         docs/testing/README.md frontend backend ai-engine contracts registry infra; do
  check must_exist "$f"
done

echo "Yok sayılması gerekenler (gizli bilgi, ses, model)"
for f in .env .env.local backend/.env ai-engine/.env.production frontend/.env.local frontend/.env \
         baz-data/voices/references/x/ref.wav baz-data/models/installed/m/model.safetensors \
         recording.wav sample.mp3 voice.flac memo.m4a clip.ogg \
         weights.pt model.pth model.ckpt pytorch_model.bin model.onnx model.gguf \
         downloads/model.safetensors.part server.key \
         frontend/node_modules/x/index.js frontend/.next/build.js \
         ai-engine/.venv/bin/python ai-engine/.venv/pyvenv.cfg ai-engine/__pycache__/a.pyc ai-engine/.pytest_cache/v ai-engine/.mypy_cache/x backend/bin/baz-server backend/server.test \
         frontend/test-results/run/trace.zip frontend/playwright-report/index.html \
         .DS_Store app.log; do
  check must_ignore "$f"
done

echo "İzlenmesi gerekenler"
for f in .env.example frontend/.env.example contracts/openapi.yaml contracts/engine.openapi.yaml contracts/env.schema.json \
         backend/internal/contracts/apigen/apigen.gen.go backend/internal/engine/enginegen/enginegen.gen.go frontend/src/lib/api/schema.gen.ts \
         ai-engine/tests/fixtures/synthetic/sine_440hz.wav \
         'frontend/src/app/[locale]/(studio)/page.tsx' frontend/src/i18n/messages/tr.json frontend/playwright.config.ts backend/cmd/server/main.go ai-engine/app/main.py \
         registry/catalog/anka-tts.yaml contracts/openapi.yaml \
         backend/go.mod backend/go.sum backend/.golangci.yml \
         ai-engine/pyproject.toml ai-engine/uv.lock ai-engine/.python-version \
         docker-compose.yml backend/sqlc.yaml backend/migrations/00001_foundation.sql \
         backend/internal/database/dbgen/models.go backend/internal/queue/queue.go backend/internal/events/bus.go; do
  check must_track "$f"
done

echo
echo "Sonuç: $pass başarılı, $fail başarısız"
(( fail == 0 ))
