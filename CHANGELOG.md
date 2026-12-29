# Changelog

## [1.0.0] - 2026-12-30

### Added

- Added `TAR.BZ2`, `TAR.XZ`, `TAR.ZST` and `7-Zip` support in bundle installer.

### Removed

- Removed cross build step from `.github/workflows/ci.yml`.
- Cleaned up codes, removed unused codes, removed unused template codes.

## [0.9.9] - 2026-12-30

### Added

- Added `bundle` script generation (forgot in previous release).

### Fixed

- Fixed dpkg metadata parsing bug.

## [0.9.7] - 2026-12-29

### Fixed

- Few macOS and Windows related fixes.

## [0.9.6] - 2026-12-29

### Changed

- Changed Windows state folder to inside `state` folder.

### Removed

- Removed legacy AppImage install directory config compatibility.

## [0.9.4] - 2026-12-29

### Added

- Proper desktop integration support.

## [0.9.3] - 2026-12-29

### Added

- Portable bundle/archive installation support.

## [0.9.2] - 2026-12-29

### Added

- Native Termux package support.

## [0.9.0] - 2026-12-29

### Added

- Windows and Android/Termux support.

### Changes

- Config and data directories path.

## [0.8.8] - 2026-12-29

### Changes

- Remove the created subfolder on uninstallation.
