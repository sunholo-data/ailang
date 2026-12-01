# Sprint Plan: M-EXPLICIT-STATE — make implicit state machines visible

**Design doc:** [m-explicit-state-machines.md](m-explicit-state-machines.md) (revision 3, ratified by Mark 2026-12-01)
**Sprint JSON:** `.ailang/state/sprints/sprint_M-EXPLICIT-STATE.json`

## Placement and Human-Decision Rules

This plan lives in `design_docs/planned/v1_1_0/`.

**Rulings copied from the design (not gates):** D1 — the analysis reads typed Core in a new package
`internal/stateaudit`, surfaced only by opt-in `ailang inspect --state`; D4 — transition coverage
reuses `internal/types/exhaust.Check`; D5 — the `TC_MATCH_002` suggestion lists explicit arms, then
`unreachable("…")`, then `_` last.

**Still-OPEN decisions:**
- **D2** (promote string-mode findings to a `check` advisory): no milestone implements it. M7 produces
  its input; nothing else touches it.
- **D3** (teaching-prompt rule), design section "High-Impact Decisions", row D3: gated in M8.
  **STOP: commit current work, report `BLOCKED: D3 teaching-prompt rule`, and end the run** when M8
  reaches the prompt step.

**Merge hold (ruling by Mark, 2026-12-01):** all work happens in a worktree branch
`feat/m-explicit-state`. The PR is opened but **not merged until `v1.0.0` is tagged** (planned about
2026-12-08). Label it `hold: after v1.0.0`. The executor never merges it.

## Summary

Ship `ailang inspect --state`: a typed report of string modes, implied flags and catch-all
coverage in state records and transition functions, plus a `TC_MATCH_002` suggestion that stops
offering `_` first. Then run it over the 8 downstream corpora and bank the precision numbers that D2
needs.

**Duration:** 6 days (M1–M7); M8 later
**Dependencies:** none; held for merge until `v1.0.0`
**Risk Level:** Medium (the ANF temp-following and the flag invariant are the subtle parts)

## Current Status Analysis

### Completed Recently
- ✅ Design doc ratified after two quorum rounds; every premise has a Verification Log row (V1–V19).
- ✅ Typed-Core attribution (V13) and ANF shapes (V18) proven by throwaway probes.

### Velocity
- 14-day insertions on dev: ~253k lines (dominated by generated and data files, so not a per-feature
  guide). Recent comparable compiler-adjacent sprints (the rc.3 soundness fixes) ran ~200–350 LOC per
  milestone in one executor run each.
- Capacity: ~1,500 LOC over 6 days, matching the design's estimate.

### Remaining from Design Doc
- ⏳ Phase 1: `inspect --state` (M1–M5, M7)
- ⏳ Phase 2: suggestion wording (M6)
- 📋 Phase 3: recipe, benchmark, D3 (M8, later)

## Registry Reuse Audit

| Milestone | Searches (`ailang pkg search`) | Inspected | Decision |
|---|---|---|---|
| M1–M8 | `state machine`, `lint`, `static analysis`, `inspect` | `sunholo/billing_proposals@0.3.3` (a payment-proposal lifecycle, not an analysis tool) | **none**: this is Go toolchain code reading the compiler's typed Core; no AILANG package can provide it |

## AILANG Syntax Gate

AILANG prompt version loaded: `v0.16.21` (`ailang prompt --version-active`, 2026-12-01).

Fixtures under `internal/stateaudit/testdata/` are analysis inputs, not showcase modules:

| Row | Decision |
|---|---|
| contracts | skip: fixtures exercise state-record shapes; contracts are irrelevant to the analysis |
| effects | include: every step function is `pure func … -> S` (the shapes measured in ailang-parse are pure) |
| inline tests | skip: fixtures are checked by Go tests asserting the audit report, not by `ailang test` |

Every fixture must pass `ailang check` (asserted by a Go test that loads it).

## Proposed Milestones

Gates for every milestone: `make test-changed`, `make lint`, `make check-file-sizes`. Never `make test`
(CI runs it). Each milestone ends with a commit on `feat/m-explicit-state` carrying its TST IDs.

### M1: Universe exposure and typed walker
**Goal:** `pipeline.Artifacts.MatchUniverse`, and the `internal/stateaudit` skeleton: load a module
through `pipeline.Run(ModeCheck, NoCache)`, walk typed Core resolving ANF temporaries, find state
records.
**Estimated:** 170 implementation + 110 tests = 280 LOC
**Duration:** 1 day

**Tasks:**
- Add `MatchUniverse types.MatchUniverse` to `Artifacts` (`internal/pipeline/pipeline.go`) and set it
  where `SetMatchUniverse` is called (`pipeline_module_compile.go:125`, `pipeline_single.go:275`).
- `internal/stateaudit/load.go`: run the pipeline, return Core, `CoreTI`, universe; rerun with
  `NoCache` if the universe is absent.
- `internal/stateaudit/walk.go`: a typed Core walker with a let-temp environment (`$tmp → RecordAccess
  | DictApp(eq) | literal`), resolving record identity from `CoreTI` (`*types.TCon` name, V13).
- `internal/stateaudit/records.go`: state records (`(…, S, …) -> S` in the module).
- Fixtures for the 8 measured shapes (one `.ail` each), each loaded by a Go test that asserts it checks.

**Acceptance Criteria:**
- [x] Untyped helper accesses are counted as unresolved, never attributed — TST-STATEM-11
- [x] `Artifacts.MatchUniverse` is non-empty for a module declaring a sum type (new unit test in `internal/pipeline`)
- [x] All 8 fixtures pass `ailang check`
- [x] `make check-boundaries` passes (`internal/stateaudit` imports only `core`, `types`, `types/exhaust`, `pipeline`)

**Risks:**
- `pipeline` importing back into `stateaudit` would create a cycle — Mitigation: `stateaudit` imports
  `pipeline`, never the reverse.

### M2: String modes
**Goal:** `modes.go` per the design's Component 2.
**Estimated:** 180 + 120 = 300 LOC
**Duration:** 1 day

**Tasks:**
- Recognise `DictApp(dict_Eq_String.eq, [$t, "lit"])` with `$t` bound to an attributed access (V18);
  find out how `!=` lowers and handle it.
- Classify writes: literal, same-field copy, parameter (follow one level: every call in the module
  passes a literal), anything else.
- Report the literal set and a suggested sum-type name.

**Acceptance Criteria:**
- [x] `RtfState` shape reports exactly its literal set — TST-STATEM-01
- [x] An open field (compared with a parameter) is not reported — TST-STATEM-04
- [x] `TexState` shape reports all 9 literals via one level of parameter following — TST-STATEM-10
- [x] A helper parameter fed one non-literal suppresses the finding — TST-STATEM-13
- [x] An unrecognised comparison shape makes the field unresolved — TST-STATEM-16

**Risks:**
- Lowering of `!=` or `||` chains may differ from V18 — Mitigation: dump Core for each before matching;
  an unknown shape is "unresolved", never "closed".

### M3: Implied flags
**Goal:** `flags.go` per the design's Component 3 (inductive invariant over every write).
**Estimated:** 220 + 150 = 370 LOC (split `flags_classify.go` if `flags.go` passes 400 lines)
**Duration:** 1.5 days

**Tasks:**
- Track the guard context of each update (`if $t then` with `$t` bound to `base.a`, and `not`).
- Classify each write per the design's table; any unclassified write suppresses the pair.
- Report `b ⇒ a` with its evidence lines, and "within this module" when `S` is exported.

**Acceptance Criteria:**
- [x] `CsvState` shape reports `pendQ ⇒ inQ` — TST-STATEM-02
- [x] `HtmlFmt` shape reports nothing — TST-STATEM-03
- [x] `PfKeyState` shape reports nothing — TST-STATEM-09
- [x] A parameter write suppresses the finding — TST-STATEM-14
- [x] `{inQ: true, pendQ: true}` preserves it — TST-STATEM-15
- [x] `{ st | inQ: false }` without clearing `pendQ` suppresses it — TST-STATEM-17

**Risks:**
- Guards reached through `match` on a bool rather than `if` — Mitigation: treat as unclassified in v1.1;
  note it in the report's evidence.

### M4: Transition coverage
**Goal:** `coverage.go` per the design's Component 4.
**Estimated:** 140 + 100 = 240 LOC
**Duration:** 0.5 day

**Tasks:**
- For each `match` over the state, event or pair in a `(S, E) -> S` function that ends in an unguarded
  catch-all, rebuild `exhaust.Arm`s with `exhaust.FromCore` minus that arm and call `exhaust.Check`
  with the module universe and a large `MaxWitnesses`.
- Report `Missing` as the hidden pairs; report `unknown` when the universe is absent.

**Acceptance Criteria:**
- [x] Hidden pairs equal `exhaust.Check`'s `Missing` without the catch-all — TST-STATEM-05 (Missing is a witness sample, so the audit repeats `exhaust.Check` with each round's witnesses as arms until exhaustive; the union is the full hidden set — see the design's Downstream run notes)
- [x] Missing universe reports `unknown` — TST-STATEM-12

**Risks:**
- `MaxWitnesses` caps the list — Mitigation: pass the product of constructor counts; if that exceeds a
  bound, report the count and the first N.

### M5: `inspect --state` CLI
**Goal:** the flag, the JSON key and the agent block.
**Estimated:** 130 + 70 = 200 LOC, in a companion `cmd/ailang/inspect_state.go` (`inspect.go` is 771 lines)
**Duration:** 0.5 day

**Tasks:**
- `--state` flag in `parseInspectArgs`; when set, call `stateaudit` per file and add `state` to
  `inspectFileReport` (`omitempty`, so the default output is byte-identical).
- Agent format: a `state:` block only for files with findings.
- `docs/docs/reference/cli.md`: document `--state`.
- Changelog fragment `changelogs/unreleased/2026-12-0X-inspect-state.md` (`### Added — …`).
- Regenerate the closure count: `scripts/gen_architecture_closure.sh`.

**Acceptance Criteria:**
- [x] `inspect --json` without `--state` is byte-identical on `examples/` — TST-STATEM-06
- [x] `make check-changelog`, `make check-cli-docs`, `make check-boundaries` pass

### M6: `TC_MATCH_002` suggestion wording
**Goal:** list the explicit arms, then `unreachable("…")`, then `_` last; message unchanged.
**Estimated:** 20 + 40 = 60 LOC
**Duration:** 0.25 day

**Tasks:**
- `internal/types/match_exhaustiveness_diag.go:118` only. Keep `no arm matches:` (the quickfix parses it, V10).
- Changelog fragment `### Changed — …`.

**Acceptance Criteria:**
- [x] `check --fix` still inserts the missing arms — TST-STATEM-07
- [x] `make check-doc-samples` unchanged (no `error=` block depends on the suggestion)

### M7: Downstream run
**Goal:** run `inspect --state` over the 8 downstream corpora and bank the findings in the design doc.
**Estimated:** 50 (a script under `tools/` or a make target) + doc
**Duration:** 0.75 day

**Tasks:**
- Use the `make downstream-check FETCH_DEPS=1` checkout; run `inspect --state --json` over every file.
- Add a "Downstream run" section to the design doc: per finding, true or false positive (by hand), and a
  precision count. This is D2's input; do not implement D2.

**Acceptance Criteria:**
- [x] Exits 0 on every file; findings listed in the design doc — TST-STATEM-08 (every file that type-checks: 1,700 of 2,089; the other 389 fail plain `inspect` too, see the design's Downstream run)
- [x] The 3 known implicit state machines appear; `PfKeyState`, `HtmlFmt`, `OdtFmt` do not

### M8 (later): Teaching, measured
**Goal:** the recipe page and a free-form stateful benchmark; D3 decided on its score.
**Estimated:** 250 (recipe ~120 lines, benchmark ~60, scoring ~70)
**Duration:** 1.5 days, after `v1.0.0`

**Tasks:**
- `docs/docs/recipes/state-machines.md`, examples checked by `make check-doc-samples`.
- A benchmark via benchmark-manager (e.g. a CSV field tokenizer with quoted fields, no transition table
  in the task). Score generated solutions with `inspect --state`.
- **D3 prompt step: STOP: commit current work, report `BLOCKED: D3 teaching-prompt rule`, and end the run.**

**Acceptance Criteria:**
- [ ] Recipe passes `make check-doc-samples`
- [ ] Benchmark added; first scored run banked with its date and binary version

## Success Metrics
- TST-STATEM-01..17 implemented and passing (08 as an e2e run recorded in the design doc)
- Default `inspect` output unchanged
- Docs: `cli.md`, two changelog fragments, design doc "Downstream run" section
- `make test-changed`, `make lint`, `make check-file-sizes`, `make check-boundaries` passing

## Dependencies
- None to start. Merge waits for the `v1.0.0` tag.

## Open Questions
- D3 (teaching-prompt rule): STOP gate in M8, as above. D2 is out of scope for this sprint.

## Notes
- The analysis is AST-free by design: everything reads typed Core, so a shape it does not recognise is
  "unresolved", never a finding.
- File-size watch: `cmd/ailang/inspect.go` (771) gets no new logic; `flags.go` splits at 400 lines.
