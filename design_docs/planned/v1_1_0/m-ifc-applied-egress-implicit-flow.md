# M-IFC-APPLIED-EGRESS-IMPLICIT-FLOW: the 2026-12-15 IFC rulings as four independent phases

**Status**: Planned (proposer output — nothing here lands without human approval)
**Target**: v1.1.0
**Priority**: Phase 1 P0 (security soundness); Phases 2–3 P1; Phase 4 P2
**Estimated**: Phase 1 ~3 days; Phase 2 ~2 days; Phase 3 ~2 days + corpus triage; Phase 4 ~0.5 day
**Dependencies**: M-IFC-CROSS-MODULE M1–M4 (landed, #2185) and the #1719 callable/summary machinery (landed, v0.56.0). No unlanded dependencies.
**Issues**: [#2187](https://github.com/sunholo-data/ailang/issues/2187), [#2591](https://github.com/sunholo-data/ailang/issues/2591), [#2131](https://github.com/sunholo-data/ailang/issues/2131) notes 4–5, #1134 comment errata
**Rulings** (Mark Edmondson, attended 2026-12-15; recorded on each issue — decided, not open):

- **#2187**: publish inferred parameter rules through the iface `applied` label the F4 schema ruling reserved. No schema change; v2 already carries the field.
- **#2591**: option (a) — opt-in `[ifc] egress_forbid = [...]` in ailang.toml, applied by the checker to std egress (writeFile/appendFile, httpRequest bodies, AI prompts, println/log).
- **#2131 note 4** (D-TRIAGE-60 = A, 2026-11-09): conservative implicit flow — a condition/predicate label joins into the value it selects, one rule for `if` and `filterE`.
- **#2131 note 5** (D-TRIAGE-61 = A): `check --package` reports per-module IFC results but still exits non-zero, and publish stays atomic.

> **Semantics changes to `internal/types`** (AGENTS.md: security- and semantics-sensitive). Phases 1
> and 3 change what a *correct* program is: previously-accepted programs will be rejected. Full gate
> applies: this doc → human approval → sprint-planner → "execute sprint" → sprint-executor → evaluator.
>
> **Quorum: not run** (attempted 2026-12-15 in the coordinator environment, recorded per the skill's
> never-silent-pass rule): `gpt5-6-sol` absent (auth: no `OPENAI_API_KEY`), `gemini-3-1-pro` absent
> (unreachable: Vertex ADC 403 `aiplatform.endpoints.predict` denied). The optional N-reviewer quorum
> degrades to zero reviewers there; this doc goes to the human reviewer with the Verification Log as
> its evidence.

## Problem Statement

Four IFC gaps remain after #2185 made a library's *declared* IFC facts bind its importers:

1. **#2187 — inferred parameter rules do not cross module boundaries.** Within one module the
   checker infers demands for unannotated parameters (#1719: `relay(x) = gate(x)` where `gate`
   forbids `email` gives `relay.x : forbid email`). Across a boundary the inference is lost: an
   importer passes a `string<email>` through `relay` and checks clean. Verified live on v1.0.1
   (V1): the two-module package passes `ailang check --package`; the identical code in one module
   is rejected with `value labelled <email> reaches parameter "s" of gate (via relay)`. The
   documented workaround is annotating the exported parameter — correct but easy to forget, and
   the library author may not know which labels importers use.

2. **#2591 — no stdlib egress sink refuses labels.** `writeFile("/dev/null", gen())` where
   `gen() -> string<apikey>` checks clean (V10). No std egress function declares a `{not ℓ}`
   refinement, so a package-level guarantee such as "document content never leaves without the
   redactor" needs hand-written wrappers per egress plus a lint. Ruling: opt-in package policy.

3. **#2131 note 4 — implicit flow differs by construct.** On current dev (V15): `viaIf` (a value
   selected by an `if` on a `<structure>`-labelled condition into a `{not structure}` sink) is
   **accepted**; the same selection through `filterE` is **refused** (`<client> ⊔ <structure>`
   reaches the sink). The labels guide documents this as a limitation: "Explicit-flow only (no
   implicit-flow tracking)" (`docs/docs/guides/ifc-labels.mdx:115`). D-TRIAGE-60 = A adopts the
   conservative rule; the `if` side has **not landed** (live repro at v1.0.1, no commits since
   2026-11-01 touch it, V15). `filterE`'s conservatism is real but **accidental** — it falls out
   of the imported-callee argument join (V16), so nothing pins it.

4. **#2131 note 5 — per-module results vs atomic publish.** `check --package` already reports
   per-module ✓/✗ and exits 1 on any failure (V17); publish is all-or-nothing (one tarball, one
   quality gate). D-TRIAGE-61 = A ratifies that behavior. What is missing: machine-readable
   per-module results (the JSON output has no per-file status list, V23), the decision record
   itself, and one stale comment (`examples/runnable/contracts/inbox_injection_v2.ail` still says
   only Z3 catches label violations — verified still true *for that file's shape*, V18, so the fix
   is a rewording, not a deletion).

**Who is affected:** every package that relies on IFC labels as a security control. Items 1 and 3
are soundness holes (a labelled value can reach a sink the language appears to forbid); item 2 is
the missing opt-in that would make the stdlib surface enforceable at all.

## Goals

**Primary goal:** close the four ruled IFC gaps, each phase independently shippable and
independently revertible.

**Success metrics:**
- The #2187 repro (library `relay` over `{not email}` gate) fails in the importer with an error
  that names the imported edge and says the demand is inferred from the library's body.
- With `[ifc] egress_forbid = ["apikey"]`, the #2591 repro (`writeFile("/dev/null", gen())` with
  `gen() -> string<apikey>`) fails at `check`, `run`, `test --package` and the publish quality gate;
  without the policy section, behavior is byte-identical to today.
- The #2131 note-4 repro fails on BOTH `viaIf` and `viaFilterE` (one conservative rule), and a
  pinning test keeps `viaFilterE` failing even if `std/list.filterE` later gains a declared return
  label.
- No std interface changes identity (std `applied` stays bottom; goldens unchanged) except the
  one-time cache epoch bump in Phase 1.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | All three enforcement changes are static, order-independent analyses over a finite lattice |
| A2: Replayability | 0 | No runtime change; labels still erase at compile time |
| A3: Effect Legibility | +1 | Egress policy rides the existing effect-declaring std surface; no hidden effects added |
| A4: Explicit Authority | +1 | A library's body demands become binding authority on importers; egress policy is explicit, per-package, opt-in |
| A5: Bounded Verification | +1 | Local, terminating checks (existing summary fixed point, existing demand checks) |
| A6: Safe Concurrency | 0 | No concurrency surface touched |
| A7: Machines First | +1 | Machine-checkable guarantee ("labelled data cannot egress") replaces hand-written wrappers + lints; JSON per-module results |
| A8: Minimal Syntax | +1 | No language syntax change; one additive TOML key; reuses the reserved iface field |
| A9: Cost Visibility | 0 | Checker cost bounded by the existing analysis budget/limits |
| A10: Composability | +1 | Inferred demands compose across chains of libraries (transitive publication) |
| A11: Structured Failure | +1 | Reuses the existing `sink_refinement` / `param_label_cover` kinds (V20); no new error-code namespace |
| A12: System Boundary | +1 | Boundary crossings (module, egress) become explicit contract |

**Net Score: +8** → **Decision: proceed.** No hard violations (A1/A3/A4/A7 all +1 or 0).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: inferred rules publish through `applied.Constants` (forbid kind only); `applied.Variables` stays reserved | Defines what the reserved F4 field means on the wire forever | human (ruled: the field; the encoding is this doc's proposal) | design | med |
| D2: inferred COVER (Check C) demands are NOT published this phase | An `IFCLabel` cannot express a cover demand without a sub-schema — and the ruling forbids a schema change | human (this doc, ratifiable in review) | design | low |
| D3: applied-at (M2a) stays unpublished; cross-module HOF soundness keeps riding the opaque fallback | Already sound (V9); publication is a precision option, not a soundness need | agent (documented residual) | design | low |
| D4: cache epoch bump v17→v18 with Phase 1 | A stale warm iface (applied=bottom) is *valid* metadata that silently drops inferred rules | compiler (precedent: every IFC publication bumped, V19) | compile | med |
| D5: egress policy = all parameter positions of listed symbols | No per-function position table to rot; a labelled path/URL is itself exfiltration | agent (ruling names bodies/prompts; uniform-all-params is the conservative superset) | design | low |
| D6: policy binds only the declaring package's own modules (effect-ceiling trust model) | Consistency with `[effects].max`; deps compiled under their own (absent) policy | agent (mirrors `validateEffectCeiling`, V13) | design | med |
| D7: `match` guards join into their arm's result, same as `if` conditions | Same implicit-flow channel; excluding guards would leave `match x { _ if secret => data }` leaking | human (extension beyond the ruling's letter — freeze checkbox below) | design | low |
| D8: bare-name `println` treated as egress even when locally shadowed | Runtime resolves the name to the builtin (#2538), so the value really does print | agent (matches runtime; revisit if #2538 changes) | design | low |
| D9: publish stays all-or-nothing (D-TRIAGE-61 = A) | Ruled; consumers of unaffected modules pin the last published version | human (ruled) | design | low |

### Design Freeze

- [x] D1 — encoding of `applied` (this doc, per ruling on the field)
- [x] D9 — atomic publish (ruled)
- [ ] **D2 — cover-kind residual**: reviewer confirms accepting "forbid-only this phase"
- [ ] **D5 — all-params egress rule**: reviewer confirms the conservative superset over the
      ruling's "bodies/prompts" enumeration (a labelled path/URL is exfiltration; the uniform rule
      avoids a per-symbol position table)
- [ ] **D7 — `match`-guard extension**: include (recommended) or strike to the ruling's exact
      letter (`if` only) — striking leaves a guard-shaped hole in the same rule
- [ ] **D8 — `println` shadowing semantics**: confirm against #2538's current runtime behavior
- [ ] Phase ordering (1 → 2 → 3 → 4 recommended, no hard dependencies; see Phase interplay)

## Solution Design

### Overview

Four independent phases. Each is a complete, revertible change:

- **Phase 1 (#2187)**: the producer's IFC export analysis learns the *inferred* forbid demands the
  #1719 summary machinery already computes, and publishes them through the reserved per-parameter
  `applied` label (constants only). The importer's demand check consumes them with a distinct
  "inferred" wording. One cache epoch bump.
- **Phase 2 (#2591)**: `[ifc] egress_forbid` in ailang.toml; the checker treats every parameter
  position of a table-listed std egress symbol (and the bare prelude name `println`) as a
  `{not ℓ}` sink for each forbidden ℓ, for the declaring package's own modules only.
- **Phase 3 (#2131 note 4)**: `if` joins its condition's label into the selected value (both
  walk sites), `match` guards join into their arm (D7); a pinning test makes `filterE`'s
  conservatism contractual. Guide caveat reversed.
- **Phase 4 (#2131 note 5 + errata)**: decision record; per-file statuses in `check --package
  --json`; reword the `inbox_injection_v2.ail` comments.

No parser, AST, HM-type, unification, CoreTI, codegen or iface-schema change in any phase (F1 of
M-IFC-FUNCTION-VALUE-SINKS holds: requirements stay in the IFC domain; no `TLabelled` reaches
CoreTI).

### Phase 1 — publish inferred parameter rules via `applied` (#2187)

**Producer** (`internal/types/ifc_summary.go`, `AnalyzeModuleIFCWithImports`):

1. Run the existing deferred-summary fixed point (`c.summariseModule(file)`,
   `ifc_summary_local.go:392`) before reading summaries. It is currently NOT run by the export
   analysis — only `convergeExportIntrinsics` is (V7) — so the deferred applications this phase
   reads do not exist there today. Gate it exactly as the caller-side walk does
   (`ifc_check.go:107`): `moduleHasIFCRequirements(file) || imports.hasRequirements()`, so the
   cost stays on modules that write labels or import demands.
2. For each function, walk its converged summary's deferred applications
   (`c.summaries["f:"+name].deferred`): for each deferred application, for each argument
   position `k`, for every ρ_i of the owning summary in that argument's (symbolic) label, union
   the target alternative's `params[k].forbid` into `applied[i]`. Demands already record with
   ρ-trimmed args (`recordDeferred`, `ifc_summary_local.go:175`), and replay re-records with
   substitution into outer summaries (V8), so chains of wrappers converge to the transitive
   demand set — a library wrapping another library's `relay` publishes the same forbidden labels.
3. Encode as `IFCParam.Applied.Constants` (sorted, unique — the existing `IFCLabel.validate`
   canonical form enforces it, `ifc_summary.go:118-135`). `Applied.Variables` stays empty (D3).

What is *not* published (D2, D3): inferred cover (Check C) demands — an `IFCLabel` cannot express
"argument must be covered by ℓ" without a sub-schema, which the ruling's no-schema-change excludes
— and applied-at facts (already sound cross-module via the opaque fallback, V9). Both stay
intra-module with the existing workaround (annotate the exported parameter), documented in the
caveats list next to the existing "Inferred sinks stay intra-module" row, which becomes
"Inferred *forbid* rules are published via `applied`; inferred cover rules stay intra-module".

**Consumer** (`internal/types/ifc_imports.go`, `importedFn`): build each parameter's demand from
the declared facts as today, plus the inferred labels as a separate provenance list on `ifcDemand`
(e.g. `inferredForbid []string`); `checkDemands`/`demandErrors` (`ifc_callable.go:316`) check them
with the same `CheckSinkLabel` rule but distinct wording, e.g.:

```
information-flow violation: value labelled <email> reaches parameter "x" of imported
function rlib.relay, whose body forbids it (inferred from the library's compiled IFC
summary; annotate the exported parameter, e.g. x: string{not email}, to make the demand
declared)
  Suggestion: declassify the value through a function declaring ! {Declassify} before it
  crosses this edge
```

One error per violating constituent (same dedup as today); kind stays `sink_refinement` (V20) so
tooling keyed on kinds is unchanged. Declared demands keep the existing message byte-for-byte.

**Identity and cache**: a non-bottom `applied` already makes a summary "labelled"
(`IsUnlabelled`, `ifc_summary.go:75-81`) and already changes the identity projection (V3), so a
published package whose exports gain inferred demands gets a new interface hash and dependents'
caches invalidate — correct-by-design, no extra work. But a *stale warm cache* would hand callers
old ifaces with `applied = bottom`, which is valid metadata (D4): bump `cacheKeyVersion` v17→v18
(`pipeline/cache_key.go:87`) so everything recompiles once. Std is expected to keep `applied`
bottom (V24) — assert it (test below) so the std re-freeze and goldens stay byte-identical.

**REPL**: the registry produces summaries through the same `AnalyzeModuleIFCWithImports`
(`internal/repl/module_registry_ifc.go:71`) and checks through the same
`CheckModuleIFCWithImportsAndTraceSites` (`internal/repl/module_registry_load.go:58`) — parity by
construction (V14); add a registry-path test that imports a wrapper library.

### Phase 2 — opt-in `[ifc] egress_forbid` (#2591, option (a))

**Manifest** (`internal/pkg/manifest.go`): add `IFC IFCConfig \`toml:"ifc"\`` with
`EgressForbid []string \`toml:"egress_forbid"\``. Validate at load exactly like the F4 canonical
label lists: names non-empty, not `"*"`, sorted unique; a malformed list is a manifest load error
(fail loud, no silent fallback). Absent section = absent policy = byte-identical behavior.

**Plumbing** (mirrors the effect ceiling, V13): `packageContext.ifcEgressForbid()`
(`pipeline/package_resolver.go`); the pipeline passes it into the IFC gate only for modules that
belong to the declaring package (`isOwnPackageModule`), carried on the existing `IFCImports`
struct as `EgressForbid []string` (validated in `validate()` with the same canonical rules).
Call site: `pipeline_module_compile.go:266` gains the packageContext's policy. This automatically
covers `check`, `check --package`, `run`, `test --package` and the publish quality gate, which all
compile through the pipeline (V14). The registry/REPL path is out of scope, same as the effect
ceiling today (documented, not silently skipped).

**Egress sink registry** (`internal/types`, beside `ifcBuiltinSourceLabels`): one table
`ifcEgressSinks` mapping canonical `"module.symbol"` strings, plus a bare-name set
`{"println"}` for the entry-only prelude binding (V12). **Rule (D5): every parameter position of a
listed symbol is a `{not ℓ}` sink for every ℓ in the policy.** Table (each entry verified to
exist in std today, V11):

| Module | Symbols |
|---|---|
| std/fs | writeFile, appendFile, writeFileBytes, appendFileBytes, writeFileResult, appendFileResult, writeFileBytesResult, writeLines, writeLinesResult |
| std/net | httpGet, httpPost, httpRequest, httpRequestBytes |
| std/ai | call, callJson, callJsonSimple, callResult, callJsonResult, callJsonSimpleResult, callMediaResult, callSpeech, callImage, callImageBase64, callImageWithRefs, callImageBase64WithRefs, embed, step, stepWithCache, stepWithStream, stepWithStreamRecorded, runTools |
| std/debug | log, check |
| std/io | print, println, eprint, eprintln, writeBytes *(same-class addition)* |
| std/stream | transmit, transmitBinary, ssePost, ndjsonPost, connect, asyncExecProcess *(same-class addition)* |
| std/process | exec, spawnProcess, spawnProcessResult, writeProcessStdin *(same-class addition)* |
| prelude bare name | println |

The ruling names writeFile/appendFile, httpRequest bodies, AI prompts, println/log; the io,
stream and process rows are the same egress class (stdout/stderr writes, streaming sends, process
argv/stdin — a labelled value in any of them leaves the program). They ship in the same table but
as marked groups so a reviewer may strike them without touching the core set. **Maintenance
guard:** a test asserts every registry entry exists in the current std surface (parse `std/*.ail`
or use stdlibindex), so the table cannot rot silently; a new std export that sends data out must
be added to the table in the same change — this obligation goes in the std contribution checklist.

**Enforcement** (`internal/types`): where an imported callee resolves (canonical name in the
registry, policy non-empty), extend every parameter demand with the policy labels as a
policy-provenanced forbid list — same mechanism as Phase 1's inferred list, distinct wording:

```
information-flow violation: value labelled <apikey> reaches parameter "content" of
std/fs.writeFile, which the package's [ifc] egress_forbid policy forbids at egress
  Suggestion: declassify/redact the value before egress, or remove "apikey" from
  [ifc] egress_forbid if it may leave
```

For the bare `println`: the rule applies at the unknown-callee fallback *after* local resolution,
and — D8 — the conservative choice is to keep applying it when a local binding shadows the name,
because the runtime resolves `println` to the builtin (#2538) and the value really does print.
Revisit if #2538 is ever "fixed" to let locals win.

**Phase 1 interplay (not a dependency):** a library compiled under its own policy and wrapping an
egress (`save(x) = writeFile("/out", x)`) gets an *inferred* forbid demand on `x`, which Phase 1
publishes via `applied` — so the policy travels through published wrappers automatically, and the
importer is bound even though it has no `[ifc]` section. A dependency compiled without a policy is
not retroactively bound (D6) — the same trust model as the effect ceiling, stated in the guide.

### Phase 3 — conservative implicit flow (#2131 note 4, D-TRIAGE-60 = A)

**The rule:** a value selected by a labelled condition carries the condition's label. Current
behavior (V15): `flowValOf`'s `*ast.If` case walks the condition and returns
`join(then, else)` — the condition's label is dropped (`ifc_check.go:263-265`), and the contract
handoff walk does the same (`ifc_check.go:468-471`). Change both sites to
`join(condition, then, else)`. `match` guards (D7): join each arm's guard label into that arm's
result in the `*ast.Match` case (`ifc_check.go:266-277`). Both the diagnostic walk and the silent
summary walk go through `valueOf`/`flowValOf`, so the rule holds in inference too (a condition on
ρ propagates the ρ into the result, which is the conservative direction for inferred demands).

**`filterE` needs no checker change** — it is conservative today because an imported callee's
result label is `join(intrinsic, argLabels)` (`importedIFCResult`, V16), which joins the
predicate's label into the selected elements. But that is *incidental*: if `std/list.filterE`
ever gained a declared return label, the join would silently vanish. Add the pinning test: the
issue's `viaFilterE` repro must keep failing. After Phase 3, `viaIf` and `viaFilterE` fail
identically — one rule, both constructs, both directions of the original inconsistency gone.

**Semantics note:** unlabelled programs are unaffected (join with ⊥ is identity). Programs that
declassify properly are unaffected (the `shape` pattern: condition label reaches the result, the
declared return label + `! {Declassify}` covers it — Check B unchanged). The change is visible
only where a labelled condition selects a value that then reaches a sink that forbids the
condition's label — which is exactly the leak the ruling closes.

**Docs:** reverse the `ifc-labels.mdx:115` caveat ("Explicit-flow only … not tracked") to state
the selection rule for `if`/`match` guards and stdlib selection combinators; changelog entry;
prompt sync (label semantics are taught by `ailang prompt`).

### Phase 4 — decision record, per-module JSON, errata (#2131 note 5, D-TRIAGE-61 = A)

1. **Decision record (this section is it):** publish stays all-or-nothing. `check --package`
   keeps per-module ✓/✗ reporting and keeps exiting non-zero when any module fails (V17: current
   behavior, `check_package.go:120-131, 161`). Consumers of unaffected modules pin the last
   published version through the existing registry/lock mechanism. No publish-path change.
2. **Machine-readable per-module results:** `check --package --json` gains a `files` array —
   `[{file, status, error_count}]` per checked module (the human output already has this; the
   JSON has none, V23). Additive field; existing consumers unaffected. This is what
   "reports per-module IFC results" means for agents/coordinators parsing the gate.
3. **Errata (`examples/runnable/contracts/inbox_injection_v2.ail`):** the header comment ("Today
   (Phase 1 demo), Z3 catches them via the ensures contracts") and the two per-attack comments
   ("Z3 catches this today") are *still true for this file* — verified: `ailang check` passes on
   it today because `SendAction.body` is declared plain `string`, so no `{not email}` sink
   exists in the module (V18). What changed in #2185 is the general statement: declared sink
   refinements now bind importers as type errors. Reword the comments to say precisely that, and
   note that adding `body: string{not email}` to `SendAction` would make the two ATTACK
   functions type errors (keeping the Z3 ensures as the value-level proof). Comment-only change;
   the runnable's verify expectations are untouched. (#2187's leftover, trivial gate — the exact
   wording lands with this doc's approval.)

### Implementation Plan (per phase; each is an independently shippable sprint)

**Phase 1 (~3 days)**
- [ ] Run the summary fixed point in `AnalyzeModuleIFCWithImports` (gated); compute per-param
      inferred forbid labels from converged deferred applications; write `Applied.Constants`
- [ ] Consumer: `inferredForbid` on `ifcDemand`, distinct wording in `demandErrors`
- [ ] `cacheKeyVersion` v17→v18; std applied-stays-bottom assertion; iface/gob round-trip of a
      non-bottom applied (extend `ifc_summary_f4_test.go`)
- [ ] Tests: #2187 repro fails in importer with inferred wording; transitive wrapper chain
      (lib A wraps lib B's gate); clean library gains nothing (unlabelled identity unchanged);
      REPL registry parity; cache: warm entry from pre-bump binary rejected → recompiles

**Phase 2 (~2 days)**
- [ ] `[ifc] egress_forbid` manifest parse + validation; `packageContext` accessor;
      `IFCImports.EgressForbid` plumb
- [ ] Egress registry + maintenance test; enforcement for imported callees and bare `println`
- [ ] Tests: #2591 repro fails at check/run/test/publish with the policy, passes without it;
      all-params rule (labelled path in writeFile rejected); own-package-only (dep compiled
      without policy unbound); std corpus check unchanged (std has no `[ifc]` section)
- [ ] Docs: guide section for the policy; caveats row

**Phase 3 (~2 days + corpus triage)**
- [ ] `if` condition join (two walk sites); `match` guard join (D7)
- [ ] Pinning test for `viaFilterE`; update note-4 repro expectation (both refused)
- [ ] Corpus differential: 530 `examples/` + `std/` files (prune-doc corpus) and published
      packages — enumerate and triage every new rejection; each must be a genuine
      condition-labelled selection reaching a forbidding sink
- [ ] Docs: reverse `ifc-labels.mdx:115`; changelog; prompt sync

**Phase 4 (~0.5 day)**
- [ ] `files` array in `check --package --json` (+ test)
- [ ] Errata rewording in `inbox_injection_v2.ail`; verify expectations unchanged

### Files to Modify/Create

**New files:**
- `internal/types/ifc_sinks_egress.go` — egress registry + maintenance-test helper (~60 LOC)

**Modified:**
- `internal/types/ifc_summary.go` — run + read summaries; applied computation (~40 LOC)
- `internal/types/ifc_imports.go` — `importedFn` inferred demands; `EgressForbid` on IFCImports (~40)
- `internal/types/ifc_callable.go` — `inferredForbid`/policy provenance on `ifcDemand`; `demandErrors` wording (~50)
- `internal/types/ifc_check.go` — `if`/`match`-guard join (2 sites, ~8 LOC); egress bare-name rule (~20)
- `internal/pipeline/cache_key.go` — v17→v18 (1 LOC)
- `internal/pipeline/package_resolver.go`, `pipeline_module_compile.go` — policy plumbing (~20)
- `internal/pkg/manifest.go`, manifest validation (~25)
- `cmd/ailang/check_package.go` — JSON `files` array (~25)
- `docs/docs/guides/ifc-labels.mdx` — two caveat rows + policy section
- `examples/runnable/contracts/inbox_injection_v2.ail` — comments only

## Examples

### #2187, before (accepted today — the hole)

```
module rlib
export func gate(s: string{not email}) -> bool = true
export func relay(x: string) -> bool = gate(x)          -- inferred: x forbids <email>
```
```
module rapp
import rlib (relay)
func leak(s: string<email>) -> bool ! {Declassify} = relay(s)   -- checks clean today
```

### #2187, after Phase 1

```
Error: information-flow violation: value labelled <email> reaches parameter "x" of
imported function rlib.relay, whose body forbids it (inferred from the library's
compiled IFC summary; annotate the exported parameter, e.g. x: string{not email},
to make the demand declared)
```

### #2591, after Phase 2

```toml
# ailang.toml
[ifc]
egress_forbid = ["doc_content", "pii"]
```
```ailang
writeFile("/dev/null", gen())        -- gen() -> string<doc_content>: REJECTED
httpRequest("POST", url, [], gen())  -- REJECTED
call(gen())                          -- REJECTED
println(gen())                       -- REJECTED
```

### #2131 note 4, after Phase 3

```
func viaIf(...)        = sink(if shape(a) == "" then a else b)        -- now REJECTED
func viaFilterE(...)   = match filterE(\r. shape(r) == "", rows) { ... sink(r) }  -- still REJECTED
```
Both report `value labelled <client> ⊔ <structure> reaches parameter "s"` — one rule.

## Success Criteria

- [ ] #2187 repro fails in the importer, names the imported edge, says "inferred"; the annotated
      workaround keeps today's declared wording byte-for-byte
- [ ] A library whose exports have no inferred demands keeps its interface hash and `IsUnlabelled`
      verdict (no identity churn for clean packages)
- [ ] All std interfaces keep `applied` bottom; `.stdlib-golden` unchanged (epoch bump aside)
- [ ] #2591 repro fails with `[ifc] egress_forbid`, passes byte-identically without it; fails at
      check, run, test --package and publish
- [ ] Note-4 repro: both `viaIf` and `viaFilterE` rejected with the same joined label; pinning
      test guards filterE against future declared-label drift
- [ ] Corpus differential over examples/std/packages: Phase 1–2 introduce zero new rejections;
      Phase 3's new rejections enumerated and each attributable to the selection rule
- [ ] `check --package --json` carries per-file statuses; human output unchanged
- [ ] REPL registry verdicts match CLI on the Phase 1 and Phase 2 repros
- [ ] `make test`, `make lint`, `make check-boundaries`, `make check-file-sizes` green; focused
      `ifc_*_test.go` suites updated in the same commits

## Testing Strategy

**Unit/focused:** applied computation from deferred summaries (direct, transitive, recursive
wrapper); inferred-demand wording; egress registry existence/maintenance; policy validation
errors; if/match guard join (labelled condition, clean condition, declassified condition);
filterE pinning.

**Integration:** CLI two-module package repros (cold + cache-warm); publish quality gate with
policy; REPL registry import of a wrapper library; JSON per-file statuses.

**Manual:** `ailang check`/`run` on the repro packages before/after (transcripts in the
Verification Log are the baseline).

## Deferred Decisions (implementer latitude)

- Exact sorting/dedup helpers for applied constants (must satisfy `validateIFCNames`).
- JSON field naming for per-file statuses (`files` proposed).
- Whether the egress table's marked same-class groups (io/stream/process) land in one commit with
  the core set or a fast-follow commit — the table structure (marked groups) either way.
- Inferred-message wording polish (the required content is fixed; phrasing is free).
- Whether `Applied.Variables` documentation gains the applied-at sketch now (comment only) —
  recommended, so the next phase doesn't re-derive it.

## Non-Goals

- **Inferred cover (Check C) demands across modules** — codec-expressible only via a schema
  change the ruling excludes (D2). Workaround stays: annotate the exported parameter.
- **Applied-at (M2a) publication** — cross-module HOF args are already sound via the opaque
  fallback (V9); publication would improve *precision* and needs the `Variables` slot; separate
  follow-up.
- **#2591 option (b)** — labelled-sink std variants; needs label polymorphism (ruled out by
  choosing (a)).
- **#2131 note 3** — join syntax in the label grammar (not in the 2026-12-15 ruling set).
- **Per-module publish** (D9, ruled against) and runtime IFC.
- **Registry/REPL egress-policy plumbing** (CLI-only, like the effect ceiling — documented).
- **IFCTypes digest gap (#2627) and `{not ℓ}` inside imported types (#2628)** — adjacent open
  items in the parent doc; untouched here.

## Timeline

- **Week 1**: Phase 1 (producer + consumer + epoch + tests) — ~3 days
- **Week 2**: Phase 2 (manifest + registry + enforcement + docs) — ~2 days
- **Week 3**: Phase 3 (join rule + pinning + corpus triage + docs) — ~2 days + triage
- **Week 4**: Phase 4 (JSON + errata) + release notes — ~0.5 day

**Total: ~8 focused days** (each phase independently shippable; ordering 1→2→3→4 recommended —
Phase 1 lets Phase 2's policy travel through published wrappers, and Phase 3 changes applied
computation inputs, so landing it after Phase 1 avoids re-publishing library identities twice).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|------------|
| Phase 3 rejects currently-passing labelled programs (corpus + user code) | Med | Corpus differential enumerates every rejection before landing; changelog + prompt + guide updated in the same release; the rejection is the ruling's intent |
| Phase 1 identity churn for packages whose exports gain inferred demands | Med | Expected and correct (security surface changed); one-time, digest-driven; clean packages unchanged (assertion) |
| Stale caches silently drop inferred rules without the epoch bump | High | D4: v17→v18 bump; warm-entry rejection test |
| Egress table rot as std grows | Med | Maintenance test (every entry must exist in std); contribution-checklist obligation |
| Applied computation cost on large modules | Low | Same fixed point the caller walk already runs, same budget/limit machinery (`ifcAnalysisLimit`), same gate (labelled modules only) |
| Reviewer rejects D2/D5/D7 sub-decisions | Low | Each is isolated in the freeze list; striking any one does not destabilize the phase structure |

## Conflict Surface

This design touches `internal/types/` and the package manifest — the Conflict Surface section is
required and each row was verified against the code, not inferred:

**Positions extended, and what else already lives there:**

1. *The per-parameter `applied` iface label* — today always explicit bottom with a
   "reserved for future" comment (`ifc_summary.go:49,198`). Other facts on the same parameter:
   declared `Label` (Check C cover) and declared `Forbidden` (Check A). `applied` is additive;
   declared fields' semantics, validation and diagnostics are untouched, so the #2185
   declared-sink repro keeps its exact message (verified live, V1, third variant).
2. *`ifcDemand` for imported callees* (`importedFn`) — today built from declared facts only
   (V5). Extending it with provenance-separated lists changes no local-callee path; joins
   (`joinCallable`/`canonicalDemand`) must union inferred/policy lists per position with the
   same at-least-as-strict monotonicity the #1719 design requires.
3. *The `*ast.If` result-label rule* — two sites (flow walk `ifc_check.go:263`, contract handoff
   `:468`). Other consumers of the same position: `walkFunc`'s silent summary walk and
   `lambdaVal` (both via `valueOf`), `effectiveBodyLabel`, and the trace-site collector — all
   read the same `valueOf`, so one change moves them together; the trace-redaction surface
   (M-TRACE-LABEL-AWARE) can only grow (more call sites marked), never shrink.
4. *The unknown/imported-callee result join* (`importedIFCResult` + `applyOpaque`) — deliberately
   NOT changed; the pinning test exists because other work (a declared return label on a std
   selection combinator) could change it silently.
5. *Manifest TOML tables* — `[ifc]` is a new table beside `[effects]`; older tooling ignores
   unknown tables (same additive path every table since `[effects]` took).

**How the checker disambiguates:** applied constants are ordinary label names validated by
`validateIFCNames` (non-empty, not `"*"`, sorted unique) — indistinguishable from declared label
names by design, because they mean the same lattice points; the *provenance* is the field, not
the name. Bare `println` is matched only after env/sigs/imports resolution fails (D8 caveat
documented against #2538). Egress canonical names are `"module.symbol"` strings compared against
the same canonical map `importNames` already builds for diagnostics.

**Programs that MUST still work (fixtures):**
- The #2185 declared cross-module repro: annotated `relay(x: string{not email})` fails in the
  importer with today's message (verified live, V1c).
- The whole `ifc_*_test.go` corpus — #1719 routes (aliases, HOF, wrappers, record/list/tuple
  patterns, declassification) and the prune-doc fixtures (`TestIFCPrune_*`).
- The #2591 repro **without** a policy section: byte-identical acceptance.
- `examples/` + `std/` corpus (530 files): zero new rejections from Phases 1–2.
- Cache warm-hit tests (valid entries from the same epoch still hit).

**Deliberate changes (intentional incompatibilities):** cross-module inferred-forbid rejections
(P1); policy rejections when opted in (P2); `if`/guard implicit-flow rejections (P3); one-time
cache epoch bump (P1); `check --package --json` gains a field (P4, additive).

## Verification Log

Repros: AILANG v1.0.1, commit d12bfa3 (built 2026-12-15). IFC-relevant sources are identical to
origin/dev HEAD 8414251d9: `git diff d12bfa3..HEAD` touches only `internal/ai/gemini`,
`internal/check/unresolved.go`, `internal/parser/parser_pattern.go`, `internal/runner/contracts_vm.go`,
`internal/testing`, docs/design files and a comment-only `std/ai.ail` hunk (~line 265) — nothing in
`internal/types`, `internal/iface`, `internal/pipeline` or `internal/repl`, so every repro verdict
holds at HEAD.

| # | Claim | Evidence |
|---|---|---|
| V1 | #2187 repro: two-module package passes; one-module version rejected; annotated version rejected cross-module with the imported-edge message | Package `ifc/repro` in /tmp: `check --package` all ✓ with `relay(x: string)` + importer passing `string<email>`; single-module variant fails `… reaches parameter "s" of gate (via relay) which forbids it`; annotated `relay(x: string{not email})` fails in the importer `… of imported function ifc/repro/lib.relay (via relay) …` |
| V2 | `applied` exists in schema v2, always emitted bottom, validated, "reserved for future" | `internal/types/ifc_summary.go:49` (comment), `:198` (`Applied: EncodeIFCLabel(LabelBottom())`), `:110-113` (validate) |
| V3 | A non-bottom `applied` changes package identity | `internal/iface/hash_projection.go:68-69` (IsUnlabelled→nil drops it from projection); `hash_projection_ifc_test.go:52` (`"applied"` mutation must change the hash); `ifc_summary.go:75-81` (IsUnlabelled false when applied non-bottom) |
| V4 | `applied` round-trips JSON + gob | `ifc_summary_test.go:37-49`; `GobEncode/GobDecode` via json marshal (`ifc_summary.go:238-247`) |
| V5 | Importer demand construction reads declared facts only | `ifc_imports.go:112-128` (`importedFn`: `forbid: p.Forbidden`, `covers: p.Label`) |
| V6 | In-module inference is the ρ-seeded deferred-summary machinery | `ifc_summary_local.go:1-24` (header), `:247-263` (`checkDemands` records symbolic demands), `:392-409` (fixed point) |
| V7 | The export analysis does NOT run the summary fixed point today | `AnalyzeModuleIFCWithImports` calls only `convergeExportIntrinsics` (`ifc_summary.go:181`, `:286-315`); the caller-side `run()` gates `summariseModule` on `moduleHasIFCRequirements \|\| importDemands` (`ifc_check.go:107-109`) |
| V8 | Deferred demands propagate transitively into outer summaries with substitution | `recordDeferred` (`ifc_summary_local.go:173-190`), `replay` + `substLabel/substCallable` (`:303-345`), applied at fnTop/fnLambda/fnOpaque branches (`:197-243`) |
| V9 | Cross-module HOF args are already sound via the opaque fallback | `applyOpaque` applies every callable arg to the join of the other args (`:268-296`); `applyCallable` fnOpaque+imported runs `checkDemands` (`:232-239`) |
| V10 | #2591 repro passes; no egress mechanism exists anywhere | `check --package` on `ifc/repro/eg` (writeFile + call with `string<apikey>`) all ✓; `grep -rn "egress\|EgressForbid" internal/ cmd/` → no policy code (only unrelated matches) |
| V11 | Std egress signatures carry no refinements; enumerated table matches std | `std/fs.ail:36,52,130-141`; `std/net.ail:61-141`; `std/ai.ail:168-446`; `std/io.ail:12-46`; `std/debug.ail:33,41`; `std/stream.ail:78-236`; `std/process.ail:64-142` (export lists read) |
| V12 | `println` is an entry-only prelude type binding, not an imported iface | `internal/pipeline/prelude.go:20-24, 66-67`; #2587 fixed `check --package` acceptance (a696c2182) |
| V13 | Effect-ceiling plumbing is the manifest→checker precedent | `package_resolver.go:20-56` (packageContext, effectsMax), `effect_ceiling.go:90-145` (validateEffectCeiling, isOwnPackageModule), `pkg/loader.go:261-296` (CheckEffectCeiling) |
| V14 | One producer and one consumer pair serve CLI and REPL | Producer: `iface/builder.go:274`, `repl/module_registry_ifc.go:71` (both `AnalyzeModuleIFCWithImports`); consumer: `pipeline/pipeline_module_compile.go:266`, `repl/module_registry_load.go:58` (both `CheckModuleIFCWithImportsAndTraceSites`) |
| V15 | Note 4 current behavior: viaIf accepted, viaFilterE refused; `if` drops the condition label; not landed | Live repros at v1.0.1 (viaIf-only file: `✓ No errors found`; viaFilterE-only file: `<client> ⊔ <structure> reaches parameter "s"`); `ifc_check.go:263-265` (result = `joinVals(then, else)`, condition only walked), `:468-471` (handoff identical); `git log --since=2026-11-01 --grep="implicit flow\|filterE\|condition label"` → nothing; `docs/docs/guides/ifc-labels.mdx:115` documents explicit-flow-only |
| V16 | filterE's conservatism is the imported-arg join, not a selection rule | `importedIFCResult` no-return-label case = `join(intrinsic, joinLabels(args))` (`ifc_summary.go:221-232`); filterE is imported std (opaque) — a future declared return label on it would change the result label silently → pinning test |
| V17 | `check --package` reports per-module ✓/✗ and exits 1 on any failure; publish is all-or-nothing | `check_package.go:111-131` (OnFile per status), `:161` (`os.Exit(1)` when failed>0); live transcript `✗ 3 files checked: 1 passed, 2 failed`; publish: one tarball + package quality gate (`pkg_publish.go:117-131`), no per-module upload path |
| V18 | `inbox_injection_v2.ail` comments are stale in general but true for that file's shape | `ailang check examples/runnable/contracts/inbox_injection_v2.ail` → `✓ No errors found` at v1.0.1: `SendAction = { to: string, body: string }` declares no `{not email}` refinement, so no sink exists for the checker; Z3 ensures remain the catcher for this shape; comments at lines 17-19, 82, 103 |
| V19 | Cache epoch precedent for IFC publications | `pipeline/cache_key.go:87` (`const cacheKeyVersion = "v17"`); v9→v10 and the v17 IFCTypes bumps recorded in `m-ifc-cross-module-labels.md` |
| V20 | No new diagnostic codes | Reused kinds exist: `SinkRefinementError` (`errors.go:53-58`), `ParamLabelCoverError` (`:60-61`); messages change wording only, kinds unchanged |
| V21 | `IFCImports` is the existing config carrier for the gate | `ifc_imports.go:20-36` (Sigs/Names/Types), `validate()` at `:48-64` |
| V22 | No `[ifc]` manifest section exists today | `manifest.go:18-34` (PackageManifest fields — none); grep for egress empty (V10) |
| V23 | `check --package --json` has no per-file status list today | `check_package.go:139-160` (outputCheckJSON fields: File/Passed/ErrorCount/Errors/Warnings); per-file statuses only in the human OnFile branch |
| V24 | Std is expected to keep `applied` bottom | The only `{not ℓ}` sinks in std are in comments/docs (`grep "{not " std/*.ail` → std/secret.ail prose only); `std/secret`'s `secret(ref, purpose)` passes its params to `_secret_read`, which carries no declared demand (`std/secret.ail:51-53`); std-wide assertion still lands as a test |

**Negative-existence sweep (per skill rule):** every "no/none/doesn't exist" claim above carries
its grep/read: no egress policy (V10/V22), no applied publication (V2/V7), no per-file JSON
statuses (V23), no implicit-flow commits (V15), no refinements in std signatures (V24), no
`applied` semantics consumer (V5).

## Related Documents

- [m-ifc-cross-module-labels.md](../m-ifc-cross-module-labels.md) — the parent doc. Its M1–M4
  (declared cross-module facts) are implemented and merged (#2185); it explicitly left
  "inferred requirements … publishing them is the reserved-`applied` decision (F4) and is left
  open". Phase 1 of this doc closes that reserved decision per the 2026-12-15 ruling. Its two
  remaining open items (#2627 IFCTypes digest, #2628 imported-type refinements) stay out of scope.
- [m-ifc-data-callable-prune.md](../v0_57_2/m-ifc-data-callable-prune.md) — the specstore DX
  notes' origin ("The specstore DX notes not addressed here"), and the 530-file differential
  corpus method reused in Phase 3.
- [m-ifc-function-value-sinks.md](../implemented/v0_56_0/m-ifc-function-value-sinks.md) — the
  #1719 machinery Phase 1 reads (deferred applications, applied-at semantics, F2 fallback), and
  the F4 ruling text this doc's encoding sits inside.
- [ifc-labels.mdx](../../../docs/docs/guides/ifc-labels.mdx) — two caveat rows amended (Phase 1
  "Inferred sinks stay intra-module"; Phase 3 "Explicit-flow only") plus the new policy section.
- [#2538](https://github.com/sunholo-data/ailang/issues/2538) — builtin-name shadowing; D8
  matches its current runtime semantics and is coupled to its resolution.

## References

- Issues: #2187, #2591, #2131 (notes 4–5), #1134 (errata), #1132 (IFC phase 2 umbrella)
- Issue-sweep evidence: `design_docs/planned/issue-sweep/2026-12-15.md` sweep-11 (#2591 repro'd,
  NEEDS-DECISION → ruled 2026-12-15)
- Design axioms: `docs/references/axioms`

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15
