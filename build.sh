#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$ROOT"

if [[ "$(uname -s)" != "Linux" ]]; then
    echo "Error: pkgferry builds are Linux-only." >&2
    exit 1
fi

VERSION="${VERSION:-$(tr -d '[:space:]' < VERSION)}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo unknown)}"
BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"

if [[ -z "$VERSION" ]]; then
    echo "Error: VERSION must not be empty." >&2
    exit 1
fi

MODULE="$(go list -m)"

LDFLAGS="-s -w"
LDFLAGS+=" -X ${MODULE}/src/cmd.Version=${VERSION}"
LDFLAGS+=" -X ${MODULE}/src/cmd.Commit=${COMMIT}"
LDFLAGS+=" -X ${MODULE}/src/cmd.BuildDate=${BUILD_DATE}"

NFPM_VERSION="v2.49.0"

# ------------------------------------------------------------
# Helpers
# ------------------------------------------------------------

usage() {
    cat <<EOF
pkgferry build utility

Usage:
    ./build.sh <command> [arguments...]

Commands:
    go              Build for a Linux architecture
    test            Run Go unit tests
    race            Run tests with the race detector
    vet             Run go vet
    cross           Cross-compile supported Linux architectures
    arch            Build an Arch Linux package
    deb             Build a Debian package
    rpm             Build an RPM package
    man             Generate Unix manual pages
    clean           Remove build artifacts

Examples:
    ./build.sh go
    ./build.sh test
    ./build.sh race
    ./build.sh vet
    ./build.sh cross

    ./build.sh arch
    ./build.sh deb
    ./build.sh rpm

Cross-architecture packages:

    GOARCH=arm64 ./build.sh deb
    GOARCH=riscv64 ./build.sh deb
    GOARCH=arm64 ./build.sh rpm

EOF
}

require_command() {
    if ! command -v "$1" >/dev/null 2>&1; then
        echo "Error: required command not found: $1" >&2
        exit 1
    fi
}

# ------------------------------------------------------------
# Checksums
# ------------------------------------------------------------

regen_checksums() {
    local outdir="${1:-dist}"
    local files=()

    [[ -d "$outdir" ]] || return 0

    for file in "$outdir"/*; do
        [[ -f "$file" ]] || continue
        [[ "$(basename "$file")" == "checksums.txt" ]] && continue

        files+=("$(basename "$file")")
    done

    ((${#files[@]} > 0)) || return 0

    (
        cd "$outdir"

        if command -v sha256sum >/dev/null 2>&1; then
            sha256sum -- "${files[@]}" > checksums.txt
        elif command -v shasum >/dev/null 2>&1; then
            shasum -a 256 -- "${files[@]}" > checksums.txt
        else
            echo "Error: sha256sum or shasum is required." >&2
            exit 1
        fi
    )
}

# ------------------------------------------------------------
# Package assets
# ------------------------------------------------------------

prepare_package_assets() {
    local asset_dir="$ROOT/build/package-assets"
    local temp_dir
    local helper
    local host_arch

    host_arch="$(go env GOHOSTARCH)"

    echo
    echo "Preparing package assets..."

    rm -rf -- "$asset_dir"

    mkdir -p \
        "$asset_dir/man" \
        "$asset_dir/completions"

    temp_dir="$(mktemp -d "${TMPDIR:-/tmp}/pkgferry-assets.XXXXXX")"
    helper="$temp_dir/pkgferry"

    cleanup() {
        chmod -R u+rwX -- "$temp_dir" 2>/dev/null || true
        rm -rf -- "$temp_dir"
    }

    echo "Building host-native asset generator ($host_arch)..."

    if ! env \
        GOOS=linux \
        GOARCH="$host_arch" \
        CGO_ENABLED=0 \
        go build \
            -trimpath \
            -buildvcs=false \
            -ldflags "$LDFLAGS" \
            -o "$helper" \
            ./src; then

        cleanup
        return 1
    fi

    if ! (
        export XDG_CONFIG_HOME="$temp_dir/config"
        export XDG_STATE_HOME="$temp_dir/state"
        export XDG_DATA_HOME="$temp_dir/data"

        echo "Generating manual pages..."

        "$helper" man "$asset_dir/man" >/dev/null

        echo "Generating Bash completion..."

        "$helper" completion bash \
            > "$asset_dir/completions/pkgferry.bash"

        echo "Generating Zsh completion..."

        "$helper" completion zsh \
            > "$asset_dir/completions/_pkgferry"

        echo "Generating Fish completion..."

        "$helper" completion fish \
            > "$asset_dir/completions/pkgferry.fish"
    ); then
        cleanup
        return 1
    fi

    cleanup

    echo "Package assets prepared successfully."
}

# ------------------------------------------------------------
# Native build
# ------------------------------------------------------------

run_go() {
    local target_arch="${GOARCH:-$(go env GOHOSTARCH)}"

    local -a envs=(
        "GOOS=linux"
        "GOARCH=$target_arch"
        "CGO_ENABLED=0"
    )

    if [[ "$target_arch" == "arm" ]]; then
        envs+=("GOARM=${GOARM:-7}")
    fi

    echo "Building pkgferry ${VERSION} for Linux/${target_arch}..."

    env "${envs[@]}" go build \
        -trimpath \
        -buildvcs=false \
        -ldflags "$LDFLAGS" \
        -o pkgferry \
        ./src

    echo
    echo "Build complete: ./pkgferry"
}

# ------------------------------------------------------------
# Unit tests
# ------------------------------------------------------------

run_test() {
    echo "Running Go unit tests..."
    go test "$@" ./...
}

run_race() {
    echo "Running Go race detector..."
    go test -race ./...
}

run_vet() {
    echo "Running go vet..."
    go vet ./...
}

# ------------------------------------------------------------
# Cross-compilation
# ------------------------------------------------------------

run_cross() {
    ./scripts/build-static-binaries.sh "${1:-dist}"
}

# ------------------------------------------------------------
# Arch Linux packaging
# ------------------------------------------------------------

run_arch() {
    require_command makepkg
    require_command go
    require_command git

    if [[ "$EUID" -eq 0 ]]; then
        echo "Error: makepkg must not be run as root." >&2
        exit 1
    fi

    if [[ ! -f packaging/arch/PKGBUILD ]]; then
        echo "Error: packaging/arch/PKGBUILD not found." >&2
        exit 1
    fi

    mkdir -p dist

    export PKGDEST="$ROOT/dist"

    echo
    echo "Building Arch Linux package from working tree..."

    makepkg \
        --dir "$ROOT/packaging/arch" \
        --syncdeps \
        --cleanbuild \
        --clean \
        "$@"

    regen_checksums "$ROOT/dist"

    echo
    echo "Arch package build complete."
}

# ------------------------------------------------------------
# Debian/RPM packaging
# ------------------------------------------------------------

run_nfpm() {
    local package_type="$1"
    shift

    local target_arch="${GOARCH:-$(go env GOHOSTARCH)}"
    local host_arch
    local arch_supported=false

    host_arch="$(go env GOHOSTARCH)"

    case "$package_type:$target_arch" in
        deb:amd64|deb:arm64|deb:riscv64)
            arch_supported=true
            ;;
        rpm:amd64|rpm:arm64)
            arch_supported=true
            ;;
    esac

    if [[ "$arch_supported" != true ]]; then
        echo "Error: .$package_type packaging does not support $target_arch." >&2
        exit 1
    fi

    require_command go

    if [[ ! -f packaging/nfpm.yaml ]]; then
        echo "Error: packaging/nfpm.yaml not found." >&2
        exit 1
    fi

    if [[ ! -f LICENSE ]]; then
        echo "Error: LICENSE file not found." >&2
        exit 1
    fi

    if [[ ! -f README.md ]]; then
        echo "Error: README.md not found." >&2
        exit 1
    fi

    # Build the actual target executable.
    GOARCH="$target_arch" run_go

    # Generate man pages and shell completions using the host architecture.
    prepare_package_assets

    mkdir -p dist

    echo
    echo "Building .$package_type package for $target_arch (v$VERSION)..."

    # nfpm itself must run on the build host, not the target architecture.
    env \
        ARCH="$target_arch" \
        VERSION="$VERSION" \
        GOTOOLCHAIN=auto \
        GOOS=linux \
        GOARCH="$host_arch" \
        CGO_ENABLED=0 \
        go run \
            "github.com/goreleaser/nfpm/v2/cmd/nfpm@${NFPM_VERSION}" \
            pkg \
            --packager "$package_type" \
            --config packaging/nfpm.yaml \
            --target dist/

    regen_checksums "$ROOT/dist"

    echo
    echo ".$package_type package build complete."
}

# ------------------------------------------------------------
# Manual pages
# ------------------------------------------------------------

run_man() {
    if [[ ! -x ./pkgferry ]]; then
        run_go
    fi

    ./pkgferry man ./man
}

# ------------------------------------------------------------
# Command dispatch
# ------------------------------------------------------------

if [[ $# -lt 1 ]]; then
    usage
    exit 1
fi

command="$1"
shift

case "$command" in
    -h|--help)
        usage
        ;;
    go)
        run_go "$@"
        ;;
    test)
        run_test "$@"
        ;;
    race)
        run_race
        ;;
    vet)
        run_vet
        ;;
    cross)
        run_cross "$@"
        ;;
    arch)
        run_arch "$@"
        ;;
    deb)
        run_nfpm deb "$@"
        ;;
    rpm)
        run_nfpm rpm "$@"
        ;;
    man)
        run_man
        ;;
    clean)
        ./clean.sh
        ;;
    *)
        echo "Error: unknown command '$command'." >&2
        usage
        exit 1
        ;;
esac
