//go:build !ailang_lang

package main

import (
	"context"
	"errors"
	"os/exec"
	"testing"

	"github.com/sunholo-data/ailang/internal/ops/coordinator"
	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// fakeMerger answers FindPRForBranch from a script of results, one per call.
type fakeMerger struct {
	finds  []findResult
	merges int
}

type findResult struct {
	pr  *messaging.PullRequest
	err error
}

func (f *fakeMerger) FindPRForBranch(string, string) (*messaging.PullRequest, error) {
	r := f.finds[0]
	f.finds = f.finds[1:]
	return r.pr, r.err
}

func (f *fakeMerger) MergePR(string, int, string, string) error { f.merges++; return nil }

type memLedger map[string]coordinator.FinalizationLedger

func (m memLedger) GetTaskFinalization(_ context.Context, id string) (coordinator.FinalizationLedger, error) {
	return m[id], nil
}

func (m memLedger) SetTaskFinalization(_ context.Context, id string, l coordinator.FinalizationLedger) error {
	m[id] = l
	return nil
}

func TestMergeUnderIntentReadBack(t *testing.T) {
	open := &messaging.PullRequest{Number: 9, HeadRefName: "coordinator/task-m", Files: []string{"a.md"}}
	for _, c := range []struct {
		name    string
		finds   []findResult
		merges  int
		outcome string
		wantErr bool
	}{
		{"merged", []findResult{{open, nil}, {nil, nil}}, 1, coordinator.PROutcomeMerged, false},
		{"auto pending", []findResult{{open, nil}, {open, nil}}, 1, coordinator.PROutcomeMergePending, false},
		{"read-back failed", []findResult{{open, nil}, {nil, errors.New("gh down")}}, 1, coordinator.PROutcomeUnknown, true},
		{"settled since listing", []findResult{{nil, nil}}, 0, "", true},
		{"pre-read failed", []findResult{{nil, errors.New("gh down")}}, 0, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			gh := &fakeMerger{finds: c.finds}
			store := memLedger{}
			outcome, err := mergeUnderIntent(context.Background(), gh, store, "o/r", open, "task-m", "s", "b")
			if gh.merges != c.merges || outcome != c.outcome || (err != nil) != c.wantErr {
				t.Fatalf("merges=%d outcome=%q err=%v", gh.merges, outcome, err)
			}
			if len(store["task-m"]) != 1 {
				t.Fatalf("the merge intent was not recorded in the ledger: %+v", store["task-m"])
			}
			// M10: a merge left waiting on checks carries a bounded wait; nothing else does.
			for _, e := range store["task-m"] {
				if waiting := e.Await != "" && !e.AwaitUntil.IsZero(); waiting != (c.outcome == coordinator.PROutcomeMergePending) {
					t.Fatalf("outcome %q recorded wait %v: %+v", c.outcome, waiting, e)
				}
			}
		})
	}
}

// TST-CHD-02 (job half): the wrapper does not open a PR for a branch whose PR
// already merged, and that is not a task failure.
func TestOpenPRUnderIntentSkipsLandedBranch(t *testing.T) {
	dir := gitRepo(t)
	if out, err := exec.Command("git", "-C", dir, "update-ref", "refs/remotes/origin/main", "HEAD").CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	write(t, dir, "docs/x.md", "x")
	exec.Command("git", "-C", dir, "add", "-A").Run()
	exec.Command("git", "-C", dir, "commit", "-qm", "work").Run()

	old := settledPRLookupFn
	t.Cleanup(func() { settledPRLookupFn = old })

	settledPRLookupFn = func(context.Context, string, string, string) (*coordinator.LandedPR, error) {
		return &coordinator.LandedPR{Number: 3, State: "MERGED"}, nil
	}
	rec, opened, err := openPRUnderIntent(context.Background(), "tok", "o", "r", "coordinator/task-l", "main", "task-l", dir, func() (string, error) {
		t.Fatal("opened a PR for a branch that already landed")
		return "", nil
	})
	if err != nil || opened || rec.Reason != "ineligible_already_landed" {
		t.Fatalf("rec=%+v opened=%v err=%v", rec, opened, err)
	}

	settledPRLookupFn = func(context.Context, string, string, string) (*coordinator.LandedPR, error) {
		return nil, errors.New("503")
	}
	rec, _, err = openPRUnderIntent(context.Background(), "tok", "o", "r", "coordinator/task-l", "main", "task-l", dir, func() (string, error) {
		t.Fatal("opened a PR on unread facts")
		return "", nil
	})
	if err == nil || rec.Reason != coordinator.PROutcomeUnknown {
		t.Fatalf("a failed read must be outcome_unknown and fail the open: rec=%+v err=%v", rec, err)
	}
}
