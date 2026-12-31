package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/display"
	"github.com/sunholo-data/ailang/internal/pipeline"
	"github.com/sunholo-data/ailang/internal/runner"
	ailangTesting "github.com/sunholo-data/ailang/internal/testing"
	"github.com/sunholo-data/ailang/internal/verification"
)

// languageCommands are the commands a user or agent runs to work WITH AILANG.
// Membership is a contract, not a convenience: a language command opens no
// observatory DB and runs no git probe at startup (M-V1-SIMPLIFY-S1 M6). The
// list here is the pre-S5 isLanguageCommand() switch, unchanged —
// commands_probe_test.go proves it by counting probes.
func languageCommands() []Command {
	cmds := []Command{
		{
			Name:     "version",
			Language: true,
			Summary:  "Show version, commit hash and build time",
			Run: func([]string) error {
				printVersion()
				return nil
			},
		},
		{
			// NEW in S5 M2, and named in the Phase 3 item-2 visible list.
			// `ailang help X` is `ailang X --help`, routed through the same
			// fallback table, so the two cannot answer differently.
			//
			// Language, like `version`, because printing help must not stat
			// the observatory DB or shell out to git (S1 M6).
			Name:     "help",
			Language: true,
			Summary:  "Show help for ailang, a group or a command",
			Run:      helpCommand,
		},
		{
			Name:     "run",
			Language: true,
			Summary:  "Run an AILANG program (--bytecode for the VM)",
			Run:      noArgs(runCommand),
		},
		{
			Name:     "repl",
			Language: true,
			Summary:  "Start the interactive REPL",
			Run: func([]string) error {
				runREPL(globals.learn, globals.trace, globals.strictSyntax)
				return nil
			},
		},
		{
			Name:     "test",
			Language: true,
			Summary:  "Run tests (--package for package mode)",
			Run:      runTestCommand,
		},
		{
			Name:     "watch",
			Group:    groupDev,
			Language: true,
			Summary:  "Watch a file for changes and re-run it",
			Run:      runWatchCommand,
		},
		{
			Name: "check",
			// `ai-check` is an ALIAS of `check` since S5 M2: the unified
			// check+verify JSON report is `ailang check --verify`. The old
			// spelling is kept because the eval harness, every agent
			// convergence loop and the DP7 done-gate call it (D1), and it
			// still reaches the legacy flag set — same bytes, same exit
			// code, same ai_check_exit_test.go contract.
			Aliases:  []string{"ai-check"},
			Language: true,
			Summary:  "Type-check files or directories (--verify adds contract verification)",
			Run: func(args []string) error {
				if invokedAs == "ai-check" {
					aiCheckCommand()
					return nil
				}
				return runCheckCommand(args)
			},
		},
		{
			Name:     "fmt",
			Language: true,
			Summary:  "Format AILANG source (stdout / --write / --check)",
			Run: func(args []string) error {
				runFmtCommand(args)
				return nil
			},
		},
		{
			Name:     "iface",
			Language: true,
			Summary:  "Print or diff the normalized JSON interface of a module",
			Run:      runIfaceCommand,
		},
		{
			Name:     "inspect",
			Group:    groupDev,
			Language: true,
			Summary:  "Semantic module X-ray (types, signatures, effects, contracts, calls; --state: implicit state machines)",
			Run:      runInspectCommand,
		},
		{
			Name: "internal-dump-iface",
			// `dump-iface` is the group-list spelling Phase 3 item 2 names;
			// `internal-dump-iface` is what internal/pkg/iface_subprocess.go
			// execs, so it stays the canonical one.
			Aliases:  []string{"dump-iface"},
			Group:    groupDev,
			Language: true,
			// Hidden everywhere, including `ailang dev --help`: it is an
			// internal subprocess entry point, and it was deliberately absent
			// from the pre-S5 hand-written help. M1 generated help exposed it
			// by accident.
			Hidden:  true,
			Summary: "Dump a package's canonical interface JSON (internal)",
			Run:     runDumpIfaceCommand,
		},
		{
			Name:     "verify",
			Language: true,
			Summary:  "Verify contracts and proof obligations",
			Run:      noArgs(verifyCommand),
		},
		{
			// Removed with the Go emitter; hidden, and kept only so the old
			// spelling fails with a message naming what to use instead.
			Name:     "compile",
			Group:    groupDev,
			Language: true,
			Hidden:   true,
			Removed:  true,
			Summary:  "Removed: the Go emitter; use `ailang run` (--bytecode for the VM)",
			Run:      compileRemoved,
		},
		{
			Name:     "disasm",
			Group:    groupDev,
			Language: true,
			Summary:  "Disassemble compiled AILANG",
			Run:      noArgs(disasmCommand),
		},
		{
			Name:     "debug",
			Group:    groupDev,
			Language: true,
			Summary:  "Debug AST and type information",
			Run:      noArgs(runDebug),
		},
		{
			Name:     "prompt",
			Language: true,
			Summary:  "Display the AILANG teaching prompt (for AI code generation)",
			Run:      noArgs(runPrompt),
		},
		{
			Name:     "devtools-prompt",
			Group:    groupDev,
			Language: true,
			Summary:  "Display the AILANG dev tools reference (for AI agents)",
			Run:      noArgs(runDevtoolsPrompt),
		},
		{
			Name:     "docs",
			Language: true,
			Summary:  "Show stdlib module documentation (--list to enumerate)",
			Run:      noArgs(docsCommand),
		},
		{
			Name:     "builtins",
			Group:    groupDev,
			Language: true,
			Summary:  "Inspect the builtin registry",
			Run:      noArgs(runBuiltins),
		},
		{
			Name:     "examples",
			Language: true,
			Summary:  "Search and explore working code examples",
			Run: func(args []string) error {
				examplesCommand(args)
				return nil
			},
		},
		{
			Name:     "lsp",
			Language: true,
			Summary:  "Language Server Protocol server (for AI agents and IDEs)",
			Run:      lspCommand,
		},
		{
			Name:     "init",
			Language: true,
			Summary:  "Scaffold a new AILANG package or web app",
			Run:      initCommand,
		},
	}
	cmds = append(cmds,
		Command{
			Name:     "select-best",
			Group:    groupDev,
			Language: true,
			Summary:  "Pick the best candidate from generated variants",
			Run:      noArgs(runSelectBest),
		},
		Command{
			Name:     "ast-edit",
			Group:    groupDev,
			Language: true,
			Summary:  "Structural edit of an AILANG declaration",
			Run:      noArgs(runAstEdit),
		},
		Command{
			Name:     "replay",
			Group:    groupDev,
			Language: true,
			Summary:  "Replay and verify against a recorded trace",
			Run:      noArgs(replayCommand),
		},
		Command{
			Name:     "export-training",
			Group:    groupDev,
			Language: true,
			Summary:  "Export traces as AI training data",
			Run:      noArgs(exportTraining),
		},
	)
	return cmds
}

// runTestCommand is the `ailang test` entry point, moved verbatim out of
// main.go's switch. args is the tail after "test".
func runTestCommand(args []string) error {
	testFlags := flag.NewFlagSet("test", flag.ExitOnError)
	// Output format (M-V1-SIMPLIFY-S5 M5): --json is the canonical spelling of
	// the family; --format human|json is the legacy one and keeps working.
	// See output_flags.go for why no deprecation line is printed here — the
	// frozen teaching prompts still teach `--format json`.
	jsonFlag := registerJSONFlag(testFlags, "Machine-readable JSON output (canonical spelling of --format json)")
	formatFlag := testFlags.String("format", "human", "Output format: human or json (legacy spelling of --json)")
	noColorFlag := testFlags.Bool("no-color", false, "Disable colored output")
	packageDirFlag := testFlags.String("package-dir", "", "Run tests in package at this directory (reads ailang.toml; canonical form of --package [dir])")
	packageFlag := testFlags.Bool("package", false, "Alias for --package-dir using optional positional [dir] (default: .)")
	allowSkipsFlag := testFlags.Bool("allow-skips", false, "Exit 0 even when all tests are skipped (default: skipped-only suites exit 1)")
	seedFlag := testFlags.Int64("seed", 0, "Master seed for property generation (signed int64)")
	randomSeedFlag := testFlags.Bool("random-seed", false, "Read one master seed from crypto/rand and report it")
	maxRecursionDepthFlag := testFlags.Int("max-recursion-depth", 10000, "Maximum recursion depth for tests (same as ailang run)")
	timeoutFlag := testFlags.Duration("timeout", 0, "Fail a test or property that runs longer than this (e.g. 30s) and stop the run there; 0 = no limit")
	bytecodeFlag := testFlags.Bool("bytecode", false, "Name the bytecode VM, the default engine, and report which engine ran the tests")
	evaluatorFlag := testFlags.Bool("evaluator", false, "Deprecated: run the tests on the evaluator instead of the bytecode VM. Cannot be combined with --bytecode or --strict-bytecode")
	strictBytecodeFlag := testFlags.Bool("strict-bytecode", false, "Like --bytecode, but fail a test that the VM cannot run instead of running it on the evaluator")
	helpTestFlag := testFlags.Bool("help", false, "Show help for test command")

	// Flags may appear before, between or after the paths (ExitOnError handles
	// parse errors). Every path given is tested — see parseTestArgs.
	paths, _ := parseTestArgs(testFlags, args)

	if *helpTestFlag {
		printTestHelp()
		return nil
	}

	// Both flags are registered above so the CLI accepts them. D1 mandates
	// detecting PRESENCE via Visit — presence, not value — so the returned
	// randomSeedFlag value is intentionally unused (--seed 0 must not be
	// confused with unset); blank it rather than dereference it.
	_ = randomSeedFlag

	// Detect flag PRESENCE via Visit (D1) — presence, not value, because
	// --seed 0 is a legitimate explicit master seed and must not be confused
	// with "unset". Visit iterates only flags that were set on the command line.
	seedSet, randomSet, packageDirSet := false, false, false
	testFlags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "seed":
			seedSet = true
		case "random-seed":
			randomSet = true
		case "package-dir":
			packageDirSet = true
		}
	})
	if seedSet && randomSet { // D2 — mutual exclusion on stderr, exit 2
		fmt.Fprintln(os.Stderr, "Error: --seed and --random-seed cannot be used together")
		os.Exit(2)
	}
	if *evaluatorFlag && (*bytecodeFlag || *strictBytecodeFlag) {
		fmt.Fprintln(os.Stderr, "Error: --evaluator cannot be combined with --bytecode or --strict-bytecode")
		os.Exit(2)
	}
	if *timeoutFlag < 0 {
		fmt.Fprintf(os.Stderr, "Error: --timeout must not be negative, got %v\n", *timeoutFlag)
		os.Exit(2)
	}
	if *evaluatorFlag {
		runner.WarnEvaluator(os.Stderr)
	}
	// Capture os.Getwd() ONCE, before any path walking.
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot determine working directory: %v\n", err)
		os.Exit(1)
	}
	cfg := ailangTesting.TestConfig{WorkspaceRoot: cwd, SeedMode: ailangTesting.SeedModeDerived, MasterSeed: 0, MaxRecursionDepth: *maxRecursionDepthFlag, Timeout: *timeoutFlag,
		Evaluator: *evaluatorFlag, StrictBytecode: *strictBytecodeFlag, ReportEngine: *bytecodeFlag || *strictBytecodeFlag}
	switch {
	case seedSet:
		cfg.SeedMode, cfg.MasterSeed = ailangTesting.SeedModeMaster, *seedFlag
	case randomSet:
		m, err := ailangTesting.NewRandomMasterSeed()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1) // BEFORE any property runs
		}
		cfg.SeedMode, cfg.MasterSeed = ailangTesting.SeedModeMaster, m
	}

	pkgDir, isPackageMode, err := resolvePackageDirFlag("test", *packageDirFlag, *packageFlag, packageDirSet, paths)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(2)
	}
	if !isPackageMode && len(paths) == 0 {
		paths = []string{"."}
	}

	// Record the CLI argument tail that reproduces this run, shell-safe, so
	// the emitted replay command is runnable (defect §3(A)); see
	// replayTargetArg for the quoting rules.
	if packageDirSet {
		cfg.ReplayTarget = "--package-dir " + replayTargetArg(pkgDir)
	} else if isPackageMode {
		cfg.ReplayTarget = "--package " + replayTargetArg(pkgDir)
	} else {
		quoted := make([]string, len(paths))
		for i, p := range paths {
			quoted[i] = replayTargetArg(p)
		}
		cfg.ReplayTarget = strings.Join(quoted, " ")
	}

	format := resolveTestFormat(*jsonFlag, *formatFlag)
	if isPackageMode {
		runPackageTests(pkgDir, format, testColor(*noColorFlag), *allowSkipsFlag, cfg)
	} else {
		runTestsV2(paths, format, testColor(*noColorFlag), *allowSkipsFlag, cfg)
	}
	return nil
}

// testColor is whether `ailang test`'s reporter (which writes to stdout) may
// colour: --no-color forces it off, and so does the shared TTY + NO_COLOR
// decision — a piped `ailang test` used to carry raw escapes.
func testColor(noColorFlag bool) bool {
	return !noColorFlag && display.ColorEnabledFor(os.Stdout)
}

// resolveTestFormat collapses `ailang test`'s two output-format spellings onto
// one value. --json is the canonical family spelling and wins when passed; the
// legacy --format is otherwise honoured verbatim, so `--format json` and a bare
// `ailang test` both emit exactly the bytes they emitted before S5 M5.
func resolveTestFormat(jsonFlag bool, formatFlag string) string {
	if jsonFlag {
		return "json"
	}
	return formatFlag
}

// replayTargetArg renders a CLI argument tail that reproduces a test run,
// shell-safe. A space, single quote, or double quote triggers single-quote
// wrapping with embedded single quotes escaped as '\”; otherwise the argument
// is emitted bare. It lives in ONE helper (used only by the test subcommand)
// so the package mode and ordinary mode targets cannot diverge.
func replayTargetArg(path string) string {
	if strings.ContainsAny(path, " '\"") {
		return "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
	}
	return path
}

// runWatchCommand is `ailang watch`, moved verbatim out of main.go's switch.
func runWatchCommand(args []string) error {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "%s: missing file argument\n", red("Error"))
		fmt.Println("Usage: ailang watch <file.ail>")
		os.Exit(1)
	}
	watchFile(args[0], globals.trace, globals.binopShim, globals.failOnShim, globals.requireLowering,
		globals.trackInstantiations, globals.noMono, globals.debugCompile, globals.maxRecursionDepth)
	return nil
}

// runCheckCommand is `ailang check`, moved verbatim out of main.go's switch.
func runCheckCommand(args []string) error {
	checkFS := flag.NewFlagSet("check", flag.ExitOnError)
	strictSyntaxCheck := checkFS.Bool("strict-syntax", false, "Disable syntactic sugar (require canonical syntax)")
	relaxModulesCheck := checkFS.Bool("relax-modules", false, "Relax MOD010 validation (allow module path mismatches with warning)")
	timeoutCheck := checkFS.String("timeout", "", "Compilation timeout (e.g., 30s, 2m). Dumps stack on timeout.")
	debugCompileCheck := checkFS.Bool("debug-compile", false, "Show compilation phase timing breakdown")
	jsonCheck := checkFS.Bool("json", false, "Output errors in JSON format (for AI/machine consumption)")
	// --format is kept on `check` (S5 M5): `agent` is a third rendering, not a
	// boolean, and `check --verify --format agent` is the spelling M2 made
	// `ai-check` an alias of — pinned by ai_check_exit_test.go and the DP7
	// done-gate. --json stays the canonical alias of --format json. See
	// output_flags.go.
	formatCheck := checkFS.String("format", "human", "Output format: human, json, or agent (compact one-line diagnostics for AI agent context)")
	quietCheck := checkFS.Bool("quiet", false, "Suppress progress lines, only output errors")
	packageDirCheck := checkFS.String("package-dir", "", "Check entire package at this directory (reads ailang.toml; canonical form of --package [dir])")
	packageCheck := checkFS.Bool("package", false, "Alias for --package-dir using optional positional [dir] (default: .)")
	strictBytecodeCheck := checkFS.Bool("strict-bytecode", false,
		"Also compile to bytecode; fail with BC001 for each function the strict VM would refuse (evaluator-only)")

	// --verify is the `ai-check` absorption (S5 M2, Phase 3 item 2). The two
	// verification flags are spelled --verify-timeout and
	// --verify-recursive-depth rather than reusing --timeout, because `check`
	// ALREADY has a --timeout and it means something else entirely: a
	// compilation deadline, as a string, that dumps a stack. Two meanings on
	// one flag name is the flag-family defect M5 exists to fix, not one to add.
	// No backquotes in this usage string: the flag package reads backquoted
	// text as the argument NAME, so "the `ailang ai-check` report" rendered as
	// "-verify ailang ai-check" in `ailang check --help`. Measured in the M2
	// snapshot diff.
	verifyCheck := checkFS.Bool("verify", false,
		"Also verify contracts with Z3 and emit the unified check+verify JSON (same report as 'ailang ai-check')")
	verifyTimeoutCheck := checkFS.Duration("verify-timeout", aiCheckDefaultTimeout,
		"With --verify: per-function Z3 timeout (hard backstop adds 2s grace)")
	verifyDepthCheck := checkFS.Int("verify-recursive-depth", aiCheckDefaultRecursiveDepth,
		"With --verify: bounded recursion unrolling depth (1-10, 0 to disable)")
	// The two lanes of the shared exit contract (verification.ExitCode) that a
	// caller may move. Spelled as on `ailang verify` and `ailang ai-check`, so
	// one gate reads the same on every command; refused without --verify.
	verifyStrictCheck := checkFS.Bool("strict", false, "With --verify: "+strictFlagHelp)
	allowInconclusiveCheck := checkFS.Bool("allow-inconclusive", false, "With --verify: "+allowInconclusiveFlagHelp)
	fixCheck := checkFS.Bool("fix", false, "Apply compiler-verified mechanical quick-fixes in place before checking")

	// Flags may follow the paths (`check f.ail --verify`, `check a.ail b.ail --json`).
	parseInterspersed(checkFS, args)
	packageDirSet := false
	checkFS.Visit(func(f *flag.Flag) {
		if f.Name == "package-dir" {
			packageDirSet = true
		}
	})
	pkgDir, isPackageMode, err := resolvePackageDirFlag("check", *packageDirCheck, *packageCheck, packageDirSet, checkFS.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(2)
	}
	if (*verifyStrictCheck || *allowInconclusiveCheck) && !*verifyCheck {
		fmt.Fprintf(os.Stderr, "%s: --strict and --allow-inconclusive apply to contract verification; add --verify\n", red("Error"))
		os.Exit(2) // a usage error, like every contradictory flag combination
	}
	refuseContradictoryPolicy(verification.ExitPolicy{Strict: *verifyStrictCheck, AllowInconclusive: *allowInconclusiveCheck})

	// Resolve output format (M-AILANG-SEMANTIC-CONTEXT R1). --json is the
	// back-compat alias for --format=json. Both json and agent are "machine"
	// formats that reuse the structured-error path; agent is the compact,
	// token-lean one-line rendering for AI agent loops.
	checkAgentFormat = (*formatCheck == "agent")
	checkStrictBytecode = *strictBytecodeCheck
	checkFixMode = *fixCheck
	// The strict-bytecode gate is single-file only for now: --verify prints
	// a different report and --package / directory checks have their own
	// loops. Refuse the combination rather than silently ignore the flag.
	if checkStrictBytecode && (*verifyCheck || isPackageMode) {
		fmt.Fprintf(os.Stderr, "%s: --strict-bytecode cannot be combined with --verify or --package-dir (check one file at a time)\n", red("Error"))
		os.Exit(1)
	}
	machineFormat := *jsonCheck || *formatCheck == "json" || *formatCheck == "agent"

	// --verify: the unified check+verify report, which `ailang ai-check` also
	// prints. It has exactly one rendering — JSON — so --format selects
	// nothing here; `--format agent` is accepted because that is the spelling
	// Phase 3 item 2 names, and it yields the same bytes. runAICheckReport
	// never returns.
	if *verifyCheck {
		if isPackageMode {
			fmt.Fprintf(os.Stderr, "%s: --verify cannot be combined with --package-dir or --package (use 'ailang verify --package-dir <dir>' instead)\n", red("Error"))
			os.Exit(2)
		}
		file := verificationFileArg(checkFS, "check --verify")
		if file == "" {
			fmt.Fprintf(os.Stderr, "%s: missing file argument\n", red("Error"))
			fmt.Println("Usage: ailang check --verify [options] <file.ail>")
			os.Exit(1)
		}
		runAICheckReport(file, *verifyTimeoutCheck, *verifyDepthCheck, *relaxModulesCheck,
			verification.ExitPolicy{Strict: *verifyStrictCheck, AllowInconclusive: *allowInconclusiveCheck}, false)
		return nil
	}

	// --package-dir / --package mode: check a package directory using ailang.toml
	if isPackageMode {
		if checkFixMode {
			fmt.Fprintf(os.Stderr, "%s: --fix is not supported with --package-dir (run 'ailang check --fix <dir>' instead)\n", red("Error"))
			os.Exit(2)
		}
		checkPackageWithContext(pkgDir, *strictSyntaxCheck, *relaxModulesCheck, *timeoutCheck, *debugCompileCheck, machineFormat, *quietCheck)
		return nil
	}

	if checkFS.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "%s: missing file or directory argument\n", red("Error"))
		fmt.Println("Usage: ailang check [options] <file.ail|directory> [file.ail|directory ...]")
		fmt.Println()
		fmt.Println("Options:")
		fmt.Println("  --strict-syntax    Disable syntactic sugar (require canonical syntax)")
		fmt.Println("  --relax-modules    Relax MOD010 validation (allow module path mismatches)")
		fmt.Println("  --timeout <dur>    Compilation timeout (e.g., 30s, 2m). Dumps stack on timeout.")
		fmt.Println("  --debug-compile    Show compilation phase timing breakdown")
		fmt.Println("  --json             Output errors in JSON format")
		fmt.Println("  --format <fmt>     Output format: human (default), json, or agent (compact one-line diagnostics)")
		fmt.Println("  --quiet            Suppress progress lines, only output errors")
		fmt.Println("  --package-dir <dir> Check entire package at directory (reads ailang.toml)")
		fmt.Println("  --package [dir]     Alias for --package-dir using optional positional [dir] (default: .)")
		fmt.Println("  --strict-bytecode  Also compile to bytecode; BC001 for each evaluator-only function")
		fmt.Println("  --fix              Apply compiler-verified mechanical quick-fixes in place before checking")
		fmt.Println()
		fmt.Println("Every path given is checked; directories are walked recursively for .ail files.")
		os.Exit(1)
	}
	if checkStrictBytecode && checkFS.NArg() > 1 {
		fmt.Fprintf(os.Stderr, "%s: check --strict-bytecode checks one file at a time; %q would not be checked (only %q would be). Run it once per file.\n",
			red("Error"), checkFS.Arg(1), checkFS.Arg(0))
		os.Exit(2)
	}
	if checkFS.NArg() == 1 {
		checkFile(checkFS.Arg(0), *strictSyntaxCheck, *relaxModulesCheck, *timeoutCheck, *debugCompileCheck, machineFormat, *quietCheck)
	} else {
		checkPaths(checkFS.Args(), *strictSyntaxCheck, *relaxModulesCheck, *timeoutCheck, *debugCompileCheck, machineFormat, *quietCheck)
	}
	return nil
}

// runIfaceCommand is `ailang iface`, moved verbatim out of main.go's switch.
func runIfaceCommand(args []string) error {
	ifaceFS := flag.NewFlagSet("iface", flag.ExitOnError)
	ifaceCompact := ifaceFS.Bool("compact", false, "Compact one-line-per-export signatures (dense typed-interface view for agent context)")
	ifaceDiff := ifaceFS.Bool("diff", false, "Diff two module interfaces and emit one structured JSON verdict (always exits 0, including on uncompilable input)")
	relaxModulesIface := ifaceFS.Bool("relax-modules", false, "Relax MOD010 validation (allow module path mismatches with warning)")
	_ = parseNormalizedFlags(ifaceFS, args)
	relax := *relaxModulesIface || config.RelaxModules()
	if *ifaceDiff {
		if *ifaceCompact {
			fmt.Fprintf(os.Stderr, "%s: --diff and --compact cannot be used together\n", red("Error"))
			fmt.Fprintln(os.Stderr, "Usage: ailang iface --diff [--relax-modules] <before.ail> <after.ail>")
			os.Exit(1)
		}
		if ifaceFS.NArg() != 2 {
			fmt.Fprintf(os.Stderr, "%s: --diff requires exactly two module arguments\n", red("Error"))
			fmt.Fprintln(os.Stderr, "Usage: ailang iface --diff [--relax-modules] <before.ail> <after.ail>")
			os.Exit(1)
		}
		outputInterfaceDiff(ifaceFS.Arg(0), ifaceFS.Arg(1), relax)
		return nil
	}
	if ifaceFS.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "%s: missing module argument\n", red("Error"))
		fmt.Println("Usage: ailang iface [--compact] [--relax-modules] <module>")
		fmt.Println("       ailang iface --diff [--relax-modules] <before.ail> <after.ail>")
		os.Exit(1)
	}
	// The flag and AILANG_RELAX_MODULES are OR-ed, as in check (#575): the
	// MOD010 error iface prints advertises both.
	outputInterface(ifaceFS.Arg(0), *ifaceCompact, relax)
	return nil
}

// runDumpIfaceCommand is `ailang internal-dump-iface`, moved verbatim out of
// main.go's switch.
//
// Single-module form:
//
//	ailang internal-dump-iface <package-dir> <module-path>
//
// Batch form (builds all listed modules in one process, sharing runtime init
// and compile caches, and emits a JSON map of modulePath -> InterfaceJSON):
//
//	ailang internal-dump-iface --batch [--per-module <duration>] <package-dir> <module-path>...
func runDumpIfaceCommand(args []string) error {
	if len(args) > 0 && args[0] == "--batch" {
		return runDumpIfaceBatch(args[1:])
	}
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: ailang internal-dump-iface <package-dir> <module-path>")
		os.Exit(1)
	}
	jsonBytes, err := pipeline.BuildCanonicalJSON(context.Background(), args[0], args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Println(string(jsonBytes))
	return nil
}

func runDumpIfaceBatch(args []string) error {
	fs := flag.NewFlagSet("internal-dump-iface --batch", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	perModuleStr := fs.String("per-module", "", "Optional per-module compile timeout (e.g. 10s)")
	if err := parseNormalizedFlags(fs, args); err != nil {
		os.Exit(1)
	}
	pos := fs.Args()
	if len(pos) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: ailang internal-dump-iface --batch [--per-module <dur>] <package-dir> <module-path>...")
		os.Exit(1)
	}
	var perModule time.Duration
	if *perModuleStr != "" {
		d, err := time.ParseDuration(*perModuleStr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: invalid --per-module duration %q: %v\n", red("Error"), *perModuleStr, err)
			os.Exit(1)
		}
		perModule = d
	}

	packageDir := pos[0]
	modules := pos[1:]
	results := make(map[string]json.RawMessage, len(modules))
	for _, modulePath := range modules {
		if _, dup := results[modulePath]; dup {
			continue
		}
		modCtx := context.Background()
		cancel := func() {}
		if perModule > 0 {
			modCtx, cancel = context.WithTimeout(modCtx, perModule)
		}
		jsonBytes, err := pipeline.BuildCanonicalJSON(modCtx, packageDir, modulePath)
		timedOut := perModule > 0 && errors.Is(modCtx.Err(), context.DeadlineExceeded)
		cancel()
		if timedOut {
			fmt.Fprintf(os.Stderr, "%s: building interface for module %q timed out after %s\n", red("Error"), modulePath, perModule)
			os.Exit(1)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: build interface for module %q: %v\n", red("Error"), modulePath, err)
			os.Exit(1)
		}
		results[modulePath] = json.RawMessage(jsonBytes)
	}
	out, err := json.Marshal(results)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: encode batch interfaces: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Println(string(out))
	return nil
}
