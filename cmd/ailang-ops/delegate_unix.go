//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

func execLangBinary(langPath string, args []string) {
	argv := make([]string, 0, 1+len(args))
	argv = append(argv, langPath)
	argv = append(argv, args...)
	env := append(os.Environ(), config.EnvDelegatedFrom+"=ailang-ops")
	if err := syscall.Exec(langPath, argv, env); err != nil {
		fmt.Fprintf(os.Stderr, "ailang-ops: failed to exec %s: %v\n", langPath, err)
		os.Exit(126)
	}
}
