#!/usr/bin/env bash
# Verilen dizindeki Go dosyalarının gofmt ile biçimlendirildiğini doğrular.
set -euo pipefail

dir="${1:-.}"
unformatted="$(gofmt -l "$dir")"
if [[ -n "$unformatted" ]]; then
  echo "gofmt gerekli (düzeltmek için: gofmt -w $dir):"
  echo "$unformatted"
  exit 1
fi
echo "gofmt: tüm dosyalar biçimli"
