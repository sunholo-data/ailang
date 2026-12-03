package codex

import "testing"

// A codex exec session is ONE codex turn however much work it does. Turns must
// come back on the claude/agy scale: one per model response (each tool call,
// plus the final reply), or the dashboard's turns column shows every codex
// model as a single-shot solver.
func TestCodexTurnsCountModelResponses(t *testing.T) {
	body := `{"type":"thread.started","thread_id":"t1"}` + "\n" +
		`{"type":"turn.started"}` + "\n" +
		`{"type":"item.completed","item":{"type":"command_execution","command":"cat solution.ail"}}` + "\n" +
		`{"type":"item.completed","item":{"type":"file_change"}}` + "\n" +
		`{"type":"item.completed","item":{"type":"command_execution","command":"ailang run solution.ail"}}` + "\n" +
		`{"type":"item.completed","item":{"type":"agent_message","text":"done"}}` + "\n" +
		`{"type":"turn.completed","usage":{"input_tokens":5,"cached_input_tokens":0,"output_tokens":3}}` + "\n"
	res := runFakeCodexBody(t, body, "")
	if res.ToolCallCount != 3 {
		t.Fatalf("ToolCallCount = %d, want 3", res.ToolCallCount)
	}
	if res.NumTurns != 4 {
		t.Errorf("NumTurns = %d, want 4 (3 tool calls + the final reply)", res.NumTurns)
	}
}

func TestCodexModelTurns(t *testing.T) {
	for _, c := range []struct{ turnNum, tools, completed, want int }{
		{1, 0, 1, 1}, // answered with no tools
		{1, 5, 1, 6}, // the common case
		{1, 4, 0, 4}, // killed mid-turn after four tools
		{3, 0, 0, 3}, // old flat format: per-message turns stand
		{2, 3, 2, 5}, // a resumed session: two codex turns
	} {
		if got := codexModelTurns(c.turnNum, c.tools, c.completed); got != c.want {
			t.Errorf("codexModelTurns(%d,%d,%d) = %d, want %d", c.turnNum, c.tools, c.completed, got, c.want)
		}
	}
}
