package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/SmileLulz/pkgferry/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "pkgferry: %v\n", err)

		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if code := exitErr.ExitCode(); code >= 0 {
				os.Exit(code)
			}
		}

		os.Exit(1)
	}
}
