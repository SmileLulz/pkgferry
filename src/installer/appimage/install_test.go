package appimage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInstallAndSkipUnchangedRelease(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	binary, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}

	var downloads atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/releases/latest":
				fmt.Fprint(w, `
                    <h1>v1.0.0</h1>
                    <a href="/releases/download/v1.0.0/test-x86_64.AppImage">
                        AppImage x86_64
                    </a>
                `)

			case strings.HasSuffix(r.URL.Path, ".AppImage"):
				downloads.Add(1)
				_, _ = w.Write(binary)

			default:
				http.NotFound(w, r)
			}
		},
	))
	defer server.Close()

	installDir := filepath.Join(t.TempDir(), "Applications")
	stateDir := filepath.Join(t.TempDir(), "state")

	manager, err := NewManager(ManagerOptions{
		Client:   server.Client(),
		StateDir: stateDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	request := Request{
		ID:         "test-app",
		Name:       "Test App",
		ReleaseURL: server.URL + "/releases/latest",
		InstallDir: installDir,
	}

	first, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("first Install() error: %v", err)
	}

	if first.Action != "installed" {
		t.Fatalf("action = %q, want installed", first.Action)
	}

	if _, err := os.Stat(first.Path); err != nil {
		t.Fatalf("installed AppImage missing: %v", err)
	}

	second, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("second Install() error: %v", err)
	}

	if second.Action != "up-to-date" {
		t.Fatalf("action = %q, want up-to-date", second.Action)
	}

	if got := downloads.Load(); got != 1 {
		t.Errorf("downloads = %d, want 1", got)
	}

	statePath := filepath.Join(stateDir, "test-app.json")

	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("installation state missing: %v", err)
	}
}
