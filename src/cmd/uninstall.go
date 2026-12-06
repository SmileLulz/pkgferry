package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/src/installer"
	"github.com/SmileLulz/pkgferry/src/installer/appimage"
	staticbinary "github.com/SmileLulz/pkgferry/src/installer/binary"
)

func newUninstallCommand() *cobra.Command {
	uninstall := &cobra.Command{
		Use:     "uninstall",
		Aliases: []string{"remove"},
		Short:   "Completely uninstall an application managed by pkgferry",
	}

	uninstall.AddCommand(
		newAppImageUninstallCommand(),
		newBinaryUninstallCommand(),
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
