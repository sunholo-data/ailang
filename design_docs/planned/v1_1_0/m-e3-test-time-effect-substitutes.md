# M-E3-TEST-TIME-EFFECT-SUBSTITUTES: Host-Level FS/Clock/Net Stand-Ins and FS Fault Injection

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 — Medium (completes E3 "Handle" at the host level; unblocks hermetic effectful verification for the pkg swarm)
**Estimated**: ~2 weeks (~50–60 hours; see Timeline)
**Dependencies**:
  - None hard. Soft-coordinated with [m-effect-clock-net-fs-modes](m-effect-clock-net-fs-modes.md) (see "Relationship to the modes doc" below — this doc builds the runtime engines that doc's `FS[mode=fixture]` / `Net[mode=recorded]` rows will dispatch to).
**Programme context**: [ai-language-landscape.md](../../ai-language-landscape.md) layer E3 "Handle" (Mark, 2026-12-15: borrow the best ideas from new AI-native languages). This doc is the AILANG answer to Blood's `provide MemFs` / `FixedClock` / fsync-fault demo and Silk's "every effect has a stand-in" — implemented as host flags, not language surface.

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | In-memory FS, fixed/stepped clock and recorded Net responses make effectful runs byte-reproducible: same program + same fixtures + same schedule → same output, every run |
| A2: Replayability | +1 | Net fixtures are request-keyed recorded responses (the `--ai-stub-fixtures` pattern, #1497); FS fault schedules replay the same failure at the same call index |
| A3: Effect Legibility | +1 | Effect annotations and traces are unchanged: substituted ops still carry `! {FS}` / `! {Net}` / `! {Clock}` and still emit trace events through the same op table — the substitution is host config, never a type-level lie |
| A4: Explicit Authority | +1 | Substitutes cannot widen authority: the FS capability is still required, budgets still charge, the Net allowlist still authorizes recorded URLs, and a mem FS / fixture table grants zero real-disk / real-network access |
| A5: Bounded Verification | +1 | Crash-safety claims (durable writes, atomic rename) become locally testable: fault schedules fail the Nth write/rename without a real crash |
| A6: Safe Concurrency | 0 | No concurrency changes; per-request isolation follows the existing `Clone` reset pattern (`randMode` precedent) |
| A7: Machines First | +1 | Agents get deterministic effectful test runs from flags a script can pass — no host tooling, no temp-directory folklore (A1 is the pkg-swarm hermeticity requirement) |
| A8: Minimal Syntax | +1 | Zero language-surface change: no new syntax, no new stdlib signatures; host flags only (the PROGRAM.md extension-first bias) |
| A9: Cost Visibility | 0 | Budget charges unchanged (they happen before op dispatch); a mem FS hides real byte costs but the cost *model* is unchanged |
| A10: Composability | +1 | Composes with `--caps`, `@limit` budgets, `--fs-max-bytes`, `AILANG_FS_SANDBOX` protection rules, `--policy` runs and the trace collector — each substitute is one arm of one existing dispatch point |
| A11: Structured Failure | +1 | Injected faults and fixture misses are typed, loud errors (`E_FS_FAULT`, `E_NET_FIXTURE_MISS`) — never a silent fall-through to the real disk or network |
| A12: System Boundary | +1 | Under a substitute, the real system boundary is closed by construction: mem FS cannot touch the host, fixture Net cannot open a socket; exported helpers that cannot be served loudly refuse (`E_FS_BACKEND`) |

**Net Score: +8** → **Decision: Proceed**

### Hard Violation Check

- [x] A1 (Determinism): mem FS, fixed/stepped clock, fixture table and fault schedule are all deterministic; no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects — substituted ops are declared, capability-checked, budget-charged and traced exactly as live ones
- [x] A4 (Authority): no ambient access granted — substitutes only *narrow* real-world reach (memory instead of disk, table instead of network)
- [x] A7 (Machines First): flags and fixture files are machine-readable; the example .ail files double as teaching material for agents

## Problem Statement

**Current state (every claim verified against the code, 2026-12-15, v1.0.1 — see Verification Log):**

1. **An effect's implementation can only be swapped through host flags for AI.** `--ai-stub` /
   `--ai-stub-fixtures` swap the AI handler; `AILANG_SEED` switches Rand to seeded mode *and* (as a
   side effect) the Clock to virtual time. There is **no** substitute for FS or Net anywhere:
   the `ailang run` flag set and the `internal/config` env registry contain none (Verification Log V1).
   The landscape tracker records this as AILANG's E3 gap: "Only at the host level: `--ai-stub`,
   `--ai-stub-fixtures`. Code cannot install its own handler."
2. **Effectful verification today must touch the real host.** Named-test and property bodies are
   checked pure (`m-named-test-blocks`, v0.29.0); the harness's own diagnostic routes effectful
   verification to `ailang run --caps FS` entry runs — which write to the process's real filesystem.
   In a shared checkout (pkg swarm workers run `ailang test --package .` and checkpoint flows run
   entry programs concurrently), those runs collide on paths and leak state. A1 (determinism) is
   unachievable for any effectful package test.
3. **Crash-safety claims are untestable.** Nothing can make `writeFile` or `renameFile` fail on
   demand. Blood's demo — fail each FS operation in turn (open, wal, fsync, rename), simulate a
   reboot, check the write-ahead log replays to a valid database — has no AILANG equivalent
   (Verification Log V9: no fault machinery exists in `internal/effects`).
4. **The existing clock knob is folklore.** Virtual time exists only as a side effect of
   `AILANG_SEED` (Rand's determinism env var), starts at epoch 0, and cannot be pinned to a fixed
   or stepped value. Worse, the `--seed` and `--virtual-time` flags on `ailang run` are dead:
   they print a status line and wire nothing (Verification Log V2) — an agent that passes
   `--virtual-time` gets a wall clock and a lie on stderr.

**Impact:** every package that wants effectful tests (durable writes, config round-trips, clock-
dependent logic, HTTP clients) either skips them or mutates the real checkout. Swarm workers and
the eval harness pay for it in flakiness and review; crash-safety statements in stdlib/packages
are unverified prose.

## Goals

**Primary Goal:** `ailang run` gains host-level test-time substitutes for the FS, Clock and Net
effects — modelled on `--ai-stub` — so the same `.ail` effectful program produces byte-identical
output against a substitute and against the real effect, with zero language-surface change.

**Success Metrics:**
- A golden test: one `.ail` program, run against the in-memory FS and against a real temp-dir FS,
  produces byte-identical stdout — on both the evaluator and the bytecode VM (`--bytecode`).
- A fault-schedule example in `examples/` that demonstrably recovers from an injected Nth-write
  failure via `writeFileResult`'s `Err` branch.
- Zero behaviour change for runs that pass no substitute flags (full example sweep + existing
  FS-sandbox tests green).
- E2 unchanged: substituted runs still require `--caps FS,Net,Clock` and still charge budgets.
- `--virtual-time` and `--seed` either actually work or are documented honestly (dead-flag fix).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Intercept at the **effect runtime** (EffContext + op dispatch), not the builtins, not per-engine | Both engines already converge on `effects.Call` with one shared `EffContext`; any other layer means 2–3 parallel implementations and engine-parity bugs | this doc (verified, see Q1 below) | design | low |
| Substituted effects **still require their capability** and still charge budgets | Keeps E2 semantics byte-identical; a test double must not become an authority bypass | this doc (matches the task's proposal) | design | low |
| FS substitute is an **in-memory backend behind the existing `fsBackend` seam**, requiring an interface widening (`*os.File` → abstract handle) | The seam exists but is `*os.File`-typed; widening is an internal refactor of an unexported interface, but it touches every FS op and the two existing backends | human (ratifies the interface change) | design | med |
| Substitutes are chosen by **CLI flags installed directly on the EffContext** (the `setupAIHandler` pattern) — **no new env vars** | Env vars would create duplicate routes (flags AND env) and grow the env-var surface the simplicity audit ratchets; the AI-stub precedent installs a handler from a flag without env | this doc | design | med |
| A substitute that cannot serve an operation **fails loudly** (`E_FS_BACKEND`), never silently falls through to the real disk/network | CLAUDE.md principle 2 (no silent fallbacks); a quiet fall-through would make "hermetic" a lie and could leak writes to the shared checkout | this doc (non-negotiable) | design | low |
| Substitute flags are **allowed under `--policy`** (they only narrow authority), except `--fs-mem` is refused while a policy `fs_sandbox` is in force | Policy runs refuse *widening* flags; substitutes cannot widen. The sandbox conflict is a real semantic clash (a confined real root vs a replaced backend) | human | design | med |
| `--fs-mem` **refuses to combine with `AILANG_FS_SANDBOX`** (either source) | Two mutually exclusive FS backends; "which one wins" must never be emergent | this doc | design | low |
| Fixtures/schedules/counters are **shared across budget scopes, reset per request in `Clone`** | Must match `randMode`'s lifecycle or serve-api request isolation breaks | this doc (existing precedent) | design | low |

### Design Freeze

- [x] Intercept layer: effect runtime (`EffContext` + op dispatch), one implementation for both engines.
- [x] Capabilities + budgets unchanged for substituted effects (E2 preserved).
- [x] No new language surface, no new stdlib signatures, no new env vars.
- [x] Loud failure on unservable operations; loud failure on fixture miss; no fall-through.
- [x] Flags on `ailang run`; `ailang test`/`ailang.toml` integration deferred (see Q2 — no consumer
      exists today because test bodies are pure).
- [ ] Exact flag names and fixture/schedule JSON field spelling (planner; keep the names in this doc
      unless a collision is found).
- [ ] Whether the dead `--seed` flag is wired to the effect runtime (as `AILANG_SEED`'s spelled
      equivalent) or documented as removed (planner; `--virtual-time` IS wired by this doc).

## The Four Design Questions

**Q1 — Which layer intercepts: the effect runtime or the builtins?**
The **effect runtime**. Builtins are thin wrappers: `_fs_readFile`'s Impl is
`effects.Call(ctx, "FS", "readFile", args)` (`internal/builtins/fs.go:25`), and `effects.Call`
does capability check → budget charge → registry lookup → op execution (`internal/effects/ops.go:66`).
Installing the substitute *inside* the op / `EffContext` (the `fsBackendFor()` seam for FS,
`ClockContext` for Clock, a fixture table on the context for Net) means every caller — builtins,
both engines, the REPL, serve-api, embed — sees it with zero per-caller work. Intercepting at the
builtins layer would leave `internal/vm`'s `callEffectBuiltin` (which invokes the same `spec.Impl`
with `vm.Effects`, `internal/vm/effects.go:25-45`) needing a parallel mechanism.

**Q2 — How tests choose a substitute: CLI flags, `ailang test` config, or ailang.toml?**
**CLI flags on `ailang run`** in Phase 1: `--fs-mem [--fs-mem-seed DIR]`, `--fs-faults FILE`,
`--clock-fixed MS`, `--clock-step MS`, `--net-fixtures FILE`, plus wiring the existing `--virtual-time`.
This is the exact route the test harness itself already tells effectful tests to use
("Effectful verification belongs in an exported entry run with `ailang run --caps ...`",
`internal/testing/entry_effect_error.go`). `ailang test` gets **no** new flags and `ailang.toml`
gets **no** new table in this doc, for a measured reason: named-test and property bodies are
checked pure (`m-named-test-blocks`), so `ailang test` has no code path that could consume an FS
substitute today — a `[test]` manifest section would be a config route with zero consumers
(verified: `internal/manifest/schema.go` has no test section; the harness shares one pure
evaluator). When a later doc lifts the purity contract for named tests under substitutes, *that*
doc adds the `ailang.toml` route. Embedders that cannot pass flags (serve, motoko hosts) install
substitutes programmatically on the `EffContext`, exactly as they install AI handlers today.

**Q3 — Interaction with `--caps` and budgets: does a substituted FS still need the FS capability?**
**Yes.** `effects.Call` runs `RequireCapWithBudget` *before* dispatch (`ops.go:66`), so an op-layer
substitute cannot skip it: a substituted run still needs `--caps FS` (or the policy's
`allowed_caps`), `@limit` budgets still charge per op, `--fs-max-bytes` still caps transfers, and
the mutation-protection checks (`.git` read-only, `fs_deny_write`) still run by spelling before the
backend is consulted (`fs_root.go: fsCheckMutation`). Net fixtures additionally run the **same
URL authorizer** as live requests, so a fixture cannot smuggle a URL the allowlist forbids.
E2 semantics are unchanged; a stand-in replaces *what the effect does*, never *who may do it*.

**Q4 — Whether the bytecode VM and the evaluator both need it.**
**Neither needs its own copy.** Both engines dispatch effectful builtins through the same
`spec.Impl` → `effects.Call` with the shared `EffContext` (evaluator: `internal/runtime/builtins.go`;
VM: `internal/vm/effects.go` converts bytecode values and calls the same Impl with `vm.Effects`).
The substitute is installed once on the `EffContext`; both engines inherit it. The parity
*obligation* remains: the golden test runs both engines (`ailang run` and `ailang run --bytecode`),
matching the repo's engine-parity rule (there is no Go backend since #2389).

## Solution Design

### Overview

Each effect gets one substitute arm at its existing dispatch point, installed by `ailang run`
flags into the `EffContext` (the `setupAIHandler` pattern — a flag constructs the substitute and
sets it on the context; no env vars, no policy fields):

- **FS**: a third `fsBackend` — an in-memory tree — selected by `fsBackendFor()` when the flag is
  set; optionally seeded from a directory before the program starts.
- **Clock**: the existing virtual-time path in `clock.go` gains a start epoch and a per-`now()`
  step, settable independently of `AILANG_SEED`.
- **Net**: a fixture table (JSON, version 1, request-keyed — the `--ai-stub-fixtures` shape)
  consulted by the Net ops after authorization, before any transport is built.
- **FS faults**: a schedule (JSON, version 1) of `op → fail the Nth call with error E`, with
  deterministic per-op counters; consulted by the FS ops before the backend call.

Everything is a narrowing: caps, budgets, allowlists, protection checks and traces run first or
regardless. A substituted run's substitutes are printed on stderr in the `--verbose` status block
(the `--virtual-time` precedent) so a human reading a transcript can see the run was hermetic.

### Architecture

**Components:**

1. **`memFS` backend** (`internal/effects/fs_mem.go`): implements the widened `fsBackend`
   interface over `map[string][]byte` + a directory set. Paths are cleaned lexically (there is no
   containment question — the tree *is* the world); `listDir` returns entries in sorted order
   (determinism); `Stat` synthesizes `FileInfo` with a **zero modtime** (documented divergence
   from real FS; the golden test compares program output, not metadata). `--fs-mem-seed DIR` walks
   the host directory once at startup (host-side, before the program runs — no capability needed,
   same as the policy loader reading sources) and copies the tree in.
2. **`fsBackend` interface widening** (`internal/effects/fs_root.go`): `Open`/`OpenFile` currently
   return `*os.File`; widen to small unexported handle interfaces (`io.Reader`+`Stat`+`Close` /
   `io.WriteCloser`). `hostFS` and `fileguard.Root` adapt with one-line wrappers; all FS ops and
   `readCapped`/`fsWriteAll`/`fsAppendAll` switch to the handles. The **exported** helpers
   (`FSOpen`, `FSCreate`, `FSWriteFile`, …) that return `*os.File` for `std/zip`, `std/tar`,
   `std/gzip` stay host-backed and **refuse loudly** under the mem backend with
   `E_FS_BACKEND: ... zip/tar/gzip builtins need a real root; --fs-mem cannot serve them` —
   no silent real-disk touch.
3. **Virtual clock config** (`internal/effects/clock.go` + `ClockContext`): new fields
   `virtualStart int64`, `step int64`. `--clock-fixed MS` sets the virtual clock's current value
   (with no step and no `sleep()`, `now()` is a constant — Blood's `FixedClock`); `--clock-step MS`
   advances virtual time by MS on every `now()` call (a stepped clock for ordering tests);
   `sleep()` keeps advancing virtual time exactly as today. `AILANG_SEED`-set behaviour is
   unchanged (start 0); explicit flags take precedence over the seed's clock behaviour, and —
   critically — **never touch Rand's seeding** (the seed remains the sole authority for Rand).
   The dead `--virtual-time` flag is wired to "virtual clock from 0" (the AILANG_SEED clock
   behaviour, without requiring a seed).
4. **Net fixture table** (`internal/effects/net_fixtures.go`): JSON version 1, modelled on
   `ai_stub_fixtures.go` (including the loader's strictness: `DisallowUnknownFields`, every
   problem reported with an entry index, duplicates rejected). Entries key a request by
   `method` + `url` (exact string) + optional `body_sha256`, and carry a recorded response
   (`status`, `headers`, `body` / `body_base64`) or a recorded transport error
   (`{"kind":"Transport","message":...}`). Dispatch: the four Net ops
   (`httpGet`, `httpPost`, `httpRequest`, `httpRequestBytes`) run the **existing URL
   authorization first**, then look up the table, then return the recorded response — the real
   `http.Client`/RoundTripper is never constructed. **A miss is a loud error**
   (`E_NET_FIXTURE_MISS: GET https://... not in FILE — hermetic runs never fall through to the
   network`). Stream/Web/Process effects are out of scope and are not silently faked.
5. **FS fault schedule** (`internal/effects/fs_faults.go`): JSON version 1:
   `{"version":1,"faults":[{"op":"writeFile","fail_on":3,"error":"EIO"}]}`. `fail_on` is the 1-based
   call index of that op within the run; the op's error is returned as the scheduled string (the
   same surface a real syscall failure uses — `Err(e)` through the `*Result` variants, the
   effect-system error through the void variants). Counters live on the `EffContext` behind a
   pointer with the `randMode` lifecycle (shared across `WithBudget` scopes, reset in `Clone`).
   Valid `op` names are exactly the mutating FS registry ops (`writeFile`, `writeFileBytes`,
   `appendFile`, `appendFileBytes`, `mkdir`, `mkdirAll`, `removeFile`, `renameFile`; a `*Result`
   variant and its void twin share one counter — they are one operation). AILANG has no `fsync`
   or `open` op (the full FS op table is the `init()` list in `fs.go` — Verification Log V10);
   the durable-write idiom it *can* exercise is write-tmp → rename, which is exactly what the
   example demonstrates.
6. **Flag wiring** (`cmd/ailang/main_run.go`, `main_run_exec.go`, `internal/runner/run.go`):
   new `runner.Options` fields; `runSingle` installs the substitutes on the `effCtx` right after
   `setupAIHandler` runs. `--fs-mem` + a sandbox in force (env or policy) → startup refusal
   naming both. Policy runs allow the new flags (they narrow); the flags are NOT added to
   `refusedWithPolicy` (`run_policy.go`).

### Conflict Surface

This doc touches `internal/effects/` (runtime dispatch, not effect-row algebra) and `cmd/ailang`.
No parser, typechecker or codegen change — but several runtime behaviours share the switches being
extended, so the honest enumeration:

| Position / switch | Existing behaviour that lives here | How this change disambiguates |
|---|---|---|
| `EffEnv.Seed` (from `AILANG_SEED`) | Gates Rand seeded mode, Clock virtual time, and the eval-harness determinism key | Clock flags read/write **only** `ClockContext`; Rand's seeding is untouched. Precedence: `--clock-fixed`/`--clock-step` > `AILANG_SEED`'s clock behaviour > wall. Documented in the flag help |
| `fsBackendFor()` (fs_root.go) | Two arms: `fileguard.Root` when `Env.Sandbox` set, `hostFS` otherwise | Third arm (mem) wins only when the flag is set AND no sandbox is in force; the combination is a startup refusal, never an implicit precedence |
| Pre-backend checks (`fsCheckMutation`, `fsCheckTransfer`) | `.git` protection, `fs_deny_write`, `--fs-max-bytes` | Unchanged and still run under mem (they are spelling/cap checks, backend-independent) |
| Net authorization (`netPolicy`, allowlists, RoundTripper) | Live dispatch with IP pinning, redirect re-validation | Fixtures are consulted **after** `authorizeURLLexical`, **before** transport construction — the authorizer cannot be bypassed, the transport is never built |
| `effects.Call` budget charge | Per-op charge before dispatch | Unchanged; substituted ops charge exactly like live ops |
| Trace collector (`RecordEffect`) | Every effect op emits args/result events | Unchanged — substituted ops emit the same events (the run's stderr status block, not the trace, says which substitutes were active) |
| Named-test purity gate (`m-named-test-blocks`) | Effectful test bodies fail with the `ailang run --caps` route hint | **Deliberately unchanged**: substitutes do not unlock effectful named tests in this doc (that is the Phase-2 gate in Future Work) |
| Dead `--seed` / `--virtual-time` flags | Print status lines, wire nothing | `--virtual-time` is wired (behaviour change: it now actually enables the virtual clock); `--seed`'s fate is a planner decision recorded in Design Freeze |

**Programs that MUST still work (regression fixtures):**
1. `examples/runnable/string_fs_scripting.ail` — real-FS scripting with `/tmp` paths (no flags).
2. `examples/runnable/stdlib/zip_archive_on_disk.ail`, `tar_gzip_bundle.ail`,
   `gzip_levels_file.ail` — the exported `FSOpen`/`FSCreate` path (they never pass `--fs-mem`,
   so they must be byte-identical; the widening must not perturb them).
3. Every existing `AILANG_SEED`/seeded-Rand test (`internal/effects/*_test.go`,
   `testctx.NewMockEffContext`, the eval harness) — seed semantics byte-identical.
4. Existing FS-sandbox tests (`fs_root` behaviour, `E_FS_PROTECTED`, deny-write).
5. `ailang test --package .` in this repo — pure bodies, no flags, unchanged.

**What deliberately changes:** `--virtual-time` stops being a no-op print and starts enabling the
virtual clock (fixing a dead flag); under `--fs-mem`, zip/tar/gzip builtins fail with
`E_FS_BACKEND` instead of touching the host disk (previously they would have silently used the
real filesystem — that behaviour is exactly the silent fallback this doc forbids).

### Implementation Plan

**Phase 1: FS in-memory backend** (~12 hours)
- [ ] Widen the unexported `fsBackend` handle interfaces; adapt `hostFS` + `fileguard.Root`
- [ ] Implement `memFS` (+ deterministic `listDir`, zero modtime, lexical path cleaning)
- [ ] `--fs-mem`, `--fs-mem-seed DIR` flags; sandbox-conflict refusal; loud `E_FS_BACKEND` for
      exported helpers under mem
- [ ] Unit tests: every FS op against mem vs a real temp dir (same op, same result);
      seed-copy fidelity

**Phase 2: Clock** (~5 hours)
- [ ] `ClockContext` gains `virtualStart`/`step`; `--clock-fixed`, `--clock-step`; wire `--virtual-time`
- [ ] Precedence tests (flags > seed > wall); Rand-untouched test; fixed and stepped semantics tests

**Phase 3: Net fixtures** (~10 hours)
- [ ] Fixture file format + strict loader (the `ai_stub_fixtures.go` pattern); dispatch arm in the
      four Net ops (after authorize, before transport); `E_NET_FIXTURE_MISS`
- [ ] Tests: hit, miss (loud), transport-error replay, allowlist-still-enforced, body-hash keying

**Phase 4: FS fault schedule** (~7 hours)
- [ ] Schedule format + loader; per-op counters with `randMode` lifecycle; op-layer hook
- [ ] Tests: fail-on-Nth determinism, void-vs-Result surfaces, counter reset in `Clone`,
      unknown-op rejection at load

**Phase 5: Golden tests, examples, docs** (~10 hours)
- [ ] `internal/runner` golden test: the same `.ail` program, mem vs real temp dir, byte-identical
      stdout, evaluator + `--bytecode`
- [ ] `examples/effect_substitutes/`: the golden program, the fault-schedule example + JSON,
      the net-fixtures example + JSON
- [ ] Docs: effects reference / guides section; CLI docs (generated); landscape tracker E3 row
      update; changelog entry; `--verbose` status lines
- [ ] Full `make test`, `make verify-examples`, `make lint`, `make check-boundaries`,
      `make simplicity-audit` (no env-var growth; flag-route growth is the accepted cost, visible)

### Files to Modify/Create

**New files:**
- `internal/effects/fs_mem.go` (~250 LOC) — `memFS` backend, seed-dir loader
- `internal/effects/fs_mem_test.go` (~250 LOC)
- `internal/effects/net_fixtures.go` (~200 LOC) — fixture format, loader, lookup
- `internal/effects/net_fixtures_test.go` (~200 LOC)
- `internal/effects/fs_faults.go` (~120 LOC) — schedule, counters
- `internal/effects/fs_faults_test.go` (~150 LOC)
- `internal/runner/e3_substitutes_test.go` (~200 LOC) — the golden test (mem vs real, both engines)
- `examples/effect_substitutes/fs_mem_substitute.ail`, `fs_fault_schedule.ail`,
  `fs_faults.json`, `net_fixtures.ail`, `net_fixtures.json` — the acceptance examples

**Modified files:**
- `internal/effects/fs_root.go` (+~70/-~20 LOC) — handle interfaces, third backend arm,
  `fsBackendFor` mem case, exported-helper refusal
- `internal/effects/fs.go` (+~40 LOC) — fault-schedule hook at op entry
- `internal/effects/clock.go` (+~40 LOC) — fixed/step virtual clock
- `internal/effects/net.go` (+~50 LOC) — fixture dispatch arm in the four ops
- `internal/effects/context.go` (+~40 LOC) — new fields, `Clone` reset, `WithBudget` sharing
- `cmd/ailang/main_run.go`, `cmd/ailang/main_run_exec.go` (+~50 LOC) — flags
- `internal/runner/run.go` (+~60 LOC) — Options fields, install on `effCtx`, status lines,
  sandbox-conflict refusal
- `docs/docs/reference/effects.md` (or guides) + generated CLI docs (small)

## Examples

All snippets verified with `ailang check` (v1.0.1) — see Verification Log V12.

### Example 1 — the golden program (runs byte-identically on mem FS and real FS)

`examples/effect_substitutes/fs_mem_substitute.ail` — run hermetically with
`ailang run --caps IO,FS --fs-mem`, or against a real directory with
`ailang run --caps IO,FS --entry main` from a temp dir:

```ailang
module examples/effect_substitutes/fs_mem_substitute

import std/fs (writeFileResult, appendFileResult, readFileResult, removeFileResult, fileExists)
import std/io (println)

export func main() -> () ! {IO, FS} {
  match writeFileResult("state/journal.txt", "first") {
    Err(e) => println("write failed: ${e}"),
    Ok(_) => match appendFileResult("state/journal.txt", "-second") {
      Err(e) => println("append failed: ${e}"),
      Ok(_) => match readFileResult("state/journal.txt") {
        Err(e) => println("read failed: ${e}"),
        Ok(content) => {
          println("content: ${content}")
          println("exists: ${show(fileExists("state/journal.txt"))}")
          let _ = removeFileResult("state/journal.txt")
          println("exists-after-remove: ${show(fileExists("state/journal.txt"))}")
        }
      }
    }
  }
}
```

Against `--fs-mem` nothing touches the checkout; against a real temp dir the same five lines
appear. The golden test asserts both are byte-identical (and again under `--bytecode`).

### Example 2 — FS fault schedule (the Blood WAL demo, AILANG edition)

`examples/effect_substitutes/fs_faults.json` — fail the **second** `writeFile` with EIO:

```json
{
  "version": 1,
  "faults": [{"op": "writeFile", "fail_on": 2, "error": "EIO"}]
}
```

`examples/effect_substitutes/fs_fault_schedule.ail` — a durable-update routine that keeps the
last good record when its temporary write fails (verified with `ailang check`):

```ailang
module examples/effect_substitutes/fs_fault_schedule

import std/fs (writeFileResult, readFileResult, removeFileResult)
import std/io (println)

export func main() -> () ! {IO, FS} {
  let _ = removeFileResult("state/record.txt")
  match writeFileResult("state/record.tmp", "v2") {
    Err(e) => {
      println("tmp write failed: ${e}")
      match readFileResult("state/record.txt") {
        Err(e2) => println("record unreadable: ${e2}"),
        Ok(old) => println("old record intact: ${old}")
      }
    },
    Ok(_) => {
      let _ = writeFileResult("state/record.txt", "v2")
      println("record updated")
    }
  }
}
```

Run with `ailang run --caps IO,FS --fs-mem --fs-faults examples/effect_substitutes/fs_faults.json`:
the schedule fails the second `writeFile` (the record write, not the tmp write), the program
recovers through `Err`, and prints `tmp write failed: EIO`-style output — deterministically, at
the same call index, on every run. The crash-safety claim ("a failed temp write never corrupts
the last good record") is now an executable assertion.

### Example 3 — recorded Net + fixed clock

`examples/effect_substitutes/net_fixtures.json` (excerpt):

```json
{
  "version": 1,
  "fixtures": [
    {"method": "GET", "url": "https://api.example.test/status",
     "response": {"status": 200, "headers": [], "body": "{\"ok\":true}"}}
  ]
}
```

With `ailang run --caps IO,Net,Clock --clock-fixed 1737071600000 --net-fixtures ...` the program
below runs hermetically: `now()` is constant, the HTTP call is answered from the table, and an
unlisted URL fails loudly with `E_NET_FIXTURE_MISS` instead of reaching the network.

```ailang
module examples/effect_substitutes/net_clock

import std/clock (now)
import std/io (println)
import std/net (httpRequest)

export func main() -> () ! {IO, Net, Clock} {
  let t1 = now()
  let t2 = now()
  println("clock: ${show(t1 == t2)} ${show(t2 - t1)}")
  match httpRequest("GET", "https://api.example.test/status", [], "") {
    Err(e) => println("net error: ${show(e)}"),
    Ok(resp) => println("status: ${show(resp.status)} body: ${resp.body}")
  }
}
```

## Success Criteria

- [ ] Golden test green: `internal/runner/e3_substitutes_test.go` runs
      `examples/effect_substitutes/fs_mem_substitute.ail` (a) with `--fs-mem`, (b) against a real
      temp dir, and asserts **byte-identical stdout** — and repeats both under `--bytecode`
- [ ] Fault-schedule example in `examples/effect_substitutes/` runs with the flags above and
      demonstrates `Err`-branch recovery (acceptance test pins its output)
- [ ] Capability gate: a substituted run without `--caps FS` still fails with the existing
      missing-capability error (E2 unchanged — test)
- [ ] Budget gate: an `@limit` on FS ops still trips under `--fs-mem` (test)
- [ ] Loud failures: `E_FS_BACKEND` for zip/tar/gzip under mem; `E_NET_FIXTURE_MISS` on fixture
      miss; `E_FS_FAULT` prefix on scheduled faults; both verified by tests
- [ ] `--fs-mem` + sandbox (env or policy) → startup refusal (test)
- [ ] `--clock-fixed`/`--clock-step` never perturb Rand seeding (test with seeded draws)
- [ ] Zero-diff for flagless runs: `make test`, `make verify-examples`, existing sandbox tests all
      green; `make simplicity-audit` shows no env-var growth
- [ ] `--virtual-time` actually enables the virtual clock (fixed dead-flag test)
- [ ] Documentation updated (effects reference, generated CLI docs, landscape tracker E3 row,
      changelog entry)

## Testing Strategy

**Unit tests** (in `internal/effects`):
- mem FS: every op vs a real `t.TempDir()` twin (same op sequence, same results, except the
  documented modtime divergence); seed-dir copy fidelity; `E_FS_BACKEND` refusals
- clock: fixed/step/seed precedence matrix; Rand independence
- net fixtures: loader strictness (unknown fields, duplicate keys, bad hashes — mirror
  `ai_stub_fixtures_test.go`); hit/miss/transport-error; allowlist enforcement on fixture URLs
- faults: fail-on-Nth determinism across `WithBudget` scopes; reset in `Clone`; Result-vs-void
  surfaces; unknown-op rejection at load time

**Integration / golden tests:**
- `internal/runner/e3_substitutes_test.go` (the binary-executing pattern of
  `cli_binary_test.go`): the byte-identity matrix (mem/real × evaluator/VM)
- Policy interplay: a `--policy` run with `--fs-mem` (allowed) and with `fs_sandbox` + `--fs-mem`
  (refused)

**Regression surface** (from Conflict Surface fixtures): the zip/tar/gzip examples, the seeded
eval runs, the FS-sandbox tests, `ailang test --package .` on this repo.

**Manual:** run the three examples with the documented flags; `--verbose` shows the substitutes in
the status block.

## Deferred Decisions

- Exact JSON field spelling for the two fixture formats — planner (keep this doc's shapes unless a
  collision with an existing schema tool is found).
- Whether `listDir` under mem sorts by byte value or by OS collation — agent (byte value is the
  deterministic choice; document it).
- The mem-FS `FileInfo` surface beyond size/mode/dir (mtime pinned to 0) — agent, documented.
- Whether `--seed` gets wired to the effect runtime or documented as removed — planner (Design
  Freeze item).
- Status-line wording for substitutes — agent (boring-errors style).
- Whether the fixture file also accepts wildcard URL keys — agent, but a miss must stay loud by
  default; wildcards only if trivially unambiguous.

## Non-Goals

- **In-language handler syntax (`provide`-style) / `handle ... with`** — that is
  [m-effect-handlers](m-effect-handlers.md) (planned, P1). This doc is the host-flag lane; the
  language surface does not change. Per the task lane: only propose in-language syntax if the
  flags turn out not to be enough, with a measured reason — none exists yet.
- **Effectful named-test bodies** — the purity contract (`m-named-test-blocks`) is deliberately
  untouched; see Future Work for the gate that would revisit it.
- **`ailang.toml [test]` substitute config** — no consumer exists while test bodies are pure
  (Q2); belongs to the effectful-named-tests doc if that lands.
- **Substitutes for Stream/Process/Secret/Web effects** — one effect family at a time; Net first
  (the four HTTP ops). `std/web`'s Go-side HTTP is NOT silently faked — it fails loudly under
  net fixtures in this phase.
- **A Net record/replay *recording* tool** — fixtures are authored JSON in this doc; a recorder
  (live-run → fixture file) can follow if hand-writing fixtures measurably hurts.
- **Fault injection for Net/Clock** — FS only (the measured need: durable-write claims).

## Timeline

**Week 1** (~24 hours): Phase 1 (FS mem backend, 12h) + Phase 2 (Clock, 5h) + Phase 3 start
(Net fixtures, 7h).
**Week 2** (~20 hours): Phase 3 finish (3h) + Phase 4 (Faults, 7h) + Phase 5 (golden tests,
examples, docs, 10h).
**Buffer** (~16 hours): the fsBackend widening is the risk item; interface churn in `fs_root.go`
deserves a full regression sweep.

**Total: ~60 hours across 2 weeks** (2× the naive 30h estimate, per the house rule).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| `fsBackend` interface widening perturbs the two existing backends | High | Widening is mechanical (wrap `*os.File` in the handle interfaces); the zip/tar/gzip examples and the full FS test corpus are the regression gate; do it as an isolated first PR |
| Mem FS diverges from real FS semantics in a way the golden test misses | Med | The golden test is the acceptance contract; every mem op has a real-temp-dir twin unit test; documented divergences (mtime) are enumerated, not emergent |
| `AILANG_SEED` coupling: clock flags surprise Rand or the eval harness | Med | Clock flags touch only `ClockContext`; precedence matrix + Rand-independence tests are hard gates (same mitigation shape as m-effect-clock-net-fs-modes) |
| Fault counters drift across engine boundaries (VM `SaveAndResetBudgetChargeScope`) | Med | Counters follow the `randMode` pointer-lifecycle pattern exactly; engine-parity runs in the golden test |
| Fixture/schedule files become a second config format to maintain | Med | Both formats copy `ai_stub_fixtures.go`'s versioned, strict-loader pattern (one precedent, not a new invention); documented in the generated docs surface |
| Simplicity audit flags flag-route growth (6 new run flags) | Low | Accepted cost, visible in `make simplicity-audit`; no env vars added; names reuse the existing `--<effect>-*` family so `--help` groups them |

## Relationship to the Modes Doc (read before planning)

[m-effect-clock-net-fs-modes](m-effect-clock-net-fs-modes.md) (planned, P1, re-scored by D-64)
adds the **type-level** mode annotations `Clock[mode=pinned]`, `FS[mode=fixture]`,
`Net[mode=recorded]`, wired to the runtime switches that exist — and explicitly authorizes
"Net recorded: label-only until that engine exists" and reusing the sandbox as FS's fixture
root. **This doc is complementary, not duplicate:** it builds the runtime engines those mode
rows eventually dispatch to — the in-memory FS backend (a *fixture tree*, not a confined real
directory), the recorded-Net engine, and the fault schedule (no modes doc covers faults).
Overlap rules to respect at plan time:
- This doc does not add type syntax; the modes doc does not build backends.
- When the modes doc's `FS[mode=fixture]` / `Net[mode=recorded]` dispatch lands, it should
  target THESE backends (flag `--fs-mem` ≡ `FS[mode=fixture]`'s runtime; `--net-fixtures` ≡
  `Net[mode=recorded]`'s runtime), so the two docs must not fork the backend selection logic —
  one `fsBackendFor` arm, one fixture table.
- The modes doc's design freeze ("no new runtime subsystems: wire to existing switches") predates
  these engines; its planner should treat this doc as the switch source of truth for
  FS/Clock/Net.

## Verification Log

Claims this design rests on, each verified against the code on 2026-12-15 (v1.0.1, tree at
`dev`). Negative-existence claims carry their own row (house rule).

| # | Claim | Evidence |
|---|-------|----------|
| V1 | No FS/Clock/Net substitute exists in the CLI or env | Enumerated every `run` flag in `cmd/ailang/main_run.go` (ai-stub, ai-stub-fixtures, fs-max-bytes, net-allow-*, … — none substitute an implementation); `internal/config/compiler.go`'s registry holds only `AILANG_FS_SANDBOX`, `AILANG_FS_SANDBOX_DEBUG`, `AILANG_FS_MAX_BYTES`, `AILANG_NET_MAX_BYTES`, `AILANG_SEED` for FS/Clock/Net. Note: the `internal/cli` path named in the task does not exist — the CLI is `cmd/ailang` |
| V2 | `--seed` and `--virtual-time` are dead for the effect runtime | `internal/runner/run.go:191-196` — `opts.Seed`/`opts.VirtualTime` are only printed as status lines; no other reference in the package; the real switch is `AILANG_SEED` read by `loadEffEnv` (`internal/effects/context.go:570-589`) |
| V3 | Both engines dispatch effects through one `EffContext` | Evaluator builtins call `effects.Call` (`internal/builtins/fs.go:25`); the VM converts values and calls the same `spec.Impl(vm.Effects, …)` (`internal/vm/effects.go:25-45`); `VM.Effects` is the same context type (`internal/vm/vm.go:60`) |
| V4 | Capability + budget enforcement precede op dispatch | `effects.Call` runs `RequireCapWithBudget` before registry lookup (`internal/effects/ops.go:66-68`); `BudgetContext.CheckAndConsume` is effect-keyed (`internal/effects/budget.go:210`) |
| V5 | The `fsBackend` seam exists but is `*os.File`-typed | `internal/effects/fs_root.go:29-40` — `Open`/`OpenFile` return `*os.File`; two backends (`hostFS`, `fileguard.Root`); `fsBackendFor` picks by `Env.Sandbox` |
| V6 | Exported FS helpers back zip/tar/gzip and return `*os.File` | `FSOpen`/`FSCreate`/`FSWriteFile`/`FSMkdirAll`/`FSRemove`/`FSStat` in `fs_root.go`; callers `internal/builtins/zip.go:337,425,452`, `tar.go:126,428,469-481`, `gzip.go:269` |
| V7 | Named-test/property bodies are checked pure; effectful ones route to `ailang run --caps` | `internal/testing/entry_effect_error.go` ("bodies are checked pure (m-named-test-blocks.md, v0.29.0) … Effectful verification belongs in an exported entry run with `ailang run --caps …`"); `m-named-test-blocks` Non-Goals: "bodies stay pure bool expressions" |
| V8 | `ailang.toml` has no test/substitute section | `internal/manifest/schema.go` defines package/exports/dependencies/effects only (repo manifest example `executor_oauth/ailang.toml`) |
| V9 | No fault-injection machinery exists | `grep -rn "fault" internal/effects/` → no non-test hits; the FS op table (`fs.go` `init()`) has no failure-scheduling hook |
| V10 | The FS op table has no `fsync`/`open` op (Blood's demo names both) | The full registered FS op list is the `init()` block in `internal/effects/fs.go` (readFile…renameFileResult); AILANG's durable-write surface is write→rename, which the fault schedule covers |
| V11 | Proposed error codes are unallocated | `grep -rn "E_FS_FAULT\|E_NET_FIXTURE\|E_FS_BACKEND"` over `internal/`, `cmd/`, `std/` → empty. Existing `E_FS_*` namespace: FILE_TOO_LARGE, PROTECTED, SANDBOX_UNAVAILABLE, WRITE_TOO_LARGE; Net uses `E_NET_*` (TYPE_ERROR, INVALID_URL, BODY_TOO_LARGE…) |
| V12 | Every `.ail` snippet in this doc compiles | `ailang check` on all three examples → "✓ No errors found!" (v1.0.1, 2026-12-15) |
| V13 | The AI-stub precedent installs a handler from a flag, not env | `cmd/ailang/ai_handlers.go:23-32` `setupAIHandler(effCtx, cfg, …)`; fixtures loaded by `LoadStubFixtures` with strict validation and loud misses (`internal/effects/ai_stub_fixtures.go:1-20`) |
| V14 | `verify_examples.go` does not honour manifest `run_flags` | `scripts/verify_examples.go:380-395` builds args from caps/AI-stub/entry metadata only; `run_flags` appears only in `backfill_manifest_modules.go` — hence the acceptance examples live in a non-runnable `examples/` subdir with their own golden test |
| V15 | Policy runs refuse widening flags by name; substitutes would not be in that list | `cmd/ailang/run_policy.go:60-84` `refusedWithPolicy` (caps, env, model, … — none of the proposed substitute flags); policy sets the sandbox via env (`applyRunPolicy`), which the `--fs-mem` conflict rule catches |

## Related Documents

**Directly coordinated (see "Relationship to the Modes Doc"):**
- [m-effect-clock-net-fs-modes](m-effect-clock-net-fs-modes.md) — planned; the TYPE-LEVEL modes for
  the same three effects. Distinct from this doc (verified by reading, 2026-12-15): it surfaces
  *existing* runtime switches in types and explicitly leaves Net recorded "label-only until that
  engine exists" — this doc builds the engines. The duplicate/coverage gate score for that doc is
  in the warn band, not reject: the split is "type annotations" vs "runtime backends + faults",
  and the overlap rules above keep them from forking.
- [m-effect-handlers](m-effect-handlers.md) — planned; the in-language `handle … with` lane this
  doc deliberately does not take (Non-Goal).
- [m-named-test-blocks](../../implemented/v0_29_0/m-named-test-blocks.md) — implemented; the
  purity contract this doc leaves untouched (Q2's measured reason).
- [m-ailang-fs-result](../../implemented/v0_16_0/m-ailang-fs-result.md) — implemented; the
  `Result`-returning FS variants the fault-schedule example recovers through.
- [M-EXECUTOR-POLICY-HARDENING](../../implemented/v0_41_0/m-executor-policy-hardening.md) — shipped;
  the `fsBackend` seam, protection checks and policy flag-refusal list this doc extends (V5, V6, V15).
- [ai-language-landscape.md](../../ai-language-landscape.md) — the living tracker; E3 "Handle"
  layer, Blood and Silk rows (the prior art), and AILANG's reference row to update on ship.

## References

- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- [PROGRAM.md](../../PROGRAM.md) — routing: extension-first bias (host flags, not core change)
- Blood (blood-lang.org) — `provide MemFs` / `FixedClock` / the fsync-fault WAL demo (tracker row,
  seen 2026-12-15)
- Silk (silklang.org) — "every effect has a stand-in", provider swap at main (tracker row)
- #1497 — the `--ai-stub-fixtures` precedent this doc's fixture formats copy
- #1502 / m-namedtest-tempfile-leak — the temp-copy hygiene that shows why shared-checkout
  hermeticity is a real concern, not hypothetical

## Future Work

- **Effectful named tests under substitutes** (the Phase-2 gate): lift `m-named-test-blocks`'
  purity contract *only* for runs whose effects are substituted (mem FS + recorded Net + fixed
  clock), gated on a measured demand signal from the pkg swarm (e.g. packages currently shipping
  entry-run test scripts in checkout dirs). That doc — not this one — adds the `ailang.toml
  [test]` route and re-opens `ailang test` flags.
- **In-language handlers** ([m-effect-handlers](m-effect-handlers.md)) — only if host flags
  measurably stop being enough (per the task lane); the backends built here are the runtime those
  handlers would install.
- **A fixture recorder** (`--net-record` → fixture file) if hand-authoring fixtures measurably hurts.
- **Substitutes for Stream/Process** following the same one-arm pattern.
- **Landscape tracker**: when this ships, move AILANG's E3 cell from "⚠️ Only at the host level"
  to name FS/Clock/Net stand-ins and fault injection.

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15
