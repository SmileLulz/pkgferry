package desktop

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

func windowsStartMenuDir() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(
		configDir,
		"Microsoft",
		"Windows",
		"Start Menu",
		"Programs",
		"pkgferry",
	), nil
}

func windowsIconDir() (string, error) {
	dataDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dataDir, "pkgferry", "icons"), nil
}

func powershellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func encodePowerShell(script string) string {
	encoded := utf16.Encode([]rune(script))
	data := make([]byte, len(encoded)*2)

	for i, value := range encoded {
		binary.LittleEndian.PutUint16(data[i*2:], value)
	}

	return base64.StdEncoding.EncodeToString(data)
}

func windowsShortcutScript(
	options Options,
	shortcutPath string,
	iconPath string,
) string {
	executable := options.Executable
	workingDir := options.Metadata.WorkingDirectory

	if workingDir == "" {
		workingDir = filepath.Dir(executable)
	}

	description := "Managed by pkgferry: " +
		cleanDesktopValue(options.Metadata.Comment)

	var builder strings.Builder

	builder.WriteString("$ErrorActionPreference = 'Stop'\n")
	builder.WriteString("$wsh = New-Object -ComObject WScript.Shell\n")
	builder.WriteString("$shortcut = $wsh.CreateShortcut(")
	builder.WriteString(powershellQuote(shortcutPath))
	builder.WriteString(")\n")

	builder.WriteString("$shortcut.TargetPath = ")
	builder.WriteString(powershellQuote(executable))
	builder.WriteString("\n")

	builder.WriteString("$shortcut.WorkingDirectory = ")
	builder.WriteString(powershellQuote(workingDir))
	builder.WriteString("\n")

	builder.WriteString("$shortcut.Description = ")
	builder.WriteString(powershellQuote(description))
	builder.WriteString("\n")

	builder.WriteString("$shortcut.WindowStyle = 1\n")

	if iconPath != "" {
		builder.WriteString("$shortcut.IconLocation = ")
		builder.WriteString(powershellQuote(iconPath + ",0"))
		builder.WriteString("\n")
	}

	builder.WriteString("$shortcut.Save()\n")

	return builder.String()
}

func runPowerShell(script string) error {
	encoded := encodePowerShell(script)

	output, err := exec.Command(
		"powershell.exe",
		"-NoLogo",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy",
		"Bypass",
		"-EncodedCommand",
		encoded,
	).CombinedOutput()

	if err != nil {
		return fmt.Errorf(
			"create Windows Start Menu shortcut: %w: %s",
			err,
			strings.TrimSpace(string(output)),
		)
	}

	return nil
}

func installWindows(options Options) (*Result, error) {
	if err := validatePlatformOptions(options); err != nil {
		return nil, err
	}

	executable, err := filepath.Abs(options.Executable)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(executable)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Windows application executable is unavailable")
	}

	options.Executable = executable

	if options.Metadata.WorkingDirectory == "" {
		options.Metadata.WorkingDirectory = filepath.Dir(executable)
	} else {
		options.Metadata.WorkingDirectory, err = filepath.Abs(
			options.Metadata.WorkingDirectory,
		)
		if err != nil {
			return nil, err
		}
	}

	iconPath := ""

	if len(options.Icon) > 0 {
		ext, err := ValidateIcon(options.Icon)
		if err != nil {
			return nil, err
		}

		if ext != ".ico" {
			return nil, fmt.Errorf("Windows application icons must use ICO format")
		}

		iconDir, err := windowsIconDir()
		if err != nil {
			return nil, err
		}

		if err := os.MkdirAll(iconDir, 0o755); err != nil {
			return nil, err
		}

		iconPath = filepath.Join(iconDir, options.ID+".ico")

		if err := writeAtomicFile(iconPath, options.Icon, 0o644); err != nil {
			return nil, err
		}
	}

	startMenuDir, err := windowsStartMenuDir()
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(startMenuDir, 0o755); err != nil {
		return nil, err
	}

	shortcutPath := filepath.Join(startMenuDir, options.ID+".lnk")

	script := windowsShortcutScript(
		options,
		shortcutPath,
		iconPath,
	)

	if err := runPowerShell(script); err != nil {
		return nil, err
	}

	return &Result{
		DesktopPath: shortcutPath,
		IconPath:    iconPath,
	}, nil
}

func removeWindows(id, desktopPath, iconPath string) error {
	if !appIDPattern.MatchString(id) {
		return fmt.Errorf("invalid application ID")
	}

	startMenuDir, err := windowsStartMenuDir()
	if err != nil {
		return err
	}

	expected := filepath.Join(startMenuDir, id+".lnk")

	if desktopPath != "" {
		if err := removeExpectedFile(desktopPath, expected); err != nil {
			return fmt.Errorf("remove Windows shortcut: %w", err)
		}
	}

	if iconPath != "" {
		iconDir, err := windowsIconDir()
		if err != nil {
			return err
		}

		expectedIcon := filepath.Join(iconDir, id+".ico")

		if err := removeExpectedFile(iconPath, expectedIcon); err != nil {
			return fmt.Errorf("remove Windows shortcut icon: %w", err)
		}
	}

	return nil
}

func removeOldWindowsIcon(id, previous, current string) error {
	if previous == "" || previous == current {
		return nil
	}

	iconDir, err := windowsIconDir()
	if err != nil {
		return err
	}

	return removeExpectedFile(
		previous,
		filepath.Join(iconDir, id+".ico"),
	)
}
