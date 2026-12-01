# Fleet iteration 158 — gate evidence

Fire `fleet-1796094951-5607`, attempt 1. Controller `claude:claude-opus-5-5`. Pin = origin/dev = `b00299bb686d4a72350e807320afb4ca89f7a894` (drift 0).

## Gate 0 — preflight

- Kill switch `~/.ailang/state/mission-fleet.disabled` absent: armed.
- gh account `sunholo-voight-kampff` active.
- Billing tripwire: CLEAN.
- Routing note empty (undegraded). Resolved roles: designer `claude:claude-opus-5-5` (recipe), planner `codex:gpt-6.2-sol` (recipe), executor `codex:gpt-6.2-sol` (recipe), evaluator `sonnet` (agent-tool). `MISSION_OVER_RATION=google` (no role uses it).
- Skill drift: `SKILL.md` and all 13 `resources/*.md` match origin/dev file by file, for the resolved symlink copy and for the pin's CWD copy.
- Directives (`mission_directives.sh`): #2504, 0 allowlisted of 6 comments; `-prev` #2445, 0 of 30. No watermark file for either, so both issues were read whole.
- Self-notices (`mission_gate0_self_notices.sh`) rc 0: 0 crash notices; control 852 fired (10 of 10). Two transcript-scan notices on #2445 (fires `fleet-1795741616-87106` and `fleet-1795874975-65601`), the same two iterations 156 and 157 reported.

## Gate 1 — observe

- Base `b00299bb686d4a72350e807320afb4ca89f7a894`@2026-12-01T03:17:17Z (`mission-base.sh record gate1`).
- Open fleet PR: #2556 `fleet/i157-record` (head `41908ec17`), iteration 157's record, blocked on the `lint` red it inherited from dev `f3a55e2ff`. Its log is one iteration ahead of origin/dev, so it is this iteration's Gate-1 input and this record stacks on it.
- Dev HEAD `b00299bb6`: `CI` success; 22 check runs; `lint`, `test`, `build`, `docs-gate`, `checks` all success. Only non-green: `SonarCloud Code Analysis` failure (not required; it is the parked `ci:sonar-new-code-coverage-agy` ticket, row 79).
- The 157 lint red: `lint` = failure on `f3a55e2ff` (pushed 20:50Z), success on `19a976ae4` (21:52Z, attended, "count leftover pre-push temp dirs with find, not ls | grep"). Red for about 62 minutes, fixed by an attended push. `shellcheck scripts/hooks/test_pre_push.sh` rc 0 at HEAD.

## Gate 2 — pick

- Tickets: `ailang mission ticket open --json` → 21 ([tickets](tickets.json)). Diff against iteration 157's set on signature, `slots_lost`, `last_seen`, `blocking`: empty ([diff](ticket-diff.txt)).
- Ledger (`mission_decisions.sh --check`, on the 157 charter): rc 0, 50 rows. OPEN: D-FLEET-44, 45, 46, 48, 49, 50, 51. `git diff f3a55e2ff origin/dev -- design_docs/fleet-mission.md design_docs/fleet-rulings.md` is empty, so no attended ledger edit since 157.
- Harness-path commits since 156's base `5e4f111f5`: `scripts/hooks/*` (pre-push gate worktree cleanup, attended), `tools/launchd/rig-lock.sh`, `tools/launchd/rig-watchdog.sh` (attended). None is tied to an open ticket.
- Verdict: pick NONE. Every open ticket is ruling-gated (D-FLEET-44/45/46), held, or out of Authority, as iterations 156 and 157 found. 157's A-red trigger (dev red about 2 h with no attended push) did not fire: the attended fix landed in about 62 minutes.

### Step screen of every OPEN row (charter Guardrails, "screen by step, not by row")

A row qualifies for a draft PR when its recommended option, or a step shared by its non-default options, begins with an in-scope code step that has no diff.

| Row | Recommended option's first step | Qualifies? |
|---|---|---|
| D-FLEET-44 | B default; A asks for corrected scope-limited policy evidence and a later design approval before planning | No: a design request, not code |
| D-FLEET-45 | No change (B) | No |
| D-FLEET-46 | A: resolve seven tickets whose attended fixes merged | No: the act is the ruling itself |
| D-FLEET-48 | Default already executed at iteration 141 (#2463, #2466, #2471 merged; tickets resolved); #2463 `MERGED` 2026-11-25 | No: moot, awaiting Mark's RESOLVED (overtaken) |
| D-FLEET-49 | A: the fleet designs and builds a fleet idle-fingerprint arm | No: the row asks whether the fleet may build it (default B); iterations 152 and 154 ruled the same |
| D-FLEET-50 | A: fix `scripts/test_mission_base.sh` `mktemp` fall-through (in scope, no diff) | Literal yes, held: the row asks exactly whether the fleet may fix a first-hand find with no ticket (default B); iterations 156 and 157 judged the same |
| D-FLEET-51 | A: clear the Go cache / let the loop clean it | No: its "now" half was done attended at 08:58 11-30, and its option A contradicts the ratified M-MISSION-WORKTREE-SLOTS D3 ("never auto-cleaned") |
