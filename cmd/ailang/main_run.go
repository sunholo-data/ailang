package main

import (
	"flag"
	"fmt"
	"github.com/sunholo-data/ailang/internal/runner"
	"os"
	"strings"

	"runtime/debug"
	rpprof "runtime/pprof"
)

// runExplicitQuiet records whether the caller explicitly passed --quiet on
// `ailang run` (as distinct from --quiet's default true). Read by main_run_exec.go
// so --caps auto discloses grants to stderr unless --quiet was explicit.
var runExplicitQuiet bool

func runCommand() {
	if err := bootstrapRunLifetime(); err != nil {
		fmt.Fprintf(os.Stderr, "runtime lifetime: %v\n", err)
		exitRunLifetime(1)
	}
	defer completeRunLifetime()
	// Parse run subcommand flags
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	var semanticFlags semanticStoreFlags
	semanticFlags.register(fs)
	traceFlag := fs.Bool("trace", false, "Enable execution tracing")
	seedFlag := fs.Int("seed", 0, "Seed std/rand so a run is repeatable (beats AILANG_SEED for Rand[mode=seeded]; uuid4 and Rand[mode=crypto] stay random)")
	virtualTime := fs.Bool("virtual-time", false, "Run std/clock on virtual time: now() starts at 0 and only sleep() advances it, without waiting")
	jsonFlag := fs.Bool("json", false, "Output errors in structured JSON format")
	compactFlag := fs.Bool("compact", false, "Use compact JSON output")
	// Quiet is the default: stdout carries only the program's output, so a
	// program whose output is checked byte-for-byte (a quine, a golden file)
	// is not mixed with "→ Type checking..." lines. --verbose brings the
	// progress lines back, on stderr. --quiet is kept so existing scripts that
	// pass it keep working; it is now the default.
	quietFlag := fs.Bool("quiet", true, "Suppress progress messages (the default; see --verbose)")
	verboseFlag := fs.Bool("verbose", false, "Print progress messages (type check, effect check, running) to stderr")
	binopShimFlag := fs.Bool("experimental-binop-shim", false, "Enable experimental operator shim")
	failOnShimFlag := fs.Bool("fail-on-shim", false, "Fail if operator shim would be used (CI mode)")
	requireLoweringFlag := fs.Bool("require-lowering", false, "Require operator lowering pass")
	trackInstantiationsFlag := fs.Bool("track-instantiations", false, "Track and dump polymorphic type instantiations")
	noMonoFlag := fs.Bool("no-mono", false, "Disable monomorphization (emergency escape hatch)")
	debugCompileFlag := fs.Bool("debug-compile", false, "Show compilation statistics (specialization counts, etc.)")
	strictSyntaxFlagRun := fs.Bool("strict-syntax", false, "Disable syntactic sugar (require canonical syntax)")
	entryFlag := fs.String("entry", "main", "Entrypoint function name to execute")
	argsJSONFlag := fs.String("args-json", "null", "JSON arguments to pass to entrypoint (use '-' to read from stdin)")
	argsFileFlag := fs.String("args-file", "", "Path to a file containing JSON arguments (alternative to -args-json; bypasses shell quoting on Windows/PowerShell)")
	printFlag := fs.Bool("print", true, "Print return value (even for unit type)")
	noPrintFlag := fs.Bool("no-print", false, "Suppress output (exit code only)")
	batchFlag := fs.Bool("batch", false, "Batch mode: compile once, run 0-arg entrypoint per input (each input arrives via getArgs())")
	capsFlag := fs.String("caps", "", "Enable capabilities (comma-separated: "+runner.CapsList+"; or 'auto' to infer from the entrypoint). An explicit list may be narrower than the entry declares: a note names what is ungranted, and each ungranted effect fails at first use")
	policyFlag := fs.String("policy", "", "Gate the run by an operator program policy (agent-policy.toml): caps, net allowlist, FS sandbox, entry and limits come from the file; every widening flag is refused by name; denial prints the decision JSON and exits 2 without running; the run is supervised (timeout_ms, output cap)")
	policyWorkerFlag := fs.Int("policy-worker", 0, "internal: the control-pipe fd handed to the worker by a supervising `run --policy`; never pass by hand")
	maxRecursionDepthFlag := fs.Int("max-recursion-depth", 10000, "Maximum recursion depth (default: 10000)")
	// --chdir runs as if started in DIR: the entry path and module names
	// resolve from it. For a caller that cannot set a child's working
	// directory (an AILANG program's std/process.exec has no cwd). Under
	// --policy, DIR must lie inside fs_sandbox (checked in resolveRunPolicyFor).
	chdirFlag := fs.String("chdir", "", "Run as if started in this directory (entry path and module names resolve from it); under --policy it must be inside fs_sandbox")

	// Stdlib resolution flags
	stdlibPathFlag := fs.String("stdlib-path", "", "Stdlib directory for this run; beats AILANG_STDLIB_PATH and ./std, and a path without io.ail is an error")
	traceLoaderFlag := fs.Bool("trace-loader", false, "Print the chosen stdlib root, every candidate tried, and where each std module was read from")
	strictVersionFlag := fs.Bool("strict", false, "Fail on stdlib version mismatch")

	// Env capability flags
	allowEnvFlag := fs.String("allow-env", "", "Allowed environment variables (comma-separated: API_KEY,DEBUG)")
	allowEnvFileFlag := fs.String("allow-env-file", "", "File containing allowed environment variables (one per line)")
	envFlag := fs.String("env", "", "Override environment variables (comma-separated: KEY=value,FOO=bar)")
	envSnapshotFlag := fs.String("env-snapshot", "", "Load environment snapshot from JSON file")
	writeEnvSnapshotFlag := fs.String("write-env-snapshot", "", "Write environment snapshot to JSON file and exit")

	// Effect handler flags
	aiStubFlag := fs.Bool("ai-stub", false, "Enable AI effect with stub handler (returns default responses)")
	aiStubFixturesFlag := fs.String("ai-stub-fixtures", "", "With --ai-stub: replay responses from this JSON fixture file keyed by sha256 of the request; a miss is an error")
	aiNoADCFlag := fs.Bool("ai-no-adc", false, "Disable Google Application Default Credentials: a missing GOOGLE_API_KEY is a hard AuthFailed error (also AILANG_AI_NO_ADC=1)")
	aiKeyFileFlag := fs.String("ai-key-file", "", "Read the --ai provider's API key from this file on the first AI effect; never echoed (also AILANG_AI_KEY_FILE)")
	aiHostFlag := fs.String("ai-host", "", "Forward all AI effect ops over a Unix domain socket (unix://<path> or <path>) to an external host handler; no keys or provider calls inside the interpreter (also AILANG_AI_HOST)")
	aiMaxTokensFlag := fs.Int("ai-max-tokens", 0, "Cap per-call AI output tokens across providers (overrides models.yml max_output_tokens and provider floors; also AILANG_AI_MAX_TOKENS)")
	aiModelFlag := fs.String("ai", "", "Enable AI effect with model (e.g., claude-haiku-4-5, gpt5-mini, gemini-2-5-flash, anthropic/claude-sonnet-4.5 (OpenRouter))")
	aiReasoningEffortFlag := fs.String("ai-reasoning-effort", "", "Default reasoning effort for AI calls (off|low|medium|high|xhigh|max)")
	aiAllowUnverifiedEffortFlag := fs.String("ai-allow-unverified-effort", "", "Allow explicit reasoning effort on unverified models: 1/true/*, 0/false, or comma-separated <provider>:*, <provider>:<model>, or <model> (also AILANG_AI_ALLOW_UNVERIFIED_EFFORT)")
	aiTimeoutFlag := fs.String("ai-timeout", "", "HTTP timeout for AI provider calls (positive Go duration like 30s, 2m, or integer seconds; overrides AILANG_AI_TIMEOUT; default 120s)")
	var aiRoutesFlag stringSliceFlag
	fs.Var(&aiRoutesFlag, "ai-route", "Secondary AI provider route <provider>=<model> (repeatable; e.g. --ai-route gemini=gemini-2.5-flash-image)")
	debugFlag := fs.Bool("debug", false, "Enable Debug effect with context (collects logs/assertions)")

	// AI routing flags (M-AI-OPENROUTER follow-up). Shared with `ailang exec`
	// via routing_flags.go. The routing policy is consumed by the OpenRouter
	// provider only; other providers reject a non-zero policy with
	// ai.ErrRoutingNotSupported. Safety gate: any --routing-* flag without
	// --allow-routing fails loudly because routing introduces dynamic
	// provider selection.
	routingFlags := registerRoutingFlags(fs)

	// Module relaxation flag
	relaxModulesFlag := fs.Bool("relax-modules", false, "Relax MOD010 validation (allow module path mismatches with warning)")
	packageDirFlag := fs.String("package-dir", "", "Package root whose ailang.toml/ailang.lock govern this run (default: found upward from the file); also lets MOD010 accept the package's canonical module paths. What an installed [bin] shim passes, so with it --caps must cover the entry's whole declared effect row (E_CAPS_MISSING otherwise), as for a shim.")

	// Type debugging flags (M-DX11)
	debugTypesFlag := fs.Bool("debug-types", false, "Show type inference debug output (substitutions, constraints, CoreTI)")
	debugTypesNodeFlag := fs.Uint64("node", 0, "Filter --debug-types output to specific node ID")

	// Net capability flags
	// The destination flags (allowlists, timeout, body cap) are shared with
	// serve-api through registerNetDestFlags so the two cannot drift.
	netDest := registerNetDestFlags(fs)
	netAllowDomainsFlag, netAllowPrivateCIDRsFlag, netAllowPrivateHostsFlag, netTimeoutFlag, netMaxBytesFlag := netDest.netAllowDomains, netDest.netAllowPrivateCIDRs, netDest.netAllowPrivateHosts, netDest.netTimeout, netDest.netMaxBytes
	streamAllowDomainsFlag := netDest.streamAllowDomains
	netAllowHTTPFlag := fs.Bool("net-allow-http", false, "Allow http:// URLs for Net effect (default: https only)")
	netAllowLocalhostFlag := fs.Bool("net-allow-localhost", false, "Allow localhost Net requests")
	netAllowMetadataFlag := fs.Bool("net-allow-metadata", false, "Allow cloud metadata server (169.254.169.254) for GCP/AWS/Azure")

	// Stream capability flags (M-STREAM-BIDI, M-STD-STREAM-PROCESS-LIFECYCLE)
	streamAllowHTTPFlag := fs.Bool("stream-allow-http", false, "Allow insecure ws:// connections (default: wss:// only)")
	streamAllowLocalhostFlag := fs.Bool("stream-allow-localhost", false, "Allow localhost WebSocket connections")
	streamMaxMessageFlag := fs.String("stream-max-message", "", "Cap on one Stream (WebSocket) message, both directions (e.g. 256KB, 4MB; default 1MB)")
	streamIdleTimeoutFlag := fs.String("stream-idle-timeout", "", "Idle timeout for Stream connections and selectEvents (positive Go duration, e.g. 10m, 1h; default 60s)")
	streamMaxDurationFlag := fs.String("stream-max-duration", "", "Hard max duration for Stream connections and selectEvents (positive Go duration, e.g. 1h, 6h; default 5m)")

	// Process capability flags (M-PROCESS)
	processTimeoutFlag := fs.String("process-timeout", "30s", "Process execution timeout (e.g., 10s, 1m)")
	var processAllowEnv []string
	fs.Func("process-allow-env", "Inherit only these comma-separated host variables in children (default all, --process-allow-env= for none)", func(raw string) error {
		processAllowEnv = []string{}
		if raw == "" {
			return nil
		}
		for _, name := range strings.Split(raw, ",") {
			name = strings.TrimSpace(name)
			if name == "" || strings.Contains(name, "=") {
				return fmt.Errorf("expected comma-separated variable names")
			}
			processAllowEnv = append(processAllowEnv, name)
		}
		return nil
	})
	processAllowlistFlag := fs.String("process-allowlist", "", "Allowed commands (comma-separated, path-pinned at startup). cmd:sub narrows a command to a subcommand chain: git:status,gh:pr:list; git:* = any subcommand")
	processMaxOutputFlag := fs.Int64("process-max-output", 10*1024*1024, "Maximum stdout+stderr bytes captured (default: 10MB)")

	// Budget bypass flag (M-CAPABILITY-BUDGETS)
	noBudgetsFlag := fs.Bool("no-budgets", false, "Bypass effect budget enforcement (allow unlimited effect operations)")

	// Budget report flag (M-DX25)
	budgetReportFlag := fs.String("budget-report", "", "Print budget report after execution (flat, json)")

	// Contract verification flag (M-VERIFY-CONTRACTS)
	verifyContractsFlag := fs.Bool("verify-contracts", false, "Enable runtime contract validation (requires/ensures). Off by default: run does not check contracts without it.")

	// Release mode flag (M-DEBUG-ERASURE)
	releaseFlag := fs.Bool("release", false, "Release mode: erase Debug ghost effect (zero-cost)")

	// Log level filtering for Debug ghost effect
	logLevelFlag := fs.String("log-level", "", "Minimum log level for Debug output (debug, info, warn, error, none)")

	// Semantic trace export flag (M-TRACE-EXPORT)
	emitTraceFlag := fs.String("emit-trace", "", "Export semantic execution trace (jsonl, otel, jsonl,otel, auto)")

	// Tracing tier flag (M-OBS-TRACE-TRIAGE). Wins over AILANG_TRACE env
	// and AILANG_NO_TRACE=1 legacy alias. Values: off|standard|deep.
	traceTierFlag := fs.String("trace-tier", "", "Tracing tier (off|standard|deep). Overrides AILANG_TRACE env var.")

	// Memory limit flag (M-EVAL-BOUNDED-PIPELINE)
	maxMemoryFlag := fs.String("max-memory", "", "Go soft memory limit: a size (256MB, 1GB) or 'cgroup' (the container limit x 0.9). Unset = AILANG_MEMLIMIT, else none.")
	fsMaxBytesFlag := fs.String("fs-max-bytes", "", "Cap on every FS read (e.g. 10MB); unset = AILANG_FS_MAX_BYTES, else unbounded. Oversize reads fail with E_FS_FILE_TOO_LARGE.")

	// CPU/memory profiling
	cpuprofileFlag := fs.String("cpuprofile", "", "Write CPU profile to file (Go pprof format)")
	memprofileFlag := fs.String("memprofile", "", "Write memory allocation profile to file (Go pprof format)")

	// M-BYTECODE-VM Phase 2D: bytecode VM execution path
	bytecodeFlag := fs.Bool("bytecode", false, "Name the bytecode VM, the default engine, and warn about every function that runs on the evaluator instead")
	evaluatorFlag := fs.Bool("evaluator", false, "Deprecated: run on the evaluator instead of the bytecode VM. Cannot be combined with --bytecode or --strict-bytecode")
	strictBytecodeFlag := fs.Bool("strict-bytecode", false, "Fail instead of falling back to the evaluator; implies --bytecode")

	// OpenRouter app-attribution flags
	orRefererFlag := fs.String("openrouter-referer", "", "Override HTTP-Referer for OpenRouter app attribution")
	orTitleFlag := fs.String("openrouter-title", "", "Override X-OpenRouter-Title for OpenRouter app attribution")
	orCategoriesFlag := fs.String("openrouter-categories", "", "Override X-OpenRouter-Categories for OpenRouter app attribution (e.g., cli-agent,programming-app)")

	// Parse from os.Args[2:] (everything after "run")
	if err := fs.Parse(os.Args[2:]); err != nil {
		if err == flag.ErrHelp {
			exitRunLifetime(0)
		}
		exitRunLifetime(2)
	}
	if *evaluatorFlag && (*bytecodeFlag || *strictBytecodeFlag) {
		fmt.Fprintf(os.Stderr, "%s: --evaluator and --bytecode/--strict-bytecode name different engines; pass one\n", red("Error"))
		exitRunLifetime(2)
	}
	explicitQuiet, seedSet := false, false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "quiet":
			explicitQuiet = true
		case "seed":
			seedSet = true // --seed 0 is a seed too
		}
	})
	if *verboseFlag {
		*quietFlag = false
		explicitQuiet = false
	}
	runExplicitQuiet = explicitQuiet && *quietFlag
	if *evaluatorFlag && !runExplicitQuiet {
		runner.WarnEvaluator(os.Stderr)
	}
	if *chdirFlag != "" {
		if err := os.Chdir(*chdirFlag); err != nil {
			fmt.Fprintf(os.Stderr, "Error: --chdir %s: %v\n", *chdirFlag, err)
			exitRunLifetime(1)
		}
	}

	// M-AI-EFFECT-MODES M2: snapshot the routing flag values now and defer
	// routing-policy construction until AFTER typecheck so the safety-gate
	// decision can consult the entry function's declared AI mode. A program
	// declared !{AI[mode=routeable]} attests routing intent at the type
	// level, which is stronger evidence than the runtime --allow-routing
	// flag, so the gate is bypassed in that case. Bare !{AI} (desugars to
	// mode=fixed) and programs without AI in the entry effect row still
	// require --allow-routing.
	//
	// At policy build time we pass providerHint="" because `run` determines
	// the provider from --ai <model> at handler-setup time (via
	// ai.GuessProvider). The handler dispatch surfaces "non-openrouter
	// provider with routing" mismatches via ai.ErrRoutingNotSupported on the
	// first AI call, which is the right level for that error.
	routingValues := routingFlags.Snapshot()

	// Resolve --args-json / --args-file / stdin into a single effective JSON
	// string. PowerShell quote-mangling makes inline JSON unusable on Windows;
	// -args-file and -args-json - give operators a quote-free input path.
	resolvedArgsJSON, err := resolveArgsJSON(*argsJSONFlag, *argsFileFlag, os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		exitRunLifetime(2)
	}
	*argsJSONFlag = resolvedArgsJSON

	// Start CPU profiling if requested
	if *cpuprofileFlag != "" {
		f, err := os.Create(*cpuprofileFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating CPU profile: %v\n", err)
			exitRunLifetime(1)
		}
		rpprof.StartCPUProfile(f)
		defer func() {
			rpprof.StopCPUProfile()
			f.Close()
			fmt.Fprintf(os.Stderr, "CPU profile written to %s\n", *cpuprofileFlag)
		}()
	}

	// M-PERF6B: Write memory allocation profile at exit
	if *memprofileFlag != "" {
		defer func() {
			f, err := os.Create(*memprofileFlag)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error creating memory profile: %v\n", err)
				return
			}
			defer f.Close()
			debug.FreeOSMemory() // get up-to-date GC stats
			if err := rpprof.WriteHeapProfile(f); err != nil {
				fmt.Fprintf(os.Stderr, "Error writing memory profile: %v\n", err)
				return
			}
			fmt.Fprintf(os.Stderr, "Memory profile written to %s\n", *memprofileFlag)
		}()
	}

	if err := (aiSetup{ReasoningEffort: *aiReasoningEffortFlag}).validateReasoningEffort(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		exitRunLifetime(1)
	}
	if _, err := (aiSetup{AllowUnverifiedEffort: *aiAllowUnverifiedEffortFlag}).resolveAllowUnverifiedEffort(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		exitRunLifetime(1)
	}
	if _, err := (aiSetup{Timeout: *aiTimeoutFlag}).resolveTimeout(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		exitRunLifetime(1)
	}

	// Set log level filter for Debug ghost effect output
	if *logLevelFlag != "" {
		debugLogLevel = parseLogLevel(*logLevelFlag)
	}

	// Apply memory limit early (process-wide setting)
	if _, err := applyResolvedMemoryLimit(*maxMemoryFlag, *quietFlag || *jsonFlag); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		fmt.Println("Examples: 256MB, 512MB, 1GB, 2GB, cgroup")
		exitRunLifetime(1)
	}

	// Check for filename argument
	if fs.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "%s: missing file argument\n", red("Error"))
		fmt.Println("Usage: ailang run [--caps IO] [--entry main] [--args-json '<json>'] <file.ail>")
		fmt.Println("Note: Flags must come BEFORE the filename")
		exitRunLifetime(1)
	}

	filename := fs.Arg(0)
	if tok := misplacedRunFlag(fs, fs.Args()[1:]); tok != "" {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), misplacedRunFlagError(tok))
		exitRunLifetime(1)
	}

	// M-AGENT-AILANG-ONLY-EXECUTION M2: with --policy the authority is the
	// file. Resolved here into the existing flag values rather than threaded
	// as another runFile parameter.
	if *policyFlag != "" {
		// Every flag the caller set explicitly, by name: the refusal list is
		// checked against what was PASSED, not against values.
		widening := runPolicyWidening{set: map[string]bool{}}
		fs.Visit(func(f *flag.Flag) { widening.set[f.Name] = true })
		if *policyWorkerFlag == 0 {
			// PARENT: supervise a worker and exit with its verdict. Nothing
			// executes in this process (M-EXECUTOR-POLICY-HARDENING M3).
			exitRunLifetime(supervisePolicyRun(*policyFlag, filename, widening, os.Args[2:]))
		}
		control := os.NewFile(uintptr(*policyWorkerFlag), "policy-control")
		resolved := applyRunPolicy(*policyFlag, filename, widening, control)
		*capsFlag = resolved.caps
		*aiModelFlag = resolved.aiModel
		*aiStubFlag = resolved.aiStub
		*entryFlag = resolved.entry
		if resolved.netDomains != "" {
			*netAllowDomainsFlag = resolved.netDomains
			*streamAllowDomainsFlag = resolved.netDomains
		}
		*netAllowHTTPFlag = resolved.netAllowHTTP
		*streamAllowHTTPFlag = resolved.netAllowHTTP
		*netAllowLocalhostFlag = resolved.netAllowLocalhost
		*streamAllowLocalhostFlag = resolved.netAllowLocalhost
		if resolved.processAllow != "" {
			*processAllowlistFlag = resolved.processAllow
		}
	}

	// M-BYTECODE-VM Phase 2D M3: bytecode VM execution is now spliced into
	// the regular runFile path so the VM and evaluator share the same module
	// runtime, effect context, and bridge. The flags are threaded through
	// runFile → executeModuleEntrypoint, where the dispatch happens after
	// rt.LoadAndEvaluate populates the module instance the bridge needs.

	// Extract program arguments (everything after the filename)
	// e.g., "ailang run program.ail arg1 arg2" -> programArgs = ["arg1", "arg2"]
	// e.g., "ailang run program.ail -- arg1 arg2" -> programArgs = ["arg1", "arg2"] (-- stripped)
	programArgs := []string{}
	if fs.NArg() > 1 {
		programArgs = fs.Args()[1:] // Skip filename, take remaining args
		// Strip leading "--" separator if present (user convention for separating flags from program args)
		if len(programArgs) > 0 && programArgs[0] == "--" {
			programArgs = programArgs[1:]
		}
	}

	semanticOpts, err := semanticFlags.resolve(fs, *policyFlag != "", *capsFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		exitRunLifetime(1)
		return
	}
	semanticOpts.Process.AllowEnv = processAllowEnv
	semanticOpts.Evaluator, semanticOpts.SeedSet = *evaluatorFlag, seedSet
	runFile(filename, programArgs, *traceFlag, *seedFlag, *virtualTime, *jsonFlag, *compactFlag, *quietFlag, *binopShimFlag, *failOnShimFlag, *requireLoweringFlag, *trackInstantiationsFlag, *noMonoFlag, *debugCompileFlag, *strictSyntaxFlagRun, *entryFlag, *argsJSONFlag, *printFlag, *noPrintFlag, *batchFlag, *capsFlag, *maxRecursionDepthFlag, *stdlibPathFlag, *traceLoaderFlag, *strictVersionFlag, *allowEnvFlag, *allowEnvFileFlag, *envFlag, *envSnapshotFlag, *writeEnvSnapshotFlag, aiSetup{Stub: *aiStubFlag, StubFixtures: *aiStubFixturesFlag, Model: *aiModelFlag, NoADC: *aiNoADCFlag, KeyFile: *aiKeyFileFlag, Host: *aiHostFlag, MaxTokens: *aiMaxTokensFlag, ReasoningEffort: *aiReasoningEffortFlag, AllowUnverifiedEffort: *aiAllowUnverifiedEffortFlag, Timeout: *aiTimeoutFlag, Routes: []string(aiRoutesFlag)}, routingValues, *debugFlag, *relaxModulesFlag, *debugTypesFlag, *debugTypesNodeFlag, *noBudgetsFlag, *budgetReportFlag, *verifyContractsFlag, *emitTraceFlag, *traceTierFlag, *netAllowHTTPFlag, *netAllowDomainsFlag, *netAllowLocalhostFlag, *netAllowMetadataFlag, *netAllowPrivateCIDRsFlag, *netAllowPrivateHostsFlag, *netTimeoutFlag, *streamAllowHTTPFlag, *streamAllowDomainsFlag, *streamAllowLocalhostFlag, *streamMaxMessageFlag, *streamIdleTimeoutFlag, *streamMaxDurationFlag, *processTimeoutFlag, *processAllowlistFlag, *processMaxOutputFlag, *releaseFlag, *bytecodeFlag, *strictBytecodeFlag, *orRefererFlag, *orTitleFlag, *orCategoriesFlag, *fsMaxBytesFlag, *packageDirFlag, *netMaxBytesFlag, semanticOpts)
}
