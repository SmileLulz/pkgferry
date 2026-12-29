package bundle

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

func (m *Manager) syncDesktopIntegration(
	ctx context.Context,
	request Request,
	installPath string,
	previous *installState,
) (*desktopintegration.Result, error) {
	if !request.DesktopIntegration {
		return &desktopintegration.Result{}, nil
	}

	executable := filepath.Join(
		installPath,
		filepath.FromSlash(request.Entrypoint),
	)

	var icon []byte

	if request.IconURL != "" {
		var err error

		icon, err = desktopintegration.FetchIcon(
			ctx,
			m.client,
			request.IconURL,
		)
		if err != nil {
			return nil, fmt.Errorf("fetch bundle application icon: %w", err)
		}
	}

	launcherExecutable := ""

	if runtime.GOOS == "darwin" {
		var err error

		launcherExecutable, err = os.Executable()
		if err != nil {
			return nil, err
		}
	}

	result, err := desktopintegration.Install(
		desktopintegration.Options{
			ID:                 request.ID,
			Name:               request.Name,
			Executable:         executable,
			LauncherExecutable: launcherExecutable,
			Metadata: desktopintegration.Metadata{
				Comment:          request.Description,
				GenericName:      "Application",
				Categories:       request.Categories,
				Terminal:         request.Terminal,
				WorkingDirectory: installPath,
			},
			Icon: icon,
		},
	)
	if err != nil {
		return nil, err
	}

	if previous != nil {
		if err := desktopintegration.RemoveOldIcon(
			request.ID,
			previous.IconPath,
			result.IconPath,
		); err != nil {
			return result, fmt.Errorf("remove previous application icon: %w", err)
		}
	}

	return result, nil
}

func (m *Manager) restorePreviousDesktop(
	ctx context.Context,
	previous *installState,
) error {
	if previous == nil || previous.DesktopPath == "" {
		return nil
	}

	executable := filepath.Join(
		previous.InstallPath,
		filepath.FromSlash(previous.Entrypoint),
	)

	var icon []byte

	if previous.IconURL != "" {
		var err error

		icon, err = desktopintegration.FetchIcon(
			ctx,
			m.client,
			previous.IconURL,
		)

		if err != nil && previous.IconPath != "" {
			icon, err = os.ReadFile(previous.IconPath)
		}

		if err != nil {
			return fmt.Errorf("restore previous application icon: %w", err)
		}
	} else if previous.IconPath != "" {
		var err error

		icon, err = os.ReadFile(previous.IconPath)
		if err != nil {
			return err
		}
	}

	launcherExecutable := ""

	if runtime.GOOS == "darwin" {
		var err error

		launcherExecutable, err = os.Executable()
		if err != nil {
			return err
		}
	}

	_, err := desktopintegration.Install(
		desktopintegration.Options{
			ID:                 previous.ID,
			Name:               previous.Name,
			Executable:         executable,
			LauncherExecutable: launcherExecutable,
			Metadata: desktopintegration.Metadata{
				Comment:          previous.Description,
				GenericName:      "Application",
				Categories:       previous.Categories,
				Terminal:         previous.Terminal,
				WorkingDirectory: previous.InstallPath,
			},
			Icon: icon,
		},
	)

	return err
}
