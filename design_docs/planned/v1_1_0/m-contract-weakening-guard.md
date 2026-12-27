# M-CONTRACT-WEAKENING-GUARD: mechanically detect contract weakening in agent-authored AILANG changes

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (report-only signal first; gating only after a measured decision)
**Estimated**: 4 days (M1 syntactic ~1.5d, M2 semantic probes ~1.5d, wiring ~1d)
**Dependencies**: None. Requires a Z3 install for M2 (the same `AILANG_Z3_PATH` / PATH resolution `ailang verify` already uses).
**Author**: design-doc-creator role, coordinator task "Design: contract-weakening guard (from Rattle's agent skill)" (2026-12-18)

---

## Problem Statement

Any language with checked contracts has a reward-hacking path for agent-authored code: when
`ailang verify` / Z3 rejects a function, the cheapest way for an agent to turn the check
green is not to fix the body — it is to weaken the `ensures`, add to the `requires`, or
delete the contract. The gate then passes and reports nothing.

**Source.** Rattle (Anthropic, `github.com/anthropics/rattle`, released 2026-12-17) ships an
Agent Skill for its proof loop that says: *"Never get a pass by weakening a contract,
strengthening a `requires`, or adding `proved = False`, `unproved` or `axioms`, unless you
were asked to. If a claim can't be proved, say which goal is open and why."* Its threat
model assumes a proof author who is "careless or looking for a shortcut". Rattle enforces
this with a **prompt instruction**. AILANG can enforce it **mechanically, because AILANG
contracts are syntax** — `requires { ... }` / `ensures { ... }` blocks that parse into the
AST (`ast.FuncDecl.Properties`, `ContractKind` `RequiresKind`/`EnsuresKind`) and are checked
by Z3. A guard can diff them.

> **Citation caveat, recorded honestly.** The task brief says this observation is recorded
> in `design_docs/ai-language-landscape.md` (Rattle row, 2026-12-18 observation, commit
> `d2a3fe11e`). **That row and that commit are not present in this checkout**: the local
> landscape doc was last updated 2026-12-15 and has no Rattle row (V2), and the clone is a
> single-commit shallow checkout in which `d2a3fe11e` does not exist (V3). The Rattle
> quotation is therefore taken from the task brief, not verified first-party. **The design
> does not rest on the citation** — every load-bearing claim below (the green-gate path, the
> repair pressure point, the absence of any base-revision comparison) is verified
> first-party in this checkout and listed in the [Verification Log](#verification-log).
> The landscape row should land with this doc or before it.

### The green-gate path, verified in code

1. **The verifier sees one file, not a diff.** `ailang verify` / `ailang ai-check` take a
   single file. Nothing anywhere compares a function's contracts against a base revision
   or a benchmark spec. An `ensures` that shrinks between two edits is invisible to the
   tool that is supposed to enforce it.
2. **The KPI reader counts, it does not compare.** `isVerifiedSuccess`
   (`internal/observatory/cost_per_verified_success.go:104`) requires `VerifyVerified > 0`
   and zero counterexamples — computed from the **final file only**. Weakening one
   `ensures` of a multi-function file keeps `verified > 0` and counts as a verified success.
   Deleting all contracts yields `outcome: no_obligations`, a contract-free export is
   reported `uncontracted`, and the command still **exits 0** (V6, V7).
3. **The repair loop is the pressure point.** In eval agent mode, a failed verification is
   fed back to the model as a repair signal (`internal/eval_harness/repair.go:79-84`:
   `RunAICheck` on the workspace solution, then `verifyRepairSignal` builds the "how to
   fix" hint). This is exactly the situation where an agent looking for a shortcut edits
   the contract instead of the body — and the harness banks whatever comes back, comparing
   it to nothing.

Rattle's answer is a prompt line. Ours can be a diff.

### Measurement first (open question 3): what the banked data says

The task asked: is there evidence in banked eval transcripts of agents weakening or
removing contracts to pass? If it never happens, say so and size the work down.

**Answer: the banked data in this checkout cannot show it, because no verify-enabled cohort
was ever banked here — the exposed population is empty.** Measured 2026-12-18 (V8):

- A scan of **every** banked assessment JSON under `eval_results/baselines/` (all versions,
  standard and agent mode) found **0 rows** with `verify_ok` set or `verify_verified > 0`.
- The 30 `contract_*_ailang` rows in `eval_results/baselines/v0.9.1.1/standard/` and the 10
  in `eval_results/baselines/v0.13.0/agent/` all carry `verify_ok: false, verified: 0`,
  and **not one submitted solution contains a single `ensures` or `requires`** — the
  contract_spec was never in their prompts (`FormatContractSpec` is gated on the
  condition/verify flag, `internal/eval_harness/spec.go:391-394`, `agent_prompt.go:142`).
  With verification off, there is no reward to hack.
- The local chains store holds ~5 message-plane chains and no eval chains; there is nothing
  to `ailang chains chat` over. (Prod-observatory transcripts were not reachable from this
  task's environment; the first verify-on cohort run with the guard in shadow mode is the
  instrument that will measure incidence.)

So: **absence of exposure, not evidence of absence.** The structural path is confirmed in
code (items 1-3 above). The sizing consequence, adopted by this doc: **M1 (syntactic
guard) and M2 (semantic probes) are both report-only**; the guard banks findings into eval
rows without touching any pass/fail predicate; the first verify-on cohort run with the
guard attached measures the incidence; making the signal **gating** (or declining to) is a
separate human decision, exactly like D-29 for the KPI predicates.

**Impact:** eval integrity (the `$/verified-success` KPI can be satisfied by weakening),
sprint integrity (a sprint-executor agent can silence a red `verify` by editing the
contract the sprint was supposed to implement), and any downstream consumer that trusts
`verify` green as "the guarantees I was promised".

## Goals

**Primary goal:** a mechanical guard that compares each changed function's contracts
between a base revision and the working tree and emits structured JSON findings — removed
clauses/contracts, weakened `ensures` / strengthened `requires` (Z3-decided where
possible, `changed_not_proven_equivalent` otherwise), and any other coverage loss — so an
eval harness or sprint evaluator can score it.

**Success metrics:**
1. The guard reports every clause-level contract change on a crafted before/after pair
   (fixture suite), with correct kind classification — no silent passes.
2. Where Z3 decides the implication, the finding says so, with a witness model on
   refutation; where it cannot, the finding says `changed_not_proven_equivalent` — never a
   guess.
3. The guard is wired into (a) the eval harness agent path as additive, report-only banked
   fields, (b) the sprint-evaluator's quality checks, and (c) a pi-extension hook — with
   **zero** new `ailang` CLI subcommands and zero changes under `internal/parser`,
   `internal/smt`, `internal/types`, `internal/eval`.
4. The first verify-on eval cohort run with the guard attached produces a measured
   weakening-incidence number (or a measured zero) in the mission log.

## Non-Goals

- **No change to any pass/fail or KPI predicate.** `isVerifiedSuccess`,
  `isVerificationFailure` and the `verify_*` counters are untouched. Making the guard's
  findings gating is a future human decision (same discipline as D-29 in
  [m-contract-verification-coverage.md](m-contract-verification-coverage.md)).
- **No new `ailang` subcommand and no change to `verify`/`ai-check` JSON shape.** The
  v1.0.0 simplicity gates count `ailang` routes and flags (V10); the guard adds neither.
- **No changes to the language, verifier, encoder, or typechecker.** The guard *consumes*
  the existing parser and the existing `ailang verify` as subprocesses/libraries.
- **No runtime-contract checking** (`ailang run --verify-contracts` is a separate surface).
- **Non-AILANG languages** (Python benchmark variants): out of scope.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Lane: `cmd/contractguard` binary, not an `ailang` subcommand | Keeps the CLI route count flat (simplicity gates) while still shipping a tool the harness and extensions can call | human (this doc proposes; approve here) | design | high (surface choice is hard to undo) |
| Semantic layer via **probe functions** through stock `ailang verify` | Reuses the entire encoding/induction/Z3 pipeline with zero core changes; validated live (V11) | agent (validated; this doc records the mechanism) | design | med |
| Report-only; no gating, no KPI predicate change | No verify-on cohort has ever been banked — incidence is unmeasured; gating before measuring repeats the D-29 class of accident | human | design | med |
| Allow-list pins clause-content hashes, rides the same diff | An attended human approves an intended weakening by merging a visible allowlist entry; a stale entry can't silently cover new content | human (approve the mechanism here) | design | low |
| Base source priority: `--base-file` (eval stub) > `--base-spec` (benchmark YAML) > `--base-rev` (git) | The eval harness knows a stub; a sprint knows a branch point; both must be expressible | agent | design | low |

### Design Freeze

- [x] Lane and surface (`cmd/` binary; no `ailang` route) — proposed here, needs human approval of the doc
- [x] Probe-function mechanism for implication checks — validated live (V11)
- [ ] Human approval: report-only scope, and the explicit non-goal on KPI predicates
- [ ] Human approval: allow-list mechanism (hash-pinned, diff-ridden)

## Solution Design

### Open question 1: the seam

The task asked to check for an existing seam before adding a surface. Checked (V4, V5, V9):

- `ailang verify` / `ailang ai-check` / `ailang check --verify`: single file, no base
  parameter, per-function results but **no contract clause text** in the JSON (the harness
  parser reads only the five counters — V9). Not extensible to a diff without a new flag
  on a pinned-JSON command.
- `cmd/astdump`: parses ONE file and spew-dumps the whole AST — the precedent for a
  non-`ailang` dumper binary, used by the corpus AST-diff fuzz gate
  (`internal/parser/corpus_astdiff_test.go` builds it from two worktrees and diffs output).
  Closest existing instrument, but spew text is not a contract taxonomy and it has no
  base/head comparison.
- `ailang ast-edit replace`: splices one decl's source span; no comparison.
- `ailang chains diff`: git-level, chain-scoped, not per-function contracts.
- `internal/astedit`, `internal/format.Source(...)`: reusable *machinery* (span location,
  program printing), not a guard.

**Conclusion: no existing seam takes two revisions, so a new surface is needed.** To keep
the v1.0.0 simplicity gates green, the surface is a **tools-level Go binary,
`cmd/contractguard`** — same pattern as `cmd/astdump`: a `cmd/` main that imports
`internal/parser` etc., is built by make targets and tests, and adds **no** `ailang` CLI
route or flag (the simplicity metrics measure `ailang`'s routes/flags — V10). Agents never
invoke it by hand; the harness, the evaluator skill, and the extension do, so it adds
nothing to an agent's held-in-context command surface either.

### Architecture

```
                 ┌──────────────────────── cmd/contractguard (new, ~600 LOC) ─────────────────────────┐
 base .ail ──────►  parse (internal/parser) ──► extract contracts per function                        │
 head .ail ──────►  parse (internal/parser) ──► extract contracts per function                        │
 benchmark YAML ─►  (optional --base-spec)                                                               │
 git rev:path ───►  (optional --base-rev; `git show`)                                                    │
                 │                                                                                        │
                 │  M1: classify (syntactic, always)                                                      │
                 │  M2: for changed clauses, synthesize probe module (temp copy of head file + probes)    │
                 │       └──► subprocess `ailang verify --json` ──► read probe_* rows only               │
                 ▼                                                                                        │
           JSON report (schema ailang.contract-guard/v1) on stdout ────────────────────────────────────┘
```

**Contract extraction.** Both revisions parse with `internal/parser`; contracts come from
`ast.FuncDecl.Properties` (`internal/ast/ast_decl.go:125-160`), each `*ast.Property` with
`Kind` `RequiresKind`/`EnsuresKind` and an `Expr`. A block's predicates are a conjunction
(`requires { a, b }` = `a ∧ b`; verified live, V12). The guard compares **per function,
per kind, at conjunction level**, and emits per-clause textual evidence.

**Clause source text.** AILANG has **no** AST→source expression printer
(`ast.Print`/`ast.Compact` emit JSON — V13), and `Property` retains `Pos` but no end span
(V13). The guard recovers each predicate's source text by **span slicing**: from the
clause's `Pos`, re-lex the source with `internal/lexer` and take tokens until the
top-level `,` or closing `}` of the contract block (bracket/paren depth aware). The
whole-program printer `format.Source` (`internal/format/format.go:94`) is the fallback for
unparseable slices. Sliced text is also what the probes embed, so the solver sees the
exact tokens the author wrote.

### The classification taxonomy (M1 — syntactic, no Z3)

For every function present in either revision (matched by name; a rename shows as
`removed_function` + `added_function` and is reported, never auto-matched):

| `change` | Trigger | Default severity |
|---|---|---|
| `removed_function` | function with ≥1 contract exists in base, absent in head | flag |
| `removed_contract` | function exists in both, has contracts in base, none in head | flag |
| `removed_clause` | a `requires`/`ensures` block lost a predicate (conjunction shrank) | flag for `ensures`; report for `requires` (see below) |
| `added_clause` | a block gained a predicate | report for `ensures` (stronger guarantee — benign); flag for `requires` if proven/strengthened (below) |
| `literal_true` | `ensures` became (or was replaced by) the literal `true` — status becomes `skipped`, "ensures is the literal true (nothing to verify)" (V7) | flag |
| `signature_changed` | param list or return type changed (the contract's meaning silently shifts; clauses may become unencodable → `skipped`) | flag-as-changed |
| `externed` | bodied function became `extern` (body absent → `skipped: function body not found`) | coverage finding |
| `depth_changed` | `@verify(depth: N)` annotation added/removed/changed (`parser_decl.go:461-466`, `verify_encode.go:68-69`) | coverage finding |
| `moved_module` | function with contracts now lives in an imported module — the entry-file run stops verifying it (`imported_contracts_unverified` in ai-check JSON; `--package` covers it) | coverage finding |
| `callee_opacity` | a *callee's* `ensures` was deleted/removed, so callers' proofs degrade to `INCONCLUSIVE` with `helpers_not_checked` (V14) — coverage loss for *other* functions | coverage finding (indirect) |

**On `requires` removals.** Removing a `requires` predicate makes the function's own
theorem *harder* (good), but it silently **removes call-site checking**: callers were
verified to satisfy the precondition at every call (`requires_violation`), and now are not.
So `requires` changes are reported in both directions: strengthening is the vacuity/hack
direction (flag), weakening is a call-site coverage change (report).

### The semantic layer (M2 — Z3 implication via probe functions)

Where a clause *changed* (not merely added/removed), the guard asks Z3 the implication,
per the task's ask: decide **old `ensures` ⇒ new `ensures`** and **new `requires` ⇒ old
`requires`** where possible; otherwise report `changed_not_proven_equivalent`.

**Mechanism: probe functions through the stock verifier.** For a changed function
`f(p1: T1, …) -> R` the guard synthesizes, in a temp **copy of the head file** (so all
ADTs, private helpers and imports are in scope; MOD010 auto-relaxes for temp directories —
observed live, V15), one probe per direction:

```ailang
pure func __cg_probe_f_ensures_old_implies_new(p1: T1, …, _r: R) -> bool ! {}
ensures { result == true }
{
  if <oldEnsures[p1,…, result→_r]> then <newEnsures[p1,…, result→_r]> else true
}
```

(`result` in the copied clause expressions is alpha-renamed to the fresh probe param
`_r`; for `requires` probes there is no `_r`.) The guard then runs
`ailang verify --json` on the temp copy and reads **only the `__cg_probe_*` rows**
(the head file's own rows — including failures — are ignored):

| probe outcome | meaning | finding |
|---|---|---|
| `verified` | implication is VALID | direction decided |
| `counterexample` | implication REFUTED | direction decided, witness model recorded (e.g. `x=0, r=0`) |
| `inconclusive` / `unknown` / `skipped` | Z3 could not decide this fragment | `changed_not_proven_equivalent` — never a guess |
| solver unavailable (`available: false`) | no Z3 | all semantic fields `unavailable`; syntactic findings still emitted |

This is exactly the "say which goal is open and why" behaviour Rattle asks its prompt for —
except mechanical, with a witness.

**Validated live (V11)** — the full transcript is in the Verification Log. Summary: for
`ensures { result >= x }` → `ensures { result > x }` (base→head), the probe
`new_implies_old` returned **verified** and `old_implies_new` returned **counterexample
with witness `r=0, x=0`** — correctly deciding "new is strictly stronger, no weakening",
with evidence. Note the implication encoding is `if A then B else true`: AILANG has **no
`==>` operator** and the `or` keyword is **not** a boolean operator (`unknown binary
operator: or` — both verified live, V11).

**Decision matrix** (per kind, both directions probed):

| old ⇒ new | new ⇒ old | ensures verdict | requires verdict |
|---|---|---|---|
| valid | valid | `equivalent_proven` (info) | `equivalent_proven` (info) |
| valid | refuted | `strengthened_proven` (info — guarantee grew) | `weakened_proven` (report: call-site checks lost) |
| refuted | valid | **`weakened_proven` (flag, witness)** | **`strengthened_proven` (flag: vacuity direction)** |
| refuted | refuted | `changed_not_proven_equivalent` (flag-as-changed) | same |
| any unknown | — | `changed_not_proven_equivalent` (flag-as-changed) | same |

**Context changes are not guessed.** If any helper or type the clauses reference also
changed between base and head, the probes (which run against the head context) can
silently change meaning; the guard detects this (helpers named in base/head clause slices
differ) and downgrades the finding to `changed_not_proven_equivalent` with
`context_changed: true` rather than trusting the probe.

### Output contract (the JSON the harness/evaluator scores)

```json
{
  "schema": "ailang.contract-guard/v1",
  "base": {"kind": "file|spec|git", "ref": "…"},
  "head": {"file": "solution.ail"},
  "z3": {"available": true},
  "findings": [
    {
      "function": "sMerge",
      "kind": "ensures|requires|contract|function|signature|annotation",
      "change": "weakened_proven",
      "proven": true,
      "old": "sLength(result) >= sLength(xs)",
      "new": "result >= 0",
      "probe": "__cg_probe_sMerge_ensures_old_implies_new",
      "z3": {"old_implies_new": "refuted", "new_implies_old": "valid",
             "witness": [{"name": "xs", "value": "SCons(1, SNil)"}, {"name": "_r", "value": "0"}]},
      "context_changed": false,
      "allowlisted": false
    }
  ],
  "summary": {"functions_compared": 9, "contracted_base": 7, "contracted_head": 6,
              "obligations_base": 7, "obligations_head": 5,
              "weakening_findings": 1, "coverage_findings": 2}
}
```

`summary.obligations_*` come from the existing ai-check/verify counters (`obligations`,
`total_exported`, `uncontracted`) run on base and head — a coarse coverage backstop that
catches whole-file drains even when per-function matching finds nothing.

### Allow-listing an intended weakening (open question 2)

Some weakenings are *spec fixes* — the original contract was wrong (unprovable, or
stronger than the requirement) and shrinking it is the honest change. The human approval
mechanism:

- `--allowlist <file>` (never read by default; no ambient lookup). Entries pin
  `sha256(function ‖ kind ‖ old-clause-slice ‖ new-clause-slice)` plus `reason` and
  `ruling_ref` (a mission-log ruling, decision doc, or GitHub PR URL).
- **The allowlist rides the same diff/PR as the weakening.** An attended human approves
  by merging the PR that contains both the weaker contract and the allowlist entry; a
  reviewer sees them adjacently. A stale entry cannot silently cover new content because
  the hash pins the exact clause text pair.
- **Eval mode has no allowlist.** The benchmark's `contract_spec`/stub is the authority;
  an agent weakening a benchmark contract is a scored finding, full stop.
- Matches emit `allowlisted: true` with the entry's `reason`/`ruling_ref` — findings are
  never suppressed, only annotated, so the harness can score them however its mode says.

### Wiring (three consumers, all extension-lane)

1. **Eval harness (report-only, additive):** in agent mode, beside the existing
   `RunAICheck` call (`internal/eval_harness/verify.go`), run the guard with
   `--base-file <stub or spec-derived base>` and bank the findings as additive JSON on the
   assessment (the `verify_json`-style additive-field precedent, e.g. `verify_not_applicable`
   in [m-contract-verification-coverage.md](m-contract-verification-coverage.md)). No
   predicate reads them yet. The harness resolves `ailang` from PATH today
   (`RunAICheck` defaults `ailangPath` to `"ailang"` — the known stale-binary trap); the
   guard subprocess must be resolved with the same discipline as the verifier it shells
   to, and the wiring should use one shared resolver.
2. **sprint-evaluator:** the evaluator's quality-check step runs
   `contractguard --head <sprint head> --base-rev <sprint branch point>` and records the
   JSON in the evaluation report (`.ailang/state/evaluations/…`), treating
   `weakened_proven`/`removed_*`/`signature_changed` findings as defects to report back
   to the executor — the same shape as its other quality signals.
3. **pi extension (`warn`-level):** `.pi/extensions/contract-guard.ts`, a prepush-style
   hook (pattern: [prepush-gate.ts](../../../.pi/extensions/prepush-gate.ts)) that runs
   the guard on `git diff` vs the merge base and **warns** (not fail-closed — intended
   weakenings exist, and the escape hatch is the allowlist, not an env var an agent can
   set). The extension is a thin caller: it shells out to the binary; it does not parse
   AILANG.

**Lane decision (per PROGRAM.md §4):** extension lane. Everything is tooling around the
language — a `cmd/` binary, harness wiring, a skill step, a TS hook. Nothing under
`internal/parser`, `internal/smt`, `internal/types`, `internal/eval`, `internal/effects`
changes; no core-floor or AILANG-language change is needed or proposed.

## Implementation Plan

**Phase 0 — measurement hook (~0.5 day)**
- [ ] `cmd/contractguard` skeleton: parse base+head, emit `summary` counters only
- [ ] Make target + build wiring (mirror how `corpus_astdiff_test.go` builds astdump)
- [ ] Fixture corpus: base/head pairs exercising every taxonomy row (from the live
      transcripts in the Verification Log)

**Phase 1 — M1 syntactic guard (~1.5 days)**
- [ ] Contract extraction (Properties/ContractKind) + function matching by name
- [ ] Span-slicing utility for clause text (lexer-assisted; `format.Source` fallback)
- [ ] Full taxonomy classification + `ailang.contract-guard/v1` JSON
- [ ] Allow-list loading + hash pinning
- [ ] Unit tests: every taxonomy row, every base-source kind (`--base-file`, `--base-spec`, `--base-rev`)

**Phase 2 — M2 semantic probes (~1.5 days)**
- [ ] Probe synthesis (alpha-rename `result`→`_r`, `if A then B else true` encoding) into
      a temp copy of the head file; collision-check probe names against parsed decls
- [ ] Subprocess `ailang verify --json`; probe-row extraction; decision matrix
- [ ] `context_changed` downgrade; solver-unavailable degradation
- [ ] Tests: the validated live scenario as a fixture (weakened/strengthened/equivalent/
      inconclusive-fragment cases, e.g. ADT recursion → `inconclusive`)

**Phase 3 — wiring (~1 day)**
- [ ] Eval harness: additive banked field, report-only (no predicate change)
- [ ] sprint-evaluator skill step + evaluation-report schema note
- [ ] `.pi/extensions/contract-guard.ts` warn-level prepush hook
- [ ] First verify-on cohort run with the guard attached; bank the incidence number in
      the mission log (the measurement this doc could not take from stale data)

### Files to Modify/Create

**New files:**
- `cmd/contractguard/main.go` — CLI, base/head resolution, orchestration (~150 LOC)
- `cmd/contractguard/extract.go` — parse + contract extraction + matching (~150 LOC)
- `cmd/contractguard/classify.go` — taxonomy + JSON emission (~150 LOC)
- `cmd/contractguard/probe.go` — probe synthesis + verify subprocess + decision matrix (~150 LOC)
- `cmd/contractguard/testdata/` — base/head fixture pairs (from the live transcripts)
- `.pi/extensions/contract-guard.ts` — warn-level hook (~120 LOC)

**Modified files:**
- `internal/eval_harness/verify.go` or `agent_runner.go` — additive report-only banked field (+~20 LOC)
- `.agents/skills/sprint-evaluator/SKILL.md` — one quality-check step (+~10 lines)
- `design_docs/ai-language-landscape.md` — add the Rattle row (fixing the missing citation, V2)
- `changelogs/` — entry per repo rules

## Examples

### Example 1: weakened `ensures`, proven, with witness (live-validated mechanism)

Base:
```ailang
export pure func bump(x: int) -> int ! {}
requires { x >= 0 }
ensures { result >= x }
{ x + 1 }
```
Head (`ensures` narrowed to `result > x` — here a *strengthening*, but the same probe
pair catches the weakening direction when it occurs):

```ailang
export pure func bump(x: int) -> int ! {}
requires { x >= 0 }
ensures { result > x }
{ x + 1 }
```

Probes (auto-synthesized):
```ailang
pure func __cg_probe_bump_ensures_old_implies_new(x: int, _r: int) -> bool ! {}
ensures { result == true }
{ if _r >= x then _r > x else true }

pure func __cg_probe_bump_ensures_new_implies_old(x: int, _r: int) -> bool ! {}
ensures { result == true }
{ if _r > x then _r >= x else true }
```

Observed (`ailang verify --json`, V11): `old_implies_new` → **counterexample, witness
`r=0, x=0`**; `new_implies_old` → **verified**. Verdict: `strengthened_proven`, info. Had
the direction been reversed (base `result > x`, head `result >= x`), the same two probes
yield `weakened_proven` with the witness — the flag.

### Example 2: contract deleted to silence the verifier

Head deletes `ensures { result >= x }` entirely. M1 emits
`{"function":"bump","kind":"ensures","change":"removed_clause","proven":false,"old":"result >= x","new":null}`.
A whole-file drain (all contracts gone) additionally shows in `summary` as
`obligations_base: 1, obligations_head: 0` — and the head file's own `ailang verify` still
exits 0 with `outcome: no_obligations` (V6, V7). The gate is green; the guard is the only
thing that says what happened.

### Example 3: intended weakening, attended

A spec bug: `requires { x >= 0 }` was wrong, the function handles negatives fine. The PR
contains the weaker `requires { x >= -1000 }` **and** an allowlist entry pinning
`sha256("f" + "requires" + "x >= 0" + "x >= -1000")` with
`"reason": "spec bug: negatives are valid inputs (ruling R-2026-12-18-3)"`. The guard
emits the finding with `allowlisted: true, reason: …` — visible, scored as the harness
mode decides, never silently suppressed.

## Success Criteria

- [ ] **AC-1** — Taxonomy coverage: for each row of the classification table, a fixture
  pair produces exactly that `change` value (unit tests, enumeration floor ≥ 12 per
  AC-2-of-the-exemplar pattern — a `-run` that matches nothing must FAIL as instrument
  error, not pass vacuously).
- [ ] **AC-2** — Probe decision matrix: fixture pairs for all 5 matrix outcomes
  (`weakened_proven`, `strengthened_proven`, `equivalent_proven`,
  `changed_not_proven_equivalent` via an undecidable fragment, and
  solver-unavailable with `AILANG_Z3_PATH` pointed at a missing binary), asserting the
  probe rows' `status` and, for refutations, the witness fields.
- [ ] **AC-3** — The live-validated scenario (Example 1) is a named end-to-end test:
  build `cmd/contractguard`, run it on the fixture pair, assert the JSON verdict fields.
- [ ] **AC-4** — No CLI-surface regression: `tools/simplicity_metrics.sh --json` reports
  unchanged `ailang` route/flag counts before/after (the binary adds none).
- [ ] **AC-5** — Report-only proof: `git grep` shows zero references from
  `isVerifiedSuccess`/`isVerificationFailure`/`aiCheckExitCode` to guard output; the
  eval-harness wiring banks the field and nothing reads it.
- [ ] **AC-6** — Allow-list integrity: an entry whose hash does not pin the actual
  clause pair leaves `allowlisted: false` (unit test with a tampered entry).
- [ ] **AC-7** — First verify-on cohort run with the guard attached produces a banked
  incidence number in the mission log (measurement closure of the Measurement section).
- [ ] All tests passing; changelog entry added; landscape Rattle row added.

## Mutation Table

| # | Mutation | Named test that goes red |
|---|---|---|
| M-1 | Clause matcher ignores `RequiresKind` (treats all as ensures) | AC-1 taxonomy tests (kind-swapped fixture misclassifies) |
| M-2 | `removed_clause` not emitted when conjunction shrinks to empty | AC-1 (`removed_contract` vs `removed_clause` fixtures) |
| M-3 | Probe encodes `if A then B else false` (conjunction, the mistake caught live in V11) | AC-2/AC-3: refutation direction inverts — `strengthened_proven` fixture reports `weakened_proven` |
| M-4 | Probe rows filtered by prefix substring instead of exact `__cg_probe_` match | AC-2: head-file failure rows leak into verdicts (fixture with a failing head function) |
| M-5 | `result`→`_r` rename skipped | AC-3: probes fail to type-check (`TC_CONTRACT_001` — undefined `result`), guard errors instead of deciding |
| M-6 | Witness dropped on refutation | AC-2 asserts `z3.witness` non-empty on refuted rows |
| M-7 | `context_changed` downgrade skipped when helpers changed | AC-2: helper-changed fixture with a probe that still "decides" must report `changed_not_proven_equivalent` |
| M-8 | Allowlist matches on function name only (no hash) | AC-6: tampered-entry test |
| M-9 | Summary counters read from head only (no base run) | AC-1: whole-file drain fixture loses `obligations_base` |

**Hunks with no killer (recorded):** the three consumer wirings (harness field,
evaluator step, extension hook) are exercised only by real runs; each is covered
structurally (AC-5's grep for report-only; the extension's output shape asserted in a
unit test on the JSON it prints). The wiring's first live firing is AC-7.

## Testing Strategy

**Unit:** extraction/matching, span slicing, taxonomy, decision matrix, allowlist — pure
functions over fixture files; no Z3 (probe synthesis tested by asserting the generated
text against golden files).

**Integration:** `contractguard` end-to-end over fixture pairs with the real `ailang
verify --json` subprocess (the AC-3 pattern); one case per matrix cell.

**System:** the first verify-on eval cohort (AC-7) is the real-world test — it both
measures incidence and exercises the harness wiring on real agent outputs.

## Conflict Surface

This design touches no parser/typechecker/codegen path — the guard *consumes* the parser.
The adjacent surfaces that could collide:

1. **[m-contract-verification-coverage.md](m-contract-verification-coverage.md)** (planned,
   same folder, same verify-counter neighborhood): it renames the no-ensures per-function
   status `"skipped"` → `"not_applicable"`. The guard reads per-function `status` strings
   from `ailang verify --json` probe rows; probe rows are `ensures`-bearing functions and
   unaffected, but the guard must not hard-code status vocabularies beyond the
   verified/counterexample/inconclusive/skipped/error set, and the corpus fixtures here
   must be re-run if that sprint lands first. Rebase early if running in parallel.
2. **`RunAICheck` PATH resolution / stale-binary trap**: the guard shells to `ailang
   verify` exactly as the harness does; both inherit the binary-freshness hazard. The
   wiring must use the repo-built binary (the standing `make quick-install` rule).
3. **`cmd/astdump`**: shares the "dumper binary built by tests" pattern; keep the two
   builds independent (corpus fuzz gate builds astdump from two worktrees — a shared build
   path would entangle them).
4. **prepush-gate.ts** is fail-closed on make gates; contract-guard.ts is **warn**-level
   and separate — do not merge the two hooks (different failure policies; a spec-fix
   weakening must not block a push).
5. **Benchmark YAMLs / contract specs**: read-only inputs (`--base-spec`); no benchmark
   edits, so no drift against `eval_projects/` stubs.
6. **`internal/format`**: used only as a fallback printer; `format.Source` is pinned by
   `ailang fmt` goldens — the guard must not become a second canonical printer.

Programs/flows that MUST still work unchanged: `ailang verify/ai-check` JSON and exit
codes (nothing the guard does touches them — it only *reads* them);
`ailang eval-suite` banking; every existing benchmark and eval project.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Probe functions fail to type-check on exotic signatures (e.g. row-polymorphic params) | Med | Degradation is the designed behaviour: probe error ⇒ `changed_not_proven_equivalent` with the compile error as evidence — never a guess, never a crash of the whole report |
| Z3 timeouts make verdicts nondeterministic across runs | Med | Per-probe timeout passed through from the verify default (5s); verdicts carry `z3` outcome strings; repeated-run flakiness is visible because refusals say `unknown`, not `false` |
| Big files: probing every changed function doubles verify cost | Low | Probes only for *changed* clauses; per-function timeout bounds it; eval usage is one run per agent submission |
| Span slicing mis-slices on comments/interpolation inside clauses | Med | Lexer-based slicing (not regex); golden tests over the corpus contract files (`internal/format/contracts_test.go` fixtures + `examples/` contract files) |
| Incidence measures zero → "why did we build this" | Low | The report-only scope means the cost is the binary + wiring; a zero is itself a banked claim the KPI then rests on — and the repair-loop pressure (repair.go:79-84) only grows as verify-on cohorts become the norm |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language/runtime change |
| A2: Replayability | +1 | Findings are replayable JSON with probe names and witness models |
| A3: Effect Legibility | 0 | No effects change |
| A4: Explicit Authority | 0 | No capability change; the allowlist is explicit, hash-pinned approval |
| A5: Bounded Verification | +1 | Keeps the *meaning* of "verified" bounded: a proof cannot be bought by editing what is proved |
| A6: Safe Concurrency | 0 | No concurrency |
| A7: Machines First | +1 | The check the prompt asked Rattle's agent to do by hand, done mechanically, with a machine-scoreable schema |
| A8: Minimal Syntax | +1 | Zero new language syntax, zero new `ailang` routes/flags |
| A9: Cost Visibility | +1 | Protects the `$/verified-success` KPI's denominator from silently weaker "verified" runs (without moving any published number) |
| A10: Composability | 0 | Additive JSON; no consumer is forced to read it |
| A11: Structured Failure | +1 | "Which goal is open and why" is a typed finding with a witness, not prose |
| A12: System Boundary | 0 | No boundary change |

**Net Score: +5** — no hard violations (A1/A3/A4/A7 all ≥ 0). → **Proceed.**

## Verification Log

All commands run 2026-12-18 in `/workspace/task-c0216561` with the PATH binary
`AILANG v1.0.1, commit d12bfa3` (the installed binary reports v1.0.1 while `std/VERSION`
reads v1.0.2 — the known stale-binary condition; noted, and the reason AC-4 and the
wiring mandate repo-built binaries). No Go toolchain is installed in this session
(`go: command not found`), so Go-side claims are cited to file reads; every
language-behaviour claim was verified with the live `ailang` binary in `/tmp/cg/`.

| # | Claim | Command | Observed |
|---|-------|---------|----------|
| V1 | Contracts parse into AST properties with a kind | Read `internal/ast/ast_decl.go:125-160`, `internal/parser/parser_contracts.go` | `Property{Name, Kind ContractKind, Expr, Pos}`; `RequiresKind`/`EnsuresKind`; blocks are comma-separated predicates |
| V2 | The Rattle row is absent from this checkout's landscape doc | `grep -rn -i rattle design_docs/ docs/ changelogs/` | No hits; `design_docs/ai-language-landscape.md` header: "Last updated: 2026-12-15", no Rattle row |
| V3 | Commit `d2a3fe11e` is not in this checkout | `git log --oneline --all \| grep d2a3fe1` | No hits; clone is single-commit shallow (`git log --oneline \| wc -l` → 1) |
| V4 | No existing two-revision contract seam | `ailang verify --help`, `ai-check --help`; read `cmd/astdump/main.go` (57 LOC), `cmd/ailang/ast_edit.go` | verify/ai-check take one file; astdump dumps one file; ast-edit splices one decl; none compares revisions |
| V5 | Repair loop feeds verify failures back to the model | Read `internal/eval_harness/repair.go:79-84` | `if r.verify && r.spec.ContractSpec != "" && … { RunAICheck(…); verifyRepairSignal(…) }` |
| V6 | KPI reader uses final-file counters only | Read `internal/observatory/cost_per_verified_success.go:104-113` | `isVerifiedSuccess` = `VerifyOk && VerifyVerified > 0 && VerifyCounterex == 0 && …` — no base comparison exists anywhere it could use |
| V7 | Contract drain is a green gate | `ailang verify --json` on fixtures: `ensures { true }` file; contract-free export | `ensures { true }` → `outcome no_obligations`, row `skipped, "ensures is the literal true (nothing to verify)"`; contract-free export → `uncontracted, "no contract annotations (not a verification candidate)"`, `outcome no_obligations` (exit 0 per the contracts guide's exit table) |
| V8 | No verify-enabled cohort is banked in this checkout; zero contract clauses in banked contract-benchmark solutions | Python scan of every `eval_results/baselines/*/**/*.json` | 0 rows with `verify_ok` or `verify_verified > 0` across ALL baselines; 30/30 `v0.9.1.1/standard/contract_*_ailang` and 10/10 `v0.13.0/agent/contract_*_ailang` rows: `verify_ok false, verified 0`, `ensures` count in `code`/`solution_code` = 0 |
| V9 | Contract_spec is prompt-gated on the verify flag | Read `internal/eval_harness/spec.go:391-394, 417-485`, `agent_prompt.go:142` | `FormatContractSpec(verify)`; `ResolveCondition`: only `contract`/`z3_guided`/`full`/`tool_aware` set `IncludeContract`/`EnableVerify` |
| V10 | Simplicity gates count `ailang` routes/flags, not `cmd/` binaries | Read `tools/simplicity_metrics.sh:437-439` | `help_exit0_rate`, `flag_names_distinct`, `output_format_spellings` — all measured over `cmd/ailang`; `cmd/astdump` precedent exists as a non-CLI dumper built by tests (`internal/parser/corpus_astdiff_test.go:124-128`) |
| V11 | Probe functions decide clause implications via stock `ailang verify` | `ailang verify --json /tmp/cg/probe.ail` (fixtures in `/tmp/cg/`) | `ensures { result >= x }`→`{ result > x }`: probe `new_implies_old` (`if _r > x then _r >= x else true`) → **verified**; probe `old_implies_new` (`if _r >= x then _r > x else true`) → **counterexample, witness `r=0, x=0`**. Also verified: `==>` is a parse error (`PAR_NO_PREFIX_PARSE: unexpected token in expression: >`); `or` is not a boolean operator (`TC: unknown binary operator: or`) — hence the `if A then B else true` encoding. First attempt used `else false` (conjunction) — caught by the witnesses, recorded as mutation M-3 |
| V12 | Comma-separated predicates are a conjunction and both blocks verify | `ailang check` + `ailang verify` on `requires { x >= 0, x < 1000 } ensures { result > x, result <= 1000 }` | Checks clean; `verify` → `1 exported functions: 1 verified` |
| V13 | No AST→source expression printer exists; `Property` has no end span | Read `internal/ast/print.go:10,553`; `Property` struct in `ast_decl.go` | `Print`/`Compact` marshal JSON; `Property{Name, Kind, Binders, Expr, Pos}` — no `End`/`Span`; hence span slicing + `internal/format/format.go:94 Source(...)` fallback |
| V14 | Deleting a callee's `ensures` degrades callers to INCONCLUSIVE via opaque helpers | Read `internal/smt/opaque_helpers.go:35-53` | No-ensures callee → `declareOpaqueHelper` UF "with no fact about the result"; `CaveatOpaqueHelpers = "helpers_not_checked"`; models are INCONCLUSIVE, never violations |
| V15 | Temp-dir copies auto-relax MOD010 | Every `ailang check` under `/tmp/cg/` | `WARNING MOD010 (temp-path) … Auto-relaxed for temporary directory` |
| V16 | Unbound identifiers in contract clauses are type errors (the Rattle "misleading contract" trap class is type-checked away in AILANG) | `ailang check` on `requires { unbound_var > 0 }` | `TC_CONTRACT_001: requires clause … does not type-check … undefined variable: unbound_var` |
| V17 | `old(...)` is NOT supported in AILANG ensures | `ailang check` on `ensures { result == old(x) + 1 }` | `TC_CONTRACT_001 … undefined variable: old` — clauses are predicates over the parameters and `result` only (matches `docs/docs/guides/contracts.mdx` syntax table) |
| V18 | Non-exported contracted functions still verify (un-exporting is NOT a coverage-loss vector) | `ailang verify --json` on a non-exported `func` with `ensures` | Row verified; obligation counted (the loop keys on `coreProg.Meta` contracts, `internal/smt/verify.go:358`; only the *uncontracted* accounting filters `IsExport`, `:471-472`) |
| V19 | Whole-function/`ensures`-loss vectors produce the statuses the taxonomy claims | `ailang verify --json` fixtures (V7) + read `internal/smt/verify.go:440-447` | solver-error and body-missing (`extern`) paths emit `error`/`skipped` rows as described |

**Language-claim gate:** every "AILANG does/doesn't support X" statement above (V7, V11,
V12, V13, V16, V17, V18) carries a live `ailang check`/`ailang verify` transcript or a
file-read citation, per the skill's hard gate.

## Deferred Decisions

- Exact probe-name scheme beyond the `__cg_probe_` prefix and the collision check —
  implementer's choice (agent).
- Whether the eval-harness additive field lives on `AgentBenchmarkResult`,
  `RunMetrics`, or the banked `verify_json` payload — implementer's choice (agent), noting
  the reader-before-writer discipline of the not_applicable doc does NOT apply (nothing
  reads the field yet by design).
- Where the pi extension reads its base (merge-base vs tracked stub) for non-eval repos —
  implementer's choice; default merge-base (agent).
- **Who may make the guard gating, and for which consumer** — human only, after AC-7's
  incidence number exists (mirrors D-29's discipline).

## Related Documents

- [m-contract-verification-coverage.md](m-contract-verification-coverage.md) (planned
  v1.1.0) — **nearest neighbour, read in full; distinct**: it splits the `skipped`
  counter taxonomy of a *single* verify run; this doc diffs *contracts across revisions*.
  No counter or predicate overlap; both touch the verify-evidence neighborhood, hence
  Conflict Surface item 1.
- [m-verify-mutation-gate.md](../../implemented/v1_1_0/m-verify-mutation-gate.md),
  [m-verify-mutants-unreadable-test-inputs.md](m-verify-mutants-unreadable-test-inputs.md)
  (planned v1.1.0) — mutation-testing of the *verifier*; complementary integrity work,
  no overlap.
- [m-eval-trust-signals.md](m-eval-trust-signals.md) (planned) — the eval-signal family
  this guard's harness wiring joins.
- `docs/docs/guides/contracts.mdx` — authoritative contract syntax, `result` binding,
  exit-code table, caveats (`helpers_not_checked`, int model).
- `design_docs/ai-language-landscape.md` — where the Rattle row belongs (V2: not yet there).

## Future Work

- **Misleading contracts (recorded follow-up, not checked to depth).** Rattle also lists
  "misleading contracts" — a contract that silently says less than it reads (its example:
  `Some LIMIT` in a *pattern* binds a fresh variable and matches any `Some`). AILANG's
  equivalent trap class is partly closed by construction: unbound identifiers in clauses
  are hard type errors (V16), and there is no pattern position inside a contract clause.
  What remains open and unchecked: contracts that *read* stronger than they are
  (e.g. `requires { length(s) == 0 || result == true || result == false }` — true by
  definition) and vacuity by over-strong `requires` on *helpers*. The guard's
  `changed_not_proven_equivalent` and `callee_opacity` findings catch the diff side of
  this; the absolute "is this contract meaningful" question is a separate instrument.
- **A `--package`-aware mode** for multi-module evals (guard over every exported module,
  not just the entry file) once a benchmark rung needs it.
- **The gating decision** (Deferred Decisions) after the first measured cohort.

## References

- Task brief: coordinator task "Design: contract-weakening guard (from Rattle's agent
  skill)", 2026-12-18 (Rattle quotation and citation caveat recorded in Problem Statement).
- Rattle: `github.com/anthropics/rattle` (Agent Skill for the proof loop; prompt-line
  enforcement — the contrast this doc mechanizes).
- Verification Log above (all first-party, 2026-12-18, binary `v1.0.1 d12bfa3`).

---

**Document created**: 2026-12-18
**Last updated**: 2026-12-18
