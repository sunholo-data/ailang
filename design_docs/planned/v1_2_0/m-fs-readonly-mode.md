# Read-Only Filesystem Capability Mode (`FS[mode=read]`)

**Status**: Planned
**Target**: v1.2.0
**Priority**: P1 (Medium — least-privilege capability hardening for sandboxed tools and pipelines)
**Estimated**: M1 ~2 days; M2 ~4 days (optional type-level follow-up)
**Dependencies**: None (builds directly on existing `fileguard.Protection` / `fsCheckProtection` seam in `internal/effects/fs_root.go`)
**Change class**: **Runtime capability / effect-system change — security-sensitive** (`internal/effects/` and, for M2, `internal/types/` are treated as security- and semantics-sensitive per AGENTS.md; quorum review recommended before sprint planning)

**Source**: GitHub issue #2590 (sunholo-data/ailang); reported by `docparse` maintainers.

## Problem Statement

AILANG grants the `FS` capability monolithically. A program, MCP tool, or `ailang run --policy` lane that only needs to read files, list directories, or inspect paths must be given full `--caps FS` — which simultaneously authorizes `writeFile`, `writeFileBytes`, `appendFile`, `mkdir`, `mkdirAll`, `removeFile`, `renameFile`, and archive extraction writes via `std/tar` / `std/zip`.

Existing mitigations do not express read-only filesystem access cleanly:
- **Sandbox confinement (`AILANG_FS_SANDBOX` / `fs_sandbox`)** restricts *where* operations land (`internal/effects/fs_root.go`), not *whether* mutations are allowed.
- **Deny patterns (`fs_deny_write` in `internal/policy/policy.go:74`, `EffEnv.DenyWrite` in `internal/effects/context.go:180`)** block matching relative paths inside a sandbox, which is awkward for unsandboxed CLI runs (`--caps FS`), requires listing `**` everywhere (and interacts poorly with ancestor checks and move rules), and has no `--caps` flag equivalent.
- **No `FS` parameter schema exists today**: `effectSchema` in `internal/types/effects.go:40-58` allows explicit parameters only on `Declassify[label]`, `Rand[mode]`, `AI[mode, scope]`, and `Net[scope]`. Passing `FS[mode=read]` in source fails with `EFF_PARAMS_NOT_SUPPORTED` (`internal/types/effects.go:108-117`).
- **No `--caps` parameter parsing exists today**: `runner.GrantCapabilities` (`internal/runner/caps.go:101-124`) splits on commas and rejects any token failing `types.IsKnownEffect(capName)`.

**Note on issue wording vs. current `std/fs.ail`**: the issue mentions `stat`, but `std/fs.ail` currently has no `stat` export (verified across `std/fs.ail` and `RegisterOp("FS", ...)`). Metadata queries are `fileExists`, `isDir`, `isFile`, and `listDir`.

**Impact**: any read-only analyzer, document parser (`docparse`), linter, or confined agent tool must hold write/delete authority over the sandbox (or host FS) solely to read input files.

## Goals

1. **Least-privilege runtime grant (M1)**: callers can run any FS-reading program with read-only filesystem authority via `--caps FS[mode=read]` (and policy `fs_read_only = true` in `internal/policy/policy.go`), refusing every FS mutation before any syscall executes.
2. **One choke point, zero bypasses**: enforce read-only mode through the existing `EffContext.fsCheckProtection` path (`internal/effects/fs_root.go:155`), covering all 16 mutating `RegisterOp("FS", ...)` handlers, `tar`/`zip` builtins (`ctx.FSCreate`, `ctx.FSWriteFile`, `ctx.FSMkdirAll`, `ctx.FSRemove`), and close the direct-`os` bypass in `ai_image.go` / `ai_host.go` / `ai_stub_fixtures.go`.
3. **Structured, fail-loud refusal**: mutating operations fail with unallocated error code `E_FS_READ_ONLY` (panicking ops return the error; `*Result` ops return `Err("...: E_FS_READ_ONLY: ...")`, matching `E_FS_PROTECTED` conventions in `internal/effects/fs_write.go` and `internal/effects/fs_dir.go`).
4. **Optional type-level attestation (M2)**: allow functions to declare `! {FS[mode=read]}` with safe sub-effecting (`FS[mode=read]` subsumes read-only requirements; bare `FS` subsumes `FS[mode=read]`) following the `Rand[mode]` / `Net[scope]` precedents in `internal/types/effect_subsumption.go` and `internal/effects/net_scope.go`.

## Non-Goals

- No change to `AILANG_FS_SANDBOX` / `fileguard.Root` containment rules (orthogonal: sandbox controls *where*, mode controls *whether*).
- No breaking change to bare `--caps FS` or bare `! {FS}` — existing programs remain read-write by default.
- No per-path allow/deny ACLs beyond existing `fs_deny_write` (that remains in `internal/policy/policy.go`).
- No new `std/fs.stat` builtin (out of scope; would be a separate stdlib addition).
- No removal of `fs_deny_write` — `fs_read_only` complements it for the common whole-filesystem read-only case.

## Complete FS Operation Inventory (Verified)

Verified against `std/fs.ail` (30 exported functions) and `internal/effects/` (25 `RegisterOp("FS", ...)` registrations).

### Read / Query Operations (allowed under `FS[mode=read]`)

| `std/fs.ail` export | Line | Registered FS op | Handler | Notes |
|---|---|---|---|---|
| `readFile` | 21 | `readFile` | `internal/effects/fs.go` (`fsReadFile`) | UTF-8 read, respects `FSMaxBytes` |
| `readFileBase64` | 29 | `readFileBytes` | `internal/effects/fs.go` (`fsReadFileBytes`) | Base64 text in `Result[string, string]` |
| `fileExists` | 67 | `exists` | `internal/effects/fs.go` (`fsExists`) | Boolean probe via `b.Stat` |
| `listDir` | 73 | `listDir` | `internal/effects/fs.go` (`fsListDir`) | Sorted directory listing |
| `isDir` | 92 | `isDir` | `internal/effects/fs_dir.go` (`fsIsDir`) | Boolean probe via `b.Stat` |
| `isFile` | 98 | `isFile` | `internal/effects/fs_dir.go` (`fsIsFile`) | Boolean probe via `b.Stat` |
| `readFileResult` | 130 | `readFileResult` | `internal/effects/fs.go` (`fsReadFileResult`) | `Result`-returning UTF-8 read |
| `readFileRaw` | 173 | `readFileRaw` | `internal/effects/fs_bytes_result.go` (`fsReadFileRaw`) | Raw bytes read |
| `walk` | 207 | *(composite)* | `std/fs.ail` (`listDir`/`isDir`/`isFile`) | Pure recursion over read ops |
| `walkWithSuffix` | 214 | *(composite)* | `std/fs.ail` (`walk`) | Filters `walk` output |
| `readLines` | 236 | *(composite)* | `std/fs.ail` (`readFile`) | Splits lines |
| `readLinesResult` | 246 | *(composite)* | `std/fs.ail` (`readFileResult`) | Splits lines inside `Result` |
| *(via `std/pkg`)* | — | `pkgAssetPath` | `internal/effects/pkg.go` (`pkgAssetPath`) | Read-only asset path lookup |

*(12 `std/fs.ail` exports + 1 `pkg.go` op = 9 registered read/query ops + 4 pure composites.)*

### Write / Mutating Operations (REFUSED under `FS[mode=read]`)

| `std/fs.ail` export | Line | Registered FS op | Current guard | Failure mode under read-only |
|---|---|---|---|---|
| `writeFile` | 37 | `writeFile` | `fsCheckMutation` (`fs_write.go:57`) | Go error (`E_FS_READ_ONLY`) |
| `writeFileBytes` | 45 | `writeFileBytes` | `fsCheckMutation` (`fs_write.go:87`) | Go error (`E_FS_READ_ONLY`) |
| `appendFile` | 53 | `appendFile` | `fsCheckMutation` (`fs_write.go:115`) | Go error (`E_FS_READ_ONLY`) |
| `appendFileBytes` | 61 | `appendFileBytes` | `fsCheckMutation` (`fs_write.go:149`) | Go error (`E_FS_READ_ONLY`) |
| `mkdir` | 79 | `mkdir` | `fsCheckMutation` (`fs_dir.go:16`) | Go error (`E_FS_READ_ONLY`) |
| `mkdirAll` | 86 | `mkdirAll` | `fsCheckMutation` (`fs_dir.go:36`) | Go error (`E_FS_READ_ONLY`) |
| `removeFile` | 105 | `removeFile` | `fsCheckMove` (`fs_dir.go:96`) | Go error (`E_FS_READ_ONLY`) |
| `renameFile` | 115 | `renameFile` | `fsCheckMove` ×2 (`fs_dir.go:135,138`) | Go error (`E_FS_READ_ONLY`) |
| `writeFileResult` | 136 | `writeFileResult` | `fsCheckMutation` (`fs_write.go:175`) | `Err("cannot write file: E_FS_READ_ONLY: ...")` |
| `appendFileResult` | 143 | `appendFileResult` | `fsCheckMutation` (`fs_write.go:197`) | `Err("cannot append to file: E_FS_READ_ONLY: ...")` |
| `removeFileResult` | 150 | `removeFileResult` | `fsCheckMove` (`fs_dir.go:161`) | `Err("cannot remove file: E_FS_READ_ONLY: ...")` |
| `mkdirAllResult` | 156 | `mkdirAllResult` | `fsCheckMutation` (`fs_dir.go:203`) | `Err("cannot create directory: E_FS_READ_ONLY: ...")` |
| `mkdirResult` | 161 | `mkdirResult` | `fsCheckMutation` (`fs_dir.go:225`) | `Err("cannot create directory: E_FS_READ_ONLY: ...")` |
| `removeDirResult` | 166 | `removeDirResult` | `fsCheckMove` (`fs_dir.go:247`) | `Err("cannot remove directory: E_FS_READ_ONLY: ...")` |
| `writeFileBytesResult` | 181 | `writeFileBytesResult` | `fsCheckMutation` (`fs_bytes_result.go:52`) | `Err("cannot write file: E_FS_READ_ONLY: ...")` |
| `renameFileResult` | 189 | `renameFileResult` | `fsCheckMove` ×2 (`fs_dir.go:181,184`) | `Err("cannot rename file: E_FS_READ_ONLY: ...")` |
| `writeLines` | 241 | *(delegates to `writeFile`)* | via `writeFile` | Go error (`E_FS_READ_ONLY`) |
| `writeLinesResult` | 255 | *(delegates to `writeFileResult`)* | via `writeFileResult` | `Err("cannot write file: E_FS_READ_ONLY: ...")` |

*(18 `std/fs.ail` exports = 16 registered mutating ops + 2 delegates. 12 + 18 = 30 `std/fs.ail` exports; 9 + 16 = 25 registered FS ops.)*

### Non-`std/fs` Filesystem Mutation Paths (Verified)

| Location | Calls | Passes through `fsCheckProtection`? | M1 Action |
|---|---|---|---|
| `internal/builtins/tar.go:428,469,473,481` | `ctx.FSMkdirAll`, `ctx.FSWriteFile` | **Yes** (`internal/effects/fs_root.go:275,290`) | Covered automatically |
| `internal/builtins/zip.go:337,355,425,441` | `ctx.FSCreate`, `ctx.FSRemove` | **Yes** (`internal/effects/fs_root.go:262,302`) | Covered automatically |
| `internal/builtins/gzip.go:269`, `tar.go:126`, `zip.go:452` | `ctx.FSOpen` | Read-only | Allowed |
| `internal/effects/ai_image.go:160,163` (`StubAIHandler.CallImage`) | `os.MkdirAll`, `os.WriteFile` | **No — direct `os.*` bypass** | Gate on `ctx.FSReadOnly()` (return `E_FS_READ_ONLY`) or route through `ctx.FSMkdirAll`/`ctx.FSWriteFile` |
| `internal/effects/ai_host.go:353,356` (`HostAIHandler`) | `os.MkdirAll`, `os.WriteFile` | **No — direct `os.*` bypass** | Same |
| `internal/effects/ai_stub_fixtures.go:332,335` (`FixtureAIHandler.CallImage`) | `os.MkdirAll`, `os.WriteFile` | **No — direct `os.*` bypass** | Same |

*(Note: `internal/effects/fs_write.go` calls `fsCheckTransfer` before `fsCheckMutation`. Under `FSReadOnly`, `fsCheckProtection` should run **first** so an oversize write under read-only fails with `E_FS_READ_ONLY`, not `E_FS_WRITE_TOO_LARGE`.)*

## Design Options

### Option A — CLI / Runtime Capability Parameter Only (`--caps FS[mode=read]`, `EffEnv.FSReadOnly`)

Extend `runner.GrantCapabilities` (`internal/runner/caps.go`) to parse bracketed capability parameters (specifically `FS[mode=read]` and `FS[mode=write]`, with bare `FS` ≡ read-write), store `FSReadOnly bool` on `EffEnv` (or `Capability.Meta["mode"] = "read"` — see below), and add `fs_read_only = true` to `internal/policy/policy.go`. Gate every mutation in `EffContext.fsCheckProtection` (`internal/effects/fs_root.go:155`).

- **Pros**:
  - Zero type-system churn; zero stdlib signature changes; zero cache-epoch bump.
  - Immediately works on existing programs (e.g., `docparse` running `ailang run --caps FS[mode=read],IO ...`).
  - Reuses the single `fsCheckProtection` choke point already proven by `ProtectGitDir` and `DenyWrite`.
- **Cons**:
  - Not visible in function signatures (`! {FS}` still conflates reads and writes statically).
  - Read-only enforcement happens at runtime when a write op is reached, not at `ailang check`.

### Option B — Parameterised Effect Only (`! {FS[mode=read]}` with Sub-Effecting)

Add `"FS": {"mode": {"read": {}, "write": {}}}` to `effectSchema` (`internal/types/effects.go:40`), with default `mode=write` in `defaultEffectModes` or narrowing param semantics in `internal/types/effect_subsumption.go`, split or annotate `std/fs.ail` functions (`readFile` → `! {FS[mode=read]}`, `writeFile` → `! {FS[mode=write]}` or bare `! {FS}`), and push dynamic frame mode in both evaluator (`internal/eval/eval_evaluator.go`) and bytecode VM (`internal/gen/lower/frame_modes.go`, `internal/vm/frame_mode.go`), mirroring `Rand[mode]` and `Net[scope=public]`.

- **Pros**:
  - Statically checkable at `ailang check`; visible in module interfaces and `--caps auto`.
  - Functions can statically guarantee they never write files.
- **Cons**:
  - Touches `internal/types/`, `internal/iface/`, `internal/gen/lower/`, `internal/vm/`, `internal/eval/`, and all 30 exports of `std/fs.ail`.
  - Sub-effecting direction is subtle and easy to get wrong if rushed (must satisfy both `FS[mode=write] :> FS[mode=read]` for capability satisfaction and invariance on function values, plus dynamic frame narrowing like `Net[scope=public]`).
  - Changes every stdlib `FS` interface signature in a single release if default-mode desugaring is enabled.
  - Cannot constrain an existing third-party library whose signature says `! {FS}` unless paired with a runtime gate anyway.

### Option C — **Phased Rollout (Recommended)**

Ship **M1 (runtime/CLI/policy gate)** first, then **M2 (optional type-level `FS[mode=read]` annotation + narrowing frame)** as a clean, backwards-compatible follow-up:

1. **M1 — Runtime / CLI / Policy Gate**:
   - Accept `--caps FS[mode=read]` (and `--caps FS[mode=write]` as an explicit alias for `FS`) in `runner.GrantCapabilities` (`internal/runner/caps.go`) and `runner.ExpandCapsFlag` / `entryCapsGap` (`internal/runner/caps_preflight.go`).
   - Add `FSReadOnly bool` to `effects.EffEnv` (`internal/effects/context.go:164`) — **Wait: verify `Clone` and `WithBudget`!** Both copy `ctx.Env` by value (`internal/effects/context.go:506,752`), so a derived context can never drop `FSReadOnly`.
   - Record `cap.Meta["mode"] = "read"` on the granted `Capability` (`internal/effects/capability.go:14`) for observability/introspection, while enforcing from `ctx.Env.FSReadOnly` (single authoritative bit; if either `FSReadOnly` is true or `Caps["FS"].Meta["mode"] == "read"`, deny writes — better: `Grant` sets `Env.FSReadOnly = true` once, and policy `ApplyPolicy` can only tighten `false → true`, never loosen `true → false`).
   - Add `FSReadOnly bool \`toml:"fs_read_only"\`` to `policy.Policy` (`internal/policy/policy.go`) and `policy.Resolved` (`internal/policy/resolve.go`), mirroring `FSDenyWrite` validation (require `"FS"` in `allowed_caps`).
   - Enforce `FSReadOnly` at the top of `EffContext.fsCheckProtection` (`internal/effects/fs_root.go:155`), returning `fmt.Errorf("E_FS_READ_ONLY: %s refused because FS is granted in read-only mode (remove mode=read or fs_read_only to allow writes)", opOrPath)`.
   - Close the direct-`os` bypass in `ai_image.go`, `ai_host.go`, and `ai_stub_fixtures.go` by checking `ctx.Env.FSReadOnly` (or routing image writes through `ctx.FSMkdirAll`/`ctx.FSWriteFile`).
   - Surface in `ailang run --help` and `runner.CapsList` help text (keeping `CapsList` itself unchanged so `TestCapsList_EveryEntryIsAKnownEffect` in `internal/runner/caps_help_test.go` stays green).

2. **M2 — Optional Type-Level `FS[mode=read]` Annotation & Narrowing Frame (follow-up)**:
   - Add `"FS": {"mode": {"read": {}, "write": {}}}` to `effectSchema` (`internal/types/effects.go:40`).
   - Do **not** add `FS` to `defaultEffectModes` initially (keeps all existing bare `! {FS}` signatures and stdlib goldens unchanged; bare `FS` means full read/write).
   - Register `{Effect: "FS", Key: "mode", Value: "read"}` as a **narrowing parameter** in `internal/types/effect_subsumption.go` (or add subsumption edge `{Effect: "FS", Declared: "write", Required: "read"}` — see Open Questions #1: decide between static read-only enforcement via `std/fs.ail` annotations vs. `Net[scope=public]`-style dynamic narrowing frame!).
   - Wire `FSMode` into `internal/eval/eval_evaluator.go`, `internal/gen/lower/frame_modes.go`, and `internal/vm/frame_mode.go` so calling a `! {FS[mode=read]}` function pushes a read-only depth counter onto `EffContext` (mirroring `netScopeState` in `internal/effects/net_scope.go`) — guaranteeing a callee declaring bare `! {FS}` can never widen a `FS[mode=read]` caller.
   - Note: `FS[mode=read]` dynamic frame and `--caps FS[mode=read]` runtime grant compose monotonically: read-only if `ctx.Env.FSReadOnly || ctx.fsReadOnlyDepth() > 0`.

| | Option A (runtime only) | Option B (type-level only) | **Option C (phased: M1 + M2)** |
|---|---|---|---|
| Immediately unblocks `docparse` (#2590) | ✓ | ✗ (large refactor) | **✓ (M1 ~2 days)** |
| Constrains third-party `! {FS}` libs | ✓ | ✗ | **✓ (runtime gate)** |
| Zero stdlib/cache churn in M1 | ✓ | ✗ | **✓** |
| Static read-only guarantee in signatures | ✗ | ✓ | **✓ (M2)** |
| Closes `ai_image`/`ai_host` bypass | ✓ | ✗ | **✓ (M1)** |
| Preserves `WithBudget`/`Clone` monotonicity | ✓ | ✓ | **✓** |

## Syntax Note: `--caps FS[mode=read]` vs `--caps FS:read`

The issue discussion mentions both `FS:read` and `FS[mode=read]`. This design recommends **`FS[mode=read]`** as the canonical spelling because:
- It matches AILANG's existing effect-parameter syntax in `internal/types/effects.go` (`Rand[mode=seeded]`, `AI[mode=fixed]`, `Net[scope=public]`, `Declassify[label=email]`).
- Colon syntax is already used in policy command allowlists (`git:status`, `docs:search` in `cmd/ailang/run_policy_test.go`).
- Parsing `[key=val]` inside `runner.GrantCapabilities` keeps CLI grants and M2 type annotations identical, avoiding a future deprecation.
- Unknown keys/values (e.g., `FS[mode=append]`, `IO[mode=read]`, `FS[foo=bar]`) MUST fail loudly before granting any capability — matching `#1116` (`internal/runner/caps.go:98-114`).
- If both `FS` and `FS[mode=read]` appear in the same `--caps` list, **fail loudly** as a conflicting grant (never silently widen to read-write, and never silently drop the user's explicit `FS`). *(Open Question #2: confirm reject-on-conflict vs. narrowest-wins.)*

## Security-Sensitive Boundaries & Error Semantics

- **Security-sensitive packages touched**:
  - **M1**: `internal/effects/` (`context.go`, `fs_root.go`, `fs_write.go`, `fs_dir.go`, `fs_bytes_result.go`, `ai_image.go`, `ai_host.go`, `ai_stub_fixtures.go`), `internal/policy/` (`policy.go`, `resolve.go`), `internal/runner/` (`caps.go`, `caps_preflight.go`, `handlers.go`).
  - **M2**: `internal/types/` (`effects.go`, `effect_subsumption.go`), `internal/eval/eval_evaluator.go`, `internal/gen/lower/frame_modes.go`, `internal/vm/frame_mode.go`.
- **Error code**: `E_FS_READ_ONLY` (verified unallocated across `internal/` and `cmd/`, Verification Log V5). Matches the existing `E_FS_*` namespace (`E_FS_FILE_TOO_LARGE`, `E_FS_WRITE_TOO_LARGE`, `E_FS_PROTECTED`, `E_FS_SANDBOX_UNAVAILABLE`).
- **Check ordering**: in `fsWriteFile`, `fsWriteFileBytes`, `fsAppendFile`, `fsAppendFileBytes`, `fsWriteFileResult`, `fsAppendFileResult`, `fsWriteFileBytesResult` (and `EffContext.FSWriteFile`), `fsCheckProtection` (or an explicit `fsCheckReadOnly` check) runs **before** `fsCheckTransfer` and **before** `fsBackendFor()` / `OpenFile`. Under `FS[mode=read]`, no file descriptor is opened for writing and no directory is created, even if the payload exceeds `FSMaxBytes` or the sandbox root is checked afterwards.
- **No-widening invariant**: `EffContext.WithBudget` and `EffContext.Clone` copy `Env` by value; `ApplyPolicy` only sets `effCtx.Env.FSReadOnly = effCtx.Env.FSReadOnly || res.FSReadOnly`. Passing `fs_read_only = false` in a policy never clears a CLI `--caps FS[mode=read]`.
- **Engine parity**: M1 enforcement lives in `internal/effects/`, so both the tree-walking evaluator and the bytecode VM (`--bytecode` / `--strict-bytecode`) behave identically by construction. M2 must update both `internal/eval/` and `internal/vm/frame_mode.go` (matching `#2797`).

## Conflict Surface

M1 touches `internal/effects/`, `internal/policy/`, and `internal/runner/`; M2 additionally touches `internal/types/`, `internal/eval/`, `internal/gen/lower/`, and `internal/vm/`.

1. **Positions extended**:
   - M1: `--caps` token grammar in `runner.GrantCapabilities` (`internal/runner/caps.go`) and `entryCapsGap` / `ExpandCapsFlag` (`internal/runner/caps_preflight.go`); `Policy` TOML schema (`fs_read_only`); `EffEnv` struct; `EffContext.fsCheckProtection`.
   - M2: `effectSchema` row for `"FS"`, `narrowingParams` / `subsumptionEdges`, `stmt.FrameMode` / `bytecode.FrameMode`.
2. **Existing constructs in those positions**:
   - Bare `--caps FS`, `--caps IO,FS`, `--caps auto`, typo suggestions (`closestCapability`), `TestCapsList_EveryEntryIsAKnownEffect` (`internal/runner/caps_help_test.go`), `fs_deny_write`, `ProtectGitDir`, `FSMaxBytes`, and existing `EffContext.fsCheckProtection` callers.
   - `TestDefaultModeFor` (`internal/types/effect_params_test.go:35`) explicitly asserts `DefaultModeFor("FS") == ("", "", false)` — M2 must keep `FS` out of `defaultEffectModes` or update that test intentionally.
3. **Disambiguation**:
   - In `runner.GrantCapabilities`, split a token on `[` only when present and terminated by `]`; bare names take the unchanged `types.IsKnownEffect` path. In `entryCapsGap`, strip `[...]` when matching against the declared effect label `"FS"` so `--caps FS[mode=read]` satisfies a module declaring `! {FS}` without emitting a false `E_CAPS_MISSING` refusal!
   - `fsCheckProtection` checks `ctx.Env.FSReadOnly` (and in M2 `ctx.fsReadOnlyDepth() > 0`) **before** the early return at `internal/effects/fs_root.go:156` (`if !ctx.Env.ProtectGitDir && len(ctx.Env.DenyWrite) == 0`).
4. **Regression fixtures that MUST still work (verified to exist — V7)**:
   - `examples/runnable/effects_fs_io.ail`
   - `examples/runnable/fs_bytes_roundtrip.ail`
   - `examples/runnable/fs_walk_glob.ail`
   - `examples/runnable/string_fs_scripting.ail`
   - `examples/modal_rand.ail`
5. **Deliberate changes (intentional incompatibilities)**:
   - Under `--caps FS[mode=read]` or `fs_read_only = true`, all 16 mutating FS ops, `tar`/`zip` writes, and `ai_image`/`ai_host` image writes fail with `E_FS_READ_ONLY`.
   - Under bare `--caps FS` without `fs_read_only`, behavior is 100% unchanged.

## Implementation Plan

### M1 — Runtime, CLI, and Policy Gate (~2 days)
- [ ] Add `FSReadOnly bool` to `effects.EffEnv` (`internal/effects/context.go`) and `fsReadOnlyDepth` helper if shared with M2 (or defer depth counter to M2).
- [ ] Check `ctx.Env.FSReadOnly` at the top of `EffContext.fsCheckProtection` (`internal/effects/fs_root.go:155`), **before** the `ProtectGitDir`/`DenyWrite` early return, returning `E_FS_READ_ONLY`.
- [ ] Reorder `fsCheckMutation` before `fsCheckTransfer` in `internal/effects/fs_write.go`, `internal/effects/fs_bytes_result.go`, and `internal/effects/fs_root.go` (`FSWriteFile`) so read-only refusal beats write-size errors.
- [ ] Gate `ai_image.go`, `ai_host.go`, and `ai_stub_fixtures.go` direct-`os` writes when `FSReadOnly` is true (return `E_FS_READ_ONLY`).
- [ ] Add capability parameter parsing (`parseCapSpec`) in `internal/runner/caps.go` and update `entryCapsGap` in `internal/runner/caps_preflight.go` so `FS[mode=read]` satisfies declared `FS`. Reject unknown effects/keys/values and conflicting `FS,FS[mode=read]` grants loudly before granting anything.
- [ ] Add `FSReadOnly bool \`toml:"fs_read_only"\`` to `internal/policy/policy.go`, validate `"FS"` in `allowed_caps` in `internal/policy/resolve.go`, and tighten monotonically in `runner.ApplyPolicy` (`internal/runner/handlers.go:451`).
- [ ] Update `--caps` usage text in `cmd/ailang/main_run.go` and `cmd/ailang/serve_api.go` (and `cmd/ailang/help.go`).
- [ ] Tests: unit tests for all 16 mutating ops (Go error vs `Result` `Err`), all 9 read/query ops allowed, `tar`/`zip` write refusal, `ai_image` stub refusal, `WithBudget`/`Clone` propagation, `fsCheckProtection` with empty `DenyWrite`/`ProtectGitDir`, policy validation (`fs_read_only` without `FS`), CLI `--caps FS[mode=read]` on both evaluator and `--strict-bytecode`.

### M2 — Optional Type-Level `FS[mode=read]` (follow-up, ~4 days)
- [ ] Add `"FS": {"mode": {"read": {}, "write": {}}}` to `effectSchema` (`internal/types/effects.go:40`), keeping `FS` absent from `defaultEffectModes`.
- [ ] Add subsumption / narrowing rule in `internal/types/effect_subsumption.go` and corresponding tests in `internal/types/effect_params_test.go`.
- [ ] Add `fsReadOnlyState` depth counter (`internal/effects/fs_root.go` or a new `internal/effects/fs_mode.go`) mirroring `internal/effects/net_scope.go`.
- [ ] Wire `EffectFSMode` / `FrameMode.FSMode` in `internal/eval/eval_evaluator.go`, `internal/gen/lower/frame_modes.go`, and `internal/vm/frame_mode.go`.
- [ ] Decide and document whether `std/fs.ail` read functions are annotated `! {FS[mode=read]}` (semver/golden impact review).

## Acceptance Criteria / Success Criteria

- [ ] `ailang run --caps FS[mode=read] ...` allows `readFile`, `readFileBase64`, `readFileResult`, `readFileRaw`, `readLines`, `readLinesResult`, `fileExists`, `isDir`, `isFile`, `listDir`, `walk`, `walkWithSuffix`, and `pkgAssetPath`.
- [ ] All 16 mutating FS ops in `internal/effects/` are refused with `E_FS_READ_ONLY` (`Err(...)` for `*Result` variants, Go error for panicking variants); zero bytes written, zero dirs created, zero files deleted/renamed.
- [ ] `std/tar` extraction and `std/zip` creation fail with `E_FS_READ_ONLY` under `FS[mode=read]`.
- [ ] `ai_image.go` / `ai_host.go` / `ai_stub_fixtures.go` cannot write files to disk under `FS[mode=read]`.
- [ ] `fs_read_only = true` in a policy file fails `policy.Resolve` if `"FS"` is not in `allowed_caps`, and overrides read-write CLI defaults monotonically.
- [ ] `FS[mode=read]` produces identical verdicts under both the tree-walking evaluator and `--bytecode --strict-bytecode`.
- [ ] Conflicting or invalid specs (`--caps FS,FS[mode=read]`, `--caps FS[mode=bogus]`, `--caps IO[mode=read]`) exit non-zero before granting any capability.
- [ ] Bare `--caps FS` keeps all existing regression fixtures passing unchanged (`effects_fs_io.ail`, `fs_bytes_roundtrip.ail`, `fs_walk_glob.ail`, `string_fs_scripting.ail`, `modal_rand.ail`).
- [ ] `make test`, `make lint`, `make check-boundaries`, and `make check-file-sizes` pass.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Deterministic policy refusal before syscall |
| A2: Replayability | 0 | No replay-format changes |
| A3: Effect Legibility | +1 | Explicit `FS[mode=read]` authority in CLI/policy (M1) and signatures (M2) |
| A4: Explicit Authority | +2 | Directly enables least-privilege FS grants; closes monolithic write authority |
| A5: Bounded Verification | +1 | Single choke point (`fsCheckProtection`) + M2 static check |
| A6: Safe Concurrency | 0 | `EffEnv.FSReadOnly` is immutable per context; M2 depth counter uses `atomic.Int32` like `netScopeState` |
| A7: Machines First | +1 | Agent tools and MCP lanes can be granted read-only FS without fragile `fs_deny_write` globs |
| A8: Minimal Syntax | +1 | M1 adds zero language syntax; reuses existing `Effect[key=val]` spelling |
| A9: Cost Visibility | 0 | No resource accounting changes |
| A10: Composability | +1 | Composes orthogonally with `AILANG_FS_SANDBOX`, `fs_deny_write`, and `FSMaxBytes` |
| A11: Structured Failure | +1 | Reuses `E_FS_*` error code namespace (`E_FS_READ_ONLY`) |
| A12: System Boundary | +1 | Enforces read/write boundary at the effect-system syscall seam |

**Net Score: +10** ✅ Proceed to quorum/planning.

### Hard Violation Check

- [x] A1 (Determinism): refusal is deterministic and occurs before any I/O
- [x] A3 (Effects): no hidden effects introduced; M2 matches `Rand[mode]`/`Net[scope]`
- [x] A4 (Authority): strictly narrows authority; no silent widening on conflict or clone
- [x] A7 (Machines First): structured `E_FS_READ_ONLY` code, machine-parseable refusal

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | `std/fs.ail` has 30 exported functions (12 read/query, 18 write/mutating) and NO `stat` export | `grep -c "^export func " std/fs.ail` + full read of `std/fs.ail` + `grep` for `stat` in `std/fs.ail` and `RegisterOp("FS", ...)` | **Confirmed** — 30 exports; no `stat` function exists (`fileExists`, `isDir`, `isFile`, `listDir` are the metadata queries) |
| V2 | `internal/effects/` registers 25 `FS` ops (9 read/query incl. `pkgAssetPath`, 16 mutating) | `grep -rn 'RegisterOp("FS"' internal/effects/` (count = 25) + read `fs.go`, `fs_write.go`, `fs_dir.go`, `fs_bytes_result.go`, `pkg.go` | **Confirmed** |
| V3 | All 16 mutating FS ops and `tar`/`zip` builtins pass through `fsCheckProtection` (`fsCheckMutation`/`fsCheckMove`) | Read `fs_write.go`, `fs_dir.go`, `fs_bytes_result.go`, `fs_root.go`; `grep` callers of `FSCreate`/`FSWriteFile`/`FSMkdirAll`/`FSRemove` | **Confirmed** — `tar.go` (L428,469,473,481) and `zip.go` (L337,355,425,441) use `EffContext` helpers |
| V4 | `ai_image.go`, `ai_host.go`, and `ai_stub_fixtures.go` call `os.MkdirAll`/`os.WriteFile` directly, bypassing `fsCheckProtection` | `grep` for `os.WriteFile`/`os.Mkdir` in `internal/builtins/` and `internal/effects/` + read lines `ai_image.go:158-167`, `ai_host.go:349-360`, `ai_stub_fixtures.go:327-339` | **Confirmed** — direct host `os.*` writes outside `fsBackend` |
| V5 | `E_FS_READ_ONLY` is unallocated | `grep -rn "E_FS_READONLY\|E_FS_READ_ONLY" internal/ cmd/` | **Confirmed** — empty output |
| V6 | `FS` has no entry in `effectSchema` or `defaultEffectModes`; `GrantCapabilities` only accepts bare names in `types.IsKnownEffect` | Read `internal/types/effects.go:40-86` and `internal/runner/caps.go:101-124` | **Confirmed** |
| V7 | All cited regression fixtures exist | `ls examples/runnable/effects_fs_io.ail examples/runnable/fs_bytes_roundtrip.ail examples/runnable/fs_walk_glob.ail examples/runnable/string_fs_scripting.ail examples/modal_rand.ail` | **Confirmed** — all 5 exist |
| V8 | Negative-existence checks: no `FSReadOnly` / `fs_read_only` field exists in `internal/effects/`, `internal/policy/`, or `internal/runner/` | `grep -rn "fs_readonly\|readOnly\|ReadOnly\|mode=read\|FS\[mode" internal/ cmd/ std/` | **Confirmed** — only unrelated matches (SQLite store, inbox unread filter, MCP hints, codex executor) |
| V9 | `fsCheckProtection` currently returns `nil` immediately when `!ProtectGitDir && len(DenyWrite) == 0` | Read `internal/effects/fs_root.go:155-158` | **Confirmed** — `FSReadOnly` check must sit *before* line 156 |

## Open Questions (for quorum / sprint planning)

1. **M2 sub-effecting model**: Should `FS[mode=read]` use a `Net[scope=public]`-style **narrowing parameter** (bidirectional compatibility in static rows, runtime depth counter prevents widening) or an asymmetric `subsumptionEdges` edge (`FS[mode=write]` covers `FS[mode=read]`, requiring `std/fs.ail` read functions to be annotated `! {FS[mode=read]}`)? Narrowing avoids breaking existing bare `! {FS}` signatures; asymmetric edges give stronger static separation between `readFile` and `writeFile`.
2. **Conflicting `--caps FS,FS[mode=read]`**: Fail loudly (recommended, zero ambiguity) vs. narrowest-wins (`mode=read` wins)?
3. **Should `ai_image.go` / `ai_host.go` / `ai_stub_fixtures.go` be migrated to `ctx.FSMkdirAll`/`ctx.FSWriteFile` in M1**, or only guarded with an `E_FS_READ_ONLY` check? Migrating also fixes sandbox confinement for image output (worth checking whether `ai.HostAIHandler` has access to `EffContext` at that call site).
4. **M1 vs `FS[mode=read]` in `ailang.toml` `[bin]`**: `BinSpec.Caps` (`internal/pkg/manifest.go:56`) passes straight to `--caps`, so it inherits `FS[mode=read]` automatically once `runner.GrantCapabilities` parses it — confirm no `BinSpec` validation rejects `[` or `=`.

## Related Documents

- `design_docs/implemented/v0_52_0/m-net-scope-public.md` — narrowing-parameter and runtime depth-counter precedent (`internal/effects/net_scope.go`)
- `internal/types/effects.go` — `effectSchema`, `defaultEffectModes`, `validateEffectParams`
- `internal/types/effect_subsumption.go` — `subsumptionEdges` and `narrowingParams`
- `internal/effects/fs_root.go` — `fsBackend`, `fileguard.Root`, `fsCheckProtection`, exported `FS*` helpers
- `internal/policy/policy.go` — `FSDenyWrite` and `SecurityMode` policy configuration
- `internal/runner/caps.go` — `GrantCapabilities` and `CapsList`
