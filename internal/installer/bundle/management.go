package bundle

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/SmileLulz/pkgferry/internal/installer"
	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

func (m *Manager) List() ([]installer.InstalledApplication, error) {
	if m == nil || m.stateDir == "" {
		return nil, fmt.Errorf("bundle manager is not initialized")
	}

	return installer.ReadInstalledApplications(m.stateDir, installer.Bundle)
}

func preserveUnmanagedEntries(
	oldRoot string,
	newRoot string,
	oldFiles []string,
	oldDirectories []string,
	newFiles []string,
) error {
	oldManaged := make(map[string]struct{}, len(oldFiles))
	oldManagedDirs := make(map[string]struct{}, len(oldDirectories))
	newManaged := make(map[string]struct{}, len(newFiles))

	for _, name := range oldFiles {
		oldManaged[name] = struct{}{}
	}

	for _, name := range oldDirectories {
		oldManagedDirs[name] = struct{}{}
	}

	for _, name := range newFiles {
		newManaged[name] = struct{}{}
	}

	var walk func(string) error

	walk = func(relativeDir string) error {
		sourceDir := oldRoot

		if relativeDir != "" {
			sourceDir = filepath.Join(oldRoot, filepath.FromSlash(relativeDir))
		}

		entries, err := os.ReadDir(sourceDir)
		if err != nil {
			return err
		}

		for _, entry := range entries {
			relative := entry.Name()

			if relativeDir != "" {
				relative = relativeDir + "/" + entry.Name()
			}

			if _, managed := oldManaged[relative]; managed {
				continue
			}

			source := filepath.Join(sourceDir, entry.Name())
			destination := filepath.Join(newRoot, filepath.FromSlash(relative))

			info, err := os.Lstat(source)
			if err != nil {
				return err
			}

			if info.IsDir() {
				if _, isNewFile := newManaged[relative]; isNewFile {
					return fmt.Errorf(
						"new bundle file conflicts with existing user directory %q",
						relative,
					)
				}

				if _, wasManaged := oldManagedDirs[relative]; !wasManaged {
					if err := ensureDestinationDirectory(destination); err != nil {
						return err
					}
				} else {
					if targetInfo, err := os.Lstat(destination); err == nil {
						if !targetInfo.IsDir() ||
							targetInfo.Mode()&os.ModeSymlink != 0 {
							return fmt.Errorf(
								"existing managed directory conflicts with new bundle entry %q",
								relative,
							)
						}
					} else if !errors.Is(err, os.ErrNotExist) {
						return err
					}
				}

				if err := walk(relative); err != nil {
					return err
				}

				continue
			}

			if _, isNewManaged := newManaged[relative]; isNewManaged {
				return fmt.Errorf(
					"new bundle file would overwrite unrelated user data: %q",
					relative,
				)
			}

			if err := copyUnmanagedEntry(source, destination, info); err != nil {
				return fmt.Errorf(
					"preserve user data %q: %w",
					relative,
					err,
				)
			}
		}

		return nil
	}

	return walk("")
}

func ensureDestinationDirectory(path string) error {
	info, err := os.Lstat(path)

	if errors.Is(err, os.ErrNotExist) {
		return os.MkdirAll(path, 0o755)
	}

	if err != nil {
		return err
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("destination is not a real directory: %s", path)
	}

	return nil
}

func copyUnmanagedEntry(
	source string,
	destination string,
	info os.FileInfo,
) error {
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("destination already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(source)
		if err != nil {
			return err
		}

		return os.Symlink(target, destination)
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("unsupported user-data file type")
	}

	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	output, err := os.OpenFile(
		destination,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		info.Mode().Perm(),
	)
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()

	if copyErr != nil {
		_ = os.Remove(destination)
		return copyErr
	}

	if closeErr != nil {
		_ = os.Remove(destination)
		return closeErr
	}

	return nil
}

func safeManagedPath(root, relative string) (string, error) {
	clean, err := archiveRelativePath(relative)
	if err != nil || clean == "" || clean != relative {
		return "", fmt.Errorf("invalid managed path %q", relative)
	}

	current := root
	parts := strings.Split(clean, "/")

	for _, component := range parts[:len(parts)-1] {
		current = filepath.Join(current, component)

		info, err := os.Lstat(current)
		if err != nil {
			return "", err
		}

		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf(
				"refusing to traverse an unsafe installation directory",
			)
		}
	}

	target := filepath.Join(root, filepath.FromSlash(clean))

	relativeToRoot, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(relativeToRoot) {
		return "", fmt.Errorf("managed path escapes installation directory")
	}

	return target, nil
}

func (m *Manager) Uninstall(
	id string,
) (*installer.InstalledApplication, error) {
	if m == nil || m.stateDir == "" {
		return nil, fmt.Errorf("bundle manager is not initialized")
	}

	if !installedBundleIDPattern.MatchString(id) {
		return nil, fmt.Errorf("invalid bundle ID %q", id)
	}

	statePath := filepath.Join(m.stateDir, id+".json")

	state, exists, err := m.loadState(statePath, id)
	if err != nil {
		return nil, err
	}

	if !exists || state == nil {
		return nil, fmt.Errorf("bundle %q is not installed", id)
	}

	if !filepath.IsAbs(state.InstallPath) {
		return nil, fmt.Errorf("recorded bundle installation path is not absolute")
	}

	installPath := filepath.Clean(state.InstallPath)

	if filepath.Base(installPath) != id {
		return nil, fmt.Errorf("recorded bundle installation path is invalid")
	}

	info, err := os.Lstat(installPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect bundle installation: %w", err)
	}

	if err == nil &&
		(!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		return nil, fmt.Errorf("refusing to remove an unsafe bundle installation directory")
	}

	if err := validateStateManifest(state.Files, state.Directories); err != nil {
		return nil, fmt.Errorf("invalid bundle installation manifest: %w", err)
	}

	if err := desktopintegration.RemoveManaged(id, state.DesktopPath, state.IconPath); err != nil {
		return nil, fmt.Errorf("remove bundle desktop integration: %w", err)
	}

	if err == nil {
		for _, relative := range state.Files {
			target, err := safeManagedPath(installPath, relative)

			if errors.Is(err, os.ErrNotExist) {
				continue
			}

			if err != nil {
				continue
			}

			fileInfo, err := os.Lstat(target)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("inspect managed bundle file: %w", err)
			}

			if !fileInfo.Mode().IsRegular() ||
				fileInfo.Mode()&os.ModeSymlink != 0 {
				continue
			}

			if err := os.Remove(target); err != nil {
				return nil, fmt.Errorf("remove managed bundle file: %w", err)
			}
		}

		directories := append([]string(nil), state.Directories...)

		sort.Slice(directories, func(i, j int) bool {
			return strings.Count(directories[i], "/") >
				strings.Count(directories[j], "/")
		})

		for _, relative := range directories {
			target, err := safeManagedPath(installPath, relative)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				continue
			}

			dirInfo, err := os.Lstat(target)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}

			if !dirInfo.IsDir() || dirInfo.Mode()&os.ModeSymlink != 0 {
				continue
			}

			_ = os.Remove(target)
		}

		_ = os.Remove(installPath)
	}

	if err := os.Remove(statePath); err != nil {
		return nil, fmt.Errorf("remove bundle state: %w", err)
	}

	return &installer.InstalledApplication{
		Backend:   installer.Bundle,
		ID:        state.ID,
		Name:      state.Name,
		Version:   state.Version,
		Path:      installPath,
		UpdatedAt: state.UpdatedAt,
	}, nil
}
