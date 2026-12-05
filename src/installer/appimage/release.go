package appimage

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/SmileLulz/pkgferry/src/installer/discovery"
)

type Release struct {
	Version      string
	PageURL      string
	AssetURL     string
	AssetName    string
	ChecksumURL  string
	SignatureURL string
	PublicKeyURL string
}

type ResolveOptions struct {
	ReleaseURL      string
	ReleaseTagRegex string
	AssetPattern    string
	Architecture    string
}

type HTMLSource struct {
	client *http.Client
	source *discovery.Source
}

func NewHTMLSource(client *http.Client) *HTMLSource {
	source := discovery.NewSource(client)

	return &HTMLSource{
		client: source.Client(),
		source: source,
	}
}

func (s *HTMLSource) Resolve(
	ctx context.Context,
	releaseURL string,
	assetPattern string,
	architecture string,
) (*Release, error) {
	return s.ResolveWithOptions(ctx, ResolveOptions{
		ReleaseURL:   releaseURL,
		AssetPattern: assetPattern,
		Architecture: architecture,
	})
}

func (s *HTMLSource) ResolveWithOptions(ctx context.Context, options ResolveOptions) (*Release, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if s == nil || s.source == nil {
		return nil, fmt.Errorf("AppImage release source is not initialized")
	}

	page, err := s.source.Resolve(ctx, discovery.Options{
		ReleaseURL:      options.ReleaseURL,
		ReleaseTagRegex: options.ReleaseTagRegex,
	})
	if err != nil {
		return nil, err
	}

	var candidates []discovery.Asset

	for _, asset := range page.Assets {
		description := strings.ToLower(asset.Name + " " + asset.Label + " " + asset.URL)

		if strings.Contains(description, ".appimage") {
			candidates = append(candidates, asset)
		}
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("no AppImage assets found on %s", page.PageURL)
	}

	if page.Version != "" {
		var matching []discovery.Asset

		for _, asset := range candidates {
			if asset.Version == "" || asset.Version == page.Version {
				matching = append(matching, asset)
			}
		}

		if len(matching) > 0 {
			candidates = matching
		}
	}

	candidates, err = discovery.FilterAssets(candidates, options.AssetPattern)
	if err != nil {
		return nil, err
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("no AppImage matches --asset-regex")
	}

	selected, err := discovery.SelectArchitecture(candidates, options.Architecture, "AppImage")
	if err != nil {
		return nil, err
	}

	version := page.Version

	if version == "" {
		version = selected.Version
	}

	if version == "" {
		version = "latest"
	}

	return &Release{
		Version:      version,
		PageURL:      page.PageURL,
		AssetURL:     selected.URL,
		AssetName:    selected.Name,
		ChecksumURL:  discovery.SelectRelatedURL(page.Checksums, selected.Name),
		SignatureURL: discovery.SelectRelatedURL(page.Signatures, selected.Name),
		PublicKeyURL: discovery.SelectRelatedURL(page.PublicKeys, selected.Name),
	}, nil
}

// Compatibility wrappers

func normalizeReleaseURL(raw string) (*url.URL, error) {
	return discovery.NormalizeReleaseURL(raw)
}

func normalizeReleaseListingURL(raw string) (*url.URL, error) {
	return discovery.NormalizeReleaseListingURL(raw)
}

func releaseTagFromURL(target, listing *url.URL) (string, bool) {
	return discovery.ReleaseTagFromURL(target, listing)
}

func findReleasePage(
	document *html.Node,
	listingURL *url.URL,
	tagPattern *regexp.Regexp,
) (*url.URL, string, error) {
	return discovery.FindReleasePage(document, listingURL, tagPattern)
}

func versionFromURL(raw string) string {
	return discovery.VersionFromURL(raw)
}
