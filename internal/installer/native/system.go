package native

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type Format string

const (
	FormatAuto Format = "auto"
	FormatDEB  Format = "deb"
	FormatRPM  Format = "rpm"
	FormatArch Format = "arch"
)

type Host struct {
	Distro       string
	Format       Format
	Manager      string
	MetadataTool string
	QueryTool    string
	Termux       bool
	Architecture string
}

type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
	RunInteractive(ctx context.Context, name string, args ...string) error
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, name, args...)
	return command.CombinedOutput()
}

func (ExecRunner) RunInteractive(ctx context.Context, name string, args ...string) error {
	command := exec.CommandContext(ctx, name, args...)
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	return command.Run()
}

func detectTermuxHost(formatOverride Format) (*Host, error) {
	prefix := os.Getenv("PREFIX")

	if prefix == "" || !filepath.IsAbs(prefix) {
		return nil, fmt.Errorf(
			"Termux environment not detected: PREFIX is missing or invalid",
		)
	}

	packageManager := strings.ToLower(
		strings.TrimSpace(os.Getenv("TERMUX_APP_PACKAGE_MANAGER")),
	)

	if packageManager != "" && packageManager != "apt" {
		return nil, fmt.Errorf(
			"unsupported Termux package manager %q; pkgferry currently requires apt/dpkg",
			packageManager,
		)
	}

	if err := requireCommands(
		"apt",
		"dpkg",
		"dpkg-deb",
		"dpkg-query",
	); err != nil {
		return nil, fmt.Errorf("Termux DEB support: %w", err)
	}

	output, err := exec.Command("dpkg", "--print-architecture").Output()
	if err != nil {
		return nil, fmt.Errorf(
			"detect Termux package architecture: %w",
			err,
		)
	}

	return newTermuxHost(
		formatOverride,
		string(output),
	)
}

func newTermuxHost(
	formatOverride Format,
	architecture string,
) (*Host, error) {
	format := formatOverride

	if format == "" || format == FormatAuto {
		format = FormatDEB
	}

	if format != FormatDEB {
		return nil, fmt.Errorf(
			"Termux supports native DEB packages only; requested format %q",
			format,
		)
	}

	architecture = strings.ToLower(strings.TrimSpace(architecture))

	switch architecture {
	case "aarch64", "arm", "i686", "x86_64":
	default:
		return nil, fmt.Errorf(
			"unsupported Termux package architecture %q",
			architecture,
		)
	}

	return &Host{
		Distro:       "termux",
		Format:       FormatDEB,
		Manager:      "apt",
		MetadataTool: "dpkg-deb",
		QueryTool:    "dpkg-query",
		Termux:       true,
		Architecture: architecture,
	}, nil
}

func DetectHost(formatOverride Format) (*Host, error) {
	if runtime.GOOS == "android" {
		return detectTermuxHost(formatOverride)
	}

	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf(
			"native package installation requires Linux or Android/Termux",
		)
	}

	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return nil, fmt.Errorf("read /etc/os-release: %w", err)
	}

	values, err := parseOSRelease(string(data))
	if err != nil {
		return nil, err
	}

	id := strings.ToLower(values["ID"])
	idLike := strings.ToLower(values["ID_LIKE"])
	family := id + " " + idLike

	format := formatOverride
	if format == "" {
		format = FormatAuto
	}

	if format == FormatAuto {
		switch {
		case containsAny(family, "arch", "cachyos", "manjaro", "endeavouros"):
			format = FormatArch
		case containsAny(family, "debian", "ubuntu", "linuxmint", "pop", "elementary", "kali", "zorin"):
			format = FormatDEB
		case containsAny(family, "fedora", "rhel", "centos", "rocky", "almalinux", "opensuse", "suse", "sles"):
			format = FormatRPM
		default:
			format = detectAvailableFormat()
		}
	}

	switch format {
	case FormatDEB:
		if err := requireCommands("apt", "dpkg-deb", "dpkg-query"); err != nil {
			return nil, fmt.Errorf("DEB support: %w", err)
		}

		return &Host{
			Distro:       id,
			Format:       FormatDEB,
			Manager:      "apt",
			MetadataTool: "dpkg-deb",
			QueryTool:    "dpkg-query",
		}, nil

	case FormatRPM:
		if err := requireCommands("rpm"); err != nil {
			return nil, fmt.Errorf("RPM support: %w", err)
		}

		manager := ""

		if containsAny(family, "opensuse", "suse", "sles") {
			manager = findCommand("zypper")
		}

		if manager == "" {
			manager = findCommand("dnf5", "dnf", "yum", "zypper")
		}

		if manager == "" {
			return nil, fmt.Errorf("RPM packages require dnf, dnf5, yum, or zypper")
		}

		return &Host{
			Distro:       id,
			Format:       FormatRPM,
			Manager:      manager,
			MetadataTool: "rpm",
			QueryTool:    "rpm",
		}, nil

	case FormatArch:
		if err := requireCommands("pacman", "bsdtar"); err != nil {
			return nil, fmt.Errorf("Arch package support: %w", err)
		}

		return &Host{
			Distro:       id,
			Format:       FormatArch,
			Manager:      "pacman",
			MetadataTool: "bsdtar",
			QueryTool:    "pacman",
		}, nil

	default:
		return nil, fmt.Errorf("unsupported native package format %q", format)
	}
}

func detectAvailableFormat() Format {
	switch {
	case commandExists("pacman"):
		return FormatArch
	case commandExists("apt") && commandExists("dpkg-deb"):
		return FormatDEB
	case commandExists("rpm") &&
		(commandExists("dnf") || commandExists("dnf5") || commandExists("yum") || commandExists("zypper")):
		return FormatRPM
	default:
		return FormatAuto
	}
}

func parseOSRelease(data string) (map[string]string, error) {
	values := make(map[string]string)

	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)

		if value == "" {
			values[key] = ""
			continue
		}

		if strings.HasPrefix(value, `"`) {
			decoded, err := strconv.Unquote(value)
			if err != nil {
				return nil, fmt.Errorf("parse /etc/os-release key %s: %w", key, err)
			}

			value = decoded
		} else {
			value = strings.Trim(value, "'")
		}

		values[key] = value
	}

	if values["ID"] == "" {
		return nil, fmt.Errorf("/etc/os-release does not define ID")
	}

	return values, nil
}

func parseDEBPackageMetadata(output string) (*packageMetadata, error) {
	values := make(map[string]string, 3)

	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(line)

		if line == "" {
			continue
		}

		key, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}

		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)

		switch key {
		case "package", "version", "architecture":
			if _, exists := values[key]; exists {
				return nil, fmt.Errorf("duplicate %s field", key)
			}

			values[key] = value
		}
	}

	if len(values) == 0 {
		fields := strings.Fields(output)

		if len(fields) == 3 {
			values["package"] = fields[0]
			values["version"] = fields[1]
			values["architecture"] = fields[2]
		}
	}

	name := values["package"]
	version := values["version"]
	architecture := values["architecture"]

	if !packageNamePattern.MatchString(name) {
		return nil, fmt.Errorf("invalid or missing package name %q", name)
	}

	if version == "" {
		return nil, fmt.Errorf("package version is missing")
	}

	if architecture == "" {
		return nil, fmt.Errorf("package architecture is missing")
	}

	return &packageMetadata{
		Name:         name,
		Version:      version,
		Architecture: architecture,
	}, nil
}

func containsAny(value string, candidates ...string) bool {
	for field := range strings.FieldsSeq(value) {
		for _, candidate := range candidates {
			if field == candidate || strings.HasPrefix(field, candidate+"-") {
				return true
			}
		}
	}

	return false
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func findCommand(names ...string) string {
	for _, name := range names {
		if commandExists(name) {
			return name
		}
	}

	return ""
}

func requireCommands(names ...string) error {
	for _, name := range names {
		if !commandExists(name) {
			return fmt.Errorf("required command %q was not found", name)
		}
	}

	return nil
}

func isExitCode(err error, code int) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == code
}

func expectedPackageArchitecture(format Format, hostArch string) string {
	switch format {
	case FormatDEB:
		switch hostArch {
		case "amd64":
			return "amd64"
		case "arm64":
			return "arm64"
		case "arm":
			return "armhf"
		case "riscv64":
			return "riscv64"
		}
	case FormatRPM:
		switch hostArch {
		case "amd64":
			return "x86_64"
		case "arm64":
			return "aarch64"
		case "arm":
			return "armv7hl"
		case "riscv64":
			return "riscv64"
		}
	case FormatArch:
		switch hostArch {
		case "amd64":
			return "x86_64"
		case "arm64":
			return "aarch64"
		case "arm":
			return "armv7h"
		case "riscv64":
			return "riscv64"
		}
	}

	return ""
}

func packageArchitectureMatches(format Format, hostArch string, packageArch string) bool {
	packageArch = strings.ToLower(strings.TrimSpace(packageArch))

	if packageArch == "all" || packageArch == "noarch" || packageArch == "any" {
		return true
	}

	expected := expectedPackageArchitecture(format, hostArch)
	return expected != "" && packageArch == expected
}

func packageArchitectureMatchesForHost(
	host *Host,
	hostArch string,
	packageArch string,
) bool {
	if host == nil {
		return false
	}

	if host.Termux {
		packageArch = strings.ToLower(strings.TrimSpace(packageArch))

		if packageArch == "all" {
			return true
		}

		return packageArch != "" &&
			packageArch == host.Architecture
	}

	return packageArchitectureMatches(
		host.Format,
		hostArch,
		packageArch,
	)
}

func runOutput(ctx context.Context, runner Runner, name string, args ...string) (string, error) {
	output, err := runner.Run(ctx, name, args...)
	if err != nil {
		return "", fmt.Errorf("%s failed: %w: %s", name, err, strings.TrimSpace(string(output)))
	}

	return strings.TrimSpace(string(output)), nil
}
