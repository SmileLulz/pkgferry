<div align="center">
  <h1>pkgferry</h1>
  <h3>A lightweight command-line tool for installing and updating applications from public release pages; supporting Linux, macOS, Windows, and Android/Termux.</h3>
  <p>It generates small, standalone Bash installer scripts for individual applications. These scripts can discover releases, select the correct asset, verify downloads, and install applications without requiring a hosting service or release API.</p>
</div>

<br>

> [!IMPORTANT]
> I built this project for my personal use case. I am not accepting pull requests for now.
> Please fork it if you want to change something.

<br>

## 🔸 Features

- Generate standalone Bash installer scripts.
- Discover releases from public HTML release pages.
- Select assets based on architecture and configurable matching rules.
- Verify SHA-256 checksums.
- Support detached GPG signatures and publisher fingerprint verification.
- Install and update AppImages, standalone binaries, and native Linux and Termux packages, and portable bundles/archives.
- Optional desktop integration for AppImages, binaries, and bundles.
- List and completely uninstall managed AppImages and binaries.
- Keep application configuration and installation state separate.

## 🔸 Installation

### Prebuilt binaries

Linux, macOS and Android examples:

```bash
# Linux example (amd64)
wget -qO- https://github.com/SmileLulz/pkgferry/releases/latest/download/pkgferry-linux-amd64 | sudo install -m755 - $HOME/.local/bin/pkgferry

# macOS example (amd64)
wget -qO- https://github.com/SmileLulz/pkgferry/releases/latest/download/pkgferry-darwin-amd64 | sudo install -m755 - $HOME/.local/bin/pkgferry

# Android example (Termux) (arm64)
wget -qO- https://github.com/SmileLulz/pkgferry/releases/latest/download/pkgferry-android-arm64 | install -m755 /dev/stdin "$HOME/.local/bin/pkgferry"
```

Windows example (powershell) (amd64):

```powershell
Invoke-WebRequest -Uri "https://github.com/SmileLulz/pkgferry/releases/latest/download/pkgferry-windows-amd64.exe" -OutFile "$env:TEMP\pkgferry.exe" -UseBasicParsing; Move-Item -Force "$env:TEMP\pkgferry.exe" "$env:LOCALAPPDATA\Programs\pkgferry.exe"
```

### Native packages

> Replace `X.X.X` with the latest version numbers.

Arch Linux (x86_64):
```bash
# Download
wget -P /tmp https://github.com/SmileLulz/pkgferry/releases/download/vX.X.X/pkgferry-X.X.X-1-x86_64.pkg.tar.zst
# Install
sudo pacman -U /tmp/pkgferry-X.X.X-1-x86_64.pkg.tar.zst
```

Debian (amd64):
```bash
# Download
wget -P /tmp https://github.com/SmileLulz/pkgferry/releases/download/vX.X.X/pkgferry_X.X.X-1_amd64.deb
# Install
sudo apt install /tmp/pkgferry_X.X.X-1_amd64.deb
```

Fedora (x86_64):
```bash
# Download
wget -P /tmp https://github.com/SmileLulz/pkgferry/releases/download/vX.X.X/pkgferry-X.X.X-1.x86_64.rpm
# Install
sudo dnf install /tmp/pkgferry-X.X.X-1.x86_64.rpm
```

Termux (arm64):
```bash
# Download
wget -P $TMPDIR https://github.com/SmileLulz/pkgferry/releases/download/vX.X.X/pkgferry-X.X.X-termux-aarch64.deb
# Install
pkg install $TMPDIR/pkgferry-X.X.X-termux-aarch64.deb
```

## 🔸 Commands

| Option            | Description                                                                                                                      |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `gen`, `generate` | Generate application installer scripts                                                                                           |
| `install`         | Install or update an application using a selected backend                                                                        |
| `list`            | List applications currently installed; by pkgferry                                                                               |
| `uninstall`       | Completely uninstall an application managed by pkgferry (excluding native packages, those are managed by system package manager) |
| `man`             | Generate Unix manual pages                                                                                                       |
| `completion`      | Generate shell completion scripts                                                                                                |
| `-h`, `--help`    | Show help message                                                                                                                |
| `-v`, `--version` | Show version information                                                                                                         |

## 🔸 How to use?

### Generate installer scripts (Unix examples)

Generate an AppImage installer script:

```bash
pkgferry generate appimage ./scripts/example.sh
```

Generate a standalone binary installer script:

```bash
pkgferry generate binary ./scripts/example.sh
```

Generate a native package installer script:

```bash
pkgferry generate native ./scripts/example.sh
```

Generate a protable bundle/archive installer script:

```bash
pkgferry generate bundle ./scripts/example.sh
```

The generated scripts are standalone Bash installers. Edit their configuration properties before running them.

### Install directly

You can also install applications without generating a script:

```bash
pkgferry install appimage --help
pkgferry install binary --help
pkgferry install bundle --help
pkgferry install native --help
```

Example:

```bash
pkgferry install binary \
    --id example \
    --name "Example Application" \
    --release-url "https://github.com/OWNER/REPOSITORY/releases/latest"
```

Native package format is detected automatically from the host distribution by default.

Portable bundles support:

- ZIP (`.zip`)
- TAR (`.tar`)
- GZIP-compressed TAR (`.tar.gz`, `.tgz`)
- BZIP2-compressed TAR (`.tar.bz2`, `.tbz`, `.tbz2`)
- XZ-compressed TAR (`.tar.xz`, `.txz`)
- Zstandard-compressed TAR (`.tar.zst`, `.tzst`)
- 7-Zip (`.7z`)

Archive extraction is implemented in Go and does not require external
extraction utilities.

Password-protected 7-Zip archives and multi-volume 7-Zip releases are
not currently supported.

### List installed applications

```bash
pkgferry list
```

The listing includes only applications managed by pkgferry:

```
AppImages:
    Example App
    Another App

Binaries:
    Example Tool
```

Empty categories are hidden. Native packages are not included because their installation and ownership are handled by the system package manager.

### Uninstall applications

Remove a managed AppImage:

```bash
pkgferry uninstall appimage example
```

Remove a managed binary:

```bash
pkgferry uninstall binary example
```

Native packages are different. pkgferry does not track or uninstall them. Instead, it displays the appropriate package-manager removal command:

```bash
pkgferry uninstall native firefox
```

For example, on Arch Linux, it will suggest:

```bash
sudo pacman -Rns firefox
```

Use the suggested command to remove the package through your distribution's package manager.

## 🔸 Configuration and storage

| Platform | Configuration                                        | Data                                      |
| -------- | ---------------------------------------------------- | ----------------------------------------- |
| Linux    | `~/.config/pkgferry/config.toml`                     | `~/.local/state/pkgferry/`                |
| macOS    | `~/Library/Application Support/pkgferry/config.toml` | `~/Library/Application Support/pkgferry/` |
| Windows  | `%APPDATA%\pkgferry\config.toml`                     | `%LOCALAPPDATA%\pkgferry\`                |
| Android  | `~/.config/pkgferry/config.toml`                     | `~/.local/state/pkgferry/`                |

## 🔸 Desktop integration support

| Backend        | Linux            | macOS                                 | Windows                               | Android/Termux                        |
| -------------- | ---------------- | ------------------------------------- | ------------------------------------- | ------------------------------------- |
| AppImage       | Yes              | No (AppImage itself is not supported) | No (AppImage itself is not supported) | No (AppImage itself is not supported) |
| Binary         | Yes              | Yes                                   | Yes                                   | Yes                                   |
| Native package | Package-provided | No (no native package support)        | No (no native package support)        | Package-provided                      |
| Bundle         | Yes              | Yes                                   | Yes                                   | Yes                                   |

## 🔸 Building from source

### Requirements

- Go 1.27.4 or newer
- Git (for build metadata)
- Bash for the development scripts

### Building

Clone the repository:

```bash
git clone https://github.com/SmileLulz/pkgferry.git
cd pkgferry
```

#### Linux:

```bash
# Build the static binary for your current system
./build.sh go

# Run pkgferry
./pkgferry --help

# Run the tests
./test.sh

# Build static binary for other systems
./build.sh windows # linux, windows, darwin, android, termux

# Build native Linux packages
./build.sh arch # arch, deb, rpm

# Build static binaries for all supported systems
./build.sh cross
```

### Windows

```cmd
build.bat go
pkgferry.exe --help
test.bat
```

#### Android and Termux:

```bash
# Build Android ARM64 binary
./build.sh android

# Build native Termux package
./build.sh termux

# Build all supported platforms
./build.sh cross
```

The minimum Android version is 7.0 (API 24).

### Development info

Useful development commands:

| Command              | Description                           |
| -------------------- | ------------------------------------- |
| `./build.sh go`      | Build for the current platform        |
| `./build.sh test`    | Run formatting checks, vet, and tests |
| `./build.sh cross`   | Cross-compile all configured targets  |
| `./build.sh linux`   | Build Linux targets                   |
| `./build.sh darwin`  | Build macOS targets                   |
| `./build.sh windows` | Build Windows targets                 |
| `./build.sh arch`    | Build an Arch Linux package           |
| `./build.sh deb`     | Build a Debian package                |
| `./build.sh rpm`     | Build an RPM package                  |
| `./build.sh android` | Build Android binaries                |
| `./build.sh termux`  | Build Termux packages                 |
| `./clean.sh`         | Remove generated build artifacts      |

The cross-compilation matrix includes:

| Platform | Architectures                |
| -------- | ---------------------------- |
| Linux    | amd64, arm64, armv7, riscv64 |
| macOS    | amd64, arm64                 |
| Windows  | amd64, arm64                 |
| Android  | arm64                        |

## 🔸 AI Disclosure

This project is NOT vibecoded, but includes AI assisted codes that are properly reviewed, modified, and tested by me.

## 🔸 License

[GNU General Public License v3.0 only.](LICENSE)
