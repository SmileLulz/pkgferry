package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/internal/appdirs"
	"github.com/SmileLulz/pkgferry/internal/config"
	staticbinary "github.com/SmileLulz/pkgferry/internal/installer/binary"
)

func newBinaryInstallCommand() *cobra.Command {
	var (
		id                    string
		name                  string
		description           string
		binaryName            string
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
		requireStatic         bool
		desktopIntegration    bool
		noDesktopIntegration  bool
		iconURL               string
	)

	cmd := &cobra.Command{
		Use:   "binary",
		Short: "Install or update a standalone Linux binary",
		Long: `Install or update a standalone Linux ELF executable from a public
HTML release page.

Release information and downloadable assets are discovered from HTML.
The executable is checked against the host architecture before installation.
Publisher checksums and detached GPG signatures can optionally be verified.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, loadErr := config.Load()
			if loadErr != nil {
				return fmt.Errorf("load configuration: %w", loadErr)
			}

			useDesktopIntegration, integrationErr := resolveDesktopIntegration(
				cfg.Binary.DesktopIntegration,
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

			targetDir := cfg.Binary.InstallDir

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

			useSubfolder := cfg.Binary.InstallDirSubfolder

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

			manager, err := staticbinary.NewManager(staticbinary.ManagerOptions{
				StateDir: filepath.Join(stateDir, "binaries"),
			})
			if err != nil {
				return fmt.Errorf("initialize binary manager: %w", err)
			}

			result, err := manager.Install(
				cmd.Context(),
				staticbinary.Request{
					ID:                  id,
					Name:                name,
					Description:         description,
					BinaryName:          binaryName,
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
					RequireStatic:       requireStatic,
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

			if result.SignatureVerified {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "GPG fingerprint: %s\n", result.VerifiedFingerprint); err != nil {
					return err
				}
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
	flags.StringVar(&binaryName, "binary-name", "", "Installed executable filename (defaults to ID)")
	flags.StringVar(&releaseURL, "release-url", "", "Public HTML release page URL")
	flags.StringVar(&releaseTagRegex, "release-tag-regex", "", "Select the newest release whose tag matches this regular expression")
	flags.StringVar(&assetPattern, "asset-regex", "", "Standalone binary asset matching regular expression")
	flags.StringVar(&installDir, "install-dir", "", "Override the global binary installation directory")
	flags.BoolVar(&installDirSubfolder, "install-dir-subfolder", false, "Create an application-specific installation directory")
	flags.BoolVar(&noInstallDirSubfolder, "no-install-dir-subfolder", false, "Disable application-specific installation directories")
	flags.StringVar(&checksumURL, "checksum-url", "", "Publisher SHA-256 checksum file URL")
	flags.StringVar(&signatureURL, "signature-url", "", "Detached OpenPGP signature URL")
	flags.StringVar(&publicKeyURL, "gpg-key-url", "", "Publisher OpenPGP public key URL")
	flags.StringVar(&gpgFingerprint, "gpg-fingerprint", "", "Expected publisher OpenPGP fingerprint")
	flags.BoolVar(&requireSignature, "require-signature", false, "Reject binaries without a cryptographically verified signature")
	flags.BoolVar(&requireStatic, "require-static", false, "Reject dynamically linked ELF executables")
	flags.BoolVar(&desktopIntegration, "desktop-integration", false, "Enable desktop menu entry and application icon integration")
	flags.BoolVar(&noDesktopIntegration, "no-desktop-integration", false, "Disable desktop integration")
	flags.StringVar(&iconURL, "icon-url", "", "Application icon URL for desktop integration")

	_ = cmd.MarkFlagRequired("id")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("release-url")

	return cmd
}
