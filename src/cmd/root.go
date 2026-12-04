package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/SmileLulz/pkgferry/src/config"
	"github.com/spf13/cobra"
)

func NewRootCommand() *cobra.Command {
	var generate bool
	var force bool

	root := &cobra.Command{
		Use:   "pkgferry",
		Short: "A lightweight application installer backend",
		Long: `pkgferry installs and updates applications from public release pages.

It currently supports AppImage installation.

Release discovery uses HTML rather than hosting-provider APIs.

Examples:
  pkgferry --gen appimage ./scripts/gitfourchette.sh
  pkgferry generate appimage ./scripts/ente-auth.sh

  pkgferry install appimage \
    --id gitfourchette \
    --name GitFourchette \
    --release-url https://github.com/GitFourchette/GitFourchette/releases/latest

  pkgferry version
  pkgferry completion bash
`,
		Version: Version,

		Args: cobra.ArbitraryArgs,

		RunE: func(cmd *cobra.Command, args []string) error {
			if !generate {
				return cmd.Help()
			}

			if len(args) != 2 || args[0] != "appimage" {
				return fmt.Errorf(
					"usage: pkgferry --gen appimage <output-script>",
				)
			}

			return generateAppImageScript(
				cmd.OutOrStdout(),
				args[1],
				force,
			)
		},

		SilenceErrors:     true,
		SilenceUsage:      true,
		DisableAutoGenTag: true,
	}

	root.Flags().BoolVarP(
		&generate,
		"gen",
		"g",
		false,
		"Generate an installer script",
	)

	root.Flags().BoolVar(
		&force,
		"force",
		false,
		"Overwrite an existing generated script",
	)

	root.SetVersionTemplate("pkgferry {{.Version}}\n")

	root.CompletionOptions.DisableDefaultCmd = true

	root.AddCommand(
		newGenerateCommand(),
		newInstallCommand(),
		newVersionCommand(),
		newCompletionCommand(root),
		newManCommand(root),
	)

	return root
}

// Execute initializes the application and executes the root command.
func Execute() error {
	if _, err := config.Ensure(); err != nil {
		return fmt.Errorf("initialize pkgferry: %w", err)
	}

	ctx, cancel := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
	)
	defer cancel()

	root := NewRootCommand()
	root.SetContext(ctx)

	return root.Execute()
}
