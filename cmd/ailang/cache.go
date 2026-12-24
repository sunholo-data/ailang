package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/effects"
	"github.com/sunholo-data/ailang/pkg/embedder"
	"github.com/sunholo-data/ailang/pkg/statedir"
)

// humanDuration supports human-friendly duration parsing including "d" for days.
// Examples: "7d", "30d", "24h", "1h30m", "168h".
type humanDuration time.Duration

func (d *humanDuration) String() string {
	return time.Duration(*d).String()
}

func (d *humanDuration) Set(s string) error {
	dayRegex := regexp.MustCompile(`^(\d+)d$`)
	if matches := dayRegex.FindStringSubmatch(s); len(matches) == 2 {
		days, err := strconv.Atoi(matches[1])
		if err != nil {
			return err
		}
		*d = humanDuration(time.Duration(days) * 24 * time.Hour)
		return nil
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	*d = humanDuration(parsed)
	return nil
}

// cacheCommand handles the 'cache' subcommand for the AILANG brain.
// Two-tier: user (~/.ailang/state/brain.db) + project (.ailang/state/brain.db).
func cacheCommand() {
	if len(os.Args) < 3 {
		printCacheHelp()
		return
	}

	subCmd := os.Args[2]
	args := os.Args[3:]

	switch subCmd {
	case "search":
		runCacheSearch(args)
	case "list", "ls":
		runCacheList(args)
	case "show":
		runCacheShow(args)
	case "put":
		runCachePut(args)
	case "put-resolution":
		runCachePutResolution(args)
	case "promote":
		runCachePromote(args)
	case "stats":
		runCacheStats(args)
	case "gc":
		runCacheGC(args)
	case "delete-namespace":
		runCacheDeleteNamespace(args)
	case "export":
		runCacheExport(args)
	case "import":
		runCacheImport(args)
	case "embed":
		runCacheEmbed(args)
	case "put-vector":
		runCachePutVector(args)
	case "compile-clear":
		runCompileCacheClear(args)
	case "compile-stats":
		runCompileCacheStats(args)
	case "--help", "-h", "help":
		printCacheHelp()
	default:
		fmt.Fprintf(os.Stderr, "%s: unknown subcommand '%s'\n", red("Error"), subCmd)
		printCacheHelp()
		os.Exit(1)
	}
}

// --- Brain store helpers ---

func openBrainStore() (*effects.BrainStore, error) {
	userDB := getUserBrainPath()
	projectDB := getProjectBrainPath()
	return effects.NewBrainStore(userDB, projectDB)
}

func openBrainStoreWithOpts(opts ...effects.CacheOption) (*effects.BrainStore, error) {
	userDB := getUserBrainPath()
	projectDB := getProjectBrainPath()
	return effects.NewBrainStore(userDB, projectDB, opts...)
}

// createEmbedder creates an embedder from config/env.
// Returns nil if no embedder available (graceful fallback).
func createEmbedder() effects.Embedder {
	cfg := embedder.LoadEmbedConfigFromEnv()
	embedder, err := embedder.NewEmbedderFromConfig(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: embedder unavailable (%v), falling back to SimHash\n", err)
		return nil
	}
	return embedder
}

// getUserBrainPath is the cross-project brain under the per-user state dir,
// or "" when none resolves (the caller then skips the user tier rather than
// opening a brain beside the process).
func getUserBrainPath() string {
	p, err := statedir.Path("brain.db")
	if err != nil {
		return ""
	}
	return p
}

func getProjectBrainPath() string {
	// Walk up to find .ailang/ directory (project root marker)
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, ".ailang")); err == nil {
			// A linked git worktree materialises .ailang/state/ from tracked
			// files (evaluations/, sprints/), so the walk stops at the worktree
			// and opens an EMPTY brain that shadows the main checkout's. Agent
			// work is deliberately worktree-isolated here, so that silently
			// gave a cold brain to exactly the sessions that most need a warm
			// one. The brain is a project-knowledge cache and worktrees are
			// transient branches of the same project — sharing the main brain
			// is also the only way accumulated learning isn't fragmented
			// per-branch and lost when the worktree is removed.
			if main := mainWorktreeRoot(dir); main != "" {
				return statedir.Project(main, "brain.db")
			}
			return statedir.Project(dir, "brain.db")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	// Fallback: use cwd
	return statedir.Project(".", "brain.db")
}

// mainWorktreeRoot returns the main worktree's root path when dir is the root of
// a LINKED git worktree, or "" when it isn't one (including the main worktree
// itself, where .git is a directory rather than a file).
//
// A linked worktree's .git is a file holding:
//
//	gitdir: /path/to/main/.git/worktrees/<name>
func mainWorktreeRoot(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, ".git"))
	if err != nil {
		// .git is a directory (main worktree), absent, or unreadable.
		return ""
	}
	line := strings.TrimSpace(string(b))
	rest, ok := strings.CutPrefix(line, "gitdir:")
	if !ok {
		return ""
	}
	gitDir := filepath.Clean(strings.TrimSpace(rest))
	sep := string(filepath.Separator)
	marker := sep + ".git" + sep + "worktrees" + sep
	i := strings.Index(gitDir, marker)
	if i <= 0 {
		// Not a worktree gitdir (e.g. a plain submodule pointer).
		return ""
	}
	return gitDir[:i]
}

func parseScope(s string) effects.BrainScope {
	switch s {
	case "user":
		return effects.ScopeUser
	case "project":
		return effects.ScopeProject
	default:
		return effects.ScopeBoth
	}
}

// --- Subcommands (simple ops) ---

func runCacheList(args []string) {
	fs := flag.NewFlagSet("cache list", flag.ExitOnError)
	ns := fs.String("namespace", "", "Filter by namespace")
	limit := fs.Int("limit", 10, "Maximum results")
	scope := fs.String("scope", "both", "Brain tier: both, user, project")
	parseNormalizedFlags(fs, args)

	store, err := openBrainStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening brain: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	var frames []effects.BrainFrame

	sc := parseScope(*scope)
	if sc == effects.ScopeBoth || sc == effects.ScopeProject {
		if store.Project != nil {
			frames = append(frames, store.Project.ListRecent(*ns, *limit)...)
		}
	}
	if sc == effects.ScopeBoth || sc == effects.ScopeUser {
		if store.User != nil {
			frames = append(frames, store.User.ListRecent(*ns, *limit)...)
		}
	}

	if len(frames) > *limit {
		frames = frames[:*limit]
	}

	if len(frames) == 0 {
		fmt.Println("Brain is empty.")
		return
	}

	for _, f := range frames {
		age := formatAgeMillis(f.UpdatedAt)
		content := truncateClean(f.Content, 70)
		fmt.Printf("  [%s] %s — %s\n", f.Namespace, f.Key, age)
		if content != "" {
			fmt.Printf("     %s\n", content)
		}
	}
	fmt.Printf("\nShowing %d frame(s)\n", len(frames))
}

func runCacheShow(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "Usage: ailang cache show <key>")
		os.Exit(1)
	}
	key := args[0]

	store, err := openBrainStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening brain: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	// Try project first, then user
	for _, tier := range []struct {
		name  string
		cache effects.BrainCache
	}{
		{"project", store.Project},
		{"user", store.User},
	} {
		if tier.cache == nil {
			continue
		}
		val, ok := tier.cache.Get(key)
		if ok {
			fmt.Printf("Key:       %s\n", key)
			fmt.Printf("Tier:      %s\n", tier.name)
			fmt.Printf("Value:     %s\n", string(val))
			return
		}
	}
	fmt.Fprintf(os.Stderr, "Frame not found: %s\n", key)
	os.Exit(1)
}

func runCachePromote(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "Usage: ailang cache promote <key>")
		os.Exit(1)
	}

	store, err := openBrainStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening brain: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	if store.Promote(args[0]) {
		fmt.Printf("Promoted: %s (project → user)\n", args[0])
	} else {
		fmt.Fprintf(os.Stderr, "Frame not found in project brain: %s\n", args[0])
		os.Exit(1)
	}
}

func runCacheStats(args []string) {
	store, err := openBrainStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening brain: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	allStats := store.Stats()
	embStats := store.EmbeddingStats()

	for tier, stats := range allStats {
		fmt.Printf("━━━ %s brain ━━━\n", tier)
		fmt.Printf("  Total frames: %d\n", stats.TotalFrames)
		if stats.TotalFrames > 0 {
			fmt.Printf("  Oldest: %s\n", formatAgeMillis(stats.OldestFrame))
			fmt.Printf("  Newest: %s\n", formatAgeMillis(stats.NewestFrame))
		}
		for ns, count := range stats.Namespaces {
			fmt.Printf("  [%s]: %d\n", ns, count)
		}
		if es, ok := embStats[tier]; ok {
			pct := 0.0
			if es.Total > 0 {
				pct = float64(es.WithEmbedding) / float64(es.Total) * 100
			}
			fmt.Printf("  With embeddings: %d (%.0f%%)\n", es.WithEmbedding, pct)
			for model, count := range es.Models {
				fmt.Printf("    %s: %d\n", model, count)
			}
		}
		fmt.Println()
	}
}

func runCacheGC(args []string) {
	fs := flag.NewFlagSet("cache gc", flag.ExitOnError)
	var olderThan humanDuration
	fs.Var(&olderThan, "older-than", "Remove frames older than duration (e.g., 30d, 90d)")
	ns := fs.String("namespace", "", "Only GC in this namespace")
	parseNormalizedFlags(fs, args)

	store, err := openBrainStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening brain: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	var totalRemoved int64

	for _, tier := range []struct {
		name  string
		cache effects.BrainCache
	}{
		{"project", store.Project},
		{"user", store.User},
	} {
		if tier.cache == nil {
			continue
		}

		// TTL-based GC (always)
		removed, err := tier.cache.GarbageCollect()
		if err != nil {
			fmt.Fprintf(os.Stderr, "GC error (%s): %v\n", tier.name, err)
			continue
		}
		totalRemoved += removed

		// Age-based GC (if --older-than specified)
		if time.Duration(olderThan) > 0 && *ns != "" {
			aged, err := tier.cache.GarbageCollectOlderThan(*ns, time.Duration(olderThan))
			if err != nil {
				fmt.Fprintf(os.Stderr, "GC error (%s, %s): %v\n", tier.name, *ns, err)
				continue
			}
			totalRemoved += aged
		}
	}

	fmt.Printf("Removed %d expired/old frame(s)\n", totalRemoved)
}

// runCacheDeleteNamespace drops every frame in a namespace across the
// requested scope(s). Required by the micro-rag release reindex flow.
func runCacheDeleteNamespace(args []string) {
	fs := flag.NewFlagSet("cache delete-namespace", flag.ExitOnError)
	ns := fs.String("namespace", "", "Namespace to drop (required)")
	scope := fs.String("scope", "both", "Scope: user, project, both")
	confirm := fs.Bool("yes", false, "Skip the confirmation prompt")
	_ = parseNormalizedFlags(fs, args)

	if *ns == "" {
		fmt.Fprintln(os.Stderr, "Error: --namespace is required")
		os.Exit(1)
	}
	if !*confirm {
		fmt.Fprintf(os.Stderr, "Refusing to delete namespace %q without --yes\n", *ns)
		os.Exit(1)
	}

	store, err := openBrainStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening brain: %v\n", err)
		os.Exit(1)
	}
	defer store.Close()

	var total int64
	for _, tier := range []struct {
		name  string
		match bool
		cache effects.BrainCache
	}{
		{"project", *scope == "project" || *scope == "both", store.Project},
		{"user", *scope == "user" || *scope == "both", store.User},
	} {
		if !tier.match || tier.cache == nil {
			continue
		}
		removed, err := tier.cache.DeleteNamespace(*ns)
		if err != nil {
			fmt.Fprintf(os.Stderr, "delete-namespace error (%s): %v\n", tier.name, err)
			continue
		}
		fmt.Printf("  %s: removed %d frame(s)\n", tier.name, removed)
		total += removed
	}
	fmt.Printf("Removed %d frame(s) from namespace %q\n", total, *ns)
}

// --- Helpers ---

func formatAgeMillis(unixMilli int64) string {
	if unixMilli == 0 {
		return "unknown"
	}
	age := time.Since(time.UnixMilli(unixMilli))
	switch {
	case age < time.Minute:
		return "just now"
	case age < time.Hour:
		return fmt.Sprintf("%dm ago", int(age.Minutes()))
	case age < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(age.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(age.Hours()/24))
	}
}

func truncateClean(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > maxLen {
		return s[:maxLen-3] + "..."
	}
	return s
}

func getInt64(m map[string]interface{}, key string) int64 {
	if v, ok := m[key].(float64); ok {
		return int64(v)
	}
	return 0
}

func printCacheHelp() {
	fmt.Println(`Usage: ailang cache <subcommand> [options]

The AILANG brain — persistent semantic cache for coding knowledge.
Two-tier: user (cross-project) + project (repo-specific).

Subcommands:
  search <query>      Search brain by SimHash similarity + keyword match
  list                List recent frames
  show <key>          Show full frame detail
  put <key>           Store a frame manually
  put-resolution      Store a commit resolution frame (supports --embed, --enrich)
  promote <key>       Copy frame from project → user brain
  embed               Backfill embeddings for frames missing them
  stats               Show brain statistics
  gc                  Garbage collect expired frames
  compile-stats       Show the compile cache (compiled modules of all projects)
  compile-clear       Empty it; --project removes the unused .ailang/cache/compile
                      that an older AILANG left in this directory
  export              Export all frames as JSONL (stdout)
  import              Import frames from JSONL (stdin)

Search options:
  --scope user|project|both   Brain tier (default: both)
  --namespace NAME            Filter by namespace
  --limit N                   Maximum results (default: 10)
  --context FILE1,FILE2       Find knowledge about these files

Put options:
  --ns NAME          Namespace (default: learnings)
  --content "text"   Text content (required)
  --scope user|project  Brain tier (default: project)
  --ttl 30d          Time-to-live (optional)
  --embed            Compute embedding vector alongside SimHash

Embed options:
  --namespace NAME   Only backfill in this namespace
  --scope both|user|project  Brain tier (default: both)

Examples:
  ailang cache search "type inference bug"
  ailang cache put fix_unify --content "Always check occurs in unification"
  ailang cache put --embed --content "sync.Pool pattern" sync_pool_tip
  ailang cache embed                     # backfill all missing embeddings
  ailang cache embed --namespace learnings
  ailang cache stats
  ailang cache export > backup.jsonl`)
}
