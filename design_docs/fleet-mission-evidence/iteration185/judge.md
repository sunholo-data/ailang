# Fleet iteration 185 pick judge (read-only)

Verified at origin/dev aef7201ef, 2026-12-09.

## Facts re-verified
- PR #2689: OPEN, mergeStateStatus BLOCKED, head 0c2351deeafd. Every check passes except `lint`.
- Dev `CI` run at aef7201ef: `lint` failure, and SonarCloud failure (not required). `checks` is green.
- Lint log has one error: `##[error]internal/executor/pi/args.go:103:32: use of os.Getenv forbidden ... (forbidigo)`. Line 103 reads `AILANG_PI_EXTRA_EXT`. `git log` shows the file was last touched by attended ac80fdb45.
- `internal/executor/pi/**` is not on the Authority allowlist, so the pre-push guard refuses it. No open PR fixes it (the only hit, #2654, is unrelated).
- M-MISSION-WORKTREE-SLOTS is still `in_progress`.
- Open decision rows: D-FLEET-44, 45, 52, 53 (all four are OPEN).

## Q1. The 13 tickets (none workable this fire)
1. `reporting:daneel-reports-not-declared-triage` (row 24): the ticket's own fix is prod config (outside scope). Resolving needs D-FLEET-53 (OPEN, default B).
2. `skill:idle-record-barred-on-degraded-no-pick-fire`: gated on D-FLEET-45 (OPEN, default B).
3. `messaging:pubsub-notify-wrong-project` (row 18): rig ADC fix was attended. Resolving with no commit needs D-FLEET-53.
4. `crash:sprint-executor:sigbus-ram-tmp-full-make-test`: remaining asks are scratch volume and failed-execution marking, which are coordinator code and parked on D-FLEET-23.
5. `coordinator:cloud-lane-capped-by-local-worktree-limit`: coordinator code, outside Authority.
6. `executor:codex-credential-lease-collision-fails-concurrent-dispatch`: row 54, coordinator code. Iteration 165 routed it to V1/attended.
7. `coordinator:job-retry-success-dropped-after-failed-completion`: row 55, `internal/coordinator/**`, outside Authority.
8. `executor:codex-credential-collision-drops-automatic-planner-handoffs`: same as 6.
9. `ci:distinct-build-test-failures`: the failing tests are in `cmd/ailang`, `internal/daemon` and `internal/runner`, outside Authority.
10. `tool-hang:triage-judge:home-metadata-search`: parked on D-FLEET-44 (OPEN, default B).
11. `disk-full:rig-data-volume`: the fix landed attended, and resolving it needs the sprint closed. The sprint is still `in_progress`, so it stays parked (row 78).
12. `ci:sonar-new-code-coverage-agy`: out of Authority (agy keychain). Resolving needs D-FLEET-53.
13. `skill:weekly-report-lookup-picks-copy-without-mission` (row 85): already BUILT as #2689. It is not workable fresh, only mergeable once dev `lint` is green.

## Q2. Draft-diff rule for OPEN rows
Nothing qualifies.
- D-FLEET-44: option A is a doc/evidence revision, and it needs an explicit human approval before planning. Default B. No code step.
- D-FLEET-45: option A is a design revision followed by a quorum. Its recommendation is B (no change).
- D-FLEET-52: overtaken by attended a66b85410, so there is nothing left to build.
- D-FLEET-53: the action is a ticket resolution, not code. Resolving without a ruling would bypass the Guardrail (`--sha` on origin/dev).
The previous fire's Next list also names no draft candidate.

## Q3. Unblocking #2689
Nothing legitimate in Authority.
- The only fix is an `os.Getenv` to `internal/config` getter change in `internal/executor/pi/args.go`. That path is refused by the guard.
- Admin-merging around the required `lint` check, or editing the CI workflow or `.golangci` config to exclude the file, would cheat the gate and is also out of scope.
- A rebase of #2689 will not help: the red comes from dev itself.
- The correct action is to wait for the attended fix. A one-line note to Mark or the filer is permitted, but it is not a pick.
- Re-check each fire whether dev `lint` has gone green. If it has, the Next list item 1 is the pick (rebase, merge, resolve).

## Q4. Verdict: NONE (confidence about 85%)
Every ticket is out of Authority, ruling-gated, sprint-gated, or already built and blocked on an external red. No OPEN row has an unbuilt in-scope code step.

Strongest objection: the fire could rebase #2689 and re-run its checks anyway, or add a fleet-owned workaround so that #2689 merges without waiting. Rebasing cannot clear a red that dev itself carries, though. And any workaround would have to touch `internal/executor/pi/**` or the lint config, both outside the allowlist, and it would be a gate bypass. A smaller objection is that D-FLEET-53 could be treated as implicitly answered. It cannot be: its default is B, which means no change.
