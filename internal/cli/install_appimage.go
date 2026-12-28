package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/internal/appdirs"
	"github.com/SmileLulz/pkgferry/internal/config"
	"github.com/SmileLulz/pkgferry/internal/installer/appimage"
)

func newAppImageInstallCommand() *cobra.Command {
	var (
		id                    string
		name                  string
		description           string
		releaseURL            string
		releaseTagRegex       string
		assetPattern          string
		installDir            string
		installDirSubfolder   bool
		noInstallDirSubfolder bool
		checksumURL           string
		signatureURL          string
		publicKeyURL          string
		gpgFingerprint        string
		requireSignature      bool
		desktopIntegration    bool
		noDesktopIntegration  bool
		iconURL               string
	)

	cmd := &cobra.Command{
		Use:   "appimage",
		Short: "Install or update an AppImage",
		Long: `Install or update an AppImage from a public HTML release page.

Release information and assets are discovered from HTML pages.

The installation directory can be configured globally.

Application-specific scripts can override the directory and
whether an application-specific subdirectory is created.

Desktop integration is optional and disabled by default.
It can be enabled globally in configuration or overridden per installation.

Publisher checksum and signature verification are supported.`,

		Args: cobra.NoArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, loadErr := config.Load()
			if loadErr != nil {
				return fmt.Errorf("load configuration: %w", loadErr)
			}

			useDesktopIntegration, integrationErr := resolveDesktopIntegration(
				cfg.AppImage.DesktopIntegration,
				desktopIntegration,
				noDesktopIntegration,
			)
			if integrationErr != nil {
				return integrationErr
			}

			if installDirSubfolder && noInstallDirSubfolder {
				return fmt.Errorf(
					"--install-dir-subfolder and --no-install-dir-subfolder cannot be used together",
				)
			}

			targetDir := cfg.AppImage.InstallDir

			if installDir != "" {
				expandedDir, err := appdirs.ExpandHome(installDir)
				if err != nil {
					return fmt.Errorf("resolve installation directory: %w", err)
				}

				targetDir = expandedDir

				if !filepath.IsAbs(targetDir) {
					absoluteDir, err := filepath.Abs(targetDir)
					if err != nil {
						return fmt.Errorf("resolve installation directory: %w", err)
					}

					targetDir = absoluteDir
				}
			}

			useSubfolder := cfg.AppImage.InstallDirSubfolder

			if installDirSubfolder {
				useSubfolder = true
			}

			if noInstallDirSubfolder {
				useSubfolder = false
			}

			stateDir, err := appdirs.StateDir("pkgferry")
			if err != nil {
				return fmt.Errorf("resolve state directory: %w", err)
			}

			manager, err := appimage.NewManager(appimage.ManagerOptions{
				StateDir: filepath.Join(stateDir, "appimages"),
			})
			if err != nil {
				return fmt.Errorf("initialize AppImage manager: %w", err)
			}

			result, err := manager.Install(
				cmd.Context(),
				appimage.Request{
					ID:                  id,
					Name:                name,
					Description:         description,
					ReleaseURL:          releaseURL,
					ReleaseTagRegex:     releaseTagRegex,
					AssetPattern:        assetPattern,
					InstallDir:          targetDir,
					InstallDirSubfolder: useSubfolder,
					ChecksumURL:         checksumURL,
					SignatureURL:        signatureURL,
					PublicKeyURL:        publicKeyURL,
					GPGFingerprint:      gpgFingerprint,
					RequireSignature:    requireSignature,
					DesktopIntegration:  useDesktopIntegration,
					IconURL:             iconURL,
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

			if result.DesktopPath != "" {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Desktop: %s\n", result.DesktopPath); err != nil {
					return err
				}
			}

			if result.IconPath != "" {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Icon: %s\n", result.IconPath); err != nil {
					return err
				}
			}

			return nil
		},
	}

	flags := cmd.Flags()

	flags.StringVar(&id, "id", "", "Application identifier")
	flags.StringVar(&name, "name", "", "Application display name")
	flags.StringVar(&description, "description", "", "Application description used in the desktop entry")
	flags.StringVar(&releaseURL, "release-url", "", "Public HTML release page URL")
	flags.StringVar(&releaseTagRegex, "release-tag-regex", "", "Select the newest release whose tag matches this regular expression")
	flags.StringVar(&assetPattern, "asset-regex", "", "AppImage asset matching regular expression")
	flags.StringVar(&installDir, "install-dir", "", "Override the global AppImage installation directory")
	flags.BoolVar(&installDirSubfolder, "install-dir-subfolder", false, "Create an application-specific installation directory")
	flags.BoolVar(&noInstallDirSubfolder, "no-install-dir-subfolder", false, "Disable application-specific installation directories")
	flags.StringVar(&checksumURL, "checksum-url", "", "Publisher SHA-256 checksum file URL")
	flags.StringVar(&signatureURL, "signature-url", "", "Detached OpenPGP signature URL")
	flags.StringVar(&publicKeyURL, "gpg-key-url", "", "Publisher OpenPGP public key URL")
	flags.StringVar(&gpgFingerprint, "gpg-fingerprint", "", "Expected publisher OpenPGP fingerprint")
	flags.BoolVar(&requireSignature, "require-signature", false, "Reject AppImages without a cryptographically verified signature")
	flags.BoolVar(&desktopIntegration, "desktop-integration", false, "Enable desktop menu entry and application icon integration")
	flags.BoolVar(&noDesktopIntegration, "no-desktop-integration", false, "Disable desktop integration")
	flags.StringVar(&iconURL, "icon-url", "", "Override the embedded application icon with a URL")

	_ = cmd.MarkFlagRequired("id")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("release-url")

	return cmd
}
