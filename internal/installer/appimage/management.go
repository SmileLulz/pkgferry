package appimage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SmileLulz/pkgferry/internal/installer"
	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

func (m *Manager) List() ([]installer.InstalledApplication, error) {
	if m == nil || m.stateDir == "" {
		return nil, fmt.Errorf("AppImage manager is not initialized")
	}

	return installer.ReadInstalledApplications(m.stateDir, installer.AppImage)
}

func (m *Manager) Uninstall(id string) (*installer.InstalledApplication, error) {
	if m == nil || m.stateDir == "" {
		return nil, fmt.Errorf("AppImage manager is not initialized")
	}

	if !appIDPattern.MatchString(id) {
		return nil, fmt.Errorf("invalid application ID %q", id)
	}

	statePath := filepath.Join(m.stateDir, id+".json")

	stateInfo, err := os.Lstat(statePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("AppImage %q is not installed", id)
	}

	if err != nil {
		return nil, fmt.Errorf("inspect AppImage state: %w", err)
	}

	if !stateInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("AppImage state is not a regular file")
	}

	state, exists, err := readState(statePath)
	if err != nil {
		return nil, err
	}

	if !exists || state == nil {
		return nil, fmt.Errorf("AppImage %q is not installed", id)
	}

	if state.ID != id {
		return nil, fmt.Errorf("application ID mismatch in state for %q", id)
	}

	if !filepath.IsAbs(state.InstallPath) {
		return nil, fmt.Errorf("recorded AppImage path is not absolute")
	}

	installPath := filepath.Clean(state.InstallPath)

	if filepath.Base(installPath) != id+".AppImage" {
		return nil, fmt.Errorf("recorded AppImage filename does not match application ID")
	}

	fileInfo, err := os.Lstat(installPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect installed AppImage: %w", err)
	}

	if err == nil {
		if fileInfo.Mode()&os.ModeSymlink != 0 || !fileInfo.Mode().IsRegular() {
			return nil, fmt.Errorf("refusing to remove a non-regular AppImage installation")
		}
	}

	if err := desktopintegration.RemoveManaged(id, state.DesktopPath, state.IconPath); err != nil {
		return nil, fmt.Errorf("remove AppImage desktop integration: %w", err)
	}

	if err == nil {
		if removeErr := os.Remove(installPath); removeErr != nil {
			return nil, fmt.Errorf("remove installed AppImage: %w", removeErr)
		}
	}

	if state.InstallDirSubfolder {
		removeEmptyInstallSubfolder(installPath, state.Name, id)
	}

	if err := os.Remove(statePath); err != nil {
		return nil, fmt.Errorf("remove AppImage state: %w", err)
	}

	return &installer.InstalledApplication{
		Backend:     installer.AppImage,
		ID:          state.ID,
		Name:        state.Name,
		Version:     state.Version,
		Path:        installPath,
		UpdatedAt:   state.UpdatedAt,
		DesktopPath: state.DesktopPath,
		IconPath:    state.IconPath,
	}, nil
}

func removeEmptyInstallSubfolder(installPath, name, id string) {
	installDir := filepath.Dir(installPath)

	expectedName := safeInstallFolderName(name, id)
	if filepath.Base(installDir) != expectedName {
		return
	}

	info, err := os.Lstat(installDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return
	}

	_ = os.Remove(installDir)
}
