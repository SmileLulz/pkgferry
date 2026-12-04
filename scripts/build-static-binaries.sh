#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$ROOT"

if [[ "$(uname -s)" != "Linux" ]]; then
    echo "Error: pkgferry cross-builds must run on Linux." >&2
    exit 1
fi

VERSION="${VERSION:-$(tr -d '[:space:]' < VERSION)}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo unknown)}"
BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"

OUTDIR="${1:-dist}"

if [[ -z "$VERSION" ]]; then
    echo "Error: VERSION must not be empty." >&2
    exit 1
fi

MODULE="$(go list -m)"

LDFLAGS="-s -w"
LDFLAGS+=" -X ${MODULE}/src/cmd.Version=${VERSION}"
LDFLAGS+=" -X ${MODULE}/src/cmd.Commit=${COMMIT}"
LDFLAGS+=" -X ${MODULE}/src/cmd.BuildDate=${BUILD_DATE}"

mkdir -p "$OUTDIR"

TARGETS=(
    "linux/amd64"
    "linux/arm64"
    "linux/arm"
    "linux/riscv64"
)

for target in "${TARGETS[@]}"; do
    os="${target%/*}"
    arch="${target#*/}"

    bin="$OUTDIR/pkgferry-$VERSION-$os-$arch"

    echo
    echo "Building $os/$arch -> $bin"

    env_args=(
        "CGO_ENABLED=0"
        "GOOS=$os"
        "GOARCH=$arch"
    )

    [[ "$arch" == "arm" ]] && env_args+=("GOARM=7")

    env "${env_args[@]}" go build \
        -trimpath \
        -buildvcs=false \
        -ldflags "$LDFLAGS" \
        -o "$bin" \
        ./src
done

# Generate SHA-256 checksums.
files=()

for file in "$OUTDIR"/*; do
    [[ -f "$file" ]] || continue
    [[ "$(basename "$file")" == "checksums.txt" ]] && continue

    files+=("$(basename "$file")")
done

if ((${#files[@]} > 0)); then
    (
        cd "$OUTDIR"
        sha256sum -- "${files[@]}" > checksums.txt
    )
fi

echo
echo "All Linux builds completed."
echo "Output: $OUTDIR/"
