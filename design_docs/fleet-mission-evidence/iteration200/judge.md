# Judge, fleet iteration 200 (read-only; scratch in /tmp/fleet_i200_judge)

## Ticket 1: ci:process-descendants-limitation-probe
Verdict: RESOLVE under D-FLEET-46 = A, citing ecaa1c789. Confidence 92%.
Commands and results (my own, not the controller's files):
- `git merge-base --is-ancestor ecaa1c789 origin/dev` printed ANCESTOR (after `git fetch`).
- `git show ecaa1c789`: adds `root|Descendants that leave the process group|<reason>` to docs/limitation_probes/UNPROBED.txt
  and bumps the site summary row from "five" to "six". The row text is in docs/LIMITATIONS.md:57 (added by 561db7c68).
- Scratch copy of docs/ and scripts/ with LIMITS_ROOT, binary /tmp/fleet_i200/ailang:
  - HEAD: "17 probe(s), 0 failure(s)".
  - Mutation (only that UNPROBED line removed): "FAIL docs/LIMITATIONS.md: row 'Descendants that leave the process group' has no probe ... and no 'root|...' line in UNPROBED.txt"; "1 failure(s)".
  - This is the same failure the ticket quotes. The script's exit code printed blank because of my PIPESTATUS use under zsh. The FAIL/0-failure counts are the evidence.
- GitHub, independent re-fetch (`gh run list --workflow CI --branch dev`, then `actions/runs/<id>/jobs`, step "Check limitation probes"):
  - 4a1236144 (run 49747532093): failure.
  - 30e3d25dc (49748488821): failure.
  - ecaa1c789 (49752802869): success.
  - 9b24e42bc (49779829476): success.
  - Every other CI run on dev since ecaa1c789 failed on other jobs (test-windows at 9b24e42bc), not on this step.
- PR 2805: its changed file is only a design doc. Its red `checks` job (run 49533193142, created 12-15, last commit 11:49Z, before ecaa1c789) failed at step "Check limitation probes". That run is stale. The failure came from the base row 561db7c68 and clears when the PR is rebased on or re-run against a dev that has ecaa1c789. It does not contradict resolving, because the ticket's own repro is the missing UNPROBED line.
Strongest objection: ecaa1c789 is a bot commit on the release path ("Unblocks ... v1.0.2 release"), not a deliberate review of the reason. It classifies the row as unprobable ("needs an OS subprocess leaving its process group"). Yet a setsid probe is arguably writable, since `std/process` can spawn `sh -c 'setsid sleep & ...'`. The ticket asks to "restore coverage under the existing containment ruling", and an UNPROBED line is coverage by exemption, not a probe. I read this as non-blocking: the gate's contract explicitly allows reasoned UNPROBED entries, and the sibling policy rows use the same form. The missing live probe could be noted in the resolve comment.
Also non-blocking: PR 2805's CI is red until it is re-run. Say so in the resolution note so nobody reopens the ticket.
Is another commit the real fix? No. 561db7c68 caused it and ecaa1c789 is the only commit touching UNPROBED.txt in between (`git log -- docs/limitation_probes docs/LIMITATIONS.md`).
Blocking findings: none.

## Ticket 2: ci:pipeline-package-timeout
Verdict: PARK-OUT-OF-AUTHORITY (hand to V1 owner; no fleet fix). Confidence 80%.
Commands and results:
- Re-fetched the failing job log myself: `gh api --allow-escape-sequences .../actions/jobs/152509727286/logs`, ANSI stripped, 178609 bytes, matching the controller's fail_test.clean size.
  Known positive: "panic: test timed out after 11m0s" appears once, and `FAIL github.com/sunholo-data/ailang/internal/pipeline 660.070s`.
  The dump lists only TestNumericLiteral_ExpressionMode/literal_left_operand "(0s)" as running. Another goroutine is `[runnable]` in types.FuncBuilder.Build, i.e. actively computing.
- Goroutine dump, "gatedReader.Read ... [chan receive, 2 minutes]":
  - It is a leaked copier goroutine from capturePipelineStderrWith.
  - internal/pipeline/pipeline_stderr_capture_test.go:148 deliberately builds `newGatedReader()` with "gate stays closed forever; the wrapper parks on it and never reads".
  - The test passed minutes earlier, and no `--- FAIL` or earlier panic is in the log.
  - It implies slow package, not a hang. It is a benign intentional leak and not the cause. A test that had hung would have been listed under "running tests" with a long duration.
- Timing sample: /tmp/fleet_i200/pipeline_timing.txt, 26 runs. I spot-checked its run list against `gh run list` (same SHAs and timestamps).
  - Package time ranges 333s to 660s.
  - Four runs are at or above 90% of budget: 660 (b202dd7de), 615, 604, 636.
  - The same SHA family flips between 378s and 545s (02f0bdca5 at 379 against b202dd7de at 660, with one cmd/ailang-visible difference). That is runner variance, not a test regression.
  - Only b202dd7de timed out. Nothing has recurred since, with a max of 615s on 12-16.
- ci.yml lines 173-206: `go test -timeout 660s ./...` is inline in the workflow, with a "DERIVED, PROVISIONAL" budget comment. `tools/ci/headroom` reports drift.
- `grep` of make/test.mk shows no use of this step. Its timeouts are for the race, fuzz and eval targets only. CI does not call make for it.
Remedy surfaces: (a) raise the 660s budget in .github/workflows/ci.yml, which is REFUSED; (b) split or speed up internal/pipeline tests, which is REFUSED (internal/pipeline/**); (c) tools/ci/headroom, which is not in Authority. There is no in-scope fix. make/test.mk is irrelevant to this CI step.
Strongest objection: the ticket explicitly asks only to "investigate aggregate CI package timing ... before assigning any cause". That investigation is doable inside Authority (docs/**, design_docs/**). Parking without a written diagnosis wastes the finding. Recommended: park, but attach the timing table, the gatedReader analysis and the variance reading to the hand-off to V1 (or a docs note). Also, "not fixable" is certain, but "root cause = runner variance" is only suggested. The runner type and load were not measured, so mark the cause UNMEASURED and do not assert it. Do not weaken the test.
Blocking findings: none. Non-blocking: the controller's "4 of 25" is correct (it is 4 of 26 in the file).

## HD-2a policy class
Neither ticket is HD-2a (no routing, lane order, quota/ration thresholds or billing guard). Ticket 1 is a docs gate (UNPROBED exemption). Ticket 2 is a CI timeout budget, an operational limit and not a ration or billing threshold.

## Side note (non-blocking)
dev CI is red on most recent heads (9b24e42bc: test-windows failed at "Run Go test suite"). That is unrelated to both tickets, but anyone judging "green since ecaa1c789" should cite the specific step, not the overall run conclusion.
