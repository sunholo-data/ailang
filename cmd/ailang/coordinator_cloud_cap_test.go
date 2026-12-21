//go:build !ailang_lang

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/ops/coordinator"
	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// TST-CHD-09 (job half, and the completion the coordinator reads): a capped
// claude run and a capped pi run both keep their work on a pushed branch,
// open no PR, and report a cap; the claude run carries notes from one resumed
// turn and the pi run carries none. A newer coordinator reads both as
// escalated, never failed.
func TestCappedRunsEscalateAndOnlyClaudeWritesNotes(t *testing.T) {
	for _, c := range []struct {
		provider, finish string
		execErr          error
		wantSignal       string
		wantNotes        bool
	}{
		{"claude", "max_turns", errors.New("claude task failed: error_max_turns"), executor.CapSignalStepExhausted, true},
		// No error string: before M8 this was published completed and opened as a PR.
		{"pi", executor.FinishLength, nil, executor.CapSignalLength, false},
	} {
		t.Run(c.provider, func(t *testing.T) {
			f := newShadowJobFixture(t)
			t.Setenv(config.EnvTaskShadow, "false")
			t.Setenv(config.EnvClaudeCreditAccount, "")
			runExecutorFn = func(_ context.Context, wd, _, _, _, _, _, _, _ string) (*executor.Result, error) {
				if err := os.WriteFile(filepath.Join(wd, "half.ail"), []byte("-- halfway\n"), 0o644); err != nil {
					return nil, err
				}
				return &executor.Result{FinishReason: c.finish, SessionID: "sess-1", Error: "capped"}, c.execErr
			}
			var resumed []string
			old := runHandoffTurnFn
			t.Cleanup(func() { runHandoffTurnFn = old })
			runHandoffTurnFn = func(_ context.Context, _, provider, _, _, _, _, session, prompt string) (*executor.Result, error) {
				resumed = append(resumed, provider+":"+session)
				if !strings.Contains(prompt, c.wantSignal) {
					t.Errorf("the notes prompt does not name the cap: %q", prompt)
				}
				return &executor.Result{Output: "Done: parser. Not done: tests. Next: run make test-changed."}, nil
			}

			branch, res, ev, err := executeCloudTask(context.Background(), "task-cap", "pkg-x", f.repoURL, "dev", "do it", c.provider, "", "m", "1m")
			if err != nil {
				t.Fatalf("a capped run is not a job failure: %v", err)
			}
			if ev.CapSignal != c.wantSignal {
				t.Fatalf("cap signal %q, want %q", ev.CapSignal, c.wantSignal)
			}
			if got := len(resumed) == 1 && ev.HandoffNotes != ""; got != c.wantNotes {
				t.Fatalf("notes=%q resumed=%v, want notes: %v", ev.HandoffNotes, resumed, c.wantNotes)
			}
			if f.prCalls != 0 {
				t.Fatalf("opened %d PR(s) for unfinished work", f.prCalls)
			}
			if out := runGit(t, f.remote, "branch", "--list", branch); !strings.Contains(out, branch) {
				t.Fatalf("the capped run's work was not pushed to %s", branch)
			}

			completion := buildCloudCompletion("task-cap", "pkg-x", "failed", coordinator.ReasonCapReached+": "+ev.CapSignal, branch, res, ev, "")
			outcome, esc, ok := coordinator.CompletionOutcomeOf(completion)
			if !ok || outcome != coordinator.OutcomeEscalated || esc == nil || esc.Signal != c.wantSignal || (esc.Notes != "") != c.wantNotes {
				t.Fatalf("coordinator reads %s %+v (ok=%v), want escalated", outcome, esc, ok)
			}
		})
	}
}

// A run that failed for any other reason still fails, and nothing resumes it.
func TestUncappedFailureStillFails(t *testing.T) {
	f := newShadowJobFixture(t)
	_ = f
	t.Setenv(config.EnvTaskShadow, "false")
	runExecutorFn = func(context.Context, string, string, string, string, string, string, string, string) (*executor.Result, error) {
		return &executor.Result{FinishReason: executor.FinishTimeout, SessionID: "s"}, errors.New("claude task failed: timeout")
	}
	old := runHandoffTurnFn
	t.Cleanup(func() { runHandoffTurnFn = old })
	runHandoffTurnFn = func(context.Context, string, string, string, string, string, string, string, string) (*executor.Result, error) {
		t.Fatal("a timeout was resumed for notes")
		return nil, nil
	}
	if _, _, ev, err := executeCloudTask(context.Background(), "task-to", "pkg-x", f.repoURL, "dev", "do it", "claude", "", "m", "1m"); err == nil || ev.CapSignal != "" {
		t.Fatalf("a timeout must stay a failure: err=%v cap=%q", err, ev.CapSignal)
	}
}

// On the guarded credit lane a cost cap is a money ceiling: no notes turn.
func TestCostCapOnCreditLaneWritesNoNotes(t *testing.T) {
	t.Setenv(config.EnvClaudeCreditAccount, "anthropic-api-credits")
	old := runHandoffTurnFn
	t.Cleanup(func() { runHandoffTurnFn = old })
	runHandoffTurnFn = func(context.Context, string, string, string, string, string, string, string, string) (*executor.Result, error) {
		t.Fatal("resumed past a hard credit budget")
		return nil, nil
	}
	if n := capHandoffNotes(context.Background(), "", "claude", "t", "", "", "", executor.CapSignalCostKilled, &executor.Result{SessionID: "s"}); n != "" {
		t.Fatalf("notes %q", n)
	}
}

// The status the job publishes: a capped run is "failed" plus the cap (so an
// older coordinator records what it always did), an error is failed, and a
// clean run is classified as before.
func TestJobCompletionStatus(t *testing.T) {
	t.Setenv(config.EnvAcknowledgeOnly, "")
	if s, m := jobCompletionStatus("t", nil, gitEvidence{CapSignal: "length", ChangedFiles: []string{"a"}}, nil); s != "failed" || m != "cap_reached: length" {
		t.Fatalf("capped: %s %q", s, m)
	}
	if s, m := jobCompletionStatus("t", errors.New("boom"), gitEvidence{}, nil); s != "failed" || m != "boom" {
		t.Fatalf("error: %s %q", s, m)
	}
	if s, m := jobCompletionStatus("t", nil, gitEvidence{}, &executor.Result{Error: "registry cache missing"}); s != "failed" || m != "registry cache missing" {
		t.Fatalf("zero-diff executor error: %s %q", s, m)
	}
	if s, _ := jobCompletionStatus("t", nil, gitEvidence{ChangedFiles: []string{"a"}}, nil); s != "completed" {
		t.Fatalf("clean run: %s", s)
	}
}
