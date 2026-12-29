#!/usr/bin/env bash
set -Eeuo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$ROOT"

./scripts/check-tools.sh go

APP_NAME="pkgferry"
MAIN_PACKAGE="./cmd/pkgferry"

VERSION="$(tr -d '[:space:]' < VERSION)"
COMMIT="$(git rev-parse --short=12 HEAD 2>/dev/null || printf 'unknown')"
BUILD_DATE="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"

OUTDIR="${1:-dist}"

if [[ -z "$VERSION" ]]; then
    printf 'Error: VERSION is empty.\n' >&2
    exit 1
fi

LD_FLAGS="-s -w -X github.com/SmileLulz/pkgferry/internal/version.Version=$VERSION -X github.com/SmileLulz/pkgferry/internal/cli.Commit=$COMMIT -X github.com/SmileLulz/pkgferry/internal/cli.BuildDate=$BUILD_DATE"

TARGETS=(
    "linux/amd64"
    "linux/arm64"
    "linux/arm"
    "linux/riscv64"
    "darwin/amd64"
    "darwin/arm64"
    "windows/amd64"
    "windows/arm64"
    "android/arm64"
)

mkdir -p "$OUTDIR"

for target in "${TARGETS[@]}"; do
    OS="${target%/*}"
    ARCH="${target#*/}"

    OUTPUT="$OUTDIR/$APP_NAME-$OS-$ARCH"

    [[ "$OS" == windows ]] && OUTPUT+=".exe"

    printf 'Building %s/%s -> %s\n' "$OS" "$ARCH" "$OUTPUT"

    ENV_ARGS=(
        "CGO_ENABLED=0"
        "GOOS=$OS"
        "GOARCH=$ARCH"
    )

    [[ "$ARCH" == arm ]] && ENV_ARGS+=("GOARM=7")

    env "${ENV_ARGS[@]}" go build \
        -trimpath \
        -buildvcs=false \
        -ldflags "$LD_FLAGS" \
        -o "$OUTPUT" \
        "$MAIN_PACKAGE"
done

(
    cd "$OUTDIR"

    rm -f checksums.txt
    shopt -s nullglob

    files=()
    for file in *; do
        [[ -f "$file" ]] && files+=("$file")
    done

    if ((${#files[@]})); then
        if command -v sha256sum >/dev/null 2>&1; then
            sha256sum "${files[@]}" > checksums.txt
        elif command -v shasum >/dev/null 2>&1; then
            shasum -a 256 "${files[@]}" > checksums.txt
        else
            printf 'Warning: no SHA-256 utility available.\n' >&2
        fi
    fi
)

printf 'Builds and checksums written to %s/\n' "$OUTDIR"
