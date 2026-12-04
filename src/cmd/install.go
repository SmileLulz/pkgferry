package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/src/appdirs"
	"github.com/SmileLulz/pkgferry/src/config"
	"github.com/SmileLulz/pkgferry/src/installer/appimage"
)

func newInstallCommand() *cobra.Command {
	install := &cobra.Command{
		Use:   "install",
		Short: "Install or update an application",
	}

	install.AddCommand(newAppImageInstallCommand())

	return install
}

func newAppImageInstallCommand() *cobra.Command {
	var (
		id           string
		name         string
		releaseURL   string
		assetPattern string
		installDir   string
	)

	cmd := &cobra.Command{
		Use:   "appimage",
		Short: "Install or update an AppImage",
		Long: `Install or update an AppImage from a public HTML release page.

The latest suitable release is discovered automatically.

If the application is already installed, the existing installation
is updated when a newer release is available.

An empty --install-dir uses the global configuration.`,
		Args: cobra.NoArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load()
			if err != nil {
				return fmt.Errorf("load configuration: %w", err)
			}

			targetDir := installDir

			if targetDir == "" {
				targetDir = cfg.AppImageInstallDir
			} else {
				targetDir, err = appdirs.ExpandHome(targetDir)
				if err != nil {
					return fmt.Errorf("resolve installation directory: %w", err)
				}

				if !filepath.IsAbs(targetDir) {
					targetDir, err = filepath.Abs(targetDir)
					if err != nil {
						return fmt.Errorf("resolve installation directory: %w", err)
					}
				}
			}

			stateDir, err := appdirs.StateDir("pkgferry")
			if err != nil {
				return fmt.Errorf("resolve state directory: %w", err)
			}

			manager, err := appimage.NewManager(
				appimage.ManagerOptions{
					StateDir: filepath.Join(stateDir, "apps"),
				},
			)
			if err != nil {
				return fmt.Errorf("initialize AppImage manager: %w", err)
			}

			result, err := manager.Install(
				cmd.Context(),
				appimage.Request{
					ID:           id,
					Name:         name,
					ReleaseURL:   releaseURL,
					AssetPattern: assetPattern,
					InstallDir:   targetDir,
				},
			)
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintf(
				cmd.OutOrStdout(),
				"%s: %s (%s)\nPath: %s\nSHA-256: %s\n",
				result.Action,
				result.Name,
				result.Version,
				result.Path,
				result.SHA256,
			); err != nil {
				return err
			}

			return nil
		},
	}

	flags := cmd.Flags()

	flags.StringVar(&id, "id", "", "Application identifier")
	flags.StringVar(&name, "name", "", "Application display name")

	flags.StringVar(
		&releaseURL,
		"release-url",
		"",
		"Public HTML release page URL",
	)

	flags.StringVar(
		&assetPattern,
		"asset-regex",
		"",
		"Optional AppImage asset matching regular expression",
	)

	flags.StringVar(
		&installDir,
		"install-dir",
		"",
		"Override the global AppImage installation directory",
	)

	_ = cmd.MarkFlagRequired("id")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("release-url")

	return cmd
}
