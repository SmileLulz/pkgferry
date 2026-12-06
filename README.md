<div align="center">
  <h1>pkgferry</h1>
  <h3>A lightweight application installer for Linux</h3>
  <p><b>pkgferry</b> generates lightweight, standalone Bash installer scripts for individual applications and manages their installation, updates, and removal. It discovers software releases directly from public HTML release pages instead of relying on GitHub, GitLab, or other hosting-provider APIs.</p>
</div>

<br>

> [!IMPORTANT]
> I built this project for my personal usecase. And I'm not taking PRs for now. Please fork it if you want to change something for yourself. _(The project is under [GNU General Public License v3.0 only](LICENSE) license)._

<br>

## Features

- Generate application-specific Bash installer scripts.
- Install and update AppImages and standalone Linux binaries.
- Discover releases and downloadable assets from public HTML pages.
- Select release tags and assets using regular expressions.
- Automatic architecture-aware asset selection.
- Optional SHA-256 checksum verification.
- Optional detached GPG signature verification.
- Support for pinned OpenPGP fingerprints.
- Optional desktop entries and application icons.
- AppImage desktop metadata and icon extraction.
- Configurable installation directories.
- Track installed applications and installation state.
- List applications managed by pkgferry.
- Completely uninstall managed applications.
- XDG-compliant configuration and state directories.
- No daemon or background service.

## Supported Backends

| Backend  | Description                                                                  | Status    |
| -------- | ---------------------------------------------------------------------------- | --------- |
| AppImage | Install, update, and remove AppImages. Supports optional desktop integration | Available |
| Binary   | Install, update, and remove standalone Linux ELF executables                 | Available |
| Native   | Native Linux package management                                              | Planned   |

## Requirements

- Linux
- Go 1.26 or newer for building
- Bash for generated installer scripts
- Internet access to public release pages and download assets

Optional dependencies:

| Dependency      | Purpose                                              |
| --------------- | ---------------------------------------------------- |
| `unsquashfs`    | Extract embedded AppImage desktop metadata and icons |
| `gpg` or `gpg2` | Verify OpenPGP signatures                            |

These optional tools are not required for basic installation.

## Installation

### Build from source

```bash
git clone https://github.com/SmileLulz/pkgferry.git
cd pkgferry

./build.sh go
```

Install the executable:

```bash
install -Dm755 pkgferry ~/.local/bin/pkgferry
```

Make sure `~/.local/bin` is included in your `PATH`.

### Prebuilt binaries

Download the appropriate Linux binary from the [releases page](https://github.com/SmileLulz/pkgferry/releases).

Available build targets include:

- Linux amd64
- Linux arm64
- Linux arm (ARMv7)
- Linux riscv64

## Getting Started

pkgferry supports two installation workflows.

1. Generate a dedicated installer script for an application.
2. Install an application directly through the CLI.

Generated scripts are recommended when managing multiple applications because each script keeps its own application configuration.

### Generate an installer

Generate an AppImage installer:

```bash
pkgferry generate appimage ./scripts/my-app.sh
```

Generate a standalone binary installer:

```bash
pkgferry generate binary ./scripts/my-tool.sh
```

The `generate` command also has the `gen` alias:

```bash
pkgferry gen appimage ./scripts/my-app.sh
```

The output filename is converted into an application ID automatically.

For example:

```
my-app.sh        -> my-app
ente-auth.sh     -> ente-auth
gitfourchette.sh -> gitfourchette
```

Generated scripts are executable and contain editable application settings.

### Configure the generated script

Open the generated script and configure the application name, release page, and other required properties.

Example:

```bash
APP_ID="gitfourchette"
APP_NAME="GitFourchette"
APP_DESCRIPTION="A Git repository manager"

RELEASE_URL="https://github.com/GitFourchette/GitFourchette/releases/latest"

APP_ASSET_REGEX='(?i)^GitFourchette-[0-9][0-9A-Za-z._+-]*-(x86_64|amd64)\.AppImage$'
```

Save the script and execute it:

```bash
./scripts/my-app.sh
```

The same script can be executed again to check for and install updates.

## Generated Script Configuration

Generated scripts contain settings for controlling application discovery, installation, integrity verification, and desktop integration.

Empty values generally mean that the corresponding setting should use automatic detection or global configuration.

### Common properties

These properties are available in both AppImage and Binary scripts.

| Property                    | Description                                              | Default                 |
| --------------------------- | -------------------------------------------------------- | ----------------------- |
| `PKGFERRY_BIN`              | pkgferry executable to invoke                            | `pkgferry`              |
| `APP_ID`                    | Unique application identifier                            | Generated from filename |
| `APP_NAME`                  | Application display name                                 | Placeholder             |
| `APP_DESCRIPTION`           | Optional application description for the desktop entry   | Empty                   |
| `RELEASE_URL`               | Public HTML release page URL                             | Example URL             |
| `APP_RELEASE_TAG_REGEX`     | Regular expression used to select release tags           | Empty                   |
| `APP_ASSET_REGEX`           | Regular expression used to filter downloadable assets    | Empty                   |
| `APP_INSTALL_DIR`           | Override the configured installation directory           | Empty                   |
| `APP_INSTALL_DIR_SUBFOLDER` | Control application-specific installation subdirectories | Empty                   |
| `APP_CHECKSUM_URL`          | Explicit publisher checksum file URL                     | Empty                   |
| `APP_SIGNATURE_URL`         | Explicit detached GPG signature URL                      | Empty                   |
| `APP_GPG_KEY_URL`           | Publisher OpenPGP public key URL                         | Empty                   |
| `APP_GPG_FINGERPRINT`       | Expected publisher OpenPGP fingerprint                   | Empty                   |
| `APP_REQUIRE_SIGNATURE`     | Reject missing or unverified signatures when enabled     | `false`                 |
| `APP_DESKTOP_INTEGRATION`   | Enable or disable desktop integration                    | Empty                   |
| `APP_ICON_URL`              | External application icon URL                            | Empty                   |

### AppImage-specific properties

| Property                | Description                                          | Default |
| ----------------------- | ---------------------------------------------------- | ------- |
| `APP_DESCRIPTION`       | Overrides the embedded desktop comment when provided | Empty   |
| `APP_REQUIRE_SIGNATURE` | Require a cryptographically verified signature       | `false` |
| `APP_ICON_URL`          | Override the embedded application icon               | Empty   |

When no external icon URL is provided, pkgferry attempts to extract an icon from the AppImage when desktop integration is enabled.

When `APP_DESCRIPTION` is empty, an embedded AppImage comment is preserved when available.

### Binary-specific properties

| Property             | Description                               | Default              |
| -------------------- | ----------------------------------------- | -------------------- |
| `APP_BINARY_NAME`    | Installed executable filename             | Empty, uses `APP_ID` |
| `APP_REQUIRE_STATIC` | Reject dynamically linked ELF executables | `false`              |

Binary installation validates the downloaded executable's ELF architecture against the host architecture.

When `APP_REQUIRE_STATIC` is enabled, dynamically linked executables are rejected.

### Boolean and inheritance behavior

Some generated script properties support three values:

| Value   | Meaning                                                    |
| ------- | ---------------------------------------------------------- |
| `true`  | Explicitly enable the feature                              |
| `false` | Explicitly disable the feature                             |
| Empty   | Inherit the global configuration or use automatic behavior |

This behavior applies to:

- `APP_INSTALL_DIR_SUBFOLDER`
- `APP_DESKTOP_INTEGRATION`

For example:

```bash
APP_INSTALL_DIR_SUBFOLDER="true"
APP_DESKTOP_INTEGRATION="false"
```

This creates an application-specific installation directory while explicitly disabling desktop integration.

## Release Discovery and Asset Selection

pkgferry reads public HTML release pages and discovers release tags and downloadable assets.

It does not depend on hosting-provider APIs.

### Release selection

`APP_RELEASE_TAG_REGEX` can filter release tags when a repository publishes multiple applications or release channels.

Example:

```bash
RELEASE_URL="https://github.com/ente-io/ente/releases"

APP_RELEASE_TAG_REGEX='^auth-v[0-9]+\.[0-9]+\.[0-9]+$'
```

Leave it empty to use the provider's default latest-release page.

### Asset selection

`APP_ASSET_REGEX` filters downloadable assets.

Example:

```bash
APP_ASSET_REGEX='(?i)(x86_64|amd64).*\.AppImage$'
```

This is useful when a project publishes several architectures or multiple application packages in the same release.

Architecture-aware selection is performed automatically after filtering. Ambiguous selections are rejected instead of choosing an arbitrary asset.

## Integrity Verification

pkgferry supports optional SHA-256 checksum and OpenPGP signature verification.

### SHA-256 checksums

`APP_CHECKSUM_URL` specifies a publisher-provided checksum file.

```bash
APP_CHECKSUM_URL="https://example.com/SHA256SUMS"
```

When empty, pkgferry attempts to discover a checksum asset from the release page.

### GPG signatures

The following properties configure detached signature verification:

```bash
APP_SIGNATURE_URL="https://example.com/application.tar.gz.asc"
APP_GPG_KEY_URL="https://example.com/public-key.asc"
APP_GPG_FINGERPRINT="EXPECTED_PUBLISHER_FINGERPRINT"
APP_REQUIRE_SIGNATURE="true"
```

When signature verification is required, installation is rejected if a valid, trusted signature cannot be established.

A pinned publisher fingerprint is important for authenticating the signing key.

**Security note:** A checksum downloaded from the same release page as the application provides integrity checking, but does not independently authenticate the publisher. Signature verification with a trusted, pinned fingerprint provides a stronger authenticity check.

## Desktop Integration

Desktop integration is optional and disabled by default for both backends.

When enabled, pkgferry can create:

- Application menu entries (`.desktop` files)
- Application icons
- Application names and descriptions
- Appropriate launcher execution paths

AppImage integration can extract existing desktop metadata and icons from the AppImage.

Binary integration creates a basic launcher for the installed executable. An external icon can be supplied through `APP_ICON_URL`.

### Enable desktop integration

In a generated script:

```bash
APP_DESKTOP_INTEGRATION="true"
```

Or enable it globally through the configuration file.

To explicitly disable it:

```bash
APP_DESKTOP_INTEGRATION="false"
```

The description property is used as the desktop entry's `Comment` field. It is empty by default.

Desktop entries and icons are installed in the user's XDG data directories. No system-wide desktop integration is performed.

## Direct CLI Installation

Applications can also be installed without generating scripts.

### AppImage

```bash
pkgferry install appimage \
    --id my-app \
    --name "My Application" \
    --description "An example application" \
    --release-url "https://github.com/owner/repository/releases/latest"
```

### Binary

```bash
pkgferry install binary \
    --id my-tool \
    --name "My Tool" \
    --release-url "https://github.com/owner/repository/releases/latest"
```

Both installation commands support options for release selection, asset filtering, installation directories, checksums, signatures, and desktop integration.

Binary also supports `--binary-name` and `--require-static`.

Use the command help for the complete option list:

```bash
pkgferry install appimage --help
pkgferry install binary --help
```

## Global Configuration

Configuration is stored at:

```text
~/.config/pkgferry/config.toml
```

The configuration file is created automatically when pkgferry is first executed.

### Default configuration

```toml
[appimage]
install_dir = "~/Applications"
install_dir_subfolder = true
desktop_integration = false

[binary]
install_dir = "~/.local/bin"
install_dir_subfolder = false
desktop_integration = false
```

### Configuration properties

| Section    | Property                | Description                                | Default          |
| ---------- | ----------------------- | ------------------------------------------ | ---------------- |
| `appimage` | `install_dir`           | Base installation directory for AppImages  | `~/Applications` |
| `appimage` | `install_dir_subfolder` | Create a subdirectory for each application | `true`           |
| `appimage` | `desktop_integration`   | Enable desktop integration by default      | `false`          |
| `binary`   | `install_dir`           | Base installation directory for binaries   | `~/.local/bin`   |
| `binary`   | `install_dir_subfolder` | Create a subdirectory for each application | `false`          |
| `binary`   | `desktop_integration`   | Enable desktop integration by default      | `false`          |

### Installation directory behavior

When AppImage subfolders are enabled:

```text
~/Applications/
    MyApplication/
        MyApplication.AppImage
    AnotherApplication/
        AnotherApplication.AppImage
```

When Binary subfolders are disabled:

```text
~/.local/bin/
    my-tool
    another-tool
```

Generated scripts can override the global installation directory and subfolder behavior for individual applications.

Global settings are independent between the two backends.

## Application Management

pkgferry tracks applications installed through its own backends.

### List installed applications

```bash
pkgferry list
```

Example output:

```text
AppImages:
    Ente Auth (ente-auth) - auth-v4.4.27
    SmileMPlayer (smilemplayer) - v1.2.0

Binaries:
    GitFourchette (gitfourchette) - v0.3.2
```

Categories are displayed only when they contain at least one installed application.

Applications installed outside pkgferry are not included.

Native Packages will be added when the Native backend is implemented.

### Uninstall applications

Remove an AppImage:

```bash
pkgferry uninstall appimage ente-auth
```

Remove a standalone binary:

```bash
pkgferry uninstall binary gitfourchette
```

The `remove` command is an alias:

```bash
pkgferry remove appimage ente-auth
```

Uninstallation removes the managed application executable or AppImage, its managed desktop entry and icon, and its pkgferry installation-state record.

It does not recursively remove the surrounding installation directory.

## Data and State Locations

pkgferry follows the XDG Base Directory specification.

| Data                  | Default location                     |
| --------------------- | ------------------------------------ |
| Configuration         | `~/.config/pkgferry/`                |
| AppImage installation | `~/Applications/`                    |
| Binary installation   | `~/.local/bin/`                      |
| AppImage state        | `~/.local/state/pkgferry/appimages/` |
| Binary state          | `~/.local/state/pkgferry/binaries/`  |
| Desktop entries       | `~/.local/share/applications/`       |
| Application icons     | `~/.local/share/icons/`              |

Installation state is stored separately from application files.

Each application has its own JSON state record containing information such as:

- Application ID and display name
- Installed version
- Installation path
- Release and asset information
- SHA-256 hash
- Signature verification information
- Desktop entry and icon paths
- Last update time

This state is used for application listing, updates, and complete removal.

## Additional Commands

| Command                             | Description                       |
| ----------------------------------- | --------------------------------- |
| `pkgferry list`                     | List managed applications         |
| `pkgferry uninstall <backend> <id>` | Remove an installed application   |
| `pkgferry remove <backend> <id>`    | Alias for uninstall               |
| `pkgferry version`                  | Display version information       |
| `pkgferry completion <shell>`       | Generate shell completion scripts |
| `pkgferry man [directory]`          | Generate manual pages             |
| `pkgferry --help`                   | Display command help              |

Supported completion shells include Bash, Zsh, Fish, and PowerShell.

## AI Disclosure

This project is NOT vibecoded, but includes AI assisted codes. The AI assisted codes are properly reviewed, modified, and tested by me.

## License

[GNU General Public License v3.0 only](LICENSE)
