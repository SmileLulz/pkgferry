package cli

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/internal/installer"
	"github.com/SmileLulz/pkgferry/internal/installer/appimage"
	staticbinary "github.com/SmileLulz/pkgferry/internal/installer/binary"
	"github.com/SmileLulz/pkgferry/internal/installer/bundle"
	"github.com/SmileLulz/pkgferry/internal/installer/native"
)

var nativePackageNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._-]*$`)

func newUninstallCommand() *cobra.Command {
	uninstall := &cobra.Command{
		Use:     "uninstall",
		Aliases: []string{"remove"},
		Short:   "Completely uninstall an application managed by pkgferry",
	}

	uninstall.AddCommand(
		newAppImageUninstallCommand(),
		newBinaryUninstallCommand(),
		newNativeUninstallCommand(),
		newBundleUninstallCommand(),
	)

	return uninstall
}

func newAppImageUninstallCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "appimage <id>",
		Short: "Uninstall a managed AppImage",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			stateDir, err := pkgferryBackendStateDir("appimages")
			if err != nil {
				return fmt.Errorf("resolve AppImage state directory: %w", err)
			}

			manager, err := appimage.NewManager(appimage.ManagerOptions{StateDir: stateDir})
			if err != nil {
				return fmt.Errorf("initialize AppImage manager: %w", err)
			}

			removed, err := manager.Uninstall(args[0])
			if err != nil {
				return err
			}

			return printUninstallResult(cmd.OutOrStdout(), removed)
		},
	}
}

func newBinaryUninstallCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "binary <id>",
		Short: "Uninstall a managed standalone binary",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			stateDir, err := pkgferryBackendStateDir("binaries")
			if err != nil {
				return fmt.Errorf("resolve binary state directory: %w", err)
			}

			manager, err := staticbinary.NewManager(staticbinary.ManagerOptions{StateDir: stateDir})
			if err != nil {
				return fmt.Errorf("initialize binary manager: %w", err)
			}

			removed, err := manager.Uninstall(args[0])
			if err != nil {
				return err
			}

			return printUninstallResult(cmd.OutOrStdout(), removed)
		},
	}
}

func newNativeUninstallCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "native <package-name>",
		Short: "Show how to remove a native package using the system package manager",
		Long: `Native packages are managed by the distribution's package manager.

pkgferry does not track or uninstall Native packages.
This command only displays the appropriate package removal command.`,
		Args: cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			packageName := args[0]

			if !nativePackageNamePattern.MatchString(packageName) {
				return fmt.Errorf("invalid native package name %q", packageName)
			}

			host, detectErr := native.DetectHost(native.FormatAuto)

			if detectErr != nil {
				_, err := fmt.Fprintf(
					cmd.OutOrStdout(),
					"Native packages are managed by your system package manager.\n"+
						"pkgferry does not uninstall native packages.\n\n"+
						"Remove package %q using your distribution's package manager.\n"+
						"Nothing was removed by pkgferry.\n"+
						"Package manager detection failed: %v\n",
					packageName,
					detectErr,
				)
				return err
			}

			removalCommand, err := nativeRemovalCommand(host, packageName)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintf(
				cmd.OutOrStdout(),
				"Native packages are managed by your system package manager.\n"+
					"pkgferry does not track or uninstall native packages.\n\n"+
					"To uninstall %q, run:\n\n"+
					"    %s\n\n",
				packageName,
				removalCommand,
			)

			return err
		},
	}
}

func newBundleUninstallCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "bundle <id>",
		Short: "Uninstall a managed portable application bundle",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			stateDir, err := pkgferryBackendStateDir("bundles")
			if err != nil {
				return fmt.Errorf("resolve bundle state directory: %w", err)
			}

			manager, err := bundle.NewManager(bundle.ManagerOptions{
				StateDir: stateDir,
			})
			if err != nil {
				return fmt.Errorf("initialize bundle manager: %w", err)
			}

			removed, err := manager.Uninstall(args[0])
			if err != nil {
				return err
			}

			return printUninstallResult(cmd.OutOrStdout(), removed)
		},
	}
}

func nativeRemovalCommand(host *native.Host, packageName string) (string, error) {
	if host == nil {
		return "", fmt.Errorf("native package manager was not detected")
	}

	var command string

	switch host.Manager {
	case "apt":
		command = "apt purge " + packageName
	case "dnf", "dnf5", "yum":
		command = host.Manager + " remove " + packageName
	case "zypper":
		command = "zypper remove " + packageName
	case "pacman":
		command = "pacman -Rns " + packageName
	default:
		return "", fmt.Errorf("unsupported package manager %q", host.Manager)
	}

	if host.Termux {
		return command, nil
	}

	if os.Geteuid() == 0 {
		return command, nil
	}

	if _, err := exec.LookPath("sudo"); err == nil {
		return "sudo " + command, nil
	}

	if _, err := exec.LookPath("doas"); err == nil {
		return "doas " + command, nil
	}

	return command + "  (run as root)", nil
}

func printUninstallResult(
	output interface {
		Write([]byte) (int, error)
	},
	application *installer.InstalledApplication,
) error {
	if application == nil {
		return fmt.Errorf("uninstall returned an empty result")
	}

	_, err := fmt.Fprintf(
		output,
		"uninstalled: %s (%s)\nRemoved: %s\n",
		application.Name,
		application.ID,
		application.Path,
	)

	return err
}
