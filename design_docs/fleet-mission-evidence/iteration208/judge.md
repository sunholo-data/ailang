# Fleet iteration 208: independent evaluator verdict

Measured 2026-12-18 22:05–22:24Z. I ran every command myself and did not take the controller's summaries on trust. Scratch was under /tmp/fleet208-judge (deleted afterwards).

## Item 1: row 95 `slow:pi-run-untracked-fingerprint:per-file-hash`. Verdict: RESOLVE (confidence 92%)

### Blocking findings
None.

### Verified
- **What landed is byte-identical to what the 207 judges passed.** `git diff --stat a01fe7a8d 6c999c282 -- <the 3 PR files>` produced empty output (rc 0). The blob IDs are the same at a01fe7a8d, 05561a244, 6c999c282 and origin/dev:
  `scripts/mission_pi_run.sh 2538bf1a8c24`, `scripts/test_mission_pi_run.sh 0eb6666340c2`, changelog `048cf6265295`. The squash 6c999c282 touches only those 3 files (191+/14−, the same as `a25c7fc99~1..a01fe7a8d`). `git merge-base --is-ancestor 6c999c282 origin/dev` succeeds, and origin/dev is 6c999c282.
- **All 6 required checks were green on the merged head.** `gh api .../branches/dev/protection/required_status_checks` returns `[test, lint, build, docs-gate, checks, race-core]` with `strict:false`. The check-runs on 05561a244 are all `success`: test (22:05:39Z), lint, build, docs-gate, checks and race-core. PR #2829 shows `merged_at 22:05:43Z`, `merge_commit_sha 6c999c282…`, `head 05561a244…`. The timeline shows `auto_squash_enabled 19:29:18Z` by the shared account, `head_ref_force_pushed 21:43:40Z`, then `merged 22:05:43Z`.
- **Dev CI on the merge SHA itself, read after the merge:** test, lint, build, checks and race-core are all `success` on 6c999c282 (test finished about 22:20Z, `internal/pipeline 374.775s`). `launchd drivers (bash 3.2)` was still `queued` there. It did pass on the PR head 05561a244.
- **The red on 42d2cbe37 is not attributable to the PR.** I ran `gh api --allow-escape-sequences .../jobs/155391337486/logs`, stripped ANSI, and got a 191,300-byte body. That job has three failures, not only the timeout:
  - `FAIL internal/pipeline 660.083s` (`panic: test timed out after 11m0s`, which is the pre-#2822 budget);
  - `--- FAIL: TestStringAxioms_AlgebraicAndPointwiseVerify`: "status skipped … (solver timeout), want inconclusive", a Z3 timing flake;
  - `--- FAIL: TestIsolationEnvAndWriteAudit`: "child env lacks HOME=…".

  42d2cbe37 is a merge of a01fe7a8d with dev 99f02c011. The dev parent's own test job, 155390988454 (166 KB), passed with pipeline at 629.785 s (95%), smt ok and downstream ok. The PR changes only bash under `scripts/`; `grep -rl mission_pi_run tools/downstream internal/smt internal/pipeline` finds nothing. The same PR blobs then went green on 05561a244, including both of those packages.
- **The suite passes, and it pins the fix.** I ran `/bin/bash scripts/test_mission_pi_run.sh` in a `git archive 6c999c282 scripts tools/launchd tools/pi-extensions` scratch copy: rc 0, `passed=56 failed=0`, matching the controller's log. Mutation check: I swapped in `6c999c282~1:scripts/mission_pi_run.sh` and got rc 1, `passed=52 failed=4`:
  - "200 files -> 201 hash-object processes (want <= 3)"
  - "mixed tree -> 58 (want 9)"
  - "subdirectory: 51"
  - "whole run: 402 hash-object processes (want <= 6)"

  So the suite catches the regression.
- **`make test-launchd-drivers` at 05561a244:** the controller's log ends `run-suites: all 67 suites passed`. Independently, the CI check `launchd drivers (bash 3.2)` passed on 05561a244 (21:58:15Z).
- **Done-gate (charter line 162):**
  - (1) The edited surface is the one that runs. Roles invoke `/bin/bash "$MISSION_DRIVER_ROOT/scripts/mission_pi_run.sh"` (gate-3-route.md:448), so the pinned copy is what executes.
  - (2) Reach is confirmed: the fix is on origin/dev.
  - (3) Healthy and degraded dry runs: both rc 0 under triage with `AILANG_DRIVER_PINNED` = 6c999c282. I checked that triage is loaded (`dev.ailang.mission-triage`), idle (no `mission-triage.pid`) and armed (no `mission-triage.disabled`).
  - (4) The suites are green.
  - (5) Not shown; see below.

### Non-blocking findings
1. **The dry runs prove driver health, not the change.** `MISSION_DRY_RUN=1` exits at mission-control.sh:2186 before any role runs, and lane probes go through lane-probe.sh. `worktree_fingerprint` is never executed by either dry run. The only evidence for the changed code path is the 56-arm suite (strong, mutation-checked) plus CI. The record should say so.
2. **The degraded arm did not degrade anything distinct.** `MISSION_EXECUTOR_MODEL=codex:bogus` was refused by quota admission ("codex model 'bogus' unusable: quota-limited") because the codex bucket was already blocked in the healthy run. The bogus-model probe path was therefore never reached, and the degraded run took the same codepath as the healthy one. The pi 10 s timeout did exercise a different branch (probe timeout rather than 429).
3. **The done-gate ran after the fix reached every loop.** Auto-merge (armed at 19:29:18Z, outside any fleet fire) merged at 22:05:43Z. The dry runs ran about 22:09Z. The force-push at 21:43:40Z went into a PR whose auto-merge was already armed, so the merge decision was effectively taken by the push, not by an explicit controller step after the gate. The outcome is benign (byte-identical to the judged code, required checks green), but the log should record it. It should also flag that pushing to a PR with auto-merge armed skips the done-gate-before-reach ordering.
4. **The merged tree was never CI-tested as a whole before the merge.** `strict:false` let the squash land on 7ad270fe0, which carries two finetune commits that 05561a244 lacks (`git diff --stat 05561a244 6c999c282` shows only `tools/finetune/*`). There is no interaction with the PR, and post-merge dev CI on 6c999c282 is green.
5. **Clause (5), "nothing reloaded mid-iteration", has no artifact.** It is UNMEASURED.
6. **The Windows failures are pre-existing.** `Build windows-latest` and `test-windows` failed on 05561a244. They are not required, and the same two also fail on the dev base d3cf6637d.

## Item 2: row 94 `ci:pipeline-package-timeout`. Verdict: RESOLVE under D-FLEET-46 = A, keep D-FLEET-57 OPEN (confidence 78%)

### Blocking findings
None. One correction to the evidence must be made first: see finding 1 below.

### Verified
- **The fix is on HEAD.** `git merge-base --is-ancestor 566298a73 origin/dev` succeeds. `git grep` at origin/dev finds `ci.yml:205 go test -timeout 900s ./...` and `build.yml:102 go test -v -timeout 1200s`. Since 566298a73, the only change to either workflow is `GOAMD64: v1` on the build step (d3cf6637d). PR #2822 merged 19:37:09Z → 566298a73.
- **#2822 is in the class D-FLEET-46 covers.** It is a merged fix the fleet did not build: branch `fix/v1.1.0-wave5-bugfixes`, a v1.1.0 wave batch, not a `fleet/*` PR. It has 0 GitHub reviews, but so do the precedents D-FLEET-46 was ruled on (#2343, #2347, #2348 and #2349 all return `reviews=0`), so "reviewed" is not GitHub-review-gated in practice. Row 93 set the precedent of resolving a bot-path fix under A.
- **Linux re-measured.** These are the `HEADROOM:` lines from my own job-log fetches, all against a 900 s budget:

  | Head | Job | Log size | `internal/pipeline` |
  |---|---|---|---|
  | 566298a73 | 155405414113 | 164 KB | 397.246 s (44%) |
  | 9387347de | 155426634733 | 164 KB | 550.186 s (61%) |
  | 707e55488 | 155433666761 | 165 KB | 618.333 s (69%) |
  | d3cf6637d | 155441050423 | 163 KB | 371.239 s (41%) |
  | 6c999c282 (new; merge SHA) | 155493433641 | 164 KB | 374.775 s (42%) |
  | 05561a244 (PR head) | 155481097067 | 161 KB | 586.186 s (65%) |

  These match the controller's table exactly.
- **macOS has now been measured; the controller's "UNMEASURED" is stale.** Two post-fix readings under `-timeout 1200s`:
  - dev 566298a73, job 155405413888 (5.99 MB): `ok internal/pipeline 608.865s` (51%);
  - PR head 05561a244, job 155481097425 (6.0 MB): `ok internal/pipeline 639.342s` (53%).

  The pre-fix peak of 903.7 s is 75% of the new budget.

### Findings
1. **(Must fix before resolving.)** row94-recheck.md says the macOS half is "covered by arithmetic only, because no reading exists". Two readings now exist (608.9 s and 639.3 s). Update the evidence so the resolution cites them rather than arithmetic.
2. **The ticket's repro is covered by moving the budget; the package did not get faster.** Post-fix Linux runs take 371–618 s, the same distribution as before. The controller states this honestly. Residual risk: iteration 204 measured 1.49x same-tree variance (413.8 s and 614.6 s on one tree), and 618 s × 1.49 ≈ 921 s, which is over 900 s. A Linux recurrence is therefore plausible, not ruled out. The resolution text should say "headroom restored by budget; cause (variance vs growth) unmeasured; recurrence refiles".
3. **D-FLEET-57 should stay OPEN.**
   - The unattended loop may not resolve a ledger row on its own behalf.
   - The row's revised recommendation is B (cut or shard `internal/pipeline`), which nobody has done.
   - #2822 applied A plus a `build.yml` bump that the row did not offer.

   Record an evidence update (A-equivalent landed via #2822 → 566298a73; B still open) rather than a resolution.
4. **race-core red on 566298a73 is unrelated.** It is `curl: (7) Failed to connect to github.com` in `install_z3.sh` (exit 7), an infrastructure flake.

## Anything the controller got wrong or overclaimed
- It described 42d2cbe37's red as a failed `test` job. There were three distinct failures: the pipeline timeout, a Z3 solver flake and the downstream HOME-env test. None is the PR's fault, but the record should list all three, not imply the timeout alone.
- It presented "done-gate dry runs" as part of the gate. They cannot exercise the changed file, and the degraded arm degraded nothing distinct (findings 1 and 2 under row 95).
- The macOS half was "UNMEASURED" when written but is measured now; correct it before resolving.
- The order "rebase → poll → found merged" hides that the force-push went into an armed auto-merge. Say plainly that the merge was not a controller decision taken after the done-gate.

OVERALL: PASS 86

Strongest objection: row 94 closes on a budget increase whose cause is still unmeasured. The worst post-fix Linux run is 69%, and the measured same-tree runner variance (1.49x) projects past 900 s. Resolving tells the filing mission (triage) "fixed" when only headroom moved. This is acceptable only if the resolution says so explicitly and D-FLEET-57 stays OPEN with B as the real fix.
