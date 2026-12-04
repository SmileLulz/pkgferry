package appimage

import (
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const defaultMaxDownloadBytes int64 = 4 << 30

var appIDPattern = regexp.MustCompile(
	`^[a-z0-9][a-z0-9._-]{0,63}$`,
)

// Request describes an AppImage installation.
type Request struct {
	ID           string
	Name         string
	ReleaseURL   string
	AssetPattern string
	InstallDir   string
}

// Result describes the outcome of an installation operation.
type Result struct {
	Action  string
	ID      string
	Name    string
	Version string
	Path    string
	SHA256  string
}

// ManagerOptions configures the AppImage manager.
type ManagerOptions struct {
	Client           *http.Client
	StateDir         string
	MaxDownloadBytes int64
}

// Manager installs and updates AppImages.
type Manager struct {
	client   *http.Client
	source   *HTMLSource
	stateDir string
	maxBytes int64
}

// installState records the currently installed application.
type installState struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	AssetURL    string    `json:"asset_url"`
	InstallPath string    `json:"install_path"`
	SHA256      string    `json:"sha256"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// NewManager creates an AppImage manager.
func NewManager(options ManagerOptions) (*Manager, error) {
	if strings.TrimSpace(options.StateDir) == "" {
		return nil, fmt.Errorf("state directory must not be empty")
	}

	stateDir, err := filepath.Abs(options.StateDir)
	if err != nil {
		return nil, fmt.Errorf("resolve state directory: %w", err)
	}

	client := options.Client

	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.ResponseHeaderTimeout = 30 * time.Second

		dialer := &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}

		transport.DialContext = dialer.DialContext

		client = &http.Client{
			Transport: transport,
		}
	}

	client = safeHTTPClient(client)

	maxBytes := options.MaxDownloadBytes

	if maxBytes <= 0 {
		maxBytes = defaultMaxDownloadBytes
	}

	return &Manager{
		client:   client,
		source:   NewHTMLSource(client),
		stateDir: filepath.Clean(stateDir),
		maxBytes: maxBytes,
	}, nil
}

// Install installs or updates an AppImage.
//
// This is intentionally the only installation operation. Running it again
// checks the release page and updates the existing installation if required.
func (m *Manager) Install(
	ctx context.Context,
	request Request,
) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context must not be nil")
	}

	if m == nil || m.source == nil {
		return nil, fmt.Errorf("AppImage manager is not initialized")
	}

	if !appIDPattern.MatchString(request.ID) {
		return nil, fmt.Errorf(
			"invalid application ID %q: use lowercase letters, numbers, "+
				"dots, underscores, and hyphens",
			request.ID,
		)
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

	installDir = filepath.Clean(installDir)

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return nil, fmt.Errorf("create installation directory: %w", err)
	}

	destination := filepath.Join(
		installDir,
		request.ID+".AppImage",
	)

	if err := os.MkdirAll(m.stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create state directory: %w", err)
	}

	statePath := filepath.Join(
		m.stateDir,
		request.ID+".json",
	)

	oldState, stateExists, err := readState(statePath)
	if err != nil {
		return nil, err
	}

	// Check the current destination without following symlinks.
	existing := false
	var existingHash string

	info, err := os.Lstat(destination)

	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf(
				"installation destination is a symbolic link: %s",
				destination,
			)
		}

		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf(
				"installation destination is not a regular file: %s",
				destination,
			)
		}

		existing = true

		existingHash, err = fileSHA256(destination)
		if err != nil {
			return nil, fmt.Errorf("inspect existing AppImage: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect installation destination: %w", err)
	}

	// Discover the appropriate release asset.
	release, err := m.source.Resolve(
		ctx,
		request.ReleaseURL,
		request.AssetPattern,
		runtime.GOARCH,
	)
	if err != nil {
		return nil, fmt.Errorf("resolve AppImage release: %w", err)
	}

	// A known immutable release with a matching local hash can be skipped.
	// Unknown versions intentionally don't use this shortcut.
	if existing &&
		stateExists &&
		release.Version != "latest" &&
		oldState.Version == release.Version &&
		oldState.AssetURL == release.AssetURL &&
		oldState.SHA256 != "" &&
		existingHash == oldState.SHA256 {

		return &Result{
			Action:  "up-to-date",
			ID:      request.ID,
			Name:    request.Name,
			Version: release.Version,
			Path:    destination,
			SHA256:  existingHash,
		}, nil
	}

	tempPath, digest, err := m.download(
		ctx,
		release.AssetURL,
		installDir,
		request.ID,
	)
	if err != nil {
		return nil, err
	}

	defer os.Remove(tempPath)

	newState := installState{
		ID:          request.ID,
		Name:        request.Name,
		Version:     release.Version,
		AssetURL:    release.AssetURL,
		InstallPath: destination,
		SHA256:      digest,
		UpdatedAt:   time.Now().UTC(),
	}

	// Generic release pages may not expose a version or may use a stable
	// download URL. Compare actual content instead of reinstalling identical
	// files on every invocation.
	if existing &&
		stateExists &&
		oldState.SHA256 != "" &&
		oldState.SHA256 == digest &&
		existingHash == digest {

		if err := writeState(statePath, newState); err != nil {
			return nil, fmt.Errorf("update installation state: %w", err)
		}

		return &Result{
			Action:  "up-to-date",
			ID:      request.ID,
			Name:    request.Name,
			Version: release.Version,
			Path:    destination,
			SHA256:  digest,
		}, nil
	}

	// Rename is atomic when source and destination are on the same filesystem.
	// The previous installation remains untouched until the new download
	// has been completely received and validated.
	if err := os.Rename(tempPath, destination); err != nil {
		return nil, fmt.Errorf("install AppImage: %w", err)
	}

	action := "installed"

	if existing {
		action = "updated"
	}

	// Save state after successfully replacing the AppImage.
	if err := writeState(statePath, newState); err != nil {
		return nil, fmt.Errorf("save installation state: %w", err)
	}

	return &Result{
		Action:  action,
		ID:      request.ID,
		Name:    request.Name,
		Version: release.Version,
		Path:    destination,
		SHA256:  digest,
	}, nil
}

// download retrieves and validates an AppImage.
//
// The temporary file is created in the installation directory so that
// the final rename doesn't cross filesystems.
func (m *Manager) download(
	ctx context.Context,
	assetURL string,
	installDir string,
	appID string,
) (string, string, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		assetURL,
		nil,
	)
	if err != nil {
		return "", "", fmt.Errorf("create download request: %w", err)
	}

	req.Header.Set("User-Agent", "pkgferry/0.1.0")

	resp, err := m.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("download AppImage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf(
			"AppImage download returned HTTP %s",
			resp.Status,
		)
	}

	if resp.ContentLength > m.maxBytes {
		return "", "", fmt.Errorf(
			"AppImage exceeds the maximum download size",
		)
	}

	file, err := os.CreateTemp(
		installDir,
		"."+appID+"-*.tmp",
	)
	if err != nil {
		return "", "", fmt.Errorf("create temporary download: %w", err)
	}

	tempPath := file.Name()

	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}

	hash := newSHA256()

	writer := io.MultiWriter(file, hash)

	written, err := io.Copy(
		writer,
		io.LimitReader(resp.Body, m.maxBytes+1),
	)
	if err != nil {
		cleanup()
		return "", "", fmt.Errorf("write AppImage download: %w", err)
	}

	if written > m.maxBytes {
		cleanup()
		return "", "", fmt.Errorf("AppImage exceeds the maximum download size")
	}

	if err := file.Sync(); err != nil {
		cleanup()
		return "", "", fmt.Errorf("sync downloaded AppImage: %w", err)
	}

	if err := file.Close(); err != nil {
		cleanup()
		return "", "", fmt.Errorf("close downloaded AppImage: %w", err)
	}

	if err := validateELF(tempPath, runtime.GOARCH); err != nil {
		_ = os.Remove(tempPath)
		return "", "", err
	}

	if err := os.Chmod(tempPath, 0o755); err != nil {
		_ = os.Remove(tempPath)
		return "", "", fmt.Errorf("set AppImage permissions: %w", err)
	}

	return tempPath, hex.EncodeToString(hash.Sum(nil)), nil
}

func validateELF(path string, expectedArch string) error {
	file, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf(
			"downloaded asset is not a valid ELF executable: %w",
			err,
		)
	}
	defer file.Close()

	if file.Type != elf.ET_EXEC && file.Type != elf.ET_DYN {
		return fmt.Errorf("downloaded ELF has an unsupported file type")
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
		return fmt.Errorf(
			"unsupported AppImage architecture %q",
			expectedArch,
		)
	}

	if file.Machine != expected {
		return fmt.Errorf(
			"AppImage architecture mismatch: got %s, expected %s",
			file.Machine,
			expected,
		)
	}

	return nil
}

func newSHA256() hash.Hash {
	return sha256.New()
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
		return nil, false, fmt.Errorf(
			"parse installation state %q: %w",
			path,
			err,
		)
	}

	return &state, true, nil
}

// writeState atomically replaces the state file.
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
