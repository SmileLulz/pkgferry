package appimage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	maxReleasePageSize  = 8 << 20
	maxReleaseFragments = 8
)

var versionPattern = regexp.MustCompile(`(?i)\bv?[0-9]+\.[0-9]+(?:\.[0-9]+)?(?:[-+][0-9a-z.-]+)?\b`)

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
}

type candidate struct {
	URL     string
	Name    string
	Label   string
	Version string
}

type releaseArtifacts struct {
	AppImages  []candidate
	Checksums  []candidate
	Signatures []candidate
	PublicKeys []candidate
}

type htmlDocument struct {
	Node *html.Node
	URL  *url.URL
}

func NewHTMLSource(client *http.Client) *HTMLSource {
	return &HTMLSource{
		client: safeHTTPClient(client),
	}
}

func safeHTTPClient(client *http.Client) *http.Client {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Minute}
	}

	safe := *client
	previousCheck := safe.CheckRedirect

	if safe.Timeout == 0 {
		safe.Timeout = 30 * time.Minute
	}

	safe.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("too many HTTP redirects")
		}

		if len(via) > 0 {
			previous := via[len(via)-1].URL

			if previous.Scheme == "https" && req.URL.Scheme != "https" {
				return fmt.Errorf("refusing HTTPS downgrade redirect")
			}
		}

		if previousCheck != nil {
			return previousCheck(req, via)
		}

		return nil
	}

	return &safe
}

func normalizeReleaseURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid release URL: %w", err)
	}

	if (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.Host == "" ||
		parsed.User != nil {
		return nil, fmt.Errorf("release URL must be an HTTP(S) URL without credentials")
	}

	host := strings.ToLower(parsed.Hostname())
	lowerPath := strings.ToLower(parsed.Path)

	switch host {
	case "github.com":
		if !strings.Contains(lowerPath, "/releases") {
			parsed.Path = strings.TrimRight(parsed.Path, "/") + "/releases/latest"
		}

	case "gitlab.com":
		if !strings.Contains(lowerPath, "/-/releases") {
			parsed.Path = strings.TrimRight(parsed.Path, "/") + "/-/releases/permalink/latest"
		}

	case "codeberg.org":
		if !strings.Contains(lowerPath, "/releases") {
			parsed.Path = strings.TrimRight(parsed.Path, "/") + "/releases"
		}
	}

	parsed.RawPath = ""
	parsed.Fragment = ""

	return parsed, nil
}

func normalizeReleaseListingURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid release URL: %w", err)
	}

	if (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.Host == "" ||
		parsed.User != nil {
		return nil, fmt.Errorf("release listing URL must be HTTP(S) without credentials")
	}

	p := strings.TrimRight(parsed.Path, "/")
	lower := strings.ToLower(p)

	switch {
	case strings.HasSuffix(lower, "/-/releases/permalink/latest"):
		p = p[:len(p)-len("/permalink/latest")]

	case strings.HasSuffix(lower, "/-/releases/latest"):
		p = strings.TrimSuffix(p, "/latest")

	case strings.HasSuffix(lower, "/releases/latest"):
		p = strings.TrimSuffix(p, "/latest")

	case strings.HasSuffix(lower, "/-/releases"),
		strings.HasSuffix(lower, "/releases"):

	case strings.Contains(lower, "/-/releases/"),
		strings.Contains(lower, "/releases/"):
		return nil, fmt.Errorf(
			"release-tag-regex requires a repository releases listing URL, not an individual release URL",
		)

	default:
		if strings.Contains(strings.ToLower(parsed.Hostname()), "gitlab") {
			p += "/-/releases"
		} else {
			p += "/releases"
		}
	}

	parsed.Path = p
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""

	return parsed, nil
}

func releaseTagFromURL(target *url.URL, listing *url.URL) (string, bool) {
	if !sameOrigin(target, listing) {
		return "", false
	}

	root := strings.TrimRight(listing.EscapedPath(), "/")
	targetPath := strings.TrimRight(target.EscapedPath(), "/")

	prefix := root + "/"

	if !strings.HasPrefix(strings.ToLower(targetPath), strings.ToLower(prefix)) {
		return "", false
	}

	relative := targetPath[len(prefix):]

	var tagPath string

	if strings.HasSuffix(strings.ToLower(root), "/-/releases") {
		if strings.HasPrefix(strings.ToLower(relative), "tag/") {
			tagPath = relative[len("tag/"):]
		} else {
			tagPath = relative
		}
	} else {
		if !strings.HasPrefix(strings.ToLower(relative), "tag/") {
			return "", false
		}

		tagPath = relative[len("tag/"):]
	}

	tagPath = strings.Trim(tagPath, "/")

	if tagPath == "" {
		return "", false
	}

	first := tagPath

	if before, _, ok := strings.Cut(tagPath, "/"); ok {
		first = before
	}

	first = strings.ToLower(first)

	switch first {
	case "latest", "permalink", "expanded_assets", "expanded-assets", "new", "tag":
		return "", false
	}

	tag, err := url.PathUnescape(tagPath)
	if err != nil {
		return "", false
	}

	return tag, tag != ""
}

func findReleasePage(
	document *html.Node,
	listingURL *url.URL,
	tagPattern *regexp.Regexp,
) (*url.URL, string, error) {
	var selectedURL *url.URL
	var selectedTag string

	seen := make(map[string]bool)

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if selectedURL != nil {
			return
		}

		if node.Type == html.ElementNode && node.Data == "a" {
			href := attribute(node, "href")

			if href != "" {
				parsed, err := url.Parse(href)

				if err == nil {
					target := listingURL.ResolveReference(parsed)

					tag, ok := releaseTagFromURL(target, listingURL)

					if ok && !seen[tag] {
						seen[tag] = true

						if tagPattern.MatchString(tag) {
							target.Fragment = ""
							selectedURL = target
							selectedTag = tag
							return
						}
					}
				}
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)

			if selectedURL != nil {
				return
			}
		}
	}

	walk(document)

	if selectedURL == nil {
		return nil, "", fmt.Errorf("no release tag matched %q on %s", tagPattern.String(), listingURL)
	}

	return selectedURL, selectedTag, nil
}

func (s *HTMLSource) fetchHTML(
	ctx context.Context,
	rawURL string,
) (*html.Node, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, err
	}

	req.Header.Set("User-Agent", "pkgferry/0.1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("release page returned HTTP %s", resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReleasePageSize+1))
	if err != nil {
		return nil, nil, err
	}

	if int64(len(data)) > maxReleasePageSize {
		return nil, nil, fmt.Errorf("release page exceeds size limit")
	}

	document, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, nil, fmt.Errorf("parse release HTML: %w", err)
	}

	if resp.Request == nil || resp.Request.URL == nil {
		return nil, nil, fmt.Errorf("HTTP response has no final URL")
	}

	return document, resp.Request.URL, nil
}

func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(a.Host, b.Host)
}

func fragmentURLs(document *html.Node, base *url.URL) []*url.URL {
	seen := make(map[string]bool)
	var result []*url.URL

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			var raw string

			switch node.Data {
			case "include-fragment", "turbo-frame":
				raw = attribute(node, "src")
			default:
				raw = attribute(node, "data-fragment-url")
			}

			if raw != "" {
				parsed, err := url.Parse(raw)
				if err == nil {
					target := base.ResolveReference(parsed)

					if target.Host != "" &&
						target.User == nil &&
						(target.Scheme == "https" || target.Scheme == "http") &&
						sameOrigin(base, target) &&
						!seen[target.String()] {
						seen[target.String()] = true
						result = append(result, target)
					}
				}
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(document)

	return result
}

func attribute(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}

	return ""
}

func nodeText(node *html.Node) string {
	var result strings.Builder

	var walk func(*html.Node)

	walk = func(current *html.Node) {
		if current.Type == html.TextNode {
			result.WriteString(current.Data)
			result.WriteByte(' ')
		}

		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(node)

	return result.String()
}

func classifyCandidate(item candidate) string {
	description := strings.ToLower(item.Name + " " + item.Label + " " + item.URL)

	switch {
	case strings.Contains(description, "sha256"),
		strings.Contains(description, "checksum"),
		strings.Contains(description, "checksums"):
		return "checksum"

	case strings.Contains(description, "public key"),
		strings.Contains(description, "public-key"),
		strings.Contains(description, "publisher-key"),
		strings.Contains(description, "pubkey"),
		strings.HasSuffix(strings.ToLower(item.Name), ".pub"),
		strings.HasSuffix(strings.ToLower(item.Name), ".key"):
		return "key"

	case strings.HasSuffix(strings.ToLower(item.Name), ".asc"),
		strings.HasSuffix(strings.ToLower(item.Name), ".sig"),
		strings.HasSuffix(strings.ToLower(item.Name), ".gpg"):
		return "signature"

	case strings.Contains(description, "appimage"):
		return "appimage"

	default:
		return ""
	}
}

func collectReleaseArtifacts(document *html.Node, base *url.URL) releaseArtifacts {
	var result releaseArtifacts
	seen := make(map[string]bool)

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			href := attribute(node, "href")

			if href != "" {
				parsed, err := url.Parse(href)

				if err == nil {
					target := base.ResolveReference(parsed)

					if (target.Scheme == "http" || target.Scheme == "https") &&
						target.Host != "" &&
						target.User == nil &&
						!(base.Scheme == "https" && target.Scheme != "https") {
						label := strings.TrimSpace(strings.Join(
							[]string{
								nodeText(node),
								attribute(node, "title"),
								attribute(node, "aria-label"),
								attribute(node, "data-original-title"),
							},
							" ",
						))

						name := attribute(node, "download")
						if name == "" {
							name = path.Base(target.Path)
						}
						if name == "" || name == "." || name == "/" {
							name = label
						}

						item := candidate{
							URL:     target.String(),
							Name:    name,
							Label:   label,
							Version: versionFromURL(target.String()),
						}

						if !seen[item.URL] {
							seen[item.URL] = true

							switch classifyCandidate(item) {
							case "appimage":
								result.AppImages = append(result.AppImages, item)
							case "checksum":
								result.Checksums = append(result.Checksums, item)
							case "signature":
								result.Signatures = append(result.Signatures, item)
							case "key":
								result.PublicKeys = append(result.PublicKeys, item)
							}
						}
					}
				}
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(document)

	return result
}

func selectRelatedURL(items []candidate, assetName string) string {
	if len(items) == 0 {
		return ""
	}

	assetStem := strings.TrimSuffix(strings.ToLower(assetName), ".appimage")

	for _, item := range items {
		name := strings.ToLower(item.Name)

		if assetStem != "" && strings.Contains(name, assetStem) {
			return item.URL
		}
	}

	if len(items) == 1 {
		return items[0].URL
	}

	return ""
}

func (s *HTMLSource) Resolve(
	ctx context.Context,
	releaseURL string,
	assetPattern string,
	architecture string,
) (*Release, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if s == nil || s.client == nil {
		return nil, fmt.Errorf("HTML source is not initialized")
	}

	pageURL, err := normalizeReleaseURL(releaseURL)
	if err != nil {
		return nil, err
	}

	document, finalURL, err := s.fetchHTML(ctx, pageURL.String())
	if err != nil {
		return nil, fmt.Errorf("fetch release page: %w", err)
	}

	documents := []htmlDocument{{Node: document, URL: finalURL}}

	visited := map[string]bool{finalURL.String(): true}

	queue := fragmentURLs(document, finalURL)

	for len(queue) > 0 && len(documents) <= maxReleaseFragments {
		current := queue[0]
		queue = queue[1:]

		if visited[current.String()] {
			continue
		}

		visited[current.String()] = true

		fragment, fragmentURL, err := s.fetchHTML(ctx, current.String())
		if err != nil {
			continue
		}

		if !sameOrigin(finalURL, fragmentURL) {
			continue
		}

		documents = append(documents, htmlDocument{Node: fragment, URL: fragmentURL})

		queue = append(queue, fragmentURLs(fragment, fragmentURL)...)
	}

	var artifacts releaseArtifacts

	for _, document := range documents {
		items := collectReleaseArtifacts(document.Node, document.URL)

		artifacts.AppImages = append(artifacts.AppImages, items.AppImages...)
		artifacts.Checksums = append(artifacts.Checksums, items.Checksums...)
		artifacts.Signatures = append(artifacts.Signatures, items.Signatures...)
		artifacts.PublicKeys = append(artifacts.PublicKeys, items.PublicKeys...)
	}

	if len(artifacts.AppImages) == 0 {
		return nil, fmt.Errorf("no AppImage assets found on %s", finalURL)
	}

	version := versionFromURL(finalURL.String())
	if version == "" {
		version = versionFromDocument(document)
	}

	if version != "" {
		filtered := artifacts.AppImages[:0]

		for _, item := range artifacts.AppImages {
			if item.Version == "" || item.Version == version {
				filtered = append(filtered, item)
			}
		}

		if len(filtered) > 0 {
			artifacts.AppImages = filtered
		}
	}

	if assetPattern != "" {
		expression, err := regexp.Compile(assetPattern)
		if err != nil {
			return nil, fmt.Errorf("invalid asset regex: %w", err)
		}

		filtered := artifacts.AppImages[:0]

		for _, item := range artifacts.AppImages {
			if expression.MatchString(item.Name) ||
				expression.MatchString(item.Label) ||
				expression.MatchString(item.URL) {
				filtered = append(filtered, item)
			}
		}

		artifacts.AppImages = filtered

		if len(filtered) == 0 {
			return nil, fmt.Errorf("no AppImage matches --asset-regex")
		}
	}

	selected, err := selectCandidate(artifacts.AppImages, architecture)
	if err != nil {
		return nil, err
	}

	if version == "" {
		version = selected.Version
	}
	if version == "" {
		version = "latest"
	}

	return &Release{
		Version:      version,
		PageURL:      finalURL.String(),
		AssetURL:     selected.URL,
		AssetName:    selected.Name,
		ChecksumURL:  selectRelatedURL(artifacts.Checksums, selected.Name),
		SignatureURL: selectRelatedURL(artifacts.Signatures, selected.Name),
		PublicKeyURL: selectRelatedURL(artifacts.PublicKeys, selected.Name),
	}, nil
}

func (s *HTMLSource) ResolveWithOptions(
	ctx context.Context,
	options ResolveOptions,
) (*Release, error) {
	if options.ReleaseTagRegex == "" {
		return s.Resolve(ctx, options.ReleaseURL, options.AssetPattern, options.Architecture)
	}

	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if s == nil || s.client == nil {
		return nil, fmt.Errorf("HTML source is not initialized")
	}

	pattern, err := regexp.Compile(options.ReleaseTagRegex)
	if err != nil {
		return nil, fmt.Errorf("invalid release-tag regex: %w", err)
	}

	listingURL, err := normalizeReleaseListingURL(options.ReleaseURL)
	if err != nil {
		return nil, err
	}

	document, finalURL, err := s.fetchHTML(ctx, listingURL.String())
	if err != nil {
		return nil, fmt.Errorf("fetch release listing: %w", err)
	}

	selectedURL, selectedTag, err := findReleasePage(document, finalURL, pattern)
	if err != nil {
		return nil, err
	}

	release, err := s.Resolve(ctx, selectedURL.String(), options.AssetPattern, options.Architecture)
	if err != nil {
		return nil, fmt.Errorf("resolve selected release %q: %w", selectedTag, err)
	}

	release.Version = selectedTag

	return release, nil
}

func versionFromURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")

	for i, part := range parts {
		if !strings.EqualFold(part, "releases") {
			continue
		}

		j := i + 1

		for j < len(parts) {
			switch strings.ToLower(parts[j]) {
			case "tag",
				"download",
				"downloads",
				"permalink",
				"latest",
				"expanded_assets",
				"expanded-assets":
				j++
				continue
			}

			break
		}

		if j < len(parts) {
			value, err := url.PathUnescape(parts[j])
			if err != nil {
				value = parts[j]
			}

			if value != "" && !strings.Contains(value, ".AppImage") {
				return value
			}
		}
	}

	return ""
}

func versionFromDocument(document *html.Node) string {
	var candidates []string

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode &&
			(node.Data == "h1" || node.Data == "title") {
			candidates = append(candidates, nodeText(node))
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(document)

	for _, text := range candidates {
		if match := versionPattern.FindString(text); match != "" {
			return match
		}
	}

	return ""
}

func hasToken(value, token string) bool {
	expression := regexp.MustCompile(
		`(?i)(^|[^a-z0-9])` +
			regexp.QuoteMeta(token) +
			`($|[^a-z0-9])`,
	)

	return expression.MatchString(value)
}

func architectureScore(value, architecture string) (int, bool) {
	aliases := map[string][]string{
		"amd64":   {"amd64", "x86_64", "x64"},
		"arm64":   {"arm64", "aarch64"},
		"arm":     {"arm", "armv7", "armhf"},
		"386":     {"386", "i386", "i686"},
		"riscv64": {"riscv64"},
	}

	known := []string{
		"aarch64",
		"riscv64",
		"x86_64",
		"amd64",
		"arm64",
		"armv7",
		"armhf",
		"i686",
		"i386",
		"x64",
		"386",
		"arm",
	}

	accepted := aliases[architecture]
	if len(accepted) == 0 {
		accepted = []string{architecture}
	}

	foundSpecific := false

	for _, token := range known {
		if !hasToken(value, token) {
			continue
		}

		foundSpecific = true

		for _, alias := range accepted {
			if token == alias {
				return 2, true
			}
		}
	}

	if foundSpecific {
		return 0, true
	}

	return 1, false
}

func selectCandidate(candidates []candidate, architecture string) (candidate, error) {
	type rankedCandidate struct {
		item  candidate
		score int
		valid bool
	}

	var ranked []rankedCandidate
	explicitArchitecture := false

	for _, item := range candidates {
		value := item.Name + " " + item.Label + " " + item.URL

		score, explicit := architectureScore(value, architecture)
		if explicit {
			explicitArchitecture = true
		}

		ranked = append(ranked, rankedCandidate{item: item, score: score, valid: explicit})
	}

	if explicitArchitecture {
		filtered := ranked[:0]

		for _, item := range ranked {
			if item.valid && item.score > 0 {
				filtered = append(filtered, item)
			}
		}

		ranked = filtered
	}

	if len(ranked) == 0 {
		return candidate{}, fmt.Errorf("no AppImage supports architecture %q", architecture)
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].score > ranked[j].score
	})

	bestScore := ranked[0].score
	var best []candidate

	for _, item := range ranked {
		if item.score != bestScore {
			break
		}

		best = append(best, item.item)
	}

	if len(best) != 1 {
		var names []string

		for _, item := range best {
			names = append(names, item.Name)
		}

		return candidate{}, fmt.Errorf(
			"ambiguous AppImage assets for %s: %s; specify --asset-regex",
			architecture,
			strings.Join(names, ", "),
		)
	}

	return best[0], nil
}
