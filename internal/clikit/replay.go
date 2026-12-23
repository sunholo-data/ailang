package clikit

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	ailtrace "github.com/sunholo-data/ailang/internal/trace"
	"github.com/sunholo-data/ailang/pkg/ai"
)

const (
	// EnvReplayTrace passes the baseline trace JSONL path from `ailang replay`
	// to the child `ailang run` execution so setupAIHandler / prepareRunAIHandler
	// wrap the AI handler in *ai.TraceReplayHandler.
	EnvReplayTrace = "AILANG_REPLAY_TRACE"
	// EnvReplayReroute opts the child `ailang run` execution back into live
	// provider routing (`ailang replay --reroute`).
	EnvReplayReroute = "AILANG_REPLAY_REROUTE"
	// EnvReplayWarningsFile points to a temp JSONL file where structured
	// ai.TraceReplayWarning diagnostics emitted in the child run are persisted
	// back to the parent `ailang replay` command.
	EnvReplayWarningsFile = "AILANG_REPLAY_WARNINGS_FILE"
)

// ErrReplayMissingTraceArg is returned when `ailang replay` is invoked without
// a <trace.jsonl> positional argument.
var ErrReplayMissingTraceArg = errors.New("missing <trace.jsonl> argument")

// ReplaySpec holds the parsed baseline trace and routing mode validated before
// program execution begins.
type ReplaySpec struct {
	Baseline     []ailtrace.TraceEvent
	Reroute      bool
	WarningsFile string
}

// LoadReplaySpec reads and validates a baseline replay trace JSONL file when
// tracePath (or AILANG_REPLAY_TRACE) is non-empty. Missing or malformed trace
// files fail loudly without silent fallback.
func LoadReplaySpec(tracePath string, rerouteFlag bool) (*ReplaySpec, error) {
	resolvedPath := strings.TrimSpace(tracePath)
	if resolvedPath == "" {
		resolvedPath = strings.TrimSpace(os.Getenv(EnvReplayTrace))
	}
	if resolvedPath == "" {
		return nil, nil
	}
	f, err := os.Open(resolvedPath)
	if err != nil {
		return nil, fmt.Errorf("replay trace %q: %w", resolvedPath, err)
	}
	defer f.Close()
	events, err := ailtrace.ReadJSONL(f)
	if err != nil {
		return nil, fmt.Errorf("replay trace %q: %w", resolvedPath, err)
	}
	reroute := rerouteFlag
	if !reroute {
		v := strings.TrimSpace(strings.ToLower(os.Getenv(EnvReplayReroute)))
		reroute = v == "1" || v == "true" || v == "yes"
	}
	return &ReplaySpec{
		Baseline:     events,
		Reroute:      reroute,
		WarningsFile: strings.TrimSpace(os.Getenv(EnvReplayWarningsFile)),
	}, nil
}

// InferredCLIModel returns the --ai model string inferred from the baseline
// trace's routed AI events when the user did not supply an explicit --ai flag.
func (r *ReplaySpec) InferredCLIModel() string {
	if r == nil {
		return ""
	}
	return InferReplayCLIModel(r.Baseline, r.Reroute)
}

// Wrap wraps base in an *ai.TraceReplayHandler configured from this spec,
// emitting structured warnings to stderr (and WarningsFile when configured).
func (r *ReplaySpec) Wrap(base *ai.Handler, stderr io.Writer) *ai.TraceReplayHandler {
	if r == nil || base == nil {
		return nil
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	return ai.NewTraceReplayHandler(
		base,
		r.Baseline,
		ai.WithTraceReplayReroute(r.Reroute),
		ai.WithTraceReplayWarningHandler(func(w ai.TraceReplayWarning) {
			fmt.Fprintf(stderr, "Warning [%s]: %s\n", w.Code, w.Message)
			if r.WarningsFile != "" {
				AppendReplayWarningLine(r.WarningsFile, w)
			}
		}),
	)
}

// InferReplayCLIModel extracts the default CLI --ai model string from baseline
// routed AI events, prefixing "openrouter:" for vendor/model wire IDs whose
// vendor prefix is not yet in GuessProvider's built-in table.
func InferReplayCLIModel(baseline []ailtrace.TraceEvent, reroute bool) string {
	m := strings.TrimSpace(ai.FirstBaselineAIModel(baseline, reroute))
	if m == "" {
		return ""
	}
	if ai.GuessProvider(m) == "" && strings.Contains(m, "/") {
		prefix, _, _ := strings.Cut(m, "/")
		if LookupConfigDrivenProvider(prefix) == nil {
			return "openrouter:" + m
		}
	}
	return m
}

// AppendReplayWarningLine appends one JSON-serialized TraceReplayWarning line.
func AppendReplayWarningLine(path string, w ai.TraceReplayWarning) {
	raw, err := json.Marshal(w)
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(raw, '\n'))
}

// ReadReplayWarningsFile parses JSONL TraceReplayWarning entries written by a
// child replay run.
func ReadReplayWarningsFile(path string) []ai.TraceReplayWarning {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var out []ai.TraceReplayWarning
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var w ai.TraceReplayWarning
		if err := json.Unmarshal([]byte(line), &w); err == nil {
			out = append(out, w)
		}
	}
	return out
}

// ReplayCompareOutput extends trace.CompareResult with structured AI replay
// warnings while keeping JSON output byte-compatible when Warnings is empty.
type ReplayCompareOutput struct {
	ailtrace.CompareResult
	Warnings []ai.TraceReplayWarning `json:"warnings,omitempty"`
}

// ReplayExecRequest captures the resolved execution parameters for a replay run.
type ReplayExecRequest struct {
	TraceFile      string
	SourceFile     string
	Caps           string
	Entry          string
	Reroute        bool
	AIModel        string
	AIStub         bool
	AIStubFixtures string
	AIKeyFile      string
	AINoADC        bool
	Routing        RoutingFlagValues
}

// ReplayOptions holds parsed CLI flags for `ailang replay`.
type ReplayOptions struct {
	TraceFile      string
	JSONOutput     bool
	FileOverride   string
	CapsOverride   string
	EntryOverride  string
	Quiet          bool
	Reroute        bool
	AIModel        string
	AIStub         bool
	AIStubFixtures string
	AIKeyFile      string
	AINoADC        bool
	Routing        RoutingFlagValues
	ExecTrace      func(ReplayExecRequest) ([]ailtrace.TraceEvent, []ai.TraceReplayWarning, error)
}

// NewReplayFlagSet constructs the FlagSet for `ailang replay`.
func NewReplayFlagSet(output io.Writer) (*flag.FlagSet, *ReplayOptions, *RoutingFlagSet) {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(output)
	opts := &ReplayOptions{}
	fs.BoolVar(&opts.JSONOutput, "json", false, "Output comparison result as JSON")
	fs.StringVar(&opts.FileOverride, "file", "", "Override source file path (default: resolve from module name)")
	fs.StringVar(&opts.CapsOverride, "caps", "", "Override capabilities (default: from trace)")
	fs.StringVar(&opts.EntryOverride, "entry", "", "Override entry function (default: main)")
	fs.BoolVar(&opts.Quiet, "quiet", false, "Suppress progress messages")
	fs.BoolVar(&opts.Reroute, "reroute", false, "Opt into live provider routing during replay instead of pinning routed AI calls to their captured resolved_model")
	fs.StringVar(&opts.AIModel, "ai", "", "Override AI model for replay (default: inferred from baseline trace when present)")
	fs.BoolVar(&opts.AIStub, "ai-stub", false, "Use deterministic AI stub handler during replay")
	fs.StringVar(&opts.AIStubFixtures, "ai-stub-fixtures", "", "Fixture file for --ai-stub during replay")
	fs.StringVar(&opts.AIKeyFile, "ai-key-file", "", "Read AI provider API key from file during replay")
	fs.BoolVar(&opts.AINoADC, "ai-no-adc", false, "Disable Google Application Default Credentials during replay")
	routingFS := RegisterRoutingFlags(fs)
	return fs, opts, routingFS
}

// ParseReplayFlags parses raw CLI arguments for `ailang replay`.
func ParseReplayFlags(rawArgs []string) (ReplayOptions, error) {
	fs, opts, routingFS := NewReplayFlagSet(io.Discard)
	if err := ParseNormalizedFlags(fs, rawArgs); err != nil {
		return ReplayOptions{}, err
	}
	if fs.NArg() < 1 {
		return ReplayOptions{}, ErrReplayMissingTraceArg
	}
	opts.TraceFile = fs.Arg(0)
	opts.Routing = routingFS.Snapshot()
	return *opts, nil
}

// PrintReplayUsage writes usage and flag defaults for `ailang replay`.
func PrintReplayUsage(w io.Writer) {
	fs, _, _ := NewReplayFlagSet(w)
	fmt.Fprintln(w, "Usage: ailang replay [flags] <trace.jsonl>")
	fmt.Fprintln(w, "\nRe-executes a program and compares the trace against a recorded baseline.")
	fmt.Fprintln(w, "Routed AI calls pin to their captured resolved_model by default; pass --reroute for live routing.")
	fmt.Fprintln(w, "\nFlags:")
	fs.PrintDefaults()
}

// RunReplay executes `ailang replay` and returns the process exit code (0 = match,
// 1 = mismatch, 2 = setup/execution error).
func RunReplay(opts ReplayOptions, stdout, stderr io.Writer) int {
	f, err := os.Open(opts.TraceFile)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", Red("Error"), err)
		return 2
	}
	defer f.Close()

	baseline, err := ailtrace.ReadJSONL(f)
	if err != nil {
		fmt.Fprintf(stderr, "%s: reading trace: %v\n", Red("Error"), err)
		return 2
	}
	if len(baseline) == 0 {
		fmt.Fprintf(stderr, "%s: trace file is empty\n", Red("Error"))
		return 2
	}

	moduleName, caps := ailtrace.TraceMetadata(baseline)

	sourceFile := opts.FileOverride
	if sourceFile == "" {
		sourceFile = ResolveReplaySourceFile(moduleName, opts.TraceFile)
	}
	if sourceFile == "" {
		fmt.Fprintf(stderr, "%s: cannot resolve source file for module %q\n", Red("Error"), moduleName)
		fmt.Fprintln(stderr, "  Use --file to specify the source file path")
		return 2
	}

	capsStr := opts.CapsOverride
	if capsStr == "" && len(caps) > 0 {
		capsStr = strings.Join(caps, ",")
	}

	entry := opts.EntryOverride
	if entry == "" {
		entry = "main"
	}

	aiModel := strings.TrimSpace(opts.AIModel)
	if aiModel == "" && !opts.AIStub {
		aiModel = InferReplayCLIModel(baseline, opts.Reroute)
	}

	if !opts.Quiet {
		fmt.Fprintf(stderr, "Replaying: %s\n", sourceFile)
		if moduleName != "" {
			fmt.Fprintf(stderr, "Module: %s\n", moduleName)
		}
		if capsStr != "" {
			fmt.Fprintf(stderr, "Capabilities: %s\n", capsStr)
		}
		if aiModel != "" {
			modeLabel := "pinned to baseline resolved_model"
			if opts.Reroute {
				modeLabel = "live routing (--reroute)"
			}
			fmt.Fprintf(stderr, "AI replay mode: %s (model: %s)\n", modeLabel, aiModel)
		}
		fmt.Fprintf(stderr, "Baseline events: %d\n", len(baseline))
	}

	execFn := opts.ExecTrace
	if execFn == nil {
		execFn = func(req ReplayExecRequest) ([]ailtrace.TraceEvent, []ai.TraceReplayWarning, error) {
			return RerunWithTrace(req, stderr)
		}
	}

	replayEvents, warnings, err := execFn(ReplayExecRequest{
		TraceFile:      opts.TraceFile,
		SourceFile:     sourceFile,
		Caps:           capsStr,
		Entry:          entry,
		Reroute:        opts.Reroute,
		AIModel:        aiModel,
		AIStub:         opts.AIStub,
		AIStubFixtures: opts.AIStubFixtures,
		AIKeyFile:      opts.AIKeyFile,
		AINoADC:        opts.AINoADC,
		Routing:        opts.Routing,
	})
	if err != nil {
		if opts.JSONOutput && len(warnings) > 0 {
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(ReplayCompareOutput{
				CompareResult: ailtrace.CompareResult{
					Match:     false,
					BaselineN: len(baseline),
				},
				Warnings: warnings,
			})
		}
		fmt.Fprintf(stderr, "%s: replay execution: %v\n", Red("Error"), err)
		return 2
	}

	if !opts.Quiet {
		fmt.Fprintf(stderr, "Replay events: %d\n", len(replayEvents))
	}

	output := ReplayCompareOutput{
		CompareResult: ailtrace.CompareTraces(baseline, replayEvents),
		Warnings:      warnings,
	}

	if opts.JSONOutput {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(output)
	} else {
		PrintCompareResultWithWarnings(stderr, output.CompareResult, warnings)
	}

	if !output.Match {
		return 1
	}
	return 0
}

// ResolveReplaySourceFile locates moduleName.ail relative to CWD or traceFile's directory.
func ResolveReplaySourceFile(moduleName, traceFile string) string {
	if moduleName == "" {
		return ""
	}
	candidate := moduleName + ".ail"
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	traceDir := filepath.Dir(traceFile)
	candidate = filepath.Join(traceDir, moduleName+".ail")
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	return ""
}

// RerunWithTrace executes `ailang run --emit-trace jsonl` as a child process
// with replay trace pinning environment variables configured.
func RerunWithTrace(req ReplayExecRequest, stderr io.Writer) ([]ailtrace.TraceEvent, []ai.TraceReplayWarning, error) {
	args := []string{"run", "--emit-trace", "jsonl", "--quiet"}
	if req.Caps != "" {
		args = append(args, "--caps", req.Caps)
	}
	if req.Entry != "" {
		args = append(args, "--entry", req.Entry)
	}
	if req.AIStub {
		args = append(args, "--ai-stub")
		if req.AIStubFixtures != "" {
			args = append(args, "--ai-stub-fixtures", req.AIStubFixtures)
		}
	} else if req.AIModel != "" {
		args = append(args, "--ai", req.AIModel)
	}
	if req.AIKeyFile != "" {
		args = append(args, "--ai-key-file", req.AIKeyFile)
	}
	if req.AINoADC {
		args = append(args, "--ai-no-adc")
	}
	hasRoutingFlags := req.Routing.Fallback != "" || req.Routing.Require != "" || req.Routing.Prefer != "" || req.Routing.MaxPrice != ""
	if req.Routing.Fallback != "" {
		args = append(args, "--routing-fallback", req.Routing.Fallback)
	}
	if req.Routing.Require != "" {
		args = append(args, "--routing-require", req.Routing.Require)
	}
	if req.Routing.Prefer != "" {
		args = append(args, "--routing-prefer", req.Routing.Prefer)
	}
	if req.Routing.MaxPrice != "" {
		args = append(args, "--routing-max-price", req.Routing.MaxPrice)
	}
	if req.Routing.AllowRouting || (req.Reroute && hasRoutingFlags) {
		args = append(args, "--allow-routing")
	}
	args = append(args, req.SourceFile)

	tmpDir, err := os.MkdirTemp("", "ailang-replay-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create replay temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	warnFile := filepath.Join(tmpDir, "warnings.jsonl")

	absTrace, err := filepath.Abs(req.TraceFile)
	if err != nil {
		absTrace = req.TraceFile
	}

	binary, err := os.Executable()
	if err != nil {
		binary = "ailang"
	}

	cmd := exec.Command(binary, args...)
	cmd.Stderr = stderr
	env := append([]string(nil), os.Environ()...)
	env = append(env,
		EnvReplayTrace+"="+absTrace,
		EnvReplayWarningsFile+"="+warnFile,
	)
	if req.Reroute {
		env = append(env, EnvReplayReroute+"=1")
	} else {
		env = append(env, EnvReplayReroute+"=0")
	}
	cmd.Env = env

	stdout, runErr := cmd.Output()
	warnings := ReadReplayWarningsFile(warnFile)
	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			return nil, warnings, fmt.Errorf("ailang run failed (exit %d)", exitErr.ExitCode())
		}
		return nil, warnings, runErr
	}

	events, parseErr := ailtrace.ReadJSONL(strings.NewReader(string(stdout)))
	return events, warnings, parseErr
}

// PrintCompareResultWithWarnings renders human-readable replay comparison output.
func PrintCompareResultWithWarnings(w io.Writer, result ailtrace.CompareResult, warnings []ai.TraceReplayWarning) {
	for _, warn := range warnings {
		fmt.Fprintf(w, "%s [%s]: %s\n", Yellow("Warning"), warn.Code, warn.Message)
	}
	if result.Match {
		fmt.Fprintf(w, "\n%s REPLAY MATCHES (%d/%d events identical)\n",
			Green("✓"), result.BaselineN, result.BaselineN)
		return
	}

	fmt.Fprintf(w, "\n%s REPLAY MISMATCH (%d differences in %d events)\n\n",
		Red("✗"), len(result.Mismatches), result.BaselineN)

	for _, mm := range result.Mismatches {
		fmt.Fprintf(w, "  Event #%d: %s differs\n", mm.Index, Yellow(mm.Field))
		fmt.Fprintf(w, "    Expected: %s\n", mm.Expected)
		fmt.Fprintf(w, "    Actual:   %s\n", mm.Actual)
		if mm.Context != "" {
			fmt.Fprintf(w, "    Context:  %s\n", mm.Context)
		}
		fmt.Fprintln(w)
	}
}
