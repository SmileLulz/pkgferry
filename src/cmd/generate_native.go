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

const nativeScriptTemplate = `#!/usr/bin/env bash
set -euo pipefail

PKGFERRY_BIN="${PKGFERRY_BIN:-pkgferry}"

# Native package manager owns the installed package.
# pkgferry does not track or uninstall native packages.

# ================================
# Application configuration
# ================================
APP_ID="{{.ID}}"
APP_NAME="Replace with application name"

RELEASE_URL="https://github.com/OWNER/REPOSITORY/releases/latest"

# Optional release tag selector.
APP_RELEASE_TAG_REGEX=""

# Optional native package asset selector.
# Empty means automatic filtering and architecture selection.
APP_ASSET_REGEX=""

# ================================
# Native package format
# ================================
# Empty inherits [native].package_format from global configuration.
# Supported values: auto, deb, rpm, arch
APP_PACKAGE_FORMAT=""

# ================================
# Integrity verification
# ================================
APP_CHECKSUM_URL=""
APP_SIGNATURE_URL=""
APP_GPG_KEY_URL=""
APP_GPG_FINGERPRINT=""

# Require a valid signature and pinned GPG fingerprint.
APP_REQUIRE_SIGNATURE="false"

# ================================
# Build command arguments
# ================================
args=(
    install native
    --id "$APP_ID"
    --name "$APP_NAME"
    --release-url "$RELEASE_URL"
)

if [[ -n "$APP_RELEASE_TAG_REGEX" ]]; then
    args+=(--release-tag-regex "$APP_RELEASE_TAG_REGEX")
fi

if [[ -n "$APP_ASSET_REGEX" ]]; then
    args+=(--asset-regex "$APP_ASSET_REGEX")
fi

if [[ -n "$APP_PACKAGE_FORMAT" ]]; then
    case "$APP_PACKAGE_FORMAT" in
        auto|deb|rpm|arch)
            args+=(--package-format "$APP_PACKAGE_FORMAT")
            ;;
        *)
            echo "Invalid APP_PACKAGE_FORMAT: $APP_PACKAGE_FORMAT" >&2
            exit 1
            ;;
    esac
fi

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

exec "$PKGFERRY_BIN" "${args[@]}"
`

func generateNativeScript(output io.Writer, path string, force bool) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve output path: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	parsed, err := template.New("native").Parse(nativeScriptTemplate)
	if err != nil {
		return fmt.Errorf("parse Native template: %w", err)
	}

	var rendered bytes.Buffer

	if err := parsed.Execute(&rendered, scriptData{ID: generateID(filepath.Base(absolute))}); err != nil {
		return fmt.Errorf("render Native template: %w", err)
	}

	if err := writeGeneratedScript(absolute, rendered.Bytes(), force); err != nil {
		return err
	}

	_, err = fmt.Fprintf(output, "Generated Native installer: %s\n", absolute)

	return err
}

func newNativeGenerateCommand() *cobra.Command {
	var force bool

	command := &cobra.Command{
		Use:   "native <output-path>",
		Short: "Generate a native package installer script",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			return generateNativeScript(cmd.OutOrStdout(), args[0], force)
		},
	}

	command.Flags().BoolVar(&force, "force", false, "Overwrite an existing generated script")

	return command
}
