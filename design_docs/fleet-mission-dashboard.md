# Fleet mission dashboard — iteration 207

Updated 2026-12-18; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (the week of 2026-12-14).

- **Outcome: HARNESS, built and judged, not merged.** Row 95 `slow:pi-run-untracked-fingerprint:per-file-hash` (world 558): the pi runner hashed untracked files with one `git` process each, so a judge's ~97k scratch files held its verdict 15+ min.
  - [PR #2829](https://github.com/sunholo-data/ailang/pull/2829) (`a25c7fc99` + judge follow-up `a01fe7a8d`) hashes them in one `--stdin-paths` batch: 20,000 files 124 s → 1.3 s, same fingerprint value, nothing excluded.
  - Independent judge pi minimax-m3: PASS 88, then PASS 95 on the follow-up that closed its NB-1 (newline in a subdirectory workdir path), 0 blocking.
  - Not merged: dev's required `lint` red blocks it, so the ticket stays open until the merge plus done-gate dry runs.
- **Dev CI:** red at `898853dc9` on the required `lint` (forbidigo, `internal/eval_harness`, from `c7141d2cf`), unchanged since iteration 205. It now blocks a built fix (#2829) as well as the record PR #2827 (205–207). Out of fleet Authority; D-FLEET-17 = A routes it to an attended fix.
- **Open:** 2 tickets. Row 95 is built (PR #2829). Row 94 is out of Authority (D-FLEET-57).
- **Skill drift:** none. The running mission-control skill matches origin/dev on all 14 files.
- **Latest release:** v1.0.2.
- **Routing:** planner opus (Agent tool); executor `claude:claude-sonnet-5-5` (codex probe rc 75, quota observation stale); evaluator pi minimax-m3 (generator-equals-judge reroute).
- **Quota posture:** metered $1.79 (OpenRouter, two judge rounds) of $5. Anthropic subscription otherwise.
- **Parked on Mark:**
  - D-FLEET-57: who restores `internal/pipeline` headroom? A: attended `-timeout 900s` on Linux. B (recommended): speed up or shard the package, which fixes Linux and macOS. C (default): no change. PR #2822 implements A plus a 1200 s Mac bump.
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now. B, the default, makes no change.
- **Next fire:** once dev's `lint` is green, rebase and merge #2829, run the done-gate dry runs and resolve row 95; land the 205–207 records; D-FLEET-57 and D-FLEET-56 once answered.
- **Evidence:** [log](fleet-mission-log.md), [iteration207/](fleet-mission-evidence/iteration207/).
