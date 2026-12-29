package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/SmileLulz/pkgferry/internal/config"
	appversion "github.com/SmileLulz/pkgferry/internal/version"
)

func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "pkgferry",
		Short: "A lightweight application installer for Linux",
		Long: `pkgferry installs and updates applications from public release pages
using independent installation backends.

Standalone binary installation supports Linux, macOS, Windows, and
Android through Termux.

Native distribution package installation supports Linux and
Android/Termux only.

AppImage installation supports Linux only.
`,
		Version:           appversion.Version,
		SilenceErrors:     true,
		SilenceUsage:      true,
		DisableAutoGenTag: true,
	}

	root.SetVersionTemplate(fmt.Sprintf(
		"pkgferry {{.Version}}\nCommit: %s\nBuilt: %s\n",
		Commit,
		BuildDate,
	))

	root.CompletionOptions.DisableDefaultCmd = true

	root.AddCommand(
		newGenerateCommand(),
		newInstallCommand(),
		newListCommand(),
		newUninstallCommand(),
		newCompletionCommand(root),
		newManCommand(root),
	)

	disableHelpSubcommands(root)

	return root
}

func disableHelpSubcommands(command *cobra.Command) {
	for _, child := range command.Commands() {
		disableHelpSubcommands(child)
	}

	command.SetHelpCommand(&cobra.Command{
		Use:    "help [command]",
		Short:  "Help is available through the --help flag",
		Hidden: true,
		Args:   cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			parent := cmd.Parent()

			if parent == nil {
				return fmt.Errorf(
					"the help subcommand is disabled; use pkgferry --help",
				)
			}

			return fmt.Errorf(
				"the help subcommand is disabled; use %q instead",
				parent.CommandPath()+" --help",
			)
		},
	})
}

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
