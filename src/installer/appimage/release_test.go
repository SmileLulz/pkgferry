package appimage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveSelectsCorrectArchitecture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
                <html>
                    <body>
                        <h1>v1.2.3</h1>

                        <a href="/releases/download/v1.2.3/app-x86_64.AppImage">
                            AppImage x86_64
                        </a>

                        <a href="/releases/download/v1.2.3/app-aarch64.AppImage">
                            AppImage aarch64
                        </a>
                    </body>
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
		t.Fatalf("Resolve() error: %v", err)
	}

	if release.Version != "v1.2.3" {
		t.Errorf("version = %q, want v1.2.3", release.Version)
	}

	if !strings.Contains(release.AssetURL, "x86_64") {
		t.Errorf("wrong asset selected: %s", release.AssetURL)
	}
}

func TestResolveRejectsUnsupportedArchitecture(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
                <a href="/app-x86_64.AppImage">
                    AppImage x86_64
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
                <a href="/app-one-x86_64.AppImage">AppImage</a>
                <a href="/app-two-x86_64.AppImage">AppImage</a>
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
		t.Fatalf("Resolve() error: %v", err)
	}

	if !strings.Contains(release.AssetURL, "app-two") {
		t.Fatalf("wrong asset selected: %s", release.AssetURL)
	}
}

func TestResolveRejectsAmbiguousAssets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
                <a href="/app-x86_64.AppImage">AppImage x86_64</a>
                <a href="/app-x64.AppImage">AppImage x64</a>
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

	if !strings.Contains(err.Error(), "--asset-regex") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVersionFromURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{
			name: "github download",
			url:  "https://github.com/a/b/releases/download/v1.2.3/a.AppImage",
			want: "v1.2.3",
		},
		{
			name: "github tag",
			url:  "https://github.com/a/b/releases/tag/v2.0.0",
			want: "v2.0.0",
		},
		{
			name: "gitlab release",
			url:  "https://gitlab.com/a/b/-/releases/v3.0.0/downloads/a.AppImage",
			want: "v3.0.0",
		},
		{
			name: "latest",
			url:  "https://github.com/a/b/releases/latest",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := versionFromURL(tt.url)

			if got != tt.want {
				t.Errorf("versionFromURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeGitHubRepositoryURL(t *testing.T) {
	got, err := normalizeReleaseURL(
		"https://github.com/example/project",
	)
	if err != nil {
		t.Fatal(err)
	}

	want := "/example/project/releases/latest"

	if got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
}

func TestNormalizeGitLabRepositoryURL(t *testing.T) {
	got, err := normalizeReleaseURL(
		"https://gitlab.com/example/project",
	)
	if err != nil {
		t.Fatal(err)
	}

	want := "/example/project/-/releases/permalink/latest"

	if got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
}
