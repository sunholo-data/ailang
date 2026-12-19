# Fleet mission dashboard — iteration 209

Updated 2026-12-19; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (the week of 2026-12-14).

- **Outcome: HARNESS, landed.** Row 96 `resolver:evaluator-collision-assumes-executor-generator` (world 569) is LANDED and resolved.
  - [PR #2845](https://github.com/sunholo-data/ailang/pull/2845) went green on 6/6 required checks and was squash-merged as `4327f064d`.
  - `resolve-role-spawn.sh evaluator --generator <designer|planner|executor>` (default executor) lets a plan judge be checked against the planner. With world 569's env it now answers `agent-tool sonnet` instead of an Opus judge on an Opus plan.
  - Routing suite 157 → 172 passed. Done-gate dry runs rc 0 (idle triage profile, pinned to the merge). Independent judge sonnet PASS 88, then PASS 92 after the follow-up.
  - Residual: the spawn-pin hook cannot see `--generator`, so it still compares the evaluator pin with the executor. The skill says what to do when it denies.
- **Open:** 1 ticket. Row 97 `soft-deny:agy-executor-read_file` (stapledon) arrived mid-fire and wakes the next fire. Its error names `internal/executor/agy/route.go`, which is outside fleet Authority.
- **Dev CI:** `4327f064d` is green on all 5 applicable required checks. `test-windows` (not required) failed on `TestFormatAilHookSinkRoundTrip`, as on earlier heads (not attributable to this diff). The re-run passed, so it was a flake.
- **Skill drift:** none. The running mission-control skill matches origin/dev on all 14 files.
- **Latest release:** v1.1.0.
- **Routing:** planner codex `gpt-6.3-astra`, executor codex `gpt-6.2-sol`, evaluator sonnet (Agent tool). Designer not needed. All codex probes rc 0.
- **Quota posture:** metered $0. Codex and Anthropic subscriptions only.
- **Parked on Mark:**
  - D-FLEET-57: answered in effect by #2822's option A. One word closes it: "A done" (recommended) or "B" (queue the `internal/pipeline` speed-up or shard as V1 backlog).
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now. B, the default, makes no change.
- **Next fire:** row 97; D-FLEET-57 and D-FLEET-56 once answered.
- **Evidence:** [log](fleet-mission-log.md), [iteration209/](fleet-mission-evidence/iteration209/).
