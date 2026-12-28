package cli

import (
	"testing"

	"github.com/SmileLulz/pkgferry/internal/installer/native"
)

func TestNativeRemovalCommandTermux(t *testing.T) {
	host := &native.Host{
		Distro:  "termux",
		Manager: "apt",
		Termux:  true,
	}

	got, err := nativeRemovalCommand(host, "example-package")
	if err != nil {
		t.Fatal(err)
	}

	want := "apt purge example-package"

	if got != want {
		t.Errorf("nativeRemovalCommand() = %q, want %q", got, want)
	}
}
