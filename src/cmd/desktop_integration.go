package cmd

import "fmt"

func resolveDesktopIntegration(configEnabled bool, forceEnable bool, forceDisable bool) (bool, error) {
	if forceEnable && forceDisable {
		return false, fmt.Errorf("--desktop-integration and --no-desktop-integration cannot be used together")
	}

	if forceEnable {
		return true, nil
	}

	if forceDisable {
		return false, nil
	}

	return configEnabled, nil
}
