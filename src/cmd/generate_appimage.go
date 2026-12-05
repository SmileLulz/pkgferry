package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/spf13/cobra"
)

const appImageScriptTemplate = `#!/usr/bin/env bash
set -euo pipefail

# ================================
# Application configuration
# ================================

PKGFERRY_BIN="${PKGFERRY_BIN:-pkgferry}"

APP_ID="{{.ID}}"
APP_NAME="Replace with application name"

# Optional application description.
# Used as the desktop entry's Comment property.
# Empty preserves the AppImage's embedded comment, if available.
APP_DESCRIPTION=""

# Public HTML release page.
RELEASE_URL="https://github.com/OWNER/REPOSITORY/releases/latest"

# Optional release tag selector.
# Useful for repositories publishing multiple applications or release channels.
# Empty means use the provider's default latest release.
APP_RELEASE_TAG_REGEX=""

# Optional AppImage asset regular expression.
# Empty means automatic detection.
APP_ASSET_REGEX=""

# ================================
# Installation directory
# ================================

# Empty means use [appimage].install_dir from global config.
APP_INSTALL_DIR=""

# Empty uses global configuration.
# true creates an application-specific subfolder.
# false disables the subfolder.
APP_INSTALL_DIR_SUBFOLDER=""

# ================================
# Integrity verification
# ================================

# Explicit publisher checksum URL.
# Empty means automatic release-page discovery.
APP_CHECKSUM_URL=""

# Detached GPG signature URL.
# Empty means automatic release-page discovery and embedded detection.
APP_SIGNATURE_URL=""

# Publisher public key URL.
APP_GPG_KEY_URL=""

# Pin the publisher's primary OpenPGP fingerprint.
APP_GPG_FINGERPRINT=""

# Refuse unsigned or unverified AppImages.
APP_REQUIRE_SIGNATURE="false"

# ================================
# Desktop integration
# ================================

# true  = force enable
# false = force disable
# empty = use [appimage].desktop_integration from global config
APP_DESKTOP_INTEGRATION=""

# Optional external icon URL.
# Empty extracts an icon from the AppImage when possible.
APP_ICON_URL=""

# ================================
# Installation
# ================================

args=(
    "$PKGFERRY_BIN"
    install
    appimage
    --id "$APP_ID"
    --name "$APP_NAME"
    --release-url "$RELEASE_URL"
)

if [[ -n "$APP_DESCRIPTION" ]]; then
    args+=(--description "$APP_DESCRIPTION")
fi

if [[ -n "$APP_RELEASE_TAG_REGEX" ]]; then
    args+=(--release-tag-regex "$APP_RELEASE_TAG_REGEX")
fi

if [[ -n "$APP_ASSET_REGEX" ]]; then
    args+=(--asset-regex "$APP_ASSET_REGEX")
fi

if [[ -n "$APP_INSTALL_DIR" ]]; then
    args+=(--install-dir "$APP_INSTALL_DIR")
fi

case "$APP_INSTALL_DIR_SUBFOLDER" in
    true)
        args+=(--install-dir-subfolder)
        ;;
    false)
        args+=(--no-install-dir-subfolder)
        ;;
    "")
        ;;
    *)
        echo "Invalid APP_INSTALL_DIR_SUBFOLDER: $APP_INSTALL_DIR_SUBFOLDER" >&2
        exit 1
        ;;
esac

if [[ -n "$APP_CHECKSUM_URL" ]]; then
    args+=(--checksum-url "$APP_CHECKSUM_URL")
fi

if [[ -n "$APP_SIGNATURE_URL" ]]; then
    args+=(--signature-url "$APP_SIGNATURE_URL")
fi

if [[ -n "$APP_GPG_KEY_URL" ]]; then
    args+=(--gpg-key-url "$APP_GPG_KEY_URL")
fi

if [[ -n "$APP_GPG_FINGERPRINT" ]]; then
    args+=(--gpg-fingerprint "$APP_GPG_FINGERPRINT")
fi

case "$APP_REQUIRE_SIGNATURE" in
    true)
        args+=(--require-signature)
        ;;
    false)
        ;;
    *)
        echo "Invalid APP_REQUIRE_SIGNATURE: $APP_REQUIRE_SIGNATURE" >&2
        exit 1
        ;;
esac

case "$APP_DESKTOP_INTEGRATION" in
	true)
		args+=(--desktop-integration)
		;;
	false)
		args+=(--no-desktop-integration)
		;;
	"")
		;;
	*)
		echo "Invalid APP_DESKTOP_INTEGRATION: $APP_DESKTOP_INTEGRATION" >&2
		exit 1
		;;
esac

if [[ -n "$APP_ICON_URL" ]]; then
    args+=(--icon-url "$APP_ICON_URL")
fi

exec "${args[@]}" "$@"
`

func newAppImageGenerateCommand() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "appimage <output-path>",
		Short: "Generate an AppImage installer script",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return generateAppImageScript(cmd.OutOrStdout(), args[0], force)
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Overwrite an existing generated script")

	return cmd
}

func generateAppImageScript(output io.Writer, path string, force bool) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("output path must not be empty")
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve output path: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	parsed, err := template.New("appimage").Parse(appImageScriptTemplate)
	if err != nil {
		return fmt.Errorf("parse installer template: %w", err)
	}

	var rendered bytes.Buffer

	if err := parsed.Execute(&rendered, scriptData{ID: generateID(filepath.Base(absolute))}); err != nil {
		return fmt.Errorf("render installer template: %w", err)
	}

	if err := writeGeneratedScript(absolute, rendered.Bytes(), force); err != nil {
		return err
	}

	_, err = fmt.Fprintf(output, "Generated AppImage installer: %s\n", absolute)

	return err
}
