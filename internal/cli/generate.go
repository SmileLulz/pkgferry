package cli

import (
	"github.com/spf13/cobra"
)

func newGenerateCommand() *cobra.Command {
	generate := &cobra.Command{
		Use:     "generate",
		Aliases: []string{"gen"},
		Short:   "Generate application installer scripts",
	}

	generate.AddCommand(
		newAppImageGenerateCommand(),
		newBinaryGenerateCommand(),
		newNativeGenerateCommand(),
		newBundleGenerateCommand(),
	)

	return generate
}
