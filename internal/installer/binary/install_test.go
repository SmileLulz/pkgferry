package binary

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

func TestInstallAndSkipUnchangedRelease(t *testing.T) {
	if err := validateBinaryHost(runtime.GOOS, runtime.GOARCH); err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	binaryData, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}

	assetName := "test-" + runtime.GOOS + "-" + runtime.GOARCH

	if runtime.GOOS == "windows" {
		assetName += ".exe"
	}

	var downloads atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/releases/latest":
				fmt.Fprintf(w, `
					<html>
						<h1>v1.0.0</h1>
						<a href="/releases/download/v1.0.0/%s">%s</a>
					</html>
				`, assetName, assetName)

			case "/releases/download/v1.0.0/" + assetName:
				downloads.Add(1)
				_, _ = w.Write(binaryData)

			default:
				http.NotFound(w, r)
			}
		},
	))
	defer server.Close()

	installDir := filepath.Join(t.TempDir(), "bin")
	stateDir := filepath.Join(t.TempDir(), "state")

	manager, err := NewManager(ManagerOptions{
		Client:   server.Client(),
		StateDir: stateDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	request := Request{
		ID:         "test-binary",
		Name:       "Test Binary",
		ReleaseURL: server.URL + "/releases/latest",
		InstallDir: installDir,
	}

	first, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("first Install(): %v", err)
	}

	if first.Action != "installed" {
		t.Errorf("first action = %q, want installed", first.Action)
	}

	info, err := os.Stat(first.Path)
	if err != nil {
		t.Fatalf("installed binary missing: %v", err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		t.Error("installed binary is not executable")
	}

	if runtime.GOOS == "windows" &&
		!strings.EqualFold(filepath.Ext(first.Path), ".exe") {
		t.Errorf("Windows binary should have .exe extension, got %q", first.Path)
	}

	second, err := manager.Install(context.Background(), request)
	if err != nil {
		t.Fatalf("second Install(): %v", err)
	}

	if second.Action != "up-to-date" {
		t.Errorf("second action = %q, want up-to-date", second.Action)
	}

	if got := downloads.Load(); got != 1 {
		t.Errorf("downloads = %d, want 1", got)
	}

	statePath := filepath.Join(stateDir, "test-binary.json")

	if _, err := os.Stat(statePath); err != nil {
		t.Fatalf("installation state missing: %v", err)
	}
}

func TestValidateBinaryRejectsWrongArchitecture(t *testing.T) {
	if err := validateBinaryHost(runtime.GOOS, runtime.GOARCH); err != nil {
		t.Skipf("unsupported test platform: %v", err)
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	wrongArch := "amd64"

	if runtime.GOARCH == "amd64" {
		wrongArch = "arm64"
	}

	err = validateBinary(executable, wrongArch, false)

	if err == nil {
		t.Fatal("expected binary validation to fail")
	}

	if !strings.Contains(err.Error(), "architecture") &&
		!strings.Contains(err.Error(), "unsupported") &&
		!strings.Contains(err.Error(), "not supported") {
		t.Fatalf("expected architecture validation error, got %v", err)
	}
}

func TestValidateBinaryName(t *testing.T) {
	tests := []struct {
		name    string
		wantErr bool
	}{
		{name: "example", wantErr: false},
		{name: "my-tool", wantErr: false},
		{name: "../outside", wantErr: true},
		{name: "/tmp/outside", wantErr: true},
		{name: "..", wantErr: true},
		{name: "", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateBinaryName(test.name)

			if (err != nil) != test.wantErr {
				t.Fatalf(
					"validateBinaryName(%q) error = %v",
					test.name,
					err,
				)
			}
		})
	}
}
