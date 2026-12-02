### Fixed — Codex executor honours tool_policy (2026-12-02)

The Codex executor now applies `Task.AllowedTools` instead of always running with
`--dangerously-bypass-approvals-and-sandbox`. One decision (`internal/executor/codex/permissions.go`)
serves the exec argv and the daemon's `thread/start`:

- no tool policy (`nil`): unchanged full access;
- a read-only list (Read, Grep, Glob, AilangRead, AilangCheck, BuiltinsSearch, ExamplesSearch,
  WebFetch, WebSearch): `--sandbox read-only` with `approval_policy="never"` and no bypass flag.
  WebFetch/WebSearch turn on Codex's hosted `web_search`; without them it is disabled. Question
  tasks on Codex now run this way;
- a list naming a write or shell tool (Write, Edit, Bash, AilangWrite, AilangEdit, AilangRun,
  AilangCLI, …), or an empty list: refused before Codex starts, naming the tools. The
  `ailang_only` and `lean` profiles are refused on Codex.

The daemon adapter's blanket refusal of every allowlist is replaced by the same decision.
`Result.ToolPolicy` now banks the sandbox a Codex run used.
