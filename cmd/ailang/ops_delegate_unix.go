//go:build ailang_lang && !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

// execOpsBinary replaces the current process with ailang-ops so PID, TTY,
// signals, stdio, and exit code match invoking ailang-ops directly.
func execOpsBinary(opsPath string, args []string) {
	argv := make([]string, 0, 1+len(args))
	argv = append(argv, opsPath)
	argv = append(argv, args...)
	if err := syscall.Exec(opsPath, argv, os.Environ()); err != nil {
		fmt.Fprintf(os.Stderr, "ailang: failed to exec %s: %v\n", opsPath, err)
		os.Exit(126)
	}
}
