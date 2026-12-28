package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/internal/config"
	"github.com/SmileLulz/pkgferry/internal/installer/native"
)

func newNativeInstallCommand() *cobra.Command {
	var (
		id              string
		name            string
		releaseURL      string
		releaseTagRegex string
		assetPattern    string
		packageFormat   string

		checksumURL      string
		signatureURL     string
		publicKeyURL     string
		gpgFingerprint   string
		requireSignature bool
	)

	command := &cobra.Command{
		Use:   "native",
		Short: "Install or update a native distribution package",
		Long: `Install or update a native distribution package from a public HTML release page.

On Linux, the package format is detected from the current distribution:
DEB, RPM, or Arch packages.

On Android/Termux, only Termux-compatible DEB packages are supported.

The system package manager handles installation, dependency resolution,
and updates.

pkgferry does not track, list, or uninstall native packages.
`,
		Args: cobra.NoArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, loadErr := config.Load()
			if loadErr != nil {
				return fmt.Errorf("load configuration: %w", loadErr)
			}

			format := cfg.Native.PackageFormat

			if packageFormat != "" {
				format = packageFormat
			}

			manager, err := native.NewManager(native.ManagerOptions{
				PackageFormat: native.Format(format),
			})
			if err != nil {
				return fmt.Errorf("initialize Native manager: %w", err)
			}

			result, err := manager.Install(cmd.Context(), native.Request{
				ID:               id,
				Name:             name,
				ReleaseURL:       releaseURL,
				ReleaseTagRegex:  releaseTagRegex,
				AssetPattern:     assetPattern,
				ChecksumURL:      checksumURL,
				SignatureURL:     signatureURL,
				PublicKeyURL:     publicKeyURL,
				GPGFingerprint:   gpgFingerprint,
				RequireSignature: requireSignature,
			})
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintf(
				cmd.OutOrStdout(),
				"%s: %s (%s)\nPackage: %s\nVersion: %s\nFormat: %s\nManager: %s\nSHA-256: %s\n",
				result.Action,
				result.Name,
				result.ID,
				result.PackageName,
				result.Version,
				result.PackageFormat,
				result.PackageManager,
				result.SHA256,
			); err != nil {
				return err
			}

			if result.SignatureVerified {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "Verified GPG fingerprint: %s\n", result.VerifiedFingerprint)
				return err
			}

			return nil
		},
	}

	flags := command.Flags()

	flags.StringVar(&id, "id", "", "Application identifier")
	flags.StringVar(&name, "name", "", "Application display name")
	flags.StringVar(&releaseURL, "release-url", "", "Public HTML release page URL")

	flags.StringVar(
		&releaseTagRegex,
		"release-tag-regex",
		"",
		"Select the newest release whose tag matches this regular expression",
	)

	flags.StringVar(
		&assetPattern,
		"asset-regex",
		"",
		"Filter native package assets using a regular expression",
	)

	flags.StringVar(
		&packageFormat,
		"package-format",
		"",
		"Override the configured package format: auto, deb, rpm, or arch",
	)

	flags.StringVar(&checksumURL, "checksum-url", "", "Publisher SHA-256 checksum file URL")
	flags.StringVar(&signatureURL, "signature-url", "", "Detached OpenPGP signature URL")
	flags.StringVar(&publicKeyURL, "gpg-key-url", "", "Publisher OpenPGP public key URL")
	flags.StringVar(&gpgFingerprint, "gpg-fingerprint", "", "Expected publisher OpenPGP fingerprint")

	flags.BoolVar(
		&requireSignature,
		"require-signature",
		false,
		"Reject packages without a cryptographically verified signature",
	)

	_ = command.MarkFlagRequired("id")
	_ = command.MarkFlagRequired("name")
	_ = command.MarkFlagRequired("release-url")

	return command
}
