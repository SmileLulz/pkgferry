package binary

import (
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/SmileLulz/pkgferry/internal/installer/discovery"
)

func validateBinaryHost(goos, goarch string) error {
	supported := map[string]map[string]bool{
		"linux": {
			"amd64":   true,
			"arm64":   true,
			"arm":     true,
			"386":     true,
			"riscv64": true,
		},
		"windows": {
			"amd64": true,
			"arm64": true,
		},
		"darwin": {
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
			"standalone binary installation is not supported on %s/%s",
			goos,
			goarch,
		)
	}

	return nil
}

func normalizeBinaryNameForOS(name, goos string) (string, error) {
	if err := validateBinaryName(name); err != nil {
		return "", err
	}

	if goos != "windows" {
		return name, nil
	}

	if strings.ContainsAny(name, `<>:"|?*`) {
		return "", fmt.Errorf("invalid Windows executable filename %q", name)
	}

	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return "", fmt.Errorf("Windows executable filename cannot end with a dot or space")
	}

	ext := filepath.Ext(name)

	switch {
	case ext == "":
		name += ".exe"
	case !strings.EqualFold(ext, ".exe"):
		return "", fmt.Errorf(
			"Windows standalone binaries must use the .exe extension: %q",
			name,
		)
	}

	if isReservedWindowsName(name) {
		return "", fmt.Errorf("reserved Windows filename %q", name)
	}

	return name, nil
}

func isReservedWindowsName(name string) bool {
	base := strings.SplitN(name, ".", 2)[0]
	base = strings.TrimRight(strings.ToUpper(base), " .")

	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}

	if len(base) == 4 {
		prefix := base[:3]
		digit := base[3]

		if digit >= '1' && digit <= '9' {
			return prefix == "COM" || prefix == "LPT"
		}
	}

	return false
}

func validateBinary(path, expectedArch string, requireStatic bool) error {
	return validateBinaryForOS(path, runtime.GOOS, expectedArch, requireStatic)
}

func validateBinaryForOS(
	path string,
	goos string,
	expectedArch string,
	requireStatic bool,
) error {
	if err := validateBinaryHost(goos, expectedArch); err != nil {
		return err
	}

	switch goos {
	case "linux", "android":
		return validateELFBinary(path, goos, expectedArch, requireStatic)
	case "windows":
		return validatePEBinary(path, expectedArch, requireStatic)
	case "darwin":
		return validateMachOBinary(path, expectedArch, requireStatic)
	default:
		return fmt.Errorf("unsupported binary platform %q", goos)
	}
}

func validateELFBinary(
	path string,
	goos string,
	expectedArch string,
	requireStatic bool,
) error {
	file, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("downloaded asset is not a valid ELF executable: %w", err)
	}
	defer file.Close()

	if file.Type != elf.ET_EXEC && file.Type != elf.ET_DYN {
		return fmt.Errorf("downloaded ELF is not an executable")
	}

	if file.Type == elf.ET_DYN && file.Entry == 0 {
		return fmt.Errorf("downloaded ELF is a shared library, not an executable")
	}

	expectedMachines := map[string]elf.Machine{
		"amd64":   elf.EM_X86_64,
		"arm64":   elf.EM_AARCH64,
		"arm":     elf.EM_ARM,
		"386":     elf.EM_386,
		"riscv64": elf.EM_RISCV,
	}

	expected, ok := expectedMachines[expectedArch]
	if !ok {
		return fmt.Errorf("unsupported host architecture %q", expectedArch)
	}

	if file.Machine != expected {
		return fmt.Errorf(
			"binary architecture mismatch: got %s, expected %s",
			file.Machine,
			expected,
		)
	}

	if err := validateGoELFTarget(path, goos, expectedArch); err != nil {
		return err
	}

	for _, program := range file.Progs {
		if program.Type != elf.PT_INTERP {
			continue
		}

		if requireStatic {
			return fmt.Errorf(
				"binary is dynamically linked; a static ELF executable was requested",
			)
		}

		if goos == "android" {
			interpreter, err := readELFInterpreter(program)
			if err != nil {
				return err
			}

			if !isAndroidLinker(interpreter) {
				return fmt.Errorf(
					"incompatible Android ELF interpreter %q; "+
						"a Bionic/Termux-compatible executable is required",
					interpreter,
				)
			}
		}
	}

	return nil
}

func validateGoELFTarget(path, goos, goarch string) error {
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return nil
	}

	var (
		binaryOS   string
		binaryArch string
	)

	for _, setting := range info.Settings {
		switch setting.Key {
		case "GOOS":
			binaryOS = setting.Value
		case "GOARCH":
			binaryArch = setting.Value
		}
	}

	if binaryOS != "" && binaryOS != goos {
		return fmt.Errorf(
			"binary operating system mismatch: got %s, expected %s",
			binaryOS,
			goos,
		)
	}

	if binaryArch != "" && binaryArch != goarch {
		return fmt.Errorf(
			"binary architecture mismatch: got %s, expected %s",
			binaryArch,
			goarch,
		)
	}

	return nil
}

func readELFInterpreter(program *elf.Prog) (string, error) {
	const maxInterpreterSize = 4096

	data, err := io.ReadAll(
		io.LimitReader(program.Open(), maxInterpreterSize),
	)
	if err != nil {
		return "", fmt.Errorf("read ELF interpreter: %w", err)
	}

	if len(data) == 0 || len(data) >= maxInterpreterSize {
		return "", fmt.Errorf("invalid ELF interpreter path")
	}

	return strings.TrimRight(string(data), "\x00"), nil
}

func isAndroidLinker(path string) bool {
	switch path {
	case "/system/bin/linker",
		"/system/bin/linker64",
		"/apex/com.android.runtime/bin/linker",
		"/apex/com.android.runtime/bin/linker64":
		return true
	default:
		return false
	}
}

func validatePEBinary(path, expectedArch string, requireStatic bool) error {
	if requireStatic {
		return fmt.Errorf(
			"static-binary verification is currently supported only for ELF binaries",
		)
	}

	file, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("downloaded asset is not a valid Windows PE executable: %w", err)
	}
	defer file.Close()

	if file.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 ||
		file.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return fmt.Errorf("downloaded PE file is not an executable application")
	}

	expectedMachines := map[string]uint16{
		"386":   pe.IMAGE_FILE_MACHINE_I386,
		"amd64": pe.IMAGE_FILE_MACHINE_AMD64,
		"arm64": pe.IMAGE_FILE_MACHINE_ARM64,
	}

	expected, ok := expectedMachines[expectedArch]
	if !ok {
		return fmt.Errorf("unsupported Windows architecture %q", expectedArch)
	}

	if file.Machine != expected {
		return fmt.Errorf(
			"binary architecture mismatch: got PE machine 0x%x, expected 0x%x",
			file.Machine,
			expected,
		)
	}

	return nil
}

func validateMachOBinary(path, expectedArch string, requireStatic bool) error {
	if requireStatic {
		return fmt.Errorf(
			"static-binary verification is currently supported only for ELF binaries",
		)
	}

	expectedCPUs := map[string]macho.Cpu{
		"amd64": macho.CpuAmd64,
		"arm64": macho.CpuArm64,
	}

	expected, ok := expectedCPUs[expectedArch]
	if !ok {
		return fmt.Errorf("unsupported macOS architecture %q", expectedArch)
	}

	file, err := macho.Open(path)
	if err == nil {
		defer file.Close()
		return validateMachOHeader(file.Type, file.Cpu, expected)
	}

	fat, fatErr := macho.OpenFat(path)
	if fatErr != nil {
		return fmt.Errorf("downloaded asset is not a valid Mach-O executable: %w", err)
	}
	defer fat.Close()

	for _, arch := range fat.Arches {
		if arch.Cpu == expected {
			return validateMachOHeader(arch.Type, arch.Cpu, expected)
		}
	}

	return fmt.Errorf(
		"Mach-O executable does not contain the expected %s architecture",
		expectedArch,
	)
}

func validateMachOHeader(
	fileType macho.Type,
	actualCPU macho.Cpu,
	expectedCPU macho.Cpu,
) error {
	if fileType != macho.TypeExec {
		return fmt.Errorf("downloaded Mach-O file is not an executable")
	}

	if actualCPU != expectedCPU {
		return fmt.Errorf(
			"binary architecture mismatch: got %s, expected %s",
			actualCPU,
			expectedCPU,
		)
	}

	return nil
}

func selectBinaryAsset(
	assets []discovery.Asset,
	version string,
	assetPattern string,
	architecture string,
) (discovery.Asset, error) {
	return selectBinaryAssetForOS(
		assets,
		version,
		assetPattern,
		runtime.GOOS,
		architecture,
	)
}

func selectBinaryAssetForOS(
	assets []discovery.Asset,
	version string,
	assetPattern string,
	goos string,
	architecture string,
) (discovery.Asset, error) {
	var (
		platformAssets []discovery.Asset
		genericAssets  []discovery.Asset
	)

	for _, asset := range assets {
		if isNonBinaryAssetForOS(asset.Name, goos) {
			continue
		}

		platform, marked, valid := detectAssetPlatform(asset.Name)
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

	filtered := platformAssets
	if len(filtered) == 0 {
		filtered = genericAssets
	}

	if assetPattern != "" {
		var err error
		filtered, err = discovery.FilterAssets(filtered, assetPattern)
		if err != nil {
			return discovery.Asset{}, err
		}
	}

	if version != "" {
		var matching []discovery.Asset

		for _, asset := range filtered {
			if asset.Version == "" || asset.Version == version {
				matching = append(matching, asset)
			}
		}

		if len(matching) > 0 {
			filtered = matching
		}
	}

	if len(filtered) == 0 {
		return discovery.Asset{}, fmt.Errorf(
			"no compatible standalone binary assets found for %s/%s; "+
				"use --asset-regex to select an asset",
			goos,
			architecture,
		)
	}

	return discovery.SelectArchitecture(filtered, architecture, "binary")
}

func detectAssetPlatform(name string) (platform string, marked bool, valid bool) {
	tokens := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	})

	platforms := make(map[string]bool)

	for _, token := range tokens {
		current := platformForToken(token)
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

func platformForToken(token string) string {
	switch token {
	case "windows", "win", "win32", "win64",
		"mingw", "mingw32", "mingw64":
		return "windows"

	case "linux":
		return "linux"

	case "android", "termux":
		return "android"

	case "darwin", "macos", "mac", "osx":
		return "darwin"

	case "freebsd", "openbsd", "netbsd",
		"dragonfly", "solaris", "illumos":
		return token

	default:
		return ""
	}
}

func isNonBinaryAsset(name string) bool {
	return isNonBinaryAssetForOS(name, runtime.GOOS)
}

func isNonBinaryAssetForOS(name, goos string) bool {
	lower := strings.ToLower(name)

	if strings.HasSuffix(lower, ".exe") && goos != "windows" {
		return true
	}

	for _, suffix := range []string{
		".appimage",
		".tar", ".tar.gz", ".tar.xz", ".tar.zst",
		".tgz", ".txz", ".zip", ".7z",
		".deb", ".rpm", ".pkg", ".pkg.tar.zst", ".pkg.tar.xz",
		".apk", ".dmg", ".msi", ".msix", ".appx", ".app",
		".dll",
		".sha256", ".sha256sum", ".asc", ".sig", ".gpg",
		".txt", ".md", ".json", ".yaml", ".yml",
		".so", ".dylib", ".a",
		".aab", ".ipa",
	} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}

	return strings.Contains(lower, "source code")
}
