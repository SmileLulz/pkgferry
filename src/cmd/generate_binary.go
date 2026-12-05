package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/template"

	"github.com/spf13/cobra"
)

const binaryScriptTemplate = `#!/usr/bin/env bash
set -euo pipefail

PKGFERRY_BIN="${PKGFERRY_BIN:-pkgferry}"

# ================================
# Application configuration
# ================================

APP_ID="{{.ID}}"
APP_NAME="Replace with application name"

# Optional application description.
# Used as the desktop entry's Comment property.
# Empty leaves the description unset.
APP_DESCRIPTION=""

# Optional installed executable filename.
# Empty uses APP_ID.
APP_BINARY_NAME=""

RELEASE_URL="https://github.com/OWNER/REPOSITORY/releases/latest"

# Optional release tag selector.
APP_RELEASE_TAG_REGEX=""

# Optional asset regular expression.
# Empty means automatic detection.
APP_ASSET_REGEX=""

# ================================
# Installation directory
# ================================

# Empty uses [binary].install_dir from global config.
APP_INSTALL_DIR=""

# Empty uses global configuration.
APP_INSTALL_DIR_SUBFOLDER=""

# ================================
# Integrity verification
# ================================

APP_CHECKSUM_URL=""
APP_SIGNATURE_URL=""
APP_GPG_KEY_URL=""
APP_GPG_FINGERPRINT=""

# Refuse unsigned or unverified binaries.
APP_REQUIRE_SIGNATURE="false"

# Refuse dynamically linked ELF executables.
APP_REQUIRE_STATIC="false"

# ================================
# Desktop integration
# ================================

# true  = force enable
# false = force disable
# empty = use [binary].desktop_integration from global config
APP_DESKTOP_INTEGRATION=""

# Optional application icon URL.
APP_ICON_URL=""

# ================================
# Installation
# ================================

args=(
    "$PKGFERRY_BIN"
    install
    binary
    --id "$APP_ID"
    --name "$APP_NAME"
    --release-url "$RELEASE_URL"
)

if [[ -n "$APP_DESCRIPTION" ]]; then
    args+=(--description "$APP_DESCRIPTION")
fi

if [[ -n "$APP_BINARY_NAME" ]]; then
    args+=(--binary-name "$APP_BINARY_NAME")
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

case "$APP_REQUIRE_STATIC" in
    true)
        args+=(--require-static)
        ;;
    false)
        ;;
    *)
        echo "Invalid APP_REQUIRE_STATIC: $APP_REQUIRE_STATIC" >&2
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

func generateBinaryScript(output io.Writer, path string, force bool) error {
	if path == "" {
		return fmt.Errorf("output path must not be empty")
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve output path: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	parsed, err := template.New("binary").Parse(binaryScriptTemplate)
	if err != nil {
		return fmt.Errorf("parse binary installer template: %w", err)
	}

	var rendered bytes.Buffer

	if err := parsed.Execute(&rendered, scriptData{ID: generateID(filepath.Base(absolute))}); err != nil {
		return fmt.Errorf("render binary installer template: %w", err)
	}

	if err := writeGeneratedScript(absolute, rendered.Bytes(), force); err != nil {
		return err
	}

	_, err = fmt.Fprintf(output, "Generated binary installer: %s\n", absolute)

	return err
}

func newBinaryGenerateCommand() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "binary <output-path>",
		Short: "Generate a standalone binary installer script",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return generateBinaryScript(cmd.OutOrStdout(), args[0], force)
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Overwrite an existing generated script")

	return cmd
}
