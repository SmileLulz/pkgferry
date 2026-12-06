package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/src/config"
)

func NewRootCommand() *cobra.Command {
	var generate bool
	var force bool

	root := &cobra.Command{
		Use:   "pkgferry",
		Short: "A lightweight application installer for Linux",
		Long: `pkgferry installs and updates applications from public release pages using independent
installation backends.

It supports AppImage, standalone Linux binary, and native package installation.
Release information is discovered directly from public HTML pages.

Examples:
  pkgferry generate appimage ./scripts/example.sh
  pkgferry generate binary ./scripts/example.sh
  pkgferry generate native ./scripts/example.sh

  pkgferry install appimage --help
  pkgferry install binary --help
  pkgferry install native --help

  pkgferry list

  pkgferry uninstall appimage ente-auth
  pkgferry uninstall binary gitfourchette
  pkgferry uninstall native example-package

  pkgferry version
  pkgferry completion bash
`,
		Version: Version,

		Args: cobra.ArbitraryArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			if !generate {
				return cmd.Help()
			}

			if len(args) != 2 {
				return fmt.Errorf("usage: pkgferry --gen <backend> <output-script>")
			}

			return generateInstallerScript(cmd.OutOrStdout(), args[0], args[1], force)
		},

		SilenceErrors:     true,
		SilenceUsage:      true,
		DisableAutoGenTag: true,
	}

	root.Flags().BoolVarP(&generate, "gen", "g", false, "Generate an installer script")

	root.Flags().BoolVar(&force, "force", false, "Overwrite an existing generated script")

	root.SetVersionTemplate("pkgferry {{.Version}}\n")

	root.CompletionOptions.DisableDefaultCmd = true

	root.AddCommand(
		newGenerateCommand(),
		newInstallCommand(),
		newListCommand(),
		newUninstallCommand(),
		newVersionCommand(),
		newCompletionCommand(root),
		newManCommand(root),
	)

	return root
}

func Execute() error {
	if _, err := config.Ensure(); err != nil {
		return fmt.Errorf("initialize pkgferry: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	root := NewRootCommand()
	root.SetContext(ctx)

	return root.Execute()
}
