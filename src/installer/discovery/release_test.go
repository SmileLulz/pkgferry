package discovery

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveCollectsGenericAssets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
				<html>
					<h1>v1.2.3</h1>
					<a href="/releases/download/v1.2.3/tool-linux-amd64">
						tool-linux-amd64
					</a>
					<a href="/releases/download/v1.2.3/tool-linux-aarch64">
						tool-linux-aarch64
					</a>
					<a href="/releases/download/v1.2.3/tool.deb">
						tool.deb
					</a>
					<a href="/releases/download/v1.2.3/SHA256SUMS">
						SHA256SUMS
					</a>
				</html>
			`)
		},
	))
	defer server.Close()

	source := NewSource(server.Client())

	release, err := source.Resolve(
		context.Background(),
		Options{ReleaseURL: server.URL + "/releases/latest"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if release.Version != "v1.2.3" {
		t.Errorf("version = %q, want v1.2.3", release.Version)
	}

	if len(release.Assets) != 3 {
		t.Errorf("assets = %d, want 3", len(release.Assets))
	}

	if len(release.Checksums) != 1 {
		t.Errorf("checksums = %d, want 1", len(release.Checksums))
	}

	var foundBinary, foundDeb bool

	for _, asset := range release.Assets {
		foundBinary = foundBinary || strings.Contains(asset.Name, "tool-linux-amd64")
		foundDeb = foundDeb || strings.HasSuffix(asset.Name, ".deb")
	}

	if !foundBinary || !foundDeb {
		t.Errorf("generic asset collection missed expected assets: %+v", release.Assets)
	}
}

func TestResolveSelectsReleaseTag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/owner/repo/releases":
				fmt.Fprint(w, `
					<a href="/owner/repo/releases/tag/cli-v2.0.0">
						cli-v2.0.0
					</a>
					<a href="/owner/repo/releases/tag/gui-v4.0.0">
						gui-v4.0.0
					</a>
				`)
			case "/owner/repo/releases/tag/cli-v2.0.0":
				fmt.Fprint(w, `
					<h1>cli-v2.0.0</h1>
					<a href="/releases/download/cli-v2.0.0/tool-linux-amd64">
						tool-linux-amd64
					</a>
				`)
			default:
				http.NotFound(w, r)
			}
		},
	))
	defer server.Close()

	source := NewSource(server.Client())

	release, err := source.Resolve(
		context.Background(),
		Options{
			ReleaseURL:      server.URL + "/owner/repo/releases",
			ReleaseTagRegex: `^cli-v[0-9]+\.[0-9]+\.[0-9]+$`,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if release.Version != "cli-v2.0.0" {
		t.Errorf("version = %q, want cli-v2.0.0", release.Version)
	}

	if !strings.Contains(release.PageURL, "cli-v2.0.0") {
		t.Errorf("wrong release page: %s", release.PageURL)
	}
}

func TestSelectArchitecture(t *testing.T) {
	assets := []Asset{
		{Name: "tool-linux-amd64"},
		{Name: "tool-linux-aarch64"},
	}

	selected, err := SelectArchitecture(assets, "arm64", "binary")
	if err != nil {
		t.Fatal(err)
	}

	if selected.Name != "tool-linux-aarch64" {
		t.Errorf("selected %q, want tool-linux-aarch64", selected.Name)
	}
}
