#!/usr/bin/env bash
# BAZ Voice Studio — gerçek yığın smoke testi (yerel = CI).
#
# PostgreSQL + Redis (docker compose), Go API, AI engine ve web production
# build'ini başlatır; Playwright ile arayüzü taklit edilmemiş gerçek verilerle
# doğrular. Yalnızca kendi başlattığı süreçleri kapatır. Portlardan biri
# doluysa hiçbir şeyi durdurmadan çıkar.
#
# Gereksinim: .env (make setup), Docker, Go, uv, pnpm, Playwright tarayıcısı.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOGS="$ROOT/.smoke-logs"
API_URL="http://127.0.0.1:8410/api/v1"
pids=()

say() { printf '\n▶ %s\n' "$*"; }
fail() {
  printf '✘ %s\n' "$*" >&2
  exit 1
}

cleanup() {
  local code=$?
  for pid in ${pids[@]+"${pids[@]}"}; do
    kill "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  if [[ $code -ne 0 ]]; then
    printf '\nSmoke başarısız. Süreç günlükleri: %s\n' "$LOGS" >&2
  fi
  exit "$code"
}
trap cleanup EXIT INT TERM

[[ -f "$ROOT/.env" ]] || fail ".env yok. Önce çalıştırın: make setup"

for port in 8410 8420 3410; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
    fail "Port $port kullanımda. Smoke testi kendi API/engine/web süreçlerini başlatır; çalışanları kapatıp tekrar deneyin."
  fi
done

rm -rf "$LOGS"
mkdir -p "$LOGS"

say "Altyapı (PostgreSQL, Redis)"
make -C "$ROOT" --no-print-directory infra-up

say "Derleme: API ve web"
make -C "$ROOT" --no-print-directory api-build
make -C "$ROOT" --no-print-directory web-build >"$LOGS/web-build.log" 2>&1 || {
  tail -40 "$LOGS/web-build.log" >&2
  fail "Web build başarısız"
}

say "AI engine ve API başlatılıyor"
(cd "$ROOT/ai-engine" && exec uv run baz-engine) >"$LOGS/engine.log" 2>&1 &
pids+=($!)
(cd "$ROOT/backend" && exec ./bin/baz-server api) >"$LOGS/api.log" 2>&1 &
pids+=($!)

# Sağlık: API ayakta ve engine'e token ile ulaşabiliyor.
wait_for() {
  local what=$1 check=$2
  for _ in $(seq 1 60); do
    if eval "$check" >/dev/null 2>&1; then
      echo "✔ $what"
      return 0
    fi
    sleep 1
  done
  fail "$what 60 sn içinde hazır olmadı"
}
wait_for "API yanıt veriyor" "curl -sf $API_URL/system/health"
wait_for "API engine'e ulaşıyor" "curl -sf $API_URL/system/engine | grep -q '\"status\":\"ok\"'"
wait_for "İlk kaynak ölçümü alındı" "curl -sf $API_URL/system/resources"

# API açılışta katalogu senkronladı mı? Katalogdaki her model veritabanında aktif olmalı.
expected=$(find "$ROOT/registry/catalog" -name '*.yaml' | wc -l | tr -d ' ')
active=$(cd "$ROOT/backend" && ./bin/baz-server registry status 2>>"$LOGS/registry.log" | awk 'NR > 1 && $3 == "active"' | wc -l | tr -d ' ')
[ "$active" = "$expected" ] || fail "Model kataloğu senkronlanmamış: $expected modelden $active tanesi aktif (registry.log)"
echo "✔ Model kataloğu veritabanında ($active model)"

say "Tarayıcı smoke testi (Playwright, gerçek API)"
pnpm --dir "$ROOT/frontend" exec playwright test --config playwright.smoke.config.ts

echo
echo "✔ Smoke testi geçti"
