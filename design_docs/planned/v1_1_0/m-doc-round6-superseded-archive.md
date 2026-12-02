# Archive the Superseded Round-6 Fine-Tune Design Doc (restore the planned-status CI gate)

**Status**: Planned
**Target**: v1.1.0
**Priority**: P0 (High) — the `checks` workflow job is red on origin/dev with 20 downstream steps skipped
**Estimated**: under 1 day (~1 hour of edits; no code)
**Dependencies**: None. D-FT-25 (stop Round 6, launch Round 7) is already ratified by Mark, 2026-12-01.

Parent: [m-finetune-round7-ailang-12b.md](./m-finetune-round7-ailang-12b.md) (Phase 0, step "mark
`m-finetune-round6-useful-12b.md` superseded by Round 7" — this doc completes that step's placement).

## Problem Statement

Since commit `a177cb6f` (first red run 46724974198; the prior run 46681097871 was green), the CI job
`checks` fails at **Check planned design-doc status** (`make check-planned-status`), skipping the 20
steps after it. The local checker reproduces it exactly:

```
$ bash scripts/check_planned_status.sh
FAIL  design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md: design doc says it is done
      but sits in planned/: '**Status**: Superseded 2026-12-01 by [m-finetune-round7-ailang-12b.md](./m-finetune-round7...'
planned-status: 1 finished doc(s) still in design_docs/planned/
exit 1
```

Exactly one document fails (the checker's own count line says `1`).

**Root cause.** Line 3 of `design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md` was — correctly —
marked `**Status**: Superseded 2026-12-01 by [m-finetune-round7-ailang-12b.md]` (D-FT-25: `f1` stopped at
44/72 samples, `<|think|>` format audit), but the file was left in `design_docs/planned/`. The gate
(`scripts/check_planned_status.sh`, wired in `.github/workflows/ci.yml:579`) forbids exactly this,
because the **public roadmap (`docs/docs/roadmap/index.md`) is generated from `design_docs/planned/`**
(`docs/scripts/sync-design-docs.sh`, `generate_roadmap`). Today the superseded Round-6 plan is published
as open work at `docs/docs/roadmap/index.md:40`.

**Impact.** Every push to dev runs the `checks` job red and skips the 20 downstream steps; the public
roadmap misstates the fine-tuning program's state (Round 6 halted, superseded by Round 7 — but listed
as open, while Round 7 itself is missing from the generated page, see V7).

## Goals

**Primary Goal:** restore the `Check planned design-doc status` gate to green on origin/dev with the
smallest documentation-only change — a `git mv` plus link rewrites; no code, no coordinator, no merge
activity (all of that stays in the operator's hands).

**Success Metrics:**
- `bash scripts/check_planned_status.sh` exits 0 locally (today: 1 fail, exit 1).
- `make check-planned-status` green in CI; the 20 downstream steps run again.
- Zero broken relative markdown links into or out of the moved file (full grep sweep, V3).
- `docs/docs/roadmap/index.md` no longer lists Round 6 (V6).
- Diff touches only `design_docs/`, `docs/docs/`, and `changelogs/unreleased/` — no file under `internal/`, `cmd/`, or `tools/`.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Move the doc to `design_docs/archive/2026-12/` (not revert the status line) | Reverting `Superseded` would falsify the ratified record (D-FT-25, approved by Mark 2026-12-01); the work is genuinely finished-as-superseded | human (this doc) | design | low |
| Archive by supersede date `2026-12`, not by the 2026-11 sweep folder | The checker's own remediation text and the 2026-11-30 sweep precedent both archive by the month the supersede was recorded (`archive/<yyyy-mm>/`) | agent (checker text is the convention) | design | low |
| Regenerate `docs/docs/roadmap/index.md` via `docs/scripts/sync-design-docs.sh` instead of deleting just line 40 | The committed page is already stale (8 `planned/v1_1_0` docs missing, incl. Round 7 itself, V7); regeneration is the page's declared source of truth and fixes both the removal and the drift | agent | design | low |

### Design Freeze

- [x] Move, don't status-revert (the supersede is ratified; see D-FT-25 in `docs/docs/finetuning/decisions.md`).
- [x] Placement: `design_docs/archive/2026-12/m-finetune-round6-useful-12b.md` (checker text: "archive/<yyyy-mm>/ if superseded").
- [x] The Round-7 doc stays in `planned/v1_1_0/` (its status "Approved by Mark 2026-12-01 (D-FT-25…)" does not match the gate's terminal-status list — verified by running the checker; only Round 6 fails).
- [x] No code-file edits in this fix, including the 8 `tools/finetune/*` comment headers that name the old path (see Non-Goals).

## Solution Design

### Overview

One `git mv`, then repair every relative link that the move breaks. The checker itself prescribes the
shape: "git mv it to design_docs/implemented/<version>/ (archive/<yyyy-mm>/ if superseded) and update
links". The 2026-11-30 sweep (changelogs/v0.32-current.md, "18 finished design docs … moved out of
`design_docs/planned/` … links rewritten") is the executed precedent.

### Link Inventory (verified, V3)

`grep -rn "m-finetune-round6-useful-12b" --include="*.md" …` over the repo yields these references that
must change or be checked. `design_docs/archive/2026-12/` sits at the same depth as
`design_docs/planned/v1_1_0/` (two levels under `design_docs/`), so links back out to repo-root-relative
targets keep their prefix.

**Outbound links in the moved file (break — must rewrite):**

| File:line | Today | After the move |
|---|---|---|
| round-6 doc, line 3 | `./m-finetune-round7-ailang-12b.md` | `../../planned/v1_1_0/m-finetune-round7-ailang-12b.md` |
| round-6 doc, line 10 | `./m-eval-finetuning-data-pipeline.md` | `../../planned/v1_1_0/m-eval-finetuning-data-pipeline.md` |

**Outbound links in the moved file (unchanged — same depth):** line 128 `../../../docs/docs/finetuning/decisions.md`
resolves to the repo root from both `planned/v1_1_0/` and `archive/2026-12/` (three levels up in both cases).

**Inbound links (break — must rewrite to `../../archive/2026-12/m-finetune-round6-useful-12b.md`, or the equivalent absolute URL):**

| File:line | Form |
|---|---|
| `design_docs/planned/v1_1_0/m-finetune-round7-ailang-12b.md:3` | markdown link `./m-finetune-round6-useful-12b.md` |
| `design_docs/planned/v1_1_0/m-finetune-round7-ailang-12b.md:16` | markdown link (Related Documents) |
| `design_docs/planned/v1_1_0/sprint-plan-finetune-round7-ailang-12b.md:58` | backtick path in the file list |
| `design_docs/planned/v1_1_0/sprint-plan-finetune-round7-ailang-12b.md:62` | backtick path in a checked-off record item |
| `docs/docs/finetuning/decisions.md:46` (D-FT-24) | absolute GitHub URL `.../design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md` |
| `docs/docs/finetuning/pilot-5.md:280` | backtick path `design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md` |
| `docs/docs/roadmap/index.md:40` | generated entry — removed by regeneration (below), not hand-linked |

**Text to update, not just relink:** `m-finetune-round7-ailang-12b.md:169` is the Phase 0 task "- [ ] Score
and log the stopped 44-sample `f1` reading in `pilot-5.md` and mark `m-finetune-round6-useful-12b.md`
superseded by Round 7." Its two halves are done (the 44-sample paired reading is logged at
`docs/docs/finetuning/pilot-5.md:316`; the supersede status was written; D-FT-25 is in `decisions.md:47`).
Check the box off and note that the archive move completes it.

**Named mentions left alone (correct as-is):** `prompts/versions.json:1155,1172` and
`cmd/ailang/prompts/versions.json:1155,1172` say "m-finetune-round6-useful-12b arm 0e …" in `notes`
fields — a name, not a path; `.ailang/state/**` is tool state, out of scope.

### Implementation Plan

**Phase 1: Move and repair links** (~30 min)
- [ ] `git mv design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md design_docs/archive/2026-12/m-finetune-round6-useful-12b.md` (create `2026-12/`; precedent layout: `archive/2026-11/`)
- [ ] Rewrite the moved file's two outbound links (table above); add nothing else to the file — its body is the frozen record of the superseded plan
- [ ] Rewrite the six inbound references (table above)
- [ ] Check off `m-finetune-round7-ailang-12b.md:169` with a one-line completion note
- [ ] Regenerate the roadmap: `bash docs/scripts/sync-design-docs.sh` (or hand-remove line 40 and add the missing Round 7 line if the operator prefers the minimal diff)

**Phase 2: Changelog and verification** (~30 min)
- [ ] Add `changelogs/unreleased/2026-12-0?-round6-superseded-archive.md` in the repo's fragment style: superseded Round 6 plan archived to `design_docs/archive/2026-12/`, links rewritten, planned-status gate green again
- [ ] `bash scripts/check_planned_status.sh` → exit 0; `make test-check-planned-status` still green
- [ ] `make check-changelog` green (fragment format)
- [ ] Repo-wide grep sweep: no live markdown link or backtick path still points at `design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md` (V3 lists the only sanctioned leftovers: the version-json `notes` names and `.ailang/state/`)

### Files to Modify/Create

**New files:**
- `design_docs/archive/2026-12/m-finetune-round6-useful-12b.md` — via `git mv` (preserve history)
- `changelogs/unreleased/2026-12-0?-round6-superseded-archive.md` — changelog fragment (~10 lines)

**Modified files:**
- `design_docs/planned/v1_1_0/m-finetune-round7-ailang-12b.md` — 2 link rewrites, 1 checkbox completion (~4 lines)
- `design_docs/planned/v1_1_0/sprint-plan-finetune-round7-ailang-12b.md` — 2 path strings (~2 lines)
- `docs/docs/finetuning/decisions.md` — 1 absolute URL (D-FT-24)
- `docs/docs/finetuning/pilot-5.md` — 1 backtick path
- `docs/docs/roadmap/index.md` — regenerated (round-6 entry removed; missing entries appear)

## Examples

### The correction, end to end

**Before (gate, red):**
```
FAIL  design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md: design doc says it is done
      but sits in planned/: '**Status**: Superseded 2026-12-01 by …'
planned-status: 1 finished doc(s) still in design_docs/planned/
```

**After (gate, green):**
```
planned-status: 0 finished doc(s) still in design_docs/planned/
```
`docs/docs/roadmap/index.md` no longer lists "Fine-Tune Round 6: A 12B AILANG Model That Is Actually
Useful" as open v1.1.0 work, and the Round-7 design doc's Related-Documents link resolves into
`design_docs/archive/2026-12/`.

## Success Criteria

- [ ] `bash scripts/check_planned_status.sh` exits 0 (0 finished docs in planned/)
- [ ] `make check-planned-status` green in CI; the 20 downstream steps of the `checks` job run again
- [ ] `make test-check-planned-status` (gate self-test) green — the gate itself is untouched
- [ ] No broken relative links into or out of `design_docs/archive/2026-12/m-finetune-round6-useful-12b.md` (each row of the Link Inventory updated or verified unchanged)
- [ ] `docs/docs/roadmap/index.md` lists no Round-6 entry
- [ ] Diff contains no file outside `design_docs/`, `docs/docs/`, `changelogs/unreleased/`
- [ ] `make check-changelog` green
- [ ] Any evidence bundle published for this fix is assembled from explicitly named files only and passes `scripts/mission_evidence_secret_scan.sh` before publication (clean result required; no tool-output directories, no environment dumps)

## Testing Strategy

**Unit tests:** none new — no code changes. The gate's own self-test (`make test-check-planned-status`) must stay green.

**Integration tests:** the CI gate itself is the test: `make check-planned-status` red → green across the move.

**Manual verification:**
- Repo-wide grep for `m-finetune-round6-useful-12b` after the move: every remaining hit is either an updated link, a sanctioned name-only mention, or `.ailang/state/` tool state.
- Spot-check the moved file's line 128 link and one inbound link in a markdown renderer or link checker.

## Verification Log

| # | Claim | Verified by | Result |
|---|---|---|---|
| V1 | The local checker fails on exactly this doc | Ran `bash scripts/check_planned_status.sh` at HEAD `433529cd` | Confirmed: one FAIL line naming the Round-6 doc, count line "1 finished doc(s)", exit 1 |
| V2 | Gate semantics: superseded docs must move to `archive/<yyyy-mm>/`, roadmap is generated from `planned/` | Read `scripts/check_planned_status.sh` (rule + remediation text), `.github/workflows/ci.yml:579`, `make/docs.mk:147`, `docs/scripts/sync-design-docs.sh` (`generate_roadmap`) | Confirmed |
| V3 | Complete reference inventory (all inbound links) | `grep -rn "m-finetune-round6-useful-12b"` over `*.md/*.yml/*.yaml/*.json` repo-wide, plus `internal/ cmd/ tests/ goldens/ std/ examples/ bench/` | Confirmed: 7 markdown reference sites (Link Inventory) + name-only `notes` in both `prompts/versions.json` copies; no code/test fixture references the path |
| V4 | Archive-by-month convention exists and superseded docs keep a frozen body | `ls design_docs/archive/2026-11/`, read `design_docs/archive/2026-11/m-dashboard-minimal-surface.md` (superseded, links rewritten, body kept as record); changelog sweep entry in `changelogs/v0.32-current.md` | Confirmed |
| V5 | The supersede itself is ratified, so the move (not a status revert) is correct | `docs/docs/finetuning/decisions.md:47` (D-FT-25, "Mark + measured", 2026-12-01), round-7 doc line 3 "Approved by Mark 2026-12-01" | Confirmed |
| V6 | The public roadmap currently publishes Round 6 as open work | `docs/docs/roadmap/index.md:40` links the planned/ path | Confirmed |
| V7 | The committed roadmap is already stale beyond this doc — regeneration is safe and needed | `comm -3` of `ls design_docs/planned/v1_1_0/*.md` basenames vs the index entries: 8 files missing from the page (incl. `m-finetune-round7-ailang-12b.md`) | Confirmed |
| V8 | No other planned doc trips the gate (the fix cannot regress another doc's status) | The checker output names exactly one file; its loop covers all of `design_docs/planned/` | Confirmed |
| V9 | Line 128's `../../../docs/…` prefix survives the move unchanged | Both `planned/v1_1_0/` and `archive/2026-12/` are two directories below `design_docs/`, so three levels up is the repo root in both | Confirmed |

## Deferred Decisions

- The changelog fragment's exact filename date — agent may choose (any `2026-12-*` in `changelogs/unreleased/` style).
- Whether to regenerate the whole roadmap page (recommended, fixes the 8-doc drift of V7) or hand-edit just the two lines (minimal diff) — agent may choose, note the choice in the fragment.

## Non-Goals

**Not attempted in this fix:**
- Any edit to files under `internal/`, `cmd/`, or `tools/` — this is documentation-only by intake ruling. Eight `tools/finetune/*` files (`build_mid_prompt.py`, `build_mix5.py`, `gate6.py`, `pilot5_baseline.sh`, `round6/phase0_chain.sh`, `stdlib_reference.py`, `synth_compare.py`, `test_round6.py` — found by `grep -rl "design_docs/planned/v1_1_0/m-finetune-round6-useful-12b" tools/`) carry the old path in comment headers (V10 below); they become stale but harmless (plain text, no gate checks them). A comment-only sweep is a natural follow-up for the operator — it touches code files, so it is explicitly out of scope here.
- No coordinator commands, approvals, or merge activity — the operator keeps all of that.
- No change to the checker or its self-test (`scripts/check_planned_status.sh` is correct; the doc is wrong).
- No re-litigation of D-FT-25 or the Round-6 record — the moved file's body stays byte-frozen apart from the two link prefixes.

## Timeline

**Day 1** (~1 hour): Phase 1 move + link rewrites (30 min), Phase 2 changelog + gates (30 min).
**Total: under 1 day, no code.**

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Roadmap regeneration pulls in unrelated drift (V7), enlarging the diff | Med | Regeneration is the page's declared mechanism; the operator may instead hand-remove line 40 and add the Round-7 entry — both paths are in Deferred Decisions |
| A missed inbound link 404s publicly | Med | The Link Inventory is exhaustive (V3, repo-wide grep); re-grep after the move is a Phase 2 step |
| The move is mistaken for a content change and round-7 baselines get doubted | Low | `git mv` preserves history; the file body changes only in two link prefixes; changelog fragment states this explicitly |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No runtime change |
| A2: Replayability | 0 | No trace/contract change |
| A3: Effect Legibility | 0 | No effect changes |
| A4: Explicit Authority | 0 | No capability changes |
| A5: Bounded Verification | +1 | Restores a locally decidable gate (check-planned-status red → green, no infrastructure needed) |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | +1 | The generated roadmap stops misinforming machines (and humans) that superseded work is open |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | 0 | No resource changes |
| A10: Composability | 0 | Doc-file move only |
| A11: Structured Failure | 0 | No error handling changes |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +2** → **Decision: Move forward** ✅

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): the fix serves machine-readable truth (generated roadmap), not convenience

## Related Documents

- [m-finetune-round7-ailang-12b.md](./m-finetune-round7-ailang-12b.md) — the superseding Round 7 plan (D-FT-25); its Phase 0 checkbox is completed by this fix
- [m-eval-finetuning-data-pipeline.md](./m-eval-finetuning-data-pipeline.md) — parent of the moved doc (link inside it stays same-depth, unchanged)
- [sprint-plan-finetune-round7-ailang-12b.md](./sprint-plan-finetune-round7-ailang-12b.md) — sprint plan whose file list records the old path
- `scripts/check_planned_status.sh` + `make/docs.mk` — the gate and its make target (read-only reference)
- `docs/scripts/sync-design-docs.sh` — the roadmap generator

## References

- Gate rationale: `scripts/check_planned_status.sh` header (2026-11-30: 18 finished docs published as open)
- Precedent sweep: `changelogs/v0.32-current.md` "18 finished design docs … archive/2026-11/ when superseded"
- Ratification: `docs/docs/finetuning/decisions.md` D-FT-24 (Round 6 plan) and D-FT-25 (stop Round 6, launch Round 7)
- CI evidence: workflow run 46724974198 (first red, at `a177cb6f`), job `Check planned design-doc status`; run 46681097871 green before it
- [Design Axioms](/docs/references/axioms)

## Future Work

- A comment-only sweep of the 8 `tools/finetune/*` header paths to `design_docs/archive/2026-12/` (operator-gated; touches code files).
- The roadmap drift of V7 suggests the regeneration should itself be a CI gate ("generated page matches `design_docs/planned/`") — a separate, code-adjacent proposal, not part of this fix.

---

**Document created**: 2026-12-02
**Last updated**: 2026-12-02