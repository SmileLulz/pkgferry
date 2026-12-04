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

func writeConfigTest(t *testing.T, path, data string) {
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

	if path != gotPath {
		t.Fatalf("path = %q, want %q", gotPath, path)
	}

	want := filepath.Join(
		filepath.Dir(filepath.Dir(filepath.Dir(path))),
		"Applications",
	)

	if cfg.AppImageInstallDir != want {
		t.Errorf(
			"AppImageInstallDir = %q, want %q",
			cfg.AppImageInstallDir,
			want,
		)
	}
}

func TestEnsureCreatesConfiguration(t *testing.T) {
	path := setupConfigTest(t)

	got, err := Ensure()
	if err != nil {
		t.Fatal(err)
	}

	if got != path {
		t.Fatalf("Ensure() path = %q, want %q", got, path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(data), "appimage_install_dir") {
		t.Fatal("default configuration key missing")
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Errorf("config permissions = %o, want 600", info.Mode().Perm())
	}
}

func TestLoadCustomDirectory(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`appimage_install_dir = "~/MyApps"`,
	)

	cfg, _, err := Load()
	if err != nil {
		t.Fatal(err)
	}

	home := filepath.Dir(filepath.Dir(filepath.Dir(path)))
	want := filepath.Join(home, "MyApps")

	if cfg.AppImageInstallDir != want {
		t.Errorf(
			"AppImageInstallDir = %q, want %q",
			cfg.AppImageInstallDir,
			want,
		)
	}
}

func TestLoadRejectsUnknownKey(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`unknown_setting = "something"`,
	)

	_, _, err := Load()

	if err == nil || !strings.Contains(err.Error(), "unknown_setting") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadRejectsEmptyInstallDirectory(t *testing.T) {
	path := setupConfigTest(t)

	writeConfigTest(
		t,
		path,
		`appimage_install_dir = " "`,
	)

	if _, _, err := Load(); err == nil {
		t.Fatal("expected empty directory validation error")
	}
}
