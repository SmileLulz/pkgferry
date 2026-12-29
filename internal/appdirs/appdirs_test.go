package appdirs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type testDirs struct {
	home         string
	appData      string
	localAppData string
}

func setupTestDirs(t *testing.T) testDirs {
	t.Helper()

	root := t.TempDir()

	dirs := testDirs{
		home:         filepath.Join(root, "home"),
		appData:      filepath.Join(root, "roaming"),
		localAppData: filepath.Join(root, "local"),
	}

	for _, dir := range []string{
		dirs.home,
		dirs.appData,
		dirs.localAppData,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HOME", dirs.home)
	t.Setenv("USERPROFILE", dirs.home)
	t.Setenv("APPDATA", dirs.appData)
	t.Setenv("LOCALAPPDATA", dirs.localAppData)

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")

	return dirs
}

func TestConfigDirPlatformLayout(t *testing.T) {
	dirs := setupTestDirs(t)

	got, err := ConfigDir("pkgferry")
	if err != nil {
		t.Fatal(err)
	}

	var want string

	switch runtime.GOOS {
	case "darwin":
		want = filepath.Join(
			dirs.home,
			"Library",
			"Application Support",
			"pkgferry",
		)

	case "windows":
		want = filepath.Join(dirs.appData, "pkgferry")

	default:
		want = filepath.Join(dirs.home, ".config", "pkgferry")
	}

	if got != want {
		t.Errorf("ConfigDir() = %q, want %q", got, want)
	}
}

func TestStateDirPlatformLayout(t *testing.T) {
	dirs := setupTestDirs(t)

	got, err := StateDir("pkgferry")
	if err != nil {
		t.Fatal(err)
	}

	var want string

	switch runtime.GOOS {
	case "darwin":
		want = filepath.Join(
			dirs.home,
			"Library",
			"Application Support",
			"pkgferry",
			"state",
		)

	case "windows":
		want = filepath.Join(
			dirs.localAppData,
			"pkgferry",
			"state",
		)

	default:
		want = filepath.Join(
			dirs.home,
			".local",
			"state",
			"pkgferry",
		)
	}

	if got != want {
		t.Errorf("StateDir() = %q, want %q", got, want)
	}
}

func TestDataDirPlatformLayout(t *testing.T) {
	dirs := setupTestDirs(t)

	got, err := DataDir("pkgferry")
	if err != nil {
		t.Fatal(err)
	}

	var want string

	switch runtime.GOOS {
	case "darwin":
		want = filepath.Join(
			dirs.home,
			"Library",
			"Application Support",
			"pkgferry",
			"data",
		)

	case "windows":
		want = filepath.Join(
			dirs.localAppData,
			"pkgferry",
			"data",
		)

	default:
		want = filepath.Join(
			dirs.home,
			".local",
			"share",
			"pkgferry",
		)
	}

	if got != want {
		t.Errorf("DataDir() = %q, want %q", got, want)
	}
}

func TestXDGOverridesOnLinuxAndAndroid(t *testing.T) {
	setupTestDirs(t)

	configOverride := filepath.Join(t.TempDir(), "xdg-config")
	stateOverride := filepath.Join(t.TempDir(), "xdg-state")
	dataOverride := filepath.Join(t.TempDir(), "xdg-data")

	t.Setenv("XDG_CONFIG_HOME", configOverride)
	t.Setenv("XDG_STATE_HOME", stateOverride)
	t.Setenv("XDG_DATA_HOME", dataOverride)

	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		configPath, err := ConfigDir("pkgferry")
		if err != nil {
			t.Fatal(err)
		}

		if configPath == filepath.Join(configOverride, "pkgferry") {
			t.Fatal("XDG_CONFIG_HOME must not override native platform paths")
		}

		statePath, err := StateDir("pkgferry")
		if err != nil {
			t.Fatal(err)
		}

		if statePath == filepath.Join(stateOverride, "pkgferry") {
			t.Fatal("XDG_STATE_HOME must not override native platform paths")
		}

		return
	}

	tests := []struct {
		name string
		got  func() (string, error)
		want string
	}{
		{
			name: "configuration",
			got: func() (string, error) {
				return ConfigDir("pkgferry")
			},
			want: filepath.Join(configOverride, "pkgferry"),
		},
		{
			name: "state",
			got: func() (string, error) {
				return StateDir("pkgferry")
			},
			want: filepath.Join(stateOverride, "pkgferry"),
		},
		{
			name: "data",
			got: func() (string, error) {
				return DataDir("pkgferry")
			},
			want: filepath.Join(dataOverride, "pkgferry"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.got()
			if err != nil {
				t.Fatal(err)
			}

			if got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestAppDirRejectsInvalidNames(t *testing.T) {
	tests := []string{
		"",
		" ",
		".",
		"..",
		"../outside",
		"foo/bar",
		`foo\bar`,
		`C:\outside`,
	}

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ConfigDir(name); err == nil {
				t.Errorf("ConfigDir(%q) should fail", name)
			}

			if _, err := StateDir(name); err == nil {
				t.Errorf("StateDir(%q) should fail", name)
			}

			if _, err := DataDir(name); err == nil {
				t.Errorf("DataDir(%q) should fail", name)
			}
		})
	}
}

func TestExpandHome(t *testing.T) {
	dirs := setupTestDirs(t)

	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{
			name:  "home",
			value: "~",
			want:  dirs.home,
		},
		{
			name:  "home-relative path",
			value: "~/Applications",
			want:  filepath.Join(dirs.home, "Applications"),
		},
		{
			name:    "other user",
			value:   "~someone/Applications",
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ExpandHome(test.value)

			if (err != nil) != test.wantErr {
				t.Fatalf("ExpandHome() error = %v, wantErr %v", err, test.wantErr)
			}

			if err == nil && got != test.want {
				t.Errorf("ExpandHome() = %q, want %q", got, test.want)
			}
		})
	}
}
