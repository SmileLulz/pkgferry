package cli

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

const bundleScriptTemplate = `#!/usr/bin/env bash
set -euo pipefail

PKGFERRY_BIN="${PKGFERRY_BIN:-pkgferry}"

# ================================
# Application configuration
# ================================

APP_ID="{{.ID}}"
APP_NAME="Replace with application name"

# Optional application description.
APP_DESCRIPTION=""

# Public HTML release page.
RELEASE_URL="https://github.com/OWNER/REPOSITORY/releases/latest"

# Optional release tag selector.
APP_RELEASE_TAG_REGEX=""

# Optional archive asset regular expression.
# Empty means automatic platform and architecture selection.
APP_ASSET_REGEX=""

# ================================
# Bundle configuration
# ================================

# Application executable relative to the archive root.
# This must be configured before running the installer.
APP_ENTRYPOINT="bin/myapp"

# Optional installation directory override.
# Empty uses [bundle].install_dir from global configuration.
APP_INSTALL_DIR=""

# ================================
# Integrity verification
# ================================

# Optional publisher SHA-256 checksum URL.
APP_CHECKSUM_URL=""

# Optional detached OpenPGP signature URL.
APP_SIGNATURE_URL=""

# Optional publisher public key URL.
APP_GPG_KEY_URL=""

# Optional pinned publisher fingerprint.
APP_GPG_FINGERPRINT=""

# Require a valid signature and pinned publisher fingerprint.
APP_REQUIRE_SIGNATURE="false"

# ================================
# Desktop integration
# ================================

# true  = force enable
# false = force disable
# empty = use [bundle].desktop_integration from global config
APP_DESKTOP_INTEGRATION=""

# Optional application icon URL.
# Supported formats depend on the host platform.
APP_ICON_URL=""

# Desktop application description.
APP_CATEGORIES="Utility;"

# Launch the application through a terminal.
APP_TERMINAL="false"

# ================================
# Validate configuration
# ================================

if [[ -z "$APP_NAME" || "$APP_NAME" == "Replace with application name" ]]; then
    echo "Error: configure APP_NAME before running this installer." >&2
    exit 1
fi

if [[ -z "$RELEASE_URL" ]]; then
    echo "Error: RELEASE_URL must not be empty." >&2
    exit 1
fi

if [[ -z "$APP_ENTRYPOINT" ]]; then
    echo "Error: APP_ENTRYPOINT must not be empty." >&2
    exit 1
fi

# ================================
# Build command arguments
# ================================

args=(
    "$PKGFERRY_BIN"
    install
    bundle
    --id "$APP_ID"
    --name "$APP_NAME"
    --release-url "$RELEASE_URL"
    --entrypoint "$APP_ENTRYPOINT"
    --categories "$APP_CATEGORIES"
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

case "$APP_TERMINAL" in
    true)
        args+=(--terminal)
        ;;
    false)
        ;;
    *)
        echo "Invalid APP_TERMINAL: $APP_TERMINAL" >&2
        exit 1
        ;;
esac

if [[ -n "$APP_ICON_URL" ]]; then
    args+=(--icon-url "$APP_ICON_URL")
fi

exec "${args[@]}" "$@"
`

func generateBundleScript(
	output io.Writer,
	path string,
	force bool,
) error {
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

	parsed, err := template.New("bundle").Parse(bundleScriptTemplate)
	if err != nil {
		return fmt.Errorf("parse bundle installer template: %w", err)
	}

	var rendered bytes.Buffer

	if err := parsed.Execute(
		&rendered,
		scriptData{
			ID: generateID(filepath.Base(absolute)),
		},
	); err != nil {
		return fmt.Errorf("render bundle installer template: %w", err)
	}

	if err := writeGeneratedScript(
		absolute,
		rendered.Bytes(),
		force,
	); err != nil {
		return err
	}

	_, err = fmt.Fprintf(
		output,
		"Generated bundle installer: %s\n",
		absolute,
	)

	return err
}

func newBundleGenerateCommand() *cobra.Command {
	var force bool

	command := &cobra.Command{
		Use:   "bundle <output-path>",
		Short: "Generate a portable bundle installer script",
		Long: `Generate a portable bundle installer script.
Supported archive formats: ZIP, TAR, TAR.GZ, TAR.BZ2, TAR.XZ, TAR.ZST and 7-Zip.`,
		Args: cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			return generateBundleScript(
				cmd.OutOrStdout(),
				args[0],
				force,
			)
		},
	}

	command.Flags().BoolVarP(
		&force,
		"force",
		"f",
		false,
		"Overwrite an existing generated script",
	)

	return command
}
