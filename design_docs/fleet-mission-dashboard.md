# Fleet mission dashboard — iteration 208

Updated 2026-12-18; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (the week of 2026-12-14).

- **Outcome: HARNESS, landed.** Row 95 `slow:pi-run-untracked-fingerprint:per-file-hash` (world 558) is LANDED and resolved.
  - [PR #2829](https://github.com/sunholo-data/ailang/pull/2829) was rebased onto dev for a fresh check set and went green on 6/6 required checks. An auto-merge armed outside any fleet fire squash-merged it as `6c999c282`.
  - The pi runner now hashes untracked files in one `--stdin-paths` batch (20,000 files: 124 s → 1.3 s).
  - Done-gate dry runs rc 0 (idle triage profile, pinned to the merge). Independent judge opus PASS 86, 0 blocking.
- **Row 94 `ci:pipeline-package-timeout` resolved as bookkeeping** (D-FLEET-46 = A). #2822 (`566298a73`, not a fleet build) raised the `go test` budgets to 900 s (Linux) and 1200 s (macOS).
  - Post-fix `internal/pipeline`: 41–69% of budget on Linux, 51–53% on macOS.
  - The budget moved and the package did not get faster; a recurrence refiles.
- **Open:** 0 tickets. The next fire's idle exit applies until something new arrives.
- **Dev CI:** `d3cf6637d` and later: required checks green. `test-windows`, `Build windows-latest` and SonarCloud are red (not required). macOS runners are backlogged.
- **Skill drift:** none. The running mission-control skill matches origin/dev on all 14 files.
- **Latest release:** v1.0.2.
- **Routing:** evaluator opus (Agent tool, resolver generator-equals-judge reroute; openrouter over ration). Designer, planner and executor were not needed (a landing). Codex lanes rc 75 (quota observation stale).
- **Quota posture:** metered $0. Anthropic subscription only.
- **Parked on Mark:**
  - D-FLEET-57: answered in effect by #2822's option A. One word closes it: "A done" (recommended) or "B" (queue the `internal/pipeline` speed-up or shard as V1 backlog).
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now. B, the default, makes no change.
- **Next fire:** idle unless a ticket arrives; D-FLEET-57 and D-FLEET-56 once answered.
- **Evidence:** [log](fleet-mission-log.md), [iteration208/](fleet-mission-evidence/iteration208/).
