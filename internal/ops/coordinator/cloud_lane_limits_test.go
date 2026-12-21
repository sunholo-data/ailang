package coordinator

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/ops/pubsub"
)

func TestCoordinatorConfig_MaxWorktreesAndCloudDispatchBatchValidation(t *testing.T) {
	writeCfg := func(t *testing.T, body string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		return p
	}

	// Valid explicit values.
	validPath := writeCfg(t, "coordinator:\n  max_worktrees: 5\n  cloud_dispatch_batch: 8\n")
	cfg, err := LoadCoordinatorConfigFrom(validPath)
	if err != nil {
		t.Fatalf("valid config failed: %v", err)
	}
	if cfg.MaxWorktrees != 5 {
		t.Errorf("MaxWorktrees = %d, want 5", cfg.MaxWorktrees)
	}
	if cfg.CloudDispatchBatch != 8 {
		t.Errorf("CloudDispatchBatch = %d, want 8", cfg.CloudDispatchBatch)
	}

	// Omitted values: MaxWorktrees stays 0 (unset), CloudDispatchBatch defaults to 5.
	defaultPath := writeCfg(t, "coordinator:\n  merge_branch: dev\n")
	cfg, err = LoadCoordinatorConfigFrom(defaultPath)
	if err != nil {
		t.Fatalf("default config failed: %v", err)
	}
	if cfg.MaxWorktrees != 0 {
		t.Errorf("omitted MaxWorktrees = %d, want 0", cfg.MaxWorktrees)
	}
	if cfg.CloudDispatchBatch != DefaultCloudDispatchBatch {
		t.Errorf("omitted CloudDispatchBatch = %d, want %d", cfg.CloudDispatchBatch, DefaultCloudDispatchBatch)
	}

	// Invalid values <= 0 are load errors naming file and key.
	for _, tc := range []struct {
		name    string
		yaml    string
		wantKey string
	}{
		{"max_worktrees=0", "coordinator:\n  max_worktrees: 0\n", "coordinator.max_worktrees"},
		{"max_worktrees=-2", "coordinator:\n  max_worktrees: -2\n", "coordinator.max_worktrees"},
		{"cloud_dispatch_batch=0", "coordinator:\n  cloud_dispatch_batch: 0\n", "coordinator.cloud_dispatch_batch"},
		{"cloud_dispatch_batch=-1", "coordinator:\n  cloud_dispatch_batch: -1\n", "coordinator.cloud_dispatch_batch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := writeCfg(t, tc.yaml)
			_, err := LoadCoordinatorConfigFrom(p)
			if err == nil {
				t.Fatalf("%s: expected load error, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.wantKey) || !strings.Contains(err.Error(), p) {
				t.Errorf("error %q must name both key %q and file %q", err.Error(), tc.wantKey, p)
			}
		})
	}
}

func TestResolveMaxWorktrees_Precedence(t *testing.T) {
	tests := []struct {
		name       string
		cfg        *Config
		coordCfg   *CoordinatorConfig
		wantVal    int
		wantSource string
	}{
		{
			name:       "default when neither set",
			cfg:        &Config{MaxWorktrees: DefaultMaxWorktrees},
			coordCfg:   &CoordinatorConfig{},
			wantVal:    DefaultMaxWorktrees,
			wantSource: "default",
		},
		{
			name:       "yaml overrides default",
			cfg:        &Config{MaxWorktrees: DefaultMaxWorktrees},
			coordCfg:   &CoordinatorConfig{MaxWorktrees: 6},
			wantVal:    6,
			wantSource: "yaml",
		},
		{
			name:       "flag overrides yaml",
			cfg:        &Config{MaxWorktrees: 9, MaxWorktreesFromFlag: true},
			coordCfg:   &CoordinatorConfig{MaxWorktrees: 6},
			wantVal:    9,
			wantSource: "flag",
		},
		{
			name:       "flag explicitly setting 3 overrides yaml",
			cfg:        &Config{MaxWorktrees: 3, MaxWorktreesFromFlag: true},
			coordCfg:   &CoordinatorConfig{MaxWorktrees: 6},
			wantVal:    3,
			wantSource: "flag",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			val, src := ResolveMaxWorktrees(tc.cfg, tc.coordCfg)
			if val != tc.wantVal || src != tc.wantSource {
				t.Fatalf("ResolveMaxWorktrees = (%d, %q), want (%d, %q)", val, src, tc.wantVal, tc.wantSource)
			}
		})
	}
}

type noopExecutor struct{ called int }

func (n *noopExecutor) ExecuteWithRetry(_ context.Context, _ *AnalyzedTask, _ *ExecuteOptions, _ int) (*ExecuteResult, error) {
	n.called++
	return &ExecuteResult{Success: true}, nil
}

func TestLocalExecuteTaskQueue_SkipsCloudLaneTasks(t *testing.T) {
	s, err := NewSQLiteStore(filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()

	reg := NewAgentRegistry()
	if err := reg.Register(&AgentConfig{
		ID:            "sprint-evaluator",
		Inbox:         "sprint-evaluator",
		Workspace:     "sunholo-data/ailang",
		ExecutionLane: LaneCloud,
	}); err != nil {
		t.Fatal(err)
	}

	if err := s.CreateTask(ctx, &TaskRecord{
		ID:      "task-cloud-1",
		AgentID: "sprint-evaluator",
		Title:   "evaluate PR",
		Content: "evaluate",
		Status:  TaskStatusPending,
	}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	exec := &noopExecutor{}
	d := &Daemon{
		taskStore:     s,
		agentRegistry: reg,
		executor:      exec,
		ctx:           ctx,
		logger:        log.New(&buf, "", 0),
	}

	if err := d.executeTaskQueue(); err != nil {
		t.Fatalf("executeTaskQueue: %v", err)
	}
	if exec.called != 0 {
		t.Fatalf("local executor was called %d times for a cloud-lane task, want 0", exec.called)
	}
	got, err := s.GetTask(ctx, "task-cloud-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != TaskStatusPending {
		t.Fatalf("cloud-lane task status = %s, want pending", got.Status)
	}
	if !strings.Contains(buf.String(), "execution_lane=cloud; left for the cloud coordinator") {
		t.Fatalf("expected cloud-lane skip log, got:\n%s", buf.String())
	}
}

func TestDispatchTasksCloud_EnforcesMaxConcurrentTasks(t *testing.T) {
	s, err := NewSQLiteStore(filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()

	reg := NewAgentRegistry()
	if err := reg.Register(&AgentConfig{
		ID:                 "designer",
		Inbox:              "designer",
		Workspace:          "sunholo-data/ailang",
		Provider:           "claude",
		MaxConcurrentTasks: 1,
	}); err != nil {
		t.Fatal(err)
	}

	// One task already queued (in flight), one task pending.
	for _, task := range []*TaskRecord{
		{ID: "t-inflight", AgentID: "designer", Title: "a", Content: "a", Status: TaskStatusQueued},
		{ID: "t-waiting", AgentID: "designer", Title: "b", Content: "b", Status: TaskStatusPending},
	} {
		if err := s.CreateTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}

	var buf bytes.Buffer
	d := &Daemon{
		taskStore:     s,
		agentRegistry: reg,
		coordConfig:   &CoordinatorConfig{CloudDispatchBatch: 5},
		ctx:           ctx,
		logger:        log.New(&buf, "", 0),
	}

	// Must hold t-waiting as pending BEFORE reaching pubsubPublisher (which is nil
	// here and would panic if the concurrency gate let it through).
	if err := d.dispatchTasksCloud(); err != nil {
		t.Fatalf("dispatchTasksCloud: %v", err)
	}
	got, err := s.GetTask(ctx, "t-waiting")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != TaskStatusPending {
		t.Fatalf("t-waiting status = %s, want pending when agent is at max_concurrent_tasks=1", got.Status)
	}
	if !strings.Contains(buf.String(), "at max_concurrent_tasks (1/1 in flight)") {
		t.Fatalf("expected max_concurrent_tasks log line, got:\n%s", buf.String())
	}
}

func TestAgentInFlightCount_DeduplicatesStoreAndSameTickClaims(t *testing.T) {
	inflight := []*TaskRecord{
		{ID: "t1", AgentID: "a"},
		{ID: "t2", AgentID: "b"},
	}
	claimed := map[string]map[string]struct{}{
		"a": {"t1": {}, "t3": {}},
	}
	if got := agentInFlightCount(inflight, claimed, "a", "t4"); got != 2 {
		t.Fatalf("agentInFlightCount = %d, want 2 (t1 deduplicated + t3)", got)
	}
	if got := agentInFlightCount(inflight, claimed, "a", "t1"); got != 1 {
		t.Fatalf("agentInFlightCount excluding self = %d, want 1 (only t3)", got)
	}
}

func TestCompareAndSetTaskStatus_StampsCompletedAtAndArmsCredentialLane(t *testing.T) {
	s, err := NewSQLiteStore(filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := context.Background()

	// Non-finishing status (running) does NOT stamp completed_at.
	if err := s.CreateTask(ctx, &TaskRecord{ID: "t-run", AgentID: "sprint-executor", Title: "x", Content: "x", Status: TaskStatusPending}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.CompareAndSetTaskStatus(ctx, "t-run", []TaskStatus{TaskStatusPending}, TaskStatusRunning); err != nil || !ok {
		t.Fatalf("CAS -> running: ok=%v err=%v", ok, err)
	}
	gotRun, _ := s.GetTask(ctx, "t-run")
	if gotRun.CompletedAt != nil {
		t.Fatalf("running task got non-nil completed_at: %v", gotRun.CompletedAt)
	}

	// Completion-failed task via CompletionHandler stamps completed_at AND arms
	// credentialLaneHolder so a sibling codex task waits out the retry window.
	d, laneStore := laneTestDaemon(t,
		&TaskRecord{ID: "t-fail-comp", AgentID: "sprint-executor", Title: "x", Content: "x", Status: TaskStatusQueued},
		&TaskRecord{ID: "t-sibling", AgentID: "sprint-planner", Title: "y", Content: "y", Status: TaskStatusPending},
	)
	handler := NewCompletionHandler(nil, laneStore, nil, d.agentRegistry, log.New(&bytes.Buffer{}, "", 0))
	if err := handler.handleCompletion(ctx, pubsub.TaskCompletion{
		TaskID:   "t-fail-comp",
		AgentID:  "sprint-executor",
		Status:   "failed",
		ErrorMsg: "signal: killed",
	}); err != nil {
		t.Fatalf("handleCompletion failed: %v", err)
	}

	failedTask, err := laneStore.GetTask(ctx, "t-fail-comp")
	if err != nil {
		t.Fatal(err)
	}
	if failedTask.Status != TaskStatusFailed {
		t.Fatalf("status = %s, want failed", failedTask.Status)
	}
	if failedTask.CompletedAt == nil {
		t.Fatalf("completion-failed task has nil CompletedAt; D-FLEET-39 retry window would be inert")
	}
	if time.Since(*failedTask.CompletedAt) > time.Minute {
		t.Fatalf("CompletedAt = %v looks stale", failedTask.CompletedAt)
	}

	holder, err := d.credentialLaneHolder(ctx, laneCodexSubscription, "t-sibling", map[string]string{})
	if err != nil {
		t.Fatalf("credentialLaneHolder: %v", err)
	}
	if !strings.HasPrefix(holder, "t-fail-comp ") {
		t.Fatalf("credentialLaneHolder = %q, want t-fail-comp holding codex lane during retry window", holder)
	}
}
