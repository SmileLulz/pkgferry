package appimage

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
	"golang.org/x/net/html"
)

func TestNormalizeGitHubReleaseListingURL(t *testing.T) {
	got, err := discovery.NormalizeReleaseListingURL("https://github.com/ente/ente/releases/latest")
	if err != nil {
		t.Fatal(err)
	}

	want := "/ente/ente/releases"

	if got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
}

func TestNormalizeGitLabReleaseListingURL(t *testing.T) {
	got, err := discovery.NormalizeReleaseListingURL(
		"https://gitlab.com/group/project/-/releases/permalink/latest",
	)
	if err != nil {
		t.Fatal(err)
	}

	want := "/group/project/-/releases"

	if got.Path != want {
		t.Errorf("path = %q, want %q", got.Path, want)
	}
}

func TestNormalizeReleaseListingRejectsSpecificRelease(t *testing.T) {
	tests := []string{
		"https://github.com/example/project/releases/tag/v1.0.0",
		"https://gitlab.com/group/project/-/releases/v1.0.0",
	}

	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			_, err := discovery.NormalizeReleaseListingURL(raw)

			if err == nil {
				t.Fatal("expected specific release URL rejection")
			}
		})
	}
}

func TestFindReleasePageSelectsMatchingChannel(t *testing.T) {
	listingURL, err := url.Parse("https://github.com/ente/ente/releases")
	if err != nil {
		t.Fatal(err)
	}

	document, err := html.Parse(strings.NewReader(`
		<html>
			<body>
				<a href="/ente/ente/releases/tag/ente-cli-v0.4.7">
					ente-cli-v0.4.7
				</a>

				<a href="/ente/ente/releases/tag/photos-v1.3.71">
					photos-v1.3.71
				</a>

				<a href="/ente/ente/releases/tag/auth-v4.4.27">
					auth-v4.4.27
				</a>

				<a href="/ente/ente/releases/tag/locker-v1.0.13">
					locker-v1.0.13
				</a>
			</body>
		</html>
	`))
	if err != nil {
		t.Fatal(err)
	}

	pattern := regexp.MustCompile(`^auth-v[0-9]+\.[0-9]+\.[0-9]+$`)

	selectedURL, tag, err := discovery.FindReleasePage(document, listingURL, pattern)
	if err != nil {
		t.Fatal(err)
	}

	if tag != "auth-v4.4.27" {
		t.Errorf("tag = %q, want auth-v4.4.27", tag)
	}

	want := "/ente/ente/releases/tag/auth-v4.4.27"

	if selectedURL.Path != want {
		t.Errorf("URL path = %q, want %q", selectedURL.Path, want)
	}
}

func TestFindReleasePageSelectsNewestMatchingTag(t *testing.T) {
	listingURL, _ := url.Parse("https://github.com/example/project/releases")

	document, err := html.Parse(strings.NewReader(`
		<a href="/example/project/releases/tag/auth-v5.0.0">
			auth-v5.0.0
		</a>

		<a href="/example/project/releases/tag/cli-v2.0.0">
			cli-v2.0.0
		</a>

		<a href="/example/project/releases/tag/auth-v4.9.0">
			auth-v4.9.0
		</a>
	`))
	if err != nil {
		t.Fatal(err)
	}

	pattern := regexp.MustCompile(`^auth-v[0-9]+\.[0-9]+\.[0-9]+$`)

	_, tag, err := discovery.FindReleasePage(document, listingURL, pattern)
	if err != nil {
		t.Fatal(err)
	}

	if tag != "auth-v5.0.0" {
		t.Errorf("tag = %q, want auth-v5.0.0", tag)
	}
}

func TestFindReleasePageRejectsNoMatchingTag(t *testing.T) {
	listingURL, _ := url.Parse("https://github.com/example/project/releases")

	document, err := html.Parse(strings.NewReader(`
		<a href="/example/project/releases/tag/cli-v1.0.0">
			cli-v1.0.0
		</a>
	`))
	if err != nil {
		t.Fatal(err)
	}

	pattern := regexp.MustCompile(`^auth-v`)

	_, _, err = discovery.FindReleasePage(document, listingURL, pattern)

	if err == nil {
		t.Fatal("expected no matching release error")
	}
}

func TestResolveWithReleaseTagRegex(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/owner/repo/releases":
				fmt.Fprint(w, `
					<html>
						<a href="/owner/repo/releases/tag/cli-v2.0.0">
							cli-v2.0.0
						</a>

						<a href="/owner/repo/releases/tag/auth-v4.4.27">
							auth-v4.4.27
						</a>

						<a href="/owner/repo/releases/tag/photos-v1.3.0">
							photos-v1.3.0
						</a>
					</html>
				`)

			case "/owner/repo/releases/tag/auth-v4.4.27":
				fmt.Fprint(w, `
					<html>
						<h1>auth-v4.4.27</h1>

						<a href="/owner/repo/releases/download/auth-v4.4.27/ente-auth-x86_64.AppImage">
							ente-auth-x86_64.AppImage
						</a>
					</html>
				`)

			default:
				http.NotFound(w, r)
			}
		},
	))
	defer server.Close()

	source := NewHTMLSource(server.Client())

	release, err := source.ResolveWithOptions(
		context.Background(),
		ResolveOptions{
			ReleaseURL:      server.URL + "/owner/repo/releases",
			ReleaseTagRegex: `^auth-v[0-9]+\.[0-9]+\.[0-9]+$`,
			AssetPattern:    `(?i)ente-auth.*(x86_64|amd64).*\.AppImage$`,
			Architecture:    "amd64",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if release.Version != "auth-v4.4.27" {
		t.Errorf("version = %q, want auth-v4.4.27", release.Version)
	}

	if !strings.Contains(release.AssetName, "ente-auth-x86_64.AppImage") {
		t.Errorf("wrong asset selected: %s", release.AssetName)
	}

	if !strings.Contains(release.PageURL, "auth-v4.4.27") {
		t.Errorf("wrong release page: %s", release.PageURL)
	}
}

func TestResolveWithoutReleaseTagRegex(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `
				<html>
					<h1>v1.2.3</h1>

					<a href="/releases/download/v1.2.3/app-x86_64.AppImage">
						app-x86_64.AppImage
					</a>
				</html>
			`)
		},
	))
	defer server.Close()

	source := NewHTMLSource(server.Client())

	release, err := source.ResolveWithOptions(
		context.Background(),
		ResolveOptions{
			ReleaseURL:   server.URL + "/releases/latest",
			Architecture: "amd64",
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if release.Version != "v1.2.3" {
		t.Errorf("version = %q, want v1.2.3", release.Version)
	}
}
