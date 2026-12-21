package coordinator

import (
	"context"
	"io"
	"log"
	"path/filepath"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/executor"
)

type cappedExecutor struct{}

func (cappedExecutor) ExecuteWithRetry(context.Context, *AnalyzedTask, *ExecuteOptions, int) (*ExecuteResult, error) {
	return &ExecuteResult{Success: false, Error: "error_max_turns", CapSignal: executor.CapSignalStepExhausted, Provider: "claude"}, nil
}

// The local daemon path: a capped run ends escalated, never failed.
func TestLocalExecuteTaskEscalatesACappedRun(t *testing.T) {
	t.Setenv("AILANG_CONFIG", filepath.Join(t.TempDir(), "absent.yaml"))
	reg := NewAgentRegistry()
	if err := reg.Register(&AgentConfig{ID: "coordinator", Inbox: "coordinator", Invoke: &InvokeConfig{Type: "script", Command: "true"}, Timeout: "15m", IdleTimeout: "90s"}); err != nil {
		t.Fatal(err)
	}
	logger := log.New(io.Discard, "", 0)
	store := NewMockStore()
	d := &Daemon{ctx: context.Background(), logger: logger, taskStore: store, resourceRegistry: NewResourceTrackerRegistry(),
		agentRegistry: reg, observatorySync: NewObservatorySync(nil, logger), executor: cappedExecutor{}}
	task := &TaskRecord{ID: "task-cap-local", Type: TaskTypeFeature, Title: "t", Kind: "feature", Workspace: t.TempDir(), Iteration: 1, Content: "x"}
	if err := store.CreateTask(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CompareAndSetTaskStatus(context.Background(), task.ID, AllTaskStatuses(), TaskStatusRunning); err != nil {
		t.Fatal(err)
	}
	_ = d.executeTask(task)
	// The mock keeps CAS-set statuses beside the record.
	if got := store.statuses[task.ID]; got != TaskStatusEscalated {
		t.Fatalf("a capped local run ended %q", got)
	}
}

// fakeCapExec is a minimal executor.Executor returning one result.
type fakeCapExec struct{ res *executor.Result }

func (f fakeCapExec) Name() string { return "fake" }
func (f fakeCapExec) Execute(context.Context, *executor.Task) (*executor.Result, error) {
	return f.res, nil
}
func (f fakeCapExec) ExecuteStreaming(ctx context.Context, t *executor.Task, _ executor.EventHandler) (*executor.Result, error) {
	return f.Execute(ctx, t)
}
func (fakeCapExec) Capabilities() []executor.Capability { return nil }
func (fakeCapExec) CostModel() *executor.CostModel      { return nil }
func (fakeCapExec) HealthCheck(context.Context) error   { return nil }
func (fakeCapExec) Close() error                        { return nil }

// The provider carries the executor's cap onto the coordinator's result.
func TestExecutorProviderCarriesTheCapSignal(t *testing.T) {
	p := &ExecutorProvider{exec: fakeCapExec{&executor.Result{FinishReason: executor.FinishLength, Error: "truncated"}}, executorName: "fake"}
	res, err := p.Execute(context.Background(), &AnalyzedTask{Task: &Task{ID: "t", Content: "x"}}, DefaultExecuteOptions())
	if err != nil || res.CapSignal != executor.CapSignalLength {
		t.Fatalf("cap %q err %v", res.CapSignal, err)
	}
}
