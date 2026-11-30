# Iteration 155: Gate 0–2 readings (controller, first-party)

- Fire `fleet-1796018163-50004`, attempt 1, started 2026-11-30 06:56 CET. The kill switch is armed (`~/.ailang/state/mission-fleet.disabled` absent), gh is `sunholo-voight-kampff`, and the billing tripwire reads CLEAN. `MISSION_OVER_RATION=google`. The routing note is empty, so this fire is not degraded. `AILANG_DRIVER_DRIFT=0`, and the pin HEAD equals origin/dev `40f2fc8c0`.
- Resolvers:
  - designer: `recipe claude:claude-opus-5-5 declared:provider-pin`
  - planner: `agent-tool opus fail-closed:no-doc`; the role is pinned `codex:gpt-6.2-sol`, so it ran on the pin per role-spawn-routing §2(a)
  - executor: `recipe codex:gpt-6.2-sol declared:provider-pin`
  - evaluator: `agent-tool sonnet declared:alias-pin`
- Base (Gate 1): `40f2fc8c02d9486b29e78fbc3b33383c725fb158`@2026-11-30T05:58:01Z.
- Skill drift: SKILL.md and all 13 resources match origin/dev file by file, in the resolved symlink copy (`~/dev/sunholo-data/ailang/.claude/skills/mission-control`) and in the pin (CWD) copy.
- Blocked-PR rule: no open PR on a `fleet/` branch. Iteration 154's record merged as #2501 (`40f2fc8c0`).
- Directives: `mission_directives.sh --issue 2445` found 0 allowlisted directives in 29 comments. No watermark file exists, so the whole issue was read.
- Self-notices (6a): rc 0 with `verdict: 1 crash notice`. That is the 11-21 #2341 crash, already credited (13 log hits for its url). The three transcript notices are the ones iterations 150–154 named (`fleet-1795741616-87106`, `fleet-1795874975-65601`, `fleet-1795100889-10927`). None is new.
- Dev at `40f2fc8c0`: CI success, 18 check-runs. The only one not green is the non-required `SonarCloud Code Analysis`.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN: D-FLEET-44, 45, 46, 48, 49. No flip.
- Tickets: **20 open** against iteration 154's 19 ([tickets.json](tickets.json), [ticket-diff.txt](ticket-diff.txt)). The one new ticket is `driver:pin-fetch-ref-lock-race` (stapledon iteration 131, 2026-11-30T00:22:52Z, 1 slot). The other 19 are byte-identical to 154's set on every field (sorted jq diff).
- Ghost discipline on the new ticket:
  - `grep -c 'DRIVER PIN FAILED'` over all `/tmp/ailang-mission-*.log` gives stapledon 1 (the driver log and its launchd twin) and every other mission 0. The one line is at 01:17:22 local: `git fetch origin failed (rc=1) in ~/dev/sunholo-data/ailang: error: cannot lock ref 'refs/remotes/origin/dev': is at 40f2fc8c0… but expected 9882de48e…`.
  - `tools/launchd/lib/pin-root.sh:187` runs a single `_pin_bounded … git fetch --quiet origin` with no retry. It is the only pin fetch: `pin_root_to_committed_ref` is called only from `mission-control.sh`.
- Index grep for `lock ref|ref-lock|pin-fetch|cannot lock`: 0 hits (no prior attempt).
- Not policy class: the change affects no routing, lane, ration or billing guard. It is a mechanical retry.
- Died-mid-flight: no i155 worktree, branch or PR existed before this fire.
- Baseline gate list at `40f2fc8c0`:
  - `test_pin_root.sh`: rc 0, 117/0.
  - `shellcheck`: rc 1 with 10 pre-existing warning/info findings; `-S error` rc 0.
  - `make check-changelog`: rc 0.
- Time: the fire started at 06:56, before the Monday 07:00 boundary. Gate 5 ran after 07:00, so this iteration rotates #2445. The weekly external-issue sweep (Gate 0 step 5, "first iteration after the rotation") falls to iteration 156.

Clause map: **1** UNMEASURED. **2** moves: the ticket was filed 11-30 00:22Z, so it lands well inside 48 h if it lands this fire. **3** MET (20 open). **4** met by its letter. **5** preserved; this fix passes the done-gate before resolve.
