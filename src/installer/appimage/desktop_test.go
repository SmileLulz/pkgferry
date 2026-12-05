package appimage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopMetadataParsing(t *testing.T) {
	input := []byte(`
[Desktop Entry]
Type=Application
Name=Example
Comment=Example application
GenericName=Example App
Categories=Utility;Network;
Terminal=false
Icon=example
Exec=example %U
`)

	result := parseDesktopMetadata(input)

	if result.Comment != "Example application" {
		t.Errorf("unexpected comment: %q", result.Comment)
	}

	if result.GenericName != "Example App" {
		t.Errorf("unexpected generic name: %q", result.GenericName)
	}

	if result.Categories != "Utility;Network;" {
		t.Errorf("unexpected categories: %q", result.Categories)
	}

	if result.Icon != "example" {
		t.Errorf("unexpected icon: %q", result.Icon)
	}

	if result.FieldCode != "%U" {
		t.Errorf("unexpected field code: %q", result.FieldCode)
	}

	if result.Terminal {
		t.Error("Terminal should be false")
	}
}

func TestDesktopFileGeneration(t *testing.T) {
	metadata := desktopMetadata{
		Categories: "Utility;",
		FieldCode:  "%U",
	}

	data := desktopFileContents(
		"Ente Auth",
		"/home/test/Applications/Ente Auth/ente-auth.AppImage",
		"ente-auth",
		metadata,
	)

	output := string(data)

	checks := []string{
		"[Desktop Entry]",
		"Type=Application",
		"Name=Ente Auth",
		`Exec="/home/test/Applications/Ente Auth/ente-auth.AppImage" %U`,
		"Icon=ente-auth",
		"X-Pkgferry-Managed=true",
	}

	for _, check := range checks {
		if !strings.Contains(output, check) {
			t.Errorf("desktop entry missing %q", check)
		}
	}
}

func TestDesktopExecEscaping(t *testing.T) {
	got := desktopExecArgument(`/home/test/My "$App"/app.AppImage`)

	want := `"/home/test/My \"\$App\"/app.AppImage"`

	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDesktopIntegrationCreatesLauncher(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	result, err := installDesktopIntegration(
		"ente-auth",
		"Ente Auth",
		"/home/test/Applications/ente-auth.AppImage",
		&preparedDesktop{
			Metadata: desktopMetadata{
				Categories: "Utility;",
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := filepath.Join(dataHome, "applications", "ente-auth.desktop")

	if result.DesktopPath != expected {
		t.Errorf("desktop path = %q, want %q", result.DesktopPath, expected)
	}

	data, err := os.ReadFile(expected)
	if err != nil {
		t.Fatalf("desktop launcher missing: %v", err)
	}

	if !strings.Contains(string(data), "Name=Ente Auth") {
		t.Error("launcher has incorrect application name")
	}

	if !strings.Contains(string(data), "Icon=application-x-executable") {
		t.Error("launcher should use fallback icon")
	}

	info, err := os.Stat(expected)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o644 {
		t.Errorf("permissions = %o, want 644", info.Mode().Perm())
	}
}

func TestDesktopIntegrationInstallsPNGIcon(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	png := []byte{
		0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A,
	}

	result, err := installDesktopIntegration(
		"test-app",
		"Test App",
		"/home/test/Applications/test-app.AppImage",
		&preparedDesktop{
			Metadata: desktopMetadata{
				Categories: "Utility;",
			},
			Icon:    png,
			IconExt: ".png",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := filepath.Join(
		dataHome,
		"icons",
		"hicolor",
		"256x256",
		"apps",
		"test-app.png",
	)

	if result.IconPath != expected {
		t.Errorf("icon path = %q, want %q", result.IconPath, expected)
	}

	if _, err := os.Stat(expected); err != nil {
		t.Fatalf("icon missing: %v", err)
	}
}

func TestSVGValidation(t *testing.T) {
	valid := []byte(`
<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64">
    <rect width="64" height="64" fill="#ffffff"/>
</svg>
`)

	if ext, err := validateIcon(valid); err != nil || ext != ".svg" {
		t.Fatalf("valid SVG rejected: ext=%q err=%v", ext, err)
	}

	invalid := []byte(`
<svg xmlns="http://www.w3.org/2000/svg">
    <script>alert(1)</script>
</svg>
`)

	if _, err := validateIcon(invalid); err == nil {
		t.Fatal("expected SVG script rejection")
	}
}

func TestRemoveOldManagedIcon(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	icon := filepath.Join(
		dataHome,
		"icons",
		"hicolor",
		"256x256",
		"apps",
		"test-app.png",
	)

	if err := os.MkdirAll(filepath.Dir(icon), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(icon, []byte("icon"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := removeOldManagedIcon(icon, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(icon); !os.IsNotExist(err) {
		t.Fatalf("icon was not removed: %v", err)
	}
}

func TestRemoveOldManagedIconRejectsExternalPath(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	outside := filepath.Join(t.TempDir(), "external.png")

	if err := os.WriteFile(outside, []byte("icon"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := removeOldManagedIcon(outside, "")
	if err == nil {
		t.Fatal("expected unmanaged path rejection")
	}

	if _, err := os.Stat(outside); err != nil {
		t.Fatal("external file should remain untouched")
	}
}
