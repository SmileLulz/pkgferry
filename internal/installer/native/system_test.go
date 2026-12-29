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

func TestParseDEBPackageMetadata(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		want    packageMetadata
		wantErr bool
	}{
		{
			name: "Termux labelled metadata",
			output: `Package: example-package
Version: 1.2.3
Architecture: aarch64
`,
			want: packageMetadata{
				Name:         "example-package",
				Version:      "1.2.3",
				Architecture: "aarch64",
			},
		},
		{
			name: "Debian labelled metadata",
			output: `Package: example-package
Version: 1.2.3-1
Architecture: arm64
`,
			want: packageMetadata{
				Name:         "example-package",
				Version:      "1.2.3-1",
				Architecture: "arm64",
			},
		},
		{
			name:   "Legacy three-value output",
			output: "example-package\n1.2.3\naarch64\n",
			want: packageMetadata{
				Name:         "example-package",
				Version:      "1.2.3",
				Architecture: "aarch64",
			},
		},
		{
			name: "Missing architecture",
			output: `Package: example-package
Version: 1.2.3
`,
			wantErr: true,
		},
		{
			name: "Duplicate field",
			output: `Package: example-package
Package: another-package
Version: 1.2.3
Architecture: aarch64
`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseDEBPackageMetadata(tt.output)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"parseDEBPackageMetadata() error = %v, wantErr %v",
					err,
					tt.wantErr,
				)
			}

			if err != nil {
				return
			}

			if *got != tt.want {
				t.Errorf("got %+v, want %+v", *got, tt.want)
			}
		})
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

func TestNewTermuxHost(t *testing.T) {
	tests := []struct {
		name         string
		format       Format
		architecture string
		wantErr      bool
	}{
		{
			name:         "automatic DEB detection",
			format:       FormatAuto,
			architecture: "aarch64",
		},
		{
			name:         "explicit DEB",
			format:       FormatDEB,
			architecture: "aarch64",
		},
		{
			name:         "ARM",
			format:       FormatAuto,
			architecture: "arm",
		},
		{
			name:         "x86",
			format:       FormatAuto,
			architecture: "i686",
		},
		{
			name:         "x86_64",
			format:       FormatAuto,
			architecture: "x86_64",
		},
		{
			name:         "RPM is unsupported",
			format:       FormatRPM,
			architecture: "aarch64",
			wantErr:      true,
		},
		{
			name:         "Arch is unsupported",
			format:       FormatArch,
			architecture: "aarch64",
			wantErr:      true,
		},
		{
			name:         "unknown architecture",
			format:       FormatDEB,
			architecture: "riscv64",
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host, err := newTermuxHost(tt.format, tt.architecture)

			if (err != nil) != tt.wantErr {
				t.Fatalf("newTermuxHost() error = %v, wantErr %v", err, tt.wantErr)
			}

			if err != nil {
				return
			}

			if !host.Termux {
				t.Error("expected Termux host")
			}

			if host.Format != FormatDEB {
				t.Errorf("Format = %q, want deb", host.Format)
			}

			if host.Manager != "apt" {
				t.Errorf("Manager = %q, want apt", host.Manager)
			}

			if host.Architecture != tt.architecture {
				t.Errorf(
					"Architecture = %q, want %q",
					host.Architecture,
					tt.architecture,
				)
			}

			if host.MetadataTool != "dpkg-deb" {
				t.Errorf("MetadataTool = %q, want dpkg-deb", host.MetadataTool)
			}

			if host.QueryTool != "dpkg-query" {
				t.Errorf("QueryTool = %q, want dpkg-query", host.QueryTool)
			}
		})
	}
}

func TestPackageArchitectureMatchesForHost(t *testing.T) {
	termuxHost := &Host{
		Distro:       "termux",
		Format:       FormatDEB,
		Termux:       true,
		Architecture: "aarch64",
	}

	tests := []struct {
		name string
		pkg  string
		want bool
	}{
		{"matching Termux architecture", "aarch64", true},
		{"architecture-independent", "all", true},
		{"Debian ARM64 is not Termux AArch64", "arm64", false},
		{"wrong architecture", "x86_64", false},
		{"empty architecture", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := packageArchitectureMatchesForHost(
				termuxHost,
				"arm64",
				tt.pkg,
			)

			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
