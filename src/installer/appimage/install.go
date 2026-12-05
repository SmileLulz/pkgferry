package appimage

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

	"github.com/SmileLulz/pkgferry/src/installer/integrity"
)

const defaultMaxDownloadBytes int64 = 4 << 30

var appIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type Request struct {
	ID              string
	Name            string
	ReleaseURL      string
	ReleaseTagRegex string
	AssetPattern    string

	InstallDir          string
	InstallDirSubfolder bool

	ChecksumURL      string
	SignatureURL     string
	PublicKeyURL     string
	GPGFingerprint   string
	RequireSignature bool

	IconURL string
}

type Result struct {
	Action      string
	ID          string
	Name        string
	Version     string
	Path        string
	SHA256      string
	DesktopPath string
	IconPath    string
}

type ManagerOptions struct {
	Client           *http.Client
	StateDir         string
	MaxDownloadBytes int64
}

type Manager struct {
	client   *http.Client
	source   *HTMLSource
	stateDir string
	maxBytes int64
}

type installState struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	AssetURL    string `json:"asset_url"`
	AssetName   string `json:"asset_name"`
	InstallPath string `json:"install_path"`
	SHA256      string `json:"sha256"`

	ChecksumURL         string `json:"checksum_url,omitempty"`
	SignatureURL        string `json:"signature_url,omitempty"`
	PublicKeyURL        string `json:"public_key_url,omitempty"`
	GPGFingerprint      string `json:"gpg_fingerprint,omitempty"`
	SignatureVerified   bool   `json:"signature_verified"`
	VerifiedFingerprint string `json:"verified_fingerprint,omitempty"`

	IconURL     string `json:"icon_url,omitempty"`
	DesktopPath string `json:"desktop_path,omitempty"`
	IconPath    string `json:"icon_path,omitempty"`

	UpdatedAt time.Time `json:"updated_at"`
}

func NewManager(options ManagerOptions) (*Manager, error) {
	if strings.TrimSpace(options.StateDir) == "" {
		return nil, fmt.Errorf("state directory must not be empty")
	}

	stateDir, err := filepath.Abs(options.StateDir)
	if err != nil {
		return nil, fmt.Errorf("resolve state directory: %w", err)
	}

	source := NewHTMLSource(options.Client)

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

func (m *Manager) Install(ctx context.Context, request Request) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if m == nil || m.source == nil || m.client == nil {
		return nil, fmt.Errorf("AppImage manager is not initialized")
	}

	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("AppImage installation requires Linux")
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

	installDir, err := filepath.Abs(request.InstallDir)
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

	destination := filepath.Join(installDir, request.ID+".AppImage")

	statePath := filepath.Join(m.stateDir, request.ID+".json")

	var (
		existing     bool
		existingHash string
	)

	info, err := os.Lstat(destination)

	switch {
	case err == nil:
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("installation destination is a symbolic link")
		}

		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("installation destination is not a regular file")
		}

		existing = true

		existingHash, err = fileSHA256(destination)
		if err != nil {
			return nil, fmt.Errorf("inspect existing AppImage: %w", err)
		}

	case errors.Is(err, os.ErrNotExist):
		existing = false

	default:
		return nil, fmt.Errorf("inspect installation destination: %w", err)
	}

	oldState, stateExists, err := readState(statePath)
	if err != nil {
		return nil, err
	}

	release, err := m.source.ResolveWithOptions(
		ctx, ResolveOptions{
			ReleaseURL:      request.ReleaseURL,
			ReleaseTagRegex: request.ReleaseTagRegex,
			AssetPattern:    request.AssetPattern,
			Architecture:    runtime.GOARCH,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("resolve release: %w", err)
	}

	checksumURL := request.ChecksumURL
	if checksumURL == "" {
		checksumURL = release.ChecksumURL
	}

	signatureURL := request.SignatureURL
	if signatureURL == "" {
		signatureURL = release.SignatureURL
	}

	publicKeyURL := request.PublicKeyURL
	if publicKeyURL == "" {
		publicKeyURL = release.PublicKeyURL
	}

	if existing &&
		stateExists &&
		release.Version != "latest" &&
		oldState.Version == release.Version &&
		oldState.AssetURL == release.AssetURL &&
		oldState.SHA256 != "" &&
		existingHash == oldState.SHA256 {

		if checksumURL != "" {
			if err := integrity.VerifySHA256(
				ctx,
				m.client,
				checksumURL,
				release.AssetName,
				existingHash,
			); err != nil {
				return nil, err
			}
		}

		verified, fingerprint, err := m.verifySignatures(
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

		if request.RequireSignature && !verified {
			return nil, fmt.Errorf("required publisher signature was not verified")
		}

		desktop, err := prepareDesktopIntegration(ctx, request, destination, m.client)
		if err != nil {
			return nil, fmt.Errorf("prepare desktop integration: %w", err)
		}

		desktopResult, err := installDesktopIntegration(request.ID, request.Name, destination, desktop)
		if err != nil {
			return nil, fmt.Errorf("refresh desktop integration: %w", err)
		}

		if err := removeOldManagedIcon(oldState.IconPath, desktopResult.IconPath); err != nil {
			return nil, err
		}

		oldState.Name = request.Name
		oldState.ChecksumURL = checksumURL
		oldState.SignatureURL = signatureURL
		oldState.PublicKeyURL = publicKeyURL
		oldState.GPGFingerprint = request.GPGFingerprint
		oldState.SignatureVerified = verified
		oldState.VerifiedFingerprint = fingerprint
		oldState.IconURL = request.IconURL
		oldState.DesktopPath = desktopResult.DesktopPath
		oldState.IconPath = desktopResult.IconPath
		oldState.UpdatedAt = time.Now().UTC()

		if err := writeState(statePath, *oldState); err != nil {
			return nil, fmt.Errorf("update installation state: %w", err)
		}

		return &Result{
			Action:      "up-to-date",
			ID:          request.ID,
			Name:        request.Name,
			Version:     release.Version,
			Path:        destination,
			SHA256:      existingHash,
			DesktopPath: desktopResult.DesktopPath,
			IconPath:    desktopResult.IconPath,
		}, nil
	}

	tempPath, digest, err := m.download(ctx, release.AssetURL, installDir, request.ID)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tempPath)

	if checksumURL != "" {
		if err := integrity.VerifySHA256(
			ctx,
			m.client,
			checksumURL,
			release.AssetName,
			digest,
		); err != nil {
			return nil, err
		}
	}

	verified, fingerprint, err := m.verifySignatures(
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

	if request.RequireSignature && !verified {
		return nil, fmt.Errorf("required publisher signature was not verified")
	}

	version := release.Version
	if version == "" {
		version = "latest"
	}

	newState := installState{
		ID:                  request.ID,
		Name:                request.Name,
		Version:             version,
		AssetURL:            release.AssetURL,
		AssetName:           release.AssetName,
		InstallPath:         destination,
		SHA256:              digest,
		ChecksumURL:         checksumURL,
		SignatureURL:        signatureURL,
		PublicKeyURL:        publicKeyURL,
		GPGFingerprint:      request.GPGFingerprint,
		SignatureVerified:   verified,
		VerifiedFingerprint: fingerprint,
		IconURL:             request.IconURL,
		UpdatedAt:           time.Now().UTC(),
	}

	desktop, err := prepareDesktopIntegration(ctx, request, tempPath, m.client)
	if err != nil {
		return nil, fmt.Errorf("prepare desktop integration: %w", err)
	}

	if existing && digest == existingHash {
		desktopResult, err := installDesktopIntegration(request.ID, request.Name, destination, desktop)
		if err != nil {
			return nil, fmt.Errorf("refresh desktop integration: %w", err)
		}

		if stateExists {
			if err := removeOldManagedIcon(oldState.IconPath, desktopResult.IconPath); err != nil {
				return nil, err
			}
		}

		newState.DesktopPath = desktopResult.DesktopPath
		newState.IconPath = desktopResult.IconPath

		if err := writeState(statePath, newState); err != nil {
			return nil, fmt.Errorf("update installation state: %w", err)
		}

		return &Result{
			Action:      "up-to-date",
			ID:          request.ID,
			Name:        request.Name,
			Version:     version,
			Path:        destination,
			SHA256:      digest,
			DesktopPath: desktopResult.DesktopPath,
			IconPath:    desktopResult.IconPath,
		}, nil
	}

	var backupPath string

	if existing {
		backup, err := os.CreateTemp(installDir, "."+request.ID+"-backup-*")
		if err != nil {
			return nil, fmt.Errorf("create installation backup: %w", err)
		}

		backupPath = backup.Name()

		if err := backup.Close(); err != nil {
			_ = os.Remove(backupPath)
			return nil, err
		}

		if err := os.Remove(backupPath); err != nil {
			return nil, err
		}

		if err := os.Rename(destination, backupPath); err != nil {
			return nil, fmt.Errorf("backup existing AppImage: %w", err)
		}
	}

	restoreBackup := func() {
		if backupPath == "" {
			_ = os.Remove(destination)
			return
		}

		_ = os.Remove(destination)
		_ = os.Rename(backupPath, destination)
	}

	if err := os.Rename(tempPath, destination); err != nil {
		if backupPath != "" {
			_ = os.Rename(backupPath, destination)
		}

		return nil, fmt.Errorf("install AppImage: %w", err)
	}

	desktopResult, err := installDesktopIntegration(request.ID, request.Name, destination, desktop)
	if err != nil {
		restoreBackup()

		return nil, fmt.Errorf(
			"desktop integration failed; previous AppImage was restored: %w",
			err,
		)
	}

	if stateExists {
		if err := removeOldManagedIcon(oldState.IconPath, desktopResult.IconPath); err != nil {
			return nil, fmt.Errorf("remove obsolete icon: %w", err)
		}
	}

	newState.DesktopPath = desktopResult.DesktopPath
	newState.IconPath = desktopResult.IconPath

	if err := writeState(statePath, newState); err != nil {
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
		Action:      action,
		ID:          request.ID,
		Name:        request.Name,
		Version:     version,
		Path:        destination,
		SHA256:      digest,
		DesktopPath: desktopResult.DesktopPath,
		IconPath:    desktopResult.IconPath,
	}, nil
}

func (m *Manager) verifySignatures(
	ctx context.Context,
	imagePath string,
	signatureURL string,
	publicKeyURL string,
	fingerprint string,
	required bool,
) (bool, string, error) {
	embedded, err := embeddedSignature(imagePath)
	if err != nil {
		return false, "", err
	}

	var detachedSignature []byte

	if signatureURL != "" {
		detachedSignature, err = integrity.FetchResource(
			ctx,
			m.client,
			signatureURL,
			integrity.MaxSignatureSize,
		)
	}

	publicKey := []byte(nil)

	if embedded != nil {
		publicKey = embedded.PublicKey
	}

	if publicKeyURL != "" {
		publicKey, err = integrity.FetchResource(
			ctx,
			m.client,
			publicKeyURL,
			integrity.MaxPublicKeySize,
		)
		if err != nil {
			return false, "", fmt.Errorf("fetch publisher public key: %w", err)
		}
	}

	hasEmbedded := embedded != nil && len(embedded.Signature) > 0
	hasDetached := len(detachedSignature) > 0

	if !hasEmbedded && !hasDetached {
		if required {
			return false, "", fmt.Errorf("signature required, but no signature was found")
		}

		return false, "", nil
	}

	if required && strings.TrimSpace(fingerprint) == "" {
		return false, "", fmt.Errorf("signature enforcement requires a pinned GPG fingerprint")
	}

	if len(publicKey) == 0 {
		if required {
			return false, "", fmt.Errorf("signature enforcement requires a publisher public key")
		}

		fmt.Fprintln(
			os.Stderr,
			"pkgferry: warning: signature found but no publisher key is available; verification skipped",
		)

		return false, "", nil
	}

	var verifiedFingerprint string

	if hasDetached {
		value, err := verifyGPGFile(
			ctx,
			detachedSignature,
			imagePath,
			publicKey,
			fingerprint,
		)
		if err != nil {
			return false, "", fmt.Errorf("detached signature verification: %w", err)
		}

		verifiedFingerprint = value
	}

	if hasEmbedded {
		value, err := verifyEmbeddedSignature(ctx, imagePath, embedded, fingerprint)
		if err != nil {
			if !errors.Is(err, errEmbeddedDigestOnly) {
				return false, "", err
			}

			fmt.Fprintln(os.Stderr, "pkgferry: warning: embedded SHA-256 is not a cryptographic signature")
		} else {
			verifiedFingerprint = value
		}
	}

	if verifiedFingerprint == "" {
		if required {
			return false, "", fmt.Errorf("no cryptographically valid publisher signature was verified")
		}

		return false, "", nil
	}

	if fingerprint == "" {
		fmt.Fprintln(os.Stderr, "pkgferry: warning: signature is valid but publisher identity is not pinned")
	}

	return true, verifiedFingerprint, nil
}

func (m *Manager) download(
	ctx context.Context,
	assetURL string,
	installDir string,
	appID string,
) (string, string, error) {
	if _, err := integrity.ValidateURL(assetURL); err != nil {
		return "", "", fmt.Errorf("invalid AppImage download URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return "", "", fmt.Errorf("create download request: %w", err)
	}

	req.Header.Set("User-Agent", "pkgferry/0.1.0")
	req.Header.Set("Accept", "application/octet-stream,*/*")

	resp, err := m.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("download AppImage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("AppImage download returned HTTP %s", resp.Status)
	}

	if resp.ContentLength > m.maxBytes {
		return "", "", fmt.Errorf("AppImage exceeds download size limit")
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
		return "", "", fmt.Errorf("write AppImage download: %w", err)
	}

	if written > m.maxBytes {
		_ = file.Close()
		_ = os.Remove(tempPath)
		return "", "", fmt.Errorf("AppImage exceeds download size limit")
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

	if err := validateAppImage(tempPath, runtime.GOARCH); err != nil {
		_ = os.Remove(tempPath)
		return "", "", err
	}

	if err := os.Chmod(tempPath, 0o755); err != nil {
		_ = os.Remove(tempPath)
		return "", "", fmt.Errorf("set AppImage permissions: %w", err)
	}

	return tempPath, hex.EncodeToString(hash.Sum(nil)), nil
}

func validateAppImage(path string, expectedArch string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	var magic [11]byte

	if _, err := io.ReadFull(file, magic[:]); err != nil {
		return fmt.Errorf("downloaded file is incomplete")
	}

	if string(magic[:4]) != "\x7fELF" {
		return fmt.Errorf("downloaded asset is not an ELF executable")
	}

	if string(magic[8:11]) != "AI\x01" && string(magic[8:11]) != "AI\x02" {
		return fmt.Errorf("downloaded ELF is not a recognized AppImage")
	}

	elfFile, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("invalid AppImage ELF: %w", err)
	}
	defer elfFile.Close()

	if elfFile.Type != elf.ET_EXEC && elfFile.Type != elf.ET_DYN {
		return fmt.Errorf("unsupported AppImage ELF file type")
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

	if elfFile.Machine != expected {
		return fmt.Errorf("AppImage architecture mismatch: got %s, expected %s", elfFile.Machine, expected)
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
