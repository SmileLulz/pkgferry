package cmd

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

type scriptGenerator func(io.Writer, string, bool) error

var scriptGenerators = map[string]scriptGenerator{
	"appimage": generateAppImageScript,
	"binary":   generateBinaryScript,
	"native":   generateNativeScript,
}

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
	)

	return generate
}

func generateInstallerScript(
	output io.Writer,
	backend string,
	path string,
	force bool,
) error {
	generator, ok := scriptGenerators[backend]
	if !ok {
		return fmt.Errorf(
			"unsupported installer backend %q; available backends: appimage, binary, native",
			backend,
		)
	}

	return generator(output, path, force)
}
