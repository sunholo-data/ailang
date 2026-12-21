package managed_agents

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// stubHTTP is a minimal httpClient stub that returns a canned response body.
type stubHTTP struct {
	resp *http.Response
	err  error
}

func (s *stubHTTP) Do(_ *http.Request) (*http.Response, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.resp, nil
}

func stubToken(_ context.Context) (string, error) {
	return "ya29.test-token", nil
}

// TestRegistration verifies the package's init() registers the executor with
// the global factory so `agent_cli: "managed_agents"` resolves automatically.
func TestRegistration(t *testing.T) {
	factory := executor.GlobalFactory()
	exec, err := factory.GetExecutor("managed_agents")
	if err != nil {
		t.Fatalf("GetExecutor(managed_agents): %v", err)
	}
	if exec.Name() != "managed_agents" {
		t.Errorf("Name()=%q, want %q", exec.Name(), "managed_agents")
	}
}

// TestExecuteWithFixture replays the canonical SSE fixture (a real PONG
// response from ailang-dev captured on 2026-05-20) through the executor and
// asserts the Result fields match.
//
// This is the load-bearing test: if any of the captured event schema changes
// upstream (e.g. event names get renamed, usage payload restructured), this
// test surfaces the drift loudly.
func TestExecuteWithFixture(t *testing.T) {
	fixture, err := os.ReadFile("testdata/sse_pong.txt")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	exec := &Executor{
		agent:    defaultAgent,
		project:  "ailang-dev",
		location: defaultLocation,
		httpClient: &stubHTTP{
			resp: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(fixture)),
				Header:     make(http.Header),
			},
		},
		tokens:         stubToken,
		timeoutSeconds: 30,
	}

	task := &executor.Task{
		ID:         "test-pong",
		Directive:  "reply with exactly: PONG",
		GCPProject: "ailang-dev",
	}

	res, err := exec.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// 1. Success path
	if !res.Success {
		t.Errorf("Success=false, want true; Error=%q", res.Error)
	}
	if res.FinishReason != "stop" {
		t.Errorf("FinishReason=%q, want %q", res.FinishReason, "stop")
	}

	// 2. Output assembled from step.delta events
	if !strings.Contains(res.Output, "PONG") {
		t.Errorf("Output missing PONG: %q", res.Output)
	}

	// 2b. NumTurns mapped from step.start event count.
	// PONG fixture had a single model_output step → NumTurns == 1.
	// (Real benchmark runs produce many steps; agent harness gates
	// agent-mode results on NumTurns > 1 OR ToolCallCount > 0.)
	if res.NumTurns != 1 {
		t.Errorf("NumTurns=%d, want 1 (PONG fixture has one step)", res.NumTurns)
	}

	// 3. Token usage from interaction.completed event
	if res.InputTokens != 6560 {
		t.Errorf("InputTokens=%d, want 6560", res.InputTokens)
	}
	// OutputTokens and ReasonTokens are DISJOINT: candidates (35) stay in
	// OutputTokens, thoughts (748) go to ReasonTokens. Folding thoughts into
	// OutputTokens made thinking invisible downstream, and would now
	// double-count once TotalTokens includes reasoning.
	if res.OutputTokens != 35 {
		t.Errorf("OutputTokens=%d, want 35 (candidates only, thoughts excluded)", res.OutputTokens)
	}
	if res.ReasonTokens != 748 {
		t.Errorf("ReasonTokens=%d, want 748 (thought tokens)", res.ReasonTokens)
	}

	// Splitting the fields must NOT change billing: thought tokens are still
	// billed at the output rate, so cost is computed over output+reason.
	wantCost := exec.CostModel().CalculateCost(executor.TokenUsage{
		InputTokens:  6560,
		OutputTokens: 35 + 748,
	})
	if res.CostUSD != wantCost {
		t.Errorf("CostUSD=%v, want %v (thoughts still billed at output rate)", res.CostUSD, wantCost)
	}

	// 4. Session/interaction ID extracted
	wantID := "ChAxZjhkYWE2YTgwZjA3NmMzEAgaAzJmMioEbWFpbg"
	if res.SessionID != wantID {
		t.Errorf("SessionID=%q, want %q", res.SessionID, wantID)
	}

	// 5. ProviderData contains the multi-turn handles
	pd := res.ProviderData
	if pd == nil {
		t.Fatal("ProviderData=nil")
	}
	if got := pd["managed_agents_interaction_id"]; got != wantID {
		t.Errorf("ProviderData interaction_id=%v, want %v", got, wantID)
	}
	wantEnv := "env_CAEQgICAgIDQxP1sGiBiMDVhYWMyNDc4MWU0ZDZhOWY1ZGZiYzBjMDgxODJiZQ"
	if got := pd["managed_agents_environment_id"]; got != wantEnv {
		t.Errorf("ProviderData environment_id=%v, want %v", got, wantEnv)
	}
	if got := pd["managed_agents_total_thought_tokens"]; got != 748 {
		t.Errorf("ProviderData total_thought_tokens=%v, want 748", got)
	}

	// 6. Cost computed client-side from gemini-3-5-flash rates.
	// Input: 6560 tokens * $1.50/1M = $0.00984
	// Output (incl thoughts): 783 tokens * $9.00/1M = $0.007047
	// Total: $0.016887, but CalculateCost works in cost-per-1K so the math
	// goes input/1000*0.0015 + output/1000*0.009.
	if res.CostUSD <= 0 {
		t.Errorf("CostUSD=%v, want > 0", res.CostUSD)
	}
}

// TestExecuteWithFixture_OverBudget verifies the post-hoc cost-budget
// behaviour: when the API-reported usage's cost exceeds task.Budget.MaxUSD,
// the executor flags the overrun without discarding the result.
//
// Architectural rationale: the Vertex Managed Agents API only reports
// cumulative usage in interaction.completed (no token counts in step
// events), so mid-stream kill-on-cost is IMPOSSIBLE for this executor.
// Per user requirement: keep useful results, just warn loudly.
func TestExecuteWithFixture_OverBudget(t *testing.T) {
	fixture, err := os.ReadFile("testdata/sse_pong.txt")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	exec := &Executor{
		agent:    defaultAgent,
		project:  "ailang-dev",
		location: defaultLocation,
		httpClient: &stubHTTP{
			resp: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(fixture)),
				Header:     make(http.Header),
			},
		},
		tokens:         stubToken,
		timeoutSeconds: 30,
	}

	// PONG fixture cost is ~$0.017. Set a tiny $0.005 budget to force overrun.
	const tinyBudget = 0.005
	task := &executor.Task{
		ID:         "test-over-budget",
		Directive:  "say PONG",
		GCPProject: "ailang-dev",
		Budget:     executor.NewCostBudget(tinyBudget, 0.0015, 0.009),
	}

	res, err := exec.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// Result is kept (not discarded) — Success follows the API's status.
	if !res.Success {
		t.Errorf("Success=false on over-budget run; expected true (PONG fixture has status=completed; over-budget is a flag, not a failure). Error=%q", res.Error)
	}

	// CostKilledAt is populated for telemetry / aggregation pipelines.
	if res.CostKilledAt <= 0 {
		t.Errorf("CostKilledAt=%v, want >0 on over-budget run", res.CostKilledAt)
	}
	if res.CostKilledAt != res.CostUSD {
		t.Errorf("CostKilledAt=%v should match CostUSD=%v (post-hoc, no mid-stream kill)", res.CostKilledAt, res.CostUSD)
	}

	// ProviderData surfaces the structured overrun.
	pd, ok := res.ProviderData["managed_agents_cost_over_budget"].(map[string]any)
	if !ok {
		t.Fatal("ProviderData.managed_agents_cost_over_budget missing or wrong type")
	}
	if pd["budget_usd"] != tinyBudget {
		t.Errorf("ProviderData budget_usd=%v, want %v", pd["budget_usd"], tinyBudget)
	}
	if pd["actual_usd"] != res.CostUSD {
		t.Errorf("ProviderData actual_usd=%v, want %v", pd["actual_usd"], res.CostUSD)
	}
}

// TestExecuteWithFixture_UnderBudget confirms the opposite: when the run
// stays under budget, CostKilledAt remains 0 and no overrun flag fires.
func TestExecuteWithFixture_UnderBudget(t *testing.T) {
	fixture, err := os.ReadFile("testdata/sse_pong.txt")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	exec := &Executor{
		agent:    defaultAgent,
		project:  "ailang-dev",
		location: defaultLocation,
		httpClient: &stubHTTP{
			resp: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(fixture)),
				Header:     make(http.Header),
			},
		},
		tokens:         stubToken,
		timeoutSeconds: 30,
	}

	// Generous $1.00 budget — PONG fixture costs ~$0.017, well under.
	task := &executor.Task{
		ID:         "test-under-budget",
		Directive:  "say PONG",
		GCPProject: "ailang-dev",
		Budget:     executor.NewCostBudget(1.00, 0.0015, 0.009),
	}

	res, err := exec.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res.CostKilledAt != 0 {
		t.Errorf("CostKilledAt=%v, want 0 on under-budget run", res.CostKilledAt)
	}
	if _, present := res.ProviderData["managed_agents_cost_over_budget"]; present {
		t.Error("ProviderData should NOT contain managed_agents_cost_over_budget on under-budget run")
	}
}

// TestCapabilities sanity-checks the advertised capabilities.
func TestCapabilities(t *testing.T) {
	exec, _ := New(&executor.Config{})
	caps := exec.Capabilities()
	have := map[executor.Capability]bool{}
	for _, c := range caps {
		have[c] = true
	}
	if !have[executor.CapStreaming] {
		t.Error("missing CapStreaming capability")
	}
	if !have[executor.CapSessionResume] {
		t.Error("missing CapSessionResume capability")
	}
	if !have[executor.CapNetworkEgress] {
		t.Error("missing CapNetworkEgress capability")
	}
}

// TestCostModelPricing pins gemini-3-5-flash Vertex pricing.
func TestCostModelPricing(t *testing.T) {
	exec, _ := New(&executor.Config{})
	cm := exec.CostModel()
	if cm.InputTokenCost != 0.0015 {
		t.Errorf("InputTokenCost=%v, want 0.0015 ($1.50/1M)", cm.InputTokenCost)
	}
	if cm.OutputTokenCost != 0.009 {
		t.Errorf("OutputTokenCost=%v, want 0.009 ($9/1M)", cm.OutputTokenCost)
	}
}

// TestHealthCheckEmptyToken verifies the doctor-style check fails loudly
// when ADC isn't configured.
func TestHealthCheckEmptyToken(t *testing.T) {
	exec, _ := New(&executor.Config{})
	exec.SetTokenSource(func(_ context.Context) (string, error) {
		return "", nil
	})
	if err := exec.HealthCheck(context.Background()); err == nil {
		t.Error("expected error for empty token, got nil")
	}
}

// TestExecuteHTTPError surfaces a non-200 response cleanly with the API's
// error payload embedded in the message.
func TestExecuteHTTPError(t *testing.T) {
	errBody := `{"error":{"message":"Environment configuration is required for Interaction with this Agent.","code":"invalid_request"}}`
	exec := &Executor{
		agent:    defaultAgent,
		project:  "ailang-dev",
		location: defaultLocation,
		httpClient: &stubHTTP{
			resp: &http.Response{
				StatusCode: 400,
				Body:       io.NopCloser(strings.NewReader(errBody)),
				Header:     make(http.Header),
			},
		},
		tokens:         stubToken,
		timeoutSeconds: 30,
	}
	task := &executor.Task{ID: "t-err", Directive: "x", GCPProject: "ailang-dev"}
	res, err := exec.Execute(context.Background(), task)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if res.Success {
		t.Error("Success=true on HTTP 400, want false")
	}
	if !strings.Contains(res.Error, "Environment configuration") {
		t.Errorf("Error message missing API context: %q", res.Error)
	}
}

// TestRequestBodyShape verifies the executor sends the correct body shape
// (background=true, stream=true, store=true, environment.type=remote, input
// as a structured array).
func TestRequestBodyShape(t *testing.T) {
	var captured *http.Request
	exec := &Executor{
		agent:          defaultAgent,
		project:        "ailang-dev",
		location:       defaultLocation,
		httpClient:     capturingHTTP{capture: &captured, resp: emptySSEResponse()},
		tokens:         stubToken,
		timeoutSeconds: 30,
	}
	task := &executor.Task{
		ID:           "t-shape",
		Directive:    "Hello",
		SystemPrompt: "Be brief.",
		GCPProject:   "ailang-dev",
	}
	_, _ = exec.Execute(context.Background(), task)

	if captured == nil {
		t.Fatal("no request captured")
	}
	if got := captured.Header.Get(apiRevisionHeader); got != apiRevision {
		t.Errorf("%s header=%q, want %q", apiRevisionHeader, got, apiRevision)
	}
	if got := captured.Header.Get("Authorization"); !strings.HasPrefix(got, "Bearer ") {
		t.Errorf("Authorization header=%q, want Bearer prefix", got)
	}

	bodyBytes, _ := io.ReadAll(captured.Body)
	var body interactionRequest
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		t.Fatalf("unmarshal request body: %v", err)
	}
	if !body.Stream || !body.Background || !body.Store {
		t.Errorf("expected stream+background+store=true, got %+v", body)
	}
	if body.Agent != defaultAgent {
		t.Errorf("Agent=%q, want %q", body.Agent, defaultAgent)
	}
	// SystemInstruction is passed through verbatim — the executor is
	// policy-free per CapRemoteSandbox design (any bridging is the caller's
	// responsibility, e.g. eval_harness/managed_agents_bridge.go).
	if body.SystemInstruction != "Be brief." {
		t.Errorf("SystemInstruction=%q, want %q (executor should not modify caller's prompt)", body.SystemInstruction, "Be brief.")
	}
	if len(body.Input) != 1 || len(body.Input[0].Content) != 1 {
		t.Fatalf("Input shape unexpected: %+v", body.Input)
	}
	if body.Input[0].Content[0].Text != "Hello" {
		t.Errorf("Input text=%q, want %q", body.Input[0].Content[0].Text, "Hello")
	}
}

// capturingHTTP saves the outgoing request so its shape can be asserted on.
type capturingHTTP struct {
	capture **http.Request
	resp    *http.Response
}

func (c capturingHTTP) Do(req *http.Request) (*http.Response, error) {
	// http.NewRequestWithContext sets req.Body as io.NopCloser around a
	// *bytes.Reader; ReadAll consumes it once, so we need to re-buffer
	// before saving for assertions.
	if req.Body != nil {
		buf, _ := io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(buf))
	}
	*c.capture = req
	return c.resp, nil
}

func emptySSEResponse() *http.Response {
	body := "event: done\ndata: [DONE]\n\n"
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

// TestLive_ManagedAgentsEndpoint is a gated end-to-end test against the real
// Vertex Managed Agents API. Skipped unless AILANG_MANAGED_AGENTS_LIVE=1.
//
// Requires:
//   - gcloud auth application-default login
//   - GOOGLE_CLOUD_PROJECT set to a project with the Managed Agents API
//     provisioned (a first call from a fresh project will hit HTTP 400
//     "Provisioning in progress" for a few minutes).
func TestLive_ManagedAgentsEndpoint(t *testing.T) {
	if os.Getenv("AILANG_MANAGED_AGENTS_LIVE") != "1" {
		t.Skip("set AILANG_MANAGED_AGENTS_LIVE=1 to run this test")
	}
	project := os.Getenv("GOOGLE_CLOUD_PROJECT")
	if project == "" {
		project = "ailang-dev"
	}
	exec, err := New(&executor.Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	task := &executor.Task{
		ID:         "live-test",
		Directive:  "Reply with exactly: PONG",
		GCPProject: project,
	}
	res, err := exec.Execute(context.Background(), task)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(res.Output, "PONG") {
		t.Errorf("live response missing PONG: %q", res.Output)
	}
	t.Logf("live PONG took %dms, %d in / %d out tokens, $%.6f",
		res.DurationMS, res.InputTokens, res.OutputTokens, res.CostUSD)
}

// --- M-GEMINI-REPO-MOUNT Phase 2: buildEnvironment golden tests + capability advertisement ---

// TestBuildEnvironment_DefaultByteIdentical pins the egress-OFF payload to be
// byte-identical to the pre-Phase-2 hardcode. Any drift here changes the wire
// request for EVERY existing managed_agents caller.
func TestBuildEnvironment_DefaultByteIdentical(t *testing.T) {
	const want = `{"type":"remote"}`

	// nil task (defensive) and explicit RequiresEgress=false must both match.
	for _, task := range []*executor.Task{nil, {RequiresEgress: false}} {
		got, err := buildEnvironment(task)
		if err != nil {
			t.Fatalf("buildEnvironment: %v", err)
		}
		if string(got) != want {
			t.Errorf("egress-off payload drift:\n got: %s\nwant: %s", got, want)
		}
	}
}

// TestBuildEnvironment_EgressShapePinned pins the exact wildcard-egress shape
// the Vertex interactions endpoint accepts (probes Q/R).
func TestBuildEnvironment_EgressShapePinned(t *testing.T) {
	const want = `{"type":"remote","network":{"allowlist":[{"domain":"*"}]}}`
	got, err := buildEnvironment(&executor.Task{RequiresEgress: true})
	if err != nil {
		t.Fatalf("buildEnvironment: %v", err)
	}
	if string(got) != want {
		t.Errorf("egress-on payload drift:\n got: %s\nwant: %s", got, want)
	}
	// Sanity: it must be valid JSON with the expected structure.
	var probe struct {
		Type    string `json:"type"`
		Network struct {
			Allowlist []struct {
				Domain string `json:"domain"`
			} `json:"allowlist"`
		} `json:"network"`
	}
	if err := json.Unmarshal(got, &probe); err != nil {
		t.Fatalf("egress payload is not valid JSON: %v", err)
	}
	if probe.Type != "remote" || len(probe.Network.Allowlist) != 1 || probe.Network.Allowlist[0].Domain != "*" {
		t.Errorf("egress payload structure unexpected: %+v", probe)
	}
}

// TestCapabilities_AdvertisesNetworkEgress verifies the executor now advertises
// CapNetworkEgress so the shared ValidateTaskCapabilities gate accepts egress
// tasks routed to managed_agents.
func TestCapabilities_AdvertisesNetworkEgress(t *testing.T) {
	exec, err := New(&executor.Config{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var found bool
	for _, c := range exec.Capabilities() {
		if c == executor.CapNetworkEgress {
			found = true
		}
	}
	if !found {
		t.Errorf("managed_agents Capabilities() must include CapNetworkEgress, got %v", exec.Capabilities())
	}
	// The shared gate must accept an egress task against this executor.
	if err := executor.ValidateTaskCapabilities(&executor.Task{RequiresEgress: true}, exec); err != nil {
		t.Errorf("ValidateTaskCapabilities rejected egress on managed_agents: %v", err)
	}
}

// M-V1-SIMPLIFY-S4 M1: Vertex ADC is the metered lane, but a Task.Pricing the
// registry could not price (Unpriced) yields $0 — and "metered $0" is a
// fabricated free run. The provenance must be unknown. The priced run is the
// positive control: same fixture, metered provenance, so this cannot pass
// because every run reads unknown.
func TestExecuteWithFixture_UnpricedTaskPricingBanksUnknownProvenance(t *testing.T) {
	fixture, err := os.ReadFile("testdata/sse_pong.txt")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	run := func(pricing *executor.CostModel) *executor.Result {
		t.Helper()
		ex := &Executor{
			agent: defaultAgent, project: "ailang-dev", location: defaultLocation,
			httpClient: &stubHTTP{resp: &http.Response{StatusCode: 200,
				Body: io.NopCloser(bytes.NewReader(fixture)), Header: make(http.Header)}},
			tokens: stubToken, timeoutSeconds: 30,
		}
		res, err := ex.Execute(context.Background(), &executor.Task{ID: "pong", Directive: "PONG", GCPProject: "ailang-dev", Pricing: pricing})
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		return res
	}

	control := run(nil)
	if control.CostUSD <= 0 || control.CostProvenance != executor.CostMetered {
		t.Fatalf("control: cost=%v provenance=%q, want a priced metered run", control.CostUSD, control.CostProvenance)
	}

	unpriced := run(executor.UnpricedCostModel("google", "gemini-nobody-registered"))
	if unpriced.CostUSD != 0 {
		t.Fatalf("unpriced: cost=%v, want 0", unpriced.CostUSD)
	}
	if unpriced.CostProvenance != executor.CostProvenanceUnknown {
		t.Fatalf("unpriced: provenance=%q, want %q", unpriced.CostProvenance, executor.CostProvenanceUnknown)
	}
}
