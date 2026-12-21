VERDICT: PASS 88/100 · RESOLVE 55%

Scores: Correctness vs ticket 24/30 · Tests 23/25 · Scope/regressions 19/20 · Accuracy of claims 13/15 · Code quality/Bash 3.2 9/10

## Facts checked against code
- Default idle = 10 min: agy.go:288-293 (`idleTimeout := task.IdleTimeout; if ==0 {10*time.Minute}`). cmd/ailang/exec.go:396-402 builds the Task with Timeout only; IdleTimeout is never set, so 10 min applies locally. `--timeout 30m` is the hard timer only (agy.go:~318). Claim confirmed.
- Only stdout lines refresh `lastActivity` (agy.go:272-276). stderr is drained without refreshing. Shell child output and wrapper heartbeats never reach it. Confirmed.
- Ticker = idle/4 (2.5 min), strict `since > idleTimeout`: detection lands ~10-12.5 min. 11m19s fits. Prompt says "about 10 minutes", which is conservative and acceptable.
- `.error` = "agy produced no output for <dur>" (agy.go:334-335). Matches the recipe.
- Local `--json` (exec.go:298-309) emits only success/output/error/input_tokens/output_tokens/cost_usd/duration_ms/num_turns. No finish_reason, no cost_provenance. The recipe wording ("when present", `.error` as the primary key) is correct. The old recipe line (read .finish_reason/.cost_provenance) was wrong, so this is a real fix.

## Gates (worktree root, outside sandbox, foreground, /bin/bash 3.2)
- test_agy_directive.sh rc=0 `agy directive: 26 passed, 0 failed`
- test_agy_lane.sh rc=0 `ALL PASS test_agy_lane.sh`
- test_agents_skills_sync.sh rc=0 `==== 7 passed, 0 failed ====`
- bash -n lib/agy-directive.sh rc=0 silent
- git diff --check HEAD~1 HEAD rc=0; scripts/check_changelog.sh: 10 fragments valid.

## Mutation tests (copies under .fleet_i211_judge/mut-k; nothing in tree mutated)
| # | Mutant | rc | Arms failed |
|---|---|---|---|
| 1 | "do not count" -> "count" (numbers kept) | 1 | D08, D25 (killed) |
| 2 | drop idle_minutes from python argv | 1 | 21 arms (D01-D13,D17-D25): loud, killed |
| 3 | recipe budget paragraph moved after launch fence (into item 3) | 1 | D26 (killed) |
| 4 | Go default 10->12 min | 1 | D08, D24, D25, D26 (killed) |
| 5 | Go default as `600 * time.Second` | 2 | INSTRUMENT FAILURE D24 on stderr, exit before D08 (killed) |
| 6 | commented-out decoy `// idleTimeout = 10*time.Minute` plus real 9 min | 1 | D08, D24, D25, D26 (killed; decoy not picked up, no vacuous pass) |
| 7 | helper "under 7" -> "under 12" | 1 | D08, D25 (D24 survives by design: it only checks the ceiling line and go>7) |
| 8 | recipe drops the `.error` string disposition | 1 | D26 |
| 9 | recipe budget 7 -> 9 | 1 | D26 |
| 10 | recipe "Leave any gate" -> "Include any gate" | 1 | D26 |
| 12 | preamble lines reordered (boundary sentence moved between) | 1 | D08, D25 |
| 13 | heartbeat sentence half deleted | 1 | D08, D25 |
Survivors: none whole-suite. Only partial: #7 not caught by D24 (caught by D08/D25). D26 reads only the `.claude` copy; the `.agents` mirror is guarded by test_agents_skills_sync (passes, byte-identical diff).

## lint regression
`lint --allow-exec $D/bin/tool <file>` on a directive naming that binary: new rc=0, base rc=0 (identical). Without allow: rc=3 `agy-outside: .../bin/tool`. A directive mentioning /etc/passwd still rc=3 with the allowance. The argv shift to `file, idle_minutes, *allowed` is correct; dropping idle_minutes (mut 2) fails loudly, so argv drift cannot go unnoticed. No regression.

## Findings
- F1 (non-blocking) Prompt asks the model to judge "gates that may reach this budget" but gives no duration list. The model cannot time commands, and the recipe says "leave out any gate that may take 7+ minutes" without telling the controller which gates those are. `make play-quick` (~8 min under load) is not named anywhere in the recipe or prompt, so a controller writing the directive must already know. A model told "keep each shell call under 7 minutes" might still run play-quick if the directive asks for it. The controller-side rule helps, the model-side rule alone does not. Largest reason RESOLVE is 55% and not higher.
- F2 (non-blocking) "One tool call with no agy stream output for about 10 minutes" conflates two things for a model: it sees "tool call", but the watchdog is any silence on agy's stdout (including long silent thinking). Accurate enough for the ticket; slightly narrow.
- F3 (non-blocking) 7 minutes is a judgment, not derived: 3 min margin on the ~8 min incident vs 10 min nominal / 12.5 max detection. Ironically play-quick at ~8 min under load would exceed it, so the rule works only because it excludes that gate. Reasonable; a tighter 5 would not change the ticket outcome.
- F4 (non-blocking) Residual (watchdog counting child output, or `ailang exec --idle-timeout`) is stated in the commit message and plan only. Not in the changelog fragment, the recipe, or a filed message/ticket. It is correctly marked out of Authority, not silently dropped, but unrouted. Recommend a message to the core inbox.
- F5 (nit) D08 failure no longer prints the got/expected diff (intentional per plan); makes golden debugging harder. The recipe line "Read `.success`, ..." is long (>100 cols).
- Scope: changed files = tools/launchd/**, .claude/skills/mission-*/**, .agents/skills/mission-*/**, changelogs/** only. No internal/executor or cmd/ailang touched. Within Authority.
- Bash 3.2: `[[ =~ ]]`, no assoc arrays/`${v,,}`; suite ran under /bin/bash 3.2 fine.

## RESOLVE
55%. The documentation half is accurate, tested and sound, and the controller now defers long gates and handles the idle-kill signal correctly. But it relies on the controller/model recognizing which gates are long (F1); the watchdog is unchanged, so one over-7-min shell call by a model that ignores the advice still ends the run.
