#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$ROOT"

if [[ "$(uname -s)" != "Linux" ]]; then
    echo "Error: pkgferry tests must run on Linux." >&2
    exit 1
fi

for command in go mktemp grep chmod rm mkdir; do
    if ! command -v "$command" >/dev/null 2>&1; then
        echo "Error: missing required command: $command" >&2
        exit 1
    fi
done

TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/pkgferry-test.XXXXXX")"

cleanup() {
    if [[ -n "${KEEP:-}" ]]; then
        echo "Keeping test directory: $TEST_ROOT" >&2
        return
    fi

    chmod -R u+w "$TEST_ROOT" 2>/dev/null || true
    rm -rf "$TEST_ROOT"
}

trap cleanup EXIT

# Isolated XDG environment.
export HOME="$TEST_ROOT/home"
export XDG_CONFIG_HOME="$TEST_ROOT/xdg/config"
export XDG_STATE_HOME="$TEST_ROOT/xdg/state"
export XDG_DATA_HOME="$TEST_ROOT/xdg/data"

mkdir -p \
    "$HOME" \
    "$XDG_CONFIG_HOME" \
    "$XDG_STATE_HOME" \
    "$XDG_DATA_HOME"

export GIT_CONFIG_NOSYSTEM=1

echo
echo "Running unit tests..."
go test ./...

echo
echo "Running static analysis..."
go vet ./...

echo
echo "Building pkgferry..."
./build.sh go

echo
echo "Testing CLI help..."
./pkgferry --help >/dev/null

echo
echo "Testing version command..."
./pkgferry version >/dev/null

echo
echo "Testing AppImage template generation..."

GENERATED="$TEST_ROOT/gitfourchette.sh"

./pkgferry --gen appimage "$GENERATED"

if [[ ! -f "$GENERATED" ]]; then
    echo "Error: installer script wasn't generated." >&2
    exit 1
fi

if ! grep -q 'APP_ID="gitfourchette"' "$GENERATED"; then
    echo "Error: incorrect application ID." >&2
    exit 1
fi

if [[ ! -x "$GENERATED" ]]; then
    echo "Error: generated script isn't executable." >&2
    exit 1
fi

echo
echo "All tests completed successfully."
