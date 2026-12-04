package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newCompletionCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "completion <bash|zsh|fish|powershell>",
		Short: "Generate shell completion scripts",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return fmt.Errorf(
					"expected exactly one shell: bash, zsh, fish, or powershell",
				)
			}

			switch args[0] {
			case "bash", "zsh", "fish", "powershell":
				return nil
			default:
				return fmt.Errorf("unsupported shell %q", args[0])
			}
		},

		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()

			switch args[0] {
			case "bash":
				return root.GenBashCompletionV2(out, true)

			case "zsh":
				return root.GenZshCompletion(out)

			case "fish":
				return root.GenFishCompletion(out, true)

			case "powershell":
				return root.GenPowerShellCompletionWithDesc(out)
			}

			return nil
		},
	}
}
