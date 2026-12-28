package appdirs

import (
	"path/filepath"
	"testing"
)

func TestDefaultBinaryInstallDirForOS(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	localAppData := filepath.Join(t.TempDir(), "local")
	prefix := filepath.Join(t.TempDir(), "termux", "usr")

	tests := []struct {
		name         string
		goos         string
		prefix       string
		localAppData string
		want         string
	}{
		{
			name: "Linux",
			goos: "linux",
			want: "~/.local/bin",
		},
		{
			name: "macOS",
			goos: "darwin",
			want: "~/.local/bin",
		},
		{
			name:         "Windows",
			goos:         "windows",
			localAppData: localAppData,
			want: filepath.Join(
				localAppData, "Programs", "pkgferry",
			),
		},
		{
			name:   "Termux",
			goos:   "android",
			prefix: prefix,
			want:   filepath.Join(prefix, "bin"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := defaultBinaryInstallDirForOS(
				tt.goos,
				tt.prefix,
				tt.localAppData,
				home,
			)

			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
