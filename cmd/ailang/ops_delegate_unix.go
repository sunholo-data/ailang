//go:build ailang_lang && !windows

package main

import (
	"fmt"
	"os"
	"syscall"

	"github.com/sunholo-data/ailang/internal/config"
)

// execOpsBinary replaces the current process with ailang-ops so PID, TTY,
// signals, stdio, and exit code match invoking ailang-ops directly.
// Sets AILANG_DELEGATED_FROM=ailang so the companion binary refuses a second hop.
func execOpsBinary(opsPath string, args []string) {
	argv := make([]string, 0, 1+len(args))
	argv = append(argv, opsPath)
	argv = append(argv, args...)
	env := append(os.Environ(), config.EnvDelegatedFrom+"=ailang")
	if err := syscall.Exec(opsPath, argv, env); err != nil {
		fmt.Fprintf(os.Stderr, "ailang: failed to exec %s: %v\n", opsPath, err)
		os.Exit(126)
	}
}
