package clikit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
)

// CgroupFraction is the share of the cgroup limit handed to Go's GOMEMLIMIT.
const CgroupFraction = 0.9

// CgroupRootForTest overrides the cgroup mount for tests.
var CgroupRootForTest string

// ResolveMemoryLimit turns the --max-memory text (flag beats AILANG_MEMLIMIT)
// into a byte limit and a human source. 0 means none.
func ResolveMemoryLimit(flag string) (limit int64, source string, err error) {
	spec := strings.TrimSpace(flag)
	from := "--max-memory"
	if spec == "" {
		spec = strings.TrimSpace(config.MemLimit())
		from = config.EnvMemLimit
	}
	if spec == "" {
		return 0, "none", nil
	}
	if strings.EqualFold(spec, "cgroup") {
		if runtime.GOOS != "linux" && CgroupRootForTest == "" {
			return 0, fmt.Sprintf("%s=cgroup: no cgroups on %s, no limit", from, runtime.GOOS), nil
		}
		root := CgroupRootForTest
		if root == "" {
			root = "/sys/fs/cgroup"
		}
		raw, src, err := CgroupMemoryLimitFrom(root)
		if err != nil {
			return 0, "", fmt.Errorf("%s=cgroup: %w", from, err)
		}
		if raw == 0 {
			return 0, fmt.Sprintf("%s=cgroup: %s", from, src), nil
		}
		return int64(float64(raw) * CgroupFraction), fmt.Sprintf("%s=cgroup: %s x %.2f", from, src, CgroupFraction), nil
	}
	n, err := config.ParseByteSize(spec)
	if err != nil {
		return 0, "", fmt.Errorf("%s: %w (a size such as 256MB or 1GB, or the literal cgroup)", from, err)
	}
	if n <= 0 {
		return 0, "", fmt.Errorf("%s must be positive, got %d", from, n)
	}
	return n, from, nil
}

// CgroupMemoryLimitFrom reads the memory limit under a cgroup mount (v2 then v1).
func CgroupMemoryLimitFrom(root string) (limit int64, source string, err error) {
	for _, rel := range []string{"memory.max", filepath.Join("memory", "memory.limit_in_bytes")} {
		p := filepath.Join(root, rel)
		b, readErr := os.ReadFile(p)
		if errors.Is(readErr, os.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return 0, "", fmt.Errorf("reading %s: %w", p, readErr)
		}
		s := strings.TrimSpace(string(b))
		if s == "max" {
			return 0, rel + " is max (no limit)", nil
		}
		n, perr := strconv.ParseInt(s, 10, 64)
		if perr != nil {
			return 0, "", fmt.Errorf("%s: unparseable %q", p, s)
		}
		if n <= 0 || n >= 1<<62 {
			return 0, rel + " is unlimited (no limit)", nil
		}
		return n, rel, nil
	}
	return 0, "no cgroup memory file under " + root + " (no limit)", nil
}

// ApplyResolvedMemoryLimit resolves and applies the memory limit for a command.
func ApplyResolvedMemoryLimit(flag string, quiet bool) (int64, error) {
	limit, source, err := ResolveMemoryLimit(flag)
	if err != nil {
		return 0, err
	}
	if limit > 0 {
		debug.SetMemoryLimit(limit)
		if !quiet {
			fmt.Fprintf(os.Stderr, "memory limit: %d MB (%s)\n", limit>>20, source)
		}
	} else if !quiet && source != "none" {
		fmt.Fprintf(os.Stderr, "memory limit: none (%s)\n", source)
	}
	return limit, nil
}
