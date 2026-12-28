package appimage

import (
	"context"
	"fmt"

	desktopintegration "github.com/SmileLulz/pkgferry/internal/installer/desktop"
)

func installDesktopIntegration(
	id string,
	name string,
	executable string,
	prepared *preparedDesktop,
) (*desktopintegration.Result, error) {
	if prepared == nil {
		return nil, fmt.Errorf("desktop metadata is nil")
	}

	return desktopintegration.Install(desktopintegration.Options{
		ID:         id,
		Name:       name,
		Executable: executable,
		Metadata: desktopintegration.Metadata{
			Comment:     prepared.Metadata.Comment,
			GenericName: prepared.Metadata.GenericName,
			Categories:  prepared.Metadata.Categories,
			Terminal:    prepared.Metadata.Terminal,
			FieldCode:   prepared.Metadata.FieldCode,
			AppImage:    true,
		},
		Icon: prepared.Icon,
	})
}

func (m *Manager) syncDesktopIntegration(
	ctx context.Context,
	request Request,
	imagePath string,
	previous *installState,
) (*desktopintegration.Result, error) {
	if !request.DesktopIntegration {
		if previous != nil {
			if err := desktopintegration.RemoveManaged(
				request.ID,
				previous.DesktopPath,
				previous.IconPath,
			); err != nil {
				return nil, fmt.Errorf("remove previous desktop integration: %w", err)
			}
		}

		return &desktopintegration.Result{}, nil
	}

	prepared, err := prepareDesktopIntegration(ctx, request, imagePath, m.client)
	if err != nil {
		return nil, fmt.Errorf("prepare desktop integration: %w", err)
	}

	if request.Description != "" {
		prepared.Metadata.Comment = request.Description
	}

	if prepared.Metadata.Comment != "" {
		prepared.Metadata.GenericName = ""
	}

	result, err := installDesktopIntegration(request.ID, request.Name, imagePath, prepared)
	if err != nil {
		return nil, fmt.Errorf("install desktop integration: %w", err)
	}

	if previous != nil {
		if err := desktopintegration.RemoveOldIcon(
			request.ID,
			previous.IconPath,
			result.IconPath,
		); err != nil {
			return nil, fmt.Errorf("remove old application icon: %w", err)
		}
	}

	return result, nil
}

func setDesktopState(state *installState, request Request, result *desktopintegration.Result) {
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
