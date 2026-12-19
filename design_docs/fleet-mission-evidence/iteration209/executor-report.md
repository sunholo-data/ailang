## Iteration 209 — implementation verified, mirror update blocked

The resolver now selects the generator role correctly. All 170 routing tests pass, including R48–R60. Every mutation produced its expected failures.

The sole outstanding change is the `.agents` skill mirror. The sandbox denied writes to that directory, and the escalation request returned `Rejected("approval request failed")`. The prescribed sync script succeeded on an isolated scratch copy.

### File changes

| File | Change |
|---|---|
| `tools/launchd/resolve-role-spawn.sh` | Added generator selection, argument validation and legacy positional compatibility. Both fallback paths use the selected author's lane. |
| `tools/launchd/test_mission_routing.sh` | Added R48–R60. |
| `.claude/skills/mission-control/resources/gate-3-route.md` | Applied Amendment B and planner-specific evaluator instructions. |
| `.agents/skills/mission-control/resources/gate-3-route.md` | Generated and verified in scratch. Live update blocked. |
| `changelogs/unreleased/2026-12-19-evaluator-generator-role.md` | Added release note covering R48–R60 and legacy arguments. |

## Verification

**Baseline** — exit 0 for both suites.

```text
ff093335f
GNU bash, version 3.2.57(1)-release (arm64-apple-darwin25)
==== 157 passed, 0 failed ====
==== 7 passed, 0 failed ====
```

Baseline and final routing stderr had identical diagnostic counts.

```text
   4 _mc_canon_id:
   1 _mc_export_mission_registry:
   4 _mc_is_demoted:
   4 _mc_ration_refuses:
   1 _mc_spawn_over_ration:
```

**Pre-fix regression run**

```text
==== 160 passed, 10 failed ====
```

**Final worktree gates**

```text
resolve-role-spawn.sh bash -n: exit 0
test_mission_routing.sh bash -n: exit 0
==== 170 passed, 0 failed ====
==== 6 passed, 1 failed ====
mirror cmp rc=1
old PASS rows cmp rc=0
old test text cmp rc=0
spawn hook cmp rc=0
spawn hook test cmp rc=0
```

The sync failure is the stale mirror. Running the prescribed script on the isolated copy produced the required result.

```text
scratch mirror cmp rc=0
==== 7 passed, 0 failed ====
```

Generated mirror available at [gate-3-route.md](.fleet_i209/sync-proof.9U4TWj/.agents/skills/mission-control/resources/gate-3-route.md).

## Mutation proof

```text
ignore rc=1 kills=R48,R51,R53,R54,R56,R59 7 passed, 6 failed
alias rc=1 kills=R48,R52,R53,R54 9 passed, 4 failed
default rc=1 kills=R49,R60 11 passed, 2 failed
unknown rc=1 kills=R50 12 passed, 1 failed
walk rc=1 kills=R51,R53,R54,R59 9 passed, 4 failed
raw rc=1 kills=R54 12 passed, 1 failed
args rc=1 kills=R55,R57 11 passed, 2 failed
missing rc=1 kills=R56 12 passed, 1 failed
executor rc=1 kills=R58 12 passed, 1 failed
legacy rc=1 kills=R60 12 passed, 1 failed
fixed rc=0 kills= 13 passed, 0 failed
```

The `default` mutant necessarily kills R60 as well as R49 because both exercises require identical default-author routing under Amendment A.

## Hook probe

All six results match the plan.

```text
claude:claude-sonnet-5-5 before | reroute opus generator-equals-judge | allow allow:alias-pin
claude:claude-sonnet-5-5 after | agent-tool sonnet declared:alias-pin | allow allow:alias-pin
sonnet before | reroute opus generator-equals-judge | deny deny:generator-equals-judge
sonnet after | agent-tool sonnet declared:alias-pin | deny deny:generator-equals-judge
opus before | agent-tool sonnet declared:alias-pin | allow allow:alias-pin
opus after | agent-tool sonnet declared:alias-pin | allow allow:alias-pin
```

Additional compatibility probes matched the plan.

```text
agent-tool sonnet declared:alias-pin
agent-tool sonnet declared:alias-pin
refuse fail-closed:generator-unknown
refuse fail-closed:generator-unknown
refuse fail-closed:generator-unknown
refuse fail-closed:generator-unknown
recipe codex:b declared:provider-pin
```

## Gate 3 paragraph

The original replacement span was verified at lines 58–71 inclusive. The continuation begins at line 72.

**Before**

```markdown
**Spawn pattern (heavy roles) — run the resolver, follow its output VERBATIM.** For each role run
`tools/launchd/resolve-role-spawn.sh <role> [<design-doc>]`. Its output is exactly one line,
`<path> <value> <reason-token>`; do not second-guess it. `agent-tool <alias>` → spawn
`Agent(subagent_type="general-purpose", model="<alias>", …)`. `recipe <provider:model>` → the
Agent tool is NOT a valid path for that role; use the cross-provider recipe below.
`reroute <alias> generator-equals-judge` → spawn the named re-route target and say so in the
Gate-4 row. The target is the first entry of `$MISSION_EVALUATOR_FALLBACK` that is in ration and
not the executor's model family (bare aliases and `claude:` entries count, since Anthropic is up);
with none, the resolver emits `refuse fail-closed:evaluator-collision-no-fallback`.
`reroute <provider:model> anthropic-unavailable` (D-FLEET-24 A; only when the driver set
`MISSION_ANTHROPIC_AVAILABLE=0`, i.e. a codex or pi controller, and the role is a bare alias) → the
first entry of `$MISSION_<ROLE>_FALLBACK` that is provider-pinned, not `claude:`, in ration, and
(evaluator only) not the executor's model family; run it under its own lane recipe, not the Agent
tool, and name the reroute in the Gate-4 row. `refuse fail-closed:anthropic-unavailable-no-fallback`
is an ordinary `refuse`. `refuse …` → that role is a routing **FAILURE**, not a FLAG: record the reason token
VERBATIM and continue the iteration without the role rather than spending un-budgeted opus.
```

**After**

```markdown
**Spawn pattern (heavy roles) — run the resolver, follow its output VERBATIM.** Run
`tools/launchd/resolve-role-spawn.sh <role>`, appending `<design-doc>` only for the planner.
The evaluator defaults to judging the executor. When judging another role's work, pass
`--generator <role>` for that one author (`planner`, `designer` or `executor`). For a plan,
including a planner-only fire, run `tools/launchd/resolve-role-spawn.sh evaluator --generator planner`.
If the spawn hook denies that judge (`deny:generator-equals-judge`: the hook compares the evaluator
pin to the executor by exact string and cannot see `--generator`), record the denial in Gate 4
and spawn the first entry of `$MISSION_EVALUATOR_FALLBACK` that is in ration and outside the author's
family, under its own lane recipe. Never override the hook, and never land without a judge.
Follow the single output line verbatim. `agent-tool <alias>` → spawn
`Agent(subagent_type="general-purpose", model="<alias>", …)`. For `recipe <provider:model>`,
use the cross-provider recipe below.
`reroute <target> generator-equals-judge` → spawn the named target and record it in Gate 4.
It is the first in-ration entry of `$MISSION_EVALUATOR_FALLBACK` outside the author's model
family, including bare aliases and `claude:` entries while Anthropic is up. With none, expect
`refuse fail-closed:evaluator-collision-no-fallback`.
`reroute <provider:model> anthropic-unavailable` (D-FLEET-24 A, bare alias with
`MISSION_ANTHROPIC_AVAILABLE=0`) → use the named provider's recipe and record it in Gate 4.
This is the first in-ration provider pin outside `claude:` in `$MISSION_<ROLE>_FALLBACK`,
excluding the author's family for evaluators. `refuse fail-closed:anthropic-unavailable-no-fallback`
is an ordinary `refuse`. `refuse …` → that role is a routing **FAILURE**, not a FLAG: record the reason token
VERBATIM and continue the iteration without the role rather than spending un-budgeted opus.
```

## Final git status

```text
 M .claude/skills/mission-control/resources/gate-3-route.md
 M tools/launchd/resolve-role-spawn.sh
 M tools/launchd/test_mission_routing.sh
?? .fleet_i209/
?? changelogs/unreleased/2026-12-19-evaluator-generator-role.md
```

```text
 .../mission-control/resources/gate-3-route.md      | 34 +++++++-----
 tools/launchd/resolve-role-spawn.sh                | 39 +++++++++++---
 tools/launchd/test_mission_routing.sh              | 61 ++++++++++++++++++++++
 3 files changed, 113 insertions(+), 21 deletions(-)
```

No disagreements with the amended routing policy. The mutation matrix adjustment is explained above. No git write operations or message commands were run.

**Controller handoff:** the remaining worktree gate requires running `tools/launchd/sync-agents-skills.sh` with write access to `.agents`. Full acceptance remains pending that operation.