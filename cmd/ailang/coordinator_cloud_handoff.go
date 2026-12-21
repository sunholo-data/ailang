//go:build !ailang_lang

package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/sunholo-data/ailang/internal/config"
	"github.com/sunholo-data/ailang/internal/ops/executor"
)

// A clean end to a capped run (M-COUNTING-HOUSE-DISCIPLINE W6, M8).
//
// A run that stops on a cap keeps its work (the job commits and pushes the
// branch as usual, but opens no PR for unfinished work) and ends
// escalated/cap_reached. On a harness that can resume a finished session, one
// more turn writes handoff notes for whoever picks it up.
//
// Which harnesses can resume (the V26 spike, done by reading the executors):
//   - claude: yes. `--resume <session>` (claude.go), advertises CapSessionResume.
//   - opencode: the executor already passes `--session <id>` for a resumed
//     task, but does not advertise CapSessionResume and the session store is
//     not kept past the job; not enabled until that is proven.
//   - pi: sessions are written under a per-task --session-dir with an id, so a
//     resume is plausible; nothing in the executor resumes today.
//   - codex, motoko: no resume path in the executors.
//   - managed_agents: advertises CapSessionResume (interaction id), but it is
//     not a lane harness for these jobs.
//
// So only claude writes notes; the others end escalated with none.

var handoffNotesHarnesses = map[string]bool{"claude": true}

// handoffNotesMaxOutputTokens caps the notes turn's output (design default 4k).
const handoffNotesMaxOutputTokens = "4096"

// handoffNotesTimeout bounds the notes turn's wall clock.
const handoffNotesTimeout = "10m"

const handoffNotesPrompt = `You stopped because you reached a limit (%s) before finishing this task.
Do not continue the task, and do not change any files.
Write handoff notes for the person who picks this up, in plain prose, under 600 words:
what you were asked to do, what is done, what is not done, exactly where you stopped,
and the next step you would take.`

// runHandoffTurnFn is the notes turn; a seam for tests.
var runHandoffTurnFn = runHandoffTurn

func runHandoffTurn(ctx context.Context, workDir, provider, taskID, pluginDir, model, repoURL, sessionID, prompt string) (*executor.Result, error) {
	return runExecutorWith(ctx, workDir, provider, prompt, taskID, pluginDir, model, handoffNotesTimeout, repoURL, func(t *executor.Task) {
		t.Iteration = 2
		t.ResumeSessionID = sessionID
		t.ExtraEnv["CLAUDE_CODE_MAX_OUTPUT_TOKENS"] = handoffNotesMaxOutputTokens
	})
}

// capHandoffNotes runs the notes turn when the harness can resume, and returns
// the notes, or "" when there are none. Never fails the task: the escalation
// stands with or without notes.
func capHandoffNotes(ctx context.Context, workDir, provider, taskID, pluginDir, model, repoURL, signal string, res *executor.Result) string {
	if !handoffNotesHarnesses[provider] {
		fmt.Printf("execute-job: %s cannot resume a finished session — escalating without handoff notes\n", provider)
		return ""
	}
	if res == nil || res.SessionID == "" {
		fmt.Println("execute-job: no session id to resume — escalating without handoff notes")
		return ""
	}
	// On the guarded API-credit lane a cost cap is a hard money ceiling: a
	// further turn would spend past it.
	if signal == executor.CapSignalCostKilled && config.ClaudeCreditAccount() != "" {
		fmt.Println("execute-job: cost cap on the credit lane — no notes turn (it would spend past the budget)")
		return ""
	}
	r, err := runHandoffTurnFn(ctx, workDir, provider, taskID, pluginDir, model, repoURL, res.SessionID, fmt.Sprintf(handoffNotesPrompt, signal))
	if err != nil || r == nil {
		fmt.Fprintf(os.Stderr, "execute-job: handoff notes turn failed (escalating without notes): %v\n", err)
		return ""
	}
	return strings.TrimSpace(r.Output)
}
