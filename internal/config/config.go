package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/SmileLulz/pkgferry/internal/appdirs"
)

const (
	appName        = "pkgferry"
	configFileName = "config.toml"
)

type Config struct {
	AppImage AppImageConfig `toml:"appimage"`
	Binary   BinaryConfig   `toml:"binary"`
	Native   NativeConfig   `toml:"native"`
	Bundle   BundleConfig   `toml:"bundle"`
}

type AppImageConfig struct {
	InstallDir          string `toml:"install_dir"`
	InstallDirSubfolder bool   `toml:"install_dir_subfolder"`
	DesktopIntegration  bool   `toml:"desktop_integration"`
}

type BinaryConfig struct {
	InstallDir          string `toml:"install_dir"`
	InstallDirSubfolder bool   `toml:"install_dir_subfolder"`
	DesktopIntegration  bool   `toml:"desktop_integration"`
}

type NativeConfig struct {
	PackageFormat string `toml:"package_format"`
}

type BundleConfig struct {
	InstallDir         string `toml:"install_dir"`
	DesktopIntegration bool   `toml:"desktop_integration"`
}

type diskConfig struct {
	AppImage                 AppImageConfig `toml:"appimage"`
	Binary                   BinaryConfig   `toml:"binary"`
	Native                   NativeConfig   `toml:"native"`
	Bundle                   BundleConfig   `toml:"bundle"`
	LegacyAppImageInstallDir string         `toml:"appimage_install_dir"`
}

func Default() *Config {
	return &Config{
		AppImage: AppImageConfig{
			InstallDir:          "~/Applications",
			InstallDirSubfolder: true,
			DesktopIntegration:  false,
		},
		Binary: BinaryConfig{
			InstallDir:          appdirs.DefaultBinaryInstallDir(),
			InstallDirSubfolder: false,
			DesktopIntegration:  false,
		},
		Native: NativeConfig{
			PackageFormat: "auto",
		},
		Bundle: BundleConfig{
			InstallDir:         appdirs.DefaultBundleInstallDir(),
			DesktopIntegration: false,
		},
	}
}

func Path() (string, error) {
	dir, err := appdirs.ConfigDir(appName)
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, configFileName), nil
}

func resolve(cfg *Config) error {
	resolveDir := func(section string, value *string) error {
		if strings.TrimSpace(*value) == "" {
			return fmt.Errorf("%s.install_dir must not be empty", section)
		}

		dir, err := appdirs.ExpandHome(*value)
		if err != nil {
			return fmt.Errorf("invalid %s.install_dir: %w", section, err)
		}

		if !filepath.IsAbs(dir) {
			return fmt.Errorf("%s.install_dir must resolve to an absolute path", section)
		}

		*value = filepath.Clean(dir)
		return nil
	}

	if err := resolveDir("appimage", &cfg.AppImage.InstallDir); err != nil {
		return err
	}

	if err := resolveDir("binary", &cfg.Binary.InstallDir); err != nil {
		return err
	}

	if err := resolveDir("bundle", &cfg.Bundle.InstallDir); err != nil {
		return err
	}

	switch cfg.Native.PackageFormat {
	case "auto", "deb", "rpm", "arch":
	default:
		return fmt.Errorf("native.package_format must be one of: auto, deb, rpm, arch")
	}

	return nil
}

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

	disk := diskConfig{
		AppImage: cfg.AppImage,
		Binary:   cfg.Binary,
		Native:   cfg.Native,
		Bundle:   cfg.Bundle,
	}

	metadata, err := toml.Decode(string(data), &disk)
	if err != nil {
		return nil, path, fmt.Errorf("parse %s: %w", path, err)
	}

	if !metadata.IsDefined("appimage", "install_dir") &&
		metadata.IsDefined("appimage_install_dir") {
		disk.AppImage.InstallDir = disk.LegacyAppImageInstallDir
	}

	cfg.AppImage = disk.AppImage
	cfg.Binary = disk.Binary
	cfg.Native = disk.Native
	cfg.Bundle = disk.Bundle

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

		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				_, _, loadErr := Load()
				return path, loadErr
			}

			return path, fmt.Errorf("create configuration: %w", err)
		}

		if _, err := fmt.Fprintln(file, "# pkgferry configuration"); err != nil {
			_ = file.Close()
			_ = os.Remove(path)
			return path, err
		}

		if err := toml.NewEncoder(file).Encode(Default()); err != nil {
			_ = file.Close()
			_ = os.Remove(path)
			return path, fmt.Errorf("write configuration: %w", err)
		}

		if err := file.Sync(); err != nil {
			_ = file.Close()
			_ = os.Remove(path)
			return path, err
		}

		if err := file.Close(); err != nil {
			return path, err
		}
	}

	if _, _, err := Load(); err != nil {
		return path, err
	}

	return path, nil
}
