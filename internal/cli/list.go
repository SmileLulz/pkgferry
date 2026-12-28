package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/internal/installer"
	"github.com/SmileLulz/pkgferry/internal/installer/appimage"
	staticbinary "github.com/SmileLulz/pkgferry/internal/installer/binary"
)

func newListCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List applications installed by pkgferry",
		Args:    cobra.NoArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			appImageStateDir, err := pkgferryBackendStateDir("appimages")
			if err != nil {
				return fmt.Errorf("resolve AppImage state directory: %w", err)
			}

			binaryStateDir, err := pkgferryBackendStateDir("binaries")
			if err != nil {
				return fmt.Errorf("resolve binary state directory: %w", err)
			}

			appImageManager, err := appimage.NewManager(appimage.ManagerOptions{
				StateDir: appImageStateDir,
			})
			if err != nil {
				return fmt.Errorf("initialize AppImage manager: %w", err)
			}

			binaryManager, err := staticbinary.NewManager(staticbinary.ManagerOptions{
				StateDir: binaryStateDir,
			})
			if err != nil {
				return fmt.Errorf("initialize binary manager: %w", err)
			}

			appImages, err := appImageManager.List()
			if err != nil {
				return fmt.Errorf("list AppImages: %w", err)
			}

			binaries, err := binaryManager.List()
			if err != nil {
				return fmt.Errorf("list binaries: %w", err)
			}

			groups := []struct {
				name string
				apps []installer.InstalledApplication
			}{
				{name: "AppImages", apps: appImages},
				{name: "Binaries", apps: binaries},
			}

			total := len(appImages) + len(binaries)

			if total == 0 {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), "No applications installed.")
				return err
			}

			return writeApplicationGroups(cmd.OutOrStdout(), groups)
		},
	}
}

func writeApplicationGroups(
	output io.Writer,
	groups []struct {
		name string
		apps []installer.InstalledApplication
	},
) error {
	printed := false

	for _, group := range groups {
		if len(group.apps) == 0 {
			continue
		}

		if printed {
			if _, err := fmt.Fprintln(output); err != nil {
				return err
			}
		}

		if _, err := fmt.Fprintf(output, "%s:\n", group.name); err != nil {
			return err
		}

		for _, application := range group.apps {
			version := application.Version

			if version == "" {
				version = "unknown"
			}

			if _, err := fmt.Fprintf(output, "\t%s (%s) - %s\n", application.Name, application.ID, version); err != nil {
				return err
			}
		}

		printed = true
	}

	return nil
}
