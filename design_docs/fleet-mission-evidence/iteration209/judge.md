# Judge report, fleet iteration 209 (commit c98c59e5b)

Score: 88/100. PASS. RESOLVE: yes, 90% confidence.

## Verified
- Ticket case, ran base vs head with the ticket's env (planner opus, executor claude:claude-sonnet-5-5, evaluator sonnet, fallback opus,codex).
  - Base `evaluator`: `reroute opus generator-equals-judge`.
  - Head `evaluator`: `reroute opus generator-equals-judge` (unchanged default).
  - Head `evaluator --generator planner`: `agent-tool sonnet declared:alias-pin`.
  - Opus pin with `--generator planner` reroutes to sonnet. MODEL-only planner lane works. Anthropic-unavailable walk works.
- Differential base vs head, bash 3.2.57, 17,280 env/arg combinations (/tmp/fleet_i209/diff.sh).
  - Roles: evaluator, designer, executor, planner, bogus, empty.
  - Args: none, doc.md, -x, "a b", --generator variants.
  - Env: pins, executors, AVAILABLE 0/1, fallbacks, over-ration.
  - 1770 differences, all in `evaluator` with flag or odd args, none in the default/doc/empty/other-role cases.
  - Output was exactly 1 line with rc 0 in every case; no "NOT ONE LINE" hits. This covers `--generator ''` (generator-unknown), `--generator planner extra`, `--generator=planner` and `--generator` alone (generator-arguments), and set -u.
  - Diff categories:

| Evaluator args | Head result | Count |
|---|---|---|
| `a b`, `-x`, `--generator`, `--generator=planner`, `--generator planner extra` | generator-arguments | 240 each |
| `--generator nope`, `--generator ''` | generator-unknown | 240 each |
| `--generator executor`, executor lane unset | generator-lane-missing | 60 |
| `--generator planner` | the intended behaviour change | 30 |
- Routing policy is unchanged. No chain, lane or ration edit; `emit_recipe`/`_rs_over` are untouched. The diff is limited to the generator lane source.
- Tests: `env -i ... /bin/bash tools/launchd/test_mission_routing.sh` gives `==== 170 passed, 0 failed ====`. `test_agents_skills_sync.sh` gives `==== 7 passed, 0 failed ====`.
- The `.agents` mirror is byte-identical (diff of gate-3-route.md).
- `scripts/changelog_fold.sh --check`: "3 changelog fragment(s) valid". The fragment is well formed.
- Callers: only skill docs and `spawn-pin-hook.sh` (message text only). Nothing in `tools/`, `scripts/`, `internal/` or `cmd/` parses a multi-arg `evaluator` call.

## Mutation drills (suite arms that fail)
| Mutant | Killed by |
|---|---|
| m1 alias check compares executor | R48 R52 R53 R54 |
| m2 fallback walk compares executor | R27 R31 R51 R53 R54 R59 |
| m3 drop lane-missing refuse | R56 |
| m4 legacy-arg guard `!= -*` removed | R55 |
| m5 drop MODEL fallback | R4 R4b R4c R27 R31 R54 |
| m6 walk literal only, no family | R35 R42 R45 R53 R59 |
| m7 planner mapped to designer | R48 R51 R53 R54 R59 |
| m8 drop `$#` -ne 3 | R55 R57 |
| m9 alias check literal not family | 13 arms (R39-R47, R49, R4c, R53, R60) |
| m10 unknown generator maps to executor | R50 |
| m12 default generator is planner | 18 arms |
| m13 executor flag maps to planner | R58 |
| m11 drop `$3 = --generator` guard | SURVIVES. Behaviour change is only the token (arguments vs unknown); both refuse, so equivalent in effect. |
| m14 legacy branch ignores arg count (`evaluator doc extra` accepted) | SURVIVES |
| m15 lane-missing refuse fires for the default (no flag) too | SURVIVES |

## Findings
| id | severity | evidence | fix |
|---|---|---|---|
| F1 | NON-BLOCKING | m14 and m15 survive. The arms do not pin that `evaluator doc extra` is refused, or that the default stays permissive with no executor lane. | Add two arms (about 4 lines each). |
| F2 | NON-BLOCKING | Behaviour tightening: `evaluator -x` and `evaluator a b` were accepted by base and now refuse. The 480 diff cases confirm it. No in-tree caller does this. | Documented in the commit message only; acceptable. |
| F3 | NON-BLOCKING | Seam: `spawn-pin-hook.sh` step 10 compares the evaluator pin to the executor by exact string, so it cannot see `--generator`. Two effects: it can deny a judge the resolver approved (when `MISSION_EXECUTOR_RESOLVED` equals the bare pin), and it cannot enforce generator != judge for a plan author. Leaving it untouched is an honest, documented residual and is not a defect of this commit, but the ticket's protection is advisory (controller-followed) until the hook learns the generator. | Follow-up ticket: hook reads an optional generator env or marker. |
| F4 | NON-BLOCKING | gate-3-route.md hook-deny guidance says the fallback must be "outside the author's family". In the deny case the pin collided with the executor, so the fallback should also avoid the executor's family when the executor is live. The fallback may also be a bare alias that the hook step 9 then judges. | Reword to "outside the author's and the executor's family". |
| F5 | NON-BLOCKING | `test_spawn_pin_hook.sh` shows `29 passed, 1 failed` (fb2). The hook and its test are untouched by this commit, so I treat it as pre-existing; I did not run it on base. | None for this commit. |

No BLOCKING findings. The skill paragraph reads correctly with the sentence that follows it. The (B) amendment holds: it says "never land without a judge".

## Strongest objection to landing
The fix is advisory. The hook still enforces generator != judge only against the executor, so a controller that omits `--generator planner` (or an LLM that ignores the doc) still gets the ticket's wrong judge and nothing blocks it. This is documented, but the ticket is resolved at the resolver layer only.

## Suite lines
- test_mission_routing.sh: `==== 170 passed, 0 failed ====`
- test_agents_skills_sync.sh: `==== 7 passed, 0 failed ====`
- test_spawn_pin_hook.sh: `==== 29 passed, 1 failed ====` (fb2, untouched code)
- changelog_fold.sh --check: "3 changelog fragment(s) valid"

Slot restored (`git status --porcelain` empty).
