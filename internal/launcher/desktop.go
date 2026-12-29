package launcher

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const launcherName = "pkgferry-launcher"
const launchConfigName = "pkgferry-launch.json"

type Config struct {
	Executable       string `json:"executable"`
	WorkingDirectory string `json:"working_directory"`
}

func RunDesktopLauncher() (handled bool, err error) {
	executable, err := os.Executable()
	if err != nil {
		return false, nil
	}

	if filepath.Base(executable) != launcherName {
		return false, nil
	}

	handled = true

	configPath := filepath.Join(
		filepath.Dir(executable),
		"..",
		"Resources",
		launchConfigName,
	)

	info, err := os.Lstat(configPath)
	if err != nil {
		return true, fmt.Errorf("read application launcher configuration: %w", err)
	}

	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return true, fmt.Errorf("application launcher configuration is not a regular file")
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return true, err
	}

	var config Config

	if err := json.Unmarshal(data, &config); err != nil {
		return true, fmt.Errorf("parse application launcher configuration: %w", err)
	}

	if !filepath.IsAbs(config.Executable) ||
		!filepath.IsAbs(config.WorkingDirectory) {
		return true, fmt.Errorf("application launcher paths must be absolute")
	}

	target, err := os.Lstat(config.Executable)
	if err != nil {
		return true, fmt.Errorf("inspect application executable: %w", err)
	}

	if !target.Mode().IsRegular() || target.Mode()&os.ModeSymlink != 0 {
		return true, fmt.Errorf("application executable is not a regular file")
	}

	workingDir, err := os.Stat(config.WorkingDirectory)
	if err != nil || !workingDir.IsDir() {
		return true, fmt.Errorf("application working directory is unavailable")
	}

	command := exec.Command(config.Executable, os.Args[1:]...)
	command.Dir = config.WorkingDirectory
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr

	if err := command.Run(); err != nil {
		return true, err
	}

	return true, nil
}
