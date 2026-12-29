package desktop

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	macLauncherName = "pkgferry-launcher"
	macConfigName   = "pkgferry-launch.json"
)

type macLaunchConfig struct {
	Executable       string `json:"executable"`
	WorkingDirectory string `json:"working_directory"`
}

func macApplicationsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, "Applications"), nil
}

func macAppPath(id string) (string, error) {
	dir, err := macApplicationsDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, id+".app"), nil
}

func plistString(value string) string {
	escaped, err := xmlEscape(value)
	if err != nil {
		return ""
	}

	return "<string>" + escaped + "</string>"
}

func xmlEscape(value string) (string, error) {
	var builder strings.Builder

	err := xml.EscapeText(&builder, []byte(cleanDesktopValue(value)))

	return builder.String(), err
}

func macInfoPlist(options Options, iconName string) []byte {
	var builder strings.Builder

	builder.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	builder.WriteString("\n")
	builder.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">`)
	builder.WriteString("\n")
	builder.WriteString(`<plist version="1.0"><dict>`)

	write := func(key, value string) {
		builder.WriteString("<key>")
		builder.WriteString(key)
		builder.WriteString("</key>")
		builder.WriteString(plistString(value))
	}

	write("CFBundleName", options.Name)
	write("CFBundleDisplayName", options.Name)
	write("CFBundleIdentifier", "com.smilelulz.pkgferry."+options.ID)
	write("CFBundleExecutable", macLauncherName)
	write("CFBundlePackageType", "APPL")
	write("CFBundleVersion", "1")
	write("CFBundleShortVersionString", "1")
	write("PkgferryManaged", "true")

	if iconName != "" {
		write("CFBundleIconFile", iconName)
	}

	builder.WriteString("</dict></plist>\n")

	return []byte(builder.String())
}

func copyLauncher(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	info, err := input.Stat()
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("pkgferry launcher is not a regular file")
	}

	output, err := os.OpenFile(
		destination,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0o755,
	)
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()

	if copyErr != nil {
		_ = os.Remove(destination)
		return copyErr
	}

	if closeErr != nil {
		_ = os.Remove(destination)
		return closeErr
	}

	return os.Chmod(destination, 0o755)
}

func isManagedMacApp(appPath, id string) error {
	infoPath := filepath.Join(
		appPath,
		"Contents",
		"Info.plist",
	)

	info, err := os.Lstat(infoPath)
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() ||
		info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf(
			"macOS application metadata is not a regular file",
		)
	}

	data, err := os.ReadFile(infoPath)
	if err != nil {
		return fmt.Errorf("inspect existing macOS app bundle: %w", err)
	}

	if !strings.Contains(
		string(data),
		"<key>PkgferryManaged</key><string>true</string>",
	) ||
		!strings.Contains(
			string(data),
			"<key>CFBundleIdentifier</key><string>com.smilelulz.pkgferry."+id+"</string>",
		) {
		return fmt.Errorf(
			"refusing to replace an application bundle not managed by pkgferry",
		)
	}

	return nil
}

func installDarwin(options Options) (*Result, error) {
	if err := validatePlatformOptions(options); err != nil {
		return nil, err
	}

	if options.LauncherExecutable == "" {
		return nil, fmt.Errorf(
			"macOS desktop integration requires the pkgferry launcher executable",
		)
	}

	executable, err := filepath.Abs(options.Executable)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(executable)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("application executable is unavailable")
	}

	launcher, err := filepath.Abs(options.LauncherExecutable)
	if err != nil {
		return nil, err
	}

	if options.Metadata.WorkingDirectory == "" {
		options.Metadata.WorkingDirectory = filepath.Dir(executable)
	}

	workingDir, err := filepath.Abs(options.Metadata.WorkingDirectory)
	if err != nil {
		return nil, err
	}

	workInfo, err := os.Stat(workingDir)
	if err != nil || !workInfo.IsDir() {
		return nil, fmt.Errorf("application working directory is invalid")
	}

	iconName := ""

	if len(options.Icon) > 0 {
		ext, err := ValidateIcon(options.Icon)
		if err != nil {
			return nil, err
		}

		if ext != ".icns" {
			return nil, fmt.Errorf("macOS application icons must use ICNS format")
		}

		iconName = options.ID + ext
	}

	appPath, err := macAppPath(options.ID)
	if err != nil {
		return nil, err
	}

	applicationsDir := filepath.Dir(appPath)

	if err := os.MkdirAll(applicationsDir, 0o755); err != nil {
		return nil, err
	}

	stageRoot, err := os.MkdirTemp(
		applicationsDir,
		".pkgferry-"+options.ID+"-*",
	)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stageRoot)

	stageApp := filepath.Join(stageRoot, options.ID+".app")
	contents := filepath.Join(stageApp, "Contents")
	macOSDir := filepath.Join(contents, "MacOS")
	resourcesDir := filepath.Join(contents, "Resources")

	for _, directory := range []string{macOSDir, resourcesDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return nil, err
		}
	}

	launcherPath := filepath.Join(macOSDir, macLauncherName)

	if err := copyLauncher(launcher, launcherPath); err != nil {
		return nil, fmt.Errorf("install macOS launcher: %w", err)
	}

	launchConfig, err := json.Marshal(macLaunchConfig{
		Executable:       executable,
		WorkingDirectory: workingDir,
	})
	if err != nil {
		return nil, err
	}

	if err := writeAtomicFile(
		filepath.Join(resourcesDir, macConfigName),
		launchConfig,
		0o600,
	); err != nil {
		return nil, err
	}

	if iconName != "" {
		if err := writeAtomicFile(
			filepath.Join(resourcesDir, iconName),
			options.Icon,
			0o644,
		); err != nil {
			return nil, err
		}
	}

	if err := writeAtomicFile(
		filepath.Join(contents, "Info.plist"),
		macInfoPlist(options, iconName),
		0o644,
	); err != nil {
		return nil, err
	}

	if err := writeAtomicFile(
		filepath.Join(stageApp, "Contents", "PkgInfo"),
		[]byte("APPL????"),
		0o644,
	); err != nil {
		return nil, err
	}

	backupPath := filepath.Join(stageRoot, "previous.app")
	existing, err := os.Lstat(appPath)

	if err == nil {
		if !existing.IsDir() || existing.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("existing macOS launcher is not a real directory")
		}

		if err := isManagedMacApp(appPath, options.ID); err != nil {
			return nil, err
		}

		if err := os.Rename(appPath, backupPath); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	if err := os.Rename(stageApp, appPath); err != nil {
		if _, backupErr := os.Lstat(backupPath); backupErr == nil {
			_ = os.Rename(backupPath, appPath)
		}

		return nil, fmt.Errorf("activate macOS application bundle: %w", err)
	}

	iconPath := ""

	if iconName != "" {
		iconPath = filepath.Join(
			appPath,
			"Contents",
			"Resources",
			iconName,
		)
	}

	return &Result{
		DesktopPath: appPath,
		IconPath:    iconPath,
	}, nil
}

func removeDarwin(id, desktopPath, iconPath string) error {
	if !appIDPattern.MatchString(id) {
		return fmt.Errorf("invalid application ID")
	}

	if desktopPath == "" {
		if iconPath == "" {
			return nil
		}
		return fmt.Errorf("macOS icon exists without a managed app bundle")
	}

	expected, err := macAppPath(id)
	if err != nil {
		return err
	}

	actual, err := filepath.Abs(desktopPath)
	if err != nil {
		return err
	}

	if filepath.Clean(actual) != filepath.Clean(expected) {
		return fmt.Errorf("refusing to remove an unmanaged macOS app path")
	}

	info, err := os.Lstat(actual)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to remove an unsafe macOS app bundle")
	}

	if err := isManagedMacApp(actual, id); err != nil {
		return err
	}

	contents := filepath.Join(actual, "Contents")
	resources := filepath.Join(contents, "Resources")
	macOSDir := filepath.Join(contents, "MacOS")

	files := []string{
		filepath.Join(contents, "Info.plist"),
		filepath.Join(contents, "PkgInfo"),
		filepath.Join(macOSDir, macLauncherName),
		filepath.Join(resources, macConfigName),
	}

	if iconPath != "" {
		expectedIcon := filepath.Join(resources, id+".icns")

		if err := removeExpectedFile(iconPath, expectedIcon); err != nil {
			return err
		}
	}

	for _, file := range files {
		if err := removeExpectedFile(file, file); err != nil {
			return err
		}
	}

	for _, directory := range []string{
		macOSDir,
		resources,
		contents,
		actual,
	} {
		_ = os.Remove(directory)
	}

	return nil
}

func removeOldDarwinIcon(id, previous, current string) error {
	if previous == "" || previous == current {
		return nil
	}

	appPath, err := macAppPath(id)
	if err != nil {
		return err
	}

	expected := filepath.Join(
		appPath,
		"Contents",
		"Resources",
		id+".icns",
	)

	return removeExpectedFile(previous, expected)
}
