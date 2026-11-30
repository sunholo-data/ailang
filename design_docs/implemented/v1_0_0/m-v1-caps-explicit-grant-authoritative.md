# M-V1-CAPS-EXPLICIT-GRANT: explicit `--caps` is authoritative; `E_CAPS_MISSING` pre-flight stays for `--caps auto` and `[bin]` shims

**Status**: Implemented (attended, 2026-11-30) — `PreflightEntryCaps` / `grantChosenExplicitly` in `internal/runner/caps_preflight.go`, routed from `run.go`; tests `internal/runner/caps_contract_test.go`.
**Implementation note — one addition to the design:** a `--policy` worker's grant is also treated as unchosen (pre-flighted). `applyRunPolicy` passes the policy's `allowed_caps` to the runner as a plain explicit list, so without the `opts.Policy != nil` gate the explicit-bypass would have silently freed policy runs too. Strictness only widens; `--policy` behaviour is unchanged from rc.1.
**Target**: v1.0.0 (post-rc.1, pre-final-tag — amends the shipped D1 contract before 1.0.0 final)
**Priority**: P0 (blocks a pinned downstream release)
**Estimated**: 1 day (implementation ~10–20 LOC + docs + tests)
**Dependencies**: None (narrows the gate shipped as part of [m-v1-public-surface-hygiene.md](../../planned/v1_0_0/m-v1-public-surface-hygiene.md) §5.3, pre-ruled `D1=a` in [m-v1-rc1-readiness-and-dx-swarm.md](./m-v1-rc1-readiness-and-dx-swarm.md))
**Ruling**: Mark, attended, 2026-11-30 — option (a). Recorded in [§ High-Impact Decisions](#high-impact-decisions).

**Related Documents:**
- [Triage row (source of this doc)](../../planned/ailang-core-triage/caps-preflight-explicit-grant.md) — mechanism, repro, downstream casualty
- [m-v1-rc1-readiness-and-dx-swarm.md](./m-v1-rc1-readiness-and-dx-swarm.md) — `D1=a` decision table (line 138) and risks table (line 382): the shipped pre-flight contract this doc amends
- [m-v1-public-surface-hygiene.md](../../planned/v1_0_0/m-v1-public-surface-hygiene.md) — M4/M5 origin of the pre-flight (§5.3), `[bin]` pinning (§5.2), and the `D2` no-escape-hatch decision

---

## Problem Statement

**Ruling (Mark, attended, 2026-11-30):** an explicit `--caps` list is authoritative. `CheckMissingEntryCaps` (`internal/runner/caps_preflight.go:66`) must stop refusing a deliberate narrow explicit grant.

**Current State (verified):**

- `ailang run --caps IO` on an entrypoint that declares `{IO, FS}` exits 1 at startup with `E_CAPS_MISSING`, before any code runs — even though the caller deliberately granted a least-privilege subset and the runtime already refuses ungranted effects at point of use (`EffContext.RequireCap`, `internal/effects/context.go:379`; "deny if not granted" is step 1 of `Call`, `internal/effects/ops.go:61`, func at `:83`). The call site (`internal/runner/run.go:293`) runs the pre-flight unconditionally (gated only by `--write-env-snapshot`), with no distinction between an explicit list and `--caps auto`.
- An effect row is an **upper bound** on what an entry *could* do, and every effect operation is capability-checked at use. A narrower explicit grant was therefore never unsafe: the program either never reaches the ungranted effect (runs fine) or fails at first use with a `CapabilityError` — which, unlike the pre-flight refusal, happens *after* the caller saw exactly the grant they asked for. A4's "fail before partial side effects" (`m-v1-public-surface-hygiene.md` §5.1, probe row 3) does not apply when a human chose the grant: the partial side effects ran under exactly and only the authority that human handed over.
- The current rule pushes multi-mode CLIs to **grant the maximum**. Real casualty: `ailang-parse` PR #187 now grants `AI` **plus `Process`** for a DOCX parse, because `docparse/main` declares the union row `{AI, Clock, Env, FS, IO, Net, Process}` over all format parsers, and the pre-flight refuses anything narrower. That is the opposite of A4's "no ambient authority": a wrapper that only needs `AI` for one format must also hold `Process` (arbitrary subprocess execution) for every format.
- Downstream is pinned waiting: `sunholo-data/ailang_parse` 0.61.0 is pinned to `ailang` v0.64.1 (ailang_parse #186, CI red on `main`) pending this contract so it can narrow its wrapper back to per-format grants.

**Impact:** every multi-mode `[bin]` package (ailang-parse is the first) and every scripted caller that wants least-privilege grants. Blocker for the downstream release; annoyance for anyone composing `ailang` into a pipeline.

## Goals

**Primary Goal:** An explicit non-empty `--caps` list on a direct human invocation runs with no pre-flight refusal, with a one-line stderr note naming declared-but-ungranted effects; pre-flight refusal is preserved for `--caps auto` and `[bin]` shim invocations; point-of-use runtime enforcement is unchanged.

**Success Metrics:**
- `ailang run --caps <narrow>` on an entry declaring a wider row: exit code determined by execution, not by the pre-flight; exactly one stderr note line naming the declared-but-ungranted effects.
- `--caps auto` behavior byte-identical to rc.1 (disclosure line, `Process` refusal, pre-flight).
- `[bin]` shim invocations: pre-flight still refuses (exit 1, `E_CAPS_MISSING`) when the pinned grant is narrower than the declared row.
- Zero changes under `internal/effects/` (runtime enforcement untouched).
- ailang-parse can express per-format grants (`--caps AI` for a DOCX parse) without holding `Process`.

## High-Impact Decisions

| Decision | Options | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|---|
| `D1`: explicit `--caps` list is authoritative — pre-flight refusal removed for it | (a) authoritative + stderr note *(ruled)* · (b) keep rule, add `--caps-strict` opt-in · (c) downstream splits per-effect-set entrypoints | Re-opens the shipped v1.0 CLI authority contract (`D1=a` in the rc1 swarm doc) | **human — ruled 2026-11-30 (option a)** | design | med |
| `D2`: pre-flight retained for `--caps auto` and `[bin]` shims | keep for both *(ruled)* · drop entirely | No human chose those grants; A4 "fail before partial side effects" applies there | **human — ruled 2026-11-30** | design | low |
| `D3`: stderr note for narrow explicit grants | one line naming declared-but-ungranted effects *(ruled)* · silent | A narrow grant must be visible, not silent (machines parse stderr) | **human — ruled 2026-11-30** | design | low |
| `D4`: how the runner distinguishes a shim invocation from a human explicit grant | gate on `--package-dir` presence *(recommended, verified below)* · new shim marker flag | A shim's pinned grant is otherwise indistinguishable from a human explicit list; wrong gate silently frees shims from pre-flight | agent (design here is binding) | design | low |
| `D5`: empty `--caps` (flag absent or `--caps ""`) on a human invocation | keep pre-flight refusal *(recommended)* · treat as authoritative zero-width grant | Changes the default `ailang run` UX for every declaring entrypoint if flipped | agent | design | low |

### Design Freeze

- [x] `D1 = (a)`: explicit non-empty `--caps` list is authoritative — no pre-flight refusal (Mark, 2026-11-30).
- [x] `D2`: pre-flight stays for `--caps auto` and `[bin]` shims (Mark, 2026-11-30).
- [x] `D3`: one-line stderr note naming declared-but-ungranted effects on the bypass path (Mark, 2026-11-30).
- [x] `D4`: shim gate = `--package-dir` presence (shims always pass it; verified below).
- [x] `D5`: empty grant keeps today's refusal (no behavior change beyond the ruling).
- [x] No `--caps-strict` flag in this contract (no concrete consumer found; see Open Questions).

### Deferred Decisions

- Exact wording of the stderr note line — **agent may choose**, provided it names the entrypoint, the declared-but-ungranted effects, and fits on one line.
- Whether the note is suppressed by explicit `--quiet` only (matching the `D1=a` auto-disclosure rule `!opts.ExplicitQuiet`) — **agent may choose**, provided the default (implicit) quiet does NOT suppress it.
- Whether `CheckMissingEntryCaps` grows a mode parameter or the call site gates the call — **agent may choose**.
- Test file placement (extend `caps_preflight_test.go` vs a new file) — **agent may choose**, noting `internal/runner/` file-count constraints.

## Solution Design

### Overview

The pre-flight's *legitimate* job under `D1=a` is to catch grants nobody chose: `--caps auto` (resolved, not chosen per-run) and `[bin]` shims (pinned at install by a package manifest, not by the invoker). A human typing `--caps AI` chose their grant; refusing it adds no safety the runtime doesn't already provide, and its observable effect is to pressure humans into maximum grants.

The fix is at the call site, in `internal/runner/run.go` (lines 276–297): `ExpandCapsFlag` already returns `usedAuto` — true iff an `auto` token was present in the raw `--caps` value, false for a pure explicit list. That flag, plus the shim gate (`opts.PackageDir != ""`, see `D4`), is everything needed to route the three modes:

```go
// internal/runner/run.go, replacing the unconditional pre-flight call
switch {
case usedAuto || opts.PackageDir != "":
    // no human chose this grant: --caps auto resolves it, a [bin] shim
    // pins it at install. Pre-flight refusal stands (D2).
    if opts.Env.WriteEnvSnapshot == "" {
        if preflightErr := CheckMissingEntryCaps(result.Interface, entry, caps); preflightErr != nil {
            fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), preflightErr)
            return 1
        }
    }
case strings.TrimSpace(caps) != "":
    // explicit non-empty human grant: authoritative (D1). Name what the
    // entry declares but was not granted (D3), then run; point-of-use
    // enforcement handles the rest, unchanged.
    if missing := EntryUngrantedEffects(result.Interface, entry, caps); len(missing) > 0 && !opts.ExplicitQuiet {
        fmt.Fprintf(os.Stderr, "%s: entrypoint %q declares {%s} but --caps granted only {%s}; first use of an ungranted effect will fail\n",
            yellow("Note"), entryName(entry), strings.Join(missing, ", "), caps)
    }
    // (empty caps falls through: pre-flight refusal, unchanged — D5)
default:
    if opts.Env.WriteEnvSnapshot == "" {
        if preflightErr := CheckMissingEntryCaps(result.Interface, entry, caps); preflightErr != nil {
            fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), preflightErr)
            return 1
        }
    }
}
```

`CheckMissingEntryCaps` itself (`internal/runner/caps_preflight.go:66`) is unchanged — it keeps doing exactly what it does today; only *when it runs* changes. A small helper `EntryUngrantedEffects(iface, entry, caps) []string` (or reuse of the existing declared−granted−`{Debug}` computation, factored out of `CheckMissingEntryCaps`) supplies the note's effect list. **`internal/effects/` is not touched**: `RequireCap` denial at point of use is the enforcement that stays.

### The shim gate (D4) — why `--package-dir`

This is the one load-bearing mechanism subtlety. A `[bin]` shim is **not** distinguishable from a human explicit grant by its `--caps` value alone: `shimBody` (`internal/pkg/bin.go:257`, runArgs at `:262`, POSIX branch) renders

```sh
exec "<ailang>" run --quiet --package-dir <absPkgDir> --entry <entry> [--caps <pinned>] <file> --
```

and `resolveBinCaps` (`cmd/ailang/pkg_bin.go:146`, which reads `runner.ResolveAutoCaps` / `runner.EntryDeclaresEffect`) resolves `caps = "auto"` to a **pinned explicit list at install time** (the entry's full declared row, minus `Process`). So by the time `run.go` sees it, a shim invocation is `usedAuto == false` with a non-empty explicit list — exactly the shape the `D1` bypass would free. The gate must therefore be `opts.PackageDir != ""` (every shim passes `--package-dir`; its own flag help says so: *"What an installed [bin] shim passes."*, `cmd/ailang/main_run.go:91`).

Consequence (accepted): a human who explicitly passes `--package-dir` on a direct `ailang run` gets the strict path. That is conservative in the right direction (strictness only widens), and `--package-dir` is a package-machinery flag, not a normal human spelling.

### What each mode does after this change

| Invocation | Pre-flight | Behavior |
|---|---|---|
| `run --caps IO` (entry declares `{IO,FS}`) | **bypassed** (explicit non-empty, no `--package-dir`) | Runs. One stderr note line naming `FS` (unless explicit `--quiet`). First `FS` op fails at use with `CapabilityError`. |
| `run --caps IO,FS` (entry declares `{IO,FS}`) | runs, passes | Unchanged from rc.1: silent, exit 0/1 by execution. |
| `run --caps auto` | **kept** (usedAuto) | Unchanged: grant resolved from the declared row, `Process` refused by `ExpandCapsFlag`, disclosure line per `D1=a`. |
| `[bin]` shim (pinned full row) | **kept** (`--package-dir`) | Unchanged: passes trivially — the pin is the full declared row. |
| `[bin]` shim (pinned narrow, package chose it) | **kept** | **Refused** `E_CAPS_MISSING` at startup. See Downstream. |
| `run` (no `--caps` at all) | **kept** (empty grant, `D5`) | Unchanged: refused `E_CAPS_MISSING` naming the full row — today's default UX. |
| `run --write-env-snapshot` | skipped | Unchanged from rc.1 (snapshot path predates this doc). |

### Implementation Plan

**Phase 1: contract in code** (~4 hours)
- [ ] Factor the declared−granted−`{Debug}` computation (or add `EntryUngrantedEffects`) in `internal/runner/caps_preflight.go`.
- [ ] Gate the `run.go:293` pre-flight call on `usedAuto || opts.PackageDir != ""`; add the `D3` note on the explicit-narrow path (suppressed only by explicit `--quiet`).
- [ ] `internal/effects/`, `internal/eval/`, `internal/vm/`: zero diffs.

**Phase 2: tests** (~3 hours)
- [ ] Test matrix below, extending `internal/runner/caps_preflight_test.go` / `run` integration tests.
- [ ] Regression: `TestCapsHygiene_CheckMissingEntryCaps` (TST-RC1-18) must still pass unchanged — it tests `CheckMissingEntryCaps` directly, which is unmodified.

**Phase 3: docs + downstream** (~2 hours)
- [ ] Update the `--caps` flag help and `docs/` capability guide: explicit list is authoritative and self-narrowing; `auto` and shims stay pre-flighted.
- [ ] Note in `docs/` packages guide: shims stay strict; a package wanting narrower shim grants adds narrower `[bin]` entries (per-format entrypoints), not narrow `caps` pins.

### Files to Modify/Create

**Modified files:**
- `internal/runner/caps_preflight.go` (+~15 LOC) — `EntryUngratedEffects` helper (or refactor of the existing set computation)
- `internal/runner/run.go` (+~10 LOC) — mode routing at the pre-flight call site (lines 276–297)
- `internal/runner/caps_preflight_test.go` (+~80 LOC) — test matrix
- `docs/` capability/packages pages (+small) — contract wording

**Explicitly NOT modified:** `internal/effects/*` (runtime enforcement), `internal/pkg/bin.go` (shim rendering), `cmd/ailang/pkg_bin.go` (install pinning).

## Test Matrix

| # | Case | Expected |
|---|---|---|
| 1 | Explicit narrow: entry declares `{IO,FS}`, `run --caps IO` (no `--package-dir`) | **Runs.** Exactly one stderr line noting `FS` declared-but-ungranted (unless explicit `--quiet`). Reaching an `FS` op → runtime capability error, exit 1. Pure-IO path → exit 0, side effects performed. |
| 2 | Explicit narrow + explicit `--quiet` | Runs, note suppressed. |
| 3 | `--caps auto`, entry row includes `Process` | **Refused** at startup (`auto will not grant Process`) — unchanged rc.1 behavior. |
| 4 | `--caps auto`, entry row without `Process` | Runs; pre-flight executed (kept) and passes; auto-disclosure line per `D1=a`. |
| 5 | Shim: invocation shaped like a shim (`--package-dir <dir> --caps <narrow>`), entry declares wider | **Refused** `E_CAPS_MISSING` at startup, exit 1, no code runs. |
| 6 | Shim: pinned full row (`--package-dir <dir> --caps <full row>`) | Runs, no note (declared∖granted = ∅). |
| 7 | Empty grant: `run` with no `--caps`, entry declares `{IO}` | **Refused** `E_CAPS_MISSING` — unchanged default UX (`D5`). |
| 8 | Regression: `TestCapsHygiene_CheckMissingEntryCaps` (TST-RC1-18), `TestCapsHygiene_RunPreflightAndAutoDisclosure` | Pass unchanged — `CheckMissingEntryCaps` itself is unmodified. |

## Non-Goals

- **No `--caps-strict` flag.** Ruled out absent a concrete consumer: grep of `internal/`, `cmd/`, `docs/`, `design_docs/` for `caps-strict`/`CapsStrict` returns zero hits (verified 2026-11-30). See Open Questions for the one hypothetical consumer.
- **No change to `--caps auto` semantics** (disclosure, `Process` exclusion, `Secret` handling) — those are settled `D1=a` and untouched here.
- **No change to install-time `[bin]` pinning or `--grant-new-caps` widening consent** (`m-v1-public-surface-hygiene.md` §5.2).
- **No per-route pre-flight for `serve-api`** — already a stated non-goal there.
- **No removal of point-of-use capability checks** — they are the enforcement; the pre-flight is only a startup convenience for unchosen grants.

## Downstream (ailang-parse)

`sunholo-data/ailang-parse` is unblocked by this ruling to revert PR #187's workaround: the wrapper invokes `ailang run --caps AI` (or per-format lists) instead of granting `AI,Process`.

**Shims stay strict:** `ailang install` pins a `[bin]` entry's caps from the entry's full declared row (`resolveBinCaps`), so `docparse`'s shims keep the full `{AI, Clock, Env, FS, IO, Net, Process}`-shaped row until the package **adds narrower `[bin]` entries** — per-format entrypoints in the `convert_local` pattern — at which point install pins each entry's own row and each shim narrows with it. A package must not narrow by pinning `caps` under a wide `[bin]` entry: that invocation still reaches the pre-flight (it is shim-shaped) and is refused. Narrow the entry, not the pin.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Wrong shim gate frees shims from pre-flight (they look like explicit grants) | High — reopens ambient-authority hole the pinning was for | Gate on `--package-dir`, which every shim passes (`shimBody`); test #5 pins the shim-shaped invocation refused. |
| Machines parsing stderr now see a new note line | Med | It is one line on stderr, only on the narrow-explicit path, suppressed by explicit `--quiet`; stdout byte-identical. Update the stability/docs row for `--caps` in the same PR. |
| "Partial side effects then die" returns for explicit narrow grants | Med (it is the ruled trade) | The note names exactly what is ungranted; the grant is what the human chose, so what ran ran under chosen authority — this is the ruling's rationale, restated in the docs row. |
| Empty-caps semantics flip (`D5`) changes default `ailang run` UX | Med | Frozen: empty keeps refusal (test #7); bypass requires a non-empty explicit list. |
| rc1-era harnesses rely on refusal of narrow explicit grants | Low | Fixed-caps harnesses (`tools/verify_examples.sh:65`, `make/test.mk`) grant full rows; the M5 census output already covers them — re-run the census with the new gate in the same PR. |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No evaluation-semantics change. |
| A2: Replayability | 0 | No change. |
| A3: Effect Legibility | +1 | The `D3` note makes a narrow grant legible instead of silent; declared effects stay in the row. |
| A4: Explicit Authority | +1 | Removes the incentive to grant the maximum row (the `AI+Process`-for-a-DOCX-parse outcome); authority stays explicit and point-of-use-gated. |
| A5: Bounded Verification | 0 | No change. |
| A6: Safe Concurrency | 0 | No change. |
| A7: Machines First | 0 | Note is one line, stderr, machine-parseable; no human-only formatting. |
| A8: Minimal Syntax | +1 | Removes a flag-level refusal path rather than adding surface (`--caps-strict` rejected). |
| A9: Cost Visibility | 0 | No resource accounting change. |
| A10: Composability | +1 | Multi-mode wrappers (`ailang-parse`) can compose per-format grants instead of max-granting. |
| A11: Structured Failure | 0 | Failure modes unchanged (`CapabilityError` at use, `E_CAPS_MISSING` where kept). |
| A12: System Boundary | 0 | No boundary change. |

**Net Score: +4** ✅ Proceed to implementation.

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced.
- [x] A3 (Effects): no hidden side effects — the note *adds* legibility.
- [x] A4 (Authority): no ambient access granted; the change removes a pressure *toward* ambient authority.
- [x] A7 (Machines First): one stderr line, suppressible; stdout unchanged.

## Verification Log

Every load-bearing claim above, checked against the code on 2026-11-30 (repo @ v1.0.0-rc.1):

| Claim | How verified | Result |
|---|---|---|
| `CheckMissingEntryCaps` compares declared row vs granted caps with no explicit/auto distinction | Read `internal/runner/caps_preflight.go:66` | Confirmed — declared−granted−`{Debug}`, refuses on any missing effect, mode-agnostic |
| Pre-flight call site is unconditional (except `--write-env-snapshot`) | Read `internal/runner/run.go:276–297` | Confirmed — `usedAuto` is computed at :276 and available but unused for gating the :293 call |
| `ExpandCapsFlag` returns `usedAuto=true` iff an `auto` token is present; pure explicit lists pass through unchanged | Read `internal/runner/caps_preflight.go:18–53` | Confirmed |
| Runtime refuses ungranted effects at point of use, independently of the pre-flight | Read `internal/effects/ops.go:61` (`Call`: "deny if not granted" step 1, func at `:83`), `internal/effects/context.go:379` (`RequireCap` → `CapabilityError`) | Confirmed — enforcement is orthogonal and untouched |
| Shims pass `--package-dir` and a pinned explicit `--caps` list | Read `internal/pkg/bin.go:222–290` (`WriteShimPinned` `:222`, `shimBody` `:257`: runArgs = `run --quiet --package-dir <abs> --entry <e> [--caps <pinned>] <file> --`) | Confirmed — shim grants are explicit-shaped; `--package-dir` is the discriminator |
| `resolveBinCaps` pins `auto` to the entry's full declared row at install | Read `cmd/ailang/pkg_bin.go:146–181` (`ResolveAutoCaps`, `EntryDeclaresEffect` Process refusal) | Confirmed |
| `--package-dir` flag help names shims as its passer | Read `cmd/ailang/main_run.go:91` | Confirmed — "What an installed `[bin]` shim passes." |
| No `--caps-strict` flag exists anywhere (negative-existence) | `grep -rn "caps-strict\|CapsStrict" internal/ cmd/ docs/ design_docs/` | Empty — unallocated name, no consumer |
| Auto-disclosure / `Process` refusal / `Secret`-in-auto are shipped `D1=a` behavior | Read `m-v1-rc1-readiness-and-dx-swarm.md` D1 row (line 138) + risks (line 382); `m-v1-public-surface-hygiene.md` §5.2 | Confirmed |
| `ailang-parse` PR #187 grants `AI+Process`; `sunholo_parse` 0.61.0 pinned to v0.64.1; CI red on `main` | Cited from the triage row (downstream repo, not verifiable here) | Reported by [triage row](../../planned/ailang-core-triage/caps-preflight-explicit-grant.md); not re-verified in this repo |

## Open Questions

1. **`--caps-strict` consumer (not added, per the ruling).** No concrete consumer exists today (grep above). The one hypothetical: a CI that wants to *assert* a wrapper's grant covers its entry row and fail fast on drift. If that consumer materializes, it is a separate doc — this contract does not reserve the flag name.
2. **`serve-api` per-route pre-flight** — already follow-up work in `m-v1-public-surface-hygiene.md`; unchanged by this ruling.

## References

- **Triage row (origin)**: `design_docs/planned/ailang-core-triage/caps-preflight-explicit-grant.md` (merged, PR #2508)
- **Shipped contract being amended**: `design_docs/implemented/v1_0_0/m-v1-rc1-readiness-and-dx-swarm.md` — `D1=a` (decision table, line 138), risks (line 382)
- **Pre-flight origin spec**: `design_docs/planned/v1_0_0/m-v1-public-surface-hygiene.md` §5 (M4/M5)
- **Downstream**: sunholo-data/ailang-parse — PR #187, ailang_parse #186
- **Ruling**: Mark, attended session, 2026-11-30 — option (a), recorded verbatim in the task directive and reflected in the Design Freeze above.

## Future Work

- ailang-parse per-format `[bin]` entries (`convert_local` pattern) so its shims narrow without this runner change.
- Revisit `D5` (empty-grant refusal) only if a wrapper-zero-caps use case appears.