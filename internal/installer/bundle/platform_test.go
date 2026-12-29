package bundle

import (
	"testing"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
)

func TestValidateBundleHost(t *testing.T) {
	tests := []struct {
		goos    string
		goarch  string
		wantErr bool
	}{
		{"linux", "amd64", false},
		{"linux", "arm64", false},
		{"linux", "arm", false},
		{"linux", "riscv64", false},
		{"darwin", "amd64", false},
		{"darwin", "arm64", false},
		{"windows", "amd64", false},
		{"windows", "arm64", false},
		{"android", "arm64", false},
		{"windows", "riscv64", true},
		{"android", "amd64", true},
		{"freebsd", "amd64", true},
	}

	for _, tt := range tests {
		t.Run(tt.goos+"/"+tt.goarch, func(t *testing.T) {
			err := validateBundleHost(tt.goos, tt.goarch)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"validateBundleHost() error = %v, wantErr %v",
					err,
					tt.wantErr,
				)
			}
		})
	}
}

func TestDetectBundleAssetPlatform(t *testing.T) {
	tests := []struct {
		name   string
		want   string
		marked bool
		valid  bool
	}{
		{"app-linux-amd64.tar.gz", "linux", true, true},
		{"app-windows-amd64.zip", "windows", true, true},
		{"app-darwin-arm64.zip", "darwin", true, true},
		{"app-android-arm64.tar.gz", "android", true, true},
		{"app-termux-aarch64.tar.gz", "android", true, true},
		{"app-aarch64-linux-android.tar.gz", "android", true, true},
		{"app-amd64.zip", "", false, true},
		{"app-linux-windows-amd64.zip", "", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, marked, valid := detectBundleAssetPlatform(tt.name)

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

func TestSelectArchiveAssetForHost(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		goarch  string
		assets  []discovery.Asset
		want    string
		wantErr bool
	}{
		{
			name:   "Linux prefers Linux archive",
			goos:   "linux",
			goarch: "amd64",
			assets: []discovery.Asset{
				{Name: "app-windows-amd64.zip"},
				{Name: "app-linux-amd64.tar.gz"},
			},
			want: "app-linux-amd64.tar.gz",
		},
		{
			name:   "Windows selects ZIP",
			goos:   "windows",
			goarch: "amd64",
			assets: []discovery.Asset{
				{Name: "app-linux-amd64.tar.gz"},
				{Name: "app-windows-amd64.zip"},
			},
			want: "app-windows-amd64.zip",
		},
		{
			name:   "macOS selects Darwin archive",
			goos:   "darwin",
			goarch: "arm64",
			assets: []discovery.Asset{
				{Name: "app-linux-arm64.tar.gz"},
				{Name: "app-darwin-arm64.zip"},
			},
			want: "app-darwin-arm64.zip",
		},
		{
			name:   "Android selects Termux archive",
			goos:   "android",
			goarch: "arm64",
			assets: []discovery.Asset{
				{Name: "app-linux-arm64.tar.gz"},
				{Name: "app-android-aarch64.tar.gz"},
			},
			want: "app-android-aarch64.tar.gz",
		},
		{
			name:   "Android accepts NDK target triple",
			goos:   "android",
			goarch: "arm64",
			assets: []discovery.Asset{
				{Name: "app-aarch64-linux-android.tar.gz"},
			},
			want: "app-aarch64-linux-android.tar.gz",
		},
		{
			name:   "Generic archive fallback",
			goos:   "windows",
			goarch: "amd64",
			assets: []discovery.Asset{
				{Name: "app-amd64.zip"},
			},
			want: "app-amd64.zip",
		},
		{
			name:   "No compatible archives",
			goos:   "windows",
			goarch: "amd64",
			assets: []discovery.Asset{
				{Name: "app-linux-amd64.tar.gz"},
			},
			wantErr: true,
		},
		{
			name:   "Ambiguous generic archives",
			goos:   "linux",
			goarch: "amd64",
			assets: []discovery.Asset{
				{Name: "app-amd64.zip"},
				{Name: "app-amd64.tar.gz"},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectArchiveAssetForHost(
				tt.assets,
				"",
				"",
				tt.goos,
				tt.goarch,
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"selectArchiveAssetForHost() error = %v, wantErr %v",
					err,
					tt.wantErr,
				)
			}

			if err == nil && got.Name != tt.want {
				t.Errorf("selected %q, want %q", got.Name, tt.want)
			}
		})
	}
}

func TestSelectArchiveAssetExtendedFormats(t *testing.T) {
	tests := []struct {
		name  string
		goos  string
		arch  string
		asset string
	}{
		{
			name:  "Linux BZIP2",
			goos:  "linux",
			arch:  "amd64",
			asset: "app-linux-amd64.tar.bz2",
		},
		{
			name:  "Linux XZ",
			goos:  "linux",
			arch:  "amd64",
			asset: "app-linux-amd64.tar.xz",
		},
		{
			name:  "Linux Zstandard",
			goos:  "linux",
			arch:  "amd64",
			asset: "app-linux-amd64.tar.zst",
		},
		{
			name:  "Windows 7-Zip",
			goos:  "windows",
			arch:  "amd64",
			asset: "app-windows-amd64.7z",
		},
		{
			name:  "macOS XZ",
			goos:  "darwin",
			arch:  "arm64",
			asset: "app-darwin-arm64.txz",
		},
		{
			name:  "Termux Zstandard",
			goos:  "android",
			arch:  "arm64",
			asset: "app-termux-aarch64.tzst",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectArchiveAssetForHost(
				[]discovery.Asset{
					{Name: tt.asset},
				},
				"",
				"",
				tt.goos,
				tt.arch,
			)
			if err != nil {
				t.Fatalf("selectArchiveAssetForHost(): %v", err)
			}

			if got.Name != tt.asset {
				t.Errorf("selected %q, want %q", got.Name, tt.asset)
			}
		})
	}
}
