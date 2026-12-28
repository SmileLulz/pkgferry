#!/usr/bin/env bash
set -Eeuo pipefail

missing=()

need_go=0
need_git=0
need_find=0
need_coreutils=0
need_awk=0
need_makepkg=0
need_checksum=0

for tool in "$@"; do
    case "$tool" in
        checksum)
            if command -v sha256sum >/dev/null 2>&1 ||
               command -v shasum >/dev/null 2>&1; then
                continue
            fi
            missing+=("sha256sum or shasum")
            need_checksum=1
            ;;

        *)
            if command -v "$tool" >/dev/null 2>&1; then
                continue
            fi

            missing+=("$tool")

            case "$tool" in
                go|gofmt)
                    need_go=1
                    ;;
                git)
                    need_git=1
                    ;;
                find)
                    need_find=1
                    ;;
                awk)
                    need_awk=1
                    ;;
                mktemp|chmod|rm|mkdir|dirname|basename|grep|sed)
                    need_coreutils=1
                    ;;
                makepkg)
                    need_makepkg=1
                    ;;
            esac
            ;;
    esac
done

if ((${#missing[@]} == 0)); then
    exit 0
fi

printf 'Missing required command(s):\n' >&2

for tool in "${missing[@]}"; do
    printf '  - %s\n' "$tool" >&2
done

printf '\nInstallation suggestions:\n' >&2

# Termux also has apt-get, so it must be checked first.
if [[ -n "${TERMUX_VERSION:-}" ]]; then
    packages=()
    ((need_go)) && packages+=(golang)
    ((need_git)) && packages+=(git)
    ((need_find || need_coreutils || need_awk || need_checksum)) && packages+=(findutils coreutils gawk)

    if ((${#packages[@]})); then
        printf '  pkg install %s\n' "${packages[*]}" >&2
    fi

elif command -v pacman >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(go)
    ((need_git)) && packages+=(git)
    ((need_find || need_coreutils || need_awk || need_checksum)) && packages+=(findutils coreutils gawk)
    ((need_makepkg)) && packages+=(base-devel)

    if ((${#packages[@]})); then
        printf '  sudo pacman -S %s\n' "${packages[*]}" >&2
    fi

elif command -v apt-get >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(golang-go)
    ((need_git)) && packages+=(git)
    ((need_find || need_coreutils || need_awk || need_checksum)) && packages+=(findutils coreutils gawk)

    if ((${#packages[@]})); then
        printf '  sudo apt-get install %s\n' "${packages[*]}" >&2
    fi

elif command -v dnf >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(golang)
    ((need_git)) && packages+=(git)
    ((need_find || need_coreutils || need_awk || need_checksum)) && packages+=(findutils coreutils gawk)
    ((need_makepkg)) && packages+=(makepkg)

    if ((${#packages[@]})); then
        printf '  sudo dnf install %s\n' "${packages[*]}" >&2
    fi

elif command -v zypper >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(go)
    ((need_git)) && packages+=(git)
    ((need_find || need_coreutils || need_awk || need_checksum)) && packages+=(findutils coreutils gawk)

    if ((${#packages[@]})); then
        printf '  sudo zypper install %s\n' "${packages[*]}" >&2
    fi

elif command -v apk >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(go)
    ((need_git)) && packages+=(git)
    ((need_find || need_coreutils || need_awk || need_checksum)) && packages+=(findutils coreutils gawk)

    if ((${#packages[@]})); then
        printf '  sudo apk add %s\n' "${packages[*]}" >&2
    fi

elif command -v brew >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(go)
    ((need_git)) && packages+=(git)
    ((need_awk || need_checksum)) && packages+=(gawk)

    if ((${#packages[@]})); then
        printf '  brew install %s\n' "${packages[*]}" >&2
    fi

elif command -v port >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(go)
    ((need_git)) && packages+=(git)
    ((need_awk || need_checksum)) && packages+=(gawk)

    if ((${#packages[@]})); then
        printf '  sudo port install %s\n' "${packages[*]}" >&2
    fi

elif command -v pkg >/dev/null 2>&1; then
    packages=()
    ((need_go)) && packages+=(golang)
    ((need_git)) && packages+=(git)
    ((need_find || need_coreutils || need_awk || need_checksum)) && packages+=(findutils coreutils gawk)

    if ((${#packages[@]})); then
        printf '  pkg install %s\n' "${packages[*]}" >&2
    fi
else
    printf '  Install the missing tools using your distribution package manager.\n' >&2
fi

exit 1
