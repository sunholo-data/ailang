# M-STD-PROCESS-EXEC-WITH: Per-Call `std/process.execWith` and Sandbox-Safe Embedder Config

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High — unblocks eliminating Python wrapper drivers in `ple-harness` and running pure IO/FS programs in tight OS sandboxes)
**Estimated**: ~12 hours (2 milestones)
**Source**: `inbox_1796667935576_50b45bdf` (2026-12-07, `ple-harness` long-horizon World runs)
**Dependencies**:
- [M-PROCESS-EXEC](../../implemented/v0_8_1/m-process-exec.md) (implemented)
- [M-PROCESS-MODES](m-process-modes.md) (orthogonal — `execWith` will inherit mode dispatch if/when M-PROCESS-MODES lands)

## Problem

Two friction points surfaced when moving `ple-harness` (3,425 lines of AILANG across 22 modules) off its 672-line Python outer driver (`driver/run.py`, `driver/world.py`) and running AILANG inside OS-level sandboxes:

1. **`std/process.exec(cmd, args)` has no per-call `env`, `cwd`, or `timeoutMs`.** Every child inherits the parent environment, `AILANG_FS_SANDBOX` as `cwd`, and the single global `--process-timeout` (default 30s). A driver that spawns `ailang-worldd` (15s), `uv pip install` (60s), `grade.py` (5m), and a child `ailang run` harness (60–360m) with a scrubbed environment (stripping vendor API keys on flat-rate runs while injecting `WORLD_SESSION` and `AILANG_FS_SANDBOX` into the child only) and distinct working directories cannot be written in AILANG today.
2. **`ailang run --caps IO,FS` stats `~/.ailang/config.yaml` even when embeddings are unused or `--embed-provider none` is passed.** Inside a tight OS sandbox where `~/.ailang/config.yaml` is unreadable (`EPERM`), even a minimal `std/io.println("ok")` program fails before execution with:
   `Error: embedding configuration: stat config file /Users/.../.ailang/config.yaml: operation not permitted`.

## Current Code & Gaps

Verified against `origin/dev` (`32b8bce71`):

- **`std/process.ail`** (`experimental` in `std/STABILITY.toml`): exports `exec(cmd: string, args: [string]) -> Result[ProcessOutput, ProcessError] ! {Process}` backed by `_process_exec`. No options-taking variant exists.
- **`internal/effects/process.go`** (`processExec`, lines 109–250):
  - Calls `pc.Authorize(cmdName, cmdArgs)` (allowlist + subcommand narrowing + path pinning).
  - Under `pc.Confined` (restricted `--policy` mode), rebuilds argv/env via `pc.confine(...)`.
  - Uses `pc.Timeout` for `context.WithTimeout`, sets `cmd.Dir = ctx.Env.Sandbox` if non-empty, leaves `cmd.Env = nil` (inherits parent) when unconfined.
- **`internal/effects/process_context.go`**: `ProcessContext` holds `Timeout`, `MaxOutput`, `Allowlist`, `HasAllowlist`, `Subcommands`, `Confined`.
- **`internal/builtins/process.go`**: registers `_process_exec`, `_process_spawn_process`, `_process_write_stdin`, `_process_close_stdin` (plus `_process_spawn_result` and `_process_cancel` in sibling files).
- **`internal/bytecode/effect_names.go`**: `EffectBuiltinNames` includes `__process_spawn_process`, `__process_write_stdin`, `__process_close_stdin`, `__process_cancel`, `__process_spawn_result`, but **not** `__process_exec` yet.
- **`cmd/ailang/main_run_semantic_store.go`** (`semanticStoreFlags.resolve`, lines 26–62): unconditionally calls `runner.ConfigureEmbedder(&opts, provider, model)` for every non-policy `ailang run`, regardless of `--caps`.
- **`internal/messaging/embedder_runtime.go`** (`LoadRuntimeEmbedConfig`, lines 17–38): calls `config.Load()` on line 18 (which stats `~/.ailang/config.yaml`) **before** checking whether `provider != nil && *provider == "none"`.

## Exact API & CLI Design

### 1. `std/process.execWith`

`std/process` is `experimental` in `std/STABILITY.toml`; adding new exported types and `execWith` is purely additive and non-breaking.

```ailang
-- std/process.ail

export type ProcessEnvVar = { key: string, value: string }

export type ExecOptions = {
  cmd: string,
  args: [string],
  env: [ProcessEnvVar],
  clearEnv: bool,
  cwd: string,
  timeoutMs: int
}

export func execWith(
  opts: ExecOptions
) -> Result[ProcessOutput, ProcessError] ! {Process} {
  _process_exec_with(opts)
}
```

**Field semantics:**
- **`cmd`, `args`**: Identical to `exec(cmd, args)` — no shell expansion, authorized through `pc.Authorize(cmd, args)` (allowlist, subcommand prefix, path pinning).
- **`env` & `clearEnv`**:
  - `clearEnv == true`: child starts from an empty environment (`cmd.Env = []string{}`) plus `env` entries in order (later entries override earlier ones for the same key).
  - `clearEnv == false`: child starts from `os.Environ()`, with `env` entries overriding matching keys (or appending new keys).
  - Invalid keys (empty string, containing `=` or `\x00`) or values containing `\x00` fail before spawn with `Err(SpawnFailed("invalid env var ..."))`.
  - Uses `[{ key: string, value: string }]` (matching `std/json` and `std/stream` record-list conventions) for deterministic ordering across evaluator and VM.
- **`cwd`**:
  - `""`: inherits `ctx.Env.Sandbox` if set, otherwise current process working directory (matches `exec`).
  - Non-empty when `ctx.Env.Sandbox == ""`: passed to `cmd.Dir` directly (missing/non-dir surfaces as `Err(SpawnFailed(...))` or `Err(PermissionDenied(...))`).
  - Non-empty when `ctx.Env.Sandbox != ""`: resolved relative to `ctx.Env.Sandbox` (or cleaned if absolute) and verified via `filepath.Rel` (and symlink resolution on existing parent) to stay within `ctx.Env.Sandbox`; escapes return `Err(NotAllowed("cwd escapes sandbox"))`.
- **`timeoutMs`**:
  - `0`: inherits `pc.Timeout` (`--process-timeout`, default 30s).
  - `> 0`: per-call timeout `time.Duration(timeoutMs) * time.Millisecond` (unconfined mode).
  - `< 0`: returns `Err(SpawnFailed("timeoutMs must be >= 0"))`.
- **Confined mode (`pc.Confined == true`, i.e. `--policy` restricted mode)**:
  - Fail-closed: `execWith` returns `Err(NotAllowed("execWith is not available under confined Process"))`, matching `spawnProcess` and `asyncExecProcess` so caller-supplied `env`/`cwd`/`timeoutMs` cannot bypass `process_confined.go` hardening.
- **Process group & `WaitDelay`**: Shared helper `runExecCommand(...)` used by both `processExec` and `processExecWith`, preserving `proctree.ConfigureContained(cmd)`, `cmd.WaitDelay = 5s`, `pc.MaxOutput`, `DEBUG_PROCESS=1`, and completion semantics (`Ok` for any exit code, `Err` for infra/signal/timeout).
- **WASM/JS (`//go:build js`)**: `process_wasm.go` returns `Err(SpawnFailed("process execution unavailable on js/wasm"))` (or registers no-op parity with `exec`).

### 2. Evaluator + Bytecode VM Parity

Append `"__process_exec"` and `"__process_exec_with"` to the end of `EffectBuiltinNames` in `internal/bytecode/effect_names.go` (append-only to preserve persisted numeric indices). `internal/vm/effects.go:callEffectBuiltin` converts the `ExecOptions` record via `BytecodeToEval`, invokes `spec.Impl(vm.Effects, converted)`, and converts `Result[ProcessOutput, ProcessError]` back via `EvalToBytecode` (using `stdADTTag` from `std/process.ail`).

### 3. Skip Embedding Config Stat When Unused or Disabled

1. **`internal/messaging/embedder_runtime.go` (`LoadRuntimeEmbedConfig`)**:
   - Before calling `config.Load()`, check: if `provider != nil && *provider == "none"`, validate `model == nil` (preserving `--embed-model needs an embedding provider` error) and return `EmbedConfig{Provider: "none"}, nil` immediately without touching `~/.ailang/config.yaml`.
2. **`cmd/ailang/main_run_semantic_store.go` & `cmd/ailang/main_run.go`**:
   - Pass the parsed `--caps` set (or `needsEmbedder bool`: true iff `caps` contains `AI`, `SharedIndex`, or `auto`, OR any `--embed-*` flag was explicitly set) into `semanticStoreFlags.resolve(...)`.
   - When `!needsEmbedder`, skip `runner.ConfigureEmbedder(...)` altogether. Pure `--caps IO,FS` or `--caps IO,Process` runs never stat `~/.ailang/config.yaml`.
   - When `--caps AI` is granted AND `--embed-provider none` is passed, rule (1) short-circuits before `config.Load()`.

## Implementation Plan

### Milestone 1: `std/process.execWith` (Core + VM Parity)
- `std/process.ail`: add `ProcessEnvVar`, `ExecOptions`, `execWith`.
- `internal/effects/process.go`: factor shared execution core `execCommand(ctx, cmdName, cmdArgs, envOverride, cwdOverride, timeoutOverride)` called by both `processExec` and `processExecWith`; register `RegisterOp("Process", "execWith", processExecWith)`.
- `internal/builtins/process.go`: register `_process_exec_with` with typed record signature matching `ExecOptions`.
- `internal/bytecode/effect_names.go`: append `"__process_exec"`, `"__process_exec_with"`.
- Update `.stdlib-golden/process.json` if golden iface tests require regeneration (`ailang iface std/process`).

### Milestone 2: Sandbox-Safe Embedder Config
- `internal/messaging/embedder_runtime.go`: short-circuit `provider == "none"` before `config.Load()`.
- `cmd/ailang/main_run_semantic_store.go` & `cmd/ailang/main_run.go`: skip `runner.ConfigureEmbedder` when neither `AI` nor `SharedIndex` (nor `auto`, nor explicit `--embed-*`) is requested.

## Acceptance Criteria & Tests

- **Unit tests (`internal/effects/process_test.go`)**:
  - `clearEnv: true` strips parent env vars and injects only `env` entries (`env` empty yields empty child env).
  - `clearEnv: false` preserves parent env and overrides/adds specified keys.
  - Invalid env key (`""`, `"A=B"`, `"A\x00B"`) returns `Err(SpawnFailed(...))`.
  - `cwd` changes working directory (`pwd` matches); under `AILANG_FS_SANDBOX`, relative subdir works and `../` escape returns `Err(NotAllowed(...))`.
  - `timeoutMs` overrides `pc.Timeout` (both shorter and longer than 30s default); `timeoutMs: 0` inherits `pc.Timeout`; `timeoutMs < 0` returns `Err(SpawnFailed(...))`.
  - `pc.Confined == true` returns `Err(NotAllowed(...))`.
  - Allowlist and subcommand narrowing (`git:status`) apply identically to `execWith`.
- **VM parity test (`internal/vm/` or `cmd/ailang/`)**: `execWith` produces identical `ProcessOutput` under evaluator and `--bytecode --strict-bytecode`.
- **Embed config tests (`internal/messaging/` + `cmd/ailang/`)**:
  - `LoadRuntimeEmbedConfig(&"none", nil)` succeeds even when `HOME` points to a `0000`-chmodded directory (no `stat` error).
  - `ailang run --caps IO,FS hello.ail` succeeds with `HOME` unreadable (no `stat ~/.ailang/config.yaml`).
  - `ailang run --caps AI --embed-provider none hello.ail` succeeds with `HOME` unreadable.
  - `ailang run --embed-provider none --embed-model foo ...` still returns `--embed-model needs an embedding provider`.
