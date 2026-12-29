package binary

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
	executable string,
	previous *installState,
) (*desktopintegration.Result, error) {
	if !request.DesktopIntegration {
		if previous != nil {
			if err := desktopintegration.RemoveManaged(
				request.ID,
				previous.DesktopPath,
				previous.IconPath,
			); err != nil {
				return nil, fmt.Errorf(
					"remove previous desktop integration: %w",
					err,
				)
			}
		}

		return &desktopintegration.Result{}, nil
	}

	var icon []byte

	if request.IconURL != "" {
		var err error

		icon, err = desktopintegration.FetchIcon(
			ctx,
			m.client,
			request.IconURL,
		)
		if err != nil {
			return nil, err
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
				Categories:       "Utility;",
				WorkingDirectory: filepath.Dir(executable),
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
			return nil, fmt.Errorf(
				"remove old application icon: %w",
				err,
			)
		}
	}

	return result, nil
}

func setDesktopState(
	state *installState,
	request Request,
	result *desktopintegration.Result,
) {
	state.DesktopPath = ""
	state.IconPath = ""
	state.IconURL = ""

	if result != nil {
		state.DesktopPath = result.DesktopPath
		state.IconPath = result.IconPath
	}

	if request.DesktopIntegration {
		state.IconURL = request.IconURL
	}
}
