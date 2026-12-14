#!/usr/bin/env bash
# BAZ Voice Studio — tüm servisleri geliştirme modunda birlikte başlatır.
#
# Altyapı (PostgreSQL, Redis) → AI engine (8420) → API (8410) → web (3410).
# Çıktılar servis adıyla öneklenir. Ctrl+C yalnızca bu betiğin başlattığı
# süreçleri durdurur; altyapı konteynerleri çalışmaya devam eder (make infra-down).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
pids=()

# shellcheck disable=SC2329 # trap ile çağrılır
cleanup() {
  trap - EXIT INT TERM
  echo
  echo "■ Servisler durduruluyor…"
  for pid in ${pids[@]+"${pids[@]}"}; do
    # Alt süreçleri (go run, uv run, next) de kapsamak için süreç grubuna sinyal.
    kill -- "-$pid" 2>/dev/null || kill "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
}
trap cleanup EXIT
# Ctrl+C / SIGTERM: kullanıcı durdurdu — hata değil. Çıkış, EXIT tuzağıyla temizler.
trap 'exit 0' INT TERM

[[ -f "$ROOT/.env" ]] || {
  echo "✘ .env yok. Önce çalıştırın: make setup" >&2
  exit 1
}

for port in 8410 8420 3410; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
    echo "✘ Port $port kullanımda. Çalışan servisi kapatın ya da yalnızca eksik olanı tek başına başlatın (make api-dev / engine-dev / web-dev)." >&2
    exit 1
  fi
done

make -C "$ROOT" --no-print-directory infra-up

# start <ad> <make hedefi>: çıktıyı "[ad] " önekiyle yazar, kendi süreç grubunda çalışır.
start() {
  local name=$1 target=$2
  set -m
  (make -C "$ROOT" --no-print-directory "$target" 2>&1 | sed -u "s/^/[$name] /") &
  pids+=($!)
  set +m
}

start engine engine-dev
start api api-dev
start web web-dev

echo
echo "▶ Web:    http://localhost:3410"
echo "▶ API:    http://127.0.0.1:8410/api/v1/system/health"
echo "▶ Engine: http://127.0.0.1:8420 (yalnızca backend, token ile)"
echo "  Durdurmak için Ctrl+C"
echo

# Bir servis çökerse diğerlerini de kapat: yarım çalışan yığın yanıltıcı olur.
# (macOS'taki bash 3.2'de `wait -n` yok; süreçler yoklanır.)
while true; do
  for pid in "${pids[@]}"; do
    kill -0 "$pid" 2>/dev/null || break 2
  done
  sleep 1
done
echo "✘ Bir servis durdu; diğerleri kapatılıyor." >&2
exit 1
