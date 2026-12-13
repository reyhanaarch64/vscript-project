#!/usr/bin/env bash
set -e

VERSION="0.10.0"
OUT="dist/geats"

if ! command -v go >/dev/null 2>&1; then
    echo "error: golang belum terpasang"
    exit 1
fi
mkdir -p dist
echo "membangun geats ${VERSION}"
echo "arsitektur : $(uname -m)"
echo

CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o "$OUT" \
    ./cmd/geats

chmod +x "$OUT"
"$OUT" --version

echo
echo "build berhasil: $(pwd)/$OUT"
