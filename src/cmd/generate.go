package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/spf13/cobra"
)

const appImageScriptTemplate = `#!/usr/bin/env bash
set -euo pipefail

PKGFERRY_BIN="${PKGFERRY_BIN:-pkgferry}"

# Application configuration
APP_ID="{{.ID}}"
APP_NAME="Replace with application name"

RELEASE_URL="https://github.com/OWNER/REPOSITORY/releases/latest"

# Optional asset filter.
# Leave empty for automatic detection.
APP_ASSET_REGEX=""

# Leave empty to use global configuration.
APP_INSTALL_DIR=""

args=(
    "$PKGFERRY_BIN"
    install
    appimage
    --id "$APP_ID"
    --name "$APP_NAME"
    --release-url "$RELEASE_URL"
)

if [[ -n "$APP_ASSET_REGEX" ]]; then
    args+=(--asset-regex "$APP_ASSET_REGEX")
fi

if [[ -n "$APP_INSTALL_DIR" ]]; then
    args+=(--install-dir "$APP_INSTALL_DIR")
fi

exec "${args[@]}" "$@"
`

type scriptData struct {
	ID string
}

func newGenerateCommand() *cobra.Command {
	generate := &cobra.Command{
		Use:     "generate",
		Aliases: []string{"gen"},
		Short:   "Generate application installer scripts",
	}

	var force bool

	appimage := &cobra.Command{
		Use:   "appimage <output-path>",
		Short: "Generate an AppImage installer script",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			return generateAppImageScript(
				cmd.OutOrStdout(),
				args[0],
				force,
			)
		},
	}

	appimage.Flags().BoolVarP(
		&force,
		"force",
		"f",
		false,
		"Overwrite an existing script",
	)

	generate.AddCommand(appimage)

	return generate
}

var invalidIDCharacters = regexp.MustCompile(`[^a-z0-9._-]+`)

func generateID(filename string) string {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))
	name = strings.ToLower(name)
	name = invalidIDCharacters.ReplaceAllString(name, "-")
	name = strings.Trim(name, "-._")

	if len(name) > 64 {
		name = strings.TrimRight(name[:64], "-._")
	}

	if name == "" {
		return "application"
	}

	return name
}

func generateAppImageScript(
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

	parsed, err := template.New("appimage").Parse(
		appImageScriptTemplate,
	)
	if err != nil {
		return fmt.Errorf("parse installer template: %w", err)
	}

	var buffer bytes.Buffer

	err = parsed.Execute(&buffer, scriptData{
		ID: generateID(filepath.Base(absolute)),
	})
	if err != nil {
		return fmt.Errorf("render installer template: %w", err)
	}

	if err := writeGeneratedScript(
		absolute,
		buffer.Bytes(),
		force,
	); err != nil {
		return err
	}

	_, err = fmt.Fprintf(
		output,
		"Generated AppImage installer: %s\n",
		absolute,
	)

	return err
}

func writeGeneratedScript(
	path string,
	data []byte,
	force bool,
) error {
	info, err := os.Lstat(path)

	exists := err == nil

	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("inspect output path: %w", err)
	}

	if exists {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to overwrite symbolic link: %s", path)
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("output path is not a regular file: %s", path)
		}

		if !force {
			return fmt.Errorf(
				"file already exists: %s; use --force to overwrite",
				path,
			)
		}
	}

	if !exists {
		file, err := os.OpenFile(
			path,
			os.O_WRONLY|os.O_CREATE|os.O_EXCL,
			0o755,
		)
		if err != nil {
			return fmt.Errorf("create installer script: %w", err)
		}

		created := true

		defer func() {
			if created {
				_ = os.Remove(path)
			}
		}()

		if _, err := file.Write(data); err != nil {
			_ = file.Close()
			return fmt.Errorf("write installer script: %w", err)
		}

		if err := file.Sync(); err != nil {
			_ = file.Close()
			return fmt.Errorf("sync installer script: %w", err)
		}

		if err := file.Close(); err != nil {
			return fmt.Errorf("close installer script: %w", err)
		}

		created = false

		return nil
	}

	file, err := os.CreateTemp(
		filepath.Dir(path),
		".pkgferry-script-*.tmp",
	)
	if err != nil {
		return fmt.Errorf("create temporary script: %w", err)
	}

	tempPath := file.Name()

	defer os.Remove(tempPath)

	if err := file.Chmod(0o755); err != nil {
		_ = file.Close()
		return err
	}

	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}

	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace installer script: %w", err)
	}

	return nil
}
