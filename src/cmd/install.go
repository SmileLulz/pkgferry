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
		id              string
		name            string
		releaseURL      string
		releaseTagRegex string
		assetPattern    string

		installDir            string
		installDirSubfolder   bool
		noInstallDirSubfolder bool

		checksumURL      string
		signatureURL     string
		publicKeyURL     string
		gpgFingerprint   string
		requireSignature bool

		iconURL string
	)

	cmd := &cobra.Command{
		Use:   "appimage",
		Short: "Install or update an AppImage",

		Long: `Install or update an AppImage from a public HTML release page.

Release information and assets are discovered from HTML pages.

The installation directory can be configured globally.

Application-specific scripts can override the directory and
whether an application-specific subdirectory is created.

Desktop integration is performed automatically.

Publisher checksum and signature verification are supported.`,

		Args: cobra.NoArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load()
			if err != nil {
				return fmt.Errorf("load configuration: %w", err)
			}

			if installDirSubfolder && noInstallDirSubfolder {
				return fmt.Errorf(
					"--install-dir-subfolder and --no-install-dir-subfolder cannot be used together",
				)
			}

			targetDir := cfg.AppImage.InstallDir

			if installDir != "" {
				targetDir, err = appdirs.ExpandHome(installDir)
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
				StateDir: filepath.Join(stateDir, "apps"),
			})
			if err != nil {
				return fmt.Errorf("initialize AppImage manager: %w", err)
			}

			result, err := manager.Install(
				cmd.Context(),
				appimage.Request{
					ID:                  id,
					Name:                name,
					ReleaseURL:          releaseURL,
					ReleaseTagRegex:     releaseTagRegex,
					AssetPattern:        assetPattern,
					InstallDir:          targetDir,
					InstallDirSubfolder: useSubfolder,

					ChecksumURL:      checksumURL,
					SignatureURL:     signatureURL,
					PublicKeyURL:     publicKeyURL,
					GPGFingerprint:   gpgFingerprint,
					RequireSignature: requireSignature,

					IconURL: iconURL,
				},
			)
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintf(
				cmd.OutOrStdout(),
				"%s: %s (%s)\nPath: %s\nSHA-256: %s\nDesktop: %s\n",
				result.Action,
				result.Name,
				result.Version,
				result.Path,
				result.SHA256,
				result.DesktopPath,
			); err != nil {
				return err
			}

			if result.IconPath != "" {
				if _, err := fmt.Fprintf(
					cmd.OutOrStdout(),
					"Icon: %s\n",
					result.IconPath,
				); err != nil {
					return err
				}
			}

			return nil
		},
	}

	flags := cmd.Flags()

	flags.StringVar(&id, "id", "", "Application identifier")
	flags.StringVar(&name, "name", "", "Application display name")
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
	flags.StringVar(&iconURL, "icon-url", "", "Override the embedded application icon with a URL")

	_ = cmd.MarkFlagRequired("id")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("release-url")

	return cmd
}
