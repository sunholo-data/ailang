package eval_harness

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// RepairRunner orchestrates self-repair logic for eval benchmarks
type RepairRunner struct {
	agent         *AIAgent
	runner        LanguageRunner
	spec          *BenchmarkSpec
	timeout       time.Duration
	selfRepair    bool
	promptVersion string        // Optional prompt version ID for A/B testing
	verify        bool          // M-CONTRACT-EVAL: run Z3 verification
	verifyTimeout time.Duration // M-CONTRACT-EVAL: per-function Z3 timeout
	// newRunner builds the runner for each hidden test's spec copy
	// (M-EVAL-HIDDEN-TESTS); GetRunnerWithContext outside tests.
	newRunner func(ctx context.Context, lang string, spec *BenchmarkSpec, taskID string) (LanguageRunner, error)
}

// NewRepairRunner creates a new repair runner
func NewRepairRunner(agent *AIAgent, runner LanguageRunner, spec *BenchmarkSpec, timeout time.Duration, selfRepair bool) *RepairRunner {
	return &RepairRunner{
		agent:         agent,
		runner:        runner,
		spec:          spec,
		timeout:       timeout,
		selfRepair:    selfRepair,
		verifyTimeout: 5 * time.Second, // default
		newRunner:     GetRunnerWithContext,
	}
}

// SetVerify enables contract verification (M-CONTRACT-EVAL)
func (r *RepairRunner) SetVerify(verify bool, timeout time.Duration) {
	r.verify = verify
	if timeout > 0 {
		r.verifyTimeout = timeout
	}
}

// SetPromptVersion sets the prompt version ID for metrics tracking
func (r *RepairRunner) SetPromptVersion(version string) {
	r.promptVersion = version
}

// Run executes the benchmark with optional self-repair
func (r *RepairRunner) Run(ctx context.Context, prompt string) (*RunMetrics, error) {
	metrics := NewRunMetrics(r.spec.ID, r.runner.Language(), r.agent.friendlyName, r.agent.seed)
	metrics.PromptVersion = r.promptVersion // Track prompt version for A/B testing
	metrics.EvalMode = EvalModeStandard     // Mark as standard evaluation (0-shot + self-repair)

	// First attempt
	firstResult, err := r.runSingleAttempt(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("first attempt failed: %w", err)
	}

	// Populate metrics from first attempt
	r.populateMetrics(metrics, firstResult)
	metrics.FirstAttemptOk = firstResult.CompileOk && firstResult.RuntimeOk && firstResult.StdoutOk

	// If first attempt succeeded or self-repair is disabled, return
	if metrics.FirstAttemptOk || !r.selfRepair {
		return metrics, nil
	}

	// Determine error category and repair hint
	var errCode ErrCode
	var hint *RepairHint
	var repairStderr string

	// M-CONTRACT-EVAL: If verify is active, code compiles, and spec has contracts,
	// try Z3 verification as an additional error signal
	if r.verify && r.spec.ContractSpec != "" && firstResult.CompileOk && firstResult.RunResult.WorkspaceDir != "" {
		verifyResult, rawJSON, verifyErr := RunAICheck("", firstResult.RunResult.WorkspaceDir+"/benchmark/solution.ail", r.verifyTimeout)
		if verifyErr == nil && verifyResult != nil {
			PopulateVerifyMetrics(metrics, verifyResult, rawJSON)
			errCode, hint, repairStderr = verifyRepairSignal(verifyResult, rawJSON)
		}
	}

	// Constraint violations carry their own precise repair feedback (byte
	// deltas, offending lines) — route them to the repair attempt directly.
	if hint == nil && len(firstResult.ConstraintViolations) > 0 {
		errCode = CONSTRAINT_VIOLATION
		hint = &RepairHint{
			Title: "Generated source violates the benchmark's source constraints",
			Why:   "This benchmark grades the program TEXT itself; the code was rejected before execution.",
			How:   "Adjust the source to satisfy every constraint listed in the error, then re-check byte counts and banned characters over the ENTIRE source including comments and identifiers.",
		}
		repairStderr = firstResult.RunResult.Stderr
	}

	// If no Z3 error found (or verify not active), fall back to standard error categorization
	if hint == nil {
		errCode, hint = CategorizeErrorWithCode(firstResult.Code, firstResult.RunResult.Stderr, r.runner.Language())
		repairStderr = firstResult.RunResult.Stderr
	}

	// No rule matched: if the toolchain still reported an error, repair from its
	// own message (TOOLCHAIN_ERROR). A clean run with wrong output stays unrepaired.
	if hint == nil && firstResult.RunResult != nil {
		errCode, hint, repairStderr = ToolchainErrorHint(firstResult.CompileOk, firstResult.RuntimeOk, firstResult.RunResult.Stderr)
	}

	if hint == nil {
		// No error message to repair from
		return metrics, nil
	}

	// We have a categorized error and repair hint
	metrics.ErrCode = string(errCode)
	metrics.RepairUsed = true

	// Build repair prompt with failed code and error context
	repairPrompt := prompt + "\n\n" + FormatRepairPrompt(
		errCode,
		hint,
		r.spec.ID,
		r.runner.Language(),
		firstResult.Code,
		repairStderr,
	)

	// Second attempt with repair guidance
	repairResult, err := r.runSingleAttempt(ctx, repairPrompt)
	if err != nil {
		// Repair attempt failed to execute, but not a failure - just log
		return metrics, nil
	}

	// Update metrics with repair results
	metrics.RepairTokensIn = repairResult.InputTokens
	metrics.RepairTokensOut = repairResult.OutputTokens
	metrics.RepairOk = repairResult.CompileOk && repairResult.RuntimeOk && repairResult.StdoutOk

	if metrics.RepairOk {
		// Repair succeeded - update metrics to reflect the REPAIRED run.
		metrics.Code = repairResult.Code
		metrics.CompileOk = true
		metrics.RuntimeOk = true
		metrics.StdoutOk = true
		metrics.Engine = repairResult.RunResult.Engine
		metrics.SetHidden(repairResult.Hidden)
		// Store the repaired attempt's actual output + clear the error so the
		// PERSISTED stdout matches the graded result. Without this, the first
		// (failed) attempt's stdout was stored alongside a passing stdout_ok — a
		// data-integrity bug surfaced by the M-EVAL-OUTPUT-NORMALIZE re-grade
		// (a verbose first attempt looked like a "stored pass with wrong stdout").
		if repairResult.RunResult != nil {
			metrics.Stdout = repairResult.RunResult.Stdout
			metrics.Stderr = repairResult.RunResult.Stderr
		}
		metrics.ErrorCategory = "none"
		// Add repair tokens to totals (reasoning included — billed as output)
		metrics.InputTokens += repairResult.InputTokens
		metrics.CacheReadInputTokens += repairResult.CacheReadTokens
		metrics.CacheCreationInputTokens += repairResult.CacheCreationTokens
		metrics.OutputTokens += repairResult.OutputTokens
		metrics.ReasonTokens += repairResult.ReasonTokens
		metrics.TotalTokens += repairResult.InputTokens + repairResult.OutputTokens + repairResult.ReasonTokens
		// The repaired attempt's stop reason is the one that produced the
		// persisted code.
		metrics.FinishReason = repairResult.FinishReason
		// Wall time accumulates like tokens: the row's llm_wall_ms is the TOTAL
		// generation wall time behind the persisted code (first + repair).
		metrics.LLMWallMs += repairResult.WallMS
		// Recompute cost over the accumulated totals: populateMetrics priced
		// only the first attempt, so repair tokens were never billed.
		metrics.CostUSD = standardRunCost(metrics)
	}

	return metrics, nil
}

// attemptResult contains results from a single attempt
type attemptResult struct {
	Code                 string
	InputTokens          int
	OutputTokens         int
	ReasonTokens         int    // hidden reasoning/thinking tokens (billed as output)
	CacheReadTokens      int    // prompt-cache tokens served from cache (0 = not reported)
	CacheCreationTokens  int    // prompt-cache tokens written this call
	FinishReason         string // normalized stop reason; "length" = output truncated at cap
	RunResult            *RunResult
	CompileOk            bool
	RuntimeOk            bool
	StdoutOk             bool
	ConstraintViolations []string     // non-empty: source rejected before execution
	Hidden               HiddenResult // M-EVAL-HIDDEN-TESTS verdict; Total == 0 when the spec has none
	WallMS               int64        // client-observed wall time of this attempt's generation call (0 = unmeasured)
	TTFTMS               int64        // time-to-first-token of this attempt's generation call (streaming transports only; 0 = unmeasured)
}

// splitCacheablePrefix separates the stable teaching prompt from the volatile
// remainder so a prompt-cache breakpoint can sit at the boundary
// (M-ANTHROPIC-CACHE-HIT-RATE M2).
//
// It asks the spec for its own base rather than searching for a "## Task"
// sentinel, then only splits when the prompt genuinely STARTS with that base.
// The callers upstream assemble `prompt` through several branches (custom
// prompt versions, registry fallbacks, repair-attempt suffixes); anything that
// does not begin with the known base falls through uncached rather than being
// guessed at.
//
// Because the split is HasPrefix/TrimPrefix, prefix+remainder is the original
// string by construction — the model cannot see different bytes than before.
//
// Repair attempts append to the prompt rather than replacing it, so they still
// start with the base and still hit the cache.
func (r *RepairRunner) splitCacheablePrefix(prompt string) (cachedPrefix, remainder string) {
	base, _ := r.spec.PromptPartsForLanguage(r.runner.Language())
	if base == "" || !strings.HasPrefix(prompt, base) {
		return "", prompt
	}
	return base, strings.TrimPrefix(prompt, base)
}

// runSingleAttempt executes one code generation + execution cycle
func (r *RepairRunner) runSingleAttempt(ctx context.Context, prompt string) (*attemptResult, error) {
	// Generate code using AI. Split off the cacheable teaching prompt so
	// providers that support prompt caching can re-read it instead of re-paying
	// for it on every benchmark in the suite.
	cachedPrefix, remainder := r.splitCacheablePrefix(prompt)
	genResult, err := r.agent.GenerateCodeSplit(ctx, cachedPrefix, remainder)
	if err != nil {
		return nil, fmt.Errorf("code generation failed: %w", err)
	}

	// Source-constraint gate (constrained-construction benchmarks): the
	// constraint is on the program TEXT, so it's checked before execution and
	// a violation fails the attempt regardless of what the code would print.
	if r.spec.SourceConstraints != nil {
		if violations := r.spec.SourceConstraints.Check(genResult.Code); len(violations) > 0 {
			stderrMsg := "SOURCE CONSTRAINT VIOLATION (code was not executed):\n- " + strings.Join(violations, "\n- ")
			return &attemptResult{
				Code:                 genResult.Code,
				InputTokens:          genResult.InputTokens,
				CacheReadTokens:      genResult.CacheReadInputTokens,
				CacheCreationTokens:  genResult.CacheCreationInputTokens,
				OutputTokens:         genResult.OutputTokens,
				ReasonTokens:         genResult.ReasonTokens,
				FinishReason:         genResult.FinishReason,
				RunResult:            &RunResult{Stderr: stderrMsg},
				CompileOk:            false,
				RuntimeOk:            false,
				StdoutOk:             false,
				ConstraintViolations: violations,
				WallMS:               genResult.WallMS,
				TTFTMS:               genResult.TTFTMS,
			}, nil
		}
	}

	// Execute generated code
	timeout := r.spec.ExecTimeoutOr(r.timeout)
	runResult, err := r.runner.Run(genResult.Code, timeout)
	if err != nil {
		return nil, fmt.Errorf("code execution failed: %w", err)
	}

	// Grade via the centralized router (handles default / quine / prefix_line).
	// Quine grading needs the submitted source; other modes ignore it.
	//
	// Gated on runtime_ok, as every agent-mode lane already was (ruling D9,
	// M-V1-SIMPLIFY-S4 M4, bank-forward from 2026-09-15): a run that crashed
	// after printing the expected bytes — or whose expected stdout is empty —
	// banks stdout_ok=false from now on. Nothing is re-banked; the read-side
	// Passed predicate (D2) already conjoined the three flags, so published
	// rates do not move — this makes the STORED flag mean the same thing in
	// both modes. TestD9StandardModeStdoutOkGatedOnRuntime pins it.
	stdoutOk := runResult.RuntimeOk && GradeStdout(r.spec, runResult.Stdout, genResult.Code)
	runtimeOk := runResult.RuntimeOk

	// M-EVAL-HIDDEN-TESTS: held-out tests, only once the visible test passed. The
	// verdict lives beside runResult, never in it: the repair prompt is built from
	// runResult.Stderr, and a hidden run's output must not reach the model.
	var hidden HiddenResult
	if len(r.spec.HiddenTests) > 0 {
		hidden.Total = len(r.spec.HiddenTests)
		if stdoutOk {
			hidden, err = GradeHidden(r.spec, func(cp *BenchmarkSpec) (HiddenRun, error) {
				hr, err := r.newRunner(ctx, r.runner.Language(), cp, "")
				if err != nil {
					return HiddenRun{}, err
				}
				res, err := hr.Run(genResult.Code, timeout)
				if err != nil {
					return HiddenRun{}, err
				}
				return HiddenRun{Stdout: res.Stdout, RuntimeOk: res.CompileOk && res.RuntimeOk, TimedOut: res.TimedOut}, nil
			})
			if err != nil {
				return nil, fmt.Errorf("code execution failed: %w", err)
			}
			if !hidden.AllPassed() {
				stdoutOk = false
				runtimeOk = hiddenFailureCategory(hidden.FirstFail) != ErrorCategoryRuntime
			}
		}
	}

	return &attemptResult{
		Code:                genResult.Code,
		InputTokens:         genResult.InputTokens,
		CacheReadTokens:     genResult.CacheReadInputTokens,
		CacheCreationTokens: genResult.CacheCreationInputTokens,
		OutputTokens:        genResult.OutputTokens,
		ReasonTokens:        genResult.ReasonTokens,
		FinishReason:        genResult.FinishReason,
		RunResult:           runResult,
		CompileOk:           runResult.CompileOk,
		RuntimeOk:           runtimeOk,
		StdoutOk:            stdoutOk,
		Hidden:              hidden,
		WallMS:              genResult.WallMS,
		TTFTMS:              genResult.TTFTMS,
	}, nil
}

// populateMetrics fills in RunMetrics from an attemptResult
func (r *RepairRunner) populateMetrics(metrics *RunMetrics, result *attemptResult) {
	metrics.InputTokens = result.InputTokens
	metrics.CacheReadInputTokens = result.CacheReadTokens
	metrics.CacheCreationInputTokens = result.CacheCreationTokens
	metrics.OutputTokens = result.OutputTokens
	metrics.ReasonTokens = result.ReasonTokens
	metrics.FinishReason = result.FinishReason
	// Reasoning tokens are billed as output tokens by every provider, so they
	// belong in both the billing total and the cost calculation. Recomputing
	// in+out here used to silently drop them (reasoning models undercounted).
	metrics.TotalTokens = result.InputTokens + result.OutputTokens + result.ReasonTokens
	// CacheAccounted vouches for the two cache fields above: standard mode
	// genuinely records them, so a 0 here means "no cache reads", not "nobody
	// looked". Without the flag FreshTokens() refuses to report on the row.
	metrics.CacheAccounted = true
	metrics.CostUSD = standardRunCost(metrics)

	metrics.CompileOk = result.CompileOk
	metrics.RuntimeOk = result.RuntimeOk
	metrics.StdoutOk = result.StdoutOk
	metrics.Engine = result.RunResult.Engine
	metrics.SetHidden(result.Hidden)

	metrics.DurationMs = result.RunResult.Duration.Milliseconds()
	metrics.CompileMs = result.RunResult.CompileTime.Milliseconds()
	metrics.ExecuteMs = result.RunResult.ExecuteTime.Milliseconds()

	// LLM generation latency (M-LYCEUM-PROVIDER M3): first attempt's wall time
	// + TTFT. On repair success the wall time ACCUMULATES below (mirroring the
	// token accumulation), while TTFT stays the first attempt's — the primary
	// route-latency signal. 0 = unmeasured (never "instant").
	metrics.LLMWallMs = result.WallMS
	metrics.TTFTMs = result.TTFTMS

	metrics.ErrorCategory = CategorizeError(result.CompileOk, result.RuntimeOk, result.StdoutOk)
	// M-EVAL-MEM-GUARD: a memory-watchdog kill is its own bucket — the code
	// ran but allocated past the cap, which is neither a plain runtime error
	// nor a host problem.
	if result.RunResult.MemExceeded {
		metrics.ErrorCategory = ErrorCategoryResourceLimit
	}
	if len(result.ConstraintViolations) > 0 {
		metrics.ErrorCategory = ErrorCategoryConstraint
		metrics.ConstraintViolations = result.ConstraintViolations
	}
	metrics.Stdout = result.RunResult.Stdout
	metrics.Stderr = result.RunResult.Stderr
	metrics.ExpectedStdout = r.spec.ExpectedOut
	metrics.Code = result.Code
}

// verifyRepairSignal decides whether an ai-check report earns a repair turn.
// Only a genuine counterexample does: Z3 found an input that violates the
// contract, and the hint feeds that input back to the model. An INCONCLUSIVE
// obligation (a sat under bounded recursion unrolling) deliberately does not —
// its model may rest on an invented frontier value, so "fix your logic using
// these inputs" would coach the model to break correct code.
// M-VERIFY-BOUNDED-UNROLLING-FALSE-COUNTEREXAMPLE.
func verifyRepairSignal(result *AICheckResult, rawJSON string) (ErrCode, *RepairHint, string) {
	if result == nil || result.Verify.Counterexample == 0 {
		return "", nil, ""
	}
	return VERIFY_COUNTEREXAMPLE, FormatZ3RepairHint(rawJSON), rawJSON
}

// standardRunCost prices a standard-mode row by its three input buckets: fresh
// input, cache reads and cache writes, each at the model's declared rate.
// RunMetrics.InputTokens is cache-INCLUSIVE (see FreshTokens), so the fresh part
// is what remains after both cache buckets.
//
// Until 2026-12-03 this charged every input token at the uncached list rate, as
// a "conservative ceiling that never understates" (Mark, 2026-09-05). It did
// understate: Anthropic's Generate dropped its cache buckets, so a cached
// teaching prompt and its 1.25x cache write cost $0. Mark ruled on 2026-12-03
// to price caching as billed. Pricing.Cost still charges the FULL input rate
// for any cache bucket whose rate the registry does not declare, so a model
// without declared cache prices stays at the old ceiling.
func standardRunCost(m *RunMetrics) float64 {
	fresh := m.InputTokens - m.CacheReadInputTokens - m.CacheCreationInputTokens
	if fresh < 0 {
		// A producer reported fresh-only input with separate cache buckets.
		// Treat the three as disjoint so no token goes unpriced.
		fresh = m.InputTokens
	}
	return CalculateCostWithCache(m.Model, fresh, m.OutputTokens+m.ReasonTokens, m.CacheReadInputTokens, m.CacheCreationInputTokens)
}
