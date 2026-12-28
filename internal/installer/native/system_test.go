package native

import "testing"

func TestParseOSRelease(t *testing.T) {
	data := `
NAME="CachyOS"
ID=cachyos
ID_LIKE="arch"
VERSION_ID="rolling"
`

	values, err := parseOSRelease(data)
	if err != nil {
		t.Fatal(err)
	}

	if values["ID"] != "cachyos" {
		t.Errorf("ID = %q, want cachyos", values["ID"])
	}

	if values["ID_LIKE"] != "arch" {
		t.Errorf("ID_LIKE = %q, want arch", values["ID_LIKE"])
	}

	if values["NAME"] != "CachyOS" {
		t.Errorf("NAME = %q, want CachyOS", values["NAME"])
	}
}

func TestParseOSReleaseRejectsInvalidQuotedValue(t *testing.T) {
	_, err := parseOSRelease(`ID="unterminated`)
	if err == nil {
		t.Fatal("expected invalid quoted value error")
	}
}

func TestContainsAnyDistroIDs(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"arch", true},
		{"arch rolling", true},
		{"opensuse-tumbleweed", true},
		{"opensuse-leap", true},
		{"cachyos", true},
		{"ubuntu", false},
	}

	for _, test := range tests {
		got := containsAny(test.value, "arch", "cachyos", "opensuse")
		if got != test.want {
			t.Errorf("containsAny(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}

func TestPackageArchitectureMatches(t *testing.T) {
	tests := []struct {
		format Format
		host   string
		pkg    string
		want   bool
	}{
		{FormatDEB, "amd64", "amd64", true},
		{FormatDEB, "arm64", "arm64", true},
		{FormatDEB, "amd64", "arm64", false},
		{FormatDEB, "amd64", "all", true},

		{FormatRPM, "amd64", "x86_64", true},
		{FormatRPM, "arm64", "aarch64", true},
		{FormatRPM, "amd64", "aarch64", false},
		{FormatRPM, "amd64", "noarch", true},

		{FormatArch, "amd64", "x86_64", true},
		{FormatArch, "arm64", "aarch64", true},
		{FormatArch, "arm", "armv7h", true},
		{FormatArch, "amd64", "aarch64", false},
		{FormatArch, "amd64", "any", true},
	}

	for _, test := range tests {
		t.Run(string(test.format)+"/"+test.pkg, func(t *testing.T) {
			got := packageArchitectureMatches(test.format, test.host, test.pkg)

			if got != test.want {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
}
