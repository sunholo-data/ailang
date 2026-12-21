//go:build !ailang_lang

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/ops/executor"
)

type capsOnlyExec struct {
	executor.Executor
	caps []executor.Capability
}

func (c capsOnlyExec) Capabilities() []executor.Capability { return c.caps }

// The header goes in the system role where the executor can append to its
// own system prompt (never replacing it), and ahead of the directive otherwise.
func TestDeliverShiftFacts(t *testing.T) {
	claude := &executor.Task{Directive: "do it"}
	deliverShiftFacts(capsOnlyExec{caps: []executor.Capability{executor.CapAppendSystemPrompt}}, claude, "FACTS")
	if claude.AppendSystemPrompt != "FACTS" || claude.Directive != "do it" || claude.SystemPrompt != "" {
		t.Fatalf("claude task %+v", claude)
	}
	pi := &executor.Task{Directive: "do it"}
	deliverShiftFacts(capsOnlyExec{}, pi, "FACTS")
	if !strings.HasPrefix(pi.Directive, "FACTS\n") || !strings.HasSuffix(pi.Directive, "do it") || pi.AppendSystemPrompt != "" {
		t.Fatalf("pi task %+v", pi)
	}
	none := &executor.Task{Directive: "do it"}
	deliverShiftFacts(capsOnlyExec{}, none, "")
	if none.Directive != "do it" {
		t.Fatalf("an empty header changed the task: %+v", none)
	}
}

// header_version is banked on the run when the agent ran under a header, and
// absent when no header was dispatched.
func TestHeaderVersionIsBankedOnTheRun(t *testing.T) {
	for _, c := range []struct{ header, version, want string }{
		{"SHIFT FACTS (sf-1)", "sf-1", "sf-1"},
		{"", "", ""},
	} {
		f := newShadowJobFixture(t)
		_ = f
		t.Setenv(config.EnvTaskShadow, "false")
		t.Setenv(config.EnvShiftFacts, c.header)
		t.Setenv(config.EnvShiftFactsVersion, c.version)
		runExecutorFn = func(_ context.Context, wd, _, _, _, _, _, _, _ string) (*executor.Result, error) {
			return &executor.Result{NumTurns: 1}, os.WriteFile(filepath.Join(wd, "w.txt"), []byte("w\n"), 0o644)
		}
		_, res, ev, err := executeCloudTask(context.Background(), "task-hv", "pkg-x", f.repoURL, "dev", "do it", "pi", "", "m", "1m")
		if err != nil {
			t.Fatal(err)
		}
		if ev.HeaderVersion != c.want {
			t.Fatalf("header %q: banked %q, want %q", c.header, ev.HeaderVersion, c.want)
		}
		if got := buildCloudCompletion("task-hv", "pkg-x", "completed", "", "b", res, ev, "").HeaderVersion; got != c.want {
			t.Fatalf("completion header_version %q, want %q", got, c.want)
		}
	}
}
