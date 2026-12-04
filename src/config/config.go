// Package config loads, validates, and creates pkgferry's TOML configuration.
package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/SmileLulz/pkgferry/src/appdirs"
)

const (
	appName        = "pkgferry"
	configFileName = "config.toml"
)

// Config contains global user-configurable settings.
type Config struct {
	AppImageInstallDir string `toml:"appimage_install_dir"`
}

// Path returns the configuration file location.
func Path() (string, error) {
	dir, err := appdirs.ConfigDir(appName)
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, configFileName), nil
}

// Default returns the default configuration.
func Default() *Config {
	return &Config{
		AppImageInstallDir: "~/Applications",
	}
}

// Load reads and validates the configuration.
//
// A missing configuration file returns defaults without creating anything.
func Load() (*Config, string, error) {
	path, err := Path()
	if err != nil {
		return nil, "", err
	}

	cfg := Default()

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if err := resolve(cfg); err != nil {
				return nil, path, err
			}

			return cfg, path, nil
		}

		return nil, path, fmt.Errorf("read %s: %w", path, err)
	}

	metadata, err := toml.Decode(string(data), cfg)
	if err != nil {
		return nil, path, fmt.Errorf("parse %s: %w", path, err)
	}

	unknown := metadata.Undecoded()

	if len(unknown) > 0 {
		keys := make([]string, 0, len(unknown))

		for _, key := range unknown {
			keys = append(keys, key.String())
		}

		sort.Strings(keys)

		return nil, path, fmt.Errorf(
			"%s: unknown configuration key(s): %s",
			path,
			strings.Join(keys, ", "),
		)
	}

	if err := resolve(cfg); err != nil {
		return nil, path, fmt.Errorf("%s: %w", path, err)
	}

	return cfg, path, nil
}

// resolve expands and normalizes configured paths.
func resolve(cfg *Config) error {
	if strings.TrimSpace(cfg.AppImageInstallDir) == "" {
		return fmt.Errorf("appimage_install_dir must not be empty")
	}

	dir, err := appdirs.ExpandHome(cfg.AppImageInstallDir)
	if err != nil {
		return fmt.Errorf("invalid appimage_install_dir: %w", err)
	}

	if !filepath.IsAbs(dir) {
		return fmt.Errorf("appimage_install_dir must resolve to an absolute path")
	}

	cfg.AppImageInstallDir = filepath.Clean(dir)

	return nil
}

// Ensure creates the default configuration if it doesn't exist.
//
// Existing configurations are never overwritten.
func Ensure() (string, error) {
	path, err := Path()
	if err != nil {
		return "", err
	}

	if _, err := os.Stat(path); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return path, fmt.Errorf("inspect configuration: %w", err)
		}

		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return path, fmt.Errorf("create configuration directory: %w", err)
		}

		if err := writeDefault(path, Default()); err != nil {
			if !errors.Is(err, os.ErrExist) {
				return path, fmt.Errorf("create configuration: %w", err)
			}
		}
	}

	if _, _, err := Load(); err != nil {
		return path, err
	}

	return path, nil
}

func writeDefault(path string, cfg *Config) error {
	file, err := os.OpenFile(
		path,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0o600,
	)
	if err != nil {
		return err
	}

	created := true

	defer func() {
		if created {
			_ = file.Close()
			_ = os.Remove(path)
		}
	}()

	_, err = io.WriteString(
		file,
		"# pkgferry configuration\n\n"+
			"# Default directory for installed AppImages.\n"+
			"# Supports ~ expansion.\n",
	)
	if err != nil {
		return fmt.Errorf("write configuration header: %w", err)
	}

	if err := toml.NewEncoder(file).Encode(cfg); err != nil {
		return fmt.Errorf("encode default configuration: %w", err)
	}

	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync configuration: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close configuration: %w", err)
	}

	created = false

	return nil
}
