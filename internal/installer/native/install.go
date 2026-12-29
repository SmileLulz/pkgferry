package native

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
	"github.com/SmileLulz/pkgferry/internal/installer/integrity"
)

const defaultMaxDownloadBytes int64 = 4 << 30

var (
	appIDPattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	packageNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._-]*$`)
)

type Request struct {
	ID              string
	Name            string
	ReleaseURL      string
	ReleaseTagRegex string
	AssetPattern    string
	PackageFormat   Format

	ChecksumURL      string
	SignatureURL     string
	PublicKeyURL     string
	GPGFingerprint   string
	RequireSignature bool
}

type Result struct {
	Action              string
	ID                  string
	Name                string
	Version             string
	PackageName         string
	PackageFormat       Format
	PackageManager      string
	SHA256              string
	SignatureVerified   bool
	VerifiedFingerprint string
}

type ManagerOptions struct {
	Client           *http.Client
	MaxDownloadBytes int64
	PackageFormat    Format
	Runner           Runner
	PrivilegeHelper  string
	Host             *Host
}

type Manager struct {
	client          *http.Client
	source          *discovery.Source
	maxBytes        int64
	packageFormat   Format
	runner          Runner
	privilegeHelper string
	host            *Host
}

type packageMetadata struct {
	Name         string
	Version      string
	Architecture string
}

func NewManager(options ManagerOptions) (*Manager, error) {
	format := options.PackageFormat
	if format == "" {
		format = FormatAuto
	}

	if format != FormatAuto &&
		format != FormatDEB &&
		format != FormatRPM &&
		format != FormatArch {
		return nil, fmt.Errorf("invalid package format %q", format)
	}

	source := discovery.NewSource(options.Client)

	maxBytes := options.MaxDownloadBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxDownloadBytes
	}

	runner := options.Runner
	if runner == nil {
		runner = ExecRunner{}
	}

	return &Manager{
		client:          source.Client(),
		source:          source,
		maxBytes:        maxBytes,
		packageFormat:   format,
		runner:          runner,
		privilegeHelper: options.PrivilegeHelper,
		host:            options.Host,
	}, nil
}

func (m *Manager) resolveHost(format Format) (*Host, error) {
	if format == "" {
		format = m.packageFormat
	}

	if format == "" {
		format = FormatAuto
	}

	if m.host != nil {
		if format != FormatAuto && format != m.host.Format {
			return nil, fmt.Errorf(
				"requested package format %q does not match detected host format %q",
				format,
				m.host.Format,
			)
		}

		return m.host, nil
	}

	return DetectHost(format)
}

func (m *Manager) Install(ctx context.Context, request Request) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if m == nil || m.source == nil || m.client == nil {
		return nil, fmt.Errorf("Native manager is not initialized")
	}

	if m.host == nil &&
		runtime.GOOS != "linux" &&
		runtime.GOOS != "android" {
		return nil, fmt.Errorf(
			"native package installation requires Linux or Android/Termux",
		)
	}

	if !appIDPattern.MatchString(request.ID) {
		return nil, fmt.Errorf("invalid application ID %q", request.ID)
	}

	if strings.TrimSpace(request.Name) == "" {
		return nil, fmt.Errorf("application name must not be empty")
	}

	if strings.TrimSpace(request.ReleaseURL) == "" {
		return nil, fmt.Errorf("release URL must not be empty")
	}

	host, err := m.resolveHost(request.PackageFormat)
	if err != nil {
		return nil, fmt.Errorf("detect native package manager: %w", err)
	}

	release, err := m.source.Resolve(ctx, discovery.Options{
		ReleaseURL:      request.ReleaseURL,
		ReleaseTagRegex: request.ReleaseTagRegex,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve release: %w", err)
	}

	assetArchitecture := runtime.GOARCH

	if host.Termux {
		assetArchitecture = host.Architecture
	}

	asset, err := selectPackageAsset(
		release.Assets,
		release.Version,
		request.AssetPattern,
		host.Format,
		assetArchitecture,
	)
	if err != nil {
		return nil, err
	}

	checksumURL := request.ChecksumURL
	if checksumURL == "" {
		checksumURL = discovery.SelectRelatedURL(release.Checksums, asset.Name)
	}

	signatureURL := request.SignatureURL
	if signatureURL == "" {
		signatureURL = discovery.SelectRelatedURL(release.Signatures, asset.Name)
	}

	publicKeyURL := request.PublicKeyURL
	if publicKeyURL == "" {
		publicKeyURL = discovery.SelectRelatedURL(release.PublicKeys, asset.Name)
	}

	tempDir, err := os.MkdirTemp("", "pkgferry-native-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary package directory: %w", err)
	}
	defer os.RemoveAll(tempDir)

	packagePath := filepath.Join(tempDir, "package"+packageSuffix(asset.Name))

	digest, err := m.download(ctx, asset.URL, packagePath)
	if err != nil {
		return nil, err
	}

	if err := integrity.VerifySHA256(ctx, m.client, checksumURL, asset.Name, digest); err != nil {
		return nil, err
	}

	verified, fingerprint, err := m.verifySignature(
		ctx,
		packagePath,
		signatureURL,
		publicKeyURL,
		request.GPGFingerprint,
		request.RequireSignature,
	)
	if err != nil {
		return nil, err
	}

	metadata, err := m.readPackageMetadata(ctx, host, packagePath)
	if err != nil {
		return nil, err
	}

	if !packageArchitectureMatchesForHost(
		host,
		runtime.GOARCH,
		metadata.Architecture,
	) {
		return nil, fmt.Errorf(
			"package architecture mismatch: package is %q, host is %s",
			metadata.Architecture,
			runtime.GOARCH,
		)
	}

	installedVersion, installed, err := m.queryInstalled(ctx, host, metadata.Name)
	if err != nil {
		return nil, err
	}

	action := "installed"

	if installed {
		if installedVersion == metadata.Version {
			action = "up-to-date"
		} else {
			action = "updated"
		}
	}

	if !installed || installedVersion != metadata.Version {
		if err := m.installPackage(ctx, host, packagePath); err != nil {
			return nil, fmt.Errorf(
				"install %s package with %s: %w",
				host.Format,
				host.Manager,
				err,
			)
		}
	}

	finalVersion, finalInstalled, err := m.queryInstalled(ctx, host, metadata.Name)
	if err != nil {
		return nil, err
	}

	if !finalInstalled {
		return nil, fmt.Errorf(
			"package manager completed without registering package %q",
			metadata.Name,
		)
	}

	if finalVersion != metadata.Version {
		return nil, fmt.Errorf(
			"installed package version mismatch: expected %q, got %q",
			metadata.Version,
			finalVersion,
		)
	}

	return &Result{
		Action:              action,
		ID:                  request.ID,
		Name:                request.Name,
		Version:             metadata.Version,
		PackageName:         metadata.Name,
		PackageFormat:       host.Format,
		PackageManager:      host.Manager,
		SHA256:              digest,
		SignatureVerified:   verified,
		VerifiedFingerprint: fingerprint,
	}, nil
}

func selectPackageAsset(
	assets []discovery.Asset,
	version string,
	assetPattern string,
	format Format,
	architecture string,
) (discovery.Asset, error) {
	var filtered []discovery.Asset

	for _, asset := range assets {
		if formatMatchesSuffix(format, asset.Name) {
			filtered = append(filtered, asset)
		}
	}

	var err error

	filtered, err = discovery.FilterAssets(filtered, assetPattern)
	if err != nil {
		return discovery.Asset{}, err
	}

	if version != "" {
		var matching []discovery.Asset

		for _, asset := range filtered {
			if asset.Version == "" || asset.Version == version {
				matching = append(matching, asset)
			}
		}

		if len(matching) > 0 {
			filtered = matching
		}
	}

	if len(filtered) == 0 {
		return discovery.Asset{}, fmt.Errorf(
			"no %s package assets found; specify --asset-regex if needed",
			format,
		)
	}

	return discovery.SelectArchitecture(filtered, architecture, "native package")
}

func formatMatchesSuffix(format Format, name string) bool {
	suffix := packageSuffix(name)

	switch format {
	case FormatDEB:
		return suffix == ".deb"
	case FormatRPM:
		return suffix == ".rpm"
	case FormatArch:
		return suffix == ".pkg.tar.zst" || suffix == ".pkg.tar.xz"
	default:
		return false
	}
}

func packageSuffix(name string) string {
	lower := strings.ToLower(name)

	for _, suffix := range []string{
		".pkg.tar.zst",
		".pkg.tar.xz",
		".deb",
		".rpm",
	} {
		if strings.HasSuffix(lower, suffix) {
			return suffix
		}
	}

	return ""
}

func (m *Manager) download(ctx context.Context, assetURL string, destination string) (string, error) {
	parsed, err := integrity.ValidateURL(assetURL)
	if err != nil {
		return "", fmt.Errorf("invalid package download URL: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", err
	}

	request.Header.Set("User-Agent", "pkgferry")
	request.Header.Set("Accept", "application/octet-stream,*/*")

	response, err := m.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("download native package: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("package download returned HTTP %s", response.Status)
	}

	if response.ContentLength > m.maxBytes {
		return "", fmt.Errorf("native package exceeds download size limit")
	}

	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}

	hash := sha256.New()

	written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, m.maxBytes+1))

	syncErr := file.Sync()
	closeErr := file.Close()

	if copyErr != nil {
		return "", copyErr
	}

	if syncErr != nil {
		return "", syncErr
	}

	if closeErr != nil {
		return "", closeErr
	}

	if written == 0 {
		return "", fmt.Errorf("downloaded package is empty")
	}

	if written > m.maxBytes {
		return "", fmt.Errorf("native package exceeds download size limit")
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (m *Manager) readPackageMetadata(
	ctx context.Context,
	host *Host,
	packagePath string,
) (*packageMetadata, error) {
	if host.Format == FormatArch {
		output, err := runOutput(ctx, m.runner, host.MetadataTool, "-xOf", packagePath, ".PKGINFO")
		if err != nil {
			return nil, fmt.Errorf("read native package metadata: %w", err)
		}

		metadata, err := parseArchPackageMetadata(output)
		if err != nil {
			return nil, fmt.Errorf("parse Arch package metadata: %w", err)
		}

		return metadata, nil
	}

	var (
		output string
		err    error
	)

	switch host.Format {
	case FormatDEB:
		output, err = runOutput(
			ctx,
			m.runner,
			host.MetadataTool,
			"-f",
			packagePath,
			"Package",
			"Version",
			"Architecture",
		)

	case FormatRPM:
		output, err = runOutput(
			ctx,
			m.runner,
			host.MetadataTool,
			"-qp",
			"--qf",
			"%{NAME}\n%{VERSION}-%{RELEASE}\n%{ARCH}\n",
			packagePath,
		)

	default:
		return nil, fmt.Errorf("unsupported native format %q", host.Format)
	}

	if err != nil {
		return nil, fmt.Errorf("read native package metadata: %w", err)
	}

	fields := strings.Fields(output)
	if len(fields) != 3 {
		return nil, fmt.Errorf(
			"unexpected package metadata output: expected name, version, and architecture",
		)
	}

	if !packageNamePattern.MatchString(fields[0]) {
		return nil, fmt.Errorf("invalid package name %q", fields[0])
	}

	if strings.TrimSpace(fields[1]) == "" {
		return nil, fmt.Errorf("package version is empty")
	}

	return &packageMetadata{
		Name:         fields[0],
		Version:      fields[1],
		Architecture: fields[2],
	}, nil
}

func parseArchPackageMetadata(output string) (*packageMetadata, error) {
	values := make(map[string]string, 3)

	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		switch key {
		case "pkgname", "pkgver", "arch":
			if _, exists := values[key]; exists {
				return nil, fmt.Errorf("duplicate %s field in .PKGINFO", key)
			}

			values[key] = value
		}
	}

	name := values["pkgname"]
	version := values["pkgver"]
	architecture := values["arch"]

	if !packageNamePattern.MatchString(name) {
		return nil, fmt.Errorf("invalid package name %q", name)
	}

	if version == "" {
		return nil, fmt.Errorf("package version is missing from .PKGINFO")
	}

	if architecture == "" {
		return nil, fmt.Errorf("package architecture is missing from .PKGINFO")
	}

	return &packageMetadata{
		Name:         name,
		Version:      version,
		Architecture: architecture,
	}, nil
}

func (m *Manager) queryInstalled(ctx context.Context, host *Host, packageName string) (string, bool, error) {
	if !packageNamePattern.MatchString(packageName) {
		return "", false, fmt.Errorf("invalid package name %q", packageName)
	}

	var (
		output string
		err    error
	)

	switch host.Format {
	case FormatDEB:
		output, err = runOutput(ctx, m.runner, host.QueryTool, "-W", "-f=${Status}\n${Version}\n", packageName)
	case FormatRPM:
		output, err = runOutput(ctx, m.runner, host.QueryTool, "-q", "--qf", "%{VERSION}-%{RELEASE}\n", packageName)
	case FormatArch:
		output, err = runOutput(ctx, m.runner, host.QueryTool, "-Q", packageName)
	default:
		return "", false, fmt.Errorf("unsupported package format %q", host.Format)
	}

	if err != nil {
		if isExitCode(err, 1) {
			return "", false, nil
		}

		return "", false, fmt.Errorf("query installed package %q: %w", packageName, err)
	}

	if host.Format == FormatDEB {
		fields := strings.SplitN(output, "\n", 2)

		if len(fields) != 2 || !strings.Contains(fields[0], "install ok installed") {
			return "", false, nil
		}

		return strings.TrimSpace(fields[1]), true, nil
	}

	if host.Format == FormatArch {
		fields := strings.Fields(output)

		if len(fields) != 2 || fields[0] != packageName {
			return "", false, fmt.Errorf(
				"unexpected pacman query output for package %q: %q",
				packageName,
				output,
			)
		}

		return fields[1], true, nil
	}

	return strings.TrimSpace(output), strings.TrimSpace(output) != "", nil
}

func (m *Manager) installPackage(ctx context.Context, host *Host, packagePath string) error {
	var args []string

	switch host.Manager {
	case "apt":
		args = []string{"install", packagePath}
	case "dnf", "dnf5", "yum", "zypper":
		args = []string{"install", packagePath}
	case "pacman":
		args = []string{"-U", packagePath}
	default:
		return fmt.Errorf("unsupported package manager %q", host.Manager)
	}

	return m.runPrivileged(ctx, host, host.Manager, args...)
}

func (m *Manager) runPrivileged(
	ctx context.Context,
	host *Host,
	command string,
	args ...string,
) error {
	if host != nil && host.Termux {
		return m.runner.RunInteractive(ctx, command, args...)
	}

	if os.Geteuid() == 0 {
		return m.runner.RunInteractive(ctx, command, args...)
	}

	helper := m.privilegeHelper

	if helper == "" {
		switch {
		case commandExists("sudo"):
			helper = "sudo"

		case commandExists("doas"):
			helper = "doas"

		default:
			return fmt.Errorf(
				"installing system packages requires root privileges; install sudo or doas",
			)
		}
	}

	if !commandExists(helper) && helper != m.privilegeHelper {
		return fmt.Errorf("privilege helper %q was not found", helper)
	}

	elevatedArgs := append([]string{command}, args...)

	return m.runner.RunInteractive(ctx, helper, elevatedArgs...)
}

func (m *Manager) verifySignature(
	ctx context.Context,
	packagePath string,
	signatureURL string,
	publicKeyURL string,
	fingerprint string,
	required bool,
) (bool, string, error) {
	if signatureURL == "" {
		if required {
			return false, "", fmt.Errorf("signature required, but no detached signature was found")
		}

		return false, "", nil
	}

	if required && strings.TrimSpace(fingerprint) == "" {
		return false, "", fmt.Errorf("signature enforcement requires a pinned GPG fingerprint")
	}

	if publicKeyURL == "" {
		if required {
			return false, "", fmt.Errorf("signature enforcement requires a publisher public key")
		}

		fmt.Fprintln(
			os.Stderr,
			"pkgferry: warning: detached signature found but no publisher key is available; verification skipped",
		)

		return false, "", nil
	}

	signature, err := integrity.FetchResource(ctx, m.client, signatureURL, integrity.MaxSignatureSize)
	if err != nil {
		return false, "", fmt.Errorf("fetch detached signature: %w", err)
	}

	publicKey, err := integrity.FetchResource(ctx, m.client, publicKeyURL, integrity.MaxPublicKeySize)
	if err != nil {
		return false, "", fmt.Errorf("fetch publisher key: %w", err)
	}

	verifiedFingerprint, err := integrity.VerifyGPGFile(ctx, signature, packagePath, publicKey, fingerprint)
	if err != nil {
		return false, "", fmt.Errorf("verify publisher signature: %w", err)
	}

	if fingerprint == "" {
		fmt.Fprintln(
			os.Stderr,
			"pkgferry: warning: signature is valid but publisher identity is not pinned",
		)
	}

	return true, verifiedFingerprint, nil
}
