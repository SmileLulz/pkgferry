package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/SmileLulz/pkgferry/internal/cli"
	"github.com/SmileLulz/pkgferry/internal/launcher"
)

func main() {
	handled, launchErr := launcher.RunDesktopLauncher()

	if handled {
		if launchErr != nil {
			fmt.Fprintf(os.Stderr, "pkgferry launcher: %v\n", launchErr)

			if exitErr, ok := errors.AsType[*exec.ExitError](launchErr); ok {
				if code := exitErr.ExitCode(); code >= 0 {
					os.Exit(code)
				}
			}

			os.Exit(1)
		}

		return
	}

	if err := cli.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "pkgferry: %v\n", err)

		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			if code := exitErr.ExitCode(); code >= 0 {
				os.Exit(code)
			}
		}

		os.Exit(1)
	}
}
