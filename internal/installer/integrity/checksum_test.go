package integrity

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func testDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func TestParseSHA256GNUFormat(t *testing.T) {
	digest := testDigest("test")
	data := []byte(digest + "  ente-auth.AppImage\n")

	got, err := ParseSHA256(data, "ente-auth.AppImage")
	if err != nil {
		t.Fatal(err)
	}

	if got != digest {
		t.Errorf("got %s, want %s", got, digest)
	}
}

func TestParseSHA256BSDFormat(t *testing.T) {
	digest := testDigest("test")
	data := []byte("SHA256 (ente-auth.AppImage) = " + digest + "\n")

	got, err := ParseSHA256(data, "ente-auth.AppImage")
	if err != nil {
		t.Fatal(err)
	}

	if got != digest {
		t.Errorf("got %s, want %s", got, digest)
	}
}

func TestParseSHA256WithoutFilename(t *testing.T) {
	digest := testDigest("test")

	got, err := ParseSHA256([]byte(digest+"\n"), "application.AppImage")
	if err != nil {
		t.Fatal(err)
	}

	if got != digest {
		t.Errorf("got %s, want %s", got, digest)
	}
}

func TestParseSHA256AmbiguousEntries(t *testing.T) {
	data := []byte(
		testDigest("first") + "  first.AppImage\n" +
			testDigest("second") + "  second.AppImage\n",
	)

	_, err := ParseSHA256(data, "missing.AppImage")
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
}

func TestParseSHA256RejectsInvalidData(t *testing.T) {
	_, err := ParseSHA256([]byte("not a checksum\n"), "application.AppImage")

	if err == nil {
		t.Fatal("expected invalid checksum error")
	}
}

func TestValidateURL(t *testing.T) {
	tests := []struct {
		url     string
		wantErr bool
	}{
		{"https://example.com/checksum", false},
		{"http://example.com/checksum", true},
		{"http://127.0.0.1:8080/checksum", false},
		{"http://localhost:8080/checksum", false},
		{"file:///etc/passwd", true},
		{"https://user:pass@example.com/file", true},
	}

	for _, test := range tests {
		t.Run(test.url, func(t *testing.T) {
			_, err := ValidateURL(test.url)

			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateURL() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
