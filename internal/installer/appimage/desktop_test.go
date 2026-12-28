package appimage

import "testing"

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
