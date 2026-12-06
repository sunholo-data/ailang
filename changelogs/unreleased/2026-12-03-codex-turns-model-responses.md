### Fixed — Codex agent runs report real turn counts

The codex executor banked `agent_turns = 1` on every run, because codex reports the whole `codex exec` session
as one turn, however many tool calls it makes. The dashboard's turns column therefore showed every GPT-6 model
as a single-shot solver beside Claude (3–10 turns) and agy (5–29). Turns now count one per model response,
each tool call plus the final reply, which is the scale the claude executor already uses (turns = tool calls
+ 1 on 42/42 Haiku runs). Parallel tool calls in one response still count once each, which claude does not.
The 191 banked codex rows feeding the dashboard were rescored from their recorded tool-call counts and carry
an `agent_turns_rescored` note.
