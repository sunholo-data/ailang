# Fleet iteration 156 — gate readings (2026-11-30, fire on base 5e4f111f5)

## Gate 0 — preflight
- Kill switch `~/.ailang/state/mission-fleet.disabled`: absent (armed).
- gh: `sunholo-voight-kampff` active. Billing tripwire: CLEAN.
- Routing env: designer `claude:claude-opus-5-5` (recipe), planner `codex:gpt-6.2-sol` (recipe), executor `codex:gpt-6.2-sol` (recipe), evaluator `sonnet` (agent-tool). `MISSION_ROUTING_NOTE` empty (undegraded). `MISSION_OVER_RATION=google`.
- Skill drift: SKILL.md and all 13 `resources/*.md` in the resolved symlink copy match `origin/dev`, checked per file. Pin HEAD = origin/dev = `5e4f111f5`.
- Directives: `mission_directives.sh` on #2504: 0 of 2 comments (both the loop's). `-prev` #2445: 0 of 30. Neither has a watermark file (whole-issue read).
- Self-notices (step 6a): rc 0, 0 crash notices. Two in-window transcript-scan notices on #2445: fires `fleet-1795741616-87106` (11-27) and `fleet-1795874975-65601` (11-28), one hit each. Key names are only in the private controlplane notice. Control 852:10 ok.
- Ticket queue: `ailang mission ticket open --json` → 21 ([tickets.json](tickets.json)).

## Gate 1 — observe
- `git fetch`: pin HEAD = origin/dev = `5e4f111f586672d75c5154b7bb665c052215bd82`. Base recorded `5e4f111f5…`@2026-11-30T14:09:05Z.
- Open fleet PRs: none. Origin log ends at 155 (`7e16eb283`, #2503 merged).
- Dev CI on `5e4f111f5`: 17 check runs. Required checks green. `launchd drivers (bash 3.2)` and both `Build macos-latest` jobs were still queued at record time. SonarCloud Code Analysis is red (not required; the subject of ticket `ci:sonar-new-code-coverage-agy`).

## Gate 2 — pick
- Ticket diff vs 155's end set: +1 (`ci:sonar-new-code-coverage-agy`), 0 changed, 0 removed ([ticket-diff.txt](ticket-diff.txt)).
- `disk-full:rig-data-volume` re-measured. `df -h /System/Volumes/Data`: 201 GiB free (78%). `du -sh ~/Library/Caches/go-build`: 25 G (219 G at iteration 155). Mission `GOCACHE` `~/.cache/ailang-mission-go`: 14 G. Attended commits on origin/dev: `74c1768e5` (M3: mission GOCACHE, slot release, sweep), `ecc81d3c4` (M4: recipes acquire slots), `e5336c1b1` (base/merge/probe trees through slots). The design doc records an attended `go clean -cache` at 08:58 and ratified D3 ("never auto-cleaned"). `.ailang/state/sprints/sprint_M-MISSION-WORKTREE-SLOTS.json` status `in_progress`.
- `ci:sonar-new-code-coverage-agy`: SonarCloud `measures/component` for `internal/mission/google_quota.go`: `new_lines_to_cover=4`, `new_uncovered_lines=4`. `sources/lines` new with `lineHits=0`: lines 78–81 (the `agyexec.EnsureLockedKeychain(home)` call, from `f4ec9df83`). The other 24 of 31 are in `internal/executor/agy/keychain.go`, which the pre-push guard does not admit.
- Died-mid-flight traces: no open `fleet/*` PR. No i155 or i156 worktree before this fire; the older `.fleet-i1xx-wt` trees are historical.
- Ledger: `mission_decisions.sh --check` rc 0, 50 rows; OPEN D-FLEET-44/45/46/48/49/50/51.
- Weekly external-issue sweep: [issue-sweep.md](issue-sweep.md), 0 harness-scope orphans of 89.
- Clause map: 1 UNMEASURED; 2 no change; 3 MET (21 open, all in `mission-fleet`); 4 met by its letter; 5 preserved.

## Gate 3 — route
- Not entered for a build: pick NONE. Only the evaluator role ran, on the idle verdict.
