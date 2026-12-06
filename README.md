<div align="center">
  <h1>pkgferry</h1>
  <h3>A lightweight command-line tool for installing and updating Linux applications from public release pages.</h3>
  <p>It generates small, standalone Bash installer scripts for individual applications. These scripts can discover releases, select the correct asset, verify downloads, and install applications without requiring a hosting service or release API.</p>
</div>

<br>

> [!IMPORTANT]
> I built this project for my personal usecase. And I'm not taking PRs for now. Please fork it if you want to change something for yourself. _(The project is under [GNU General Public License v3.0 only](LICENSE) license)._

<br>

## Features

- Generate standalone Bash installer scripts
- Discover releases from public HTML release pages
- Select assets based on architecture and configurable matching rules
- Verify SHA-256 checksums
- Support detached GPG signatures and publisher fingerprint verification
- Install and update AppImages and standalone binaries
- Optional desktop integration for AppImages
- Install and update native Linux packages
- List and completely uninstall managed AppImages and binaries
- Keep application configuration and installation state separate

## Supported Backends

| Backend  | Description                                                                   |
| -------- | ----------------------------------------------------------------------------- |
| AppImage | Install, update, and remove AppImages. Supports optional desktop integration. |
| Binary   | Install, update, and remove standalone Linux ELF executables.                 |
| Native   | Install and update distribution packages through the system package manager.  |

## Installation

Clone the repository and build:

```bash
git clone https://github.com/SmileLulz/pkgferry.git
cd pkgferry

go build -o pkgferry .
```

Move the resulting executable somewhere in your `PATH`, for example:

```bash
install -Dm755 pkgferry ~/.local/bin/pkgferry
```

## Usage

### Generate installer scripts

Generate a script for an AppImage:

```bash
pkgferry generate appimage ./scripts/example.sh
```

Generate a script for a standalone binary:

```bash
pkgferry generate binary ./scripts/example.sh
```

Generate a script for a native package:

```bash
pkgferry generate native ./scripts/example.sh
```

The generated scripts are standalone Bash installers. Edit their configuration properties before running them.

### Install directly

You can also install applications without generating a script:

```bash
pkgferry install appimage --help
pkgferry install binary --help
pkgferry install native --help
```

Example:

```bash
pkgferry install appimage \
    --id example \
    --name "Example Application" \
    --release-url "https://github.com/OWNER/REPOSITORY/releases/latest"
```

Native installation example:

```bash
pkgferry install native \
    --id example \
    --name "Example Application" \
    --release-url "https://github.com/OWNER/REPOSITORY/releases/latest"
```

Native package format is detected automatically from the host distribution by default.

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

## Configuration

Configuration is stored at:

```
~/.config/pkgferry/config.toml
```

Default configuration:

```toml
[appimage]
install_dir = "~/Applications"
install_dir_subfolder = true
desktop_integration = false

[binary]
install_dir = "~/.local/bin"
install_dir_subfolder = false
desktop_integration = false

[native]
package_format = "auto"
```

### Configuration properties

| Property                         | Description                                            | Default          |
| -------------------------------- | ------------------------------------------------------ | ---------------- |
| `appimage.install_dir`           | AppImage installation directory                        | `~/Applications` |
| `appimage.install_dir_subfolder` | Create a separate directory for each application       | `true`           |
| `appimage.desktop_integration`   | Enable desktop launcher and icon integration           | `false`          |
| `binary.install_dir`             | Binary installation directory                          | `~/.local/bin`   |
| `binary.install_dir_subfolder`   | Create a separate directory for each application       | `false`          |
| `binary.desktop_integration`     | Desktop integration setting                            | `false`          |
| `native.package_format`          | Native package format: `auto`, `deb`, `rpm`, or `arch` | `auto`           |

## Generated script configuration

Generated scripts contain application-specific properties that can be edited independently.

Common properties include:

| Property                | Description                                     |
| ----------------------- | ----------------------------------------------- |
| `APP_ID`                | Unique application identifier                   |
| `APP_NAME`              | Application display name                        |
| `APP_DESCRIPTION`       | Application description                         |
| `RELEASE_URL`           | Public release page URL                         |
| `APP_ASSET_REGEX`       | Regular expression for selecting release assets |
| `APP_VERSION_REGEX`     | Optional version matching rule                  |
| `APP_CHECKSUM_URL`      | Publisher checksum file URL                     |
| `APP_SIGNATURE_URL`     | Detached signature URL                          |
| `APP_GPG_KEY_URL`       | Publisher public key URL                        |
| `APP_GPG_FINGERPRINT`   | Expected publisher fingerprint                  |
| `APP_REQUIRE_SIGNATURE` | Require successful signature verification       |

### AppImage-specific properties

| Property                    | Description                        | Default         |
| --------------------------- | ---------------------------------- | --------------- |
| `APP_INSTALL_DIR`           | Installation directory override    | Empty           |
| `APP_INSTALL_DIR_SUBFOLDER` | Create an application subdirectory | Inherits config |
| `APP_DESKTOP_INTEGRATION`   | Enable desktop launcher creation   | Inherits config |
| `APP_DESKTOP_NAME`          | Desktop launcher name              | Empty           |
| `APP_DESKTOP_COMMENT`       | Desktop entry description          | Empty           |
| `APP_ICON_URL`              | Application icon URL               | Empty           |

### Binary-specific properties

| Property                    | Description                            |
| --------------------------- | -------------------------------------- |
| `APP_INSTALL_DIR`           | Installation directory override        |
| `APP_INSTALL_DIR_SUBFOLDER` | Create an application subdirectory     |
| `APP_BINARY_NAME`           | Installed executable name              |
| `APP_REQUIRE_STATIC`        | Require a statically linked executable |

### Native-specific properties

| Property             | Description                                 |
| -------------------- | ------------------------------------------- |
| `APP_PACKAGE_FORMAT` | Override automatic package format detection |

Native packages are installed through the detected system package manager. They are not registered in pkgferry's application state, and their desktop entries and icons are provided by the packages themselves.

## Installation locations and state

pkgferry keeps its configuration, application data, and state in XDG directories.

| Purpose           | Location                   |
| ----------------- | -------------------------- |
| Configuration     | `~/.config/pkgferry/`      |
| Application data  | `~/.local/share/pkgferry/` |
| Application state | `~/.local/state/pkgferry/` |

Managed AppImage and Binary installations have individual state records. These records allow pkgferry to identify installed applications, check their versions, and remove their managed files.

Native packages do not use pkgferry state records.

## Native package support

Native packages are installed through the distribution's package manager.

| Distribution family        | Format | Package manager |
| -------------------------- | ------ | --------------- |
| Debian/Ubuntu              | DEB    | APT             |
| Fedora/RHEL                | RPM    | DNF             |
| openSUSE                   | RPM    | Zypper          |
| Arch Linux/CachyOS/Manjaro | Arch   | Pacman          |

Native installation requires administrative privileges.

The system package manager handles dependency resolution, package registration, installation scripts, and package-owned files.

pkgferry does not maintain a separate Native package registry, list Native packages, or uninstall them. Use your distribution's package manager for removal.

## Security

pkgferry supports checksum and detached GPG signature verification.

A SHA-256 checksum helps detect accidental corruption or changes, but a checksum downloaded from the same release page is not independent proof of publisher authenticity.

For stronger verification, use a trusted publisher key and pin its expected GPG fingerprint.

Native packages can execute maintainer scripts with administrative privileges. Only install packages from publishers and release sources you trust.

## Requirements

- Linux
- Go for building from source
- Bash for generated installer scripts
- `curl` or the supported download mechanism used by the installer
- Appropriate system package manager for Native installations
- Administrative privileges for Native package installation

## Development

Run the test suite:

```bash
go test ./...
```

Run static analysis:

```bash
go vet ./...
```

Format the source:

```bash
gofmt -w src/
```

Run a full smoke test:

```bash
./test.sh
```

## AI Disclosure

This project is NOT vibecoded, but includes AI assisted codes. The AI assisted codes are properly reviewed, modified, and tested by me.

## License

[GNU General Public License v3.0 only](LICENSE)
