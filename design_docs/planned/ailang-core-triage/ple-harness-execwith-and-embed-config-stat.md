# ple-harness episode report: std/process `execWith` (env/cwd/timeoutMs) + embed config stat on pure IO/FS runs

- **Date**: 2026-12-07
- **Class**: feature (finding 1) + bug (finding 2) — one episode report, two findings
- **Recommend**: design-doc (both findings)
- **Searched**: `execWith`, `clearEnv`, `per-call env`, `per-call cwd`, `process-timeout`, `#2035`/`#2036`, `embed-provider`, `embedding configuration`, `config.yaml`, `ailang-native-harness`, `driver/run.py`; also `ls design_docs/planned/` (87 existing triage rows reviewed for process/env/embed/sandbox/config matches). For finding 1 the adjacent docs exist but none rules on this surface (see below); for finding 2 no existing doc found — **none found**.

## Why

Both findings come from ple-harness long-horizon World runs on v1.0.0-rc.5 (commit 109f119), reported via the coordinator directive. I located the exact mechanism for each; both exceed the direct-fix thresholds and both have more than one acceptable remedy, so both route to design docs.

### Finding 1 — `execWith({cmd, args, env, clearEnv, cwd, timeoutMs})` (feature → design-doc)

The request is real and the motivation is measured: ple-harness is 3,425 lines of AILANG across 22 modules, yet its 672-line outer driver (`driver/run.py`, `driver/world.py`) must stay Python because `std/process.exec(cmd, args)` inherits the parent env, the `AILANG_FS_SANDBOX` cwd, and the single global `--process-timeout`. The driver needs per-child env scrubbing (strip vendor API keys on flat-rate runs, inject `WORLD_SESSION` + `AILANG_FS_SANDBOX` into the child only), distinct working directories, and distinct timeouts (ailang-worldd 15s, `uv pip install` 60s, grade.py 5m, child harness 60–360m).

Prior art found, none covering it:

- [m-process-modes.md (planned v1.1.0)](../../planned/v1_1_0/m-process-modes.md) explicitly defers exactly this surface: "Per-call env vars — orthogonal; future Process API extension" and "Per-call cwd — orthogonal; future Process API extension" (~lines 249–250, repeated at ~300). It is about replay modes, not the exec signature, so it is *adjacent*, not a ruling.
- [m-process-exec.md (implemented v0.8.1)](../../implemented/v0_8_1/m-process-exec.md) sketched a partial future surface — `execWithEnv(cmd, args, env: [{key, value}])` (~line 481) — but never designed it.
- D-TRIAGE-38 in [triage-mission.md](../../triage-mission.md):**180** records an attended ruling (2026-11-09) on #2036/#2035 (per-call timeout override): "exact public type/API needs design approval and stdlib freeze review." `timeoutMs` sits squarely in that neighborhood.

Why not direct-fix:

- v1.0.0 is at rc.5 with the stdlib frozen (`std/STABILITY.toml`); a new exported builtin plus an options record is public surface → row 4.
- There is more than one acceptable shape → row 3: single `execWith` options record vs separate `execWithEnv`/`execWithCwd` functions; `clearEnv` semantics vs the existing confined/allowlist mode (`internal/effects/process.go`); how `timeoutMs` composes with the global `--process-timeout`; and the trace-identity-key question M-PROCESS-MODES already flags as Design-Freeze-worthy (identity key on `cmd+args+cwd+env`, ~lines 81/271) — a per-call env/cwd API directly widens that key's blast radius.

### Finding 2 — `ailang run --caps IO,FS` stats `~/.ailang/config.yaml` even with `--embed-provider none` (bug → design-doc)

Mechanism located:

1. `cmd/ailang/main_run_semantic_store.go` (`ConfigureEmbedder` call, ~line 60) runs **unconditionally** on every `ailang run`, regardless of granted caps or the `--embed-provider` flag.
2. `internal/messaging/embedder_runtime.go` (`LoadRuntimeEmbedConfig`) calls `config.Load()` at ~line 18 **before** the provider resolution that short-circuits `"none"`.
3. `internal/config/file.go` wraps only a missing file as `ErrConfigNotFound`; a file that *exists but is unreadable* (OS sandbox: stat/read permission denied) propagates as a different error, which surfaces as `Error: embedding configuration: stat config file ...: operation not permitted` — aborting a pure IO/FS program before execution.

Note the existing test `internal/runner/handlers_embed_test.go` (~line 63) already asserts that `--embed-provider none` yields no error and a nil embedder — the intent exists; the ordering defeats it in sandboxes where the config file is present but unreadable.

Why not direct-fix (and why the report's own two proposed remedies are not automatically the fix):

- There is more than one acceptable remedy → row 3: (a) defer `config.Load()` until after explicit `--embed-provider` resolution and skip the file entirely for `"none"`; (b) gate the `ConfigureEmbedder` call site in `cmd/ailang` on AI/SharedIndex caps actually being granted; (c) keep loading the file but only escalate *permission* errors when the embeddings section is genuinely required. They differ in whether a user with a malformed config and `--caps AI` still gets a hard error.
- It changes when/if `~/.ailang/config.yaml` is read — a CLI/config-loading contract change → row 4 — and must respect the repo's no-silent-fallback guardrail: a permission error must still surface loudly when embeddings are actually in play; the fix cannot become "swallow stat errors."

## What a design doc must decide

- Finding 1: exact builtin name and options-record shape; `clearEnv` vs allowlist-merge semantics; `timeoutMs` interaction with global `--process-timeout` and confined mode; trace/transcript identity key extension (cwd+env inclusion) and its replay consequences; stdlib freeze amendment for v1.0.x vs deferral to v1.1.0 alongside M-PROCESS-MODES; relationship to open issues #2035/#2036.
- Finding 2: which of the three gating shapes; whether cap-gated or flag-gated; error-surfacing contract when the config is unreadable but embeddings are required; test matrix for sandboxed stat failures (present-but-unreadable vs missing vs malformed).
