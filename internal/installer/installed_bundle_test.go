package installer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadInstalledApplicationsBundle(t *testing.T) {
	stateDir := t.TempDir()

	installPath := filepath.Join(t.TempDir(), "my-app")

	if err := os.MkdirAll(installPath, 0o755); err != nil {
		t.Fatal(err)
	}

	state := map[string]any{
		"id":           "my-app",
		"name":         "My Application",
		"version":      "1.0.0",
		"install_path": installPath,
	}

	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}

	statePath := filepath.Join(stateDir, "my-app.json")

	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	applications, err := ReadInstalledApplications(stateDir, Bundle)
	if err != nil {
		t.Fatalf("ReadInstalledApplications(): %v", err)
	}

	if len(applications) != 1 {
		t.Fatalf(
			"got %d applications, want 1",
			len(applications),
		)
	}

	if applications[0].Backend != Bundle {
		t.Errorf("Backend = %q, want %q", applications[0].Backend, Bundle)
	}

	if applications[0].ID != "my-app" {
		t.Errorf("ID = %q, want my-app", applications[0].ID)
	}

	if applications[0].Path != installPath {
		t.Errorf("Path = %q, want %q", applications[0].Path, installPath)
	}
}
