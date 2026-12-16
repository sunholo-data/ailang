# Fleet iteration 193 — gate evidence (2026-12-12, unattended, fire `fleet-1797056383-47314`)

## Gate 0
- Kill switch armed (`~/.ailang/state/mission-fleet.disabled` absent). gh `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Running skill: SKILL.md and all 13 `resources/*.md` byte-identical to origin/dev at the resolved symlink target (a first loop had a path bug that printed DIFF for every resource; re-run with the right path plus a negative control: all SAME, control DIFF). Pin worktree at origin/dev `87e53fe5b`.
- Directives: `mission_directives.sh --issue 2670` → 0 allowlisted of 16 comments (watermark absent, whole issue read).
- Self-notices (`mission_gate0_self_notices.sh`, issues 2670 + 2504): rc 1 on the same two #2504 crash notices (comment ids 7442201587, 7471677060), already credited at 175 and 180. 0 transcript notices. Control 852:10 ok.
- Ledger: `mission_decisions.sh --check` → valid, 53 rows; OPEN D-FLEET-54 only.

## Gate 1
- Base `87e53fe5be565b617e307e3c5b68655ef2c455c7` @ 2026-12-12T06:21:01Z. No open `fleet/` PR.
- Dev at `87e53fe5b`: CI and Build and Release `success`; `check-runs` total 19, none not-green.

## Gate 2
- Open tickets: 2 (`slots_lost=1`, `blocking=none`): `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (row 87, PARKED on D-FLEET-54) and `disk:rig-data-volume-94pct-mission-gocache-at-cap` (row 88, NEXT). Pick: row 88.
- Died-mid-flight traces: no open fleet PR; slots and old worktrees hold no iteration-193 work.
- Reality check: `df -g` 90% used, 94 GiB free; `du -sg ~/.cache/ailang-mission-go` 40. Age bands (tool-shell `find`, i.e. bfs): at least 48 h 32.8 GB, 72 h 30.6 GB, 96 h 21.3 GB, 144 h 0.0 GB; total 42.5 GB / 83,335 files; `trim.txt` stamped 12-11 18:12Z. Go's 5-day trim is working.

## Gate 3
- One-off trim (`trim.log`): missions live at the time were fleet (this fire) and world. Deleted files at bucket depth with `-mtime +2` → 42,579 files, rc 0, 10 s end to end. Post-trim `stat` bands (no `find`): 0–72 h only, nothing older at bucket depth.
- `find` semantics: in the Claude Code tool shell `find` is a function running an embedded bfs; the fleet plist PATH has no bfs, so the driver gets `/usr/bin/find`. Fixtures at 47/49/60/71/73 h: `-mtime +2` → h73 only in both; BSD `-mtime +1` → h49 h60 h71 h73; `-mmin +4320` → h73 only in both.
- Binary path: `AILANG_MISSION_WORK_ITEM` appears 0 times in all nine `dev.ailang.mission-*.plist` and not in `missions/`; it is only read in the driver. `mission GOCACHE:` log counts: fleet 27, world 42, stapledon 24, triage 18; V1, docs, motoko 0 (all three kill-switched).
- Designer `codex:gpt-6.2-sol` (rotation: last used claude), probe rc 0. Create: 218 lines, 107,690 tok. Revision: 248 lines, 84,099 tok.
- Quorum r1 (`--author codex:gpt-6.2-sol`): BLOCKED, $0.0298. fable reject (launchd find semantics), gemini-4-neon reject (binary path); kimi, glm absent (unreachable).
- Quorum r2: BLOCKED, $0.0425, same seats and absences. Both objections on the free-space floor, each with a concrete `proposed_fix`. Carve-out applied by the controller: floor dropped (cache 37–39 GB on every fire 12-11 15:08 → 12-12 07:19 local while free space moved 59 → 94.8 GiB), V27 notice cadence, V28 attribution, V29 budget, V30 no other disk monitor, lock descriptor closed for bounded children, TST-02/03 rewritten, TST-10 added.
- Evaluator sonnet (Agent tool, foreground, read-only): PASS 82 (`judge.md`). Five non-blocking fixes applied; its residual-file count corrected first-hand (119 old files inside `*-d/` executable directories; the rest had aged past 72 h since the trim).
- Planner and executor: not spawned. The build changes ratified D3, so it waits on D-FLEET-55.
