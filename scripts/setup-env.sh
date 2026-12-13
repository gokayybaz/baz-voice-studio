#!/usr/bin/env bash
# BAZ Voice Studio — yerel .env dosyasını hazırlar.
#
# - .env yoksa .env.example'dan oluşturur (izinler: 600).
# - BAZ_ENGINE_TOKEN boşsa kriptografik olarak rastgele bir değer üretir.
# - Var olan değerlere asla dokunmaz; token değeri ekrana yazılmaz.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
env_file="${1:-$root/.env}"
example="$root/.env.example"

if [[ ! -f "$env_file" ]]; then
  cp "$example" "$env_file"
  chmod 600 "$env_file"
  echo "✔ .env oluşturuldu ($env_file)"
else
  echo "• .env zaten var, mevcut değerler korunuyor"
fi

# Satır başındaki BAZ_ENGINE_TOKEN atamasının değerini (yorumsuz) okur.
current_token() {
  grep -E '^BAZ_ENGINE_TOKEN=' "$env_file" | head -n1 | sed -E 's/^BAZ_ENGINE_TOKEN=//; s/[[:space:]]+#.*$//; s/[[:space:]]+$//'
}

if ! grep -qE '^BAZ_ENGINE_TOKEN=' "$env_file"; then
  printf '\nBAZ_ENGINE_TOKEN=\n' >> "$env_file"
fi

if [[ -z "$(current_token)" ]]; then
  token="$(openssl rand -hex 32)"
  tmp="$(mktemp "${env_file}.XXXXXX")"
  # Yalnızca ilk BAZ_ENGINE_TOKEN satırını değiştirir; satır sonundaki yorum korunur.
  awk -v token="$token" '
    !done && /^BAZ_ENGINE_TOKEN=/ {
      comment = ""
      if (match($0, /[[:space:]]+#.*$/)) comment = substr($0, RSTART)
      print "BAZ_ENGINE_TOKEN=" token comment
      done = 1
      next
    }
    { print }
  ' "$env_file" > "$tmp"
  chmod 600 "$tmp"
  mv "$tmp" "$env_file"
  echo "✔ BAZ_ENGINE_TOKEN üretildi (64 karakter, değer gösterilmiyor)"
else
  echo "• BAZ_ENGINE_TOKEN zaten tanımlı"
fi
