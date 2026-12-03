// Package codex provides an Executor implementation for OpenAI Codex CLI.
//
// Codex CLI emits a different NDJSON schema than Claude/Gemini: events are
// flat records with top-level "type":"message", "text", and "tokens_used"
// fields (see internal/executor/codex_compat_test.go for the compatibility
// analysis). A dedicated parser is required.
package codex

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/executor"
	"github.com/sunholo-data/ailang/internal/strutil"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var codexTracer = telemetry.Tracer("executor.codex")

// CodexExecutor executes tasks using OpenAI Codex CLI.
type CodexExecutor struct {
	codexPath      string
	model          string
	timeoutSeconds int
}

// New creates a new CodexExecutor.
func New(cfg *executor.Config) (*CodexExecutor, error) {
	codexPath := cfg.CodexPath
	if codexPath == "" {
		codexPath = "codex"
	}

	model := cfg.CodexModel
	// M-MODEL-REGISTRY-SINGLE-SOURCE M6 (D2(a)): NO DEFAULT. An empty model is
	// permitted HERE because the coordinator constructs an executor before it
	// knows the task, then supplies Task.Model per task. The fail-loud lives at
	// the point of USE (getModel) rather than construction — checking here would
	// reject the normal path where the model arrives with the task.

	// NOTE: constructing an executor deliberately does NOT materialise a
	// credential. Writing ~/.codex/auth.json is a deployment action, not a
	// library side effect — see InstallSubscriptionAuth, called from the cloud
	// job entry point.

	return &CodexExecutor{
		codexPath:      codexPath,
		model:          model,
		timeoutSeconds: cfg.TimeoutSeconds,
	}, nil
}

// Name returns the executor identifier.
func (e *CodexExecutor) Name() string {
	return "codex"
}

// Execute runs a task and returns the result.
func (e *CodexExecutor) Execute(ctx context.Context, task *executor.Task) (*executor.Result, error) {
	if err := e.requireModel(task); err != nil {
		return nil, err
	}
	return e.ExecuteStreaming(ctx, task, &executor.NoOpEventHandler{})
}

// ExecuteStreaming runs a task with real-time event callbacks, parsing the
// Codex NDJSON stream into normalized executor events.
func (e *CodexExecutor) ExecuteStreaming(ctx context.Context, task *executor.Task, handler executor.EventHandler) (out *executor.Result, outErr error) {
	defer func() { bankNativeSession(out) }()
	if err := e.requireModel(task); err != nil {
		return nil, err
	}
	ctx, span := telemetry.StartSpan(ctx, codexTracer, "codex.execute",
		trace.WithAttributes(
			attribute.String("executor.name", "codex"),
			attribute.String("executor.model", e.getModel(task)),
			attribute.String("task.workspace", task.Workspace),
			attribute.String("task.directive", strutil.Truncate(task.Directive, 500)),
		),
	)
	defer span.End()

	if ctxHandler, ok := handler.(executor.ContextAwareHandler); ok {
		ctxHandler.SetContext(ctx)
	}

	ourTaskID := task.ID
	if ourTaskID == "" {
		ourTaskID = uuid.New().String()
	}
	span.SetAttributes(attribute.String("exec.task_id", ourTaskID))

	sessionID := ourTaskID

	directive := task.Directive
	if task.SystemPrompt != "" {
		directive = task.SystemPrompt + "\n\n" + task.Directive
	}

	// Codex CLI non-interactive exec mode with JSON streaming.
	// Reference: https://developers.openai.com/codex/cli/
	// Flags confirmed against M2 research:
	//   exec                          non-interactive subcommand
	//   --json                        NDJSON output on stdout
	//   --skip-git-repo-check         allow non-git workspaces
	//   --model <name>                model selection
	// and the sandbox from the task's tool policy (permissions.go): the bypass
	// flag for nil, --sandbox read-only for a read-only allowlist, refused
	// otherwise. The daemon path below takes the same decision.
	perms, err := resolveCodexPermissions(task.AllowedTools)
	if err != nil {
		return nil, err
	}
	defer func() {
		if out != nil {
			out.ToolPolicy = perms.toolPolicy()
		}
	}()
	args, err := buildCodexArgs(task, e.getModel(task))
	if err != nil {
		return nil, err
	}

	codexPath := e.codexPath

	cmd := exec.CommandContext(ctx, codexPath, args...)
	configureProcessTree(cmd)
	if task.Workspace != "" {
		cmd.Dir = task.Workspace
	}

	if os.Getenv("DEBUG_AGENT") != "" {
		fmt.Fprintf(os.Stderr, "[DEBUG_CODEX] Command: %s exec --json --model %s\n", codexPath, e.getModel(task))
		fmt.Fprintf(os.Stderr, "[DEBUG_CODEX] Workspace: %s\n", task.Workspace)
	}

	env, err := executor.BuildEnvironment(executor.EnvironmentOptions{
		Task:        task,
		SessionID:   sessionID,
		Executor:    "codex",
		Model:       e.getModel(task),
		Context:     ctx,
		GCPProject:  task.GCPProject,
		GCPLocation: task.GCPLocation,
	})
	if err != nil {
		return nil, err
	}
	// D6: bank the child env's NAME set on every result shape.
	envNames := executor.EnvNamesDigest(env)
	defer func() {
		if out != nil {
			out.EnvNamesDigest = envNames
		}
	}()
	cmd.Env = env

	var stdout io.ReadCloser
	var stderr io.Reader
	start := cmd.Start
	wait, stop, finishNative := nativeProcessLifecycle(cmd)
	if config.CodexRuntime() == "daemon" {
		var cancel context.CancelFunc
		stdout, start, wait, cancel, err = daemonExecution(ctx, codexPath, task, e.getModel(task), directive, env)
		if err != nil {
			return nil, err
		}
		stop = cancel
		defer cancel()
		defer func() {
			if err := stdout.Close(); errors.Is(err, ErrProcessTerminationUnconfirmed) {
				out = nil
				outErr = err
			}
		}()
		stderr = strings.NewReader("")
	} else {
		if runtime := config.CodexRuntime(); runtime != "" && runtime != "cli" {
			return nil, fmt.Errorf("unsupported AILANG_CODEX_RUNTIME %q", runtime)
		}
		// The prompt goes on stdin, never argv (buildCodexArgs ends with "-").
		cmd.Stdin = strings.NewReader(directive)
		stdout, err = cmd.StdoutPipe()
		if err != nil {
			return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
		}
		stderr, err = cmd.StderrPipe()
		if err != nil {
			return nil, fmt.Errorf("failed to create stderr pipe: %w", err)
		}
	}

	startTime := time.Now()
	if err := start(); err != nil {
		return nil, fmt.Errorf("failed to start codex: %w", err)
	}

	if config.CodexRuntime() != "daemon" {
		defer func() {
			if err := finishNative(); err != nil {
				out = nil
				outErr = err
			}
		}()
	}

	timeout := task.Timeout
	if timeout == 0 {
		timeout = time.Duration(e.timeoutSeconds) * time.Second
	}
	idleTimeout := task.IdleTimeout
	if idleTimeout == 0 {
		idleTimeout = 3 * time.Minute
	}
	ttftTimeout := task.TTFTTimeout
	if ttftTimeout == 0 {
		ttftTimeout = 30 * time.Second
	}

	hardTimer := time.NewTimer(timeout)
	defer hardTimer.Stop()
	ttftTimer := time.NewTimer(ttftTimeout)
	defer ttftTimer.Stop()
	idleCheck := time.NewTimer(idleTimeout)
	idleCheck.Stop() // paused until first event arrives
	defer idleCheck.Stop()

	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	var firstEventSeen atomic.Bool
	done := make(chan error, 1)
	var transcriptBuf strings.Builder
	var rawEvents []map[string]any
	var turnNum int
	var toolCallCount int
	// completedTurns counts turn.completed events, for codexModelTurns.
	var completedTurns int
	var inputTokens, outputTokens, cachedInputTokens int
	var turnSpan trace.Span
	var stderrBuf strings.Builder
	sawResult := false
	// turnOpen: a turn.started with no turn.completed yet. A codex that exits 0
	// with a turn still open, and no turn.failed/error event, was stopped from
	// outside: SIGTERMed, both the node wrapper and the native binary exit 0
	// (measured 2026-10-28), so Wait cannot see the signal and this is its only
	// trace. Before this, the run was GRADED on its partial solution and banked
	// as compile_error.
	turnOpen, sawTurnFailure := false, false

	// M-EVAL-COST-AND-SPEED-BUDGETS: speed + cost-kill instrumentation.
	// Codex emits cumulative input/output tokens (old format: per-message;
	// new format: at turn.completed). We compute deltas to feed Budget.Add()
	// incrementally. costKilled signals breach and triggers an early kill.
	var firstAttemptMs int64 = -1
	var firstStreamEventAt time.Time
	var costKilled bool
	// The WORK gate (M-EVAL-OS-LONGITUDINAL Phase 1, extended to codex 2026-07-31).
	// A dollar budget buys work in inverse proportion to model price, so it cannot
	// give two models an equal number of iterations. On subscription lanes — codex
	// with auth_mode chatgpt — there is no spend to control at all, and this is the
	// only gate that means anything.
	var thrashKilled bool
	var thrashKilledAtTokens int
	var prevBudgetIn, prevBudgetOut int

	go func() {
		// executor.LineReader, not bufio.Scanner. A Scanner's token cap turns a
		// single long line into a FAILED TASK: four sprint-planner runs died on
		// 2026-09-14 with "stdout scanner error: bufio.Scanner: token too long",
		// after the agent had already done the work. A long line is one event we
		// cannot parse, not a broken run — LineReader truncates and continues,
		// and counts what it cut so the loss is reportable.
		stdoutScanner := executor.NewLineReader(stdout)
		stderrScanner := executor.NewLineReader(stderr)

		go func() {
			for stderrScanner.Scan() {
				line := stderrScanner.Text()
				stderrBuf.WriteString(line + "\n")
				if os.Getenv("DEBUG_AGENT") != "" {
					fmt.Fprintf(os.Stderr, "[CODEX_STDERR] %s\n", line)
				}
			}
		}()

		for stdoutScanner.Scan() {
			line := strings.TrimSpace(stdoutScanner.Text())
			if line == "" {
				continue
			}
			lastActivity.Store(time.Now().UnixNano())
			if !firstEventSeen.Swap(true) {
				ttftTimer.Stop()
				idleCheck.Reset(idleTimeout)
			}

			if os.Getenv("DEBUG_AGENT") != "" {
				fmt.Fprintf(os.Stderr, "[DEBUG_CODEX_RAW] %s\n", line)
			}

			ev, err := parseCodexEvent([]byte(line))
			if err != nil {
				// Non-JSON preamble lines are possible; skip silently unless debugging.
				if os.Getenv("DEBUG_AGENT") != "" {
					fmt.Fprintf(os.Stderr, "[DEBUG_CODEX] skip non-JSON line: %v\n", err)
				}
				continue
			}
			rawEvents = append(rawEvents, ev.Raw)

			switch ev.Type {
			// ── New format (codex CLI v0.1+): thread/item stream ──────────────────
			case "thread.started":
				if ev.ThreadID != "" {
					sessionID = ev.ThreadID
					span.SetAttributes(attribute.String("exec.codex_session_id", ev.ThreadID))
				}

			case "turn.failed", "error":
				sawTurnFailure = true

			case "turn.started":
				turnOpen = true
				turnNum++
				if firstStreamEventAt.IsZero() {
					firstStreamEventAt = time.Now()
				}
				turnSpan = startTurn(ctx, turnNum, sessionID, &turnSpan, &transcriptBuf, handler)

			case "item.completed":
				if ev.Item != nil {
					switch ev.Item.Type {
					case "file_change", "command_execution":
						// Each completed file write or shell command = one tool call.
						toolCallCount++
						toolLabel := ev.Item.Type
						if ev.Item.Command != "" {
							toolLabel = ev.Item.Command
						}
						handler.OnToolUse(toolLabel, "")
						transcriptBuf.WriteString(fmt.Sprintf("[TOOL] %s\n", toolLabel))
						// M-EVAL-COST-AND-SPEED-BUDGETS: first file_change = first solution attempt.
						if firstAttemptMs < 0 && ev.Item.Type == "file_change" {
							firstAttemptMs = time.Since(startTime).Milliseconds()
						}
					case "agent_message":
						if ev.Item.Text != "" {
							handler.OnText(ev.Item.Text)
							transcriptBuf.WriteString(ev.Item.Text)
							// M-EVAL-COST-AND-SPEED-BUDGETS: fallback first-attempt
							// signal when no file_change has occurred yet.
							if firstAttemptMs < 0 {
								firstAttemptMs = time.Since(startTime).Milliseconds()
							}
						}
					}
				}

			case "turn.completed":
				turnOpen = false
				completedTurns++
				// New format reports token usage on turn.completed.
				if ev.Usage != nil {
					if ev.Usage.InputTokens > inputTokens {
						inputTokens = ev.Usage.InputTokens
					}
					if ev.Usage.OutputTokens > outputTokens {
						outputTokens = ev.Usage.OutputTokens
					}
					if ev.Usage.CachedInputTokens > cachedInputTokens {
						cachedInputTokens = ev.Usage.CachedInputTokens
					}
					// M-EVAL-COST-AND-SPEED-BUDGETS: per-turn cumulative→delta.
					if task.Budget != nil {
						deltaIn := inputTokens - prevBudgetIn
						deltaOut := outputTokens - prevBudgetOut
						if deltaIn < 0 {
							deltaIn = 0
						}
						if deltaOut < 0 {
							deltaOut = 0
						}
						prevBudgetIn = inputTokens
						prevBudgetOut = outputTokens
						if deltaIn > 0 || deltaOut > 0 {
							if _, exceeded := task.Budget.Add(deltaIn, deltaOut); exceeded {
								costKilled = true
								stop()
							}
						}
						// Whole-input already; see splitCodexInputTokens' doc for why this
						// must NOT gain a cache term.
						if task.MaxTokensPerBench > 0 && !thrashKilled &&
							inputTokens+outputTokens > task.MaxTokensPerBench {
							thrashKilled = true
							thrashKilledAtTokens = inputTokens + outputTokens
							stop()
						}
					}
				}
				// New format has no separate "result" event — turn.completed
				// is the terminal signal that the session produced output.
				sawResult = true
				handler.OnTurnEnd(turnNum)
				if turnSpan != nil {
					turnSpan.End()
					turnSpan = nil
				}

			// ── Old format (pre-v0.1): flat message/tool_use stream ───────────────
			case "session", "session_start", "init":
				if ev.SessionID != "" {
					sessionID = ev.SessionID
					span.SetAttributes(attribute.String("exec.codex_session_id", ev.SessionID))
				}
				if turnNum == 0 {
					turnNum++
					turnSpan = startTurn(ctx, turnNum, sessionID, &turnSpan, &transcriptBuf, handler)
				}

			case "message":
				if firstStreamEventAt.IsZero() {
					firstStreamEventAt = time.Now()
				}
				if turnNum == 0 {
					turnNum = 1
					turnSpan = startTurn(ctx, turnNum, sessionID, &turnSpan, &transcriptBuf, handler)
				}
				if ev.TurnNumber > turnNum {
					turnNum = ev.TurnNumber
					turnSpan = startTurn(ctx, turnNum, sessionID, &turnSpan, &transcriptBuf, handler)
				}
				if ev.Text != "" {
					handler.OnText(ev.Text)
					transcriptBuf.WriteString(ev.Text)
					// M-EVAL-COST-AND-SPEED-BUDGETS: first non-empty assistant text
					// = first solution attempt (old format has no separate file_change event).
					if firstAttemptMs < 0 {
						firstAttemptMs = time.Since(startTime).Milliseconds()
					}
				}
				// Old format: cumulative tokens_used per message.
				if ev.Tokens.Input > inputTokens {
					inputTokens = ev.Tokens.Input
				}
				if ev.Tokens.Output > outputTokens {
					outputTokens = ev.Tokens.Output
				}
				// M-EVAL-COST-AND-SPEED-BUDGETS: cumulative→delta tally.
				if task.Budget != nil {
					deltaIn := inputTokens - prevBudgetIn
					deltaOut := outputTokens - prevBudgetOut
					if deltaIn < 0 {
						deltaIn = 0
					}
					if deltaOut < 0 {
						deltaOut = 0
					}
					prevBudgetIn = inputTokens
					prevBudgetOut = outputTokens
					if deltaIn > 0 || deltaOut > 0 {
						if _, exceeded := task.Budget.Add(deltaIn, deltaOut); exceeded {
							costKilled = true
							stop()
						}
					}
					// Whole-input already — see splitCodexInputTokens' doc.
					if task.MaxTokensPerBench > 0 && !thrashKilled &&
						inputTokens+outputTokens > task.MaxTokensPerBench {
						thrashKilled = true
						thrashKilledAtTokens = inputTokens + outputTokens
						stop()
					}
				}

			case "tool_use", "tool_call":
				toolCallCount++
				handler.OnToolUse(ev.ToolName, string(ev.Parameters))
				transcriptBuf.WriteString(fmt.Sprintf("[TOOL] %s\n", ev.ToolName))

			case "tool_result":
				handler.OnToolResult(ev.ToolName, ev.Output)
				transcriptBuf.WriteString(fmt.Sprintf("[TOOL_RESULT] %s\n", ev.Output))

			case "result", "turn_complete", "message_stop":
				if ev.Tokens.Input > 0 || ev.Tokens.Output > 0 {
					if ev.Tokens.Input > inputTokens {
						inputTokens = ev.Tokens.Input
					}
					if ev.Tokens.Output > outputTokens {
						outputTokens = ev.Tokens.Output
					}
				}
				// M-EVAL-COST-AND-SPEED-BUDGETS: residual tally at terminal event.
				if task.Budget != nil {
					deltaIn := inputTokens - prevBudgetIn
					deltaOut := outputTokens - prevBudgetOut
					if deltaIn < 0 {
						deltaIn = 0
					}
					if deltaOut < 0 {
						deltaOut = 0
					}
					prevBudgetIn = inputTokens
					prevBudgetOut = outputTokens
					if deltaIn > 0 || deltaOut > 0 {
						_, _ = task.Budget.Add(deltaIn, deltaOut)
					}
				}
				sawResult = true
				handler.OnTurnEnd(turnNum)
				if turnSpan != nil {
					turnSpan.End()
					turnSpan = nil
				}

			default:
				if os.Getenv("DEBUG_AGENT") != "" && ev.Type != "" {
					fmt.Fprintf(os.Stderr, "[DEBUG_CODEX] unknown event type: %q\n", ev.Type)
				}
			}
		}

		if turnSpan != nil {
			turnSpan.End()
		}

		// Err() is now a GENUINE read error only — never a length one.
		if err := stdoutScanner.Err(); err != nil {
			done <- fmt.Errorf("stdout read error: %w", err)
			return
		}
		if n := stdoutScanner.Truncations; n > 0 {
			// Not fatal, never silent: a caller seeing a parse gap must be able
			// to learn that output was cut rather than malformed.
			fmt.Fprintf(os.Stderr, "[CODEX] %d output line(s) exceeded %d bytes and were truncated\n",
				n, executor.MaxLineBytes)
		}
		done <- wait()
	}()

	for {
		select {
		case <-hardTimer.C:
			stop()
			timeoutErr := fmt.Errorf("timeout after %v (hard ceiling)", timeout)
			handler.OnError(timeoutErr)
			span.RecordError(timeoutErr)
			span.SetStatus(codes.Error, "timeout (hard ceiling)")
			span.SetAttributes(
				attribute.Int("task.turns", turnNum),
				attribute.Bool("task.success", false),
			)
			freshInput, cachedInput := splitCodexInputTokens(inputTokens, cachedInputTokens)
			return &executor.Result{
				Success:              false,
				Error:                timeoutErr.Error(),
				FinishReason:         executor.FinishTimeout,
				DurationMS:           int(time.Since(startTime).Milliseconds()),
				NumTurns:             codexModelTurns(turnNum, toolCallCount, completedTurns),
				ToolCallCount:        toolCallCount,
				SessionID:            sessionID,
				Transcript:           transcriptBuf.String(),
				ProviderData:         providerData(rawEvents),
				InputTokens:          freshInput,
				OutputTokens:         outputTokens,
				CacheReadInputTokens: cachedInput,
				CostKilledAt:         task.Budget.KilledAt(),
				ThrashKilledAt:       thrashKilledAtTokens,
				FirstAttemptMs:       firstAttemptMs,
				SuccessAtMs:          -1,
			}, nil

		case <-ttftTimer.C:
			stop()
			ttftErr := fmt.Errorf("codex produced no output within %v (prefill timeout)", ttftTimeout)
			handler.OnError(ttftErr)
			span.RecordError(ttftErr)
			span.SetStatus(codes.Error, "ttft timeout")
			span.SetAttributes(
				attribute.Int("task.turns", turnNum),
				attribute.Bool("task.success", false),
			)
			return &executor.Result{
				Success:        false,
				Error:          ttftErr.Error(),
				FinishReason:   executor.FinishTimeout,
				DurationMS:     int(time.Since(startTime).Milliseconds()),
				NumTurns:       codexModelTurns(turnNum, toolCallCount, completedTurns),
				ToolCallCount:  toolCallCount,
				SessionID:      sessionID,
				Transcript:     transcriptBuf.String(),
				ProviderData:   providerData(rawEvents),
				FirstAttemptMs: -1,
				SuccessAtMs:    -1,
			}, nil

		case <-idleCheck.C:
			last := time.Unix(0, lastActivity.Load())
			idle := time.Since(last)
			if idle >= idleTimeout {
				stop()
				idleErr := fmt.Errorf("codex idle for %v mid-generation (no output)", idle.Round(time.Second))
				handler.OnError(idleErr)
				span.RecordError(idleErr)
				span.SetStatus(codes.Error, "generation idle timeout")
				span.SetAttributes(
					attribute.Int("task.turns", turnNum),
					attribute.Bool("task.success", false),
				)
				freshInput, cachedInput := splitCodexInputTokens(inputTokens, cachedInputTokens)
				return &executor.Result{
					Success:              false,
					Error:                idleErr.Error(),
					FinishReason:         executor.FinishTimeout,
					DurationMS:           int(time.Since(startTime).Milliseconds()),
					NumTurns:             codexModelTurns(turnNum, toolCallCount, completedTurns),
					ToolCallCount:        toolCallCount,
					SessionID:            sessionID,
					Transcript:           transcriptBuf.String(),
					ProviderData:         providerData(rawEvents),
					InputTokens:          freshInput,
					OutputTokens:         outputTokens,
					CacheReadInputTokens: cachedInput,
					CostKilledAt:         task.Budget.KilledAt(),
					ThrashKilledAt:       thrashKilledAtTokens,
					FirstAttemptMs:       firstAttemptMs,
					SuccessAtMs:          -1,
				}, nil
			}
			idleCheck.Reset(idleTimeout - idle)

		case err := <-done:
			duration := time.Since(startTime)

			// M-EVAL-COST-AND-SPEED-BUDGETS: speed metric.
			var tokensPerSec float64
			if !firstStreamEventAt.IsZero() && outputTokens > 0 {
				if gen := time.Since(firstStreamEventAt).Seconds(); gen > 0 {
					tokensPerSec = float64(outputTokens) / gen
				}
			}

			if err != nil {
				handler.OnError(err)
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
				span.SetAttributes(
					attribute.Int("task.turns", turnNum),
					attribute.Bool("task.success", false),
				)
				errMsg := err.Error()
				if stderrContent := stderrBuf.String(); stderrContent != "" {
					errMsg = fmt.Sprintf("%s\nstderr: %s", errMsg, stderrContent)
				}
				// Terminal precedence: a cost kill outranks the generic exit
				// error, because CategorizeAgentError trusts FinishReason
				// over the Error string.
				finishReason := executor.FinishError
				// A SIGTERM death the harness did not send (it only ever SIGKILLs).
				if executor.IsExternalTermination(err) {
					finishReason = executor.FinishExternalKill
					errMsg = "external kill: terminated by a signal the harness did not send — " + errMsg
				}
				if costKilled {
					errMsg = fmt.Sprintf("cost budget exceeded ($%.4f) — %s", task.Budget.KilledAt(), errMsg)
					finishReason = executor.FinishCostExhausted
				}
				// The token gate outranks the cost gate: on a subscription lane the
				// dollar figure is notional, so "thrash_aborted" is the truthful
				// reason a run was stopped for doing too much work.
				if thrashKilled {
					errMsg = fmt.Sprintf("thrash abort: cumulative tokens %d exceeded MaxTokensPerBench=%d — %s",
						thrashKilledAtTokens, task.MaxTokensPerBench, errMsg)
					finishReason = executor.FinishThrashAborted
				}
				freshInput, cachedInput := splitCodexInputTokens(inputTokens, cachedInputTokens)
				return &executor.Result{
					Success:              false,
					Error:                errMsg,
					FinishReason:         finishReason,
					DurationMS:           int(duration.Milliseconds()),
					NumTurns:             codexModelTurns(turnNum, toolCallCount, completedTurns),
					ToolCallCount:        toolCallCount,
					SessionID:            sessionID,
					Transcript:           transcriptBuf.String(),
					ProviderData:         providerData(rawEvents),
					InputTokens:          freshInput,
					OutputTokens:         outputTokens,
					CacheReadInputTokens: cachedInput,
					CostKilledAt:         task.Budget.KilledAt(),
					ThrashKilledAt:       thrashKilledAtTokens,
					FirstAttemptMs:       firstAttemptMs,
					SuccessAtMs:          -1,
					TokensPerSec:         tokensPerSec,
				}, nil
			}

			freshInput, cachedInput := splitCodexInputTokens(inputTokens, cachedInputTokens)
			// Bill the model that actually ran, not codex's default. The harness
			// supplies per-model rates via Task.Pricing; CostModel() is the
			// fallback for callers that don't (see executor.ResolveCostModel).
			cm := executor.ResolveCostModel(task, e.CostModel())
			cost := cm.CalculateCost(executor.TokenUsage{
				InputTokens:          freshInput,
				OutputTokens:         outputTokens,
				CacheReadInputTokens: cachedInput,
			})
			// A model the registry cannot price yields $0 from CalculateCost;
			// banking that as metered would be a fabricated free run. The
			// provenance says "unknown" instead (M-V1-SIMPLIFY-S4 M1).
			provenance := executor.ResolveCostProvenance(task, e.authLane())
			if cm.Unpriced {
				provenance = executor.CostProvenanceUnknown
			}
			success := sawResult
			// The codex CLI's --json stream carries NO model-level stop reason
			// (see the schema note on codexEvent), so "stop" here asserts only
			// what this executor can actually observe: a terminal event
			// arrived and the process exited cleanly. A codex run that refused
			// the task, tripped a content filter, or truncated at the token cap
			// is indistinguishable from a clean finish at this layer.
			finishReason := executor.FinishStop
			var errMsg string
			if !success {
				finishReason = executor.FinishError
			}
			if turnOpen && !sawTurnFailure {
				// Clean exit mid-turn: the trace a SIGTERM leaves (see turnOpen).
				// Error is set so the eval harness banks the run instead of grading
				// a half-written solution.
				success = false
				finishReason = executor.FinishExternalKill
				errMsg = "external kill: codex exited 0 mid-turn (turn.started, no turn.completed or turn.failed) — the trace a SIGTERM leaves"
			}
			if costKilled {
				success = false
				finishReason = executor.FinishCostExhausted
			}
			if thrashKilled {
				success = false
				finishReason = executor.FinishThrashAborted
			}
			if finishReason != executor.FinishExternalKill {
				errMsg = ""
			}

			span.SetAttributes(
				attribute.Int("task.turns", turnNum),
				attribute.Bool("task.success", success),
				attribute.Int("task.duration_ms", int(duration.Milliseconds())),
				attribute.Int64("task.tokens_in", int64(inputTokens)),
				attribute.Int64("task.tokens_out", int64(outputTokens)),
				attribute.Float64("task.cost_usd", cost),
			)
			if !success {
				span.SetStatus(codes.Error, "task failed")
			} else {
				span.SetStatus(codes.Ok, "task completed successfully")
			}

			return &executor.Result{
				Success:              success,
				Error:                errMsg,
				FinishReason:         finishReason,
				Output:               transcriptBuf.String(),
				DurationMS:           int(duration.Milliseconds()),
				NumTurns:             codexModelTurns(turnNum, toolCallCount, completedTurns),
				ToolCallCount:        toolCallCount,
				CostUSD:              cost,
				CostProvenance:       provenance,
				InputTokens:          freshInput,
				OutputTokens:         outputTokens,
				CacheReadInputTokens: cachedInput,
				SessionID:            sessionID,
				Transcript:           transcriptBuf.String(),
				ProviderData:         providerData(rawEvents),
				CostKilledAt:         task.Budget.KilledAt(),
				ThrashKilledAt:       thrashKilledAtTokens,
				FirstAttemptMs:       firstAttemptMs,
				SuccessAtMs:          -1,
				TokensPerSec:         tokensPerSec,
			}, nil
		}
	}
}

// codexModelTurns reports turns on the same scale as the claude and agy
// executors: one per model response, i.e. each tool call plus the final reply
// of each completed codex turn. Codex's own "turn" is the whole `codex exec`
// session, so before 2026-12-03 every codex row banked agent_turns=1 however
// many tool calls it made, and the dashboard's turns column made codex models
// look like single-shot solvers next to claude (measured: claude-haiku-5-5
// banks turns = tool calls + 1 on 42/42 runs). Parallel tool calls in one
// response count once each, which claude does not; that is the residual gap.
// The old flat format (no turn.started) keeps its own per-message turn count.
func codexModelTurns(turnNum, toolCalls, completedTurns int) int {
	if t := toolCalls + completedTurns; t > turnNum {
		return t
	}
	return turnNum
}
