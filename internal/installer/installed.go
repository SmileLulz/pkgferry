package installer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var installedIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type InstalledApplication struct {
	Backend     PackageType
	ID          string
	Name        string
	Version     string
	Path        string
	UpdatedAt   time.Time
	DesktopPath string
	IconPath    string
}

type installedStateRecord struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	InstallPath string    `json:"install_path"`
	UpdatedAt   time.Time `json:"updated_at"`
	DesktopPath string    `json:"desktop_path,omitempty"`
	IconPath    string    `json:"icon_path,omitempty"`
}

func ReadInstalledApplications(
	stateDir string,
	backend PackageType,
) ([]InstalledApplication, error) {
	if strings.TrimSpace(stateDir) == "" {
		return nil, fmt.Errorf("state directory must not be empty")
	}

	switch backend {
	case AppImage, Binary, Bundle:
	default:
		return nil, fmt.Errorf("unsupported backend %q", backend)
	}

	stateDir, err := filepath.Abs(stateDir)
	if err != nil {
		return nil, fmt.Errorf("resolve state directory: %w", err)
	}

	entries, err := os.ReadDir(stateDir)
	if errors.Is(err, os.ErrNotExist) {
		return []InstalledApplication{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s state directory: %w", backend, err)
	}

	applications := make([]InstalledApplication, 0)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		id := strings.TrimSuffix(entry.Name(), ".json")
		if !installedIDPattern.MatchString(id) {
			return nil, fmt.Errorf("invalid application state filename %q", entry.Name())
		}

		statePath := filepath.Join(stateDir, entry.Name())

		info, err := os.Lstat(statePath)
		if err != nil {
			return nil, fmt.Errorf("inspect state file %q: %w", statePath, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("application state %q is not a regular file", statePath)
		}

		data, err := os.ReadFile(statePath)
		if err != nil {
			return nil, fmt.Errorf("read state file %q: %w", statePath, err)
		}

		var state installedStateRecord
		if err := json.Unmarshal(data, &state); err != nil {
			return nil, fmt.Errorf("parse state file %q: %w", statePath, err)
		}

		if state.ID != id {
			return nil, fmt.Errorf(
				"application ID mismatch in state file %q: got %q", statePath, state.ID,
			)
		}

		if strings.TrimSpace(state.Name) == "" {
			return nil, fmt.Errorf("application name is missing in %q", statePath)
		}

		if strings.TrimSpace(state.InstallPath) == "" {
			return nil, fmt.Errorf("installation path is missing in %q", statePath)
		}

		if !filepath.IsAbs(state.InstallPath) {
			return nil, fmt.Errorf("installation path in %q is not absolute", statePath)
		}

		applications = append(applications, InstalledApplication{
			Backend:     backend,
			ID:          state.ID,
			Name:        state.Name,
			Version:     state.Version,
			Path:        state.InstallPath,
			UpdatedAt:   state.UpdatedAt,
			DesktopPath: state.DesktopPath,
			IconPath:    state.IconPath,
		})
	}

	sort.Slice(applications, func(i, j int) bool {
		left := strings.ToLower(applications[i].Name)
		right := strings.ToLower(applications[j].Name)

		if left == right {
			return applications[i].ID < applications[j].ID
		}

		return left < right
	})

	return applications, nil
}
