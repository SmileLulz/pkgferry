package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func termuxShortcutDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".shortcuts"), nil
}

func termuxIconDir() (string, error) {
	dir, err := termuxShortcutDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "icons"), nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func ensurePrivateDirectory(path string) error {
	info, err := os.Lstat(path)

	if err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to use an unsafe Termux shortcut directory")
		}

		return os.Chmod(path, 0o700)
	}

	if !os.IsNotExist(err) {
		return err
	}

	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}

	return os.Chmod(path, 0o700)
}

func termuxShortcutContents(
	options Options,
	executable string,
	workingDir string,
) ([]byte, error) {
	prefix := os.Getenv("PREFIX")

	if prefix == "" || !filepath.IsAbs(prefix) {
		return nil, fmt.Errorf(
			"Termux PREFIX is missing or invalid",
		)
	}

	shell := filepath.Join(prefix, "bin", "sh")

	info, err := os.Stat(shell)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Termux shell was not found")
	}

	var builder strings.Builder

	builder.WriteString("#!")
	builder.WriteString(shell)
	builder.WriteString("\n")
	builder.WriteString("# pkgferry-managed: ")
	builder.WriteString(options.ID)
	builder.WriteString("\n")
	builder.WriteString("cd ")
	builder.WriteString(shellQuote(workingDir))
	builder.WriteString(" || exit $?\n")
	builder.WriteString("exec ")
	builder.WriteString(shellQuote(executable))
	builder.WriteString(" \"$@\"\n")

	return []byte(builder.String()), nil
}

func installTermux(options Options) (*Result, error) {
	if err := validatePlatformOptions(options); err != nil {
		return nil, err
	}

	executable, err := filepath.Abs(options.Executable)
	if err != nil {
		return nil, err
	}

	info, err := os.Lstat(executable)
	if err != nil || !info.Mode().IsRegular() ||
		info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf(
			"Termux application executable is unavailable or unsafe",
		)
	}

	workingDir := options.Metadata.WorkingDirectory
	if workingDir == "" {
		workingDir = filepath.Dir(executable)
	}

	workingDir, err = filepath.Abs(workingDir)
	if err != nil {
		return nil, err
	}

	workInfo, err := os.Stat(workingDir)
	if err != nil || !workInfo.IsDir() {
		return nil, fmt.Errorf("Termux application working directory is invalid")
	}

	if len(options.Icon) > 0 {
		ext, err := ValidateIcon(options.Icon)
		if err != nil {
			return nil, err
		}

		if ext != ".png" {
			return nil, fmt.Errorf(
				"Termux:Widget icons must use PNG format",
			)
		}
	}

	shortcutDir, err := termuxShortcutDir()
	if err != nil {
		return nil, err
	}

	if err := ensurePrivateDirectory(shortcutDir); err != nil {
		return nil, err
	}

	shortcutPath := filepath.Join(shortcutDir, options.ID+".sh")

	managedShortcut := false

	if existing, err := os.Lstat(shortcutPath); err == nil {
		if !existing.Mode().IsRegular() ||
			existing.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf(
				"refusing to overwrite an unsafe Termux shortcut",
			)
		}

		content, err := os.ReadFile(shortcutPath)
		if err != nil {
			return nil, err
		}

		marker := "# pkgferry-managed: " + options.ID

		if !strings.Contains(string(content), marker) {
			return nil, fmt.Errorf(
				"refusing to overwrite an unmanaged Termux shortcut",
			)
		}

		managedShortcut = true
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	iconPath := ""
	var previousIcon []byte
	previousIconExists := false

	if len(options.Icon) > 0 {
		iconDir, err := termuxIconDir()
		if err != nil {
			return nil, err
		}

		if err := ensurePrivateDirectory(iconDir); err != nil {
			return nil, err
		}

		iconPath = filepath.Join(iconDir, options.ID+".sh.png")

		existing, err := os.Lstat(iconPath)

		if err == nil {
			if !managedShortcut ||
				!existing.Mode().IsRegular() ||
				existing.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf(
					"refusing to overwrite an unmanaged Termux shortcut icon",
				)
			}

			previousIcon, err = os.ReadFile(iconPath)
			if err != nil {
				return nil, err
			}

			previousIconExists = true
		} else if !os.IsNotExist(err) {
			return nil, err
		}

		if err := writeAtomicFile(iconPath, options.Icon, 0o600); err != nil {
			return nil, fmt.Errorf("install Termux shortcut icon: %w", err)
		}
	}

	script, err := termuxShortcutContents(
		options,
		executable,
		workingDir,
	)
	if err != nil {
		return nil, err
	}

	if err := writeAtomicFile(shortcutPath, script, 0o700); err != nil {
		if iconPath != "" {
			if previousIconExists {
				_ = writeAtomicFile(iconPath, previousIcon, 0o600)
			} else {
				_ = os.Remove(iconPath)
			}
		}

		return nil, fmt.Errorf("install Termux shortcut: %w", err)
	}

	return &Result{
		DesktopPath: shortcutPath,
		IconPath:    iconPath,
	}, nil
}

func removeTermux(id, desktopPath, iconPath string) error {
	if !appIDPattern.MatchString(id) {
		return fmt.Errorf("invalid application ID")
	}

	shortcutDir, err := termuxShortcutDir()
	if err != nil {
		return err
	}

	if desktopPath != "" {
		expected := filepath.Join(shortcutDir, id+".sh")

		if err := removeExpectedFile(desktopPath, expected); err != nil {
			return fmt.Errorf("remove Termux shortcut: %w", err)
		}
	}

	if iconPath != "" {
		iconDir, err := termuxIconDir()
		if err != nil {
			return err
		}

		expected := filepath.Join(iconDir, id+".sh.png")

		if err := removeExpectedFile(iconPath, expected); err != nil {
			return fmt.Errorf("remove Termux shortcut icon: %w", err)
		}
	}

	return nil
}

func removeOldTermuxIcon(id, previous, current string) error {
	if previous == "" || previous == current {
		return nil
	}

	iconDir, err := termuxIconDir()
	if err != nil {
		return err
	}

	return removeExpectedFile(
		previous,
		filepath.Join(iconDir, id+".sh.png"),
	)
}
