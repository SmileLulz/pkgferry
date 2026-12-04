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

	"golang.org/x/net/html"
)

const maxReleasePageSize = 8 << 20

var versionPattern = regexp.MustCompile(
	`(?i)\bv?\d+(?:\.\d+){1,3}(?:[-+][0-9a-z.-]+)?\b`,
)

// Release describes an AppImage discovered on a release page.
type Release struct {
	Version   string
	PageURL   string
	AssetURL  string
	AssetName string
}

// HTMLSource discovers release assets using HTML only.
type HTMLSource struct {
	client *http.Client
}

type candidate struct {
	URL     string
	Name    string
	Label   string
	Version string
}

// NewHTMLSource creates an HTML release source.
//
// A custom HTTP client may be supplied for testing or specialized
// networking environments. HTTPS-to-HTTP redirects are always rejected.
func NewHTMLSource(client *http.Client) *HTMLSource {
	return &HTMLSource{
		client: safeHTTPClient(client),
	}
}

func safeHTTPClient(client *http.Client) *http.Client {
	if client == nil {
		client = http.DefaultClient
	}

	safe := *client
	previousCheck := safe.CheckRedirect

	safe.CheckRedirect = func(
		req *http.Request,
		via []*http.Request,
	) error {
		if len(via) >= 10 {
			return fmt.Errorf("too many HTTP redirects")
		}

		if len(via) > 0 {
			previous := via[len(via)-1].URL

			if previous.Scheme == "https" &&
				req.URL.Scheme != "https" {
				return fmt.Errorf("refusing HTTPS downgrade redirect")
			}
		}

		if previousCheck != nil {
			return previousCheck(req, via)
		}

		return nil
	}

	if safe.Transport == nil {
		safe.Transport = http.DefaultTransport
	}

	return &safe
}

// Resolve retrieves a release page and selects its AppImage asset.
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

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		pageURL.String(),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create release request: %w", err)
	}

	req.Header.Set(
		"Accept",
		"text/html,application/xhtml+xml",
	)
	req.Header.Set("User-Agent", "pkgferry/0.1.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch release page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"release page returned HTTP %s",
			resp.Status,
		)
	}

	data, err := io.ReadAll(
		io.LimitReader(resp.Body, maxReleasePageSize+1),
	)
	if err != nil {
		return nil, fmt.Errorf("read release page: %w", err)
	}

	if int64(len(data)) > maxReleasePageSize {
		return nil, fmt.Errorf("release page exceeds size limit")
	}

	document, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("parse release page: %w", err)
	}

	finalURL := pageURL

	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL
	}

	candidates, err := collectCandidates(document, finalURL)
	if err != nil {
		return nil, err
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf(
			"no AppImage download links found on %s",
			finalURL,
		)
	}

	// Determine the release tag before applying architecture filtering.
	// This avoids accidentally selecting an older release that happens
	// to contain an asset for the requested architecture.
	releaseVersion := versionFromURL(finalURL.String())

	if releaseVersion == "" {
		for _, item := range candidates {
			if item.Version != "" {
				releaseVersion = item.Version
				break
			}
		}
	}

	if releaseVersion != "" {
		var filtered []candidate

		for _, item := range candidates {
			if item.Version == "" ||
				item.Version == releaseVersion {
				filtered = append(filtered, item)
			}
		}

		if len(filtered) > 0 {
			candidates = filtered
		}
	}

	// Apply an optional user-provided asset regular expression.
	if assetPattern != "" {
		expression, err := regexp.Compile(assetPattern)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid asset regular expression: %w",
				err,
			)
		}

		var filtered []candidate

		for _, item := range candidates {
			if expression.MatchString(item.Name) ||
				expression.MatchString(item.Label) ||
				expression.MatchString(item.URL) {
				filtered = append(filtered, item)
			}
		}

		candidates = filtered

		if len(candidates) == 0 {
			return nil, fmt.Errorf(
				"no AppImage assets matched expression %q",
				assetPattern,
			)
		}
	}

	selected, err := selectCandidate(candidates, architecture)
	if err != nil {
		return nil, err
	}

	if releaseVersion == "" {
		releaseVersion = selected.Version
	}

	if releaseVersion == "" {
		releaseVersion = versionFromDocument(document)
	}

	if releaseVersion == "" {
		releaseVersion = "latest"
	}

	return &Release{
		Version:   releaseVersion,
		PageURL:   finalURL.String(),
		AssetURL:  selected.URL,
		AssetName: selected.Name,
	}, nil
}

// normalizeReleaseURL applies known hosting conventions when the supplied
// URL identifies a repository rather than a release page.
//
// Custom hosting providers can supply their exact public release-page URL.
func normalizeReleaseURL(raw string) (*url.URL, error) {
	value := strings.TrimSpace(raw)

	parsed, err := url.Parse(value)
	if err != nil {
		return nil, fmt.Errorf("invalid release URL: %w", err)
	}

	if (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.Host == "" ||
		parsed.User != nil {
		return nil, fmt.Errorf(
			"release URL must be an HTTP(S) URL without credentials",
		)
	}

	hostname := strings.ToLower(parsed.Hostname())
	releasePath := strings.ToLower(parsed.Path)

	switch hostname {
	case "github.com":
		if !strings.Contains(releasePath, "/releases") {
			parsed.Path = strings.TrimRight(parsed.Path, "/") +
				"/releases/latest"
		}

	case "gitlab.com":
		if !strings.Contains(releasePath, "/-/releases") {
			parsed.Path = strings.TrimRight(parsed.Path, "/") +
				"/-/releases/permalink/latest"
		}

	case "codeberg.org":
		if !strings.Contains(releasePath, "/releases") {
			parsed.Path = strings.TrimRight(parsed.Path, "/") +
				"/releases"
		}
	}

	parsed.RawPath = ""
	parsed.Fragment = ""

	return parsed, nil
}

func collectCandidates(
	document *html.Node,
	pageURL *url.URL,
) ([]candidate, error) {
	var candidates []candidate
	seen := make(map[string]struct{})

	var visit func(*html.Node)

	visit = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			href := attribute(node, "href")

			if href != "" {
				label := strings.TrimSpace(
					nodeText(node) + " " +
						attribute(node, "title") + " " +
						attribute(node, "aria-label"),
				)

				parsed, err := url.Parse(href)

				if err == nil {
					target := pageURL.ResolveReference(parsed)

					// Do not allow an HTTPS release page to introduce
					// an HTTP asset link.
					if !(pageURL.Scheme == "https" &&
						target.Scheme != "https") &&
						(target.Scheme == "https" ||
							target.Scheme == "http") &&
						target.Host != "" &&
						target.User == nil {

						name := path.Base(target.Path)

						assetPath := strings.ToLower(target.Path)
						assetLabel := strings.ToLower(label)

						ignored := strings.HasSuffix(assetPath, ".zsync") ||
							strings.HasSuffix(assetPath, ".sha256") ||
							strings.HasSuffix(assetPath, ".sig")

						isAppImage := strings.Contains(assetPath, ".appimage") ||
							strings.Contains(assetLabel, "appimage")

						if isAppImage && !ignored {
							assetURL := target.String()

							if _, exists := seen[assetURL]; !exists {
								seen[assetURL] = struct{}{}

								candidates = append(
									candidates,
									candidate{
										URL:     assetURL,
										Name:    name,
										Label:   label,
										Version: versionFromURL(assetURL),
									},
								)
							}
						}
					}
				}
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}

	visit(document)

	return candidates, nil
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

// versionFromURL recognizes common release routes:
//
// /releases/tag/v1.2.3
// /releases/download/v1.2.3/file.AppImage
// /-/releases/v1.2.3/downloads/file.AppImage
func versionFromURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}

	parts := strings.Split(
		strings.Trim(parsed.Path, "/"),
		"/",
	)

	special := func(value string) bool {
		switch strings.ToLower(value) {
		case "latest", "permalink", "tag", "download", "downloads":
			return true
		default:
			return false
		}
	}

	for i := 0; i < len(parts); i++ {
		if strings.EqualFold(parts[i], "releases") {
			index := i + 1

			if index < len(parts) &&
				strings.EqualFold(parts[index], "tag") {
				index++
			}

			if index < len(parts) &&
				(strings.EqualFold(parts[index], "download") ||
					strings.EqualFold(parts[index], "downloads")) {
				index++
			}

			if index < len(parts) && !special(parts[index]) {
				decoded, err := url.PathUnescape(parts[index])
				if err == nil {
					return decoded
				}

				return parts[index]
			}
		}

		if parts[i] == "-" &&
			i+2 < len(parts) &&
			parts[i+1] == "releases" {

			index := i + 2

			if !special(parts[index]) {
				decoded, err := url.PathUnescape(parts[index])
				if err == nil {
					return decoded
				}

				return parts[index]
			}
		}
	}

	return ""
}

func versionFromDocument(document *html.Node) string {
	var title string
	var heading string

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "title":
				if title == "" {
					title = nodeText(node)
				}

			case "h1":
				if heading == "" {
					heading = nodeText(node)
				}
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}

	walk(document)

	for _, value := range []string{heading, title} {
		match := versionPattern.FindString(value)

		if match != "" {
			return match
		}
	}

	return ""
}

var knownArchitectureTokens = []string{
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

	accepted, exists := aliases[architecture]
	if !exists {
		accepted = []string{architecture}
	}

	foundSpecific := false

	for _, token := range knownArchitectureTokens {
		if !hasToken(value, token) {
			continue
		}

		foundSpecific = true

		for _, alias := range accepted {
			if token == alias {
				if token == architecture {
					return 3, true
				}

				return 2, true
			}
		}
	}

	if foundSpecific {
		return 0, true
	}

	return 1, false
}

func selectCandidate(
	candidates []candidate,
	architecture string,
) (candidate, error) {
	type scoredCandidate struct {
		item  candidate
		score int
		exact bool
	}

	var ranked []scoredCandidate
	explicitArchitecture := false

	for _, item := range candidates {
		value := item.Name + " " + item.Label + " " + item.URL

		score, explicit := architectureScore(value, architecture)

		if explicit {
			explicitArchitecture = true
		}

		ranked = append(ranked, scoredCandidate{
			item:  item,
			score: score,
			exact: explicit,
		})
	}

	// If any assets advertise architecture information, never silently
	// fall back to an architecture-neutral or incompatible asset.
	if explicitArchitecture {
		filtered := ranked[:0]

		for _, item := range ranked {
			if item.exact && item.score > 0 {
				filtered = append(filtered, item)
			}
		}

		ranked = filtered
	}

	if len(ranked) == 0 {
		return candidate{}, fmt.Errorf(
			"no AppImage asset supports architecture %q",
			architecture,
		)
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
			"multiple AppImage assets match architecture %q: %s; "+
				"specify --asset-regex",
			architecture,
			strings.Join(names, ", "),
		)
	}

	return best[0], nil
}
