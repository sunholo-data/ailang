# Codex Executor

OpenAI Codex CLI executor for AILANG. Implements the `executor.Executor`
interface as a subprocess driver around the [OpenAI Codex CLI](https://developers.openai.com/codex/cli/),
mirroring the `internal/executor/claude` and `internal/executor/gemini` packages.

## Status

- **Milestone**: M-EXEC-EXPAND / M1 (core) + M2 (registration)
- **Target version**: v0.15.0
- **Default model**: `gpt-5-codex`

## Registration

The Codex executor self-registers with the global executor factory via `init()`:

```go
package codex

func init() {
    Register()
}

func Register() {
    executor.GlobalFactory().Register("codex", func(cfg *executor.Config) (executor.Executor, error) {
        return New(cfg)
    })
}
```

As a result, **any Go file that blank-imports this package automatically
discovers Codex** through `executor.ExecutorProvider`, with no changes to the
coordinator. This matches the pattern already used by `claude` and `gemini`.

```go
// internal/coordinator/provider_executor.go
import _ "github.com/sunholo-data/ailang/internal/executor/codex"
```

## Command-line Flags

The executor invokes Codex in non-interactive mode, streaming NDJSON to stdout:

| Flag                                          | Purpose                                       |
| --------------------------------------------- | --------------------------------------------- |
| `exec`                                        | Non-interactive subcommand (one-shot run)     |
| `--json`                                      | Emit NDJSON events on stdout                  |
| `--skip-git-repo-check`                       | Allow running in non-git workspaces           |
| `--dangerously-bypass-approvals-and-sandbox`  | Full access: only when `Task.AllowedTools` is nil |
| `--sandbox read-only` + `-c approval_policy="never"` | A read-only `Task.AllowedTools` (see below) |
| `-c web_search="live"` / `"disabled"`         | Hosted web search on iff WebFetch/WebSearch is allowed |
| `--model <name>`                              | Select model (default `gpt-5-codex`)          |

### Tool policy (`Task.AllowedTools`)

Codex has no per-tool allowlist, so `permissions.go` (`resolveCodexPermissions`)
turns the allowlist into a sandbox, once, for both the exec argv and the daemon's
`thread/start`:

- `nil`: unchanged full access (bypass flag on exec, `danger-full-access` on the daemon).
- every name read-only (Read, Grep, Glob, AilangRead, AilangCheck, BuiltinsSearch,
  ExamplesSearch, plus WebFetch/WebSearch): `--sandbox read-only`, approval `never`,
  no bypass. Web tools enable Codex's hosted `web_search` (it runs provider-side, so it
  works under read-only; the shell still has no network).
- anything else, or an empty list: refused, naming the tools. `workspace-write` is not
  an exact match for Write/Edit/Bash, so it is never used.

The effective setting is banked on `Result.ToolPolicy`.

Example invocation:

```bash
codex exec --json --skip-git-repo-check \
  --dangerously-bypass-approvals-and-sandbox \
  --model gpt-5-codex \
  "write fizzbuzz in python"
```

**Source**: Flag surface documented at <https://developers.openai.com/codex/cli/>
and confirmed by the NDJSON fixture at `testdata/codex_response.jsonl`.

## Authentication

The subscription-first lane uses the ChatGPT login created by `codex login`.
On headless machines use `codex login --device-auth`. Keep each credential's
job stream serialized; shared credentials across workers require fleet-level
serialization or separate credentials (Phase 2 ops follow-up).

For subscription jobs, keep `OPENAI_API_KEY` absent and use a ChatGPT-mode
`auth.json` at `$CODEX_HOME/auth.json` or `~/.codex/auth.json`. The CLI owns refresh.
The executor's health check permits a cached login without an API key.

An explicitly selected API-key login is the **metered alternative**, not the
subscription lane. Do not assume a codex-shaped model name selects billing.

### AI-effect migration (Phase 1, #903)

AI-effect `codex*` model guesses now fail loudly, including `codex:<model>`.
Use `chatgpt/<model>` for the interim subscription provider. Its total HTTP
response deadline is 10 minutes, including continuously streaming output;
Go callers may override it with `chatgpt.WithTimeout`. Earlier context
cancellation still terminates requests. This absorbs the interim client
portion of #1259 without introducing another CLI timeout flag or environment
variable. A future CLI-backed provider requires the separately approved Phase 2.

Explicit registry `provider: openai` remains the metered API lane (for example,
`gpt5-2-codex`). Mission `codex:<model>` executor pins still select the Codex CLI;
they do not pass through AI-effect model guessing.

## Event Schema

Codex uses a **flat** NDJSON schema, distinct from Claude/Gemini's nested
`stream_event` wrapping. See `internal/executor/codex_compat_test.go` for the
compatibility analysis. Event types handled:

| Type                                   | Handling                                      |
| -------------------------------------- | --------------------------------------------- |
| `session` / `session_start` / `init`   | Capture session id, start turn span           |
| `message`                              | Emit text, accumulate cumulative token totals |
| `tool_use` / `tool_call`               | Increment `ToolCallCount`, fire handler       |
| `tool_result`                          | Fire handler with output                      |
| `result` / `turn_complete` / `message_stop` | Mark success, finalize tokens             |

**Unknown event types** are preserved in `Result.ProviderData["codex_events"]`
as the original raw event map, so schema drift does not break the executor.

### Token Semantics

Codex emits **cumulative** `tokens_used` in each `message` event (matching
OpenAI API usage semantics), not per-turn deltas. The parser takes `max(…)`
rather than summing, so the final totals reflect the cumulative state from the
last event, not a double-counted sum.

#### Cache counters are a SUBSET of input

`turn.completed.usage.cached_input_tokens` is part of `input_tokens`, not in
addition to it (OpenAI Responses API semantics) — the **opposite** of opencode,
whose cache counters are exclusive. The executor therefore *splits* rather than
adds (`splitCodexInputTokens`):

```
Result.InputTokens          = input_tokens - cached_input_tokens
Result.CacheReadInputTokens = cached_input_tokens
```

This is total-preserving, which matters because the eval harness banks
agent-mode input as `InputTokens + CacheCreationInputTokens +
CacheReadInputTokens` — adding the cached count on top would inflate it.
Codex reports no cache-*creation* counter, so `CacheCreationInputTokens`
stays 0.

> Not verified against a real codex stream: this repo's only codex fixture is
> synthetic and carries no `usage` block. Re-check when a real capture lands.

### Finish Reason

**The codex CLI's `exec --json` stream exposes no model-level stop reason**, in
either schema generation:

- New format: `turn.completed` carries only a `usage` block.
- Old flat format: `result` carries a `status` field observed only as
  `"success"` — and only in the synthetic fixture, so the failure vocabulary is
  unknown. It is not modeled as a typed field; it survives only in
  `ProviderData["codex_events"]`.

So `Result.FinishReason` from this executor reports what the **executor**
observed (`stop` = terminal event arrived and the process exited cleanly,
plus `timeout` / `cost_exhausted` / `error`), never what the **model** decided.
A codex run that refused the task, tripped a content filter, or truncated at
the token cap is indistinguishable from a clean finish at this layer — and,
separately, `Success` is likewise just "a terminal event arrived".

Closing that gap requires capturing a real `codex exec --json` stream including
a deliberately failing run, not extending the parser against the synthetic
fixture.

## Cost Model

`gpt-5-codex`: `$1.25 / $10.00` per 1M tokens (input / output).

| Token kind | Cost per 1K |
| ---------- | ----------- |
| Input      | `$0.00125`  |
| Output     | `$0.0100`   |
| Cache read | `$0.000125` |

**Source**: <https://platform.openai.com/docs/pricing> (`gpt-5-codex`).

Update the `CostModel()` method in `codex.go` if pricing changes.

## Configuration

Codex is exposed through the shared `executor.Config` struct:

```go
cfg := &executor.Config{
    CodexPath:      "codex",            // Path to codex CLI binary
    CodexModel:     "gpt-5-codex",      // Default model
    TimeoutSeconds: 300,                // Hard ceiling per task
}
```

Per-task overrides via `executor.Task.Model` take precedence over the config
default.

## Timeouts

- **Hard ceiling**: `task.Timeout` or `cfg.TimeoutSeconds` (default 5 min).
  Kills the subprocess when exceeded, returns `Success: false`.
- **Idle timeout**: `task.IdleTimeout` (default 3 min). Kills the subprocess
  when no stdout activity for the full window; resets on every event.

Both timeouts are implemented using `time.NewTimer` + `sync/atomic` for the
last-activity clock.

## Health Check

`HealthCheck(ctx)` runs `codex --version`:

- Binary missing → returns error (`install with: npm i -g @openai/codex`)
- Binary present but `--version` fails → returns error
- Binary OK, `OPENAI_API_KEY` unset → warns under `DEBUG_AGENT=1`, does not fail
- Binary OK → returns `nil`

## Known Limits

- **No session resumption**: `executor.Task.ResumeSessionID` is accepted but
  currently unused. Codex CLI does not expose a resume flag.
- **No plugin/skill install flow**: unlike Claude Code, Codex has no plugin
  directory surface. `task.PluginDirs` and `task.Plugins` are ignored.
- **`--dangerously-bypass-approvals-and-sandbox` is used only for an
  unrestricted task** (`Task.AllowedTools` nil). Any restricted tool policy runs
  read-only or is refused; see "Tool policy" above.
- **Non-JSON stdout preamble** (e.g. `"Creating GCP exporters…"`) is tolerated:
  the parser skips lines that do not start with `{`.

## Testing

```bash
go test ./internal/executor/codex/...        # unit + mock-binary integration
go test -cover ./internal/executor/codex/... # expect ≥ 70% coverage
```

The test suite uses a POSIX shell script as a fake `codex` binary that replays
the fixture at `testdata/codex_response.jsonl`. No real OpenAI account or
network access is required to run the tests.

## References

- **Design doc**: `design_docs/planned/v0_15_0/m-exec-expand-codex-opencode.md`
- **Sprint plan**: `design_docs/planned/v0_15_0/m-exec-expand-codex-opencode-sprint-plan.md`
- **Compat test**: `internal/executor/codex_compat_test.go`
- **Codex CLI docs**: <https://developers.openai.com/codex/cli/>
- **Pricing**: <https://platform.openai.com/docs/pricing>
