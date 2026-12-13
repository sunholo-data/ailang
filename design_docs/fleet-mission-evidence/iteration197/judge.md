# Fleet iteration 197: independent evaluation

Ticket `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci`. Ruling D-FLEET-54 = A.
Commits reviewed: 91bc61d15 (M1) and ace3b191f (M2), on base a155525b4.
Evaluator worktree: /Users/voightkampff/.ailang-slots/ailang/fleet/judge-1, left clean (`git diff --quiet` printed CLEAN after every mutation batch).

## VERDICT: PASS, 91/100 (no blocking findings)

| Category | Score | Basis |
|---|---|---|
| Tests Pass | 20/20 | All three suites green under /bin/bash 3.2.57 (counts below). The M1-only tree (`git archive 91bc61d15`) is also green on its own. |
| Lint Clean | 10/10 | shellcheck finding counts are identical at base and head for idle-fingerprint.sh (0/0), mission-control.sh (33/33) and the test (27/27). `scripts/changelog_fold.sh --check` passes. |
| Acceptance Criteria | 28/30 | All three parts of the ruling are built and nothing material beyond them. Every interpretation can be defended. -2: a fleet-specific expiry branch has no test (the future-dated `at=` mutant survives). |
| Code Quality | 13/15 | Fails open in every branch I probed, compatible with bash 3.2 and `set -u`, and product missions are untouched. -2: mission-control.sh grows to 3,235 lines (it was already 3,118, far over the 1,200 split line), and the `MC_RESCREEN_AGE_D` clamp to 7 is dead code (an expired record always gives at least 7 days). |
| Documentation | 11/15 | The changelog fragment is valid, gate-5-retro.md is byte-identical across .claude and .agents, and the design doc moved with a "Ruled build" section. -4: the reachability caveat (R1) appears in no durable artifact and the changelog overclaims; the design doc defers its interpretations to a /tmp plan; links to the old `planned/` path are stale. |
| Design Fidelity | 9/10 | Matches the ruling's words. -1 for the I13 consequence, which is undocumented (see non-blocking finding 3). |

## Blocking findings

None.

## Non-blocking findings

1. **The change is inert in today's fleet conditions, and no durable artifact says so** (my answer to question 3).
   - **Why no record can be written.** Gate 5 IDLE RECORD still forbids a record after "a failed probe, controller or role fallback". Mark kept that bar on purpose: D-FLEET-45 = B, 2026-12-11.
   - **Today's conditions.** The fleet driver log shows `LANE DEGRADED` (codex planner and executor over the daily ration, handed to Anthropic lanes) on every fire since 2026-12-12 14:35: four in a row, iterations 194 to 197. The log entries for 194 and 195 both say they could not record for exactly this reason. `~/.ailang/state/mission-fleet-idle-fingerprint` does not exist right now; only `.pending` does.
   - **What that leaves unreachable.** Every path this build touches needs an existing record:
     - the PR-gated required rows (the pre-check compares only against a record);
     - the 7-day expiry;
     - the re-screen.
   - **The condition is intermittent.** Records were written and honoured on 12-05, 12-09 and 12-10 (IDLE slot rows). So the change takes effect at the first NONE fire run while codex is under its ration.
   - **The re-screen sustains itself once started.** It is recorded by the driver and exempt from the bar, so after one record exists, re-screens keep going even through later codex degradation.
   - **What the artifacts get wrong.** The plan flagged this as its R1, but the changelog, design doc and gate-5 text do not. The changelog says without qualification that "unrelated dev CI churn no longer wakes a full fleet fire".
   - **Not blocking**, because the ruling did not ask for the bar to change. Mark should still be told the ruling's predicted saving ("about half of NONE fires become free") is zero until codex recovers.
2. **The fleet future-dated `at=` branch is untested.** In mission-control.sh's pre-check, `[ "$_mi_age" -ge 0 ] || _mi_age=604801`: mutating `604801` to `86401` survives at both M1 and HEAD. With that mutant, a fleet record stamped in the future would never expire, and would idle until the clock passed it. Product behaviour is unaffected. The production code is correct; the arm is missing.
3. **I13 consequence: re-screens can chain forever while inputs are unchanged.** Each re-screen NO refreshes the record, so another 7 days pass, then another re-screen, and so on. No full opus fire runs while inputs stay unchanged. Two jobs run only inside full fires: the weekly external-issue sweep and the weekly bookkeeping-issue rotation. Both would stall. This is inside the ruling's accepted risk ("a misjudged sonnet NO is bounded by the next input change"), but no artifact mentions it.
4. **Documentation housekeeping.**
   - The design doc says "Interpretations of the ruling's words are listed in the iteration-197 plan". That plan lives in /tmp/fleet_i197/plan.md; it should be banked under `fleet-mission-evidence/iteration197/`.
   - These still link to `planned/v1_0_1/m-fleet-idle-precheck-cost.md`, a path that no longer exists:
     - charter row D-FLEET-54 (`design_docs/fleet-mission.md:226`);
     - backlog row 87 (`:400`);
     - the doc's own file table (`implemented/.../m-fleet-idle-precheck-cost.md:258`);
     - fleet-mission-log.md:1358.
   - The plan's header-comment edit (d) for idle-fingerprint.sh was not applied. The new function carries its own comment, so this is cosmetic.
5. **Minor precision gap.** `startswith("fleet/")` mutated to `startswith("fleet")` survives. No fixture has a `fleet`-prefixed head without the slash. This is low-risk.
6. **Defence in depth, for information.** Removing `|| die "open PR read failed"` (mutant m4) still refuses: an empty stdout makes the jq slurp fail. The test kills it only through its diagnostic-message check. That is fine.

## Per-interpretation verdicts (plan section 1)

| # | Verdict | Note |
|---|---|---|
| I1 | OK | Strict `> 604800`. A garbled or negative age is set to 604801, so it counts as expired. A garbled record whose inputs match now re-screens instead of running a full fire, which follows from "expired". |
| I2 | OK | Product keeps `-gt 86400`. test_mission_idle_fingerprint.sh is not in the diff and passes unmodified (3/3). |
| I3 | OK | Head starts with `fleet/`. The open list is filtered client-side; `--search` is not used. Live `gh pr list` right now: 30 open PRs, none `fleet/`, so the state is gated. |
| I4 | OK (defensible) | Exclusion by timing holds: the snapshot is taken at fire start and `--record` reads no PRs. Cost: a record PR left open under the dev-red exception wakes the next fire once (plan R2). This does not contradict the ruling's words. |
| I5 | OK | `required-gated no-open-fleet-pr`, verbatim from the design doc. |
| I6 | OK | It also skips the protection read. That read only feeds the required rows, so skipping it matches "no check-runs read at all" and "the lookback runs only while a fleet PR is open". |
| I7 | OK | All refusals are verified, both by tests and by mutants m2, m3 and m4. |
| I8 | OK | Runs inside the existing `_mc_bounded 180`. |
| I9 | OK | Fleet only, age > 604800, hash compared. A changed hash or a failed read runs a full fire (tested). |
| I10 | OK | Same demotion, ration and probe gates (mutants n1 and n15 killed). Falling back to a full fire is the pre-ruling behaviour, not a new power. |
| I11 | OK | `HARD_TIMEOUT=min(.,1200)`, one attempt, no runtime-quota re-walk (mutants n4, n6, n12 killed). The stall grace (2400 s) is longer than 1200 s. |
| I12 | OK | The re-screen replaces the fire; `select_model` is skipped. |
| I13 | OK, with a consequence | The ruling left open who records; the driver records through the existing `--record`. See non-blocking finding 3. |
| I14 | OK | Exactly one line, exact form. Ten malformed shapes and a verdict before the log offset all read UNCLEAR (mutants n3 and n14 killed). |
| I15 | OK | Recorded in gate-5-retro.md. Note it does not change D-FLEET-45's bar for full fires. |
| I16 | OK | No new posts. A re-screen that exits rc≠0 still gets the existing episode-gated FAILED notice. RESCREEN-* never reaches SLOT NOTIFY. |
| I17 | OK | The record is kept through yields and consumed at SELECT (mutant n7 killed). |

The re-screen also blocks the Agent, Edit, Write and NotebookEdit tools (`--disallowedTools Agent,Edit,Write,NotebookEdit`). The ruling does not name this, but it is a scope guard consistent with a "re-screen" and needs no separate authority. Bash stays available, so "read-only" is enforced by the prompt, not by the tools.

## Correctness checks (question 2)

- **Bash 3.2 and `set -u`.** `${MC_CLAUDE_TOOL_ARGS[@]+"${MC_CLAUDE_TOOL_ARGS[@]}"}` is safe on an unset array, and `MC_RESCREEN` is initialised unconditionally. Other uses default safely: `_mc_rescreen_verdict` is set to `""` before use and `MC_RESCREEN_AGE_D` is read as `:-7`. The driver runs under `set -uo pipefail` (line 38). `grep` exiting with no match inside `$()` is harmless.
- **Snapshot ordering.** MISSION IDLE SNAPSHOT runs after SELECT and before the controller, so a NO promotes this fire's own start snapshot, and `MISSION_FIRE_ID` is exported (line 2530). The driver never re-execs itself, so `MC_RESCREEN` cannot be lost.
- **Verdict parsing.** It reads only this attempt's log tail (`logpos`). The prompt holds no line starting with the token, and the test checks that. A model that formats the verdict reads UNCLEAR, which fails open.
- **Product missions.** Behaviour is identical: expired means `rm` plus a full fire, the sentinel 604801 is still past 86400, and all M2 blocks are inert when `MC_RESCREEN=0`.

## Test counts (exact)

- `/bin/bash tools/launchd/test_mission_fleet_idle.sh`: 20 PASS, 0 FAIL, EXIT=0 (23 s).
- `/bin/bash tools/launchd/test_mission_fleet_idle.sh --driver rescreen`: 6 PASS, 0 FAIL, EXIT=0.
- `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh`: 3 PASS, 0 FAIL, EXIT=0.
- The M1-only tree (`git archive 91bc61d15 tools/launchd`): the fleet suite is green, including "7-day fleet expiry, product 24 h", and the product suite gives 3 PASS.

## Mutation table (23 mutants I chose; 21 killed, 2 survived)

M1 mutants ran in the M1-only tree against the M1 tests. M2 mutants ran in the HEAD worktree. For every mutant, the fleet suite and the product suite were both run; the product suite stayed green on all of them. Restoration was by `cp` from a backup, then confirmed: M1 by `diff -r` against a fresh archive, M2 by `git diff --quiet` printing CLEAN.

| Mutant | File:line (HEAD) | MS | Result, and the arm that killed it |
|---|---|---|---|
| m1 gate `-gt 0` → `-ge 0` (always hash) | idle-fingerprint.sh:296 | M1 | KILLED: pr_gate, "gated and open-PR states hashed alike" |
| m2 truncation `>=$limit` → `>$limit` (refusal) | idle-fingerprint.sh:226 | M1 | KILLED: pr_gate, "PR list at --limit was accepted" |
| m3 duplicate-number check removed (refusal) | idle-fingerprint.sh:228 | M1 | KILLED: pr_gate, malformed duplicate list accepted |
| m4 gh nonzero exit `\|\| die` → `\|\| true` (refusal) | idle-fingerprint.sh:222 | M1 | KILLED: pr_gate diagnostic check (jq still refuses: defence in depth) |
| m5 fleet expiry 604800 → 86400 | mission-control.sh:1851 | M1 | KILLED: driver_precheck, "fleet record past 24 h still idles" |
| m6 negative-age sentinel 604801 → 86401 | mission-control.sh:1848 | M1 | **SURVIVED**, at M1 and at HEAD (no future-`at=` arm) |
| m7 constant row → empty file | idle-fingerprint.sh:299 | M1 | KILLED: pr_gate, "gated digest is not the constant-row digest" |
| m8 `startswith("fleet/")` → `"fleet"` | idle-fingerprint.sh:229 | M1 | **SURVIVED** (no fixture covers it; low risk) |
| n1 ration gate dropped from picker | mission-control.sh:1189 | M2 | KILLED: driver_rescreen_select, over-ration rung probed |
| n2 rc≠0 check removed (fail-open) | mission-control.sh:3036 | M2 | KILLED: driver_rescreen_verdict, "killed fire recorded" |
| n3 exact `NO` → prefix `NO*` | mission-control.sh:3043 | M2 | KILLED: driver_rescreen_verdict, "NO, probably" taken |
| n4 runtime-quota `break` removed | mission-control.sh:2988 | M2 | KILLED: driver_rescreen_loop, "re-walked or paused" |
| n5 last-model guard removed | mission-control.sh:2384 | M2 | KILLED: driver_rescreen_model_file |
| n6 timeout cap `-le` → `-ge` | mission-control.sh:2340 | M2 | KILLED: driver_rescreen_select, launch state |
| n7 record not consumed at SELECT | mission-control.sh:2338 | M2 | KILLED: driver_rescreen_select, launch state (`kept=no`) |
| n8 pre-check sets `MC_RESCREEN=0` | mission-control.sh:1869 | M2 | KILLED: driver_precheck, "expired + unchanged = re-screen" (an M2 arm) |
| n9 `--record` rc ignored (refusal) | mission-control.sh:3045 | M2 | KILLED: driver_rescreen_verdict, "failed record" |
| n10 slot `RESCREEN-` prefix dropped | mission-control.sh:3090 | M2 | KILLED: driver_rescreen_slot, killed slot row |
| n11 fallback keeps `MC_RESCREEN=1` (fail-open) | mission-control.sh:2346 | M2 | KILLED: driver_rescreen_select, fallback is not a full fire |
| n12 `TRANSIENT_RETRIES=1` → 3 | mission-control.sh:2341 | M2 | KILLED: driver_rescreen_select, launch state |
| n13 expired+match branch disabled (idles instead) | mission-control.sh:1866 | M2 | KILLED: driver_precheck (an M2 arm) |
| n14 verdict-count check disabled | mission-control.sh:3039 | M2 | KILLED: driver_rescreen_verdict, "repeated verdict was not counted" |
| n15 probe rc ignored (fail-open) | mission-control.sh:1193 | M2 | KILLED: driver_rescreen_select, "failed probe rc=1 picked" |

Every M2 mutant was killed by an arm added or rewritten in M2. The two pre-check kills (n8, n13) come from `assert_precheck` lines that M2 introduced in place of M1's "fleet expiry after 7 days" and "garbled at= expires". No M2 mutant relied on an M1 arm.

## Fixture verification (question 5)

I re-ran each of the three PROVENANCE commands with gh 2.99.0 against sunholo-data/ailang. All three outputs are **byte-identical** to the checked-in files (`cmp` silent):
- prs-fleet.json
- prs-nonfleet.json
- prs-empty.json

PROVENANCE says #2727 stands in for an open fleet PR although it is merged. `gh pr view 2727` confirms `state=MERGED`, merged 2026-12-13T03:56:25Z, head `fleet/i196-record`. That disclosure is accurate. The fixtures were selected with `--search`, while the helper's own call is the unsearched list. PROVENANCE says this, and the JSON shape is the same: I ran the helper's exact call live and got the same `[{"headRefName","number"}]` shape (30 PRs).

## Docs (question 6)

- **Changelog fragment.** Valid and accurate apart from the unconditional claim in finding 1.
- **gate-5-retro.md.** The edits are correct (re-screen recording by the driver, PR-gated input, 7-day fleet expiry). `.agents/skills/mission-control/resources/gate-5-retro.md` is **byte-identical** to the `.claude` copy (`cmp` silent).
- **Design doc.** Moved to `implemented/v1_0_1/` with a correct "Ruled build" summary. The stale links and the /tmp reference are listed in finding 4.

## Strongest objection to landing

The build is correct, but today it changes nothing. Gate 5 refuses an idle record after any role fallback, and Mark kept that bar with D-FLEET-45 = B. Codex has been over its daily ration on every fleet fire since 2026-12-12 14:35. So no full fleet fire can write an idle record, and the PR-gated dev checks, the 7-day expiry and the sonnet re-screen all need one to exist. None of the landed artifacts says this: the changelog promises that unrelated dev CI churn no longer wakes a fleet fire. Mark will read the ruling as delivered, while the fleet goes on spending full opus fires on unchanged inputs until codex recovers. Fix this with a sentence in the design doc's "Ruled build" section and in the changelog, not a code change.

EVALUATION_SCORE: 91/100
EVALUATION_ROUND: 1
EVALUATION_REPORT_PATH: /tmp/fleet_i197/judge.md
FEEDBACK_SUMMARY: PASS; non-blocking: inert while the codex degraded-fire bar blocks idle records (caveat in no artifact), future-dated at= fleet branch untested, stale planned/ links
EVALUATION_VERDICT: PASS score=91
