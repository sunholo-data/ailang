package eval_harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/stdlibroot"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness/langreg"
)

// MaxOutputSize is the maximum size (in bytes) for stdout/stderr capture
// This prevents infinite loop bugs from generating gigabyte-sized JSON files
const MaxOutputSize = 1 * 1024 * 1024 // 1 MB

// LimitedWriter wraps an io.Writer and limits the total bytes written
// Once the limit is reached, subsequent writes are discarded and a truncation message is appended
type LimitedWriter struct {
	buf       *bytes.Buffer
	limit     int64
	written   int64
	truncated bool
}

// NewLimitedWriter creates a new LimitedWriter with the specified byte limit
func NewLimitedWriter(limit int64) *LimitedWriter {
	return &LimitedWriter{
		buf:   &bytes.Buffer{},
		limit: limit,
	}
}

// Write implements io.Writer with size limiting
func (lw *LimitedWriter) Write(p []byte) (n int, err error) {
	// If already truncated, discard all writes
	if lw.truncated {
		return len(p), nil
	}

	// Check if this write would exceed the limit
	remaining := lw.limit - lw.written
	if int64(len(p)) <= remaining {
		// Entire write fits within limit
		n, err = lw.buf.Write(p)
		lw.written += int64(n)
		return n, err
	}

	// Partial write - write what we can, then truncate
	if remaining > 0 {
		lw.buf.Write(p[:remaining])
		lw.written += remaining
	}

	// Mark as truncated and add message
	lw.truncated = true
	truncationMsg := fmt.Sprintf("\n\n[OUTPUT TRUNCATED - exceeded %d byte limit]\n", lw.limit)
	lw.buf.WriteString(truncationMsg)

	// Report full length written to avoid errors
	return len(p), nil
}

// String returns the buffered content (possibly truncated)
func (lw *LimitedWriter) String() string {
	return lw.buf.String()
}

// Truncated returns true if output was truncated
func (lw *LimitedWriter) Truncated() bool {
	return lw.truncated
}

// RunResult captures the outcome of running generated code
type RunResult struct {
	Stdout       string
	Stderr       string
	ExitCode     int
	Duration     time.Duration // Total time (startup + compile + execution)
	CompileTime  time.Duration // Time spent in compilation/type-checking (if separate)
	ExecuteTime  time.Duration // Time spent in actual code execution (if measurable)
	CompileOk    bool
	RuntimeOk    bool
	StdoutOk     bool
	TimedOut     bool
	MemExceeded  bool   // Killed by the memory watchdog (banked as resource_limit)
	CodeHash     string // SHA256 hash of executed code (for validation)
	WorkspaceDir string // Path to isolated workspace (for debugging)
	Engine       string // "vm" or "evaluator" for AILANG; "" when it never ran or is another language
}

// LanguageRunner executes code in a specific language
type LanguageRunner interface {
	Run(code string, timeout time.Duration) (*RunResult, error)
	Language() string
}

// PythonRunner executes Python code
type PythonRunner struct {
	spec *BenchmarkSpec // Optional spec for stdin/input_files/cli_args
}

// NewPythonRunner creates a new Python runner
func NewPythonRunner() *PythonRunner {
	return &PythonRunner{}
}

// NewPythonRunnerWithSpec creates a new Python runner with benchmark spec for test infrastructure
func NewPythonRunnerWithSpec(spec *BenchmarkSpec) *PythonRunner {
	return &PythonRunner{spec: spec}
}

// Language returns "python"
func (r *PythonRunner) Language() string {
	return "python"
}

// Run executes Python code
func (r *PythonRunner) Run(code string, timeout time.Duration) (*RunResult, error) {
	// Create temporary directory for workspace
	tmpDir, err := os.MkdirTemp("", "eval_py_*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create input files in workspace (if spec provides them)
	if r.spec != nil {
		for name, content := range r.spec.InputFiles {
			fpath := filepath.Join(tmpDir, name)
			if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
				return nil, fmt.Errorf("failed to create dir for input file %s: %w", name, err)
			}
			if err := os.WriteFile(fpath, []byte(content), 0644); err != nil {
				return nil, fmt.Errorf("failed to write input file %s: %w", name, err)
			}
		}
	}

	// Write code to file in workspace
	tmpFile := filepath.Join(tmpDir, "solution.py")
	if err := os.WriteFile(tmpFile, []byte(code), 0644); err != nil {
		return nil, fmt.Errorf("failed to write code: %w", err)
	}

	// Build command args: python solution.py [cli_args...]
	cmdArgs := []string{tmpFile}
	if r.spec != nil {
		cmdArgs = append(cmdArgs, r.spec.CliArgs...)
	}

	// Execute under the shared guards (process group, output limits,
	// wall-clock timeout, memory watchdog). Python has no separate compile
	// step, so runGuarded's CompileOk=true default is correct.
	start := time.Now()
	cmd, err := newPythonCommand(cmdArgs...)
	if err != nil {
		return &RunResult{
			Stderr:    err.Error(),
			ExitCode:  -1,
			Duration:  time.Since(start),
			CompileOk: false,
			RuntimeOk: false,
		}, nil
	}
	cmd.Dir = tmpDir // Run from workspace for relative file paths

	// Pipe stdin if spec provides it
	if r.spec != nil && r.spec.Stdin != "" {
		cmd.Stdin = strings.NewReader(r.spec.Stdin)
	}

	return runGuarded(cmd, timeout, "execution timed out"), nil
}

// AILANGRunner executes AILANG code
type AILANGRunner struct {
	ailangPath string
	caps       []string
	taskID     string          // Task ID for telemetry hierarchy (propagated via AILANG_PARENT_TASK_ID)
	ctx        context.Context // Context for trace propagation (TRACEPARENT)
	spec       *BenchmarkSpec  // Optional spec for stdin/input_files/cli_args
}

// defaultAILANGBinary resolves the ailang executable for benchmark runs.
// When running inside an `ailang` binary (not a `go test` binary), prefer
// os.Executable() so `./bin/ailang eval-suite` always tests its own build
// instead of a stale `ailang` on PATH.
func defaultAILANGBinary() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		base := filepath.Base(exe)
		if base == "ailang" || base == "ailang.exe" {
			return exe
		}
	}
	return "ailang"
}

// NewAILANGRunnerWithTask creates a new AILANG runner with task ID and context for telemetry hierarchy.
// The taskID is propagated via AILANG_PARENT_TASK_ID, and trace context via TRACEPARENT.
func NewAILANGRunnerWithTask(ctx context.Context, ailangPath string, caps []string, taskID string, spec *BenchmarkSpec) *AILANGRunner {
	if ailangPath == "" {
		ailangPath = defaultAILANGBinary()
	}
	return &AILANGRunner{
		ailangPath: ailangPath,
		caps:       caps,
		taskID:     taskID,
		ctx:        ctx,
		spec:       spec,
	}
}

// Language returns "ailang"
func (r *AILANGRunner) Language() string {
	return "ailang"
}

// Run executes AILANG code
func (r *AILANGRunner) Run(code string, timeout time.Duration) (*RunResult, error) {
	// Calculate code hash for validation
	codeHash := sha256.Sum256([]byte(code))
	codeHashStr := hex.EncodeToString(codeHash[:])

	// Reject empty/whitespace-only code before spawning `ailang run`:
	// `ailang run --entry main --quiet --relax-modules` on an empty 0-byte .ail
	// file exits 0 with empty stdout, which previously misclassified 0-byte
	// thought-trapped replies as CompileOk=true, RuntimeOk=true ("logic_error",
	// Field Note 31).
	if strings.TrimSpace(code) == "" {
		return &RunResult{
			Stderr:    "Compile error: generated code is empty (0 bytes)",
			ExitCode:  1,
			CompileOk: false,
			RuntimeOk: false,
			CodeHash:  codeHashStr,
		}, nil
	}

	// Get current working directory (repo root for stdlib access)
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get working directory: %w", err)
	}

	// Create unique isolated workspace to avoid race conditions
	// Pattern: <cwd>/.eval_workspace/<timestamp>_<pid>
	// Using project directory instead of /tmp keeps module paths valid and avoids MOD010 errors
	workspace := filepath.Join(cwd, ".eval_workspace", fmt.Sprintf("%d_%d", time.Now().UnixNano(), os.Getpid()))
	if err := os.MkdirAll(workspace, 0755); err != nil {
		return nil, fmt.Errorf("failed to create workspace: %w", err)
	}
	defer os.RemoveAll(workspace) // Clean up entire workspace after execution

	// Create benchmark directory in workspace
	benchmarkDir := filepath.Join(workspace, "benchmark")
	if err := os.MkdirAll(benchmarkDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create benchmark dir: %w", err)
	}

	// Always use solution.ail (module path will be benchmark/solution)
	tmpFile := filepath.Join(benchmarkDir, "solution.ail")

	// Write code to file
	if err := os.WriteFile(tmpFile, []byte(code), 0644); err != nil {
		return nil, fmt.Errorf("failed to write code: %w", err)
	}

	// Create input files in workspace (if spec provides them)
	if r.spec != nil {
		for name, content := range r.spec.InputFiles {
			fpath := filepath.Join(workspace, name)
			if err := os.MkdirAll(filepath.Dir(fpath), 0755); err != nil {
				return nil, fmt.Errorf("failed to create dir for input file %s: %w", name, err)
			}
			if err := os.WriteFile(fpath, []byte(content), 0644); err != nil {
				return nil, fmt.Errorf("failed to write input file %s: %w", name, err)
			}
		}
	}

	// Build command with flags BEFORE filename (required by ailang CLI)
	args := []string{"run", "--entry", "main", "--quiet"}

	// Relax module path validation for eval workspaces.
	// Agent workspaces in /tmp/ get auto-relaxation, but .eval_workspace/ does not.
	// Without this, validation re-runs fail with MOD010 when agents write
	// module declarations that don't exactly match the workspace path.
	args = append(args, "--relax-modules")

	// Pin the stdlib root to the harness's ./std when there is one (the eval runs
	// from the repo root, the child from an isolated workspace). An explicit
	// --stdlib-path that holds no stdlib is an error in the child, so it is only
	// passed when it resolves; otherwise the child uses its built-in stdlib.
	args = append(args, stdlibPathArgs(cwd)...)

	// Add capabilities if specified
	if len(r.caps) > 0 {
		args = append(args, "--caps", strings.Join(r.caps, ","))
	}
	args = append(args, aiHandlerArgs(r.caps)...)

	// M-EVAL-NETWORK-MOCK-FIXTURE: benchmarks that hit the local HTTP mock need
	// plain http:// and loopback enabled (both blocked by default — https-only +
	// SSRF protection). The mock binds 127.0.0.1 on an ephemeral port.
	if r.spec != nil && r.spec.NetAllowLocalhost {
		args = append(args, "--net-allow-http", "--net-allow-localhost")
	}

	// Add relative path to solution file from workspace
	args = append(args, "benchmark/solution.ail")

	// Add CLI args after -- separator (if spec provides them)
	if r.spec != nil && len(r.spec.CliArgs) > 0 {
		args = append(args, "--")
		args = append(args, r.spec.CliArgs...)
	}

	// Execute from workspace directory (for module path resolution and stdlib
	// access) under the shared guards (process group, output limits, timeout,
	// memory watchdog).
	cmd := exec.Command(r.ailangPath, args...)
	cmd.Dir = workspace // Run from isolated workspace

	// Pipe stdin if spec provides it
	if r.spec != nil && r.spec.Stdin != "" {
		cmd.Stdin = strings.NewReader(r.spec.Stdin)
	}

	// Propagate telemetry context to child process
	// This enables proper trace hierarchy in the dashboard
	env := os.Environ()
	if r.ctx != nil {
		// Inject TRACEPARENT for span hierarchy (W3C trace context)
		env = telemetry.InjectTraceContext(r.ctx, env)
	}
	if r.taskID != "" {
		// Inject task ID for task-level hierarchy (fallback correlation)
		env = append(env, "AILANG_PARENT_TASK_ID="+r.taskID)
	}
	cmd.Env = env

	res := runReportingEngine(cmd, timeout, "execution timed out")
	res.CodeHash = codeHashStr
	res.WorkspaceDir = workspace

	// Detect compile errors vs runtime errors (only meaningful when the
	// process itself failed; timeout/memkill stderr is harness-written).
	if !res.TimedOut && !res.MemExceeded && res.ExitCode != 0 {
		if IsCompileFailure(res.Stderr) {
			res.CompileOk = false
		}
	}
	return res, nil
}

// CompareOutput checks if actual output matches expected output
func CompareOutput(expected, actual string) bool {
	// Normalize outer whitespace.
	expected = strings.TrimSpace(expected)
	actual = strings.TrimSpace(actual)

	// Fast path: exact match (preserves all prior behaviour).
	if expected == actual {
		return true
	}

	// JSON-aware comparison: if BOTH sides parse as valid JSON, compare their
	// canonical (parsed) forms. This makes formatting-only differences pass —
	// e.g. AILANG's compact `{"a":1}` vs Python's spaced `{"a": 1}`, or
	// integer-vs-float (json.Unmarshal maps all numbers to float64). It is SAFE
	// because it only triggers when both outputs are valid JSON, so it cannot
	// let non-JSON near-misses (e.g. "1 2" vs "12") through, and it leaves
	// formatted-text benchmarks (tables, key:value lines) on the exact path.
	// (M-EVAL-JSON-COMPARE: surfaced by v0.24.1 analysis — 9/10 whitespace-only
	// AILANG "failures" were correct JSON output failing byte-exact match.)
	if jsonEqual(expected, actual) {
		return true
	}

	// Normalized-equality: canonicalize output-convention formatting that differs
	// by language idiom but not by content — boolean case (Python `True` vs `true`),
	// numeric format (`7.50`==`7.5`, `16.0`==`16`), and structural spacing
	// (`[1, 2, 3]`==`[1,2,3]`). Runs only after the exact and JSON paths fail.
	// (M-EVAL-OUTPUT-NORMALIZE: v0.25.0 analysis — 32/83 Python stdout failures
	// across all models were pure True/False-vs-true/false casing.)
	return normalizedEqual(expected, actual)
}

// prefixPlaceholderRe matches an expected-output placeholder line of the form
// "PREFIX:" — an all-caps token (letters/digits/underscore, must start with a
// letter), a colon, and NO value (any trailing space is stripped by the
// per-line TrimSpace in gradePrefixLine, so the placeholder is written
// "PREFIX: " in the YAML but seen here as "PREFIX:"). In prefix_line grading
// this line is graded STRUCTURALLY: the actual output must contain a line
// "PREFIX: <non-empty>", but the value itself is not matched.
var prefixPlaceholderRe = regexp.MustCompile(`^([A-Z][A-Z0-9_]*):$`)

// GradeStdout is the single grading entry point for a benchmark run. It routes on
// spec.Grading so the grading policy lives in ONE place instead of being
// re-implemented at each call site (previously only repair.go special-cased
// "quine"; the agent runners called CompareOutput directly and could not honor
// structural modes). Modes:
//
//   - ""           default: CompareOutput(expected, actual) (exact / JSON / normalized).
//   - "quine"      actual (normalized source) must equal submittedSource (normalized).
//     Callers that don't have the source (e.g. no-source paths) pass "".
//   - "prefix_line" structural: expected lines match exactly EXCEPT "PREFIX: "
//     placeholder lines, which require a "PREFIX: <non-empty>" line
//     anywhere in the actual output. Fixes the free-text exact-match
//     anti-pattern (decision_block_capture) without loosening the
//     fixed lines.
func GradeStdout(spec *BenchmarkSpec, actual, submittedSource string) bool {
	switch spec.Grading {
	case "quine":
		return NormalizeSource(actual) == NormalizeSource(submittedSource)
	case "prefix_line":
		return gradePrefixLine(spec.ExpectedOut, actual)
	default:
		return CompareOutput(spec.ExpectedOut, actual)
	}
}

// gradePrefixLine implements the "prefix_line" structural grader. See GradeStdout.
func gradePrefixLine(expected, actual string) bool {
	expLines := strings.Split(strings.TrimSpace(expected), "\n")
	actLines := strings.Split(strings.TrimSpace(actual), "\n")

	ai := 0 // cursor into actLines
	for _, expLine := range expLines {
		if m := prefixPlaceholderRe.FindStringSubmatch(expLine); m != nil {
			// Structural: find the next actual line starting with "PREFIX: "
			// and carrying a non-empty (non-whitespace) value.
			prefix := m[1] + ": "
			found := false
			for ai < len(actLines) {
				line := actLines[ai]
				ai++
				if strings.HasPrefix(line, prefix) && strings.TrimSpace(line[len(prefix):]) != "" {
					found = true
					break
				}
			}
			if !found {
				return false
			}
			continue
		}
		// Fixed line: must match the next actual line exactly (trimmed).
		if ai >= len(actLines) {
			return false
		}
		if strings.TrimSpace(actLines[ai]) != strings.TrimSpace(expLine) {
			return false
		}
		ai++
	}
	return true
}

// jsonEqual reports whether a and b both parse as JSON and are deeply equal.
func jsonEqual(a, b string) bool {
	var va, vb interface{}
	if json.Unmarshal([]byte(a), &va) != nil {
		return false
	}
	if json.Unmarshal([]byte(b), &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// Output-normalization regexes (compiled once). See normalizeLine.
var (
	reBoolTrue   = regexp.MustCompile(`\bTrue\b`)
	reBoolFalse  = regexp.MustCompile(`\bFalse\b`)
	reDecimal    = regexp.MustCompile(`-?\d+\.\d+`)
	rePunctSpace = regexp.MustCompile(`\s*([,\[\](){}:])\s*`)
)

// normalizedEqual reports whether expected and actual match after canonicalizing
// formatting that differs by output convention but not by content. It is SAFE BY
// CONSTRUCTION: comparison is line-by-line, so a different line count (verbose or
// missing output) still fails; and the per-line transforms are content-preserving,
// so a wrong value or wrong structure (e.g. a Python set `{1,2}` vs list `[1,2]`)
// still fails. It can only turn a fail into a pass when the normalized forms are
// exactly equal — never a pass into a fail. (M-EVAL-OUTPUT-NORMALIZE.)
func normalizedEqual(expected, actual string) bool {
	el := strings.Split(expected, "\n")
	al := strings.Split(actual, "\n")
	if len(el) != len(al) {
		return false
	}
	for i := range el {
		if normalizeLine(el[i]) != normalizeLine(al[i]) {
			return false
		}
	}
	return true
}

// normalizeLine canonicalizes one output line: boolean case-fold, decimal
// trailing-zero/integer-float canonicalization, and whitespace removal adjacent
// to structural punctuation ( , [ ] ( ) { } : ). Spaces NOT adjacent to those
// characters are preserved, so "1 2" never collapses to "12".
func normalizeLine(s string) string {
	s = reBoolTrue.ReplaceAllString(s, "true")
	s = reBoolFalse.ReplaceAllString(s, "false")
	s = reDecimal.ReplaceAllStringFunc(s, canonDecimal)
	s = rePunctSpace.ReplaceAllString(s, "$1")
	return strings.TrimSpace(s)
}

// canonDecimal collapses a decimal literal to its shortest round-tripping form:
// "7.50"->"7.5", "16.0"->"16", "3.14"->"3.14". Non-parseable input is returned
// unchanged.
func canonDecimal(s string) string {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return s
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// GetRunner returns a LanguageRunner for the specified language
func GetRunner(lang string, spec *BenchmarkSpec) (LanguageRunner, error) {
	return GetRunnerWithContext(context.Background(), lang, spec, "")
}

// GetRunnerWithContext returns a LanguageRunner with full telemetry context.
// The ctx is used to propagate TRACEPARENT for span hierarchy.
// The taskID is propagated via AILANG_PARENT_TASK_ID for task-level correlation.
func GetRunnerWithContext(ctx context.Context, langName string, spec *BenchmarkSpec, taskID string) (LanguageRunner, error) {
	lang, err := langreg.Get(langName)
	if err != nil {
		return nil, fmt.Errorf("unsupported language: %s", langName)
	}
	runner, err := lang.NewRunner(ctx, spec, taskID)
	if err != nil {
		return nil, err
	}
	lr, ok := runner.(LanguageRunner)
	if !ok {
		return nil, fmt.Errorf("langreg: runner for %q does not implement LanguageRunner", langName)
	}
	return lr, nil
}

// FindAILANG attempts to locate the ailang binary, preferring the currently
// running ailang executable over PATH when invoked from an ailang binary.
func FindAILANG() (string, error) {
	if self := defaultAILANGBinary(); self != "ailang" {
		if _, err := os.Stat(self); err == nil {
			return self, nil
		}
	}
	// Try common locations
	paths := []string{
		"ailang",       // In PATH
		"./bin/ailang", // Local build
		filepath.Join(config.GOPATH(), "bin", "ailang"), // GOPATH
	}

	for _, path := range paths {
		if _, err := exec.LookPath(path); err == nil {
			return path, nil
		}
		if _, err := os.Stat(path); err == nil {
			absPath, _ := filepath.Abs(path)
			return absPath, nil
		}
	}

	return "", fmt.Errorf("ailang binary not found in PATH or common locations")
}

// stdlibPathArgs returns `--stdlib-path <dir>/std` when that directory holds a
// stdlib, and nothing otherwise (M-STDLIB-ROOT-RESOLUTION: an explicit override
// that resolves nowhere is an error, not a silently skipped search entry).
func stdlibPathArgs(dir string) []string {
	stdDir := filepath.Join(dir, "std")
	if !stdlibroot.IsStdlibDir(stdDir) {
		return nil
	}
	return []string{"--stdlib-path", stdDir}
}
