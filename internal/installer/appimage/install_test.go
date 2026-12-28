package appimage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func createTestAppImage(t *testing.T) string {
	t.Helper()

	if runtime.GOOS != "linux" {
		t.Skip("Linux-only test")
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}

	if len(data) < 64 || string(data[:4]) != "\x7fELF" {
		t.Fatal("test executable is not ELF")
	}

	copy(data[8:11], []byte{'A', 'I', 0x02})

	path := filepath.Join(t.TempDir(), "test.AppImage")

	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestInstallAndSkipUnchangedRelease(t *testing.T) {
	testImage := createTestAppImage(t)

	imageData, err := os.ReadFile(testImage)
	if err != nil {
		t.Fatal(err)
	}

	assetName := "test-" + runtime.GOARCH + ".AppImage"

	var downloads atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/releases/latest":
				fmt.Fprintf(w, `
			        <html>
			            <h1>v1.0.0</h1>
			            <a href="/download/%s">%s</a>
			        </html>
			    `, assetName, assetName)

			case "/download/" + assetName:
				downloads.Add(1)
				_, _ = w.Write(imageData)

			default:
				http.NotFound(w, r)
			}
		},
	))
	defer server.Close()

	installDir := filepath.Join(t.TempDir(), "Applications")
	stateDir := filepath.Join(t.TempDir(), "state")
	dataDir := filepath.Join(t.TempDir(), "desktop-data")

	t.Setenv("XDG_DATA_HOME", dataDir)

	manager, err := NewManager(ManagerOptions{
		Client:   server.Client(),
		StateDir: stateDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	request := Request{
		ID:                 "test-app",
		Name:               "Test App",
		ReleaseURL:         server.URL + "/releases/latest",
		InstallDir:         installDir,
		DesktopIntegration: true,
	}

	first, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("first Install(): %v", err)
	}

	if first.Action != "installed" {
		t.Errorf("action = %q, want installed", first.Action)
	}

	if _, err := os.Stat(first.Path); err != nil {
		t.Fatalf("installed AppImage missing: %v", err)
	}

	desktopPath := filepath.Join(dataDir, "applications", "test-app.desktop")

	if _, err := os.Stat(desktopPath); err != nil {
		t.Fatalf("desktop launcher missing: %v", err)
	}

	second, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("second Install(): %v", err)
	}

	if second.Action != "up-to-date" {
		t.Errorf("action = %q, want up-to-date", second.Action)
	}

	if got := downloads.Load(); got != 1 {
		t.Errorf("downloads = %d, want 1", got)
	}

	if _, err := os.Stat(desktopPath); err != nil {
		t.Fatalf("desktop launcher missing after second install: %v", err)
	}

	statePath := filepath.Join(stateDir, "test-app.json")

	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("installation state missing: %v", err)
	}
}

func TestSafeInstallFolderName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Ente Auth", "Ente Auth"},
		{"GitFourchette", "GitFourchette"},
		{"../outside", "-outside"},
		{"", "test-app"},
		{"..", "test-app"},
	}

	for _, test := range tests {
		got := safeInstallFolderName(test.input, "test-app")

		if got != test.want {
			t.Errorf(
				"safeInstallFolderName(%q) = %q, want %q",
				test.input,
				got,
				test.want,
			)
		}

		if strings.Contains(got, "/") ||
			strings.Contains(got, `\`) ||
			got == "." ||
			got == ".." {
			t.Errorf("unsafe application folder name: %q", got)
		}
	}
}
