package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
	"github.com/sunholo-data/ailang/internal/ops/observatory"
	"github.com/sunholo-data/ailang/pkg/evalsuite/eval_harness"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type finalizeTestHarness struct {
	msgStore      messaging.MessageStore
	obsStore      *observatory.Store
	chainID       string
	exporter      *tracetest.InMemoryExporter
	tp            *sdktrace.TracerProvider
	taskCompleted bool
	taskSuccess   bool
	broadcastMsgs []*messaging.InboxMessage
}

func newFinalizeTestHarness(t *testing.T) *finalizeTestHarness {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()

	msgStore, err := messaging.OpenStore(filepath.Join(dir, "messages.db"))
	if err != nil {
		t.Fatalf("open message store: %v", err)
	}
	t.Cleanup(func() { _ = msgStore.Close() })

	obsStore, err := observatory.OpenStore(filepath.Join(dir, "observatory.db"))
	if err != nil {
		t.Fatalf("open observatory store: %v", err)
	}
	t.Cleanup(func() { _ = obsStore.Close() })

	chain, err := obsStore.CreateChain(ctx, &observatory.ChainCreateRequest{
		SourceType:    observatory.ChainSourceEvalSuite,
		SourceRef:     "finalize-validity-test",
		WorkspacePath: dir,
	})
	if err != nil {
		t.Fatalf("create chain: %v", err)
	}

	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	h := &finalizeTestHarness{
		msgStore: msgStore,
		obsStore: obsStore,
		chainID:  chain.ID,
		exporter: exporter,
		tp:       tp,
	}

	origComplete := completeEvalTaskFn
	origBroadcast := broadcastEvalEventFn
	completeEvalTaskFn = func(_ string, success bool) {
		h.taskCompleted = true
		h.taskSuccess = success
	}
	broadcastEvalEventFn = func(msg *messaging.InboxMessage) {
		h.broadcastMsgs = append(h.broadcastMsgs, msg)
	}
	t.Cleanup(func() {
		completeEvalTaskFn = origComplete
		broadcastEvalEventFn = origBroadcast
	})

	return h
}

func (h *finalizeTestHarness) run(t *testing.T, results []SuiteResult) (messaging.InboxMessage, map[string]any, tracetest.SpanStub, observatory.ChainStatus) {
	t.Helper()
	ctx := context.Background()
	ctx, span := h.tp.Tracer("test").Start(ctx, "eval.suite")

	finalizeSuiteRun(suiteSummaryParams{
		ctx:         ctx,
		results:     results,
		outputDir:   t.TempDir(),
		totalRuns:   len(results),
		trialsToRun: 1,
		taskID:      "eval-task-12345678",
		evalStore:   h.msgStore,
		evalChain:   &EvalChainContext{Store: h.obsStore, ChainID: h.chainID},
		suiteSpan:   span,
		duration:    3 * time.Second,
	})
	span.End()

	msgs, err := h.msgStore.ListInboxMessages(messaging.InboxListOptions{Inbox: "controlplane"})
	if err != nil {
		t.Fatalf("list controlplane messages: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("controlplane messages = %d, want 1", len(msgs))
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(msgs[0].Payload), &payload); err != nil {
		t.Fatalf("unmarshal payload %q: %v", msgs[0].Payload, err)
	}

	spans := h.exporter.GetSpans()
	var suiteSpan tracetest.SpanStub
	found := false
	for _, sp := range spans {
		if sp.Name == "eval.suite" {
			suiteSpan = sp
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("eval.suite span not recorded; got %d spans", len(spans))
	}

	chain, err := h.obsStore.GetChain(ctx, h.chainID, observatory.ChainReadOptions{})
	if err != nil {
		t.Fatalf("get chain: %v", err)
	}
	return msgs[0], payload, suiteSpan, chain.Status
}

func spanAttrMap(sp tracetest.SpanStub) map[string]attribute.Value {
	m := make(map[string]attribute.Value, len(sp.Attributes))
	for _, kv := range sp.Attributes {
		m[string(kv.Key)] = kv.Value
	}
	return m
}

// TestFinalizeSuiteRun_ExcludesInvalidRowsFromPassRateAndNotification is the
// regression test for m-eval-suite-notification-blind-to-validity: Validity-
// invalid rows (mode_incompatible, harness_error, etc.) are non-measurements
// and must never be counted as benchmark failures in the controlplane
// notification, suite OTEL span, task completion, or chain status.
func TestFinalizeSuiteRun_ExcludesInvalidRowsFromPassRateAndNotification(t *testing.T) {
	h := newFinalizeTestHarness(t)

	results := []SuiteResult{
		{BenchmarkID: "b1", Language: "ailang", Model: "m1", Success: true},
		{BenchmarkID: "b2", Language: "ailang", Model: "m1", Success: true, Validity: eval_harness.MarkValid()},
		{BenchmarkID: "markdown_reimplement", Language: "ailang", Model: "m1", Success: false, Validity: eval_harness.MarkInvalid(eval_harness.ReasonModeIncompatible)},
		{BenchmarkID: "b3", Language: "ailang", Model: "m1", Success: false, Validity: eval_harness.MarkInvalid(eval_harness.ReasonHarnessError)},
	}

	msg, payload, sp, chainStatus := h.run(t, results)

	if !strings.Contains(msg.Title, "Eval Suite completed: 2/2 passed (100.0%") {
		t.Errorf("notification title = %q, want 'Eval Suite completed: 2/2 passed (100.0%%...'", msg.Title)
	}
	if !strings.Contains(msg.Title, "2 invalid excluded") {
		t.Errorf("notification title = %q, must disclose '2 invalid excluded'", msg.Title)
	}

	if got := payload["success"]; got != float64(2) {
		t.Errorf("payload[success] = %v, want 2", got)
	}
	if got := payload["failed"]; got != float64(0) {
		t.Errorf("payload[failed] = %v, want 0 (invalid rows are not failures)", got)
	}
	if got := payload["total"]; got != float64(2) {
		t.Errorf("payload[total] = %v, want 2 valid measurements", got)
	}
	if got := payload["success_rate"]; got != float64(100) {
		t.Errorf("payload[success_rate] = %v, want 100.0", got)
	}
	if got := payload["invalid_excluded"]; got != float64(2) {
		t.Errorf("payload[invalid_excluded] = %v, want 2", got)
	}
	reasons, ok := payload["invalid_reasons"].(map[string]any)
	if !ok {
		t.Fatalf("payload[invalid_reasons] = %T (%v), want object", payload["invalid_reasons"], payload["invalid_reasons"])
	}
	if reasons[eval_harness.ReasonModeIncompatible] != float64(1) || reasons[eval_harness.ReasonHarnessError] != float64(1) {
		t.Errorf("payload[invalid_reasons] = %v, want mode_incompatible=1 and harness_error=1", reasons)
	}

	attrs := spanAttrMap(sp)
	if got := attrs["eval.success_count"].AsInt64(); got != 2 {
		t.Errorf("span eval.success_count = %d, want 2", got)
	}
	if got := attrs["eval.fail_count"].AsInt64(); got != 0 {
		t.Errorf("span eval.fail_count = %d, want 0", got)
	}
	if got := attrs["eval.invalid_count"].AsInt64(); got != 2 {
		t.Errorf("span eval.invalid_count = %d, want 2", got)
	}
	if got := attrs["eval.success_rate"].AsFloat64(); got != 100.0 {
		t.Errorf("span eval.success_rate = %v, want 100.0", got)
	}
	if sp.Status.Code != codes.Ok {
		t.Errorf("span status = %v (%s), want Ok", sp.Status.Code, sp.Status.Description)
	}
	if !h.taskCompleted || !h.taskSuccess {
		t.Errorf("completeEvalTask = (called=%v, success=%v), want (true, true)", h.taskCompleted, h.taskSuccess)
	}
	if chainStatus != observatory.ChainStatusCompleted {
		t.Errorf("chain status = %q, want %q", chainStatus, observatory.ChainStatusCompleted)
	}
}

// TestFinalizeSuiteRun_QuarantinedPassingRowNotCountedAsPass ensures a row that
// passed stdout validation (Success: true) but was quarantined as invalid (e.g.
// agent-mode profile config_mismatch or treatment_unproven) is excluded BEFORE
// counting passes, so it cannot inflate successCount either.
func TestFinalizeSuiteRun_QuarantinedPassingRowNotCountedAsPass(t *testing.T) {
	h := newFinalizeTestHarness(t)

	results := []SuiteResult{
		{BenchmarkID: "b1", Language: "ailang", Model: "m1", Success: true},
		{BenchmarkID: "b2", Language: "ailang", Model: "m1", Success: false},
		{BenchmarkID: "b3", Language: "ailang", Model: "m1", Success: true, Validity: eval_harness.MarkInvalid(eval_harness.ReasonConfigMismatch)},
	}

	msg, payload, sp, _ := h.run(t, results)

	if !strings.Contains(msg.Title, "Eval Suite partial: 1/2 passed (50.0%, 1 invalid excluded)") {
		t.Errorf("notification title = %q, want 'Eval Suite partial: 1/2 passed (50.0%%, 1 invalid excluded)'", msg.Title)
	}
	if payload["success"] != float64(1) || payload["failed"] != float64(1) || payload["total"] != float64(2) {
		t.Errorf("payload counts = success:%v failed:%v total:%v, want 1/1/2", payload["success"], payload["failed"], payload["total"])
	}
	if payload["success_rate"] != float64(50) {
		t.Errorf("payload[success_rate] = %v, want 50.0", payload["success_rate"])
	}
	if sp.Status.Code != codes.Error {
		t.Errorf("span status = %v, want Error when a valid benchmark failed", sp.Status.Code)
	}
	if h.taskSuccess {
		t.Error("completeEvalTask success = true, want false when 1 valid benchmark failed")
	}
}

// TestFinalizeSuiteRun_AllModeIncompatibleEmitsSkippedWithoutFakePassRate covers
// a direct `ailang eval-suite --benchmarks markdown_reimplement,docx_reimplement`
// standard-mode run where every job hits the dispatch-time mode guard: 0 valid
// measurements exist, so no fake 0.0% pass rate or failure count may be emitted,
// nor may it lie that jobs were "already banked".
func TestFinalizeSuiteRun_AllModeIncompatibleEmitsSkippedWithoutFakePassRate(t *testing.T) {
	h := newFinalizeTestHarness(t)

	results := []SuiteResult{
		{BenchmarkID: "markdown_reimplement", Language: "ailang", Model: "m1", Success: false, Validity: eval_harness.MarkInvalid(eval_harness.ReasonModeIncompatible)},
		{BenchmarkID: "docx_reimplement", Language: "ailang", Model: "m1", Success: false, Validity: eval_harness.MarkInvalid(eval_harness.ReasonModeIncompatible)},
	}

	msg, payload, sp, chainStatus := h.run(t, results)

	if strings.Contains(msg.Title, "already banked") {
		t.Errorf("title %q falsely claims jobs were already banked", msg.Title)
	}
	if payload["status"] != "skipped" {
		t.Errorf("payload[status] = %v, want skipped", payload["status"])
	}
	if payload["failed"] != float64(0) || payload["total"] != float64(0) {
		t.Errorf("payload failed=%v total=%v, want 0/0", payload["failed"], payload["total"])
	}
	if _, hasRate := payload["success_rate"]; hasRate {
		t.Errorf("payload must omit success_rate when 0 valid measurements ran, got %v", payload["success_rate"])
	}
	if payload["invalid_excluded"] != float64(2) {
		t.Errorf("payload[invalid_excluded] = %v, want 2", payload["invalid_excluded"])
	}
	if sp.Status.Code != codes.Ok {
		t.Errorf("span status = %v, want Ok for intentional mode-incompatible skips", sp.Status.Code)
	}
	if !h.taskSuccess {
		t.Error("completeEvalTask success = false, want true for mode-incompatible skips")
	}
	if chainStatus != observatory.ChainStatusCompleted {
		t.Errorf("chain status = %q, want %q", chainStatus, observatory.ChainStatusCompleted)
	}
}

// TestFinalizeSuiteRun_AllHarnessInvalidFailsLoudlyWithoutFakePassRate ensures a
// suite where every trial died with a harness/config error neither fabricates a
// 0.0% model capability score nor silently succeeds as a no-op (no silent fallbacks).
func TestFinalizeSuiteRun_AllHarnessInvalidFailsLoudlyWithoutFakePassRate(t *testing.T) {
	h := newFinalizeTestHarness(t)

	results := []SuiteResult{
		{BenchmarkID: "b1", Language: "ailang", Model: "m1", Success: false, Validity: eval_harness.MarkInvalid(eval_harness.ReasonHarnessError)},
		{BenchmarkID: "b2", Language: "ailang", Model: "m1", Success: false, Validity: eval_harness.MarkInvalid(eval_harness.ReasonHarnessError)},
	}

	msg, payload, sp, chainStatus := h.run(t, results)

	if payload["status"] != "invalid" {
		t.Errorf("payload[status] = %v, want invalid", payload["status"])
	}
	if strings.Contains(msg.Title, "no new jobs") {
		t.Errorf("title %q silently disguised a 100%% harness outage as a no-op", msg.Title)
	}
	if payload["failed"] != float64(0) || payload["total"] != float64(0) {
		t.Errorf("payload failed=%v total=%v, want 0/0 (not valid measurements)", payload["failed"], payload["total"])
	}
	if _, hasRate := payload["success_rate"]; hasRate {
		t.Errorf("payload must omit success_rate when 0 valid measurements ran, got %v", payload["success_rate"])
	}
	if payload["invalid_excluded"] != float64(2) {
		t.Errorf("payload[invalid_excluded] = %v, want 2", payload["invalid_excluded"])
	}
	if sp.Status.Code != codes.Error {
		t.Errorf("span status = %v, want Error when all trials died in harness", sp.Status.Code)
	}
	if h.taskSuccess {
		t.Error("completeEvalTask success = true, want false when all trials died in harness")
	}
	if chainStatus != observatory.ChainStatusFailed {
		t.Errorf("chain status = %q, want %q", chainStatus, observatory.ChainStatusFailed)
	}
}

// TestFinalizeSuiteRun_EmptyResultsRemainsNoOpAlreadyBanked pins the --skip-existing
// control: when 0 jobs ran at all, the existing "no-op" notification stays intact.
func TestFinalizeSuiteRun_EmptyResultsRemainsNoOpAlreadyBanked(t *testing.T) {
	h := newFinalizeTestHarness(t)

	msg, payload, sp, chainStatus := h.run(t, nil)

	if msg.Title != "Eval Suite: no new jobs (all skipped — already banked)" {
		t.Errorf("title = %q, want exact no-op title", msg.Title)
	}
	if payload["status"] != "no-op" || payload["skipped"] != true {
		t.Errorf("payload = %v, want status=no-op skipped=true", payload)
	}
	if sp.Status.Code != codes.Ok {
		t.Errorf("span status = %v, want Ok", sp.Status.Code)
	}
	if !h.taskSuccess || chainStatus != observatory.ChainStatusCompleted {
		t.Errorf("taskSuccess=%v chainStatus=%q, want true/completed", h.taskSuccess, chainStatus)
	}
}

// TestFinalizeSuiteRun_AllValidResultsPreservesNotificationShape pins the
// backwards-compatibility control when zero rows are invalid.
func TestFinalizeSuiteRun_AllValidResultsPreservesNotificationShape(t *testing.T) {
	h := newFinalizeTestHarness(t)

	results := []SuiteResult{
		{BenchmarkID: "b1", Language: "ailang", Model: "m1", Success: true},
		{BenchmarkID: "b2", Language: "ailang", Model: "m1", Success: true},
		{BenchmarkID: "b3", Language: "ailang", Model: "m1", Success: true},
		{BenchmarkID: "b4", Language: "ailang", Model: "m1", Success: false},
	}

	msg, payload, _, _ := h.run(t, results)

	if msg.Title != "Eval Suite partial: 3/4 passed (75.0%)" {
		t.Errorf("title = %q, want exact 'Eval Suite partial: 3/4 passed (75.0%%)'", msg.Title)
	}
	if _, hasInvalid := payload["invalid_excluded"]; hasInvalid {
		t.Errorf("payload must omit invalid_excluded when 0 invalid rows exist, got %v", payload["invalid_excluded"])
	}
	if payload["success_rate"] != float64(75) {
		t.Errorf("payload[success_rate] = %v, want 75.0", payload["success_rate"])
	}
}

// TestRunBenchmarksParallel_ThreadsTrialValidityEndToEnd verifies the production
// wiring from runSingleBenchmark's dispatch-time mode guard through
// runBenchmarksParallel into SuiteResult.Validity (zero sockets required).
func TestRunBenchmarksParallel_ThreadsTrialValidityEndToEnd(t *testing.T) {
	origBenchmarkDir := evalBenchmarkDir
	evalBenchmarkDir = "../../../benchmarks"
	t.Cleanup(func() { evalBenchmarkDir = origBenchmarkDir })

	specPath := filepath.Join(evalBenchmarkDir, "markdown_reimplement.yml")
	if _, err := os.Stat(specPath); err != nil {
		t.Skipf("markdown_reimplement.yml not present (%v); skipping", err)
	}

	dir := t.TempDir()
	jobs := []Job{
		{Benchmark: "markdown_reimplement", Model: "any-model", Language: "ailang", Trial: 1},
	}
	results := runBenchmarksParallel(context.Background(), jobs, 42, dir,
		5*time.Second, 1, false, "", nil, "", nil, 0, 0)

	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if results[0].IsValid() {
		t.Fatalf("results[0].Validity = %+v, want invalid (ReasonModeIncompatible) threaded from runSingleBenchmark", results[0].Validity)
	}
	if results[0].InvalidReason() != eval_harness.ReasonModeIncompatible {
		t.Errorf("results[0].InvalidReason() = %q, want %q", results[0].InvalidReason(), eval_harness.ReasonModeIncompatible)
	}
}

// TestRunBenchmarksParallel_ModeSkipsDoNotTripCircuitBreakerButAPIErrorsDo
// ensures 50+ consecutive mode-incompatible skips (err == nil, !IsValid()) do
// NOT trip the 50-failure circuit breaker, whereas 50 consecutive api_error
// failures (err != nil, !IsValid()) still abort dispatch for queued jobs.
func TestRunBenchmarksParallel_ModeSkipsDoNotTripCircuitBreakerButAPIErrorsDo(t *testing.T) {
	orig := runSingleBenchmarkFn
	t.Cleanup(func() { runSingleBenchmarkFn = orig })

	makeJobs := func(n int) []Job {
		jobs := make([]Job, n)
		for i := range jobs {
			jobs[i] = Job{Benchmark: fmt.Sprintf("b%d", i), Model: "m1", Language: "ailang", Trial: 1}
		}
		return jobs
	}

	// Arm A: 60 mode-incompatible skips -> circuit breaker does NOT trip; all 60 run.
	var callsA atomic.Int64
	runSingleBenchmarkFn = func(ctx context.Context, _, _, _, _ string, _ int, _ int64, _ string, _ time.Duration, _ bool, _ string, _ *eval_harness.AgentBenchmarkConfig, _ string, _ *EvalChainContext, _ func(float64)) (bool, error) {
		callsA.Add(1)
		recordTrialValidity(ctx, eval_harness.MarkInvalid(eval_harness.ReasonModeIncompatible))
		return false, nil
	}
	_ = runBenchmarksParallel(context.Background(), makeJobs(60), 42, t.TempDir(),
		time.Second, 1, false, "", nil, "", nil, 0, 0)
	if got := callsA.Load(); got != 60 {
		t.Errorf("arm A: %d of 60 jobs ran, want 60 (mode-incompatible skips must not trip the 50-failure circuit breaker)", got)
	}

	// Arm B (negative control): 60 harness api_error failures with non-nil error
	// MUST trip the 50-failure circuit breaker and stop remaining queued jobs.
	var callsB atomic.Int64
	runSingleBenchmarkFn = func(ctx context.Context, _, _, _, _ string, _ int, _ int64, _ string, _ time.Duration, _ bool, _ string, _ *eval_harness.AgentBenchmarkConfig, _ string, _ *EvalChainContext, _ func(float64)) (bool, error) {
		callsB.Add(1)
		time.Sleep(time.Millisecond)
		recordTrialValidity(ctx, eval_harness.MarkInvalid(eval_harness.ReasonHarnessError))
		return false, errors.New("provider 500")
	}
	_ = runBenchmarksParallel(context.Background(), makeJobs(60), 42, t.TempDir(),
		time.Second, 1, false, "", nil, "", nil, 0, 0)
	if got := callsB.Load(); got != 50 {
		t.Errorf("arm B: %d of 60 jobs ran, want 50 (50 consecutive provider errors must abort remaining queued jobs)", got)
	}
}

// TestRecordTrialValidity_WiredAtAllMetricsLogSites ensures every MetricsLogger.Log
// call site in runSingleBenchmark and runSingleBenchmarkAgent forwards the
// post-backstop RunMetrics.Validity to recordTrialValidity.
func TestRecordTrialValidity_WiredAtAllMetricsLogSites(t *testing.T) {
	cases := []struct {
		file     string
		fnName   string
		wantLogs int
	}{
		{file: "eval_benchmark.go", fnName: "runSingleBenchmark", wantLogs: 3},
		{file: "eval_benchmark_agent.go", fnName: "runSingleBenchmarkAgent", wantLogs: 2},
	}

	for _, tc := range cases {
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, tc.file, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.file, err)
		}
		var body *ast.BlockStmt
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Name.Name == tc.fnName && fn.Body != nil {
				body = fn.Body
				break
			}
		}
		if body == nil {
			t.Fatalf("function %s not found in %s", tc.fnName, tc.file)
		}

		logCalls := 0
		recordCalls := 0
		ast.Inspect(body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				if fn.Name == "recordTrialValidity" {
					recordCalls++
				}
			case *ast.SelectorExpr:
				if id, ok := fn.X.(*ast.Ident); ok && id.Name == "logger" && fn.Sel.Name == "Log" {
					logCalls++
				}
			}
			return true
		})

		if logCalls != tc.wantLogs {
			t.Errorf("%s.%s: found %d logger.Log calls, want %d (update wiring check if new log site added)", tc.file, tc.fnName, logCalls, tc.wantLogs)
		}
		if recordCalls != logCalls {
			t.Errorf("%s.%s: recordTrialValidity calls (%d) != logger.Log calls (%d); every banked row must forward Validity", tc.file, tc.fnName, recordCalls, logCalls)
		}
	}
}
