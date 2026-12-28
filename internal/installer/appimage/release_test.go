package appimage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
)

func TestResolveSelectsCorrectArchitecture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
				<html>
					<h1>v1.2.3</h1>

					<a href="/releases/download/v1.2.3/app-x86_64.AppImage">
						app-x86_64.AppImage
					</a>

					<a href="/releases/download/v1.2.3/app-aarch64.AppImage">
						app-aarch64.AppImage
					</a>
				</html>
			`)
		},
	))
	defer server.Close()

	source := NewHTMLSource(server.Client())

	release, err := source.Resolve(
		context.Background(),
		server.URL+"/releases/latest",
		"",
		"amd64",
	)
	if err != nil {
		t.Fatal(err)
	}

	if release.Version != "v1.2.3" {
		t.Errorf("version = %q, want v1.2.3", release.Version)
	}

	if !strings.Contains(release.AssetURL, "x86_64") {
		t.Errorf("wrong asset selected: %s", release.AssetURL)
	}
}

func TestResolveFetchesDynamicReleaseFragment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/releases/latest":
				fmt.Fprint(w, `
					<html>
						<h1>v2.0.0</h1>
						<include-fragment
							src="/releases/expanded_assets/v2.0.0">
						</include-fragment>
					</html>
				`)

			case "/releases/expanded_assets/v2.0.0":
				fmt.Fprint(w, `
					<a href="/releases/download/v2.0.0/app-x86_64.AppImage">
						app-x86_64.AppImage
					</a>

					<a href="/releases/download/v2.0.0/SHA256SUMS">
						SHA256SUMS
					</a>
				`)

			default:
				http.NotFound(w, r)
			}
		},
	))
	defer server.Close()

	source := NewHTMLSource(server.Client())

	release, err := source.Resolve(
		context.Background(),
		server.URL+"/releases/latest",
		"",
		"amd64",
	)
	if err != nil {
		t.Fatal(err)
	}

	if release.Version != "v2.0.0" {
		t.Errorf("version = %q, want v2.0.0", release.Version)
	}

	if !strings.Contains(release.AssetURL, "app-x86_64.AppImage") {
		t.Errorf("wrong asset selected: %s", release.AssetURL)
	}

	if !strings.Contains(release.ChecksumURL, "SHA256SUMS") {
		t.Errorf("checksum URL was not discovered: %s", release.ChecksumURL)
	}
}

func TestResolveRejectsUnsupportedArchitecture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
				<a href="/app-x86_64.AppImage">
					app-x86_64.AppImage
				</a>
			`)
		},
	))
	defer server.Close()

	source := NewHTMLSource(server.Client())

	_, err := source.Resolve(
		context.Background(),
		server.URL+"/releases",
		"",
		"arm64",
	)

	if err == nil {
		t.Fatal("expected architecture mismatch")
	}
}

func TestResolveAppliesAssetRegex(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
				<a href="/app-one-x86_64.AppImage">
					app-one-x86_64.AppImage
				</a>

				<a href="/app-two-x86_64.AppImage">
					app-two-x86_64.AppImage
				</a>
			`)
		},
	))
	defer server.Close()

	source := NewHTMLSource(server.Client())

	release, err := source.Resolve(
		context.Background(),
		server.URL+"/releases",
		`app-two`,
		"amd64",
	)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(release.AssetURL, "app-two") {
		t.Errorf("wrong asset selected: %s", release.AssetURL)
	}
}

func TestResolveRejectsAmbiguousAssets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
				<a href="/app-x86_64.AppImage">
					app-x86_64.AppImage
				</a>

				<a href="/app-amd64.AppImage">
					app-amd64.AppImage
				</a>
			`)
		},
	))
	defer server.Close()

	source := NewHTMLSource(server.Client())

	_, err := source.Resolve(
		context.Background(),
		server.URL+"/releases",
		"",
		"amd64",
	)

	if err == nil {
		t.Fatal("expected ambiguous asset error")
	}
}

func TestVersionFromURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{
			name: "GitHub download",
			url:  "https://github.com/a/b/releases/download/v1.2.3/app.AppImage",
			want: "v1.2.3",
		},
		{
			name: "GitHub tag",
			url:  "https://github.com/a/b/releases/tag/v2.0.0",
			want: "v2.0.0",
		},
		{
			name: "GitLab release",
			url:  "https://gitlab.com/a/b/-/releases/v3.0.0/downloads/app.AppImage",
			want: "v3.0.0",
		},
		{
			name: "Latest page",
			url:  "https://github.com/a/b/releases/latest",
			want: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := discovery.VersionFromURL(test.url)

			if got != test.want {
				t.Errorf("discovery.VersionFromURL() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestNormalizeGitHubRepositoryURL(t *testing.T) {
	got, err := discovery.NormalizeReleaseURL("https://github.com/example/project")
	if err != nil {
		t.Fatal(err)
	}

	want := "/example/project/releases/latest"

	if got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
}

func TestNormalizeGitLabRepositoryURL(t *testing.T) {
	got, err := discovery.NormalizeReleaseURL("https://gitlab.com/example/project")
	if err != nil {
		t.Fatal(err)
	}

	want := "/example/project/-/releases/permalink/latest"

	if got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
}
