# Fleet 213 — independent judge: `ci:sonar-new-code-coverage-dev`

Judge: MISSION-ROLE evaluator, read-only at origin/dev `5fade6d04`, 2026-12-21 ~13:15–13:40Z. Scratch: `/tmp/fleet213/judge/`.
None of the executor's profiles or scripts were reused. Coverage was re-run with `-covermode=count` (CI and the executor used `set`), a different package set, and my own awk union (`percov.awk`).

## Per-claim verdicts

### V1. Ingestion worked: CONFIRMED (first-party, stronger than the cited evidence)
- The cited evidence was inferential. The controller's §2 uses overall coverage history, which no longer includes the 801fd4265 and e0c33572a analyses because SonarCloud housekeeping removed them. The executor says it "did not fetch [the check-run] myself".
- My own measurement used the CI `test` job logs for the red commits. `gh api --allow-escape-sequences repos/sunholo-data/ailang/actions/jobs/<id>/logs` for run 50682395726 (801fd4265, job 156390747565) and run 50686588830 (e0c33572a, job 156403958326) shows:
  - `Sonar projectVersion: v1.1.0`
  - `INFO Load coverage report from '.../coverage/coverage.out'`
  - `ok .../internal/ast coverage: 35.3% of statements`
  - `ANALYSIS SUCCESSFUL` and `EXECUTION SUCCESS`
- The Go Cover sensor ignored 54 and 55 files. All of them are under `tools/` or `serveapi/`, which are outside the project, and none are under `internal/`.
- File-level match on dev now (`api/measures/component_tree?branch=dev&q=test_body`):

  | file | Sonar | my per-package profile |
  |---|---|---|
  | `test_body_fold.go` | 97.5% | 96.5% |
  | `test_body_nested.go` | 73.3% | 74.9% |
  | `test_body_hygiene.go` | 0.0% (220/220 uncovered) | 0/203 |

  Sonar is reading the per-package profile.
- Caveat on "every": the b32c99c46 scanner also loaded the coverage and uploaded successfully (job 156402697967). The server-side task was then cancelled at 22:24:22, 5 s after e0c33572a's analysis completed. That is a SonarCloud queue cancel, not a coverage-ingestion failure. b32c99c46 is an ancestor of e0c33572a, so e0c33572a's analysis covers it.

### V2. The reds were real uncovered new code: CONFIRMED
- `project_analyses/search`: the v1.1.0 window baseline is `154bc3aa5` (12-19 12:24, `VERSION v1.0.2`). The current period is `previous_version`, date 2026-12-20T23:45:50, parameter v1.1.0.
- PR #2855: `new_coverage` 68.585%, 322 uncovered of 1,025 new lines. `component_tree`: 29 files, uncovered sum 322, with `internal/ast/test_body_hygiene.go` at 220/220. PR #2856: 83.08%, 56 of 331.
- The arithmetic holds:
  - The check-run on 23c95727c (the commit before the merge) reads 80.5%. Solving 0.805·N + 703 = 0.778·(N + 1,025) gives N ≈ 3,500 lines already in the window (rounding range 3,355–3,652).
  - Adding Wave 8 alone predicts 78.2% at e0c33572a; the observed value is 78.3%.
  - Net `lines_to_cover` growth over the window is +4,638, against about 4,854 predicted new lines. That is consistent.
- Counterfactual: covering only the 220 hygiene lines would have put 801fd4265 at about 82.7% (green). So the file is the decisive cause by itself.
- Nuance: `git show 801fd4265 -- internal/testing/body_hygiene.go` shows the hygiene logic was moved out of `internal/testing` into `internal/ast` and extended, from about 45 lines to 409. Its tests stayed in `internal/testing`.
- Omission (non-blocking): `4d26ca1c8`, the v1.2.0 release commit, was a third red at 78.3% (check-run 23:49:06Z). It was analysed as v1.1.0 because CI checked out the commit before the tag was pushed at 23:32:30Z.

### V3. Exercised only cross-package; CI is per-package: CONFIRMED
- `go test -count=1 -covermode=count -coverprofile=pkg.out ./internal/ast/` (rc 0, 35.3%) gives `test_body_hygiene.go` **0/203**.
- `go test -covermode=count -coverpkg=./internal/ast,./internal/effects ./internal/ast/ ./internal/testing/ ./internal/elaborate/ ./internal/effects/` gives `test_body_hygiene.go` **121/203 = 59.6%**. This exactly reproduces the executor's figure with a different mode and package set.
  - rc 1: a test in the `internal/effects` package failed locally (a "control … fixture broken" message from `process_confined_ceiling_test.go`, an environmental failure). The profile was still written.
- Positive controls from the same per-package profile: `test_body_fold.go` 55/57, `test_body_nested.go` 194/259, `print.go` 67/231.
- Negative control: `go test -run '^XXX_NONE$' -coverprofile=none.out ./internal/ast/` reads `test_body_fold.go` 0/57 and the whole package 0.0%. The instrument reads zero when nothing runs and positive when tests run, so the 0/203 is real.
- CI path:
  - `ci.yml:205` runs `go test -timeout 900s ./... -coverprofile=coverage/raw.out -covermode=set` with no `-coverpkg`.
  - `make/coverage.mk` `coverage-from-profile` only filters packages.
  - `sonar-project.properties:38` sets `reportPaths=coverage/coverage.out`.
- Callers: `internal/elaborate/check_bodies.go:123` and `:204`, and `internal/testing/body_hygiene.go:109`. There are no `internal/ast/*_test.go` references.

### V4. The green is the window reset, not a fix: CONFIRMED
- `git log --oneline 801fd4265..5fade6d04 -- internal/ast/` is empty. `git log -- internal/ast/test_body_hygiene.go` shows only 801fd4265.
- The `d59fb4db2` check-run reads "Quality Gate passed, **0.0% Coverage on New Code**". It is the first analysis with projectVersion v1.2.0 (`project_analyses`). Only about 3 small commits follow the 4d26ca1c8 baseline, so this is an empty window where Sonar's small-changeset rule skips the coverage condition. It is not a coverage improvement.
- Alternatives ruled out:
  - The gate did not change. `qualitygates/project_status?branch=dev` still has `new_coverage LT 80`, actual 84.4, gate "Sonar way".
  - The file did not change and is still 0.0% (220/220) on dev.

### V5. Resolve under D-FLEET-53 = A and route to the "owning V1 lane": PARTLY CONFIRMED
- The shape is covered:
  - D-FLEET-53 (ledger line 253) names its sibling `ci:sonar-new-code-coverage-agy` (row 79) by name. That case was explicitly "the ticket's condition going away rather than a fix" through a window roll. A covers "any later ticket of the same shape".
  - A first-party live measurement of the repro exists: the dev gate is OK at 84.4%.
  - `ailang mission ticket open --json` shows this is the only open ticket. Its body asks to "establish whether report ingestion or actual missing tests explain this gap, and route any product test gaps to the owning team."
- The "route" half is not met as proposed. "The owning V1 lane" is the V1 mission (`dev.ailang.mission-control`), and `~/.ailang/state/mission-control.disabled` has kept it disabled since 2026-09-14 ("Do NOT release without Mark's say-so"). The charter itself records this at D-FLEET-17 and D-FLEET-57. Routing there would be a dead letter.
- `gh issue list --search test_body_hygiene` finds no issue.
- PR #2855 was attended release work on the shared bot account (branch `fix/v1.2.0-wave7-p3-stdlib`), so the live owner is the attended V1.x release work, which means Mark.

## Findings
1. **BLOCKING (for the resolution as worded; easy to fix):** V5 routes the product test gap to a disabled owner. The file is now old code for Sonar, so it will never trip the gate again. The routed artifact is therefore the only thing that keeps the gap visible, and sending it to a disabled lane is a silent drop.
   - Fix: before resolving, route to a live owner. Use a GitHub issue on sunholo-data/ailang or Mark's attended queue, following the row 79 precedent of "owner: the attended … work". Cite the issue or message id in `--resolution`.
2. **NON-BLOCKING:** The ingestion proof cited by the controller and executor did not actually cover the two red analyses. The executor did not fetch the check-run, and the history no longer contains those analyses. The CI job logs above are the first-party proof and should be cited in the record.
3. **NON-BLOCKING:** The routed ask should state the three numbers that the measurement scope produces:
   - 0/203 in-package, which is what Sonar counts.
   - 121/203 cross-package. With that coverage the 801fd4265 window would have read about 80.7% (green).
   - 82 statements untested anywhere. These are the genuine test gap.

   That separates "add in-package tests" from "the profile scope is per-package". Changing CI to `-coverpkg` is outside fleet Authority (CI workflows) and is a policy question; do not propose it as a fleet fix.
4. **NON-BLOCKING:** The red at `4d26ca1c8` (78.3%) is missing from the controller's §1 table. It is the same cause and does not change the verdict.
5. **NON-BLOCKING:** Secondary files from #2855 (`internal/effects/ai_host_encode.go` 20/94 at PR time, now 81.9% on dev; `ai_stub_fixtures.go` 11/11; `test_body_nested.go` 9/12; `types/ambiguous_ctor_cause.go` 8/11) are also language core (`internal/{effects,ast,types}`). They are correctly out of fleet Authority, but they are minor and not decisive.

## Score: 84 / 100
Every measurable claim (V1–V4) held under independent re-measurement with controls. The arithmetic closes to within 0.1 pp. The ingestion question is now settled first-party. The deduction is for completeness: the routing half of the ticket names a disabled owner, and the ingestion proof as cited was second-hand.

## RESOLVE confidence: 75%
Resolving under D-FLEET-53 = A is correct in shape: the row 79 sibling is named in the ruling. Confidence rises to about 90% if the resolution cites a routed artifact delivered to a live owner, not the disabled V1 lane.

## Strongest objection
The gate went green only because the code aged out of Sonar's window. Resolving therefore leaves the 0%-covered language-core file permanently invisible to the gate, and the proposed hand-off to "the owning V1 lane" goes to a mission that has been disabled since 2026-09-14. As worded, the resolution would quietly drop the one part of the ticket that still needs action.

---

## Round 2 (re-judge of finding 1 only)

Checked first-party with `gh issue view 2867 --repo sunholo-data/ailang --json ...` (saved to `/tmp/fleet213/judge/issue2867.json`):
- #2867 is **OPEN**. It was created 2026-12-21T12:21:08Z by `sunholo-voight-kampff`, with title "internal/ast/test_body_hygiene.go has 0% in-package test coverage (cleared from Sonar's new-code gate by the v1.2.0 window roll, not by tests)".
- Compared with `/tmp/fleet213/issue_body.md`, the posted body is the local file apart from one trailing line.

### Finding 1: CLOSED
- The hand-off no longer goes to the disabled V1 inbox. It is now a public issue on the product repo, where `github-issue-triage` and the repo owner will see it.
- The issue does what the ticket's "route product test gaps to the owning team" clause asks:
  - names the file and PR (#2855, `801fd4265`);
  - states that the gate cleared because of the window roll, not because of tests;
  - gives all three scope numbers (0/203, 121/203, 82 untested anywhere);
  - names the functions to test and gives a concrete fix (in-package tests);
  - lists the smaller residue;
  - states the ingestion proof from the CI job logs;
  - explicitly does not propose `-coverpkg`.
- Finding 2 and finding 3 are also addressed in the issue text. Finding 4 is deferred to the record, as stated.

### New findings
- **N1, NON-BLOCKING:** The issue's evidence link `design_docs/fleet-mission-evidence/iteration213/` is **not on origin/dev yet**. `git ls-tree origin/dev -- design_docs/fleet-mission-evidence/iteration213/` returned nothing, and origin/dev is still `5fade6d04`; the directory is untracked in the pin checkout. Under D-FLEET-53 the `--sha` must be the origin/dev commit that records the measurement. So: push the record commit, and confirm it with `git ls-tree`, **before** running `ailang mission ticket resolve`. Otherwise both the `--sha` and the issue's evidence link point at nothing.
- **N2, NON-BLOCKING:** #2867 has no assignee and no labels, so routing depends on issue triage noticing it. That is acceptable for a non-required check with no live V1 owner. An assignee or a `testing`/`coverage` label would make it harder to lose.
- **N3, NIT:** `ai_host_encode.go` "20/94 uncovered" is the figure at PR time. Dev now reads 17/94 (81.9%). The rest of the issue matches my measurements.

### Updated score: 90 / 100
V1–V4 were already confirmed. V5's routing half is now delivered to a live, public owner channel. The remaining deductions are the record commit not yet on origin/dev and the unassigned issue.

### Updated RESOLVE confidence: 90%
The confidence assumes the resolve runs **after** the record commit is on origin/dev and is cited as `--sha`, together with #2867 and the statement that no code fix exists. If the resolve were run before that push, I would drop it to about 60%.

### Strongest objection (round 2)
The resolution's own `--sha` and the issue's evidence link both point at an evidence directory that is not yet on origin/dev, so the record must land before the ticket is closed.
