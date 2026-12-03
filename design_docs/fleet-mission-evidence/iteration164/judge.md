# Fleet iteration 164 — independent judge (landing #2580 + #2578)

Evaluator: `sonnet`, run via the Agent tool with `MISSION-ROLE: evaluator`, foreground and read-only. 1 spawn, 71,351 tok, 7 tool uses, 44 s.
Controller: `claude-opus-5-5`, so generator ≠ judge. No generator ran this fire; the code was judged at 161 (PASS 92) and 162 (PASS 86).

**Verdict: LAND-WITH-CONDITIONS, 82%.**

**Strongest objection.** The fleet fingerprint's inputs do not include dev HEAD or open PRs. After a judged NONE, a new fleet PR or a non-red dev commit waits up to 24 h for a full fire. A ticket, ledger-status or directive change, an inbox message or a required-verdict flip still wakes it. D-FLEET-49 = A names exactly these inputs, so the cost is bounded by the expiry, and every read failure falls open to a full fire. The judge would not hold the merge for it.

| Fact | Judge reading |
|---|---|
| 1 content + ledger rows | VERIFIED |
| 2 dev blocker cleared | UNMEASURED by the judge (the controller measured it: dev `a3572ea43` has all required contexts green; `a66b85410`) |
| 3 rebase faithfulness | VERIFIED. Both patch-ids are `f2cf7b1f…`. Dev changed **0** of the PR's 108 files between `433529cd1` and `a3572ea43`, so no silent revert is possible. |
| 4 local gates | PARTIAL. 65/65 read, including `test_mktemp_guard`, `test_mission_fleet_idle` and `test_mission_idle_fingerprint`. The judge flagged that the log name (`70d2868f2`) differs from the tree id; the controller had already shown the tree ids are identical. |
| 5 dry-runs | REFUTED as proof of the fingerprint path. The pre-check is guarded by `MISSION_DRY_RUN != 1`. `test_mission_fleet_idle.sh` (match, change, expiry, failure and snapshot arms) is the real proof, and it passed. |
| 6 PR CI | In progress at judge time; later all 23 green (controller). |

**Blast radius (judge).** The product-mission path (world, stapledon) keeps its inputs, and the triage exclusion is unchanged. `test_mission_idle_fingerprint.sh` and `test_mission_triage_idle.sh` passed. Every touched path is inside fleet Authority.

**Conditions → disposition:**
1. Required checks and Build green before merging: **met** (23/23 green, CLEAN).
2. Close #2578 by hand, naming the squash SHA: **met**.
3. After the merge, watch the first live fleet fire for a `cannot read idle fingerprint` line (a protection-API read failure would make the arm save nothing): **owed to the next fire**.
4. Confirm that a `fleet-idle-fingerprint` record appears only after a judge-sustained NONE: **owed to the first NONE fire**.
5. Do not cite the dry-runs as fingerprint evidence: **adopted** in the record.
