package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/coordinator"
	"github.com/sunholo-data/ailang/internal/executor"
	"github.com/sunholo-data/ailang/internal/pubsub"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"github.com/sunholo-data/ailang/internal/websocket"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// runExecutor uses the unified executor infrastructure (same as local coordinator).
// Instead of shelling out to raw CLI commands, it uses executor.GlobalFactory() to get
// the registered executor and calls ExecuteStreaming() — giving us stream-JSON parsing,
// token extraction, OTEL spans, session tracking, and a full executor.Result.
func runExecutor(ctx context.Context, workDir, provider, directive, taskID, pluginDir, model, timeoutStr, repoURL string) (*executor.Result, error) {
	return runExecutorWith(ctx, workDir, provider, directive, taskID, pluginDir, model, timeoutStr, repoURL, nil)
}

// runExecutorWith is runExecutor with a hook that adjusts the task after it is
// built: the resumed handoff-notes turn (coordinator_cloud_handoff.go) runs
// with the same credentials, policy and cost guard as the run it follows.
func runExecutorWith(ctx context.Context, workDir, provider, directive, taskID, pluginDir, model, timeoutStr, repoURL string, adjust func(*executor.Task)) (*executor.Result, error) {
	// M-CLOUD-PROGRESS-TRACKING M4: Extract trace context from env (injected by dispatcher).
	// This links Cloud Run Job spans to the coordinator's dispatch span in Cloud Trace.
	ctx = telemetry.ExtractTraceContext(ctx)
	tracer := telemetry.Tracer("cloud_job")
	ctx, span := tracer.Start(ctx, "cloud_job.execute",
		trace.WithAttributes(
			attribute.String("task.id", taskID),
			attribute.String("provider", provider),
			attribute.String("agent.id", config.AgentID()),
		),
	)
	defer span.End()

	// Get executor from global factory (same as local coordinator's provider_executor.go)
	exec, err := executor.GlobalFactory().GetExecutor(provider)
	if err != nil {
		return nil, fmt.Errorf("get %s executor: %w", provider, err)
	}

	// Parse timeout from agent config (M-CLOUD-OAUTH)
	timeout, err := time.ParseDuration(timeoutStr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "execute-job: invalid timeout %q, using 30m default: %v\n", timeoutStr, err)
		timeout = 30 * time.Minute
	}

	// Build executor task (matches local coordinator's ExecutorProvider.Execute)
	task := &executor.Task{
		ID:        taskID,
		Directive: directive,
		Workspace: workDir,
		Model:     model,   // From AILANG_MODEL env var (agent config) — empty means executor default
		Timeout:   timeout, // From AILANG_TIMEOUT env var — overrides executor default (5m)
		// From AILANG_IDLE_TIMEOUT. Zero leaves the executor's own 3m default,
		// which is what EVERY cloud task silently used until 2026-09-22.
		IdleTimeout: resolveIdleTimeout(config.IdleTimeout()),
		Metadata:    make(map[string]string),
		ExtraEnv:    make(map[string]string),
	}
	// workspace-trust per-repo injection (M-DX-PI-HARNESS): the container's pi
	// runs headless against a fresh clone with a fresh HOME, so pi's project-trust
	// gate would silently drop the repo's .agents/skills/ and .pi/ resources. The
	// global workspace-trust extension trusts checkouts whose git origin matches
	// this pattern — the task's own repo, sourced from the job spec (machine-owned
	// dispatcher config; the repo never supplies its own trust input).
	if repoURL != "" {
		task.ExtraEnv["PI_WORKSPACE_TRUST_REMOTES"] = repoURL
	}
	if pluginDir != "" {
		task.PluginDirs = []string{pluginDir}
	}
	// M-AGENT-AILANG-ONLY-EXECUTION: the tool lane and its program policy,
	// delivered by the dispatcher as env (content, not a path). Same shape as
	// the resident's boot.sh: materialised read-only OUTSIDE the workspace, so
	// pi's write tool cannot rewrite it and — with no bash — nothing can chmod
	// it back (D4). An unknown profile fails the job before any model call.
	if profile := config.ToolPolicy(); profile != "" {
		tools, perr := executor.ProfileTools(profile)
		if perr != nil {
			return nil, fmt.Errorf("execute-job: %w", perr)
		}
		task.AllowedTools = tools
	}
	// M-EXECUTOR-ENV-HARDENING D2: this process pushes; the child may get a
	// credential file scoped to the task's repository, never GITHUB_TOKEN.
	credCleanup, cerr := childGitCredential(task, repoURL)
	if cerr != nil {
		return nil, fmt.Errorf("execute-job: %w", cerr)
	}
	defer credCleanup()
	deliverShiftFacts(exec, task, config.ShiftFacts())
	if adjust != nil {
		adjust(task)
	}

	if policyPath, perr := executor.MaterializeAgentPolicy(config.AgentPolicyTOML(), workDir); perr != nil {
		return nil, fmt.Errorf("execute-job: %w", perr)
	} else if policyPath != "" {
		// BuildEnvironment exports it to the agent as AILANG_AGENT_POLICY.
		task.PolicyPath = policyPath
		fmt.Printf("execute-job: program policy materialised at %s (read-only)\n", policyPath)
	}

	// Create PubSubBroadcaster for live progress streaming (M-CLOUD-PROGRESS-TRACKING).
	// Reuses the same GCP project/prefix env vars as the completion publisher.
	var broadcaster *coordinator.PubSubBroadcaster
	evtProjectID, _ := config.CloudProject(ctx) // "" (no broadcaster) when unresolvable; the job already failed loud on it above
	evtPrefix := pubsub.TopicPrefixFromEnv()
	if evtProjectID != "" {
		evtClient, evtErr := pubsub.NewClient(ctx, evtProjectID, evtPrefix)
		if evtErr == nil {
			evtPublisher := pubsub.NewPublisher(evtClient)
			broadcaster = coordinator.NewPubSubBroadcaster(
				evtPublisher,
				workDir,
				log.New(os.Stderr, "[cloud-events] ", log.LstdFlags),
			)
			defer evtClient.Close()
			defer evtPublisher.Stop()
		}
	}

	// M-CLOUD-PROGRESS-TRACKING M3: Parse per-task cost budget from env var.
	var maxCostUSD float64
	if config.ClaudeCreditAccount() != "" {
		parsed, err := strconv.ParseFloat(config.MaxCostUSD(), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0.000001 || parsed > 2 {
			return nil, fmt.Errorf("credit budget blocked: invalid AILANG_MAX_COST_USD")
		}
	}
	if maxCostStr := config.MaxCostUSD(); maxCostStr != "" {
		if parsed, parseErr := fmt.Sscanf(maxCostStr, "%f", &maxCostUSD); parsed != 1 || parseErr != nil {
			fmt.Fprintf(os.Stderr, "execute-job: invalid AILANG_MAX_COST_USD=%q, ignoring\n", maxCostStr)
			maxCostUSD = 0
		}
	}

	// Create cancellable context for budget enforcement.
	execCtx, execCancel := context.WithCancel(ctx)
	defer execCancel()

	handler := &cloudEventHandler{
		taskID:      taskID,
		agentID:     config.AgentID(),
		workspace:   workDir,
		broadcaster: broadcaster,
		maxCostUSD:  maxCostUSD,
		cancel:      execCancel,
	}

	// Execute with streaming using CloudEventHandler for Cloud Logging + Pub/Sub visibility.
	result, err := exec.ExecuteStreaming(execCtx, task, handler)
	if err != nil {
		return nil, fmt.Errorf("%s execution failed: %w", provider, err)
	}

	// Check executor-reported failure (non-fatal error from CLI)
	if result != nil && !result.Success && result.Error != "" {
		return result, fmt.Errorf("%s task failed: %s", provider, result.Error)
	}

	return result, nil
}

// cloudEventHandler logs streaming events to stderr for Cloud Logging visibility
// AND broadcasts them to Pub/Sub for dashboard live progress (M-CLOUD-PROGRESS-TRACKING).
type cloudEventHandler struct {
	taskID      string
	agentID     string
	workspace   string
	broadcaster *coordinator.PubSubBroadcaster // nil if Pub/Sub not available

	// Rate limiting for text broadcasts (avoid flooding Pub/Sub)
	mu            sync.Mutex
	lastBroadcast time.Time

	// Turn tracking
	currentTurn int

	// Budget enforcement (M-CLOUD-PROGRESS-TRACKING M3)
	maxCostUSD float64
	cancel     context.CancelFunc
}

func (h *cloudEventHandler) OnTurnStart(turnNum int) {
	h.currentTurn = turnNum
	fmt.Fprintf(os.Stderr, "claude-stream: [turn %d] started\n", turnNum)
	h.broadcast(&websocket.TaskStreamEvent{
		TaskID:     h.taskID,
		StreamType: websocket.TaskStreamTurnStart,
		TurnNum:    turnNum,
		AgentID:    h.agentID,
		Workspace:  h.workspace,
	})
}

func (h *cloudEventHandler) OnText(text string) {
	// Log text snippets (truncated to avoid flooding logs)
	displayText := text
	if len(displayText) > 200 {
		displayText = displayText[:200] + "..."
	}
	trimmed := strings.TrimSpace(displayText)
	if trimmed != "" {
		fmt.Fprintf(os.Stderr, "claude-stream: %s\n", trimmed)
	}
	// Rate-limit text broadcasts to max 1 per 500ms
	h.mu.Lock()
	shouldBroadcast := time.Since(h.lastBroadcast) >= 500*time.Millisecond
	if shouldBroadcast {
		h.lastBroadcast = time.Now()
	}
	h.mu.Unlock()
	if shouldBroadcast && strings.TrimSpace(text) != "" {
		broadcastText := text
		if len(broadcastText) > 500 {
			broadcastText = broadcastText[:500] + "..."
		}
		h.broadcast(&websocket.TaskStreamEvent{
			TaskID:     h.taskID,
			StreamType: websocket.TaskStreamText,
			Text:       broadcastText,
			TurnNum:    h.currentTurn,
			AgentID:    h.agentID,
		})
	}
}

func (h *cloudEventHandler) OnToolUse(toolName string, input string) {
	summary := extractToolSummary(toolName, input)
	fmt.Fprintf(os.Stderr, "claude-stream: [tool] %s: %s\n", toolName, summary)
	h.broadcast(&websocket.TaskStreamEvent{
		TaskID:     h.taskID,
		StreamType: websocket.TaskStreamToolUse,
		ToolName:   toolName,
		ToolInput:  summary,
		TurnNum:    h.currentTurn,
		AgentID:    h.agentID,
	})
}

// extractToolSummary pulls the most diagnostic field from a tool's JSON input.
// For Bash: the command. For Write/Read: the file path. For Edit: old->new summary.
func extractToolSummary(toolName, input string) string {
	if input == "" || input == "{}" {
		return "(no input)"
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(input), &m); err != nil {
		// Not JSON — return truncated raw input
		if len(input) > 500 {
			return input[:500] + "..."
		}
		return input
	}
	switch toolName {
	case "Bash":
		if cmd, ok := m["command"].(string); ok {
			if len(cmd) > 500 {
				cmd = cmd[:500] + "..."
			}
			return cmd
		}
	case "Write":
		if fp, ok := m["file_path"].(string); ok {
			return fmt.Sprintf("→ %s", fp)
		}
	case "Read":
		if fp, ok := m["file_path"].(string); ok {
			return fp
		}
	case "Edit":
		fp, _ := m["file_path"].(string)
		old, _ := m["old_string"].(string)
		if len(old) > 100 {
			old = old[:100] + "..."
		}
		return fmt.Sprintf("%s (replacing %q)", fp, old)
	case "Glob":
		if pat, ok := m["pattern"].(string); ok {
			return pat
		}
	case "Grep":
		if pat, ok := m["pattern"].(string); ok {
			return fmt.Sprintf("/%s/", pat)
		}
	}
	// Fallback: truncated JSON
	if len(input) > 500 {
		return input[:500] + "..."
	}
	return input
}

func (h *cloudEventHandler) OnToolResult(toolName string, output string) {
	displayOutput := output
	if len(displayOutput) > 200 {
		displayOutput = displayOutput[:200] + "..."
	}
	fmt.Fprintf(os.Stderr, "claude-stream: [tool-result] %s: %s\n", toolName, displayOutput)
	broadcastOutput := output
	if len(broadcastOutput) > 500 {
		broadcastOutput = broadcastOutput[:500] + "..."
	}
	h.broadcast(&websocket.TaskStreamEvent{
		TaskID:     h.taskID,
		StreamType: websocket.TaskStreamToolResult,
		ToolName:   toolName,
		ToolOutput: broadcastOutput,
		TurnNum:    h.currentTurn,
		AgentID:    h.agentID,
	})
}

func (h *cloudEventHandler) OnTurnEnd(turnNum int) {
	fmt.Fprintf(os.Stderr, "claude-stream: [turn %d] ended\n", turnNum)
	h.broadcast(&websocket.TaskStreamEvent{
		TaskID:     h.taskID,
		StreamType: websocket.TaskStreamTurnEnd,
		TurnNum:    turnNum,
		AgentID:    h.agentID,
		Workspace:  h.workspace,
	})
}

func (h *cloudEventHandler) OnError(err error) {
	fmt.Fprintf(os.Stderr, "claude-stream: [error] %v\n", err)
	h.broadcast(&websocket.TaskStreamEvent{
		TaskID:     h.taskID,
		StreamType: websocket.TaskStreamError,
		ErrorMsg:   err.Error(),
		TurnNum:    h.currentTurn,
		AgentID:    h.agentID,
	})
}

// OnMetrics receives final execution metrics from the executor (cost, tokens, turns).
// Implements executor.MetricsHandler optional interface.
func (h *cloudEventHandler) OnMetrics(metrics executor.ExecutionMetrics) {
	fmt.Fprintf(os.Stderr, "claude-stream: [metrics] turns=%d, tokens=%d+%d, cost=$%.4f\n",
		metrics.NumTurns, metrics.InputTokens, metrics.OutputTokens, metrics.CostUSD)
	status := "completed"
	if !metrics.Success {
		status = "failed"
	}
	h.broadcast(&websocket.TaskStreamEvent{
		TaskID:      h.taskID,
		StreamType:  websocket.TaskStreamStatus,
		Status:      status,
		TurnNum:     metrics.NumTurns,
		TokensIn:    metrics.InputTokens,
		TokensOut:   metrics.OutputTokens,
		Cost:        metrics.CostUSD,
		DurationSec: metrics.DurationMS / 1000,
		AgentID:     h.agentID,
		Workspace:   h.workspace,
	})

	// M-CLOUD-PROGRESS-TRACKING M3: Check cost budget and abort if exceeded.
	if h.maxCostUSD > 0 && metrics.CostUSD > h.maxCostUSD {
		fmt.Fprintf(os.Stderr, "claude-stream: [BUDGET] cost $%.4f exceeds limit $%.4f — aborting\n",
			metrics.CostUSD, h.maxCostUSD)
		h.broadcast(&websocket.TaskStreamEvent{
			TaskID:     h.taskID,
			StreamType: websocket.TaskStreamError,
			ErrorMsg:   fmt.Sprintf("cost budget exceeded ($%.2f > $%.2f limit)", metrics.CostUSD, h.maxCostUSD),
			AgentID:    h.agentID,
		})
		if h.cancel != nil {
			h.cancel()
		}
	}
}

// broadcast sends an event to Pub/Sub if a broadcaster is configured.
// Fire-and-forget: failures are logged but don't affect execution.
func (h *cloudEventHandler) broadcast(event *websocket.TaskStreamEvent) {
	if h.broadcaster != nil {
		h.broadcaster.Broadcast(event)
	}
}

// resolveIdleTimeout turns AILANG_IDLE_TIMEOUT into a duration for executor.Task.
//
// Zero means "use the executor's default", so an unset or unusable value is
// returned as zero rather than guessed at. A malformed value is announced: it
// is an operator typo in the agent registry, and swallowing it would reproduce
// the exact failure this function exists to end — a declared idle_timeout that
// does not apply, diagnosed as the agent stalling.
func resolveIdleTimeout(raw string) time.Duration {
	if raw == "" {
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "execute-job: invalid %s %q, using executor default: %v\n", config.EnvIdleTimeout, raw, err)
		return 0
	}
	if d <= 0 {
		fmt.Fprintf(os.Stderr, "execute-job: %s %q is not positive, using executor default\n", config.EnvIdleTimeout, raw)
		return 0
	}
	return d
}

// childGitCredential gives the agent child a git credential for the task's
// own repository, by AILANG_CHILD_GIT_CREDENTIALS (M-COUNTING-HOUSE-DISCIPLINE
// D3):
//
//   - none (the default): nothing. This process clones, pushes and opens the
//     PR; its push is the only write path.
//   - read: a 0600 credential-store file outside the workspace, scoped by URL
//     to the repository, holding the READ-ONLY AILANG_CHILD_GIT_READ_TOKEN.
//     Without that token the dispatch is refused (ineligible_child_credential);
//     it never falls back to GITHUB_TOKEN, which can push.
//   - repo: the same file holding GITHUB_TOKEN. The rollback lever only.
//
// A non-https clone (an SSH deploy key) gets nothing in any mode. An unknown
// mode is an error, not a guess.
func childGitCredential(task *executor.Task, repoURL string) (func(), error) {
	// A shadow run's agent gets nothing it could push with.
	if shadowRun() {
		return noChildCredential, nil
	}
	mode, err := config.ChildGitCredentials()
	if err != nil {
		return noChildCredential, err
	}
	scopes := executor.GitCredentialScopes(repoURL)
	if mode == config.ChildGitCredentialsNone || len(scopes) == 0 {
		return noChildCredential, nil
	}
	token := config.GitHubToken()
	if mode == config.ChildGitCredentialsRead {
		token = config.ChildGitReadToken()
		if token == "" {
			return noChildCredential, &coordinator.IntentRefusal{
				Code:   "ineligible_child_credential",
				Detail: fmt.Sprintf("%s=read but %s is not set; the child is never given GITHUB_TOKEN instead", config.EnvChildGitCredentials, config.EnvChildGitReadToken),
			}
		}
	}
	if token == "" {
		return noChildCredential, nil
	}
	path, cleanup, err := executor.WriteGitCredentialFile(scopes, token)
	if err != nil {
		return noChildCredential, err
	}
	task.GitCredentialFile = path
	task.GitCredentialScopes = scopes
	return cleanup, nil
}

// envTokenCredentialHelper is the global git credential helper a cloud job
// installs (M-EXECUTOR-ENV-HARDENING E5). It answers with GITHUB_TOKEN from
// the CALLING process's environment and with nothing when that is unset, so
// git moves on to the next helper. ~/.gitconfig is shared with the agent
// child; a literal token there (the old helper) was one `git config --get`
// from the model. This process keeps GITHUB_TOKEN, so its own clone, push and
// ls-remote authenticate as before; the child's env has none, so the same
// helper yields nothing there (the child gets at most childGitCredential's
// repo-scoped file).
const envTokenCredentialHelper = `!f() { test -n "$GITHUB_TOKEN" || exit 0; echo username=x-access-token; printf 'password=%s\n' "$(printf %s "$GITHUB_TOKEN" | tr -d '\r\n')"; }; f`

// noChildCredential is childGitCredential's cleanup when no file was written.
func noChildCredential() {
	// No credential file was created for the child, so nothing to remove.
}

// deliverShiftFacts puts the dispatcher's shift-facts header (M9) in the
// agent's system role: appended to the harness's own system prompt where the
// executor can (CapAppendSystemPrompt: claude), never replacing it, and ahead
// of the directive otherwise, which is where those harnesses put system text
// anyway. An empty header changes nothing.
func deliverShiftFacts(exec executor.Executor, task *executor.Task, header string) {
	if header == "" {
		return
	}
	if slices.Contains(exec.Capabilities(), executor.CapAppendSystemPrompt) {
		task.AppendSystemPrompt = header
		return
	}
	task.Directive = header + "\n" + task.Directive
}
