package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type scriptData struct {
	ID string
}

var invalidIDCharacters = regexp.MustCompile(`[^a-z0-9._-]+`)

func generateID(filename string) string {
	name := strings.TrimSuffix(filename, filepath.Ext(filename))

	name = strings.ToLower(name)
	name = invalidIDCharacters.ReplaceAllString(name, "-")
	name = strings.Trim(name, "-._")

	if len(name) > 64 {
		name = strings.TrimRight(name[:64], "-._")
	}

	if name == "" {
		return "application"
	}

	return name
}

func writeGeneratedScript(path string, data []byte, force bool) error {
	info, err := os.Lstat(path)

	exists := err == nil

	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("inspect output path: %w", err)
	}

	if exists {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to overwrite a symbolic link")
		}

		if !info.Mode().IsRegular() {
			return fmt.Errorf("output path is not a regular file")
		}

		if !force {
			return fmt.Errorf("file already exists: %s; use --force to overwrite", path)
		}
	}

	if !exists {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
		if err != nil {
			return fmt.Errorf("create installer script: %w", err)
		}

		if _, err := file.Write(data); err != nil {
			_ = file.Close()
			_ = os.Remove(path)
			return err
		}

		if err := file.Sync(); err != nil {
			_ = file.Close()
			_ = os.Remove(path)
			return err
		}

		if err := file.Close(); err != nil {
			_ = os.Remove(path)
			return err
		}

		return nil
	}

	file, err := os.CreateTemp(filepath.Dir(path), ".pkgferry-script-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary installer script: %w", err)
	}

	tempPath := file.Name()
	defer os.Remove(tempPath)

	if err := file.Chmod(0o755); err != nil {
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

	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace installer script: %w", err)
	}

	return nil
}
