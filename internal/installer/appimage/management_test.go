package appimage

import (
	"os"
	"path/filepath"
	"testing"

	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

func TestUninstallRemovesAppImageAndState(t *testing.T) {
	root := t.TempDir()

	stateDir := filepath.Join(root, "state")
	installDir := filepath.Join(root, "install")
	dataDir := filepath.Join(root, "data")

	t.Setenv("XDG_DATA_HOME", dataDir)

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}

	installPath := filepath.Join(installDir, "test-app.AppImage")

	if err := os.WriteFile(installPath, []byte("test AppImage"), 0o755); err != nil {
		t.Fatal(err)
	}

	desktopResult, err := desktopintegration.Install(
		desktopintegration.Options{
			ID:         "test-app",
			Name:       "Test App",
			Executable: installPath,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	state := installState{
		ID:          "test-app",
		Name:        "Test App",
		Version:     "v1.0.0",
		InstallPath: installPath,
		DesktopPath: desktopResult.DesktopPath,
		IconPath:    desktopResult.IconPath,
	}

	statePath := filepath.Join(stateDir, "test-app.json")

	if err := writeState(statePath, state); err != nil {
		t.Fatal(err)
	}

	manager, err := NewManager(ManagerOptions{
		StateDir: stateDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	removed, err := manager.Uninstall("test-app")
	if err != nil {
		t.Fatalf("Uninstall(): %v", err)
	}

	if removed.ID != "test-app" {
		t.Errorf("removed ID = %q, want test-app", removed.ID)
	}

	for _, path := range []string{
		installPath,
		statePath,
		desktopResult.DesktopPath,
	} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("expected %q to be removed, got %v", path, err)
		}
	}
}
