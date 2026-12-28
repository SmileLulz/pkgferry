package bundle

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
)

func validateBundleHost(goos, goarch string) error {
	supported := map[string]map[string]bool{
		"linux": {
			"amd64":   true,
			"arm64":   true,
			"arm":     true,
			"386":     true,
			"riscv64": true,
		},
		"darwin": {
			"amd64": true,
			"arm64": true,
		},
		"windows": {
			"amd64": true,
			"arm64": true,
		},
		"android": {
			"arm64": true,
		},
	}

	architectures, ok := supported[goos]
	if !ok || !architectures[goarch] {
		return fmt.Errorf(
			"bundle installation is not supported on %s/%s",
			goos,
			goarch,
		)
	}

	return nil
}

func selectArchiveAsset(
	assets []discovery.Asset,
	version string,
	assetPattern string,
) (discovery.Asset, error) {
	return selectArchiveAssetForHost(
		assets,
		version,
		assetPattern,
		runtime.GOOS,
		runtime.GOARCH,
	)
}

func selectArchiveAssetForHost(
	assets []discovery.Asset,
	version string,
	assetPattern string,
	goos string,
	goarch string,
) (discovery.Asset, error) {
	if err := validateBundleHost(goos, goarch); err != nil {
		return discovery.Asset{}, err
	}

	var platformAssets []discovery.Asset
	var genericAssets []discovery.Asset

	for _, asset := range assets {
		if _, err := DetectArchiveFormat(asset.Name); err != nil {
			continue
		}

		platform, marked, valid := detectBundleAssetPlatform(asset.Name)

		if !valid {
			continue
		}

		if marked {
			if platform == goos {
				platformAssets = append(platformAssets, asset)
			}
			continue
		}

		genericAssets = append(genericAssets, asset)
	}

	candidates := platformAssets

	if len(candidates) == 0 {
		candidates = genericAssets
	}

	if assetPattern != "" {
		var err error

		candidates, err = discovery.FilterAssets(candidates, assetPattern)
		if err != nil {
			return discovery.Asset{}, err
		}
	}

	if version != "" {
		var matching []discovery.Asset

		for _, asset := range candidates {
			if asset.Version == "" || asset.Version == version {
				matching = append(matching, asset)
			}
		}

		if len(matching) > 0 {
			candidates = matching
		}
	}

	if len(candidates) == 0 {
		return discovery.Asset{}, fmt.Errorf(
			"no compatible portable archive found for %s/%s; "+
				"use --asset-regex to select an asset",
			goos,
			goarch,
		)
	}

	return discovery.SelectArchitecture(
		candidates,
		goarch,
		"portable archive",
	)
}

func detectBundleAssetPlatform(
	name string,
) (platform string, marked bool, valid bool) {
	tokens := strings.FieldsFunc(
		strings.ToLower(name),
		func(r rune) bool {
			return !(r >= 'a' && r <= 'z') &&
				!(r >= '0' && r <= '9')
		},
	)

	platforms := make(map[string]bool)

	for _, token := range tokens {
		current := bundlePlatformToken(token)

		if current != "" {
			platforms[current] = true
		}
	}

	if platforms["android"] {
		for current := range platforms {
			if current != "android" && current != "linux" {
				return "", true, false
			}
		}

		return "android", true, true
	}

	if len(platforms) == 0 {
		return "", false, true
	}

	if len(platforms) > 1 {
		return "", true, false
	}

	for current := range platforms {
		return current, true, true
	}

	return "", false, true
}

func bundlePlatformToken(token string) string {
	switch token {
	case "linux":
		return "linux"

	case "windows", "win", "win32", "win64", "mingw":
		return "windows"

	case "darwin", "macos", "mac", "osx":
		return "darwin"

	case "android", "termux":
		return "android"

	default:
		return ""
	}
}
