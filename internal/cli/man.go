package cli

import (
	"fmt"
	"os"
	"path/filepath"

	appversion "github.com/SmileLulz/pkgferry/internal/version"
	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
)

func newManCommand(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "man [output-directory]",
		Short: "Generate Unix manual pages",
		Args:  cobra.MaximumNArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			outputDir := "man"

			if len(args) == 1 {
				outputDir = args[0]
			}

			outputDir, err := filepath.Abs(outputDir)
			if err != nil {
				return fmt.Errorf("resolve output directory: %w", err)
			}

			if err := os.MkdirAll(outputDir, 0o755); err != nil {
				return fmt.Errorf("create output directory: %w", err)
			}

			header := &doc.GenManHeader{
				Title:   "pkgferry",
				Section: "1",
				Source:  fmt.Sprintf("pkgferry %s", appversion.Version),
				Manual:  "pkgferry manual",
			}

			if err := doc.GenManTree(root, header, outputDir); err != nil {
				return fmt.Errorf("generate manual pages: %w", err)
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Generated manual pages in %s\n", outputDir)

			return err
		},
	}
}
