//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

func execLangBinary(langPath string, args []string) {
	cmd := exec.Command(langPath, args...)
	cmd.Env = append(os.Environ(), config.EnvDelegatedFrom+"=ailang-ops")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "ailang-ops: failed to run %s: %v\n", langPath, err)
		os.Exit(126)
	}
	os.Exit(0)
}
