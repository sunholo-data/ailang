# Fleet iteration 195: gates (read-only observation)

- Gate 0: kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Skill: SKILL.md and all 12 other skill files (13 `resources/*.md` listed, `gate-3-triage.md` included) match `origin/dev` per file at the resolved symlink target. The pin is at `origin/dev` (`e6307eb2b`), so its CWD copy is the same vintage.
- Directives: `mission_directives.sh --issue 2670`: 0 allowlisted in 18 comments. The watermark file is absent, so the whole issue was read. The judge re-ran the reader on #2670 and on the previous issue #2504 (38 comments): 0 allowlisted on both.
- Self-notices: the same two #2504 crash notices (12-05 rc=143, credited at 175; 12-07 04:21Z rc=1, credited at 180). 0 transcript notices. Control `852:10` ok.
- Gate 1 base: `e6307eb2bd3c47c7e01c0dbeb54eff4dd5c46f47` @ 2026-12-12T19:57:13Z.
- Commits since 194's base `aad1821e0`: 2, both 194's own record (`687d78677`, merged as `e6307eb2b` via #2724). Docs only.
- Ledger: `mission_decisions.sh --check` valid (54 rows). `--open`: D-FLEET-54 and D-FLEET-55, both filed by the loop (192 and 193), unanswered. No row changed since 194's record.
- Tickets: 1 ([tickets.json](tickets.json)): `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (slots_lost 1, blocking none, first and last seen 2026-12-11T21:10:50Z), which is queue row 87. Unchanged since 194.
- Unread inbox: 20 across inboxes, all controlplane/daneel/user traffic from sibling missions and fleet's own earlier reports; nothing addressed to the fleet loop as work. `mission-fleet` inbox not read (unread = open).
- Died-mid-flight traces: no open `fleet/` PR (`gh pr list --author @me`, filtered to `fleet/`: none). Slot `record-1` acquired clean at the Gate-4 base.
- Dev CI at `e6307eb2b`: 20 check-runs, all `success` ([checkruns.txt](checkruns.txt)). One more than 194's 19: a `race` check-run now reports on dev.
- Rotation: #2670 was created 2026-12-07; the next Monday 07:00 boundary is 12-14. No rotation and no weekly issue sweep this fire.
- Routing: the driver's codex probe again returned rc 75 (over daily ration) and handed the planner to opus and the executor to `claude:claude-sonnet-5-5`. `/tmp/ailang-mission-fleet.log` has 3 "over daily ration" lines, all 2026-12-12.
