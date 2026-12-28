package binary

import (
	"testing"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
)

func TestValidateBinaryHost(t *testing.T) {
	tests := []struct {
		goos    string
		goarch  string
		wantErr bool
	}{
		{"linux", "amd64", false},
		{"linux", "arm64", false},
		{"linux", "riscv64", false},
		{"windows", "amd64", false},
		{"windows", "arm64", false},
		{"darwin", "amd64", false},
		{"darwin", "arm64", false},
		{"android", "arm64", false},

		{"windows", "riscv64", true},
		{"android", "amd64", true},
		{"freebsd", "amd64", true},
	}

	for _, tt := range tests {
		t.Run(tt.goos+"/"+tt.goarch, func(t *testing.T) {
			err := validateBinaryHost(tt.goos, tt.goarch)

			if (err != nil) != tt.wantErr {
				t.Fatalf("validateBinaryHost() error = %v, wantErr %v",
					err, tt.wantErr)
			}
		})
	}
}

func TestNormalizeBinaryNameForOS(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		want    string
		wantErr bool
	}{
		{"pkgferry", "linux", "pkgferry", false},
		{"pkgferry", "android", "pkgferry", false},
		{"pkgferry", "windows", "pkgferry.exe", false},
		{"pkgferry.exe", "windows", "pkgferry.exe", false},
		{"pkgferry.EXE", "windows", "pkgferry.EXE", false},
		{"my tool", "windows", "my tool.exe", false},
		{"pkgferry.msi", "windows", "", true},
		{"CON", "windows", "", true},
		{"NUL.exe", "windows", "", true},
		{"bad?name", "windows", "", true},
		{"../outside", "windows", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.goos+"/"+tt.name, func(t *testing.T) {
			got, err := normalizeBinaryNameForOS(tt.name, tt.goos)

			if (err != nil) != tt.wantErr {
				t.Fatalf("normalizeBinaryNameForOS() error = %v, wantErr %v",
					err, tt.wantErr)
			}

			if err == nil && got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSelectBinaryAssetForOS(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		goarch  string
		assets  []discovery.Asset
		want    string
		wantErr bool
	}{
		{
			name:   "Android prefers Android asset",
			goos:   "android",
			goarch: "arm64",
			assets: []discovery.Asset{
				{Name: "tool-linux-arm64", Version: "v1.0.0"},
				{Name: "tool-android-arm64", Version: "v1.0.0"},
			},
			want: "tool-android-arm64",
		},
		{
			name:   "Windows accepts exe",
			goos:   "windows",
			goarch: "amd64",
			assets: []discovery.Asset{
				{Name: "tool-windows-amd64.exe", Version: "v1.0.0"},
				{Name: "tool-windows-amd64.msi", Version: "v1.0.0"},
			},
			want: "tool-windows-amd64.exe",
		},
		{
			name:   "Linux does not select exe",
			goos:   "linux",
			goarch: "amd64",
			assets: []discovery.Asset{
				{Name: "tool-windows-amd64.exe", Version: "v1.0.0"},
				{Name: "tool-linux-amd64", Version: "v1.0.0"},
			},
			want: "tool-linux-amd64",
		},
		{
			name:   "macOS selects Darwin asset",
			goos:   "darwin",
			goarch: "arm64",
			assets: []discovery.Asset{
				{Name: "tool-linux-arm64", Version: "v1.0.0"},
				{Name: "tool-darwin-arm64", Version: "v1.0.0"},
			},
			want: "tool-darwin-arm64",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectBinaryAssetForOS(
				tt.assets,
				"v1.0.0",
				"",
				tt.goos,
				tt.goarch,
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("selectBinaryAssetForOS() error = %v, wantErr %v",
					err, tt.wantErr)
			}

			if err == nil && got.Name != tt.want {
				t.Errorf("selected %q, want %q", got.Name, tt.want)
			}
		})
	}
}

func TestIsNonBinaryAssetForOS(t *testing.T) {
	tests := []struct {
		name string
		goos string
		want bool
	}{
		{"tool.exe", "windows", false},
		{"tool.exe", "linux", true},
		{"tool.exe", "android", true},
		{"tool.msi", "windows", true},
		{"tool.apk", "android", true},
		{"tool.tar.gz", "linux", true},
		{"tool-linux-arm64", "linux", false},
	}

	for _, tt := range tests {
		t.Run(tt.goos+"/"+tt.name, func(t *testing.T) {
			got := isNonBinaryAssetForOS(tt.name, tt.goos)

			if got != tt.want {
				t.Errorf("isNonBinaryAssetForOS() = %v, want %v",
					got, tt.want)
			}
		})
	}
}

func TestDetectAssetPlatform(t *testing.T) {
	tests := []struct {
		name   string
		want   string
		marked bool
		valid  bool
	}{
		{"tool-linux-amd64", "linux", true, true},
		{"tool-windows-amd64.exe", "windows", true, true},
		{"tool-darwin-arm64", "darwin", true, true},
		{"tool-android-arm64", "android", true, true},
		{"tool-aarch64-linux-android", "android", true, true},
		{"tool-x86_64-w64-mingw32.exe", "windows", true, true},
		{"tool-amd64", "", false, true},
		{"tool-linux-windows-amd64", "", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, marked, valid := detectAssetPlatform(tt.name)

			if got != tt.want ||
				marked != tt.marked ||
				valid != tt.valid {
				t.Errorf(
					"got (%q, %v, %v), want (%q, %v, %v)",
					got, marked, valid,
					tt.want, tt.marked, tt.valid,
				)
			}
		})
	}
}
