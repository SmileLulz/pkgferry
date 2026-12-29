package bundle

import (
	"context"
	"crypto/sha256"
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
	"sort"
	"strings"
	"time"

	"github.com/SmileLulz/pkgferry/internal/appdirs"
	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
	"github.com/SmileLulz/pkgferry/internal/installer/integrity"
	appversion "github.com/SmileLulz/pkgferry/internal/version"
)

const defaultMaxDownloadBytes int64 = 8 << 30

type Request struct {
	ID              string
	Name            string
	Description     string
	ReleaseURL      string
	ReleaseTagRegex string
	AssetPattern    string
	InstallDir      string
	Entrypoint      string

	ChecksumURL      string
	SignatureURL     string
	PublicKeyURL     string
	GPGFingerprint   string
	RequireSignature bool

	DesktopIntegration bool
	IconURL            string
	Terminal           bool
	Categories         string
}

type Result struct {
	Action              string
	ID                  string
	Name                string
	Version             string
	Path                string
	InstallDir          string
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
	ArchiveLimits    ArchiveLimits
}

type Manager struct {
	client   *http.Client
	source   *discovery.Source
	stateDir string
	maxBytes int64
	limits   ArchiveLimits
}

type installState struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Version             string    `json:"version"`
	AssetURL            string    `json:"asset_url"`
	AssetName           string    `json:"asset_name"`
	Description         string    `json:"description,omitempty"`
	Terminal            bool      `json:"terminal,omitempty"`
	Categories          string    `json:"categories,omitempty"`
	IconURL             string    `json:"icon_url,omitempty"`
	DesktopPath         string    `json:"desktop_path,omitempty"`
	IconPath            string    `json:"icon_path,omitempty"`
	InstallPath         string    `json:"install_path"`
	Entrypoint          string    `json:"entrypoint"`
	Files               []string  `json:"files"`
	Directories         []string  `json:"directories"`
	SHA256              string    `json:"sha256"`
	ChecksumURL         string    `json:"checksum_url,omitempty"`
	SignatureURL        string    `json:"signature_url,omitempty"`
	PublicKeyURL        string    `json:"public_key_url,omitempty"`
	GPGFingerprint      string    `json:"gpg_fingerprint,omitempty"`
	SignatureVerified   bool      `json:"signature_verified"`
	VerifiedFingerprint string    `json:"verified_fingerprint,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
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
		limits:   options.ArchiveLimits,
	}, nil
}

func (m *Manager) Install(
	ctx context.Context,
	request Request,
) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if m == nil || m.source == nil || m.client == nil {
		return nil, fmt.Errorf("bundle manager is not initialized")
	}

	if err := validateBundleHost(runtime.GOOS, runtime.GOARCH); err != nil {
		return nil, err
	}

	if !installedBundleIDPattern.MatchString(request.ID) {
		return nil, fmt.Errorf("invalid bundle ID %q", request.ID)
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

	if strings.TrimSpace(request.Entrypoint) == "" {
		return nil, fmt.Errorf("bundle entrypoint must not be empty")
	}

	if request.RequireSignature &&
		strings.TrimSpace(request.GPGFingerprint) == "" {
		return nil, fmt.Errorf(
			"signature enforcement requires a pinned GPG fingerprint",
		)
	}

	entrypoint, err := archiveRelativePath(request.Entrypoint)
	if err != nil || entrypoint == "" {
		return nil, fmt.Errorf("invalid bundle entrypoint %q", request.Entrypoint)
	}

	baseDir, err := appdirs.ExpandHome(request.InstallDir)
	if err != nil {
		return nil, fmt.Errorf("resolve installation directory: %w", err)
	}

	baseDir, err = filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolve installation directory: %w", err)
	}

	baseDir = filepath.Clean(baseDir)

	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create bundle installation directory: %w", err)
	}

	baseInfo, err := os.Lstat(baseDir)
	if err != nil || !baseInfo.IsDir() || baseInfo.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("bundle installation root must be a real directory")
	}

	if err := os.MkdirAll(m.stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create bundle state directory: %w", err)
	}

	installPath := filepath.Join(baseDir, request.ID)
	statePath := filepath.Join(m.stateDir, request.ID+".json")

	oldState, stateExists, err := m.loadState(statePath, request.ID)
	if err != nil {
		return nil, err
	}

	if stateExists {
		if filepath.Clean(oldState.InstallPath) != installPath {
			return nil, fmt.Errorf(
				"recorded bundle installation directory does not match configured directory",
			)
		}

		if err := validateStateManifest(oldState.Files, oldState.Directories); err != nil {
			return nil, fmt.Errorf("invalid previous bundle manifest: %w", err)
		}
	}

	existing := false

	if info, err := os.Lstat(installPath); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf(
				"bundle installation destination is not a real directory",
			)
		}

		if !stateExists {
			return nil, fmt.Errorf(
				"installation directory already exists without pkgferry state: %s",
				installPath,
			)
		}

		existing = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect bundle installation directory: %w", err)
	}

	release, err := m.source.Resolve(ctx, discovery.Options{
		ReleaseURL:      request.ReleaseURL,
		ReleaseTagRegex: request.ReleaseTagRegex,
	})
	if err != nil {
		return nil, fmt.Errorf("resolve bundle release: %w", err)
	}

	asset, err := selectArchiveAssetForHost(
		release.Assets,
		release.Version,
		request.AssetPattern,
		runtime.GOOS,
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

	version := release.Version
	if version == "" {
		version = asset.Version
	}
	if version == "" {
		version = "latest"
	}

	stageDir, err := os.MkdirTemp(baseDir, ".pkgferry-"+request.ID+"-*")
	if err != nil {
		return nil, fmt.Errorf("create bundle staging directory: %w", err)
	}

	keepStage := false

	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	archivePath, digest, err := m.download(ctx, asset.URL, asset.Name, stageDir)
	if err != nil {
		return nil, err
	}

	if err := integrity.VerifySHA256(
		ctx,
		m.client,
		checksumURL,
		asset.Name,
		digest,
	); err != nil {
		return nil, err
	}

	verified, fingerprint, err := m.verifySignature(
		ctx,
		archivePath,
		signatureURL,
		publicKeyURL,
		request.GPGFingerprint,
		request.RequireSignature,
	)
	if err != nil {
		return nil, err
	}

	payloadDir := filepath.Join(stageDir, "payload")

	if err := os.Mkdir(payloadDir, 0o700); err != nil {
		return nil, err
	}

	manifest, err := ExtractArchive(
		ctx,
		archivePath,
		payloadDir,
		m.limits,
	)
	if err != nil {
		return nil, fmt.Errorf("extract bundle archive: %w", err)
	}

	entrypointPath, err := validateExtractedEntrypoint(
		payloadDir,
		entrypoint,
	)
	if err != nil {
		return nil, err
	}

	_ = entrypointPath

	if existing {
		if err := preserveUnmanagedEntries(
			installPath,
			payloadDir,
			oldState.Files,
			oldState.Directories,
			manifest.Files,
		); err != nil {
			return nil, fmt.Errorf("preserve existing application data: %w", err)
		}

		manifest.Directories = mergePaths(
			manifest.Directories,
			oldState.Directories,
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	backupPath := filepath.Join(stageDir, "previous-installation")

	if existing {
		if err := os.Rename(installPath, backupPath); err != nil {
			return nil, fmt.Errorf("backup existing bundle: %w", err)
		}
	}

	restoreBackup := func() error {
		if !existing {
			return nil
		}

		if err := os.Rename(backupPath, installPath); err != nil {
			keepStage = true

			return fmt.Errorf(
				"restore previous bundle from %s: %w",
				backupPath,
				err,
			)
		}

		return nil
	}

	if err := os.Rename(payloadDir, installPath); err != nil {
		if restoreErr := restoreBackup(); restoreErr != nil {
			return nil, fmt.Errorf(
				"activate bundle: %w; rollback failed: %v",
				err,
				restoreErr,
			)
		}

		return nil, fmt.Errorf("activate bundle installation: %w", err)
	}

	newState := installState{
		ID:                  request.ID,
		Name:                request.Name,
		Version:             version,
		AssetURL:            asset.URL,
		AssetName:           asset.Name,
		Description:         request.Description,
		Terminal:            request.Terminal,
		Categories:          request.Categories,
		IconURL:             request.IconURL,
		InstallPath:         installPath,
		Entrypoint:          entrypoint,
		Files:               manifest.Files,
		Directories:         manifest.Directories,
		SHA256:              digest,
		ChecksumURL:         checksumURL,
		SignatureURL:        signatureURL,
		PublicKeyURL:        publicKeyURL,
		GPGFingerprint:      request.GPGFingerprint,
		SignatureVerified:   verified,
		VerifiedFingerprint: fingerprint,
		UpdatedAt:           time.Now().UTC(),
	}

	var desktopResult *desktopintegration.Result

	if request.DesktopIntegration {
		desktopResult, err = m.syncDesktopIntegration(
			ctx,
			request,
			installPath,
			oldState,
		)
		if err != nil {
			if existing {
				_ = os.RemoveAll(installPath)

				if restoreErr := restoreBackup(); restoreErr != nil {
					return nil, fmt.Errorf(
						"desktop integration failed: %w; installation rollback failed: %v",
						err,
						restoreErr,
					)
				}

				_ = m.restorePreviousDesktop(ctx, oldState)
			} else {
				_ = os.RemoveAll(installPath)
			}

			return nil, fmt.Errorf("install bundle desktop integration: %w", err)
		}

		newState.DesktopPath = desktopResult.DesktopPath
		newState.IconPath = desktopResult.IconPath
	}

	if err := writeState(statePath, newState); err != nil {
		if desktopResult != nil {
			_ = desktopintegration.RemoveManaged(
				request.ID,
				desktopResult.DesktopPath,
				desktopResult.IconPath,
			)

			_ = m.restorePreviousDesktop(ctx, oldState)
		}

		if existing {
			_ = os.RemoveAll(installPath)

			if restoreErr := restoreBackup(); restoreErr != nil {
				return nil, fmt.Errorf(
					"save bundle state: %w; installation rollback failed: %v",
					err,
					restoreErr,
				)
			}
		} else {
			_ = os.RemoveAll(installPath)
		}

		return nil, fmt.Errorf("save bundle installation state: %w", err)
	}

	action := "installed"

	if existing {
		action = "updated"

		if oldState.SHA256 == digest &&
			oldState.Version == version &&
			oldState.AssetURL == asset.URL {
			action = "up-to-date"
		}
	}

	if !request.DesktopIntegration && oldState != nil {
		if err := desktopintegration.RemoveManaged(
			request.ID,
			oldState.DesktopPath,
			oldState.IconPath,
		); err != nil {
			return nil, fmt.Errorf(
				"bundle installed but previous desktop integration could not be removed: %w",
				err,
			)
		}
	}

	return &Result{
		Action:              action,
		ID:                  request.ID,
		Name:                request.Name,
		Version:             version,
		DesktopPath:         newState.DesktopPath,
		IconPath:            newState.IconPath,
		Path:                filepath.Join(installPath, filepath.FromSlash(entrypoint)),
		InstallDir:          installPath,
		SHA256:              digest,
		SignatureVerified:   verified,
		VerifiedFingerprint: fingerprint,
	}, nil
}

var installedBundleIDPattern = regexp.MustCompile(
	`^[a-z0-9][a-z0-9._-]{0,63}$`,
)

func validateExtractedEntrypoint(root, relative string) (string, error) {
	relative, err := archiveRelativePath(relative)
	if err != nil || relative == "" {
		return "", fmt.Errorf("invalid extracted entrypoint")
	}

	fullPath := filepath.Join(root, filepath.FromSlash(relative))

	rel, err := filepath.Rel(root, fullPath)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("entrypoint escapes installation directory")
	}

	info, err := os.Lstat(fullPath)
	if err != nil {
		return "", fmt.Errorf(
			"bundle entrypoint %q was not found: %w",
			relative,
			err,
		)
	}

	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("bundle entrypoint must be a regular file")
	}

	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf(
			"bundle entrypoint %q is not executable",
			relative,
		)
	}

	return fullPath, nil
}

func (m *Manager) download(
	ctx context.Context,
	assetURL string,
	assetName string,
	stageDir string,
) (string, string, error) {
	parsed, err := integrity.ValidateURL(assetURL)
	if err != nil {
		return "", "", fmt.Errorf("invalid bundle download URL: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		parsed.String(),
		nil,
	)
	if err != nil {
		return "", "", err
	}

	req.Header.Set("User-Agent", appversion.UserAgent())
	req.Header.Set("Accept", "application/octet-stream,*/*")

	resp, err := m.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("download bundle: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("bundle download returned HTTP %s", resp.Status)
	}

	if resp.ContentLength > m.maxBytes {
		return "", "", fmt.Errorf("bundle archive exceeds download size limit")
	}

	format, err := DetectArchiveFormat(assetName)
	if err != nil {
		return "", "", err
	}

	suffix := archiveFileSuffix(format)
	if suffix == "" {
		return "", "", fmt.Errorf("unsupported archive format %q", format)
	}

	file, err := os.CreateTemp(stageDir, ".pkgferry-archive-*"+suffix)
	if err != nil {
		return "", "", err
	}

	archivePath := file.Name()
	hash := sha256.New()

	written, copyErr := io.Copy(
		io.MultiWriter(file, hash),
		io.LimitReader(resp.Body, m.maxBytes+1),
	)

	closeErr := file.Close()

	if copyErr != nil {
		_ = os.Remove(archivePath)
		return "", "", fmt.Errorf("write downloaded bundle: %w", copyErr)
	}

	if closeErr != nil {
		_ = os.Remove(archivePath)
		return "", "", closeErr
	}

	if written == 0 {
		_ = os.Remove(archivePath)
		return "", "", fmt.Errorf("downloaded bundle is empty")
	}

	if written > m.maxBytes {
		_ = os.Remove(archivePath)
		return "", "", fmt.Errorf("bundle archive exceeds download size limit")
	}

	return archivePath, hex.EncodeToString(hash.Sum(nil)), nil
}

func (m *Manager) verifySignature(
	ctx context.Context,
	archivePath string,
	signatureURL string,
	publicKeyURL string,
	fingerprint string,
	required bool,
) (bool, string, error) {
	if signatureURL == "" {
		if required {
			return false, "", fmt.Errorf(
				"signature required, but no detached signature was found",
			)
		}

		return false, "", nil
	}

	if publicKeyURL == "" {
		return false, "", fmt.Errorf(
			"detached signature was found, but no publisher public key was found",
		)
	}

	signature, err := integrity.FetchResource(
		ctx,
		m.client,
		signatureURL,
		integrity.MaxSignatureSize,
	)
	if err != nil {
		return false, "", fmt.Errorf("fetch bundle signature: %w", err)
	}

	publicKey, err := integrity.FetchResource(
		ctx,
		m.client,
		publicKeyURL,
		integrity.MaxPublicKeySize,
	)
	if err != nil {
		return false, "", fmt.Errorf("fetch publisher key: %w", err)
	}

	verifiedFingerprint, err := integrity.VerifyGPGFile(
		ctx,
		signature,
		archivePath,
		publicKey,
		fingerprint,
	)
	if err != nil {
		return false, "", fmt.Errorf(
			"bundle signature verification: %w",
			err,
		)
	}

	if fingerprint == "" {
		fmt.Fprintln(
			os.Stderr,
			"pkgferry: warning: bundle signature is valid but publisher identity is not pinned",
		)
	}

	return true, verifiedFingerprint, nil
}

func validateStateManifest(files, directories []string) error {
	seen := make(map[string]struct{}, len(files)+len(directories))

	for _, entries := range [][]string{files, directories} {
		for _, entry := range entries {
			clean, err := archiveRelativePath(entry)
			if err != nil || clean == "" || clean != entry {
				return fmt.Errorf("invalid managed path %q", entry)
			}

			if _, exists := seen[entry]; exists {
				return fmt.Errorf("duplicate managed path %q", entry)
			}

			seen[entry] = struct{}{}
		}
	}

	return nil
}

func mergePaths(first, second []string) []string {
	values := make(map[string]struct{}, len(first)+len(second))

	for _, value := range first {
		values[value] = struct{}{}
	}

	for _, value := range second {
		values[value] = struct{}{}
	}

	result := make([]string, 0, len(values))

	for value := range values {
		result = append(result, value)
	}

	sort.Strings(result)
	return result
}

func (m *Manager) loadState(
	statePath string,
	id string,
) (*installState, bool, error) {
	info, err := os.Lstat(statePath)

	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("inspect bundle state: %w", err)
	}

	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, false, fmt.Errorf("bundle state must be a regular file")
	}

	data, err := os.ReadFile(statePath)
	if err != nil {
		return nil, false, fmt.Errorf("read bundle state: %w", err)
	}

	var state installState

	if err := json.Unmarshal(data, &state); err != nil {
		return nil, false, fmt.Errorf("parse bundle state: %w", err)
	}

	if state.ID != id {
		return nil, false, fmt.Errorf("bundle state ID mismatch")
	}

	return &state, true, nil
}

func writeState(statePath string, state installState) error {
	dir := filepath.Dir(statePath)

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, ".bundle-state-*.tmp")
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

	if _, err := os.Lstat(statePath); errors.Is(err, os.ErrNotExist) {
		return os.Rename(tempPath, statePath)
	} else if err != nil {
		return err
	}

	backup, err := os.CreateTemp(dir, ".bundle-state-backup-*.tmp")
	if err != nil {
		return err
	}

	backupPath := backup.Name()

	if err := backup.Close(); err != nil {
		_ = os.Remove(backupPath)
		return err
	}

	if err := os.Remove(backupPath); err != nil {
		return err
	}

	if err := os.Rename(statePath, backupPath); err != nil {
		return fmt.Errorf("backup existing bundle state: %w", err)
	}

	if err := os.Rename(tempPath, statePath); err != nil {
		if restoreErr := os.Rename(backupPath, statePath); restoreErr != nil {
			return fmt.Errorf(
				"replace bundle state: %w; restore previous state: %v",
				err,
				restoreErr,
			)
		}

		return err
	}

	_ = os.Remove(backupPath)

	return nil
}
