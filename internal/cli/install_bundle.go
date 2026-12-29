package cli

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/internal/appdirs"
	"github.com/SmileLulz/pkgferry/internal/config"
	"github.com/SmileLulz/pkgferry/internal/installer/bundle"
)

func newBundleInstallCommand() *cobra.Command {
	var (
		id                   string
		name                 string
		description          string
		iconURL              string
		terminal             bool
		categories           string
		desktopIntegration   bool
		noDesktopIntegration bool
		releaseURL           string
		releaseTagRegex      string
		assetPattern         string
		installDir           string
		entrypoint           string
		checksumURL          string
		signatureURL         string
		publicKeyURL         string
		gpgFingerprint       string
		requireSignature     bool
	)

	command := &cobra.Command{
		Use:   "bundle",
		Short: "Install or update a portable application bundle",
		Long: `Install or update a portable application bundle from a public HTML release page.

Supported formats: ZIP, TAR, TAR.GZ, TAR.BZ2, TAR.XZ, TAR.ZST and 7-Zip.

The application is extracted into an isolated, application-specific directory.
The entrypoint must be specified relative to the archive root.

Archive extraction validates paths and rejects symbolic links and special files.
Existing user-created files are preserved during updates.

Publisher SHA-256 checksums and detached GPG signatures can optionally be verified.`,
		Args: cobra.NoArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load()
			if err != nil {
				return fmt.Errorf("load configuration: %w", err)
			}

			desktopEnabled, err := resolveDesktopIntegration(
				cfg.Bundle.DesktopIntegration,
				desktopIntegration,
				noDesktopIntegration,
			)
			if err != nil {
				return err
			}

			targetDir := cfg.Bundle.InstallDir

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

			stateDir, err := appdirs.StateDir("pkgferry")
			if err != nil {
				return fmt.Errorf("resolve state directory: %w", err)
			}

			manager, err := bundle.NewManager(bundle.ManagerOptions{
				StateDir: filepath.Join(stateDir, "bundles"),
			})
			if err != nil {
				return fmt.Errorf("initialize bundle manager: %w", err)
			}

			result, err := manager.Install(cmd.Context(), bundle.Request{
				ID:                 id,
				Name:               name,
				Description:        description,
				IconURL:            iconURL,
				Terminal:           terminal,
				Categories:         categories,
				DesktopIntegration: desktopEnabled,
				ReleaseURL:         releaseURL,
				ReleaseTagRegex:    releaseTagRegex,
				AssetPattern:       assetPattern,
				InstallDir:         targetDir,
				Entrypoint:         entrypoint,
				ChecksumURL:        checksumURL,
				SignatureURL:       signatureURL,
				PublicKeyURL:       publicKeyURL,
				GPGFingerprint:     gpgFingerprint,
				RequireSignature:   requireSignature,
			})
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintf(
				cmd.OutOrStdout(),
				"%s: %s (%s)\nInstall directory: %s\nEntrypoint: %s\nSHA-256: %s\n",
				result.Action,
				result.Name,
				result.Version,
				result.InstallDir,
				result.Path,
				result.SHA256,
			); err != nil {
				return err
			}

			if result.DesktopPath != "" {
				_, err := fmt.Fprintf(
					cmd.OutOrStdout(),
					"Desktop integration: %s\n",
					result.DesktopPath,
				)
				if err != nil {
					return err
				}
			}

			if result.SignatureVerified {
				_, err := fmt.Fprintf(
					cmd.OutOrStdout(),
					"GPG fingerprint: %s\n",
					result.VerifiedFingerprint,
				)
				return err
			}

			return nil
		},
	}

	command.Flags().StringVar(&id, "id", "", "Stable application identifier")
	command.Flags().StringVar(&name, "name", "", "Application display name")
	command.Flags().StringVar(&description, "description", "", "Application description for the desktop launcher")
	command.Flags().StringVar(&iconURL, "icon-url", "", "Application icon URL (PNG/SVG, ICNS, or ICO depending on platform)")
	command.Flags().StringVar(&categories, "categories", "Utility;", "Desktop application categories")
	command.Flags().BoolVar(&terminal, "terminal", false, "Launch the application through a terminal")
	command.Flags().BoolVar(&desktopIntegration, "desktop-integration", false, "Create a native application launcher")
	command.Flags().BoolVar(&noDesktopIntegration, "no-desktop-integration", false, "Disable native application launcher creation")
	command.Flags().StringVar(&releaseURL, "release-url", "", "Public HTML release page URL")
	command.Flags().StringVar(&releaseTagRegex, "release-tag-regex", "", "Regex used to identify release tags")
	command.Flags().StringVar(&assetPattern, "asset-regex", "", "Regex used to select an archive asset")
	command.Flags().StringVar(&installDir, "install-dir", "", "Override the bundle installation root")
	command.Flags().StringVar(&entrypoint, "entrypoint", "", "Application executable path relative to the archive root")
	command.Flags().StringVar(&checksumURL, "checksum-url", "", "Publisher SHA-256 checksum file URL")
	command.Flags().StringVar(&signatureURL, "signature-url", "", "Detached OpenPGP signature URL")
	command.Flags().StringVar(&publicKeyURL, "gpg-key-url", "", "Publisher OpenPGP public key URL")
	command.Flags().StringVar(&gpgFingerprint, "gpg-fingerprint", "", "Expected publisher OpenPGP fingerprint")
	command.Flags().BoolVar(&requireSignature, "require-signature", false, "Reject unsigned bundles or signatures without a valid pinned fingerprint")

	for _, flag := range []string{
		"id",
		"name",
		"release-url",
		"entrypoint",
	} {
		_ = command.MarkFlagRequired(flag)
	}

	return command
}
