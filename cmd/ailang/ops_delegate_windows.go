//go:build ailang_lang && windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// execOpsBinary invokes ailang-ops as a child process on Windows, forwarding
// stdio and exiting with the child's exact status code.
func execOpsBinary(opsPath string, args []string) {
	cmd := exec.Command(opsPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "ailang: failed to run %s: %v\n", opsPath, err)
		os.Exit(126)
	}
	os.Exit(0)
}
