package version

import "testing"

func TestUserAgent(t *testing.T) {
	original := Version
	Version = "1.2.3"
	t.Cleanup(func() {
		Version = original
	})

	const want = "pkgferry/1.2.3"
	if got := UserAgent(); got != want {
		t.Errorf("UserAgent() = %q, want %q", got, want)
	}
}
