# Iteration 196 plan — generator-equals-judge reroute walks the fallback list under the sibling branch's rules

Planner: Agent tool `model=opus`, `MISSION-ROLE: planner` (codex planner lane over daily ration, handed to opus by the driver). Prototype on a /tmp copy of the resolver: R1–R38 plus the nine new arms R39–R47 pass on bash 3.2.57 (49/49). Against the HEAD resolver, 7 of the new arms fail with exactly the ticket's wrong outputs, and R40/R46 pass, as controls should.

## 1. Code change — `tools/launchd/resolve-role-spawn.sh`

Choice: ONE shared walk helper used by BOTH reroute branches. The bug is two copies of one walk that drifted apart. The diff is about +46/−29 and removes the duplicate loop, so the existing R15–R38 arms now guard the same ration, family and trim code as the new arms.

(a) Insert after `family()` and before `ROLE=${1:-}`:

```bash
# _rs_first_eligible <comma-list> <allow-anthropic:0|1> — print the first entry of the
# list, in declared order, that a spawn may use, and return 0; return 1 if none is.
# One walk for both reroute arms (2026-12-13: the generator-equals-judge arm took the
# list head blind and rerouted onto an over-ration bucket or back onto the executor's
# own model). Eligible: non-empty after trimming; with allow-anthropic=0, provider-
# pinned and not claude:*; not on an over-ration bucket (a bare alias is bucket
# anthropic via _rs_bucket); for the evaluator, not the executor's model or family.
_rs_first_eligible() {
  local remaining="$1" allow_anthropic="$2" candidate exec_resolved
  exec_resolved="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
  while [ -n "$remaining" ]; do
    candidate=${remaining%%,*}
    case "$remaining" in
      *,*) remaining=${remaining#*,} ;;
      *) remaining= ;;
    esac
    candidate=$(printf '%s' "$candidate" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
    [ -n "$candidate" ] || continue
    if [ "$allow_anthropic" != "1" ]; then
      case "$candidate" in
        claude:*) continue ;;
        *:*) ;;
        *) continue ;;
      esac
    fi
    if _rs_over "$candidate"; then
      continue
    fi
    if [ "$ROLE" = "evaluator" ]; then
      if [ "$candidate" = "$exec_resolved" ] || \
         [ "$(family "$candidate")" = "$(family "$exec_resolved")" ]; then
        continue
      fi
    fi
    printf '%s' "$candidate"
    return 0
  done
  return 1
}
```

(b) Anthropic-unavailable branch: replace the whole `remaining=…` / `while … done` loop with

```bash
      if candidate=$(_rs_first_eligible "${!_fb:-}" 0); then
        emit "reroute $candidate anthropic-unavailable"
      fi
```

Keep the `_fb=` line above it and `emit "refuse fail-closed:anthropic-unavailable-no-fallback"` below it. `emit` stays OUTSIDE the `$(…)` subshell so its `exit 0` still ends the script.

(c) Collision branch: replace the `FALLBACK=…` / `head=…` / emit lines with

```bash
        # Anthropic is available here, so claude:* and bare aliases are eligible.
        if candidate=$(_rs_first_eligible "${MISSION_EVALUATOR_FALLBACK:-}" 1); then
          emit "reroute $candidate generator-equals-judge"
        fi
        emit "refuse fail-closed:evaluator-collision-no-fallback"
```

The `[ "$(family "$PIN")" = "$(family "$EXEC_RESOLVED")" ]` guard around it stays. Bash 3.2 safe; one output line; exit 0. An empty entry in the unavailable branch behaves as before.

## 2. New arms — `tools/launchd/test_mission_routing.sh`

Highest existing arm is R38. Insert R39–R47 straight after it, before `# --- M2 SPAWN-PIN HOOK WIRING`. Write empty ration as `MISSION_OVER_RATION=''` (the bare form adds SC1007 findings).

```bash
# R39-R47: the generator-equals-judge reroute walks MISSION_EVALUATOR_FALLBACK with the
# same eligibility as the anthropic-unavailable walk (World iter-524 ticket
# resolver:evaluator-reroute-ignores-over-ration), except that claude:* entries and bare
# aliases stay eligible because Anthropic is available on this branch.
out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION="codex openrouter google" \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK=pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus "$RESOLVE" evaluator)
want "R39 collision reroute skips an over-ration head (World iter-524 repro)" "$out" "reroute opus generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION="codex google" \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK=pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus "$RESOLVE" evaluator)
want "R40 in-budget head is still the collision reroute" "$out" "reroute pi:openrouter/minimax/minimax-m3 generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK=claude:claude-sonnet-5-5,opus "$RESOLVE" evaluator)
want "R41 collision reroute skips the executor's own model" "$out" "reroute opus generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK=claude:claude-sonnet-4-6,sonnet,opus "$RESOLVE" evaluator)
want "R42 collision reroute skips the executor's family in any spelling" "$out" "reroute opus generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK="  opus  ,pi:ollama/z:cloud" "$RESOLVE" evaluator)
want "R43 collision reroute trims surrounding whitespace" "$out" "reroute opus generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK=",, ,pi:ollama/z:cloud" "$RESOLVE" evaluator)
want "R44 collision reroute ignores empty and whitespace-only entries" "$out" "reroute pi:ollama/z:cloud generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION=openrouter \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK="pi:openrouter/x/y,claude:claude-sonnet-5-5,sonnet, ," "$RESOLVE" evaluator)
want "R45 no eligible collision reroute fails closed" "$out" "refuse fail-closed:evaluator-collision-no-fallback"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK=opus,pi:ollama/z:cloud "$RESOLVE" evaluator)
want "R46 bare alias is an eligible collision reroute while Anthropic is available" "$out" "reroute opus generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION=anthropic \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_FALLBACK=opus,claude:claude-opus-5-5,pi:ollama/z:cloud "$RESOLVE" evaluator)
want "R47 anthropic over ration skips bare-alias and claude: collision reroutes" "$out" "reroute pi:ollama/z:cloud generator-equals-judge"
```

R4, R4b, R4c stay byte-identical (R4 = in-budget head control; R4b = unset list).

## 3. Mutants (anchored to the diff; planner measured on the prototype)

| Mutant | Killing arms |
|---|---|
| Remove `_rs_over` skip | R39, R45, R47 (+R19, R30, R37) |
| Remove family clause, keep equality | R42, R45 (+R35) |
| Remove equality clause, keep family | equivalent mutant (family(x)=family(x)); same as sibling loop; R41 records intent |
| Remove trim `sed` | R43, R44, R45 (+R25, R32) |
| Remove `[ -n "$candidate" ] \|\| continue` | R44, R45 |
| Change fallthrough token | R45, R4b |
| Revert to the old head-only lines | R39, R41, R42, R43, R44, R45, R47 |
| Collision call passes `0` | R39, R41, R42, R43, R46 |
| `allow_anthropic` ignored | R18, R20, R28, R32 |
| Drop the evaluator generator skip | R39, R41, R42, R45 (+R24, R27, R31, R35) |

Run on scratchpad copies, never `git checkout <file>`.

## 4. Docs

`.claude/skills/mission-control/resources/gate-3-route.md` lines 63–64, current:
> `` `reroute <alias> generator-equals-judge` → spawn the named re-route target and say so in the ``
> `Gate-4 row.`

Replacement:
> `` `reroute <alias> generator-equals-judge` → spawn the named re-route target and say so in the ``
> `` Gate-4 row. The target is the first entry of `$MISSION_EVALUATOR_FALLBACK` that is in ration and ``
> `` not the executor's model family (bare aliases and `claude:` entries count, since Anthropic is up); ``
> `` with none, the resolver emits `refuse fail-closed:evaluator-collision-no-fallback`. ``

Then run `tools/launchd/sync-agents-skills.sh`: `.agents/skills/mission-control/resources/gate-3-route.md` is a verbatim mirror and `test_agents_skills_sync.sh` (in `make test-launchd-drivers`) fails on drift. Commit both.

## 5. Changelog fragment

`changelogs/unreleased/2026-12-13-evaluator-reroute-ration-gate.md`:

```markdown
### Fixed — evaluator collision reroute ignored the ration gate and generator ≠ judge (2026-12-13)

When the evaluator's alias collided with the executor's model, `tools/launchd/resolve-role-spawn.sh`
rerouted to the head of `MISSION_EVALUATOR_FALLBACK` without checking it. It could pick a lane on an
over-ration bucket (World iteration 524: `pi:openrouter/minimax/minimax-m3` with openrouter over
ration), or the executor's own model (`claude:claude-sonnet-5-5`), recreating the collision it exists
to avoid. Both reroute branches now share one walk (`_rs_first_eligible`): the first entry in declared
order that is non-empty after trimming, in ration, and not the executor's model or family. Bare
aliases and `claude:` entries stay eligible on this branch because Anthropic is available. With no
eligible entry the resolver emits the existing `refuse fail-closed:evaluator-collision-no-fallback`.
Ticket `resolver:evaluator-reroute-ignores-over-ration`; arms R39–R47 in `test_mission_routing.sh`.
```

## 6. Verification (run under a CLEAN env — the driver's exported MISSION_* vars already fail R1, the planner-falls-back-to-Codex-Sol arm and D2 at HEAD; under `env -i` HEAD passes 146/146)

1. `env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_mission_routing.sh` (~5 s; expect 155 passed, 0 failed).
2. `env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" make test-launchd-drivers` — 577 s at HEAD (66 suites). Run detached to an rc file, poll with a `date +%s` deadline (~900 s). Don't pipe through tail; grep the full log for FAIL.
3. shellcheck, no new finding: base resolver 2 (SC2018/SC2019), test file 62 (11 SC1007, 44 SC2015, 4 SC2016, 1 each SC1091/SC2013/SC2034). `git show origin/dev:<f> | shellcheck -s bash -f gcc -` vs `shellcheck -f gcc <f>`.
4. `make check-changelog`.
5. `/bin/bash -n tools/launchd/resolve-role-spawn.sh`.

## 7. Risks and consumers

- Only the skill text reads resolver output (gate-3-route.md + .agents mirror). No code parses the reroute target or assumes it is the list head. `spawn-pin-hook.sh` §10 emits its own `deny:generator-equals-judge` comparing `PIN = EXEC_RESOLVED`; it does not read the resolver.
- `design_docs/implemented/v0_35_0/m-spawn-pin-enforcement-sprint-plan.md:129` ("`<alias>` is that head") is historical; leave it.
- Pre-existing seam, newly easier to reach: if `MISSION_EXECUTOR_RESOLVED` is literally the alias `sonnet`, the hook denies an `opus` evaluator spawn (it checks the pin, not the requested model). With realistic `claude:claude-sonnet-5-5` it allows (`allow:alias-pin`). Not introduced by this diff; follow-up, not fixed here.
- New ambient sensitivity: R4/R4c become ration-sensitive under an inherited `MISSION_OVER_RATION=ollama`. Only matters inside a mission fire, which already fails R1. CI is clean. Logged as a retro item, not in this diff.
- Test file grows 828 → ~880 lines (under the 1200 must-split threshold).
