package desktop

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func makeTestExecutable(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "example")

	if err := os.WriteFile(
		path,
		[]byte("#!/bin/sh\nexit 0\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestInstallDarwinAndRemove(t *testing.T) {
	home := t.TempDir()

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	launcher, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	executable := makeTestExecutable(t)

	result, err := installDarwin(Options{
		ID:                 "example",
		Name:               "Example App",
		Executable:         executable,
		LauncherExecutable: launcher,
		Metadata: Metadata{
			WorkingDirectory: filepath.Dir(executable),
		},
	})
	if err != nil {
		t.Fatalf("installDarwin(): %v", err)
	}

	if filepath.Ext(result.DesktopPath) != ".app" {
		t.Fatalf("unexpected application bundle: %s", result.DesktopPath)
	}

	for _, path := range []string{
		filepath.Join(result.DesktopPath, "Contents", "Info.plist"),
		filepath.Join(result.DesktopPath, "Contents", "MacOS", macLauncherName),
		filepath.Join(result.DesktopPath, "Contents", "Resources", macConfigName),
	} {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			t.Errorf("expected regular file %s, got %v", path, err)
		}
	}

	if err := removeDarwin(
		"example",
		result.DesktopPath,
		result.IconPath,
	); err != nil {
		t.Fatalf("removeDarwin(): %v", err)
	}

	if _, err := os.Stat(result.DesktopPath); !os.IsNotExist(err) {
		t.Errorf("expected macOS app bundle to be removed: %v", err)
	}
}

func TestInstallTermuxAndRemove(t *testing.T) {
	home := t.TempDir()
	prefix := filepath.Join(t.TempDir(), "usr")

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PREFIX", prefix)

	shell := filepath.Join(prefix, "bin", "sh")

	if err := os.MkdirAll(filepath.Dir(shell), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(shell, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	executable := makeTestExecutable(t)

	result, err := installTermux(Options{
		ID:         "example",
		Name:       "Example App",
		Executable: executable,
		Metadata: Metadata{
			WorkingDirectory: filepath.Dir(executable),
		},
	})
	if err != nil {
		t.Fatalf("installTermux(): %v", err)
	}

	script, err := os.ReadFile(result.DesktopPath)
	if err != nil {
		t.Fatal(err)
	}

	for _, expected := range []string{
		"pkgferry-managed: example",
		"cd ",
		"exec ",
		`"$@"`,
	} {
		if !strings.Contains(string(script), expected) {
			t.Errorf("Termux shortcut is missing %q", expected)
		}
	}

	info, err := os.Stat(result.DesktopPath)
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf(
			"shortcut permissions = %o, want 700",
			info.Mode().Perm(),
		)
	}

	if err := removeTermux(
		"example",
		result.DesktopPath,
		result.IconPath,
	); err != nil {
		t.Fatalf("removeTermux(): %v", err)
	}

	if _, err := os.Stat(result.DesktopPath); !os.IsNotExist(err) {
		t.Errorf("expected Termux shortcut to be removed: %v", err)
	}
}

func TestTermuxRefusesUnmanagedShortcut(t *testing.T) {
	home := t.TempDir()
	prefix := filepath.Join(t.TempDir(), "usr")

	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PREFIX", prefix)

	shell := filepath.Join(prefix, "bin", "sh")

	if err := os.MkdirAll(filepath.Dir(shell), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		shell,
		[]byte("#!/bin/sh\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	shortcutDir := filepath.Join(home, ".shortcuts")

	if err := os.MkdirAll(shortcutDir, 0o700); err != nil {
		t.Fatal(err)
	}

	shortcut := filepath.Join(shortcutDir, "example.sh")

	if err := os.WriteFile(
		shortcut,
		[]byte("#!/bin/sh\necho user script\n"),
		0o700,
	); err != nil {
		t.Fatal(err)
	}

	_, err := installTermux(Options{
		ID:         "example",
		Name:       "Example App",
		Executable: makeTestExecutable(t),
	})

	if err == nil {
		t.Fatal("expected unmanaged shortcut to be protected")
	}

	content, err := os.ReadFile(shortcut)
	if err != nil {
		t.Fatal(err)
	}

	if string(content) != "#!/bin/sh\necho user script\n" {
		t.Errorf("unmanaged shortcut was modified: %q", content)
	}
}

func TestWindowsShortcutScriptEscaping(t *testing.T) {
	options := Options{
		ID:         "example",
		Name:       "Example App",
		Executable: `C:\Apps\O'Brien\example.exe`,
		Metadata: Metadata{
			WorkingDirectory: `C:\Apps\O'Brien`,
			Comment:          "Example application",
		},
	}

	script := windowsShortcutScript(
		options,
		`C:\Users\User\AppData\Start Menu\example.lnk`,
		`C:\Users\User\AppData\icons\example.ico`,
	)

	for _, expected := range []string{
		"CreateShortcut",
		"O''Brien",
		"example.exe",
		"IconLocation",
		".Save()",
	} {
		if !strings.Contains(script, expected) {
			t.Errorf("PowerShell script is missing %q", expected)
		}
	}

	encoded := encodePowerShell(script)

	if encoded == "" {
		t.Fatal("PowerShell command was not encoded")
	}
}

func TestInstallWindowsShortcutOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires Windows and WScript.Shell")
	}

	root := t.TempDir()

	appData := filepath.Join(root, "roaming")
	localAppData := filepath.Join(root, "local")

	for _, dir := range []string{appData, localAppData} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("APPDATA", appData)
	t.Setenv("LOCALAPPDATA", localAppData)

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	result, err := installWindows(Options{
		ID:         "example",
		Name:       "Example App",
		Executable: executable,
		Metadata: Metadata{
			Comment:          "Example application",
			WorkingDirectory: filepath.Dir(executable),
		},
	})
	if err != nil {
		t.Fatalf("installWindows(): %v", err)
	}

	info, err := os.Stat(result.DesktopPath)
	if err != nil {
		t.Fatalf("Windows shortcut was not created: %v", err)
	}

	if !info.Mode().IsRegular() {
		t.Error("expected a regular shortcut file")
	}

	if err := removeWindows(
		"example",
		result.DesktopPath,
		result.IconPath,
	); err != nil {
		t.Fatalf("removeWindows(): %v", err)
	}

	if _, err := os.Stat(result.DesktopPath); !os.IsNotExist(err) {
		t.Errorf(
			"expected Windows shortcut to be removed, got %v",
			err,
		)
	}
}

func TestValidatePlatformIconFormats(t *testing.T) {
	ico := make([]byte, 23)

	binary.LittleEndian.PutUint16(ico[2:4], 1)
	binary.LittleEndian.PutUint16(ico[4:6], 1)
	binary.LittleEndian.PutUint32(ico[6+8:6+12], 1)
	binary.LittleEndian.PutUint32(ico[6+12:6+16], 22)

	ext, err := ValidateIcon(ico)
	if err != nil {
		t.Fatalf("ValidateIcon(ICO): %v", err)
	}

	if ext != ".ico" {
		t.Errorf("ICO extension = %q, want .ico", ext)
	}

	icns := make([]byte, 8)
	copy(icns[:4], "icns")
	binary.BigEndian.PutUint32(icns[4:8], 8)

	ext, err = ValidateIcon(icns)
	if err != nil {
		t.Fatalf("ValidateIcon(ICNS): %v", err)
	}

	if ext != ".icns" {
		t.Errorf("ICNS extension = %q, want .icns", ext)
	}
}
