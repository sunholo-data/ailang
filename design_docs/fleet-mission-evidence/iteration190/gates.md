# Fleet iteration 190: gates (read-only observation)

- Gate 0: kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing tripwire CLEAN.
- Skill: SKILL.md and all 13 `resources/*.md` match `origin/dev` per file, at both the resolved symlink target and the pin's CWD copy. The pin is at `origin/dev` (`62f080718`).
- Directives: `mission_directives.sh --issue 2670`: 0 allowlisted in 12 comments (the 12th is iteration 189's own report). The watermark file is absent, so the whole issue was read.
- Self-notices: the same two #2504 crash notices (12-05 rc=143, iteration 174, credited at 175; 12-07 04:21Z rc=1, iteration 179, credited at 180). 0 transcript notices. Control `852:10` ok.
- Gate 1 base: `62f080718f2f0cf4400a71adb5e2f461cdc059f6` @ 2026-12-11T09:55:34Z.
- Commits since 189's base `cd5181b43`: 24. 189's record (#2701), attended docs and finetune commits, `executor_oauth/` work, and 18 `ailang-core-triage` design docs under `design_docs/planned/`. A file-level scan finds none under `tools/launchd`, `scripts/mission_*`, `internal/mission`, `internal/coordinator`, `cmd/ailang/mission*`, `missions/` or the mission-control skill (control: the same scan lists the 20 `design_docs/planned` files).
- Ledger: `mission_decisions.sh --check` valid, 52 rows. `--open`: D-FLEET-44, 45, 52, 53, unchanged.
- Tickets: 12 ([tickets.json](tickets.json)). A sorted `jq -S` diff of (signature, slots_lost, last_seen, blocking) against iteration 189's snapshot is empty.
- Row 78: `sprint_M-MISSION-WORKTREE-SLOTS.json` status `in_progress`, last_updated 2026-11-30T09:10:48Z, unchanged.
- Died-mid-flight traces: no open `fleet/` PR (`gh pr list --author @me`); slot `record-1` acquired clean at `62f080718` on `fleet/i190-record`.
- Dev CI at `62f080718`: `check-runs` total 18. Required contexts (`test`, `lint`, `build`, `docs-gate`, `checks`, `race-core`) are not red; `CI` and `Build and Release` were still running at Gate 1.
- **New non-required red: `govulncheck (vuln gate)`**, failing on every commit from `0b83b0a5d` (2026-12-11 08:15 local, a docs-only triage commit) to HEAD; green on its parent `2da4e5644`. A time-based advisory drop, not a code change. The CI filter names 5 unallowlisted reachable findings, GO-2026-7037, 7039, 7049, 7051, 7052, plus 1 module-level, GO-2026-7038. Local `govulncheck ./...` on go1.26.11 (rc 3) gives the fix: Go `1.26.12` (net/http, mime/multipart) and `golang.org/x/net v0.64.0` (7051, 7052). The fix touches `go.mod`, `go.sum` and the workflow `go-version` pins, all outside fleet Authority. V1, the repo's owning mission, is disabled (`mission-control.disabled`). No open PR bumps either (dependabot #2673 bumps secretmanager, gax-go and the MCP go-sdk only).
- Rotation: #2670 was created 2026-12-07; the next Monday 07:00 local boundary is 12-14. No rotation this fire.
- Designer, planner and executor were not spawned, because there was no pick. The evaluator ran as the pick judge ([judge.md](judge.md)).
