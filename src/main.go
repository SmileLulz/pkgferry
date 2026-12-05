package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/SmileLulz/pkgferry/src/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			if code := exitErr.ExitCode(); code >= 0 {
				os.Exit(code)
			}
		}

		fmt.Fprintf(os.Stderr, "pkgferry: %v\n", err)
		os.Exit(1)
	}
}
