# Fleet iteration 203 — independent judge

Evaluator `sonnet` via the Agent tool (`MISSION-ROLE: evaluator`), resolver `agent-tool sonnet declared:alias-pin`, foreground, read-only. 58,812 tok, 7 tool calls, ~40 s. Report reproduced below. The controller re-checked findings (b) and 2 first-hand: `tools/ci/release_required_checks.txt:25` lists `Build macos-latest` (comment at :19 cites Mark's 2026-11-10 ruling); the PR #2815 attempt-1 log has 0 `--- PASS` lines and `panic: test timed out after 11m0s`; both macOS FAIL logs carry `panic: test timed out after 15m0s`.

## Re-derived rows
I fetched each log with `gh api --allow-escape-sequences` and stripped ANSI.

| Job | My value | Controller's value | Match |
|---|---|---|---|
| 154054999389 (PR #2815 `test`, attempt 1) | `panic: test timed out after 11m0s`, `FAIL internal/pipeline 660.093s`. Log is 181 KB with 0 `--- PASS` lines, which fits a non-`-v` run that failed. | 660.093 s, FAIL | yes |
| 154180752803 (macOS leg, 72e8dd86a) | `panic: test timed out after 15m0s`, `FAIL internal/pipeline 903.742s`. Log is 5.85 MB with 26,843 `--- PASS`. | 903.742 s, FAIL (timeout) | yes |
| 154074617616 (dev `test`, fb15eacf2) | `ok internal/pipeline 607.095s`. Log is 167 KB with 6 `--- PASS`. | 607.095 s | yes |
| 154204730574 (dev `test`, d80232125) | 474.720 s. Log is 166 KB with 6 `--- PASS`. | 474.720 s | yes |
| 154204729933 (macOS leg, d80232125) | 871.686 s. Log is 5.9 MB with 27,151 `--- PASS`. | 871.686 s | yes |
| 154180753374 (macOS leg, 72e8dd86a) | 826.406 s. Log is 5.96 MB with 27,018 `--- PASS`. | 826.406 s | yes |

All six match. I did not re-derive the rest of the table, so the "13 of 16 macOS legs ≥89%" figure is unchecked.

## Structural checks
- (a) Confirmed. `.github/workflows/build.yml:102` runs `go test -v -timeout 900s …`. The Linux budget is `.github/workflows/ci.yml:202`, `-timeout 660s`.
- (b) A macOS Build failure blocks a release. `build.yml:144` `create-release-bundle` has `needs: build` and runs only on push to main or dev. In `release.yml`, every build job needs the `ci-gate` job, which reads the check-runs listed in `tools/ci/release_required_checks.txt`. That file lists `Build macos-latest` (line 24) as required, with a comment citing Mark's 2026-11-10 ruling that calls a flaky leg blocking "the intended trade". The gate requires every check-run under a listed name to be `success`, so one macOS timeout blocks the release until a re-run. macOS is not a merge gate: `test` is the required check on dev merges, and the macOS failures were on dev pushes, not PR heads.
- (c) D-FLEET-57 option A does not change the macOS budget. The row raises `ci.yml`'s `-timeout 660s` to 900s and cites only `ci.yml:202` and its comment. macOS is already at 900 s in `build.yml:102`, and that 900 s figure was the model for A. macOS legs reached 903.7 s and 900.7 s, so a 900 s Linux budget would match a ceiling macOS already breaches. Linux peaked at 660 s against its ceiling (PR #2815 attempt 1), so A buys headroom there and leaves macOS, which has none, untouched.

## Verdict
| Disposition | Probability |
|---|---|
| ADMIN-AMEND | 55% |
| ADMIN-EVIDENCE-ONLY | 25% |
| NEW-DECISION | 12% |
| NONE | 3% |
| Buildable pick | 5% |

Favoured: ADMIN-AMEND. Nothing is buildable: the ticket's levers (`ci.yml`, `build.yml`, `internal/pipeline/**`) are all outside Authority, and the draft-PR clause does not apply because no recommendation is code with an in-scope first step. The new evidence changes what Mark would be choosing: option A addresses the Linux job only, while a different required release gate is already failing (2 of 8 dev runs) and A cannot fix it. Even for macOS, a 900 s budget sits right at that leg's ceiling.

Strongest objection: the contract treats the ledger row as authoritative state and new IDs as append-only, so rewriting the recommendation on an OPEN row could read as moving a decision after it was posted. Answer: add a dated "Evidence update" sub-paragraph, keep A/B/C and the default exactly as filed, and label the recommendation change as revised so the original ask stays auditable. Gate 0 step 6 prohibits reusing IDs and inferring resolution; it does not prohibit amending an OPEN row, and both the ID and the options stay stable.

## Findings
1. NON-BLOCKING: the controller's structural claims (900 s macOS budget, the release gate, A not covering macOS) are correct on the files.
2. NON-BLOCKING: the attempt-1 log has 0 `--- PASS` lines. The controller's "6 `--- PASS`" control holds only for successful runs. Say the row is a failure log with no PASS lines so nobody reads it as an empty fetch; body size and the `panic: test timed out` line settle it.
3. NON-BLOCKING: D-FLEET-57 counts macOS at 901.5 s on #2813's head. The new record should say the macOS failures now include dev heads (72e8dd86a, fb15eacf2), where they red `Build macos-latest` and so the release gate. They do not block merge.
4. NON-BLOCKING: keep the original A/B/C as filed and add a revised recommendation: B regardless, because raising the Linux budget alone leaves macOS red; A only as a Linux stopgap. Name `build.yml:102` as a lever outside Authority.
5. NON-BLOCKING: both of iteration 202's late readings (PR #2815 attempt 1 at 660.093 s FAIL; the 607.095 s dev merge) are verified and can go on row 94.

Nothing BLOCKING.
