package cli

import (
	"path/filepath"

	"github.com/SmileLulz/pkgferry/internal/appdirs"
)

func pkgferryBackendStateDir(backend string) (string, error) {
	stateDir, err := appdirs.StateDir("pkgferry")
	if err != nil {
		return "", err
	}

	return filepath.Join(stateDir, backend), nil
}
