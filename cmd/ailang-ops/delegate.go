package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	config "github.com/sunholo-data/ailang/internal/ops/opsconfig"
)

func langBinaryName() string {
	if runtime.GOOS == "windows" {
		return "ailang.exe"
	}
	return "ailang"
}

// isSameExecutable reports whether a and b resolve to the same file on disk.
// Guards against infinite exec loops if a user symlinks or hardlinks ailang
// back to ailang-ops.
func isSameExecutable(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return false
	}
	return os.SameFile(sa, sb)
}

func isExecutableFile(path string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return st.Mode().Perm()&0111 != 0
}

// findLangBinary locates the companion `ailang` binary using the symmetric
// resolution order:
//  1. Beside the running ailang-ops executable (and beside its resolved symlink target)
//  2. On PATH via exec.LookPath
//
// Any candidate pointing to selfExe itself is rejected.
func findLangBinary(selfExe string) (string, bool) {
	name := langBinaryName()
	if selfExe != "" {
		sibling := filepath.Join(filepath.Dir(selfExe), name)
		if isExecutableFile(sibling) && !isSameExecutable(selfExe, sibling) {
			return sibling, true
		}
		if resolved, err := filepath.EvalSymlinks(selfExe); err == nil && resolved != selfExe {
			resolvedSibling := filepath.Join(filepath.Dir(resolved), name)
			if isExecutableFile(resolvedSibling) && !isSameExecutable(selfExe, resolvedSibling) {
				return resolvedSibling, true
			}
		}
	}
	if onPath, err := exec.LookPath(name); err == nil {
		if !isSameExecutable(selfExe, onPath) {
			return onPath, true
		}
	}
	return "", false
}

// delegateToLang forwards a language command to the companion `ailang` binary
// with a strict 1-hop AILANG_DELEGATED_FROM loop guard. Exits with code 2 on
// loop detection or when `ailang` is absent.
func delegateToLang(label string, forwardArgs []string) {
	if from := config.DelegatedFrom(); from != "" {
		fmt.Fprintf(os.Stderr, "ailang-ops %s: delegation loop blocked (%s=%s)\n", label, config.EnvDelegatedFrom, from)
		os.Exit(2)
	}
	selfExe, _ := os.Executable()
	if langPath, ok := findLangBinary(selfExe); ok {
		execLangBinary(langPath, forwardArgs)
		return
	}
	fmt.Fprintf(os.Stderr, "ailang-ops %s: requires companion ailang binary (not found beside ailang-ops or on PATH); install ailang\n", label)
	os.Exit(2)
}

// langBinaryVersionLine probes companion `ailang --version` with a strict
// single-hop AILANG_DELEGATED_FROM guard so mutual `--version` calls never
// recurse into a fork chain.
func langBinaryVersionLine() string {
	if config.DelegatedFrom() != "" {
		return ""
	}
	selfExe, _ := os.Executable()
	langPath, ok := findLangBinary(selfExe)
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, langPath, "--version")
	cmd.Env = append(os.Environ(), config.EnvDelegatedFrom+"=ailang-ops")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	firstLine := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	firstLine = strings.TrimPrefix(firstLine, "AILANG ")
	if firstLine == "" {
		return ""
	}
	return fmt.Sprintf("Lang:   %s (%s)", firstLine, langPath)
}
