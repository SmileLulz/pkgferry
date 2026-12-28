package binary

import (
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/SmileLulz/pkgferry/internal/appdirs"
	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
	"github.com/SmileLulz/pkgferry/internal/installer/integrity"
)

const defaultMaxDownloadBytes int64 = 4 << 30

var appIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type Request struct {
	ID                  string
	Name                string
	Description         string
	BinaryName          string
	ReleaseURL          string
	ReleaseTagRegex     string
	AssetPattern        string
	InstallDir          string
	InstallDirSubfolder bool
	ChecksumURL         string
	SignatureURL        string
	PublicKeyURL        string
	GPGFingerprint      string
	RequireSignature    bool
	RequireStatic       bool
	DesktopIntegration  bool
	IconURL             string
}

type Result struct {
	Action              string
	ID                  string
	Name                string
	Version             string
	Path                string
	SHA256              string
	SignatureVerified   bool
	VerifiedFingerprint string
	DesktopPath         string
	IconPath            string
}

type ManagerOptions struct {
	Client           *http.Client
	StateDir         string
	MaxDownloadBytes int64
}

type Manager struct {
	client   *http.Client
	source   *discovery.Source
	stateDir string
	maxBytes int64
}

type installState struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Version             string    `json:"version"`
	AssetURL            string    `json:"asset_url"`
	AssetName           string    `json:"asset_name"`
	InstallPath         string    `json:"install_path"`
	InstallDirSubfolder bool      `json:"install_dir_subfolder"`
	SHA256              string    `json:"sha256"`
	ChecksumURL         string    `json:"checksum_url,omitempty"`
	SignatureURL        string    `json:"signature_url,omitempty"`
	PublicKeyURL        string    `json:"public_key_url,omitempty"`
	GPGFingerprint      string    `json:"gpg_fingerprint,omitempty"`
	SignatureVerified   bool      `json:"signature_verified"`
	VerifiedFingerprint string    `json:"verified_fingerprint,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
	IconURL             string    `json:"icon_url,omitempty"`
	DesktopPath         string    `json:"desktop_path,omitempty"`
	IconPath            string    `json:"icon_path,omitempty"`
}

func NewManager(options ManagerOptions) (*Manager, error) {
	if strings.TrimSpace(options.StateDir) == "" {
		return nil, fmt.Errorf("state directory must not be empty")
	}

	stateDir, err := filepath.Abs(options.StateDir)
	if err != nil {
		return nil, fmt.Errorf("resolve state directory: %w", err)
	}

	source := discovery.NewSource(options.Client)

	maxBytes := options.MaxDownloadBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxDownloadBytes
	}

	return &Manager{
		client:   source.Client(),
		source:   source,
		stateDir: filepath.Clean(stateDir),
		maxBytes: maxBytes,
	}, nil
}

func safeInstallFolderName(name, id string) string {
	name = strings.TrimSpace(name)
	name = strings.NewReplacer("/", "-", "\\", "-").Replace(name)
	name = strings.Map(func(r rune) rune {
		if r == 0 || r < 0x20 || r == 0x7f {
			return '-'
		}

		return r
	}, name)
	name = strings.Trim(name, " .")

	if name == "" || name == "." || name == ".." {
		return id
	}

	return name
}

func validateBinaryName(name string) error {
	if strings.TrimSpace(name) == "" ||
		name == "." ||
		name == ".." ||
		filepath.Base(name) != name ||
		strings.ContainsAny(name, `/\:`) ||
		strings.ContainsRune(name, '\x00') {
		return fmt.Errorf("invalid binary filename %q", name)
	}

	return nil
}

func (m *Manager) Install(ctx context.Context, request Request) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if m == nil || m.source == nil || m.client == nil {
		return nil, fmt.Errorf("binary manager is not initialized")
	}

	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("binary installation requires Linux")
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

	if strings.TrimSpace(request.InstallDir) == "" {
		return nil, fmt.Errorf("installation directory must not be empty")
	}

	if request.RequireSignature && strings.TrimSpace(request.GPGFingerprint) == "" {
		return nil, fmt.Errorf("signature enforcement requires a pinned GPG fingerprint")
	}

	binaryName := request.BinaryName
	if binaryName == "" {
		binaryName = request.ID
	}

	if err := validateBinaryName(binaryName); err != nil {
		return nil, err
	}

	baseDir, err := appdirs.ExpandHome(request.InstallDir)
	if err != nil {
		return nil, fmt.Errorf("resolve installation directory: %w", err)
	}

	installDir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolve installation directory: %w", err)
	}

	if request.InstallDirSubfolder {
		installDir = filepath.Join(installDir, safeInstallFolderName(request.Name, request.ID))
	}

	installDir = filepath.Clean(installDir)

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return nil, fmt.Errorf("create installation directory: %w", err)
	}

	if err := os.MkdirAll(m.stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create state directory: %w", err)
	}

	destination := filepath.Join(installDir, binaryName)
	statePath := filepath.Join(m.stateDir, request.ID+".json")

	var (
		existing     bool
		existingHash string
	)

	info, err := os.Lstat(destination)

	switch {
	case err == nil:
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing to replace a symbolic link: %s", destination)
		}

		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("installation destination is not a regular file")
		}

		existing = true

		existingHash, err = fileSHA256(destination)
		if err != nil {
			return nil, fmt.Errorf("hash existing binary: %w", err)
		}

	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, fmt.Errorf("inspect installation destination: %w", err)
	}

	oldState, stateExists, err := readState(statePath)
	if err != nil {
		return nil, err
	}

	release, err := m.source.Resolve(ctx, discovery.Options{
		ReleaseURL:      request.ReleaseURL,
		ReleaseTagRegex: request.ReleaseTagRegex,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve release: %w", err)
	}

	asset, err := selectBinaryAsset(
		release.Assets,
		release.Version,
		request.AssetPattern,
		runtime.GOARCH,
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

	if existing &&
		stateExists &&
		release.Version != "latest" &&
		oldState.Version == release.Version &&
		oldState.AssetURL == asset.URL &&
		oldState.SHA256 != "" &&
		existingHash == oldState.SHA256 {
		if err := validateBinary(destination, runtime.GOARCH, request.RequireStatic); err != nil {
			return nil, fmt.Errorf("validate installed binary: %w", err)
		}

		if err := integrity.VerifySHA256(ctx, m.client, checksumURL, asset.Name, existingHash); err != nil {
			return nil, err
		}

		verified, fingerprint, err := m.verifySignature(
			ctx,
			destination,
			signatureURL,
			publicKeyURL,
			request.GPGFingerprint,
			request.RequireSignature,
		)
		if err != nil {
			return nil, err
		}

		oldState.Name = request.Name
		oldState.ChecksumURL = checksumURL
		oldState.SignatureURL = signatureURL
		oldState.PublicKeyURL = publicKeyURL
		oldState.GPGFingerprint = request.GPGFingerprint
		oldState.SignatureVerified = verified
		oldState.VerifiedFingerprint = fingerprint
		oldState.UpdatedAt = time.Now().UTC()

		desktopResult, err := m.syncDesktopIntegration(ctx, request, destination, oldState)
		if err != nil {
			return nil, err
		}

		setDesktopState(oldState, request, desktopResult)

		if err := writeState(statePath, *oldState); err != nil {
			return nil, fmt.Errorf("update installation state: %w", err)
		}

		return &Result{
			Action:              "up-to-date",
			ID:                  request.ID,
			Name:                request.Name,
			Version:             release.Version,
			Path:                destination,
			SHA256:              existingHash,
			SignatureVerified:   verified,
			VerifiedFingerprint: fingerprint,
			DesktopPath:         desktopResult.DesktopPath,
			IconPath:            desktopResult.IconPath,
		}, nil
	}

	tempPath, digest, err := m.download(ctx, asset.URL, installDir, request.ID, request.RequireStatic)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tempPath)

	if err := integrity.VerifySHA256(ctx, m.client, checksumURL, asset.Name, digest); err != nil {
		return nil, err
	}

	verified, fingerprint, err := m.verifySignature(
		ctx,
		tempPath,
		signatureURL,
		publicKeyURL,
		request.GPGFingerprint,
		request.RequireSignature,
	)
	if err != nil {
		return nil, err
	}

	version := release.Version
	if version == "" {
		version = "latest"
	}

	newState := installState{
		ID:                  request.ID,
		Name:                request.Name,
		Version:             version,
		AssetURL:            asset.URL,
		AssetName:           asset.Name,
		InstallPath:         destination,
		InstallDirSubfolder: request.InstallDirSubfolder,
		SHA256:              digest,
		ChecksumURL:         checksumURL,
		SignatureURL:        signatureURL,
		PublicKeyURL:        publicKeyURL,
		GPGFingerprint:      request.GPGFingerprint,
		SignatureVerified:   verified,
		VerifiedFingerprint: fingerprint,
		UpdatedAt:           time.Now().UTC(),
	}

	if existing && digest == existingHash {
		action := "updated"

		if stateExists &&
			oldState != nil &&
			oldState.Version == version &&
			oldState.AssetURL == asset.URL {
			action = "up-to-date"
		}

		desktopResult, err := m.syncDesktopIntegration(ctx, request, destination, oldState)
		if err != nil {
			return nil, err
		}

		setDesktopState(&newState, request, desktopResult)

		if err := writeState(statePath, newState); err != nil {
			return nil, fmt.Errorf("update installation state: %w", err)
		}

		return &Result{
			Action:              action,
			ID:                  request.ID,
			Name:                request.Name,
			Version:             version,
			Path:                destination,
			SHA256:              digest,
			SignatureVerified:   verified,
			VerifiedFingerprint: fingerprint,
			DesktopPath:         desktopResult.DesktopPath,
			IconPath:            desktopResult.IconPath,
		}, nil
	}

	backupPath := ""

	if existing {
		backupPath, err = backupExisting(destination, installDir, request.ID)
		if err != nil {
			return nil, err
		}
	}

	restoreBackup := func() {
		_ = os.Remove(destination)

		if backupPath != "" {
			_ = os.Rename(backupPath, destination)
		}
	}

	if err := os.Rename(tempPath, destination); err != nil {
		if backupPath != "" {
			_ = os.Rename(backupPath, destination)
		}

		return nil, fmt.Errorf("install binary: %w", err)
	}

	desktopResult, err := m.syncDesktopIntegration(ctx, request, destination, oldState)
	if err != nil {
		restoreBackup()

		return nil, fmt.Errorf("desktop integration: %w", err)
	}

	setDesktopState(&newState, request, desktopResult)

	if err := writeState(statePath, newState); err != nil {
		restoreBackup()
		return nil, fmt.Errorf("save installation state: %w", err)
	}

	if backupPath != "" {
		_ = os.Remove(backupPath)
	}

	action := "installed"
	if existing {
		action = "updated"
	}

	return &Result{
		Action:              action,
		ID:                  request.ID,
		Name:                request.Name,
		Version:             version,
		Path:                destination,
		SHA256:              digest,
		SignatureVerified:   verified,
		VerifiedFingerprint: fingerprint,
		DesktopPath:         desktopResult.DesktopPath,
		IconPath:            desktopResult.IconPath,
	}, nil
}

func selectBinaryAsset(
	assets []discovery.Asset,
	version string,
	assetPattern string,
	architecture string,
) (discovery.Asset, error) {
	filtered := make([]discovery.Asset, 0, len(assets))

	for _, asset := range assets {
		if isNonBinaryAsset(asset.Name) {
			continue
		}

		filtered = append(filtered, asset)
	}

	if assetPattern != "" {
		var err error

		filtered, err = discovery.FilterAssets(filtered, assetPattern)
		if err != nil {
			return discovery.Asset{}, err
		}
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
		return discovery.Asset{}, fmt.Errorf("no standalone binary assets found; use --asset-regex to select an asset")
	}

	return discovery.SelectArchitecture(filtered, architecture, "binary")
}

func isNonBinaryAsset(name string) bool {
	lower := strings.ToLower(name)

	for _, suffix := range []string{
		".appimage",
		".tar", ".tar.gz", ".tar.xz", ".tar.zst",
		".tgz", ".txz", ".zip", ".7z",
		".deb", ".rpm", ".pkg.tar.zst", ".pkg.tar.xz",
		".apk", ".dmg", ".msi", ".exe",
		".sha256", ".sha256sum", ".asc", ".sig", ".gpg",
		".txt", ".md", ".json", ".yaml", ".yml",
	} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}

	return strings.Contains(lower, "source code")
}

func (m *Manager) verifySignature(
	ctx context.Context,
	binaryPath string,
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

	if strings.TrimSpace(fingerprint) == "" && required {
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
		return false, "", fmt.Errorf("fetch publisher public key: %w", err)
	}

	verifiedFingerprint, err := integrity.VerifyGPGFile(ctx, signature, binaryPath, publicKey, fingerprint)
	if err != nil {
		return false, "", fmt.Errorf("detached signature verification: %w", err)
	}

	if fingerprint == "" {
		fmt.Fprintln(
			os.Stderr,
			"pkgferry: warning: signature is valid but publisher identity is not pinned",
		)
	}

	return true, verifiedFingerprint, nil
}

func (m *Manager) download(
	ctx context.Context,
	assetURL string,
	installDir string,
	appID string,
	requireStatic bool,
) (string, string, error) {
	parsed, err := integrity.ValidateURL(assetURL)
	if err != nil {
		return "", "", fmt.Errorf("invalid binary download URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", "", fmt.Errorf("create download request: %w", err)
	}

	req.Header.Set("User-Agent", "pkgferry/0.2")
	req.Header.Set("Accept", "application/octet-stream,*/*")

	resp, err := m.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("download binary: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("binary download returned HTTP %s", resp.Status)
	}

	if resp.ContentLength > m.maxBytes {
		return "", "", fmt.Errorf("binary exceeds download size limit")
	}

	file, err := os.CreateTemp(installDir, "."+appID+"-*.tmp")
	if err != nil {
		return "", "", fmt.Errorf("create temporary download: %w", err)
	}

	tempPath := file.Name()
	hash := sha256.New()

	written, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, m.maxBytes+1))
	if err != nil {
		_ = file.Close()
		_ = os.Remove(tempPath)
		return "", "", fmt.Errorf("write binary download: %w", err)
	}

	if written > m.maxBytes {
		_ = file.Close()
		_ = os.Remove(tempPath)
		return "", "", fmt.Errorf("binary exceeds download size limit")
	}

	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(tempPath)
		return "", "", err
	}

	if err := file.Close(); err != nil {
		_ = os.Remove(tempPath)
		return "", "", err
	}

	if err := validateBinary(tempPath, runtime.GOARCH, requireStatic); err != nil {
		_ = os.Remove(tempPath)
		return "", "", err
	}

	if err := os.Chmod(tempPath, 0o755); err != nil {
		_ = os.Remove(tempPath)
		return "", "", fmt.Errorf("set binary permissions: %w", err)
	}

	return tempPath, hex.EncodeToString(hash.Sum(nil)), nil
}

func validateBinary(path string, expectedArch string, requireStatic bool) error {
	file, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("downloaded asset is not a valid ELF executable: %w", err)
	}
	defer file.Close()

	if file.Type != elf.ET_EXEC && file.Type != elf.ET_DYN {
		return fmt.Errorf("downloaded ELF is not an executable")
	}

	expectedMachines := map[string]elf.Machine{
		"amd64":   elf.EM_X86_64,
		"arm64":   elf.EM_AARCH64,
		"arm":     elf.EM_ARM,
		"386":     elf.EM_386,
		"riscv64": elf.EM_RISCV,
	}

	expected, ok := expectedMachines[expectedArch]
	if !ok {
		return fmt.Errorf("unsupported host architecture %q", expectedArch)
	}

	if file.Machine != expected {
		return fmt.Errorf("binary architecture mismatch: got %s, expected %s", file.Machine, expected)
	}

	if requireStatic {
		for _, program := range file.Progs {
			if program.Type == elf.PT_INTERP {
				return fmt.Errorf("binary is dynamically linked; a static ELF executable was requested")
			}
		}
	}

	return nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()

	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

func backupExisting(destination, directory, id string) (string, error) {
	file, err := os.CreateTemp(directory, "."+id+"-backup-*")
	if err != nil {
		return "", fmt.Errorf("create installation backup: %w", err)
	}

	backupPath := file.Name()

	if err := file.Close(); err != nil {
		_ = os.Remove(backupPath)
		return "", err
	}

	if err := os.Remove(backupPath); err != nil {
		return "", err
	}

	if err := os.Rename(destination, backupPath); err != nil {
		return "", fmt.Errorf("backup existing binary: %w", err)
	}

	return backupPath, nil
}

func readState(path string) (*installState, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}

		return nil, false, fmt.Errorf("read installation state: %w", err)
	}

	var state installState

	if err := json.Unmarshal(data, &state); err != nil {
		return nil, false, fmt.Errorf("parse installation state %q: %w", path, err)
	}

	return &state, true, nil
}

func writeState(path string, state installState) error {
	dir := filepath.Dir(path)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}

	tempPath := file.Name()
	defer os.Remove(tempPath)

	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return err
	}

	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}

	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}

	if err := file.Close(); err != nil {
		return err
	}

	return os.Rename(tempPath, path)
}
