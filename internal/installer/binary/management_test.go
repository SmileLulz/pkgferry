package binary

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

type binaryUninstallFixture struct {
	manager       *Manager
	installDir    string
	appInstallDir string
	installPath   string
	statePath     string
	desktopPath   string
	iconPath      string
	userDataPath  string
}

func newBinaryUninstallFixture(
	t *testing.T,
	subfolder bool,
	withUserData bool,
) binaryUninstallFixture {
	t.Helper()

	root := t.TempDir()
	stateDir := filepath.Join(root, "state")
	installDir := filepath.Join(root, "install")
	dataDir := filepath.Join(root, "data")

	t.Setenv("XDG_DATA_HOME", dataDir)

	appInstallDir := installDir
	if subfolder {
		appInstallDir = filepath.Join(
			installDir,
			safeInstallFolderName("Test Binary", "test-binary"),
		)
	}

	if err := os.MkdirAll(appInstallDir, 0o755); err != nil {
		t.Fatal(err)
	}

	installPath := filepath.Join(appInstallDir, "test-binary")

	if err := os.WriteFile(
		installPath,
		[]byte("#!/bin/sh\n"),
		0o755,
	); err != nil {
		t.Fatal(err)
	}

	var userDataPath string

	if withUserData {
		userDataPath = filepath.Join(appInstallDir, "user-data.txt")

		if err := os.WriteFile(
			userDataPath,
			[]byte("important user data"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
	}

	launcherExecutable := ""

	if runtime.GOOS == "darwin" {
		var err error

		launcherExecutable, err = os.Executable()
		if err != nil {
			t.Fatal(err)
		}
	}

	desktopResult, err := desktopintegration.Install(
		desktopintegration.Options{
			ID:                 "test-binary",
			Name:               "Test Binary",
			Executable:         installPath,
			LauncherExecutable: launcherExecutable,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	state := installState{
		ID:                  "test-binary",
		Name:                "Test Binary",
		Version:             "v1.0.0",
		InstallPath:         installPath,
		InstallDirSubfolder: subfolder,
		DesktopPath:         desktopResult.DesktopPath,
		IconPath:            desktopResult.IconPath,
	}

	statePath := filepath.Join(stateDir, "test-binary.json")

	if err := writeState(statePath, state); err != nil {
		t.Fatal(err)
	}

	manager, err := NewManager(ManagerOptions{
		StateDir: stateDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	return binaryUninstallFixture{
		manager:       manager,
		installDir:    installDir,
		appInstallDir: appInstallDir,
		installPath:   installPath,
		statePath:     statePath,
		desktopPath:   desktopResult.DesktopPath,
		iconPath:      desktopResult.IconPath,
		userDataPath:  userDataPath,
	}
}

func assertBinaryUninstallMetadataRemoved(
	t *testing.T,
	fixture binaryUninstallFixture,
) {
	t.Helper()

	for _, path := range []string{
		fixture.installPath,
		fixture.statePath,
		fixture.desktopPath,
		fixture.iconPath,
	} {
		if path == "" {
			continue
		}

		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("expected %q to be removed, got %v", path, err)
		}
	}
}

func assertBinaryDirectoryExists(t *testing.T, path string) {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected directory %q to exist: %v", path, err)
	}

	if !info.IsDir() {
		t.Errorf("expected %q to be a directory", path)
	}
}

func assertBinaryDirectoryRemoved(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("expected directory %q to be removed, got %v", path, err)
	}
}

func TestUninstallRemovesBinaryAndState(t *testing.T) {
	fixture := newBinaryUninstallFixture(t, false, false)

	removed, err := fixture.manager.Uninstall("test-binary")
	if err != nil {
		t.Fatalf("Uninstall(): %v", err)
	}

	if removed == nil {
		t.Fatal("Uninstall() returned nil result")
	}

	if removed.ID != "test-binary" {
		t.Errorf("removed ID = %q, want test-binary", removed.ID)
	}

	assertBinaryUninstallMetadataRemoved(t, fixture)
	assertBinaryDirectoryExists(t, fixture.installDir)
}

func TestUninstallRemovesEmptyInstallSubfolder(t *testing.T) {
	fixture := newBinaryUninstallFixture(t, true, false)

	removed, err := fixture.manager.Uninstall("test-binary")
	if err != nil {
		t.Fatalf("Uninstall(): %v", err)
	}

	if removed == nil {
		t.Fatal("Uninstall() returned nil result")
	}

	if removed.ID != "test-binary" {
		t.Errorf("removed ID = %q, want test-binary", removed.ID)
	}

	assertBinaryUninstallMetadataRemoved(t, fixture)
	assertBinaryDirectoryRemoved(t, fixture.appInstallDir)
	assertBinaryDirectoryExists(t, fixture.installDir)
}

func TestUninstallPreservesNonEmptyInstallSubfolder(t *testing.T) {
	fixture := newBinaryUninstallFixture(t, true, true)

	removed, err := fixture.manager.Uninstall("test-binary")
	if err != nil {
		t.Fatalf("Uninstall(): %v", err)
	}

	if removed == nil {
		t.Fatal("Uninstall() returned nil result")
	}

	if removed.ID != "test-binary" {
		t.Errorf("removed ID = %q, want test-binary", removed.ID)
	}

	assertBinaryUninstallMetadataRemoved(t, fixture)

	if _, err := os.Stat(fixture.userDataPath); err != nil {
		t.Errorf("expected user data to remain, got %v", err)
	}

	assertBinaryDirectoryExists(t, fixture.appInstallDir)
	assertBinaryDirectoryExists(t, fixture.installDir)
}
