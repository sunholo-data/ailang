# M-LET-CHAIN-EQUATION-BODY-PLANNED-STATUS-CORRECTION: move the finished let-chain doc from planned/ to implemented/ to clear dev's red planned-status gate

**Status**: Planned — documentation-only CI-gate correction. Deliberately concise: this doc
records the smallest landing placement for work that already shipped; it proposes no new
subsystem and no semantics. Design triage iteration 74.
**Target**: v1.0.0 (rc.5 documentation hygiene)
**Priority**: P1 — dev's `checks` context is red on every PR that targets it
**Estimated**: one `git mv` + 3 edited link lines in the moved doc + 1 line in the unreleased changelog
**Dependencies**: none. The subject doc's status edit (commit `21c8d5d83`, rc.5) is truthful; only its placement is wrong.
**Created**: 2026-12-04, from scheduled triage iteration 74 (first failing checks run `47176220991`, job `144502688837`)
**Routing lane**: documentation-only (`design_docs/**` + `changelogs/unreleased/`)

---

## Problem

At origin/dev `b4b924f8`, CI's "Check planned design-doc status" step
(`make check-planned-status` → [scripts/check_planned_status.sh](../../../scripts/check_planned_status.sh)) fails on
`design_docs/planned/v1_0_0/m-let-chain-equation-body.md:3`. Commit `21c8d5d83` changed that line to say
the feature is Implemented on dev for rc.5 (option A) while the file remains under `planned/`. The gate
flags it because the line is an unambiguous terminal status within the doc's first 20 lines and carries
no qualifier in its first 60 characters. First observed failing run: `47176220991` (job `144502688837`);
the previous observed checks run lacked this error. The pinned checkout's own run of the script
(`47206034797`, job `144610329450`) independently reports one finished doc in `planned/` — reproduced
locally at the pinned HEAD (V1).

Why the gate exists (from its header and [make/docs.mk](../../../make/docs.mk) line 145): the public
roadmap, `docs/docs/roadmap/index.md`, is generated from `design_docs/planned/`, so a finished doc left
there is published as **open work**. That is exactly what is happening: the let-chain fix is done, but
the roadmap lane shows it as pending v1.0.0.

## Why move, not revert the status

Reverting line 3 to `Planned` would clear the gate while re-publishing finished work as open — the precise
failure mode the gate was written to prevent (its header cites the 2026-11-30 case where 18 finished docs
sat in `planned/` and made a fixed verifier bug look open). The status edit is **truthful** (V2):

- The subject doc's own V17 row records option A implemented and measured: continuation in
  `internal/parser/parser_func.go` (`isDanglingLet`, `peekIsTopLevelDeclStart`), tests in
  `internal/parser/let_chain_equation_body_test.go`, example `examples/let_chain_equation_body.ail`
  (listed `status: working` in `examples/manifest.json:8-11`).
- The shipped code carries the `PAR_LET_NEEDS_IN` report at `internal/parser/parser_func.go:539`
  (referenced by tag only in comments at :523 and :564 — no path to update).
- The unreleased changelog entry `changelogs/unreleased/2026-12-03-let-chain-equation-body.md` documents
  the shipped behavior for rc.5.

So the doc belongs in `implemented/`. `design_docs/archive/` is ruled out: that home is for **superseded**
docs (the Round 6 / D-FLEET-52 precedent — `design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md`,
archived by attended commit `a66b85410` into `design_docs/archive/2026-12/`, clearing that red; recorded in
`design_docs/fleet-mission.md:206`). This doc shipped; it was not superseded. The gate's own failure
message names the same rule: `git mv` it to `design_docs/implemented/<version>/` (archive only if
superseded), or fix the status if work remains. Work does not remain, so it moves.

Precedent leaves exactly one acceptable remedy, so this is a placement correction, not an open design
decision; no quorum is needed (docs-only, no semantics, no public surface, single remedy — the
design-quorum trigger conditions do not fire).

## The correction (exact, smallest)

1. **Move** — `git mv design_docs/planned/v1_0_0/m-let-chain-equation-body.md
   design_docs/implemented/v1_0_0/m-let-chain-equation-body.md`. The target directory already exists and
   holds 32 v1.0.0 implemented docs. `git mv` preserves history; the status line needs **no** rewrite —
   the gate scans `planned/` only, and a terminal status is the expected form in `implemented/`.
   (Optional, not required by the gate: normalize line 3 to the house form used by siblings such as
   `m-effect-row-var-unification.md` — "Implemented (v1.0.0)".)
2. **Fix the 2 outbound links that break** in the moved doc (verified by resolving every link from the
   target directory, V3/V4):
   - Line 8 (`Created`) and line 270 (`Related Documents`): `(m-v1-benchmark-baseline-curation.md)` →
     `(../../planned/v1_0_0/m-v1-benchmark-baseline-curation.md)` — that doc stays planned.
   - Line 269 (`Related Documents`): `(../v0_30_0/m-parser-block-let-separator.md)` →
     `(../../planned/v0_30_0/m-parser-block-let-separator.md)` — that doc is parked in `planned/v0_30_0/`.
   - Lines 7 and 268 (`../../implemented/v0_30_0/m-syntax-ai-forgiving.md`) resolve identically from the
     new depth — **unchanged**.
3. **Fix the single inbound path reference**: `changelogs/unreleased/2026-12-03-let-chain-equation-body.md:18`
   cites the doc at its `planned/` path — update to `design_docs/implemented/v1_0_0/m-let-chain-equation-body.md`.
4. **Nothing else.** Repo-wide search for the doc basename and its `M-LET-CHAIN-EQUATION-BODY` tag finds
   only tag mentions with no path (V5): `internal/parser/parser_func.go:523,564`, the test file name, and
   `examples/manifest.json:11`. `design_docs/planned/v1_0_0/ROADMAP.md` does not list the doc. The
   generated roadmap self-corrects once the doc leaves `planned/` (V6) — no manual roadmap edit.

Post-landing checks for the owner: `bash scripts/check_planned_status.sh` → "0 finished doc(s)" (V7
simulated: exit 0); `make check-planned-status test-check-planned-status check-changelog`; and
`grep -rn "planned/v1_0_0/m-let-chain-equation-body" design_docs/ changelogs/ docs/` → empty.

## Out of scope

- Any status-line rewrite beyond what the gate needs, and any implementation report section — the subject
  doc's V17 row already is one.
- The independent Staticcheck failure, tracked by PR 2633.
- Planner/executor dispatch, approval and merge — all stay in the operator's control; this doc is the
  record the owner approves against.

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | The gate is red at the pinned HEAD on exactly this doc | `bash scripts/check_planned_status.sh` at `b4b924f8` | FAIL on `design_docs/planned/v1_0_0/m-let-chain-equation-body.md`, "1 finished doc(s) still in design_docs/planned/", exit 1 — matches the first failing job and the pinned checkout's independent report |
| V2 | The status edit is truthful: option A shipped on dev | doc's own V17 row (line 241); `grep -rn "PAR_LET_NEEDS_IN" internal/` → `internal/parser/parser_func.go:539`; `internal/parser/let_chain_equation_body_test.go` (asserts the diagnostic); `examples/let_chain_equation_body.ail` + `examples/manifest.json:8-11` (`"status": "working"`); `changelogs/unreleased/2026-12-03-let-chain-equation-body.md` | Confirmed: code, tests, example and unreleased changelog entry all present |
| V3 | Every markdown link in the doc, resolved from the target directory `implemented/v1_0_0/` | enumerated all 4 link occurrences (3 unique targets); scratch copy of the doc in a skeleton `design_docs/implemented/v1_0_0/` with the referenced trees | `../../implemented/v0_30_0/m-syntax-ai-forgiving.md` OK as-is; `../v0_30_0/m-parser-block-let-separator.md` and `m-v1-benchmark-baseline-curation.md` BROKEN as-is; both resolve OK after the proposed line-8/-269/-270 edits |
| V4 | The doc's link set is exactly 3 unique targets | `grep -o "([^)]*\.md[^)]*)"` over the doc, `sort -u` | 3 unique: `m-syntax-ai-forgiving.md` (impl. v0_30_0), `m-parser-block-let-separator.md` (planned v0_30_0), `m-v1-benchmark-baseline-curation.md` (planned v1_0_0) |
| V5 | No other inbound path references exist | repo-wide `grep` for `let-chain-equation-body` / `LET-CHAIN-EQUATION` across all files, excluding the doc, its changelog and its test file | Only tag mentions without paths: `internal/parser/parser_func.go:523,564`, `examples/manifest.json:11`. The one path reference is the changelog line 18 (covered by step 3) |
| V6 | The roadmap needs no manual edit | `docs/docs/roadmap/index.md` header ("automatically generated from design_docs/planned/") and `make/docs.mk:145` comment | Confirmed: leaving `planned/` removes it from the generated open-work list; the checked-in index carries no link to this doc |
| V7 | The move alone clears the gate | scratch copy of the whole `design_docs/` tree, file moved planned→implemented, `bash scripts/check_planned_status.sh <scratch>` | "planned-status: 0 finished doc(s)", exit 0 |
| V8 | No correction landed before this record | `git fetch origin dev` (2026-12-04); `git log origin/dev -1` | origin/dev still at `b4b924f8` — no earlier fix to cite |

## Related Documents

- `design_docs/planned/v1_0_0/m-let-chain-equation-body.md` — the subject doc (target after approval:
  `design_docs/implemented/v1_0_0/m-let-chain-equation-body.md`)
- [scripts/check_planned_status.sh](../../../scripts/check_planned_status.sh) — the gate and its Fix rule
- `design_docs/fleet-mission.md` (D-FLEET-52 row, line 206) — the Round 6 planned-status precedent:
  superseded doc → `archive/2026-12/` in `a66b85410`; implemented doc → `implemented/`, as here
