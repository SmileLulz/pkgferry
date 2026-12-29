package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAndRemove(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	executable := filepath.Join(t.TempDir(), "example")

	if err := os.WriteFile(executable, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := installLinux(Options{
		ID:         "example",
		Name:       "Example App",
		Executable: executable,
		Metadata: Metadata{
			Comment:          "A useful application for Linux",
			Categories:       "Utility;",
			WorkingDirectory: filepath.Dir(executable),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if result.DesktopPath == "" {
		t.Fatal("desktop path is empty")
	}

	data, err := os.ReadFile(result.DesktopPath)
	if err != nil {
		t.Fatal(err)
	}

	content := string(data)

	for _, expected := range []string{
		"[Desktop Entry]",
		"Name=Example App",
		"Type=Application",
		"X-Pkgferry-Managed=true",
	} {
		if !strings.Contains(content, expected) {
			t.Errorf("desktop entry is missing %q", expected)
		}
	}

	if !strings.Contains(content, "Comment=A useful application for Linux\n") {
		t.Error("desktop entry is missing application description")
	}

	if !strings.Contains(content, "Path="+escapeDesktopValue(filepath.Dir(executable))+"\n") {
		t.Error("desktop entry is missing its working directory")
	}

	if err := removeLinux("example", result.DesktopPath, result.IconPath); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(result.DesktopPath); !os.IsNotExist(err) {
		t.Fatalf("desktop entry still exists: %v", err)
	}
}

func TestInstallWithIcon(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)

	executable := filepath.Join(t.TempDir(), "example")

	if err := os.WriteFile(executable, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	png := []byte{
		0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A,
	}

	result, err := installLinux(Options{
		ID:         "example",
		Name:       "Example",
		Executable: executable,
		Icon:       png,
	})
	if err != nil {
		t.Fatal(err)
	}

	if filepath.Ext(result.IconPath) != ".png" {
		t.Fatalf("unexpected icon path: %s", result.IconPath)
	}

	if _, err := os.Stat(result.IconPath); err != nil {
		t.Fatal(err)
	}

	if err := removeLinux("example", result.DesktopPath, result.IconPath); err != nil {
		t.Fatal(err)
	}
}

func TestValidateIconRejectsScriptSVG(t *testing.T) {
	data := []byte(`<svg><script>alert(1)</script></svg>`)

	if _, err := ValidateIcon(data); err == nil {
		t.Fatal("expected SVG validation error")
	}
}

func TestValidateIconRejectsExternalSVGReference(t *testing.T) {
	data := []byte(`<svg><image href="https://example.com/image.png"/></svg>`)

	if _, err := ValidateIcon(data); err == nil {
		t.Fatal("expected SVG validation error")
	}
}
