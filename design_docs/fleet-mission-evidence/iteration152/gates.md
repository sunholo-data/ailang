# Iteration 152 — Gate 0–2 readings (controller, first-party)

- Fire `fleet-1795947490-77079`, attempt 1. Armed (`~/.ailang/state/mission-fleet.disabled` absent). gh `sunholo-voight-kampff`. Billing tripwire CLEAN. `MISSION_OVER_RATION=codex google`. `AILANG_DRIVER_DRIFT=0`.
- Driver routing note: the codex lane `gpt-6.2-sol` was unusable for planner and executor (probe rc 75, over daily ration), so the driver handed them to `opus` and `claude:claude-haiku-5-5`. Neither role ran, because there was no pick.
- Base (Gate 1): `d56869448c4bde3f3ad62b0f1e2a9eba852de2b9`@2026-11-29T10:19:17Z. Gate 4 re-confirmation: same SHA @2026-11-29T10:21:30Z. Pin HEAD equals origin/dev (0 behind).
- Skill drift: SKILL.md and all 13 resources match origin/dev, file by file, in both the resolved symlink copy and the pin (CWD) copy.
- Blocked-PR rule: no open fleet PR. The account has 5 open PRs (#2495, #2493, #2491, #2097, #1726), none on a `fleet/` branch. Iteration 151's record `bb2c34606` merged as #2496 (`2de986a8f`).
- Directives: `mission_directives.sh --issue 2445` found 0 allowlisted directives in 26 comments. There is no watermark file, so the whole issue was read.
- Self-notices (6a): rc 1, `verdict: 1 crash notice`. This is the 11-21 #2341 crash, already credited (13 log hits for its url). The three transcript notices are the same ones iterations 150 and 151 named (`fleet-1795741616-87106`, `fleet-1795874975-65601`, `fleet-1795100889-10927`). None is new, and none is for iteration 151's fire. Key names stay in the private controlplane notice.
- Tickets: 19 open ([tickets.json](tickets.json)). After `jq -S 'sort_by(.signature)'`, the diff against iteration 151's set is empty on **all 8 fields** ([ticket-diff.txt](ticket-diff.txt), diff rc 0). The newest last_seen is still 2026-11-24T16:06:24Z.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN: D-FLEET-44, 45, 46, 48, 49. No charter or rulings commit since 151's base except the fleet's own record.
- Harness surface since `842e7569c`: `git diff --stat` over tools/launchd, internal/mission, cmd/ailang, .claude/skills, scripts, internal/coordinator, internal/executor, internal/modelreg, .github, .agents, .pi and missions is **empty**. The control is the whole range: 11 files, all the fleet's i151 record plus `docs/docs/finetuning/pilot-5.md`.
- Dev ([dev-ci.txt](dev-ci.txt)): `d56869448` passes CI, Build and Release and Docs Deploy. Of 22 check-runs, only the non-required `SonarCloud Code Analysis` is red. Required contexts `test`, `lint`, `build`, `docs-gate` and `checks` are all green.
- Died-mid-flight: no i152 worktree, branch or PR existed before this fire. `.fleet-i151-wt` sits at the landed `bb2c34606`.
- Bookkeeping issue #2445 was created 2026-11-23T09:49Z, after Monday 07:00 local, and has 26 comments. No rotation is due before Monday 2026-11-30.
- Session-start observation: the git-health hook warned that `tools/launchd/githooks/pre-push` "is not ours". `core.hooksPath` points at the pin's `tools/launchd/githooks` (the fleet scope guard), which is the charter's design (Authority section). It is not a ticket and not acted on.
- Proposed pick: NONE (same dispositions as 144 and 147–151).
