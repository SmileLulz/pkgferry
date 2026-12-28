package appimage

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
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
	source *discovery.Source
}

func NewHTMLSource(client *http.Client) *HTMLSource {
	return &HTMLSource{
		source: discovery.NewSource(client),
	}
}

func (s *HTMLSource) Client() *http.Client {
	if s == nil || s.source == nil {
		return nil
	}

	return s.source.Client()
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
