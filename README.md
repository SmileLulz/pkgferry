<div align="center">
  <h1>pkgferry</h1>
  <h3>A lightweight git releases installer for Linux</h3>
  <p><b>pkgferry</b> generates small, application-specific installer scripts and manages AppImage installations and updates through a central Go-based CLI. It discovers releases directly from public HTML pages without relying on hosting-provider APIs.</p>
</div>

<br>

> [!IMPORTANT]
> I built this project for my personal usecase. And I'm not taking PRs for now. Please fork it if you want to change something for yourself. _(The project is under [GNU General Public License v3.0 only](LICENSE) license)._

<br>

## Features

- Generate reusable installer scripts for individual applications
- Install and update AppImages with a single command
- Discover releases directly from public HTML pages
- No dependency on GitHub, GitLab, or other hosting-provider APIs
- Select releases using regular expressions
- Filter AppImage assets using regular expressions
- Automatic architecture-aware asset selection
- Optional publisher SHA-256 checksum verification
- Optional GPG signature verification
- Automatic desktop entry creation
- Extract application icons and metadata when available
- Configurable installation directories
- Installation state and SHA-256 tracking
- Shell completion for Bash, Zsh, Fish, and PowerShell
- Manual page generation
- Static Linux binaries and native Linux packages
- No daemon or background service

## Requirements

- Linux
- Go 1.26 or newer for building
- Bash for generated installer scripts
- Internet access to public release pages and download assets

Optional tools:

- `unsquashfs` for extracting embedded AppImage metadata and icons
- `gpg` or `gpg2` for GPG signature verification

Neither optional tool is required for basic AppImage installation.

## Install

### Prebuilt binaries

Download the appropriate binary from the [releases page](https://github.com/SmileLulz/pkgferry/releases).

Currently supported targets:

- Linux amd64
- Linux arm64
- Linux arm (ARMv7)
- Linux riscv64

Install the binary:

```bash
chmod +x pkgferry-*-linux-amd64
install -Dm755 pkgferry-*-linux-amd64 ~/.local/bin/pkgferry
```

Make sure `~/.local/bin` is included in your PATH.

### Build from source

```bash
git clone https://github.com/SmileLulz/pkgferry
cd pkgferry
./build.sh go
```

Install the binary:

```bash
install -Dm755 pkgferry ~/.local/bin/pkgferry
```

### Arch Linux

Requirements:

- base-devel
- Go
- Git

Build and install:

```bash
git clone https://github.com/SmileLulz/pkgferry
cd pkgferry
./build.sh arch
sudo pacman -U dist/pkgferry-*.pkg.tar.zst
```

### Debian / Ubuntu

Build and install:

```bash
git clone https://github.com/SmileLulz/pkgferry
cd pkgferry
./build.sh deb
sudo apt install ./dist/pkgferry_*.deb
```

### Fedora / RHEL

Build and install:

```bash
git clone https://github.com/SmileLulz/pkgferry
cd pkgferry
./build.sh rpm
sudo dnf install ./dist/pkgferry-*.rpm
```

DEB and RPM packages are built with nfpm. Arch packages are built with makepkg.

These packages install pkgferry itself. AppImage is the currently implemented application installer backend.

## Commands

| Command | What it does |
| --- | --- |
| `pkgferry generate appimage <path>` | Generate an AppImage installer script |
| `pkgferry install appimage` | Install or update an AppImage |
| `pkgferry version` | Display version information |
| `pkgferry completion <shell>` | Generate shell completion scripts |
| `pkgferry man [directory]` | Generate Unix manual pages |
| `pkgferry --help` | Display command help |

The `generate` command also has the `gen` alias.

## Usage

### Generate an AppImage installer

```bash
pkgferry generate appimage ./scripts/gitfourchette.sh
```

Short form:

```bash
pkgferry --gen appimage ./scripts/gitfourchette.sh
```

The output script is executable and contains the configuration for one application.

The filename is automatically converted into an application ID:

```text
gitfourchette.sh  -> gitfourchette
ente-auth.sh      -> ente-auth
```

### Configure the generated script

Open the generated script and edit its application settings:

```bash
APP_ID="gitfourchette"
APP_NAME="GitFourchette"

RELEASE_URL="https://github.com/GitFourchette/GitFourchette/releases/latest"

APP_RELEASE_TAG_REGEX=""

APP_ASSET_REGEX='(?i)^GitFourchette-[0-9][0-9A-Za-z._+-]*-(x86_64|amd64)\.AppImage$'
```

The release URL points to the public release page. The asset regex is optional and can be used when a project publishes multiple AppImage files.

Other available settings cover:

- Installation directory
- Application-specific installation subdirectories
- Publisher checksums
- GPG signatures and public keys
- Expected publisher fingerprint
- External application icon

The generated script already handles downloading, validation, installation, and updates. You only need to configure the application.

### Install or update

Run the generated script:

```bash
./scripts/gitfourchette.sh
```

The same command handles both initial installation and subsequent updates.

pkgferry checks the selected release, downloads the appropriate asset, validates it, and installs it. When the installed version is already current, it avoids downloading the same file again.

### Selecting a release channel

Some projects publish multiple applications or release channels in the same repository.

You can use `APP_RELEASE_TAG_REGEX` to select the appropriate release:

```bash
RELEASE_URL="https://github.com/owner/repository/releases"

APP_RELEASE_TAG_REGEX='^auth-v[0-9]+\.[0-9]+\.[0-9]+$'
```

This selects the first matching release tag found in the release listing.

Leave the setting empty to use the hosting provider's default latest-release page.

### Filtering AppImage assets

For projects publishing multiple AppImage files, specify an asset regex:

```bash
APP_ASSET_REGEX='(?i)(x86_64|amd64).*\.AppImage$'
```

The backend filters the discovered assets and checks their ELF architecture against the current machine.

If multiple equally suitable assets remain, pkgferry reports the ambiguity instead of choosing one arbitrarily.

### Direct CLI usage

You can also install an application without generating a script:

```bash
pkgferry install appimage \
    --id gitfourchette \
    --name GitFourchette \
    --release-url "https://github.com/GitFourchette/GitFourchette/releases/latest" \
    --asset-regex '(?i)^GitFourchette-[0-9][0-9A-Za-z._+-]*-(x86_64|amd64)\.AppImage$'
```

Use `pkgferry install appimage --help` to see all available options.

## Configuration

Configuration is stored at:

```text
~/.config/pkgferry/config.toml
```

Default configuration:

```toml
[appimage]
install_dir = "~/Applications"
install_dir_subfolder = true
```

`install_dir` controls the base installation directory.

When `install_dir_subfolder` is enabled, each application gets its own directory:

```text
~/Applications/
└── GitFourchette/
    └── gitfourchette.AppImage
```

Set it to `false` to install applications directly into the configured directory.

A generated script can override these settings:

```bash
APP_INSTALL_DIR="$HOME/Games/Applications"
APP_INSTALL_DIR_SUBFOLDER="true"
```

Leave either setting empty to use the global configuration.

The configuration file is created automatically on the first invocation.

## Installation state

pkgferry stores application state separately from the installed AppImages:

```text
~/.local/state/pkgferry/
└── apps/
    ├── gitfourchette.json
    └── ente-auth.json
```

Each state file records information such as:

- Application ID and display name
- Installed version
- Release and asset URLs
- Installation path
- SHA-256 hash
- Checksum and signature information
- Desktop entry and icon paths
- Last update time

This information allows pkgferry to detect unchanged installations and manage subsequent updates.

## Release discovery

pkgferry retrieves public HTML pages and discovers release information and asset links directly from them.

There is no dependency on hosting-provider REST or GraphQL APIs.

Supported release page conventions include:

- GitHub
- GitLab
- Codeberg
- Gitea
- Forgejo
- Other public HTML pages containing discoverable AppImage links

Release pages may expose additional download links through same-origin HTML fragments, which pkgferry also checks.

Pages that require authentication or JavaScript execution to expose their assets may not work.

Release tag selection currently uses the release links present on the fetched listing page. It does not paginate through additional release-listing pages.

## Desktop integration

After installation, pkgferry creates a desktop entry under:

```text
~/.local/share/applications/
```

When possible, it extracts the application's desktop metadata and icon from the AppImage filesystem using `unsquashfs`.

Icons are installed under the user's local icon theme directory:

```text
~/.local/share/icons/hicolor/
```

You can also provide an external icon URL through `APP_ICON_URL`.

When embedded metadata or icons cannot be extracted, pkgferry falls back to a basic desktop launcher.

The AppImage is inspected without executing it during metadata extraction.

## Integrity and signature verification

pkgferry calculates and stores a SHA-256 hash for every installed AppImage.

It can also verify publisher-provided checksums and GPG signatures.

Available script settings:

```bash
APP_CHECKSUM_URL=""
APP_SIGNATURE_URL=""
APP_GPG_KEY_URL=""
APP_GPG_FINGERPRINT=""
APP_REQUIRE_SIGNATURE="false"
```

Leave the URLs empty to allow release-page discovery where supported.

For enforced GPG verification, configure a publisher public key and its expected fingerprint:

```bash
APP_GPG_KEY_URL="https://example.com/public-key.asc"
APP_GPG_FINGERPRINT="YOUR_PUBLISHER_FINGERPRINT"
APP_REQUIRE_SIGNATURE="true"
```

Signature enforcement requires a pinned fingerprint and a cryptographically valid publisher signature. It also requires `gpg` or `gpg2` to be installed.

A checksum downloaded from the same release page is useful for detecting download corruption or mismatches, but it does not independently establish publisher authenticity.

## Security considerations

- HTTPS is required for remote resources, with protection against HTTPS-to-HTTP downgrade redirects.
- Downloaded files are validated as AppImages.
- ELF architecture is checked against the host architecture.
- Downloads and extracted metadata are subject to size limits.
- Temporary files are used before replacing an existing installation.
- Existing installations are preserved when download or validation fails.
- GPG verification can enforce a pinned publisher fingerprint.
- Embedded AppImage metadata is inspected without running the application.

The locally stored SHA-256 hash is useful for installation tracking. It is not a substitute for a trusted publisher signature.

## Testing

Run the complete project test script:

```bash
./test.sh
```

Or run individual checks:

```bash
go test ./...
go test -race ./...
go vet ./...
```

The integration test script uses temporary HOME and XDG directories, so it does not modify your real pkgferry configuration or installation state.

Keep the temporary test environment for inspection:

```bash
KEEP=1 ./test.sh
```

## Building

The project includes a small build utility:

```bash
./build.sh go    # Build for the current Linux architecture
./build.sh test  # Run Go tests
./build.sh race  # Run tests with the race detector
./build.sh vet   # Run go vet
./build.sh cross # Build supported Linux architectures
./build.sh arch  # Build an Arch Linux package
./build.sh deb   # Build a Debian package
./build.sh rpm   # Build an RPM package
./build.sh man   # Generate manual pages
./build.sh clean # Remove build artifacts
```

Cross-build an ARM64 DEB or RPM package:

```bash
GOARCH=arm64 ./build.sh deb
GOARCH=arm64 ./build.sh rpm
```

Cross-compiled binaries are written to `dist/` along with a SHA-256 checksum file.

## Shell completions

Generate completion scripts for your shell:

```bash
pkgferry completion bash
pkgferry completion zsh
pkgferry completion fish
pkgferry completion powershell
```

## Future backends

AppImage is the currently implemented application installer backend.

The project is structured to allow additional independent backends in the future, including:

- Static binary installation
- Native Linux package installation

Each backend can handle its own release discovery, validation, and installation logic.

## AI Disclosure

This project is NOT vibecoded, but includes AI assisted codes. The AI assisted codes are properly reviewed, modified, and tested by me.

## License

pkgferry is licensed under the [GNU General Public License v3.0 only](LICENSE).
