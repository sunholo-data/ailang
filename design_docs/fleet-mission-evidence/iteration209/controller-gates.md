# Iteration 209: controller gates, run outside the codex sandbox

All runs are on darwin/arm64 under /bin/bash 3.2.57 with `env -i HOME PATH TMPDIR`. The parent shell's MISSION_* exports break unrelated arms (see the F5 note below).

## Repro at base ff093335f
- Ticket env (planner opus, executor claude:claude-sonnet-5-5, evaluator sonnet, fallback `pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus`, openrouter over ration): `reroute opus generator-equals-judge`.
- Control, MISSION_EXECUTOR_RESOLVED=opus: `agent-tool sonnet declared:alias-pin`.

## Baseline at ff093335f (plan slot)
- test_mission_routing.sh: `==== 157 passed, 0 failed ====`
- test_agents_skills_sync.sh: `==== 7 passed, 0 failed ====`

## After c98c59e5b (exec slot, after the controller ran sync-agents-skills.sh; the codex sandbox had refused the .agents write)
- Mirror cmp: identical. bash -n: both scripts OK.
- test_mission_routing.sh: `==== 170 passed, 0 failed ====`. New arms R48–R60: 13 PASS.
- test_agents_skills_sync.sh: `==== 7 passed, 0 failed ====`
- test_spawn_pin_hook.sh: `==== 30 passed, 0 failed ====`
- make test-launchd-drivers: rc 0, `run-suites: all 67 suites passed`, `launchd drivers: tests + bash 3.2 syntax OK`.

## After 69f3be00e (judge follow-up: R61, R62, hook-deny guidance)
- test_mission_routing.sh: `==== 172 passed, 0 failed ====`. Sync 7/0. Mirror identical.
- Mutant m61 (accept a legacy arg regardless of count) → 171/1, killed by R61 only.
- Mutant m62 (refuse the unflagged default with no executor lane) → 171/1, killed by R62 only. Resolver restored; cmp OK.

## F4 measurement (hook keys on the pin, not the requested model)
With MISSION_EVALUATOR_MODEL=sonnet, MISSION_EXECUTOR_RESOLVED=sonnet and MISSION_PLANNER_RESOLVED=opus, spawn-pin-hook.sh answered `deny deny:generator-equals-judge` for requested models opus, haiku and sonnet.

## F5 (round-1 judge saw test_spawn_pin_hook fb2 fail)
- judge-1 slot under env -i: 30/0. exec-1 slot under env -i: 30/0.
- judge-1 slot without env -i: 29/1, `FAIL: fb2 dead pin but a LIVE earlier chain entry still denies`.
- So the failure is caused by the ambient MISSION_* variables, not by the code.
