package codex

// codexModelTurns reports turns on the same scale as the claude and agy
// executors: one per model response, i.e. each tool call plus the final reply
// of each completed codex turn. Codex's own "turn" is the whole `codex exec`
// session, so before 2026-12-03 every codex row banked agent_turns=1 however
// many tool calls it made, and the dashboard's turns column made codex models
// look like single-shot solvers next to claude (measured: claude-haiku-5-5
// banks turns = tool calls + 1 on 42/42 runs). Parallel tool calls in one
// response count once each, which claude does not; that is the residual gap.
// The old flat format (no turn.started) keeps its own per-message turn count.
func codexModelTurns(turnNum, toolCalls, completedTurns int) int {
	if t := toolCalls + completedTurns; t > turnNum {
		return t
	}
	return turnNum
}
