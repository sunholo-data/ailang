# Fleet mission dashboard — iteration 210

Updated 2026-12-20; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (the week of 2026-12-14).

- **Outcome: HARNESS, landed.** Rows 97 and 98, the stapledon agy soft-denials (`soft-deny:agy-executor-read_file` and `-write_file`), are LANDED and resolved.
  - Cause: agy refuses any tool call outside its workspace, its route `$TMPDIR` and the Go caches, and one refusal ends the whole run. The shell is sandboxed the same way (measured).
  - [PR #2850](https://github.com/sunholo-data/ailang/pull/2850) went green on 6/6 required checks and was squash-merged as `546751490`.
  - New `tools/launchd/lib/agy-directive.sh`:
    - `lint` blocks absolute and `../` paths outside those roots; `--allow-exec` covers execute-only pins.
    - `preamble` states the boundary with the real `$TMPDIR`.
  - The Gate-3 agy recipe now runs lint, then the preamble, then the launch. It also says a soft-denied run may have finished, so read the worktree before falling back.
  - Arms D01–D23 and lane arm 6. Done-gate dry runs rc 0. Independent judge sonnet PASS 86, then PASS 88 after the follow-up.
  - Residual: lint is a recipe step, not a driver gate. The executor-side read grant (`internal/executor/agy/route.go`) is outside fleet Authority.
- **Open:** 0 tickets. The next fire exits idle unless something new is filed.
- **Dev CI:** `546751490`. PR head `46f91e973` (same tree) was green on 6/6 required checks and the bash-3.2 launchd job.
- **Skill drift:** the main checkout's `gate-3-route.md` (resolved symlink, 86 commits behind) differs from origin/dev. Fires follow the pin copy, which equals origin.
- **Latest release:** v1.1.0.
- **Routing:**
  - Planner: codex `gpt-6.3-astra`.
  - Executor: codex `gpt-6.2-sol` (2 runs).
  - Evaluator: sonnet via the Agent tool (2 rounds).
  - Designer: not needed.
  - All probes rc 0.
- **Quota posture:** metered $0. Codex, Anthropic and Google subscriptions only; agy probes $0.26 list-price-equivalent.
- **Parked on Mark:**
  - D-FLEET-57: answered in effect by #2822's option A. One word closes it: "A done" (recommended) or "B" (queue the `internal/pipeline` speed-up or shard as V1 backlog).
  - D-FLEET-56: should the driver's rc-75 ration hand-off stop barring a fleet idle record? A (recommended) makes D-FLEET-54 effective now. B, the default, makes no change.
- **Next fire:** idle unless a ticket arrives; D-FLEET-57 and D-FLEET-56 once answered.
- **Evidence:** [log](fleet-mission-log.md), [iteration210/](fleet-mission-evidence/iteration210/).
