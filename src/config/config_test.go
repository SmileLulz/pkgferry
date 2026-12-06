package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupConfigTest(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	xdg := filepath.Join(home, "xdg-config")

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)

	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func writeConfigTest(t *testing.T, path string, data string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDefaults(t *testing.T) {
	path := setupConfigTest(t)

	cfg, gotPath, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if gotPath != path {
		t.Fatalf("path = %q, want %q", gotPath, path)
	}

	want := filepath.Join(os.Getenv("HOME"), "Applications")

	if cfg.AppImage.InstallDir != want {
		t.Errorf("InstallDir = %q, want %q", cfg.AppImage.InstallDir, want)
	}

	if !cfg.AppImage.InstallDirSubfolder {
		t.Error("InstallDirSubfolder should default to true")
	}

	wantBinaryDir := filepath.Join(os.Getenv("HOME"), ".local", "bin")

	if cfg.Binary.InstallDir != wantBinaryDir {
		t.Errorf("Binary.InstallDir = %q, want %q", cfg.Binary.InstallDir, wantBinaryDir)
	}

	if cfg.Binary.InstallDirSubfolder {
		t.Error("Binary.InstallDirSubfolder should default to false")
	}

	if cfg.Native.PackageFormat != "auto" {
		t.Errorf("Native.PackageFormat = %q, want auto", cfg.Native.PackageFormat)
	}
}

func TestEnsureCreatesConfiguration(t *testing.T) {
	path := setupConfigTest(t)

	got, err := Ensure()
	if err != nil {
		t.Fatal(err)
	}

	if got != path {
		t.Fatalf("Ensure() = %q, want %q", got, path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	text := string(data)

	for _, expected := range []string{
		"[appimage]",
		"install_dir",
		"install_dir_subfolder",
		"[native]",
		"package_format",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("configuration missing %q", expected)
		}
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestLoadAppImageCategory(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`
[appimage]
install_dir = "~/Software"
install_dir_subfolder = true
`,
	)

	cfg, _, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(os.Getenv("HOME"), "Software")

	if cfg.AppImage.InstallDir != want {
		t.Errorf("InstallDir = %q, want %q", cfg.AppImage.InstallDir, want)
	}

	if !cfg.AppImage.InstallDirSubfolder {
		t.Error("InstallDirSubfolder should be true")
	}
}

func TestLoadLegacyAppImageDirectory(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(t, path, `appimage_install_dir = "~/OldApplications"`)

	cfg, _, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(os.Getenv("HOME"), "OldApplications")

	if cfg.AppImage.InstallDir != want {
		t.Errorf("InstallDir = %q, want %q", cfg.AppImage.InstallDir, want)
	}
}

func TestLoadNativePackageFormat(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`
[native]
package_format = "arch"
`,
	)

	cfg, _, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Native.PackageFormat != "arch" {
		t.Errorf("Native.PackageFormat = %q, want arch", cfg.Native.PackageFormat)
	}
}

func TestLoadRejectsInvalidNativePackageFormat(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`
[native]
package_format = "unsupported"
`,
	)

	if _, _, err := Load(); err == nil {
		t.Fatal("expected invalid native package format error")
	}
}

func TestNewConfigTakesPrecedenceOverLegacyKey(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`
appimage_install_dir = "~/OldApplications"

[appimage]
install_dir = "~/NewApplications"
`,
	)

	cfg, _, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(os.Getenv("HOME"), "NewApplications")

	if cfg.AppImage.InstallDir != want {
		t.Errorf("InstallDir = %q, want %q", cfg.AppImage.InstallDir, want)
	}
}

func TestLoadRejectsEmptyInstallDirectory(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`
[appimage]
install_dir = " "
`,
	)

	if _, _, err := Load(); err == nil {
		t.Fatal("expected empty install directory error")
	}
}

func TestLoadRejectsRelativeInstallDirectory(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`
[appimage]
install_dir = "Applications"
`,
	)

	if _, _, err := Load(); err == nil {
		t.Fatal("expected relative directory error")
	}
}

func TestLoadRejectsUnknownKey(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`
[appimage]
install_dir = "~/Applications"
unknown_setting = true
`,
	)

	_, _, err := Load()

	if err == nil || !strings.Contains(err.Error(), "unknown_setting") {
		t.Fatalf("unexpected error: %v", err)
	}
}
