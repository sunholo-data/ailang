package main

import (
	"context"
	"fmt"
	"github.com/sunholo-data/ailang/internal/runner"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/gitexec"
)

const compileModeHelp = `  AILANG_COMPILE=on                   Compile hot numeric functions (default where supported)
  AILANG_COMPILE=off                  Keep numeric functions on the bytecode VM
  AILANG_COMPILE=always               Compile all eligible functions up front for testing
  Leave unset to use the VM if compilation is unavailable. Explicit on or always requires compiler support.`

// staleCheckDirs are the source directories the staleness heuristic samples.
// They are CWD-relative on purpose: the check only means anything when the
// binary is run from the checkout it was built from.
var staleCheckDirs = []string{
	"internal/parser",
	"internal/elaborate",
	"internal/eval",
	"cmd/ailang",
}

// gitProbeTimeout bounds each git subprocess. A contended index.lock must
// slow `ailang check` down by at most this, never wedge it.
const gitProbeTimeout = 2 * time.Second

// treeProbe reads the state of a git checkout. It exists as a struct so the
// staleness decision can be tested without a git repository.
type treeProbe struct {
	// head returns the checkout's HEAD sha. ok is false when it cannot be read.
	head func() (sha string, ok bool)
	// dirty reports whether any of dirs holds uncommitted or untracked changes.
	// ok is false when that cannot be determined.
	dirty func(dirs []string) (dirty bool, ok bool)
}

// newGitProbe returns a treeProbe backed by git, rooted at dir.
func newGitProbe(dir string) treeProbe {
	git := gitBinary()
	return treeProbe{
		head:  func() (string, bool) { return gitHead(git, dir) },
		dirty: func(dirs []string) (bool, bool) { return gitDirty(git, dir, dirs) },
	}
}

// checkStaleBinary warns if the binary predates the source it is run against.
//
// The mtime walk below is a cheap PRE-FILTER only. It cannot stand on its own:
// creating a git worktree stamps every tracked file with a current mtime, so
// mtime alone reports a byte-identical binary as stale in every fresh worktree
// (ailang#687). Before warning we therefore try to PROVE the binary matches the
// tree by content, via the commit the binary embeds. Suppression requires that
// proof — anything undeterminable falls through to the warning.
func checkStaleBinary() {
	// Get the binary's executable path
	execPath, err := os.Executable()
	if err != nil {
		return // Can't determine, skip check
	}

	// Get binary modification time
	binaryInfo, err := os.Stat(execPath)
	if err != nil {
		return // Can't stat binary, skip check
	}

	warnIfStale(os.Stderr, binaryInfo.ModTime(), staleCheckDirs, Version, Commit, newGitProbe("."))
}

// warnIfStale writes the staleness warning to w unless the binary is current.
// It holds the whole decision so the suppression can be tested at the call site
// rather than only in the helper it delegates to.
func warnIfStale(w io.Writer, binaryTime time.Time, dirs []string, version, commit string, p treeProbe) {
	if !sourcesNewerThan(binaryTime, dirs) {
		return
	}
	if binaryMatchesTree(version, commit, dirs, p) {
		return // content says the binary is current; the mtimes were misleading
	}
	fmt.Fprintf(w, "%s Binary may be stale (source files modified after build)\n", yellow("⚠"))
	fmt.Fprintf(w, "  Run '%s' to rebuild\n", bold("make quick-install"))
}

// sourcesNewerThan reports whether any .go file under dirs has an mtime after
// binaryTime. Missing directories contribute nothing, so running outside a
// checkout is silently false rather than an error.
func sourcesNewerThan(binaryTime time.Time, dirs []string) bool {
	for _, dir := range dirs {
		newerFound := false
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil // Skip errors
			}
			if !info.IsDir() && strings.HasSuffix(path, ".go") {
				if info.ModTime().After(binaryTime) {
					newerFound = true
					return filepath.SkipDir // Found one, stop walking
				}
			}
			return nil
		})
		if newerFound {
			return true
		}
	}
	return false
}

// binaryMatchesTree reports whether the binary described by (version, commit)
// was demonstrably built from the checkout p points at, with dirs unmodified
// since. It returns true ONLY on proof; every undeterminable case is false, so
// a failure here costs a spurious warning rather than a silenced real one.
func binaryMatchesTree(version, commit string, dirs []string, p treeProbe) bool {
	// A binary built from a dirty tree is not addressed by any sha, so its
	// commit cannot prove anything. -ldflags stamps `git describe --dirty`
	// into Version, which nothing else inspects, so it needs its own check.
	if strings.Contains(version, "-dirty") {
		return false
	}
	// "dev", "unknown" and abbreviations carry no comparable identity. This
	// also subsumes the OTHER dirty marker: the debug.ReadBuildInfo fallback
	// appends "-dirty" to Commit, and no 40-character lowercase-hex string can
	// contain that substring, so a separate check for it would be unreachable.
	if !isFullSHA(commit) {
		return false
	}
	head, ok := p.head()
	if !ok {
		return false
	}
	if head != commit {
		return false
	}
	dirty, ok := p.dirty(dirs)
	if !ok {
		return false
	}
	if dirty {
		return false
	}
	return true
}

// isFullSHA reports whether s is a full 40-character lowercase hex object name.
func isFullSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		default:
			return false
		}
	}
	return true
}

// gitBinary maps resolution failure to "", preserving the stale check's
// undeterminable -> show the warning behavior.
func gitBinary() string {
	p, err := gitexec.Path()
	if err != nil {
		return ""
	}
	return p
}

// gitHead returns the HEAD sha of the checkout at dir, running the git at the
// absolute path git.
//
// The empty-git guard below is a DECLARED-UNPINNABLE fast path: exec refuses an
// empty command name with the same error, so removing the guard changes no
// observable behaviour and no test can kill a mutation of it. It is kept
// because handing an empty command name to exec is not something this code
// should rely on being refused for it.
func gitHead(git, dir string) (string, bool) {
	if git == "" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitProbeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, git, "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// gitDirty reports whether any of dirs holds uncommitted or untracked changes.
// It is scoped to the SAME directories sourcesNewerThan samples, so the
// confirmation can never be narrower than the signal it confirms. Its empty-git
// guard is declared-unpinnable for the same reason as gitHead's.
func gitDirty(git, dir string, dirs []string) (bool, bool) {
	if git == "" {
		return false, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitProbeTimeout)
	defer cancel()
	args := append([]string{"-C", dir, "status", "--porcelain", "--"}, dirs...)
	out, err := exec.CommandContext(ctx, git, args...).Output()
	if err != nil {
		return false, false
	}
	return strings.TrimSpace(string(out)) != "", true
}

// printVersion writes everything at once. Looking up the ops line takes time, so
// with a write per line `ailang --version | head -1` ended in SIGPIPE, which
// stops any script that runs under `set -o pipefail`.
func printVersion() {
	var b strings.Builder
	fmt.Fprintf(&b, "AILANG %s\n", bold(Version))
	if Commit != "" && Commit != "dev" && Commit != "unknown" {
		// Show short hash on main line, full hash on next
		short := Commit
		if len(Commit) > 7 {
			short = Commit[:7]
		}
		fmt.Fprintf(&b, "Commit: %s\n", short)
		if len(Commit) > 7 {
			fmt.Fprintf(&b, "Full:   %s\n", Commit)
		}
	}
	if BuildTime != "unknown" {
		fmt.Fprintf(&b, "Built:  %s\n", BuildTime)
	}
	if opsLine := opsBinaryVersionLine(); opsLine != "" {
		fmt.Fprintln(&b, opsLine)
	}
	fmt.Fprintln(&b, "\nThe AI-First Programming Language")
	fmt.Fprintln(&b, "Copyright (c) 2025-2026")
	fmt.Print(b.String())
}

func printHelp() {
	fmt.Println(bold("AILANG - The AI-First Programming Language"))
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  ailang <command> [arguments]")
	fmt.Println()
	// The command sections are GENERATED from the dispatch table
	// (cmd/ailang/commands.go). They used to be hand-maintained here and had
	// drifted: 15 commands the switch accepted were missing from this list.
	renderCommandList(os.Stdout)
	fmt.Println("WebAssembly (Browser):")
	fmt.Println("  Download ailang-wasm.tar.gz from GitHub releases:")
	fmt.Printf("    %s\n", cyan("gh release download --repo sunholo-data/ailang -p 'ailang-wasm.tar.gz'"))
	fmt.Println("  JavaScript API (window globals):")
	fmt.Println("    ailangEval(input)              Evaluate expression or :command")
	fmt.Println("    ailangReset()                  Reset REPL environment")
	fmt.Println("    ailangVersion()                Returns {version, buildTime, platform}")
	fmt.Println("    ailangLoadModule(name, code)   Load module, returns {success, exports?, error?}")
	fmt.Println("    ailangListModules()            Returns string[] of loaded module names")
	fmt.Println("    ailangCall(mod, func, ...args) Call function, returns {success, result?, error?}")
	fmt.Println("  JS Wrapper (web/ailang-repl.js):")
	fmt.Println("    repl.eval(input)               Evaluate expression")
	fmt.Println("    repl.loadModule(name, code)    Load AILANG module")
	fmt.Println("    repl.listModules()             List loaded modules")
	fmt.Println("    repl.importModule(name)        Import module into scope")
	fmt.Println("    repl.call(mod, func, ...args)  Call function with auto-import")
	fmt.Println()
	fmt.Println("Run Command Flags (must come BEFORE filename):")
	fmt.Printf("  --caps <list>        Enable capabilities (comma-separated: %s; or 'auto' to infer from the entrypoint)\n", runner.CapsList)
	fmt.Println("  --process-allowlist <list>   Process effect: only these binaries may be exec'd (path-pinned at startup); cmd:sub narrows to a subcommand chain (git:status,gh:pr:list)")
	fmt.Println("  --net-timeout <duration>     Net effect: per-request timeout (default 30s; e.g. 5m for a slow local model)")
	fmt.Println("  --net-max-bytes <size>       Net effect: cap on each response body (default 5MB; buffered in memory; over it is BodyTooLarge)")
	fmt.Println("  --stream-idle-timeout <dur>  Stream effect: idle timeout for connections and selectEvents (default 60s; e.g. 10m, 1h)")
	fmt.Println("  --stream-max-duration <dur>  Stream effect: hard max duration for connections and selectEvents (default 5m; e.g. 1h, 6h)")
	fmt.Println("  --max-memory <size|cgroup>   Go soft memory limit (256MB, 1GB, or cgroup = container limit x0.9); best-effort GC tuning, not a hard bound")
	fmt.Println("  --fs-max-bytes <size>        Cap every FS read; oversize is E_FS_FILE_TOO_LARGE (default unbounded; serve-api uses its upload cap)")
	fmt.Println("  --ai <model>         Enable AI effect with model (e.g., gemini-2-5-flash, anthropic/claude-sonnet-4.5 (OpenRouter))")
	fmt.Println("  --ai-stub            Enable AI effect with stub handler (for testing)")
	fmt.Println("  --ai-stub-fixtures <file> With --ai-stub: replay JSON fixtures keyed by sha256 of the request; a miss is an error")
	fmt.Println("  --ai-no-adc          Google: never fall back to ADC; a missing GOOGLE_API_KEY is AuthFailed (or AILANG_AI_NO_ADC=1)")
	fmt.Println("  --ai-key-file <path> Read the --ai provider's API key on the first AI effect, never echoed (or AILANG_AI_KEY_FILE)")
	fmt.Println("  --ai-host <socket>   Forward all AI effect ops over a Unix domain socket to an external host handler (or AILANG_AI_HOST)")
	fmt.Println("  --sharedmem-db <path>   Persist SharedMem in SQLite (or AILANG_SHAREDMEM_DB)")
	fmt.Println("  --sharedindex-db <path> Persist SharedIndex in SQLite (or AILANG_SHAREDINDEX_DB)")
	fmt.Println("  --embed-provider <provider>   Use ollama, openai, gemini, or none for std/ai.embed")
	fmt.Println("  --embed-model <model>          Pin the embedding model")
	fmt.Println("  --embed-cache                  Cache embeddings in the persistent SharedMem database")
	fmt.Println("  --embed-cache-ttl <duration>   Positive Go duration for cached vectors (e.g. 720h)")
	fmt.Println("    Semantic-store flags are available outside --policy runs.")
	fmt.Println("  --routing-fallback <list>     OpenRouter provider order (e.g., \"anthropic,openai,google\")")
	fmt.Println("  --routing-require <list>      Required model capabilities (e.g., structured_outputs)")
	fmt.Println("  --routing-prefer <opt>        Routing preference: cheapest|fastest|most_reliable")
	fmt.Println("  --allow-routing               Required when any --routing-* flag is set (safety gate)")
	fmt.Println("  --entry <name>       Entrypoint function name (default: main)")
	fmt.Println("  --args-json <json>   JSON arguments to pass to entrypoint (use '-' to read from stdin)")
	fmt.Println("  --args-file <path>   Read JSON arguments from a file (alternative to --args-json; bypasses shell quoting on Windows)")
	fmt.Println("  --trace              Enable execution tracing")
	fmt.Println("  --print              Print return value (default: true)")
	fmt.Println("  --no-print           Suppress output (exit code only)")
	fmt.Println("  --release            Release mode: erase Debug ghost effect (zero-cost)")
	fmt.Println("  --log-level <level>  Debug output filter (debug, info, warn, error, none)")
	fmt.Println("  --no-budgets         Bypass effect budget enforcement (allow unlimited operations)")
	fmt.Println("  --budget-report=MODE Print budget usage after execution (flat, json)")
	fmt.Println()
	fmt.Println("Global Flags:")
	fmt.Println("  --version            Print version information")
	fmt.Println("  --help               Show this help message")
	fmt.Println()
	fmt.Println("Environment Variables:")
	fmt.Println()
	fmt.Println("AI Provider Authentication:")
	fmt.Println("  The --ai flag selects the model; authentication is via environment variables.")
	fmt.Println()
	fmt.Println("  Anthropic (claude-*):       ANTHROPIC_API_KEY=sk-ant-...")
	fmt.Println("  OpenAI (gpt-*):             OPENAI_API_KEY=sk-...")
	fmt.Println("  Ollama (ollama:*):          No key needed (local, http://127.0.0.1:11434)")
	fmt.Println("  OpenRouter (vendor/model):  OPENROUTER_API_KEY=sk-or-...  (e.g. anthropic/claude-sonnet-4.5, openrouter/auto)")
	fmt.Println("  Lyceum (EU-hosted):         LYCEUM_API_KEY=lk_...       (models.yml rows with provider: lyceum; LYCEUM_BASE_URL overrides the endpoint)")
	fmt.Println("  z.ai (first-party PAYG):    ZAI_API_KEY=...            (models.yml rows with provider: zai; ZAI_BASE_URL overrides the endpoint. PAYG only — the GLM Coding Plan is restricted to supported tools)")
	fmt.Println()
	fmt.Println("  Google Gemini (gemini-*) supports TWO authentication methods:")
	fmt.Println("    Option 1 - API Key (AI Studio, simplest):")
	fmt.Println("      export GOOGLE_API_KEY=AIza...")
	fmt.Println("      Get one at: https://aistudio.google.com/apikey")
	fmt.Println()
	fmt.Println("    Option 2 - Application Default Credentials (Vertex AI):")
	fmt.Println("      gcloud auth application-default login")
	fmt.Println("      GOOGLE_API_KEY must be UNSET for Vertex AI to be used.")
	fmt.Println("      If GOOGLE_API_KEY is set, AI Studio is always used instead.")
	fmt.Println("      Use: unset GOOGLE_API_KEY  (or: GOOGLE_API_KEY= ailang run ...)")
	fmt.Println()
	fmt.Println("Debug Flags (for troubleshooting):")
	fmt.Println("  DEBUG_STRICT=1               Fail loudly on unhandled cases (recommended for CI)")
	fmt.Println("  DEBUG_MONO_VERBOSE=1         Trace monomorphization (type issues)")
	fmt.Println("  DEBUG_PARSER=1               Token position tracing (parser bugs)")
	fmt.Println("  DEBUG_APPROVAL_WATCHER=1     Verbose GitHub label detection")
	fmt.Println("  DEBUG_CONCURRENCY=1          serve-api per-request eval tracing with goroutine IDs")
	fmt.Println()
	fmt.Println("Configuration:")
	fmt.Println(compileModeHelp)
	fmt.Println("  AILANG_FS_SANDBOX=<dir>             Restrict FS operations to directory (sandbox)")
	fmt.Println("  AILANG_FS_SANDBOX_DEBUG=1           Log sandbox path rejections to stderr (exists/isDir/isFile)")
	fmt.Println("  AILANG_FS_MAX_BYTES=<size>          Cap every FS read (--fs-max-bytes overrides); 0/unset = unbounded")
	fmt.Println("  AILANG_NET_MAX_BYTES=<size>         Cap each Net response body, run and serve-api (--net-max-bytes overrides); unset = 5MB")
	fmt.Println("  AILANG_MEMLIMIT=<size|cgroup>       Go soft memory limit for run/serve-api (--max-memory overrides); see `ailang doctor memory`")
	fmt.Println("  AILANG_RELAX_MODULES=1              Allow module path mismatch (prototyping)")
	fmt.Println("  AILANG_NO_TRACE=1                   Disable all tracing and trace export")
	fmt.Println("  AILANG_PARENT_TASK_ID=<id>          Set parent task for trace hierarchy")
	fmt.Println("  AILANG_SERVE_API_ALLOW_DROPS=1      Allow serve-api to start when @route-bearing modules were dropped")
	fmt.Println("                                      (under-basePath filter). NOT recommended; use only during migration.")
	fmt.Println("  AILANG_EVAL_MAX_RSS=<size>          Eval memory cap per generated-code run, process-group RSS")
	fmt.Println("                                      (default 8G; e.g. 16G, 512M; \"off\" disables). Breach kills the")
	fmt.Println("                                      process tree and banks the run as error_category=resource_limit.")
	fmt.Println("  OTEL_EXPORTER_OTLP_ENDPOINT=<url>   Enable OTLP telemetry export")
	fmt.Println("  GOOGLE_CLOUD_PROJECT=<id>           Enable GCP Cloud Trace")
	fmt.Println("  BROWSERBASE_API_KEY=<key>           Browserbase auth for --browser-provider browserbase")
	fmt.Println("  BROWSERBASE_PROJECT_ID=<id>         Optional Browserbase project selection")
	fmt.Println("  AILANG_BROWSERBASE_LIVE=1           Enable the billable Browserbase contract test (off by default)")
	fmt.Println("  AILANG_BROWSER_PROFILE_DIR=<dir>    Authenticated browser profile root")
	fmt.Println("                                      (default ~/.ailang/browser-profiles). Holds sealed profile")
	fmt.Println("                                      material, the local key, and the profile audit trail.")
	fmt.Println()
	fmt.Println("Registry:")
	fmt.Println("  AILANG_REGISTRY=<url>               Registry URL for downloads (default: GCS bucket)")
	fmt.Println("  AILANG_REGISTRY_VALIDATOR=<url>     Registry validator service URL (publish/info/unpublish)")
	fmt.Println("  AILANG_REGISTRY_API_KEY=<key>       Legacy API key for publish/rebuild-index; publish prefers --key-file")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println()
	fmt.Println("Basic Usage:")
	fmt.Printf("  %s                        # Start REPL\n", cyan("ailang repl"))
	fmt.Printf("  %s              # Run program with IO capability\n", cyan("ailang run --caps IO hello.ail"))
	fmt.Printf("  %s  # Run with custom entrypoint\n", cyan("ailang run --caps IO --entry test main.ail"))
	fmt.Printf("  %s                  # Type-check without running\n", cyan("ailang check src/"))
	fmt.Println()
	fmt.Println("Evaluation & Benchmarking:")
	fmt.Printf("  %s            # Run AI benchmark\n", cyan("ailang eval --benchmark fizzbuzz --mock"))
	fmt.Printf("  %s  # Run full suite with multiple models\n", cyan("ailang eval-suite --models gpt5,claude-sonnet-4-6"))
	fmt.Printf("  %s                  # Resume interrupted baseline\n", cyan("ailang eval-suite --full --skip-existing"))
	fmt.Printf("  %s  # Validate retained-stage inputs without model calls\n", cyan("ailang eval-suite --agent --maintenance-manifest /absolute/path/maintenance.execution.json --dry-run"))
	fmt.Printf("  %s  # Freeze a cohort for the $/verified-success KPI\n", cyan("ailang eval-suite --agent --verify --baseline v1.0"))
	fmt.Printf("  %s  # Run a browser-enabled agent eval locally\n", cyan("ailang eval-suite --agent --models gpt5-4 --browser-provider local-playwright --benchmarks browser_session_fixture"))
	fmt.Printf("  %s  # Publish an authenticated browser profile (the model never sees the password)\n", cyan("ailang browser-profile bootstrap crm-readonly-eu --state-file ./state.json --origins https://crm.example.com --egress-ack"))
	fmt.Printf("  %s  # Run an authenticated eval from that profile\n", cyan("ailang eval-suite --agent --browser-provider local-playwright --browser-profile crm-readonly-eu@latest"))
	fmt.Println()
	fmt.Println("Agent Coordination:")
	fmt.Printf("  %s                 # Start autonomous agent daemon\n", cyan("ailang coordinator start"))
	fmt.Println("  ailang coordinator credits status --remote gcp --gateway HTTPS_URL")
	fmt.Println("  ailang credit-gateway serve --help   # Authenticated API-credit authority")
	fmt.Println("  AILANG_CLAUDE_CREDIT_ACCOUNT: explicit guarded Claude job lane")
	fmt.Println("  AILANG_CLAUDE_CREDIT_GATEWAY_URL: authenticated Claude credit gateway origin")
	fmt.Printf("  %s                # Interactive approval UI\n", cyan("ailang coordinator pending"))
	fmt.Printf("  %s      # Send task to coordinator\n", cyan("ailang messages send coordinator \"Fix bug\" --type bug"))
	fmt.Printf("  %s       # View execution chain with chat history\n", cyan("ailang chains tree <chain-id> --json"))
	fmt.Println()
	fmt.Println("Packages & Registry:")
	fmt.Printf("  %s                  # Search for auth packages\n", cyan("ailang search \"auth\""))
	fmt.Printf("  %s       # Install from registry\n", cyan("ailang install sunholo/auth@0.1.0"))
	fmt.Printf("  %s          # View package AI usage guide\n", cyan("ailang pkg-docs sunholo/auth"))
	fmt.Printf("  %s                      # Preview without loading credentials\n", cyan("ailang publish --dry-run"))
	fmt.Printf("  %s   # Protected macOS/Linux key\n", cyan("ailang publish --key-file /private/path/publisher.key"))
	fmt.Println()
	fmt.Println("Debugging & Telemetry:")
	fmt.Printf("  %s                     # Check telemetry config\n", cyan("ailang trace status"))
	fmt.Printf("  %s         # List recent compiler traces\n", cyan("ailang trace list --filter compile --hours 2"))
	fmt.Printf("  %s         # Detect compilation hangs\n", cyan("ailang check --timeout 30s file.ail"))
	fmt.Printf("  %s                 # Debug parser issues\n", cyan("DEBUG_PARSER=1 ailang run test.ail"))
	fmt.Printf("  %s                  # CI mode with strict checking\n", cyan("DEBUG_STRICT=1 make test"))
	fmt.Println()
	fmt.Println("Web & Services:")
	fmt.Printf("  %s                         # Start Observatory dashboard\n", cyan("ailang server"))
	fmt.Printf("  %s          # Serve modules as REST API\n", cyan("ailang serve-api ./api/"))
	fmt.Println("    --static PATH enables security headers; --static-header 'Name: value' overrides; --no-static-security-headers opts out")
	fmt.Println()
	fmt.Println("WebAssembly (Browser):")
	fmt.Printf("  %s  # Download WASM\n", cyan("gh release download --repo sunholo-data/ailang -p 'ailang-wasm.tar.gz'"))
	fmt.Printf("  %s        # JS: Load module\n", cyan("repl.loadModule('math', 'let add = \\\\x. \\\\y. x + y')"))
	fmt.Printf("  %s             # JS: Call function\n", cyan("repl.call('math', 'add', 1, 2)"))
	fmt.Println()
	fmt.Println(yellow("Note: For 'run' command, flags must come BEFORE the filename"))
	fmt.Println(yellow("      Example: ailang run --caps IO file.ail  (NOT: ailang run file.ail --caps IO)"))
}
