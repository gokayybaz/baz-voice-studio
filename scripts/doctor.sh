#!/usr/bin/env bash
# BAZ Voice Studio — geliştirme ortamı kontrolü.
# Gerekli araçlar eksikse 1 ile çıkar; opsiyonel araçlar yalnızca uyarı verir.
set -uo pipefail

RED=$'\033[31m'; GREEN=$'\033[32m'; YELLOW=$'\033[33m'; DIM=$'\033[2m'; RESET=$'\033[0m'
[[ -t 1 ]] || { RED=""; GREEN=""; YELLOW=""; DIM=""; RESET=""; }

failures=0
warnings=0

ok()   { printf "  %s✔%s %-14s %s\n" "$GREEN" "$RESET" "$1" "$2"; }
fail() { printf "  %s✘%s %-14s %s\n" "$RED" "$RESET" "$1" "$2"; failures=$((failures + 1)); }
warn() { printf "  %s!%s %-14s %s\n" "$YELLOW" "$RESET" "$1" "$2"; warnings=$((warnings + 1)); }

# version_ge A B → A >= B (noktalı sürümler)
version_ge() {
  [[ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n1)" == "$2" ]]
}

# check NAME MIN_VERSION VERSION_COMMAND REGEX REQUIRED HINT
check() {
  local name="$1" min="$2" cmd="$3" regex="$4" required="$5" hint="$6"
  local bin="${cmd%% *}"
  if ! command -v "$bin" >/dev/null 2>&1; then
    if [[ "$required" == "yes" ]]; then fail "$name" "bulunamadı — $hint"; else warn "$name" "bulunamadı (opsiyonel) — $hint"; fi
    return
  fi
  local out version
  out="$(eval "$cmd" 2>&1 | head -n1)"
  version="$(printf '%s' "$out" | grep -Eo "$regex" | head -n1)"
  if [[ -z "$version" ]]; then
    warn "$name" "sürüm okunamadı: $out"
  elif version_ge "$version" "$min"; then
    ok "$name" "$version ${DIM}(>= $min)${RESET}"
  elif [[ "$required" == "yes" ]]; then
    fail "$name" "$version bulundu, >= $min gerekli — $hint"
  else
    warn "$name" "$version bulundu, >= $min önerilir — $hint"
  fi
}

echo "BAZ Voice Studio — ortam kontrolü"
echo
echo "Platform"
os="$(uname -s)"; arch="$(uname -m)"
if [[ "$os" == "Darwin" ]]; then
  chip="$(sysctl -n machdep.cpu.brand_string 2>/dev/null || echo bilinmiyor)"
  mem_gb=$(( $(sysctl -n hw.memsize 2>/dev/null || echo 0) / 1024 / 1024 / 1024 ))
  ok "sistem" "macOS $(sw_vers -productVersion 2>/dev/null) · $chip · ${mem_gb} GB · $arch"
  [[ "$arch" == "arm64" ]] || warn "mimari" "Apple Silicon değil; MPS/MLX kullanılamaz"
else
  ok "sistem" "$os $arch"
fi

echo
echo "Gerekli araçlar"
check "git"    "2.40"  "git --version"     '[0-9]+\.[0-9]+(\.[0-9]+)?' yes "https://git-scm.com"
check "node"   "24.15"  "node --version"    '[0-9]+\.[0-9]+\.[0-9]+'    yes "brew install node"
check "pnpm"   "10.0"  "pnpm --version"    '[0-9]+\.[0-9]+\.[0-9]+'    yes "corepack enable pnpm"
check "go"     "1.26"  "go version"        '[0-9]+\.[0-9]+(\.[0-9]+)?' yes "brew install go"
check "uv"     "0.5"   "uv --version"      '[0-9]+\.[0-9]+\.[0-9]+'    yes "brew install uv"
check "docker" "24.0"  "docker --version"  '[0-9]+\.[0-9]+\.[0-9]+'    yes "Docker Desktop kurun"

if command -v docker >/dev/null 2>&1; then
  if docker info >/dev/null 2>&1; then
    ok "docker daemon" "çalışıyor"
  else
    fail "docker daemon" "çalışmıyor — Docker Desktop'ı başlatın"
  fi
fi

if command -v uv >/dev/null 2>&1; then
  if uv python find 3.12 >/dev/null 2>&1; then
    ok "python 3.12" "$(uv python find 3.12)"
  else
    warn "python 3.12" "uv tarafından bulunamadı — 'uv python install 3.12' (AI engine için gerekli)"
  fi
fi

echo
echo "Opsiyonel araçlar"
check "ffmpeg"  "6.0"  "ffmpeg -version"   '[0-9]+\.[0-9]+(\.[0-9]+)?' no "brew install ffmpeg (ses işleme için Phase 03'ten itibaren gerekli)"
check "make"    "3.81" "make --version"    '[0-9]+\.[0-9]+'            no "xcode-select --install"

echo
if (( failures > 0 )); then
  printf "%sSonuç: %d gerekli kontrol başarısız, %d uyarı.%s\n" "$RED" "$failures" "$warnings" "$RESET"
  exit 1
fi
printf "%sSonuç: tüm gerekli kontroller başarılı (%d uyarı).%s\n" "$GREEN" "$warnings" "$RESET"
