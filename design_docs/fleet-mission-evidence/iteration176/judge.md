# Iteration 176 — independent evaluator (Agent tool, model=sonnet, MISSION-ROLE: evaluator, foreground)

Judge slot: `~/.ailang-slots/ailang/fleet/judge-1` at `e83605d21`. 74,503 tok, 16 tool calls, 214 s. Brief carried the ticket, file list, real-data locations and the rubric; not the controller's verdict.

**VERDICT: PASS — 86/100** (correctness 37/40, test quality 20/25, safety/fail-closed 18/20, scope/docs 11/15). 0 BLOCKING.

Q1 (real #392 data, old vs new jq programs, not the fixture): old code adds a new `nightly comment:392:<id>` row per report (the ticket's wake); new code gives byte-identical rows for the last five reports (`7403225176`…`7452115521`, all `ui-theme-check basis-gate`); the n=40 slice (7 reds) gives a different targets row, so a changed red still wakes.

Findings (all NON-BLOCKING):
1. Mutant `s/map(select(length > 0))/./` survives (rc 0). Matters only for a double/trailing space in the target list; without the filter that case falls back to report identity (the safe direction).
2. Two behaviour-equivalent survivors: `elif .id == 0` → `elif false` (row label becomes `comment:392:0`, hash stable); dropping the `nightly issue:N` row (report rows already carry the issue number).
3. Design note: a persisting red with an unchanged target set no longer wakes by itself — the intended fix. Closing the issue, old-format, truncated or duplicate-line reports still wake. `(3) a b a` hashes like `(2) a b`.
4. Plumbing safe on reading: body via `tojson` (no raw tabs/newlines in the TSV field), `--slurpfile` avoids argv limits; all original fail-closed validations unchanged.
5. Scope: 13 files, all in fleet Authority.

Mutation drills (one-line sed on the helper, restored and `cmp`-clean each time):

| Mutant | rc | FAIL line |
|---|---|---|
| `max_by(.id)` → `min_by(.id)` | 1 | `FAIL nightly failure comment did not move hash` |
| drop `select(length > 0)` | 0 (survived) | — |
| `unique` → `sort` | 1 | `FAIL duplicate nightly target moved hash` |
| drop the opening-body append | 1 | `FAIL new nightly issue read: … no report starts with The nightly` |
| kind keeps the SHA (drop `sub`) | 1 | `FAIL repeated nightly target set moved hash` |
| `elif .id == 0` → `elif false` | 0 (equivalent) | — |
| `if length == 1` → `length >= 1` | 1 | `FAIL duplicate target lines did not use nightly report identity` |
| drop `nightly issue:` row | 0 (equivalent) | — |

UNMEASURED by the judge: `--mutations` mode (run by the controller instead); helper end-to-end against live `gh`.

## Controller re-derivation of Q1 (second route)
Extracted the committed helper's comments jq program verbatim (`newprog.jq`) and ran it on prefixes of the live #392 comment list with the live issue body as `--slurpfile opening`: sorted-row sha for n=55,56,57,58,59 = `f1572d4c1a1e` (identical), n=40 = `5acb597fddb8` (differs). n=59 rows: `nightly issue:392`, `nightly body:392`, `nightly comment:392:6731400466` (the one golden report, no targets line), `nightly targets:392:["The nightly make test (rig/full) failed on main",["basis-gate","ui-theme-check"]]`.
