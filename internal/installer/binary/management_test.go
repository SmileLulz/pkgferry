package binary

import (
	"os"
	"path/filepath"
	"testing"

	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

func TestUninstallRemovesBinaryAndState(t *testing.T) {
	root := t.TempDir()

	stateDir := filepath.Join(root, "state")
	installDir := filepath.Join(root, "install")
	dataDir := filepath.Join(root, "data")

	t.Setenv("XDG_DATA_HOME", dataDir)

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatal(err)
	}

	installPath := filepath.Join(installDir, "test-binary")

	if err := os.WriteFile(installPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	desktopResult, err := desktopintegration.Install(
		desktopintegration.Options{
			ID:         "test-binary",
			Name:       "Test Binary",
			Executable: installPath,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	state := installState{
		ID:          "test-binary",
		Name:        "Test Binary",
		Version:     "v1.0.0",
		InstallPath: installPath,
		DesktopPath: desktopResult.DesktopPath,
		IconPath:    desktopResult.IconPath,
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

	removed, err := manager.Uninstall("test-binary")
	if err != nil {
		t.Fatalf("Uninstall(): %v", err)
	}

	if removed.ID != "test-binary" {
		t.Errorf("removed ID = %q, want test-binary", removed.ID)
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
