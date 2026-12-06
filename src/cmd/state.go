package cmd

import (
	"path/filepath"

	"github.com/SmileLulz/pkgferry/src/appdirs"
)

func pkgferryBackendStateDir(backend string) (string, error) {
	stateDir, err := appdirs.StateDir("pkgferry")
	if err != nil {
		return "", err
	}

	return filepath.Join(stateDir, backend), nil
}
