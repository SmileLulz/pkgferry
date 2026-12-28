#!/usr/bin/env bash
set -Eeuo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$ROOT_DIR"

./scripts/check-tools.sh \
    go git checksum mktemp find awk chmod rm

# Preserve existing Go caches before isolating HOME
GO_CACHE="$(go env GOCACHE)"
GO_MOD_CACHE="$(go env GOMODCACHE)"
GO_PATH="$(go env GOPATH)"

TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/pkgferry-test.XXXXXX")"

cleanup() {
    if [[ "${KEEP:-0}" == 1 ]]; then
        printf 'Keeping test environment: %s\n' "$TEST_ROOT" >&2
        return
    fi

    chmod -R u+w "$TEST_ROOT" 2>/dev/null || true
    rm -rf -- "$TEST_ROOT"
}

trap cleanup EXIT

mkdir -p \
    "$TEST_ROOT/home" \
    "$TEST_ROOT/xdg" \
    "$TEST_ROOT/cache"

export HOME="$TEST_ROOT/home"
export XDG_CONFIG_HOME="$TEST_ROOT/xdg"
export XDG_CACHE_HOME="$TEST_ROOT/cache"

export GOCACHE="$GO_CACHE"
export GOMODCACHE="$GO_MOD_CACHE"
export GOPATH="$GO_PATH"

export GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME="pkgferry-test"
export GIT_AUTHOR_EMAIL="test@example.invalid"
export GIT_COMMITTER_NAME="pkgferry-test"
export GIT_COMMITTER_EMAIL="test@example.invalid"

printf '\n== Formatting ==\n'

UNFORMATTED="$(
    find . -type f -name '*.go' \
        -not -path './.git/*' \
        -not -path './vendor/*' \
        -print0 |
        xargs -0 gofmt -l
)"

if [[ -n "$UNFORMATTED" ]]; then
    printf 'The following files need gofmt:\n%s\n' "$UNFORMATTED" >&2
    exit 1
fi

printf 'Formatting looks good.\n'

printf '\n== go vet ==\n'
go vet ./...

printf '\n== go test ==\n'
go test -count=1 "$@" ./...

printf '\nAll checks passed.\n'
