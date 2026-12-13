# Iteration 196 judge report — evaluator-reroute-ration-gate

VERDICT: PASS
SCORE: 95/100

Protocol: read CLAUDE.md fully; classified as independent evaluation under the supplied approved design and plan (`resolver:evaluator-reroute-ignores-over-ration`, no separate design doc warranted for a one-function fix); `session_protocol_ack` returned acked=true and unlocked edit/write/bash-write tools for this session.

## Summary

The fix extracts a shared `_rs_first_eligible <list> <allow-anthropic>` walk used by both reroute arms. The collision branch (which previously did `head=${FALLBACK%%,*}` blind) now walks the list under the same eligibility rules as the anthropic-unavailable branch, except that bare aliases and `claude:` entries stay eligible because Anthropic is available there. With no eligible entry, the existing `refuse fail-closed:evaluator-collision-no-fallback` is still emitted. The 47-arm routing suite passes 155/0; the nine new arms R39–R47 are non-vacuous against the base resolver (seven would fail; two pass as controls). The 11 mutants of `_rs_first_eligible` and the two call sites are all killed.

## Blocking findings

None.

## Non-blocking findings (advisory)

1. **Stringly-typed boolean flag.** `_rs_first_eligible "$list" 1|0` is a stringly-typed boolean — the helper treats any non-"1" value as "skip anthropic". The default behaviour is the safer one (anthropic-unavailable semantics), so a future caller passing `true`/`false` or omitting the argument would silently get the safer semantics, not the ones they wanted. A named-flag pair of wrappers (`_rs_first_eligible_collision` / `_rs_first_eligible_anthropic_unavailable`) would be more self-documenting. Style only; not in scope for this fix.

2. **No test arm for the helper on a non-evaluator role with `allow_anthropic=1`.** Coverage of the helper's two modes is asymmetric: the anthropic-unavailable mode is exercised on executor and designer roles (R19, R20, R25, R32 among others), but the collision mode is exercised only on the evaluator role. If a third caller were added that needed collision semantics on a non-evaluator role, there is no test arm to catch a regression. Out of scope for this ticket.

3. **`exec_resolved` is computed once at function entry, not per iteration.** The old code recomputed it inside the loop. Semantically equivalent (env vars don't change), but worth noting for any future reader who wonders why it's outside the loop. Cosmetic.

4. **`family()` returns the empty string on unknown suffixes.** If a future fallback adds a model alias whose family() is empty, the executor-skip would compare empty strings and might unexpectedly skip. The current `family()` table covers sonnet/opus/fable/haiku; an unknown alias would have `family("unknown") = "unknown"` (not empty — it prints the stripped value). So no real risk today; noted as a watchpoint if `family()` is extended.

5. **Plan/R47 ambiguity on the bare-alias path.** R47 sets `MISSION_OVER_RATION=anthropic`, makes `opus` (bucket anthropic) over-ration, expects `pi:ollama/z:cloud`. The new code's `_rs_over` correctly classifies `opus` as bucket anthropic (via `*) printf 'anthropic'`), so the skip happens. The test passes; but a reader who doesn't know `_rs_bucket` falls back to `anthropic` for bare aliases might be surprised. Documented in the function header comment; the test pins the behaviour.

6. **`Co-Authored-By: Claude Opus 5.5` in the commit.** The task brief said the code was written by Anthropic Sonnet; the commit credits Opus 5.5. Not a correctness issue; flagging only because the brief is wrong on this point.

## Suite summary line

```
==== 155 passed, 0 failed ====
```
(Run: `env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_mission_routing.sh`. 47 routing arms including the 9 new R39–R47, plus the unrelated suites — R1, R2, R3, R4, R4b, R4c, R5–R12, R13, R15–R47 — and the registry/role/schedule checks. Plan said "155 passed, 0 failed" — exact match.)

## Base-vs-new arm table (R39–R47 against `285f332a5:tools/launchd/resolve-role-spawn.sh`)

Base scratch copy placed at `tools/launchd/.judge_base_resolver.sh` (next to the real one, so it finds its sibling `derive-planner-lane.sh`). Scratch test at `.judge-scratch/test_r39_r47_vs_base.sh`. For each arm: "base wants" is what the BASE resolver emits (the wrong / buggy output the arm asserts against); "PASS" means the base emits the buggy output, so the new arm would FAIL against base, proving it's non-vacuous. R40/R46 are controls where the head happens to be the correct choice even for the base resolver — they pass against both as a sanity check that the in-budget / bare-alias case still works.

| Arm | Base wants (buggy) | New wants (correct) | New kills? | Vacuous? |
|---|---|---|---|---|
| R39 | `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` | `reroute opus generator-equals-judge` | yes | no |
| R40 | `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` | `reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge` | no | control (in-budget head) |
| R41 | `reroute claude:claude-sonnet-5-5 generator-equals-judge` | `reroute opus generator-equals-judge` | yes | no |
| R42 | `reroute claude:claude-sonnet-4-6 generator-equals-judge` | `reroute opus generator-equals-judge` | yes | no |
| R43 | `reroute   opus   generator-equals-judge` | `reroute opus generator-equals-judge` | yes | no |
| R44 | `reroute  generator-equals-judge` | `reroute pi:ollama/z:cloud generator-equals-judge` | yes | no |
| R45 | `reroute pi:openrouter/x/y generator-equals-judge` | `refuse fail-closed:evaluator-collision-no-fallback` | yes | no |
| R46 | `reroute opus generator-equals-judge` | `reroute opus generator-equals-judge` | no | control (bare alias head) |
| R47 | `reroute opus generator-equals-judge` | `reroute pi:ollama/z:cloud generator-equals-judge` | yes | no |

7 of 9 new arms would fail against the base resolver (R39, R41, R42, R43, R44, R45, R47); 2 are controls (R40, R46). Plan said "7 of the new arms fail with exactly the ticket's wrong outputs, and R40/R46 pass" — exact match.

## Mutation table

11 mutants applied to scratch copies of the resolver under `.judge-scratch/mutants/` (never editing the committed files). Harness runs R39–R47 (the new safety arms) plus four representative parent arms (R15, R19, R20, R32) covering the anthropic-unavailable branch regression. All 11 mutants are killed by at least one arm; mutation score 11/11.

| Mutant | Description | Arms killed |
|---|---|---|
| M1 | Comment out `_rs_over` guard | R39, R45, R47, R19 |
| M2 | Drop family clause, keep equality only | R42, R45 |
| M3 | Drop equality clause, keep family only | R39, R41, R42, R45 |
| M4 | Disable the trim (skip `printf \| sed` pipe) | R43, R44, R45 |
| M5 | Drop empty check (`true` instead of `[ -n "$candidate" ] \|\| continue`) | R44, R45 |
| M6 | Collision call passes `0` instead of `1` | R39, R41, R42, R43, R46 |
| M7 | Ignore `allow_anthropic` (always skip claude/bare) — breaks collision | R39, R41, R42, R43, R46 |
| M8 | Ignore `allow_anthropic` (never skip) — breaks anthropic-unavailable | R20 |
| M9 | Drop the evaluator generator skip entirely | R39, R40, R41, R42, R43, R44, R45, R46, R47 |
| M10 | Drop the `\|\| continue` from the empty check | R44, R45 |
| M11 | Revert collision branch to old head-only behaviour | R39, R41, R42, R43, R44, R45, R47 |

M2 is killed by only 2 of the 9 new arms (R42, R45); the other 7 happen to pass because either the executor's model is in the list literally (R39, R41) so equality suffices, or the candidate is a bare alias / different family entirely (R40, R43, R46) so neither check would skip it. M9 is the broadest single killer (9 arms) — exactly as expected: dropping the entire evaluator skip lets the executor's model through for any case where it appears in the fallback. M11 (the bug-revert mutation) is the integration test of the fix and kills 7 arms.

## Shellcheck comparison

Base (`285f332a5`) vs new (`a4b245c5`) for both files, run with `shellcheck -s bash -f gcc`:

| File | Base findings | New findings | Δ |
|---|---|---|---|
| `tools/launchd/resolve-role-spawn.sh` | 2 (SC2018, SC2019 on line 86) | 2 (SC2018, SC2019 on line 126) | 0 |
| `tools/launchd/test_mission_routing.sh` | 62 (SC1007 ×11, SC1091 ×1, SC2013 ×1, SC2015 ×44, SC2016 ×4, SC2034 ×1) | 62 (same) | 0 |

No new finding codes introduced. The two resolver findings are pre-existing on the `tr 'a-z' 'A-Z'` line (bash 3.2 workaround for `${v^^}`) and shifted from line 86 to line 126 because of the inserted helper. Plan predicted "base resolver 2 (SC2018/SC2019), test file 62" — exact match.

## Contract / bash 3.2 check

- One stdout line, exit 0: `emit` is never called inside `$(...)`. The two call sites use `if candidate=$(_rs_first_eligible ...); then emit "reroute ..."; fi` — the `emit` is outside the subshell, so its `exit 0` ends the parent script. The trailing `emit "refuse fail-closed:..."` runs in the no-eligible case.
- Bash 3.2 compat (rig's `/bin/bash` is 3.2.57): no associative arrays, no `${v,,}`, no `${v^^}`, no `[[ ... ]]`, no `mapfile`/`readarray`. `/bin/bash -n` parses both files cleanly on 3.2.57.
- `set -u` interaction: `${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}` and similar nested `${VAR:-default}` patterns keep unset access safe.

## Scope/policy check

- **List order:** `_rs_first_eligible` walks the list in declared order with the same `%%,*` / `#*,` advance as before. ✓
- **Bucket map `_rs_bucket`:** byte-identical to base (verified by `diff`). ✓
- **Thresholds:** no numeric thresholds; the only "threshold" is the over-ration set membership, unchanged. ✓
- **Env vars read:** set is identical (`MISSION_ANTHROPIC_AVAILABLE`, `MISSION_EVALUATOR_FALLBACK`, `MISSION_EXECUTOR_MODEL`, `MISSION_EXECUTOR_RESOLVED`, `MISSION_OVER_RATION`). No new vars added. ✓
- **`family()`:** unchanged. ✓
- **`_rs_over()`:** unchanged. ✓
- **`emit_recipe()`:** unchanged. ✓
- **Anthropic-unavailable branch behaviour (R15–R38):** semantically byte-for-byte equivalent. The new helper, called with `allow_anthropic=0`, performs the same checks in the same order: trim → claude:/bare skip → over-ration skip → evaluator executor/family skip. The only observable difference is that the helper captures stdout into the variable and the caller emits, instead of emitting inside the loop — this is observably equivalent (same first eligible wins, same trailing refuse). R15–R38 all pass against the new resolver under clean env.

## Docs check

- `.claude/skills/mission-control/resources/gate-3-route.md` and `.agents/skills/mission-control/resources/gate-3-route.md` are byte-identical (`cmp` → identical). ✓
- Doc addition (lines 64–66 in the new file):
  > `Gate-4 row. The target is the first entry of `$MISSION_EVALUATOR_FALLBACK` that is in ration and`
  > `not the executor's model family (bare aliases and `claude:` entries count, since Anthropic is up);`
  > `with none, the resolver emits `refuse fail-closed:evaluator-collision-no-fallback`.`

  Matches the code: helper with `allow_anthropic=1` covers "bare aliases and `claude:` entries count"; checks `_rs_over` → "in ration"; checks family/equality → "not the executor's model family"; returns 1 with no eligible → trailing `emit "refuse ..."`. ✓
- Changelog fragment `changelogs/unreleased/2026-12-13-evaluator-reroute-ration-gate.md`: accurate. Title, root-cause summary (over-ration head + executor-family model both passable in base), fix summary (shared walk with allow_anthropic=1 on collision), and ticket/test references all correct. ✓

## Risk and consumer note (from plan §7)

- Only gate-3-route.md + .agents mirror reads resolver output; no code parses the reroute target or assumes it is the list head. The fix changes WHAT the head can be; downstream consumers that consumed the previous (buggy) head now get a non-buggy one — strictly safer.
- `spawn-pin-hook.sh` §10 emits its own `deny:generator-equals-judge` comparing `PIN = EXEC_RESOLVED`; it does not read the resolver. Unaffected.
- `design_docs/implemented/v0_35_0/m-spawn-pin-enforcement-sprint-plan.md:129` ("`<alias>` is that head") is historical and now contradicts the new behaviour; the plan explicitly says leave it. Noted but not in scope.

## Test file size

`tools/launchd/test_mission_routing.sh`: 877 lines (under the 1200 must-split threshold). Plan said 828 → ~880 — actual 877. ✓

## What would change my verdict to FAIL

- Any new shellcheck finding code introduced by the diff.
- Any of the 47 routing arms failing under clean env.
- Any of the 11 mutants surviving.
- A bucket/threshold/env-var change.
- `cmp` failing between the two gate-3-route.md files.
- A semantic change to the anthropic-unavailable branch (R15–R38).

None of these hold. The fix is correct and tight.

## STRONGEST OBJECTION to landing this change

The diff relies on a stringly-typed `allow_anthropic` flag (`"0"` or `"1"`) that is easy to misuse by a future caller who forgets the argument or passes the wrong value. The function's safer default (anything not equal to `"1"` behaves as the stricter anthropic-unavailable mode) means a future caller adding a third caller who wants collision semantics on a non-evaluator role could easily end up with the safer-but-wrong semantics and silently regress, because the helper does not validate its argument. A named-flag pair of wrappers (`_rs_first_eligible_collision` / `_rs_first_eligible_anthropic_unavailable`) would make the caller's choice self-documenting and would shift the safety property from "do not pass the wrong string" to "use the named entry point". This is a style objection, not a correctness one — the change as written is correct and well-tested — and I would not block landing on this basis. But if a third caller ever appears, this is the design seam that will hurt first.
