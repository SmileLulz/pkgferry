package installer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadInstalledApplications(t *testing.T) {
	stateDir := t.TempDir()

	firstPath := filepath.Join(t.TempDir(), "first.AppImage")
	secondPath := filepath.Join(t.TempDir(), "second.AppImage")

	tests := []struct {
		id   string
		name string
		path string
	}{
		{
			id:   "first",
			name: "Zulu App",
			path: firstPath,
		},
		{
			id:   "second",
			name: "Alpha App",
			path: secondPath,
		},
	}

	for _, test := range tests {
		content, err := json.Marshal(struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Version     string `json:"version"`
			InstallPath string `json:"install_path"`
		}{
			ID:          test.id,
			Name:        test.name,
			Version:     "v1.0.0",
			InstallPath: test.path,
		})
		if err != nil {
			t.Fatal(err)
		}

		statePath := filepath.Join(stateDir, test.id+".json")

		if err := os.WriteFile(statePath, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	applications, err := ReadInstalledApplications(stateDir, AppImage)
	if err != nil {
		t.Fatal(err)
	}

	if len(applications) != 2 {
		t.Fatalf("got %d applications, want 2", len(applications))
	}

	if applications[0].Name != "Alpha App" {
		t.Errorf("first application = %q, want Alpha App", applications[0].Name)
	}

	if applications[1].Name != "Zulu App" {
		t.Errorf("second application = %q, want Zulu App", applications[1].Name)
	}

	for _, application := range applications {
		if application.Backend != AppImage {
			t.Errorf("backend = %q, want appimage", application.Backend)
		}
	}
}

func TestReadInstalledApplicationsMissingDirectory(t *testing.T) {
	applications, err := ReadInstalledApplications(filepath.Join(t.TempDir(), "missing"), Binary)
	if err != nil {
		t.Fatal(err)
	}

	if len(applications) != 0 {
		t.Fatalf("got %d applications, want 0", len(applications))
	}
}

func TestReadInstalledApplicationsRejectsIDMismatch(t *testing.T) {
	stateDir := t.TempDir()

	data := []byte(`{
		"id": "different",
		"name": "Example",
		"version": "1.0",
		"install_path": "/tmp/example"
	}`)

	if err := os.WriteFile(filepath.Join(stateDir, "example.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := ReadInstalledApplications(stateDir, Binary)
	if err == nil {
		t.Fatal("expected state ID mismatch error")
	}
}
