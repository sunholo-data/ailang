//go:build !ailang_lang

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/observatory"
)

func chainsCommand() {
	// `ailang chains --help` answers here rather than from the dispatch
	// table's generic block, because since the M3 fold `chains` is the entry
	// point for four namespaces and the generic block cannot name them.
	// (`chains` is therefore NOT in helpFallbackCommands.)
	if flag.NArg() >= 2 && wantsHelp(flag.Args()[1:]) {
		printChainsHelp()
		return
	}
	if flag.NArg() < 2 {
		// No subcommand - show interactive mode if terminal, else show help
		if isTerminal() {
			runChainsInteractive()
			return
		}
		printChainsHelp()
		os.Exit(1)
	}

	subcommand := flag.Arg(1)

	// The fold first: `chains trace|observatory|dashboard|eval` reach the four
	// commands M-V1-SIMPLIFY-S5 M3 folded in here. None of these words is a
	// chains subcommand, so the namespaces add routes without shadowing one —
	// which is why they are namespaces and not a flattening of four subcommand
	// sets that collide on list/view/stats/hierarchy/health.
	if ns := lookupFoldedNamespace(subcommand); ns != nil {
		runFoldedNamespace(ns, flag.Args()[2:])
		return
	}

	switch subcommand {
	case "list":
		chainsListCommand()
	case "view":
		chainsViewCommand()
	case "tree":
		chainsTreeCommand()
	case "diagnose":
		chainsDiagnoseCommand()
	case "health":
		chainsHealthCommand()
	case "stats":
		chainsStatsCommand()
	case "post-iteration":
		chainsPostIterationCommand()
	case "active":
		chainsActiveCommand()
	case "live":
		chainsLiveCommand()
	case "diff":
		chainsDiffCommand()
	case "find":
		chainsFindCommand()
	case "chat":
		chainsChatCommand()
	case "journey":
		chainsJourneyCommand()
	case "reconcile":
		chainsReconcileCommand()
	case "import-motoko":
		chainsImportMotokoCommand()
	default:
		fmt.Printf("Unknown subcommand: %s\n", subcommand)
		os.Exit(1)
	}
}

// printChainsHelp is the one help block `chains` has: `--help` prints it and
// exits 0, a bare non-terminal `ailang chains` prints it and exits 1.
func printChainsHelp() {
	fmt.Println("Usage: ailang chains <subcommand> [options]")
	fmt.Println()
	fmt.Println("Subcommands:")
	fmt.Println("  list      List execution chains")
	fmt.Println("  active    List currently active chains")
	fmt.Println("  live      Single-page refreshing view of an in-flight chain (M-EVAL-LOCAL-OBSERVABILITY)")
	fmt.Println("  view      View a chain with all stages")
	fmt.Println("  tree      ASCII tree view of chain hierarchy")
	fmt.Println("  stats     Cost and token aggregation")
	fmt.Println("  diagnose  Quick health report for a specific chain")
	fmt.Println("  diff      Show git diff across all stages in a chain")
	fmt.Println("  find      Find chain by message ID, task ID, or GitHub issue")
	fmt.Println("  chat      View turn-by-turn conversation for a chain stage")
	fmt.Println("  journey   Show execution journey narrative for a chain")
	fmt.Println("  health    System-wide data capture validation")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ailang chains list                  # List all chains")
	fmt.Println("  ailang chains list --remote gcp --limit 20 --offset 20 # Next cloud page")
	fmt.Println("  ailang chains active                # Currently running chains")
	fmt.Println("  ailang chains view <chain-id>       # View chain details")
	fmt.Println("  ailang chains view --spans <id>     # View with span summaries (no attributes)")
	fmt.Println("  ailang chains view --full <id>      # View with full span data (heavy)")
	fmt.Println("  ailang chains tree <chain-id>       # View as tree")
	fmt.Println("  ailang chains stats --hours 168     # Last week's cost summary")
	fmt.Println("  ailang chains stats --by-mission    # Per-mission metered total vs budget + quota buckets")
	fmt.Println("  ailang chains post-iteration        # Post a mission iteration chain (JSON on stdin)")
	fmt.Println("  ailang chains diagnose <chain-id>   # Quick issue check")
	fmt.Println("  ailang chains diff <chain-id>        # Git diff across all stages")
	fmt.Println("  ailang chains diff <chain-id> --stat # Diffstat summary")
	fmt.Println("  ailang chains find --github repo#42  # Find chain by GitHub issue")
	fmt.Println("  ailang chains chat <id> --stage 3    # View stage conversation")
	fmt.Println("  ailang chains chat <id> --compact    # One-line turn summaries")
	fmt.Println("  ailang chains health                # System-wide validation")
	fmt.Println("  ailang chains reconcile             # Close chains that can never progress (dry run by default)")
	fmt.Println("  ailang chains import-motoko <id>     # Import a motoko run log into chains")
	fmt.Println()
	printFoldedNamespaces(os.Stdout)
	fmt.Println()
	fmt.Println("Run 'ailang chains' in a terminal for interactive mode.")
}

func chainsListCommand() {
	options, err := parseChainsListFlags(flag.Args()[2:], os.Stderr)
	if err == flag.ErrHelp {
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Connect to observatory database
	backend, closeBackend, err := openChainsReadBackend(context.Background(), options.Remote)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to connect to observatory: %v\n", err)
		os.Exit(1)
	}
	defer closeBackend()

	ctx := context.Background()

	chains, err := backend.ListChains(ctx, options.Query)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to list chains: %v\n", err)
		os.Exit(1)
	}

	if options.JSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(chains)
		return
	}

	if len(chains) == 0 {
		fmt.Println("No execution chains found.")
		return
	}

	// Print table
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSTATUS\tSOURCE\tSTAGES\tCOST\tCREATED")
	for _, chain := range chains {
		source := chain.SourceType
		if chain.SourceRef != "" {
			source = fmt.Sprintf("%s:%s", chain.SourceType, chain.SourceRef)
		}
		cost := fmt.Sprintf("$%.2f", chain.TotalCost)
		created := chain.CreatedAt.Format("2006-01-02 15:04")

		// Show full or truncated ID based on flag
		chainID := truncateChainID(chain.ID)
		if options.FullIDs {
			chainID = chain.ID
		}

		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\n",
			chainID,
			chain.Status,
			source,
			chain.StagesCompleted,
			cost,
			created,
		)
	}
	w.Flush()
}

func chainsViewCommand() {
	fs := flag.NewFlagSet("chains view", flag.ExitOnError)
	includeSpans := fs.Bool("spans", false, "Include span summaries for each stage (no attributes)")
	fullSpans := fs.Bool("full", false, "Include full span data with attributes (heavy)")
	jsonOutput := fs.Bool("json", false, "Output as JSON")
	remote := fs.String("remote", "", "Read from this observatory storage mode (gcp). Default: the plane's observatory store ($AILANG_STORAGE_OBSERVATORY, else $AILANG_STORAGE)")
	parseNormalizedFlags(fs, flag.Args()[2:])

	if fs.NArg() < 1 {
		fmt.Println("Usage: ailang chains view <chain-id>")
		os.Exit(1)
	}

	chainIDPrefix := fs.Arg(0)

	// Connect to observatory database
	backend, closeBackend, err := openChainsReadBackend(context.Background(), *remote)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to connect to observatory: %v\n", err)
		os.Exit(1)
	}
	defer closeBackend()

	ctx := context.Background()

	// Resolve short ID prefix to full ID
	chainID, err := resolveChainID(backend, ctx, chainIDPrefix)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	opts := observatory.ChainReadOptions{
		IncludeStages: true,
		IncludeSpans:  *includeSpans || *fullSpans,
	}

	chain, err := backend.GetChain(ctx, chainID, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to get chain: %v\n", err)
		os.Exit(1)
	}
	if chain == nil {
		fmt.Fprintf(os.Stderr, "Error: chain not found: %s\n", chainID)
		os.Exit(1)
	}

	// Get stages
	stages, err := backend.GetChainStages(ctx, chainID, opts)
	if err == nil {
		chain.Stages = stages
	}

	if *jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(chain)
		return
	}

	// Print chain details
	fmt.Printf("Chain: %s\n", chain.ID)
	fmt.Printf("Status: %s\n", colorizeStatus(string(chain.Status)))
	fmt.Printf("Source: %s", chain.SourceType)
	if chain.SourceRef != "" {
		fmt.Printf(" (%s)", chain.SourceRef)
	}
	fmt.Println()
	if chain.GitHubRepo != "" {
		fmt.Printf("GitHub: %s#%d\n", chain.GitHubRepo, chain.GitHubIssueNumber)
	}
	fmt.Printf("Created: %s\n", chain.CreatedAt.Format(time.RFC3339))
	fmt.Printf("Total Cost: $%.4f\n", chain.TotalCost)
	fmt.Printf("Total Tokens: %d\n", chain.TotalTokens)
	fmt.Println()

	// Print stages
	if len(chain.Stages) > 0 {
		fmt.Println("Stages:")
		for i, stage := range chain.Stages {
			fmt.Printf("  %d. %s [%s]\n", i+1, stage.AgentID, colorizeStatus(string(stage.Status)))
			if stage.TaskID != "" {
				fmt.Printf("     Task: %s\n", stage.TaskID)
			}
			if stage.SessionID != "" {
				fmt.Printf("     Session: %s\n", truncateChainID(stage.SessionID))
			}
			if stage.ApprovalStatus != "" {
				fmt.Printf("     Approval: %s\n", stage.ApprovalStatus)
			}
			if stage.Cost > 0 || stage.Turns > 0 || stage.ToolCalls > 0 {
				fmt.Printf("     Cost: $%.4f (%d tokens in, %d tokens out, %d turns, %d tool calls)\n",
					stage.Cost, stage.TokensIn, stage.TokensOut, stage.Turns, stage.ToolCalls)
			}
			if stage.ErrorMessage != "" {
				fmt.Printf("     Error: %s\n", red(stage.ErrorMessage))
			}
			if stage.HandoffTo != "" {
				fmt.Printf("     Handoff: -> %s\n", stage.HandoffTo)
			}

			// M-EVAL-CHAINS: Show eval assessment when present
			if stage.EvalAssessment != nil {
				printEvalAssessment(stage.EvalAssessment)
			}

			// Show session details and tool usage when --spans is set
			if *includeSpans && stage.SessionID != "" {
				printStageSessionDetails(backend, ctx, stage)
			}
		}
	}
}

// printStageSessionDetails shows session metadata and tool usage for a stage
func printStageSessionDetails(backend observatory.Backend, ctx context.Context, stage *observatory.ChainStage) {
	session, err := backend.GetSession(ctx, stage.SessionID)
	if err == nil && session != nil {
		if session.Workspace != "" {
			fmt.Printf("     Workspace: %s\n", session.Workspace)
		}
	}

	tools, err := backend.GetSessionTools(ctx, stage.SessionID)
	if err != nil || len(tools) == 0 {
		return
	}

	// Aggregate tool usage counts
	toolCounts := make(map[string]int)
	for _, t := range tools {
		toolCounts[t.ToolName]++
	}

	// Sort by count descending
	type toolCount struct {
		name  string
		count int
	}
	sorted := make([]toolCount, 0, len(toolCounts))
	for name, count := range toolCounts {
		sorted = append(sorted, toolCount{name, count})
	}
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j].count > sorted[i].count {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	// Format tool summary
	parts := make([]string, 0, len(sorted))
	for _, tc := range sorted {
		if len(parts) >= 5 { // Show top 5 tools
			break
		}
		parts = append(parts, fmt.Sprintf("%s: %d", tc.name, tc.count))
	}
	fmt.Printf("     Tools: %d calls (%s)\n", len(tools), strings.Join(parts, ", "))
}

// chainsActiveCommand is a convenience alias for list --status active
func chainsActiveCommand() {
	fs := flag.NewFlagSet("chains active", flag.ExitOnError)
	remote := fs.String("remote", "", "Read from this observatory storage mode (gcp). Default: the plane's observatory store ($AILANG_STORAGE_OBSERVATORY, else $AILANG_STORAGE)")
	parseNormalizedFlags(fs, flag.Args()[2:])
	backend, closeBackend, err := openChainsReadBackend(context.Background(), *remote)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to connect to observatory: %v\n", err)
		os.Exit(1)
	}
	defer closeBackend()

	ctx := context.Background()
	opts := observatory.ChainListOptions{
		Status: observatory.ChainStatusActive,
		Limit:  20,
	}

	chains, err := backend.ListChains(ctx, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to list chains: %v\n", err)
		os.Exit(1)
	}

	if len(chains) == 0 {
		fmt.Println("No active chains.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSOURCE\tSTAGES\tCOST\tCREATED")
	for _, chain := range chains {
		source := chain.SourceType
		if chain.SourceRef != "" {
			source = fmt.Sprintf("%s:%s", chain.SourceType, chain.SourceRef)
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t$%.2f\t%s\n",
			truncateChainID(chain.ID),
			source,
			chain.StagesCompleted,
			chain.TotalCost,
			chain.CreatedAt.Format("2006-01-02 15:04"),
		)
	}
	w.Flush()
}

// Formatting helper functions

func formatChainDuration(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	} else if ms < 60000 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000)
	} else {
		mins := ms / 60000
		secs := (ms % 60000) / 1000
		return fmt.Sprintf("%dm%ds", mins, secs)
	}
}

func truncateChainID(id string) string {
	if len(id) <= 12 {
		return id
	}
	return id[:12] + "..."
}

func colorizeStatus(status string) string {
	switch status {
	case "active", "running":
		return cyan(status)
	case "completed":
		return green(status)
	case "failed":
		return red(status)
	case "pending", "pending_approval", "awaiting_approval":
		return yellow(status)
	default:
		return status
	}
}

func getStatusIcon(status string) string {
	switch status {
	case "completed":
		return green("✓")
	case "running", "active":
		return cyan("●")
	case "pending", "pending_approval", "awaiting_approval":
		return yellow("○")
	case "failed":
		return red("✗")
	default:
		return "○"
	}
}

// parseSinceFlag parses a --since value like "24h", "7d", or "2026-02-01".
func parseSinceFlag(s string) (time.Time, error) {
	// Try duration suffixes: h (hours), d (days)
	if strings.HasSuffix(s, "h") {
		hours, err := strconv.Atoi(strings.TrimSuffix(s, "h"))
		if err == nil && hours > 0 {
			return time.Now().Add(-time.Duration(hours) * time.Hour), nil
		}
	}
	if strings.HasSuffix(s, "d") {
		days, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err == nil && days > 0 {
			return time.Now().Add(-time.Duration(days) * 24 * time.Hour), nil
		}
	}

	// Try date format: 2006-01-02
	t, err := time.Parse("2006-01-02", s)
	if err == nil {
		return t, nil
	}

	// Try Go duration format as fallback
	dur, err := time.ParseDuration(s)
	if err == nil {
		return time.Now().Add(-dur), nil
	}

	return time.Time{}, fmt.Errorf("expected format: 24h, 7d, or 2006-01-02")
}

// printEvalAssessment displays eval assessment data for a chain stage
func printEvalAssessment(a *observatory.EvalAssessment) {
	fmt.Printf("     Benchmark: %s / %s / %s\n", a.BenchmarkID, a.Model, a.Language)
	if a.Condition != "" {
		fmt.Printf("     Condition: %s\n", a.Condition)
	}

	// Assessment results with pass/fail indicators
	compileIcon := green("✓")
	if !a.CompileOk {
		compileIcon = red("✗")
	}
	runtimeIcon := green("✓")
	if !a.RuntimeOk {
		runtimeIcon = red("✗")
	}
	stdoutIcon := green("✓")
	if !a.StdoutOk {
		stdoutIcon = red("✗")
	}
	fmt.Printf("     Assessment: compile=%s  runtime=%s  stdout=%s\n", compileIcon, runtimeIcon, stdoutIcon)

	if a.ErrorCategory != "" {
		fmt.Printf("     Error: %s\n", yellow(a.ErrorCategory))
	}
	if a.VerifyOk || a.VerifyVerified > 0 {
		fmt.Printf("     Verify: verified=%d counterex=%d\n", a.VerifyVerified, a.VerifyCounterex)
	}
}

func chainsJourneyCommand() {
	fs := flag.NewFlagSet("chains journey", flag.ExitOnError)
	jsonOut := fs.Bool("json", false, "Output as JSON")
	remote := fs.String("remote", "", "Read from this observatory storage mode (gcp). Default: the plane's observatory store ($AILANG_STORAGE_OBSERVATORY, else $AILANG_STORAGE)")
	parseNormalizedFlags(fs, flag.Args()[2:])

	chainIDPrefix := fs.Arg(0)
	if chainIDPrefix == "" {
		fmt.Fprintln(os.Stderr, "Usage: ailang chains journey <chain-id>")
		os.Exit(1)
	}
	if err := refuseRemoteReadForLocalOnlySurface("chains journey", *remote); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	dbPath := observatory.DefaultDatabasePath()
	backend, err := observatory.NewSQLiteBackendFromPath(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to connect to observatory: %v\n", err)
		os.Exit(1)
	}
	defer backend.Close()

	ctx := context.Background()
	chainID, err := resolveChainID(backend, ctx, chainIDPrefix)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	journey, err := backend.GetChainJourney(ctx, chainID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(journey)
		return
	}

	// Human-friendly output
	fmt.Printf("Journey: %s\n\n", journey.Summary)
	fmt.Printf("Steps:\n")
	for _, step := range journey.Steps {
		status := step.Status
		switch status {
		case "completed":
			status = "done"
		case "running":
			status = "running"
		case "awaiting_approval":
			status = "awaiting"
		case "failed":
			status = "FAILED"
		}

		line := fmt.Sprintf("  %d. [%s] %s", step.StageNumber, status, step.Action)
		if step.Iteration > 1 {
			line += fmt.Sprintf(" (x%d)", step.Iteration)
		}
		if step.Cost > 0 {
			line += fmt.Sprintf("  $%.2f", step.Cost)
		}
		if step.DurationMs > 0 {
			line += fmt.Sprintf("  %s", formatDurationHuman(time.Duration(step.DurationMs)*time.Millisecond))
		}
		fmt.Println(line)

		if step.ErrorExcerpt != "" {
			fmt.Printf("     Error: %s\n", step.ErrorExcerpt)
		}
		if step.Feedback != "" {
			fmt.Printf("     Feedback: %s\n", step.Feedback)
		}
	}
}

func formatDurationHuman(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	} else if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	} else if d < 24*time.Hour {
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m > 0 {
			return fmt.Sprintf("%dh %dm", h, m)
		}
		return fmt.Sprintf("%dh", h)
	} else {
		days := int(d.Hours()) / 24
		hours := int(d.Hours()) % 24
		return fmt.Sprintf("%dd %dh", days, hours)
	}
}
