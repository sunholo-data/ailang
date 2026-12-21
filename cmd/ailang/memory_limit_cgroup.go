package main

import "github.com/sunholo-data/ailang/internal/clikit"

func resolveMemoryLimit(flag string) (int64, string, error) {
	return clikit.ResolveMemoryLimit(flag)
}

func cgroupMemoryLimitFrom(root string) (int64, string, error) {
	return clikit.CgroupMemoryLimitFrom(root)
}

func applyResolvedMemoryLimit(flag string, quiet bool) (int64, error) {
	return clikit.ApplyResolvedMemoryLimit(flag, quiet)
}

func setCgroupRootForTest(root string) { clikit.CgroupRootForTest = root }
