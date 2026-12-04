#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$ROOT"

echo "Removing pkgferry build and packaging artifacts..."

rm -rf \
    ./dist \
    ./man \
    ./build \
    ./coverage \
    ./packaging/arch/src \
    ./packaging/arch/pkg

rm -fv \
    ./pkgferry \
    ./coverage.out \
    ./coverage.html \
    ./packaging/arch/*.pkg.tar.zst \
    ./packaging/arch/*.src.tar.*

echo "Done."
