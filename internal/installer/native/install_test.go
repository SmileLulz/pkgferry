package native

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

type fakeRunner struct {
	installed           bool
	installedVersion    string
	packageArchitecture string
	commands            []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.commands = append(f.commands, name+" "+strings.Join(args, " "))

	switch name {
	case "dpkg-deb":
		arch := f.packageArchitecture

		if arch == "" {
			arch = expectedPackageArchitecture(FormatDEB, runtime.GOARCH)
		}

		return fmt.Appendf(
			nil,
			"Package: example-package\nVersion: 1.2.3\nArchitecture: %s\n",
			arch,
		), nil

	case "dpkg-query":
		if f.installed {
			return []byte("install ok installed\n" + f.installedVersion + "\n"), nil
		}

		return []byte("deinstall ok config-files\n1.0.0\n"), nil

	case "bsdtar":
		return []byte("pkgname = smilemplayer\n" + "pkgver = 2.9-1\n" + "arch = any\n"), nil

	case "pacman":
		if len(args) == 2 && args[0] == "-Q" && f.installed {
			return []byte(args[1] + " " + f.installedVersion + "\n"), nil
		}
	}

	return nil, fmt.Errorf("unexpected command: %s", name)
}

func TestReadArchPackageMetadata(t *testing.T) {
	runner := &fakeRunner{}
	manager := &Manager{runner: runner}

	metadata, err := manager.readPackageMetadata(
		context.Background(),
		&Host{Format: FormatArch, MetadataTool: "bsdtar"},
		"/tmp/smilemplayer-2.9-1-any.pkg.tar.zst",
	)
	if err != nil {
		t.Fatalf("readPackageMetadata(): %v", err)
	}

	if metadata.Name != "smilemplayer" {
		t.Errorf("Name = %q, want smilemplayer", metadata.Name)
	}

	if metadata.Version != "2.9-1" {
		t.Errorf("Version = %q, want 2.9-1", metadata.Version)
	}

	if metadata.Architecture != "any" {
		t.Errorf("Architecture = %q, want any", metadata.Architecture)
	}

	if len(runner.commands) != 1 ||
		runner.commands[0] != "bsdtar -xOf /tmp/smilemplayer-2.9-1-any.pkg.tar.zst .PKGINFO" {
		t.Fatalf("unexpected metadata command: %v", runner.commands)
	}
}

func TestQueryInstalledArchVersion(t *testing.T) {
	runner := &fakeRunner{
		installed:        true,
		installedVersion: "2.9-1",
	}

	manager := &Manager{runner: runner}

	version, installed, err := manager.queryInstalled(
		context.Background(),
		&Host{Format: FormatArch, QueryTool: "pacman"},
		"smilemplayer",
	)
	if err != nil {
		t.Fatalf("queryInstalled(): %v", err)
	}

	if !installed {
		t.Fatal("expected package to be installed")
	}

	if version != "2.9-1" {
		t.Errorf("version = %q, want 2.9-1", version)
	}

	if len(runner.commands) != 1 || runner.commands[0] != "pacman -Q smilemplayer" {
		t.Fatalf("unexpected query command: %v", runner.commands)
	}
}

func (f *fakeRunner) RunInteractive(_ context.Context, name string, args ...string) error {
	f.commands = append(f.commands, name+" "+strings.Join(args, " "))

	if len(args) == 0 {
		return fmt.Errorf("missing command")
	}

	command := name
	commandArgs := args

	if name == "sudo" || name == "doas" {
		command = args[0]
		commandArgs = args[1:]
	}

	switch {
	case command == "apt" && len(commandArgs) >= 2 && commandArgs[0] == "install":
		f.installed = true
		f.installedVersion = "1.2.3"

	case command == "apt" && len(commandArgs) >= 2 && commandArgs[0] == "purge":
		f.installed = false
	}

	return nil
}

func testNativeServer(t *testing.T) *httptest.Server {
	return testNativeServerForArchitecture(t, runtime.GOARCH)
}

func testNativeServerForArchitecture(
	t *testing.T,
	architecture string,
) *httptest.Server {
	t.Helper()

	assetName := fmt.Sprintf(
		"example_1.2.3_%s.deb",
		architecture,
	)

	return httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/releases/latest":
				fmt.Fprintf(w, `
                    <html>
                        <h1>v1.2.3</h1>
                        <a href="/%s">%s</a>
                    </html>
                `, assetName, assetName)

			case "/" + assetName:
				_, _ = w.Write([]byte("fake deb archive"))

			default:
				http.NotFound(w, r)
			}
		},
	))
}

func testNativeManager(t *testing.T, runner *fakeRunner, client *http.Client) *Manager {
	t.Helper()

	manager, err := NewManager(ManagerOptions{
		Client:          client,
		PackageFormat:   FormatDEB,
		Runner:          runner,
		PrivilegeHelper: "sudo",
		Host: &Host{
			Distro:       "test",
			Format:       FormatDEB,
			Manager:      "apt",
			MetadataTool: "dpkg-deb",
			QueryTool:    "dpkg-query",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	return manager
}

func TestInstallNativePackage(t *testing.T) {
	server := testNativeServer(t)
	defer server.Close()

	runner := &fakeRunner{}

	manager := testNativeManager(t, runner, server.Client())

	result, err := manager.Install(context.Background(), Request{
		ID:         "example",
		Name:       "Example Application",
		ReleaseURL: server.URL + "/releases/latest",
	})
	if err != nil {
		t.Fatalf("Install(): %v", err)
	}

	if result.Action != "installed" {
		t.Errorf("Action = %q, want installed", result.Action)
	}

	if result.PackageName != "example-package" {
		t.Errorf("PackageName = %q, want example-package", result.PackageName)
	}

	if result.PackageFormat != FormatDEB {
		t.Errorf("PackageFormat = %q, want deb", result.PackageFormat)
	}

	if !runner.installed {
		t.Fatal("package manager was not invoked")
	}
}

func TestInstallSkipsAlreadyInstalledVersion(t *testing.T) {
	server := testNativeServer(t)
	defer server.Close()

	runner := &fakeRunner{
		installed:        true,
		installedVersion: "1.2.3",
	}

	manager := testNativeManager(t, runner, server.Client())

	result, err := manager.Install(context.Background(), Request{
		ID:         "example",
		Name:       "Example Application",
		ReleaseURL: server.URL + "/releases/latest",
	})
	if err != nil {
		t.Fatalf("Install(): %v", err)
	}

	if result.Action != "up-to-date" {
		t.Errorf("Action = %q, want up-to-date", result.Action)
	}

	for _, command := range runner.commands {
		if strings.Contains(command, " install ") {
			t.Errorf("unexpected reinstall command: %s", command)
		}
	}
}

func TestInstallUpdatesExistingPackage(t *testing.T) {
	server := testNativeServer(t)
	defer server.Close()

	runner := &fakeRunner{
		installed:        true,
		installedVersion: "1.0.0",
	}

	manager := testNativeManager(t, runner, server.Client())

	result, err := manager.Install(context.Background(), Request{
		ID:         "example",
		Name:       "Example Application",
		ReleaseURL: server.URL + "/releases/latest",
	})
	if err != nil {
		t.Fatalf("Install(): %v", err)
	}

	if result.Action != "updated" {
		t.Errorf("Action = %q, want updated", result.Action)
	}

	if runner.installedVersion != "1.2.3" {
		t.Errorf("installed version = %q, want 1.2.3", runner.installedVersion)
	}
}

func TestInstallTermuxPackageWithoutPrivilegeEscalation(t *testing.T) {
	server := testNativeServerForArchitecture(t, "aarch64")
	defer server.Close()

	runner := &fakeRunner{
		packageArchitecture: "aarch64",
	}

	manager, err := NewManager(ManagerOptions{
		Client:          server.Client(),
		PackageFormat:   FormatDEB,
		Runner:          runner,
		PrivilegeHelper: "sudo",
		Host: &Host{
			Distro:       "termux",
			Format:       FormatDEB,
			Manager:      "apt",
			MetadataTool: "dpkg-deb",
			QueryTool:    "dpkg-query",
			Termux:       true,
			Architecture: "aarch64",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := manager.Install(context.Background(), Request{
		ID:         "example",
		Name:       "Example Application",
		ReleaseURL: server.URL + "/releases/latest",
	})
	if err != nil {
		t.Fatalf("Install(): %v", err)
	}

	if result.Action != "installed" {
		t.Errorf("Action = %q, want installed", result.Action)
	}

	if result.PackageFormat != FormatDEB {
		t.Errorf("PackageFormat = %q, want deb", result.PackageFormat)
	}

	if result.PackageManager != "apt" {
		t.Errorf("PackageManager = %q, want apt", result.PackageManager)
	}

	if !runner.installed {
		t.Fatal("Termux package manager was not invoked")
	}

	var foundInstall bool

	for _, command := range runner.commands {
		if strings.HasPrefix(command, "apt install ") {
			foundInstall = true
		}

		if strings.HasPrefix(command, "sudo ") ||
			strings.HasPrefix(command, "doas ") {
			t.Errorf("unexpected privilege escalation: %s", command)
		}
	}

	if !foundInstall {
		t.Errorf("expected direct apt installation, got commands: %v", runner.commands)
	}
}
