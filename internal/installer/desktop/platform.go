package desktop

import (
	"fmt"
	"runtime"
)

func Install(options Options) (*Result, error) {
	switch runtime.GOOS {
	case "linux":
		return installLinux(options)

	case "darwin":
		return installDarwin(options)

	case "windows":
		return installWindows(options)

	case "android":
		return installTermux(options)

	default:
		return nil, fmt.Errorf(
			"desktop integration is not supported on %s",
			runtime.GOOS,
		)
	}
}

func RemoveManaged(id, desktopPath, iconPath string) error {
	switch runtime.GOOS {
	case "linux":
		return removeLinux(id, desktopPath, iconPath)

	case "darwin":
		return removeDarwin(id, desktopPath, iconPath)

	case "windows":
		return removeWindows(id, desktopPath, iconPath)

	case "android":
		return removeTermux(id, desktopPath, iconPath)

	default:
		return fmt.Errorf(
			"desktop integration cleanup is not supported on %s",
			runtime.GOOS,
		)
	}
}

func RemoveOldIcon(id, previous, current string) error {
	if previous == "" || previous == current {
		return nil
	}

	switch runtime.GOOS {
	case "linux":
		return removeOldLinuxIcon(id, previous, current)

	case "darwin":
		return removeOldDarwinIcon(id, previous, current)

	case "windows":
		return removeOldWindowsIcon(id, previous, current)

	case "android":
		return removeOldTermuxIcon(id, previous, current)

	default:
		return fmt.Errorf("unsupported desktop integration platform")
	}
}

func validatePlatformOptions(options Options) error {
	if !appIDPattern.MatchString(options.ID) {
		return fmt.Errorf("invalid application ID for desktop integration")
	}

	if cleanDesktopValue(options.Name) == "" {
		return fmt.Errorf("application name must not be empty")
	}

	if options.Executable == "" {
		return fmt.Errorf("desktop executable must not be empty")
	}

	return nil
}
