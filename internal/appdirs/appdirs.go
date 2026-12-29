// Package appdirs resolves pkgferry's per-user application directories.
package appdirs

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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

// Home returns the current user's home directory.
// HOME is preferred on Unix-like systems, including Termux.
func Home() (string, error) {
	if runtime.GOOS != "windows" {
		if home := os.Getenv("HOME"); home != "" {
			if !filepath.IsAbs(home) {
				return "", fmt.Errorf("HOME must be an absolute path")
			}
			return filepath.Clean(home), nil
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}

	if home == "" || !filepath.IsAbs(home) {
		return "", fmt.Errorf("resolved home directory is empty or not absolute")
	}

	return filepath.Clean(home), nil
}

func validateAbsoluteDir(path, variable string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%s is empty", variable)
	}

	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%s must be an absolute path", variable)
	}

	return filepath.Clean(path), nil
}

func windowsConfigRoot() (string, error) {
	dir := os.Getenv("APPDATA")

	if dir == "" {
		var err error
		dir, err = os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("resolve Windows configuration directory: %w", err)
		}
	}

	return validateAbsoluteDir(dir, "APPDATA")
}

func windowsStateRoot() (string, error) {
	dir := os.Getenv("LOCALAPPDATA")

	if dir == "" {
		var err error
		dir, err = os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("resolve Windows local application data directory: %w", err)
		}
	}

	return validateAbsoluteDir(dir, "LOCALAPPDATA")
}

func macOSApplicationSupportDir() (string, error) {
	home, err := Home()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, "Library", "Application Support"), nil
}

// ConfigDir returns the per-application configuration directory.
//
// Linux / Android:
//
//	~/.config/<app>
//
// macOS:
//
//	~/Library/Application Support/<app>
//
// Windows:
//
//	%APPDATA%\<app>
func ConfigDir(app string) (string, error) {
	if err := validateName(app); err != nil {
		return "", err
	}

	switch runtime.GOOS {
	case "darwin":
		dir, err := macOSApplicationSupportDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, app), nil

	case "windows":
		dir, err := windowsStateRoot()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, app, "state"), nil

	default:
		if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
			dir, err := validateAbsoluteDir(dir, "XDG_CONFIG_HOME")
			if err != nil {
				return "", err
			}
			return filepath.Join(dir, app), nil
		}

		home, err := Home()
		if err != nil {
			return "", err
		}

		return filepath.Join(home, ".config", app), nil
	}
}

// StateDir returns the per-application state directory.
//
// Linux / Android:
//
//	~/.local/state/<app>
//
// macOS:
//
//	~/Library/Application Support/<app>/state
//
// Windows:
//
//	%LOCALAPPDATA%\<app>\state
func StateDir(app string) (string, error) {
	if err := validateName(app); err != nil {
		return "", err
	}

	switch runtime.GOOS {
	case "darwin":
		dir, err := macOSApplicationSupportDir()
		if err != nil {
			return "", err
		}

		return filepath.Join(dir, app, "state"), nil

	case "windows":
		dir, err := windowsStateRoot()
		if err != nil {
			return "", err
		}

		return filepath.Join(dir, app), nil

	default:
		if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
			dir, err := validateAbsoluteDir(dir, "XDG_STATE_HOME")
			if err != nil {
				return "", err
			}

			return filepath.Join(dir, app), nil
		}

		home, err := Home()
		if err != nil {
			return "", err
		}

		return filepath.Join(home, ".local", "state", app), nil
	}
}

// DataDir returns the per-application user-data directory.
//
// This is separate from StateDir. Installation records and backend state
// belong in StateDir.
func DataDir(app string) (string, error) {
	if err := validateName(app); err != nil {
		return "", err
	}

	switch runtime.GOOS {
	case "darwin":
		dir, err := macOSApplicationSupportDir()
		if err != nil {
			return "", err
		}

		return filepath.Join(dir, app, "data"), nil

	case "windows":
		dir, err := windowsStateRoot()
		if err != nil {
			return "", err
		}

		return filepath.Join(dir, app, "data"), nil

	default:
		if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
			dir, err := validateAbsoluteDir(dir, "XDG_DATA_HOME")
			if err != nil {
				return "", err
			}

			return filepath.Join(dir, app), nil
		}

		home, err := Home()
		if err != nil {
			return "", err
		}

		return filepath.Join(home, ".local", "share", app), nil
	}
}

// ExpandHome expands a leading ~ or ~/.
// Expansion for other users (such as ~someone) is intentionally unsupported.
func ExpandHome(value string) (string, error) {
	if value == "" {
		return "", nil
	}

	if value[0] != '~' {
		return filepath.Clean(value), nil
	}

	if value == "~" {
		home, err := Home()
		if err != nil {
			return "", err
		}
		return home, nil
	}

	isHomeRelative := strings.HasPrefix(value, "~/") ||
		(runtime.GOOS == "windows" && strings.HasPrefix(value, `~\`))

	if !isHomeRelative {
		return "", fmt.Errorf(
			"unsupported home expansion %q: use ~ or ~/path",
			value,
		)
	}

	home, err := Home()
	if err != nil {
		return "", err
	}

	relative := filepath.FromSlash(value[2:])

	return filepath.Clean(filepath.Join(home, relative)), nil
}

// DefaultBinaryInstallDir returns the recommended standalone-binary
// installation directory for the current platform.
func DefaultBinaryInstallDir() string {
	home, _ := Home()

	localAppData := os.Getenv("LOCALAPPDATA")
	if localAppData == "" && runtime.GOOS == "windows" {
		localAppData, _ = os.UserCacheDir()
	}

	return defaultBinaryInstallDirForOS(
		runtime.GOOS,
		os.Getenv("PREFIX"),
		localAppData,
		home,
	)
}

func defaultBinaryInstallDirForOS(
	goos string,
	prefix string,
	localAppData string,
	home string,
) string {
	switch goos {
	case "windows":
		if localAppData != "" && filepath.IsAbs(localAppData) {
			return filepath.Join(
				localAppData,
				"Programs",
				"pkgferry",
			)
		}

		if home != "" {
			return filepath.Join(
				home,
				"AppData",
				"Local",
				"Programs",
				"pkgferry",
			)
		}

	case "android":
		if prefix != "" && filepath.IsAbs(prefix) {
			return filepath.Join(prefix, "bin")
		}

		if home != "" {
			return filepath.Join(home, "bin")
		}
	}

	return "~/.local/bin"
}

// DefaultBundleInstallDir returns the recommended root directory
// for portable application bundles.
func DefaultBundleInstallDir() string {
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")

		if localAppData == "" {
			localAppData, _ = os.UserCacheDir()
		}

		if localAppData != "" && filepath.IsAbs(localAppData) {
			return filepath.Join(
				localAppData,
				"Programs",
				"pkgferry",
				"apps",
			)
		}
	}

	return "~/Applications"
}
