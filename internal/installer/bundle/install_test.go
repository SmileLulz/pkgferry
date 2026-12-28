package bundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SmileLulz/pkgferry/internal/installer"
)

func createBundleArchive(
	t *testing.T,
	files map[string]string,
) []byte {
	t.Helper()

	var buffer bytes.Buffer

	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)

	for name, contents := range files {
		mode := int64(0o644)

		if name == "bin/myapp" {
			mode = 0o755
		}

		header := &tar.Header{
			Name:     name,
			Mode:     mode,
			Size:     int64(len(contents)),
			Typeflag: tar.TypeReg,
		}

		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatal(err)
		}

		if _, err := tarWriter.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}

	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}

	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

func bundleAssetName() string {
	goos := runtime.GOOS
	goarch := runtime.GOARCH

	if goos == "android" {
		goarch = "arm64"
	}

	return fmt.Sprintf(
		"test-%s-%s.tar.gz",
		goos,
		goarch,
	)
}

func TestInstallUpdateListAndUninstallBundle(t *testing.T) {
	if err := validateBundleHost(runtime.GOOS, runtime.GOARCH); err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	assetName := bundleAssetName()

	archiveV1 := createBundleArchive(t, map[string]string{
		"bin/myapp":    "version one",
		"obsolete.txt": "old managed file",
	})

	archiveV2 := createBundleArchive(t, map[string]string{
		"bin/myapp":        "version two",
		"new-resource.txt": "new resource",
	})

	version := "v1.0.0"
	archiveData := archiveV1

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/releases/latest":
				fmt.Fprintf(w, `
					<html>
						<h1>%s</h1>
						<a href="/releases/download/%s/%s">%s</a>
					</html>
				`, version, version, assetName, assetName)

			case strings.HasPrefix(r.URL.Path, "/releases/download/"):
				_, _ = w.Write(archiveData)

			default:
				http.NotFound(w, r)
			}
		},
	))
	defer server.Close()

	root := t.TempDir()

	installDir := filepath.Join(root, "Applications")
	stateDir := filepath.Join(root, "state")

	manager, err := NewManager(ManagerOptions{
		Client:   server.Client(),
		StateDir: stateDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	request := Request{
		ID:         "test-app",
		Name:       "Test Application",
		ReleaseURL: server.URL + "/releases/latest",
		InstallDir: installDir,
		Entrypoint: "bin/myapp",
	}

	first, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("first Install(): %v", err)
	}

	if first.Action != "installed" {
		t.Errorf("Action = %q, want installed", first.Action)
	}

	expectedPath := filepath.Join(
		installDir,
		"test-app",
		"bin",
		"myapp",
	)

	if first.Path != expectedPath {
		t.Errorf("Path = %q, want %q", first.Path, expectedPath)
	}

	data, err := os.ReadFile(first.Path)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "version one" {
		t.Errorf("installed contents = %q, want version one", data)
	}

	userDataPath := filepath.Join(
		first.InstallDir,
		"user-data.txt",
	)

	if err := os.WriteFile(
		userDataPath,
		[]byte("important user data"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	version = "v2.0.0"
	archiveData = archiveV2

	second, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("second Install(): %v", err)
	}

	if second.Action != "updated" {
		t.Errorf("Action = %q, want updated", second.Action)
	}

	if second.Version != "v2.0.0" {
		t.Errorf("Version = %q, want v2.0.0", second.Version)
	}

	data, err = os.ReadFile(second.Path)
	if err != nil {
		t.Fatal(err)
	}

	if string(data) != "version two" {
		t.Errorf("updated contents = %q, want version two", data)
	}

	obsoletePath := filepath.Join(first.InstallDir, "obsolete.txt")

	if _, err := os.Stat(obsoletePath); !os.IsNotExist(err) {
		t.Errorf("expected obsolete managed file to be removed, got %v", err)
	}

	data, err = os.ReadFile(userDataPath)
	if err != nil {
		t.Fatalf("user data was lost during update: %v", err)
	}

	if string(data) != "important user data" {
		t.Errorf("user data changed: %q", data)
	}

	applications, err := manager.List()
	if err != nil {
		t.Fatalf("List(): %v", err)
	}

	if len(applications) != 1 {
		t.Fatalf("List() returned %d applications, want 1", len(applications))
	}

	if applications[0].Backend != installer.Bundle {
		t.Errorf(
			"Backend = %q, want %q",
			applications[0].Backend,
			installer.Bundle,
		)
	}

	if applications[0].ID != "test-app" {
		t.Errorf("ID = %q, want test-app", applications[0].ID)
	}

	removed, err := manager.Uninstall("test-app")
	if err != nil {
		t.Fatalf("Uninstall(): %v", err)
	}

	if removed.ID != "test-app" {
		t.Errorf("removed ID = %q, want test-app", removed.ID)
	}

	if _, err := os.Stat(second.Path); !os.IsNotExist(err) {
		t.Errorf("expected managed entrypoint to be removed, got %v", err)
	}

	if _, err := os.Stat(userDataPath); err != nil {
		t.Errorf("expected user data to survive uninstall: %v", err)
	}

	if info, err := os.Stat(first.InstallDir); err != nil || !info.IsDir() {
		t.Errorf("expected application directory to remain: %v", err)
	}

	if _, err := os.Stat(filepath.Join(stateDir, "test-app.json")); !os.IsNotExist(err) {
		t.Errorf("expected bundle state to be removed, got %v", err)
	}
}

func TestInstallRefusesUnmanagedExistingDirectory(t *testing.T) {
	if err := validateBundleHost(runtime.GOOS, runtime.GOARCH); err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	root := t.TempDir()
	installDir := filepath.Join(root, "Applications")

	existing := filepath.Join(installDir, "test-app")

	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}

	manager, err := NewManager(ManagerOptions{
		StateDir: filepath.Join(root, "state"),
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = manager.Install(context.Background(), Request{
		ID:         "test-app",
		Name:       "Test Application",
		ReleaseURL: "https://example.invalid/releases",
		InstallDir: installDir,
		Entrypoint: "bin/myapp",
	})

	if err == nil {
		t.Fatal("expected existing unmanaged installation directory to be rejected")
	}

	if !strings.Contains(err.Error(), "without pkgferry state") {
		t.Fatalf("unexpected error: %v", err)
	}
}
