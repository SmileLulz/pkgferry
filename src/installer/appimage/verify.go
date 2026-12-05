package appimage

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const maxChecksumFileSize int64 = 2 << 20

var (
	sha256Line    = regexp.MustCompile(`(?i)^([a-f0-9]{64})\s+\*?(.+?)\s*$`)
	sha256BSDLine = regexp.MustCompile(`(?i)^SHA256\s+\((.+)\)\s+=\s+([a-f0-9]{64})$`)
	plainSHA256   = regexp.MustCompile(`(?i)^[a-f0-9]{64}$`)
)

// validateResourceURL allows HTTPS for remote resources.
// HTTP is permitted only for loopback addresses, primarily for local testing.
func validateResourceURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid resource URL: %w", err)
	}

	if parsed.Host == "" || parsed.User != nil {
		return nil, fmt.Errorf("invalid resource URL")
	}

	if parsed.Scheme == "https" {
		return parsed, nil
	}

	if parsed.Scheme == "http" {
		host := strings.ToLower(parsed.Hostname())

		if host == "localhost" {
			return parsed, nil
		}

		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return parsed, nil
		}
	}

	return nil, fmt.Errorf("resource URL must use HTTPS")
}

func fetchResource(
	ctx context.Context,
	client *http.Client,
	resourceURL string,
	limit int64,
) ([]byte, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("resource size limit must be positive")
	}

	parsed, err := validateResourceURL(resourceURL)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "pkgferry/0.1.0")
	req.Header.Set("Accept", "*/*")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch resource: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("resource returned HTTP %s", resp.Status)
	}

	if resp.ContentLength > limit {
		return nil, fmt.Errorf("resource exceeds size limit")
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > limit {
		return nil, fmt.Errorf("resource exceeds size limit")
	}

	return data, nil
}

func parseSHA256(data []byte, assetName string) (string, error) {
	var matching []string
	var all []string

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	scanner.Buffer(make([]byte, 4096), 64<<10)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		var (
			digest   string
			filename string
		)

		switch {
		case sha256Line.MatchString(line):
			match := sha256Line.FindStringSubmatch(line)

			digest = strings.ToLower(match[1])
			filename = strings.TrimSpace(match[2])

		case sha256BSDLine.MatchString(line):
			match := sha256BSDLine.FindStringSubmatch(line)

			filename = strings.TrimSpace(match[1])
			digest = strings.ToLower(match[2])

		case plainSHA256.MatchString(line):
			digest = strings.ToLower(line)

		default:
			continue
		}

		all = append(all, digest)

		if filename == "" {
			continue
		}

		filename = strings.TrimPrefix(filename, "*")

		if path.Base(filename) == assetName {
			matching = append(matching, digest)
		}
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}

	if len(matching) == 1 {
		return matching[0], nil
	}

	if len(matching) > 1 {
		return "", fmt.Errorf("multiple SHA-256 entries match %q", assetName)
	}

	if len(all) == 1 {
		return all[0], nil
	}

	if len(all) > 1 {
		return "", fmt.Errorf("checksum file has multiple entries but none matches %q", assetName)
	}

	return "", fmt.Errorf("no usable SHA-256 checksum found")
}

func verifyPublisherChecksum(
	ctx context.Context,
	client *http.Client,
	checksumURL string,
	assetName string,
	actualHash string,
) error {
	if checksumURL == "" {
		return nil
	}

	data, err := fetchResource(ctx, client, checksumURL, maxChecksumFileSize)
	if err != nil {
		return fmt.Errorf("fetch publisher checksum: %w", err)
	}

	expected, err := parseSHA256(data, assetName)
	if err != nil {
		return fmt.Errorf("parse publisher checksum: %w", err)
	}

	actual := strings.ToLower(strings.TrimSpace(actualHash))

	if actual != expected {
		return fmt.Errorf(
			"SHA-256 verification failed for %s: expected %s, got %s",
			assetName,
			expected,
			actual,
		)
	}

	return nil
}

func fetchExternalIcon(
	ctx context.Context,
	client *http.Client,
	iconURL string,
) ([]byte, string, error) {
	data, err := fetchResource(ctx, client, iconURL, maxIconFileSize)
	if err != nil {
		return nil, "", fmt.Errorf("download application icon: %w", err)
	}

	ext, err := validateIcon(data)
	if err != nil {
		return nil, "", err
	}

	return data, ext, nil
}
