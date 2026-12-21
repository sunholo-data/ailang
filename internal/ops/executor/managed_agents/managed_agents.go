package managed_agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/executor"
	"github.com/sunholo-data/ailang/internal/strutil"
	"github.com/sunholo-data/ailang/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var managedAgentsTracer = telemetry.Tracer("executor.managed_agents")

// Executor implements executor.Executor for the Vertex AI Managed Agents API.
type Executor struct {
	agent          string      // Agent name (default: "antigravity-preview-05-2026")
	project        string      // Default GCP project (overridden per-task via Task.GCPProject)
	location       string      // Default GCP location (overridden per-task)
	timeoutSeconds int         // Default hard ceiling for one interaction
	httpClient     httpClient  // Swappable for tests
	tokens         tokenSource // Swappable for tests

	// Developer API mode (gemini_agents, devapi.go). Zero values = Vertex.
	name    string        // executor identifier: "managed_agents" or "gemini_agents"
	devapi  bool          // true → Developer API transport + workspace round trip
	baseURL string        // Developer API host (overridable for tests)
	apiKey  func() string // Developer API key source; never logged
}

// New constructs the executor from the shared executor.Config.
//
// Config plumbing through the existing executor.Config struct is intentionally
// minimal — most callers pass project/location per-Task via Task.GCPProject /
// Task.GCPLocation (set by the eval harness from models.yml). The executor
// just keeps defaults so a bare HealthCheck call still has somewhere to go.
func New(cfg *executor.Config) (*Executor, error) {
	timeout := cfg.TimeoutSeconds
	if timeout == 0 {
		timeout = 300
	}
	return &Executor{
		agent:          defaultAgent,
		project:        "", // Filled per-task; left empty by default
		location:       defaultLocation,
		timeoutSeconds: timeout,
		httpClient:     defaultHTTPClient(),
		tokens:         defaultTokenSource,
		name:           "managed_agents",
	}, nil
}

// Name returns the executor identifier.
func (e *Executor) Name() string {
	if e.name == "" {
		return "managed_agents" // zero-value Executor (tests) is the Vertex executor
	}
	return e.name
}

// Capabilities advertises supported features.
//
// CapRemoteSandbox is the load-bearing flag: the Managed Agents API runs the
// agent in a Google-hosted Linux sandbox, so the agent's file edits do NOT
// touch the caller's filesystem. Callers that need to receive file artifacts
// (e.g. the eval harness reading solution.ail) must arrange their own bridge
// — typically by instructing the agent to dump artifacts in its text
// response and parsing them from Result.Output. See the eval harness's
// managed_agents_bridge.go for that bridge.
func (e *Executor) Capabilities() []executor.Capability {
	if e.devapi {
		// No CapRemoteSandbox: edits come back as a patch applied to the local
		// workspace, so callers see files exactly as with a local CLI executor.
		return []executor.Capability{executor.CapStreaming, executor.CapNetworkEgress}
	}
	return []executor.Capability{
		executor.CapStreaming,
		executor.CapSessionResume, // Multi-turn via interaction.id + environment_id
		executor.CapRemoteSandbox, // Sandbox runs server-side; no shared filesystem with caller
		executor.CapNetworkEgress, // Opt-in outbound egress (Task.RequiresEgress) — M-GEMINI-REPO-MOUNT Phase 2
	}
}

// buildEnvironment renders the interaction's Environment payload for a task.
//
// Egress is strictly opt-in and visible in the request payload:
//   - RequiresEgress == false → byte-identical to the pre-Phase-2 default,
//     {"type":"remote"} (egress OFF; today's behavior unchanged).
//   - RequiresEgress == true  → {"type":"remote","network":{"allowlist":[{"domain":"*"}]}},
//     the exact wildcard-egress shape the Vertex interactions endpoint accepts
//     (probes Q/R). This is the ONLY allowlist shape Vertex supports today;
//     it is scoped to a read-only reviewer cloning a PUBLIC repo (no secrets
//     enter the sandbox). See design_docs/planned/v0_30_0/m-gemini-repo-mount.md.
//
// The executor stays policy-free: it emits "egress on/off" only; what the agent
// clones/checks out is caller-owned directive policy.
func buildEnvironment(task *executor.Task) (json.RawMessage, error) {
	if task != nil && task.RequiresEgress {
		return json.RawMessage(`{"type":"remote","network":{"allowlist":[{"domain":"*"}]}}`), nil
	}
	return json.RawMessage(`{"type":"remote"}`), nil
}

// CostModel returns gemini-3-5-flash Vertex pricing (the default agent's
// underlying model as of 2026-05-20). Thought tokens are billed at output
// rate — added together client-side because the API reports them separately
// in usage.
func (e *Executor) CostModel() *executor.CostModel {
	return &executor.CostModel{
		ProviderName:    "google-managed-agents",
		InputTokenCost:  0.0015,  // $1.50 per 1M fresh input tokens
		OutputTokenCost: 0.009,   // $9.00 per 1M (includes reasoning/thought tokens)
		CacheReadCost:   0.00015, // $0.15 per 1M — 10% of fresh input, Gemini's standard cache-read rate
	}
}

// HealthCheck verifies ADC is configured. We don't make a real interaction
// call (it would cost real money on a service that provisions a sandbox);
// validating the token source is sufficient signal for the harness doctor.
func (e *Executor) HealthCheck(ctx context.Context) error {
	if e.devapi {
		_, err := e.devAPIKey()
		return err
	}
	if e.tokens == nil {
		return errors.New("managed_agents: token source not configured")
	}
	tok, err := e.tokens(ctx)
	if err != nil {
		return err
	}
	if tok == "" {
		return errors.New("managed_agents: empty ADC token; run `gcloud auth application-default login`")
	}
	return nil
}

// Close releases any held resources. The Managed Agents executor holds no
// long-lived state (no subprocess, no persistent connection), so this is a
// no-op.
func (e *Executor) Close() error { return nil }

// Execute runs a task without streaming events to a handler.
func (e *Executor) Execute(ctx context.Context, task *executor.Task) (*executor.Result, error) {
	return e.ExecuteStreaming(ctx, task, &executor.NoOpEventHandler{})
}

// ExecuteStreaming runs a task and forwards step.delta text to the handler as
// it arrives. The handler receives one OnTurnStart + a single accumulating
// OnText (per step.delta) + one OnTurnEnd. There's no tool-call surfacing in
// this first cut — see managedAgentsEvents in ProviderData for any unknown
// event types the API may grow.
func (e *Executor) ExecuteStreaming(
	ctx context.Context,
	task *executor.Task,
	handler executor.EventHandler,
) (*executor.Result, error) {
	ctx, span := telemetry.StartSpan(ctx, managedAgentsTracer, "managed_agents.execute",
		trace.WithAttributes(
			attribute.String("executor.name", "managed_agents"),
			attribute.String("task.id", task.ID),
			attribute.String("task.parent_task_id", task.ParentTaskID),
			attribute.String("task.directive", strutil.Truncate(task.Directive, 500)),
		),
	)
	defer span.End()

	if ctxHandler, ok := handler.(executor.ContextAwareHandler); ok {
		ctxHandler.SetContext(ctx)
	}

	// Resolve project + location: Task fields win over executor defaults.
	project := task.GCPProject
	if project == "" {
		project = e.project
	}
	location := task.GCPLocation
	if location == "" {
		location = e.location
	}

	// Resolve agent name. Task.Model carries the per-model override from
	// models.yml::agent_model_name (e.g. "antigravity-preview-05-2026" or a
	// future agent identifier).
	agent, pinnedModel := splitAgentModel(task.Model)
	if agent == "" {
		agent = e.agent
	}
	if pinnedModel != "" && !e.devapi {
		// Vertex runs any agent_config.model, bogus included (TestLiveArgonPin,
		// 2026-10-21), so a pin there would silently run the default model.
		err := fmt.Errorf("%s: model pin %q is not honoured on Vertex; use agent_cli %s", e.name, pinnedModel, DevAPIExecutorName)
		span.SetStatus(codes.Error, err.Error())
		handler.OnError(err)
		return &executor.Result{Success: false, Error: err.Error(), FinishReason: "error"}, err
	}

	// Build the interaction body. We do a fresh sandbox every call here — see
	// the design doc M2.5 for the multi-turn / sandbox-reuse follow-up.
	//
	// Note on cross-environment file bridging: the agent runs in a Google-
	// hosted sandbox (CapRemoteSandbox), so any file edits the agent makes
	// don't touch the caller's filesystem. This is intentional for backend
	// callers that just want chat/reasoning responses. Callers that NEED
	// file artifacts (e.g. the eval harness reading solution.ail) are
	// expected to (a) instruct the agent to dump artifacts in its text
	// response via task.SystemPrompt, and (b) parse them from Result.Output
	// after the call returns. The executor itself stays policy-free.
	envRaw, err := buildEnvironment(task)
	if err != nil {
		return nil, err
	}
	directive := task.Directive
	var plan *workspacePlan
	if e.devapi && task.Workspace != "" {
		plan, err = planWorkspace(ctx, task.Workspace)
		if err != nil {
			span.SetStatus(codes.Error, err.Error())
			handler.OnError(err)
			return &executor.Result{Success: false, Error: err.Error(), FinishReason: "error"}, err
		}
		if envRaw, err = plan.environment(); err != nil {
			return nil, err
		}
		directive = plan.wrapDirective(directive)
	}
	var agentCfg *agentConfig
	if pinnedModel != "" {
		agentCfg = &agentConfig{Type: devAPIAgentModel, Model: pinnedModel}
	}
	body := &interactionRequest{
		Stream:      true,
		Background:  true,
		Store:       true,
		Agent:       agent,
		AgentConfig: agentCfg,
		Environment: envRaw,
		Input: []inputBlock{{
			Type:    "user_input",
			Content: []contentBlock{{Type: "text", Text: directive}},
		}},
		SystemInstruction: task.SystemPrompt,
	}

	// Hard ceiling: per-task Timeout wins, then executor default.
	timeout := task.Timeout
	if timeout == 0 {
		timeout = time.Duration(e.timeoutSeconds) * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	bodyReader, err := e.send(reqCtx, project, location, body)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		handler.OnError(err)
		return &executor.Result{
			Success:      false,
			Error:        err.Error(),
			DurationMS:   int(time.Since(start).Milliseconds()),
			FinishReason: "error",
		}, err
	}
	defer bodyReader.Close()

	handler.OnTurnStart(1)

	state := &streamState{}
	parseErr := parseSSE(bodyReader, func(ev sseEvent) error {
		if foldErr := foldEvent(state, ev); foldErr != nil {
			return foldErr
		}
		// Surface text deltas to the handler as they arrive.
		if ev.Name == "step.delta" && len(ev.RawData) > 0 {
			var p stepDeltaPayload
			if err := json.Unmarshal(ev.RawData, &p); err == nil {
				if p.Delta.Type == "text" || p.Delta.Type == "" {
					handler.OnText(p.Delta.Text)
				}
			}
		}
		return nil
	})

	handler.OnTurnEnd(1)
	duration := time.Since(start)

	// Compose the Result.
	//
	// NumTurns maps to the number of agent steps the server-side harness ran.
	// Each step.start event is one agentic iteration (model_output, tool_call,
	// tool_result, etc.). A trivial "say PONG" probe produces exactly 1 step;
	// a real benchmark with file edits + code execution produces many. The
	// eval harness rejects results with NumTurns <= 1 AND ToolCallCount == 0
	// as "0-shot generation, not agent mode" — so accurate step counting is
	// load-bearing for ever passing agent-mode gates.
	turns := state.StepCount
	if turns < 1 {
		turns = 1
	}
	res := &executor.Result{
		Output:     state.Text.String(),
		DurationMS: int(duration.Milliseconds()),
		NumTurns:   turns,
		SessionID:  state.InteractionID,
		// FRESH input, not the cache-inclusive total. executor.Result's contract
		// (see eval_harness/agent_runner_multi.go: "result.InputTokens is FRESH
		// input here ... the two arguments stay disjoint and no token is billed
		// twice") requires InputTokens and CacheReadInputTokens to be DISJOINT.
		// Reporting the inclusive total here would double-count every cached
		// token downstream — the same defect this change fixes in the cost call.
		InputTokens: state.Usage.FreshInputTokens(),
		// Kept DISJOINT: thought tokens live in ReasonTokens, not folded into
		// OutputTokens. Merging them made thinking invisible downstream and, now
		// that TotalTokens counts reasoning, would double-count it.
		OutputTokens: state.Usage.TotalOutputTokens,
		ReasonTokens: state.Usage.TotalThoughtTokens,
		// The API DOES report cache reads (total_cached_tokens); the previous
		// "Not reported by Managed Agents API" comment here was false and made
		// every cached token bill at the fresh rate. Cache CREATION is still
		// genuinely unreported, so that one stays 0.
		CacheReadInputTokens:     state.Usage.TotalCachedTokens,
		CacheCreationInputTokens: 0,
	}

	// Cost from the API-reported usage. We bill thought tokens at the output
	// rate because Vertex's gemini-3-5-flash pricing model doesn't separate
	// them — so they must be added back here even though the fields are now
	// stored separately.
	cm := executor.ResolveCostModel(task, e.CostModel())
	// Vertex ADC bills a real GCP project — the one agent lane that is metered.
	// Unless the registry cannot price the model: then CalculateCost yields $0
	// and "metered $0" would be a fabricated free run, so the provenance says
	// "unknown" (M-V1-SIMPLIFY-S4 M1).
	res.CostProvenance = executor.ResolveCostProvenance(task, executor.AuthLaneBilled)
	if cm.Unpriced {
		res.CostProvenance = executor.CostProvenanceUnknown
	}
	// InputTokens here is the FRESH count: CalculateCost adds cache-read cost on
	// top of input cost, so passing the cache-inclusive total would bill the
	// cached tokens at both rates.
	res.CostUSD = cm.CalculateCost(executor.TokenUsage{
		InputTokens:          res.InputTokens, // already fresh, see above
		OutputTokens:         res.OutputTokens + res.ReasonTokens,
		CacheReadInputTokens: res.CacheReadInputTokens,
	})

	// Stash multi-turn handles + unknown events into ProviderData for the
	// eval harness / future multi-turn integration. The eval harness uses
	// the CapRemoteSandbox capability + agent's text Output to bridge files
	// across to the local workspace (see eval_harness/managed_agents_bridge.go).
	pd := map[string]any{
		"managed_agents_interaction_id":       state.InteractionID,
		"managed_agents_environment_id":       state.EnvironmentID,
		"managed_agents_step_count":           state.StepCount,
		"managed_agents_status":               state.Status,
		"managed_agents_total_thought_tokens": state.Usage.TotalThoughtTokens,
	}
	if len(state.UnknownEvents) > 0 {
		pd["managed_agents_unknown_events"] = state.UnknownEvents
	}

	// Post-hoc cost-budget check. The Managed Agents API only reports
	// cumulative usage in the terminal interaction.completed event — step
	// events carry no token counts — so mid-stream kill-on-cost is
	// IMPOSSIBLE for this executor. We compare actual cost against
	// task.Budget.MaxUSD here and surface an overrun via:
	//   - Result.CostKilledAt    (the diagnostic field other executors use)
	//   - ProviderData["managed_agents_cost_over_budget"]  (loud + structured)
	//   - stderr warning            (visible in eval-suite output)
	// We DO NOT flip Success to false — per user requirement, useful
	// over-budget results are kept and flagged, not discarded.
	if task.Budget != nil && task.Budget.MaxUSD > 0 && res.CostUSD > task.Budget.MaxUSD {
		overrun := res.CostUSD - task.Budget.MaxUSD
		overrunPct := (overrun / task.Budget.MaxUSD) * 100
		res.CostKilledAt = res.CostUSD
		pd["managed_agents_cost_over_budget"] = map[string]any{
			"actual_usd":  res.CostUSD,
			"budget_usd":  task.Budget.MaxUSD,
			"overrun_usd": overrun,
			"overrun_pct": overrunPct,
			"note":        "Managed Agents API only reports cumulative usage in interaction.completed (no step-level token counts), so mid-stream kill-on-cost is impossible. Cost gate is post-hoc reporting only.",
		}
		// Loud stderr warning so eval-suite operators see the overrun.
		fmt.Fprintf(os.Stderr,
			"⚠️  managed_agents: COST OVER BUDGET — actual $%.4f vs budget $%.4f (overrun $%.4f, +%.0f%%). "+
				"Result kept (success=%v) but flagged in ProviderData.managed_agents_cost_over_budget. "+
				"To prevent overruns: bump models.yml::budgets.max_cost_usd or lower budgets.hard_timeout_secs.\n",
			res.CostUSD, task.Budget.MaxUSD, overrun, overrunPct, state.Status == "completed",
		)
	}

	res.ProviderData = pd
	if pinnedModel != "" {
		// A REQUEST, not a verified fact — see splitAgentModel.
		pd["managed_agents_requested_model"] = pinnedModel
	}

	// Determine Success + FinishReason.
	switch state.Status {
	case "completed":
		res.Success = true
		res.FinishReason = "stop"
	case "failed", "interaction.failed":
		res.Success = false
		res.FinishReason = "error"
		res.Error = "managed_agents: interaction status=failed"
	case "cancelled", "interaction.cancelled":
		res.Success = false
		res.FinishReason = "timeout"
		res.Error = "managed_agents: interaction cancelled"
	default:
		// If we got a parse error AND no terminal status, surface the parser
		// error; otherwise the stream just closed mid-event.
		if parseErr != nil {
			res.Success = false
			res.FinishReason = "error"
			res.Error = parseErr.Error()
		} else if state.Status == "" {
			res.Success = false
			res.FinishReason = "error"
			res.Error = "managed_agents: stream closed without interaction.completed"
		} else {
			res.Success = false
			res.FinishReason = "error"
			res.Error = fmt.Sprintf("managed_agents: unexpected status=%q", state.Status)
		}
	}

	if parseErr != nil && res.Success {
		// Successful interaction but parser warning — keep success, log the
		// parser error to ProviderData for postmortem.
		pd["managed_agents_parse_warning"] = parseErr.Error()
	}

	if e.devapi && state.EnvironmentID != "" {
		e.finishDevAPI(reqCtx, task, plan, body, state.EnvironmentID, res, pd)
	}

	if !res.Success {
		span.SetStatus(codes.Error, res.Error)
		handler.OnError(errors.New(res.Error))
	}

	return res, nil
}

// send routes one interaction to the configured transport.
func (e *Executor) send(ctx context.Context, project, location string, body any) (io.ReadCloser, error) {
	if e.devapi {
		return e.sendDevAPIInteraction(ctx, body)
	}
	return sendInteraction(ctx, e.httpClient, e.tokens, project, location, body)
}

// SetHTTPClient overrides the HTTP client. For tests.
func (e *Executor) SetHTTPClient(c httpClient) { e.httpClient = c }

// SetTokenSource overrides the token source. For tests.
func (e *Executor) SetTokenSource(t tokenSource) { e.tokens = t }

// Register registers the managed_agents executor with the global factory.
func Register() {
	executor.GlobalFactory().Register("managed_agents", func(cfg *executor.Config) (executor.Executor, error) {
		return New(cfg)
	})
	executor.GlobalFactory().Register(DevAPIExecutorName, func(cfg *executor.Config) (executor.Executor, error) {
		return NewDevAPI(cfg)
	})
}

func init() {
	Register()
}

// Ensure the package depends on net/http for the test build path even when
// tests don't reference it directly. (Removing this would let the import get
// elided by goimports.)
var _ = http.StatusOK
