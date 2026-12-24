package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sunholo-data/ailang/internal/pipeline"
)

// projectCompileCache is where AILANG kept compiled modules until v1.6, in every
// project. Nothing reads it any more, and nothing but `compile-clear --project`
// removes it.
var projectCompileCache = filepath.Join(".ailang", "cache", "compile")

func openCompileCache() *pipeline.CacheStore {
	cs, err := pipeline.NewCacheStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	return cs
}

// runCompileCacheClear clears the user's compile cache, or with --project the
// unused one an older AILANG left in the current directory.
func runCompileCacheClear(args []string) {
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "--project":
		if _, err := os.Lstat(projectCompileCache); err != nil {
			fmt.Printf("No old compile cache in this directory (%s)\n", projectCompileCache)
			return
		}
		if err := os.RemoveAll(projectCompileCache); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
			os.Exit(1)
		}
		fmt.Printf("Removed the old compile cache %s\n", projectCompileCache)
		return
	default:
		compileCacheUsage("compile-clear [--project]")
	}

	cs := openCompileCache()
	defer cs.Close()
	stats := cs.Stats()
	if err := cs.Clear(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Printf("Cleared %d cached compilation entries from %s\n", stats.Entries, stats.Dir)
}

// runCompileCacheStats shows what the compile cache holds.
func runCompileCacheStats(args []string) {
	if len(args) != 0 {
		compileCacheUsage("compile-stats")
	}
	cs := openCompileCache()
	defer cs.Close()
	stats := cs.Stats()
	fmt.Printf("Compilation cache: %s\n", stats.Dir)
	fmt.Printf("  Entries: %d\n", stats.Entries)
	fmt.Printf("  Size:    %.1f MB\n", float64(stats.Bytes)/(1<<20))
	if _, err := os.Lstat(projectCompileCache); err == nil {
		fmt.Printf("%s in this directory is from an older AILANG and is not used; "+
			"`ailang cache compile-clear --project` removes it\n", projectCompileCache)
	}
}

func compileCacheUsage(form string) {
	fmt.Fprintf(os.Stderr, "Usage: ailang cache %s\n", form)
	os.Exit(1)
}
