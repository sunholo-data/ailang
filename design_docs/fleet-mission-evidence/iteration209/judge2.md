# Judge round 2, iteration 209 (ff093335f..69f3be00e)
Score 92/100, PASS. RESOLVE: yes, 92% confidence.

## Change list
Your 3-item list is complete: `git diff --stat c98c59e5b 69f3be00e` shows exactly 4 files (R61/R62 in the routing suite, gate-3-route.md in .claude and .agents, the changelog line). No resolver change.

## Re-measured (env -i, /bin/bash)
- test_mission_routing.sh: `==== 172 passed, 0 failed ====`
- test_agents_skills_sync.sh: `==== 7 passed, 0 failed ====`
- test_spawn_pin_hook.sh under env -i: `==== 30 passed, 0 failed ====`. Without env -i: `29 passed, 1 failed` (fb2 "got: allow"). The failure is caused by the ambient MISSION_* environment, so F5 is an instrument artifact.
- .claude and .agents gate-3-route.md are identical (diff silent, "mirror-same" printed).

## Findings
- F1 CLOSED. R61 and R62 exist (suite lines 738-747). Mutation drills on a scratch edit of resolve-role-spawn.sh:
  - Mutant A: legacy branch accepts any arg count (`[[ "$2" != -* ]]` only). Only R61 fails: `got: agent-tool sonnet declared:alias-pin`; 171/1.
  - Mutant B: lane-missing refuse fires for the unflagged default too. Only R62 fails: `got: refuse fail-closed:generator-lane-missing`; 171/1.
  - Original restored from /tmp/rrs.orig after each; the slot is clean.
- F2 NOT-A-DEFECT. The tightening of `-x` and `a b` to refuse is intended and documented, and the round-1 differential found no in-tree caller. R61 now pins it.
- F3 OPEN, non-blocking, correctly out of scope. spawn-pin-hook step 10 compares by exact string against the executor and cannot see the generator. The protection against a wrong planner judge is controller-followed, not hook-enforced. Hook-side generator awareness needs a follow-up ticket. The skill text now describes this seam honestly.
- F4 CLOSED. I ran spawn-pin-hook.sh with MISSION_CONTROL_ACTIVE=1, a scratch HOME, MISSION_EVALUATOR_MODEL=sonnet, MISSION_EXECUTOR_RESOLVED=sonnet and fallback "opus,codex:gpt-6". Requesting opus, haiku and sonnet gave `deny:generator-equals-judge ... evaluator alias 'sonnet'` for all three; the denial names the pin, not the requested model. The control (executor opus) allowed sonnet with `allow:alias-pin`, so the instrument can allow. The new wording (spawn the first provider-pinned fallback under its own recipe, skip bare aliases) is therefore correct. It fits its neighbours: the preceding sentence names the hook's exact-string compare, and "Never override the hook, never land without a judge" follows. The spawn-pin-hook step 9 comment confirms that provider entries run through recipes, not the Agent tool.
- F5 NOT-A-DEFECT (see above).

## Residual nits, not blocking
- If $MISSION_EVALUATOR_FALLBACK has no provider-pinned in-ration entry, the guidance leaves only "never land without a judge" and no concrete escape. This is an unusual configuration.
- F3's hook seam remains.

Slot restored: `git status --porcelain` empty.
