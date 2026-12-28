package cli

import "github.com/spf13/cobra"

func newInstallCommand() *cobra.Command {
	install := &cobra.Command{
		Use:   "install",
		Short: "Install or update an application using a selected backend",
	}

	install.AddCommand(
		newAppImageInstallCommand(),
		newBinaryInstallCommand(),
		newNativeInstallCommand(),
		newBundleInstallCommand(),
	)

	return install
}
