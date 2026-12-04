// Package appdirs resolves pkgferry's per-user application directories.
package appdirs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func validateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("application directory name must not be empty")
	}

	if name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\:\x00") ||
		filepath.Base(name) != name {
		return fmt.Errorf("invalid application directory name %q", name)
	}

	return nil
}

// Home returns the user's home directory, preferring HOME.
// This also makes the function reliable in Termux environments.
func Home() (string, error) {
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}

	return home, nil
}

// ConfigDir returns the per-application configuration directory.
func ConfigDir(app string) (string, error) {
	if err := validateName(app); err != nil {
		return "", err
	}

	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("XDG_CONFIG_HOME must be absolute")
		}

		return filepath.Join(dir, app), nil
	}

	home, err := Home()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".config", app), nil
}

// StateDir returns the per-application state directory.
func StateDir(app string) (string, error) {
	if err := validateName(app); err != nil {
		return "", err
	}

	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("XDG_STATE_HOME must be absolute")
		}

		return filepath.Join(dir, app), nil
	}

	home, err := Home()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".local", "state", app), nil
}

// DataDir returns the per-application data directory.
func DataDir(app string) (string, error) {
	if err := validateName(app); err != nil {
		return "", err
	}

	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("XDG_DATA_HOME must be absolute")
		}

		return filepath.Join(dir, app), nil
	}

	home, err := Home()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".local", "share", app), nil
}

// ExpandHome expands a leading ~ or ~/.
//
// Expansion for other users (such as ~someone) is intentionally unsupported.
func ExpandHome(value string) (string, error) {
	if value == "" {
		return "", nil
	}

	if value[0] != '~' {
		return filepath.Clean(value), nil
	}

	if value != "~" && !strings.HasPrefix(value, "~/") {
		return "", fmt.Errorf(
			"unsupported home expansion %q: use ~ or ~/path",
			value,
		)
	}

	home, err := Home()
	if err != nil {
		return "", err
	}

	if value == "~" {
		return filepath.Clean(home), nil
	}

	return filepath.Clean(
		filepath.Join(home, filepath.FromSlash(value[2:])),
	), nil
}
