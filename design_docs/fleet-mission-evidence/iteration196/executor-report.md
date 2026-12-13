# Iteration 196 executor report
Implemented the plan as written. No deviations. No git write ops.

## Files changed
```
 .../mission-control/resources/gate-3-route.md      |  4 +-
 .../mission-control/resources/gate-3-route.md      |  4 +-
 tools/launchd/resolve-role-spawn.sh                | 75 +++++++++++++---------
 tools/launchd/test_mission_routing.sh              | 49 ++++++++++++++
 4 files changed, 101 insertions(+), 31 deletions(-)
?? changelogs/unreleased/2026-12-13-evaluator-reroute-ration-gate.md
```
## Verification
1. `/bin/bash -n` resolver: ok
2. Clean-env suite: `==== 155 passed, 0 failed ====`
3. Base resolver (scratch suite copy pointing at HEAD resolver, copied to /tmp): `145 passed, 10 failed`. New arms failing against base: R39, R41, R42, R43, R44, R45, R47 (7, as predicted; R40, R46 pass). R5, R6, R12 also fail in that run, only because the base resolver was run from /tmp and could not find its sibling derive script. Artifact of the scratch location, not a real failure (the mutant runs below used an in-dir temp copy, and none showed these).
4. Mutants (scratch copies; run as temp sibling `tools/launchd/.mut_r.sh`, removed after):
| mutant | failing arms | killed |
|---|---|---|
| remove _rs_over skip | R19 R30 R37 R39 R45 R47 | yes |
| remove family clause | R35 R42 R45 | yes |
| remove equality clause (keep family) | none | no — equivalent mutant, as plan states |
| remove trim sed | R25 R32 R43 R44 R45 | yes |
| remove empty-skip | R44 R45 | yes |
| helper returns 0 on exhaustion | R4b R20 R21 R29 R30 R31 R45 | yes |
| collision call passes 0 | R39 R41 R42 R43 R46 | yes |
| allow_anthropic ignored | R18 R20 R28 R32 | yes |
| drop evaluator generator skip | R24 R27 R31 R35 R39 R41 R42 R45 | yes |
| revert to head-only | R4b R39 R41 R42 R43 R44 R45 R47 | yes |
5. shellcheck code counts identical base vs new. Resolver: SC2018 1, SC2019 1. Test file: SC1007 11, SC1091 1, SC2013 1, SC2015 44, SC2016 4, SC2034 1.
6. `make check-changelog`: 17 fragments valid, ok.
7. `.agents` mirror synced via tools/launchd/sync-agents-skills.sh (diff +4/-… matches .claude).
Not run: make test-launchd-drivers (controller).

## Resolver diff
```diff
diff --git a/tools/launchd/resolve-role-spawn.sh b/tools/launchd/resolve-role-spawn.sh
index b026cee1d..4f52424fa 100755
--- a/tools/launchd/resolve-role-spawn.sh
+++ b/tools/launchd/resolve-role-spawn.sh
@@ -73,6 +73,46 @@ family() {
   esac
 }
 
+# _rs_first_eligible <comma-list> <allow-anthropic:0|1> — print the first entry of the
+# list, in declared order, that a spawn may use, and return 0; return 1 if none is.
+# One walk for both reroute arms (2026-12-13: the generator-equals-judge arm took the
+# list head blind and rerouted onto an over-ration bucket or back onto the executor's
+# own model). Eligible: non-empty after trimming; with allow-anthropic=0, provider-
+# pinned and not claude:*; not on an over-ration bucket (a bare alias is bucket
+# anthropic via _rs_bucket); for the evaluator, not the executor's model or family.
+_rs_first_eligible() {
+  local remaining="$1" allow_anthropic="$2" candidate exec_resolved
+  exec_resolved="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
+  while [ -n "$remaining" ]; do
+    candidate=${remaining%%,*}
+    case "$remaining" in
+      *,*) remaining=${remaining#*,} ;;
+      *) remaining= ;;
+    esac
+    candidate=$(printf '%s' "$candidate" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
+    [ -n "$candidate" ] || continue
+    if [ "$allow_anthropic" != "1" ]; then
+      case "$candidate" in
+        claude:*) continue ;;
+        *:*) ;;
+        *) continue ;;
+      esac
+    fi
+    if _rs_over "$candidate"; then
+      continue
+    fi
+    if [ "$ROLE" = "evaluator" ]; then
+      if [ "$candidate" = "$exec_resolved" ] || \
+         [ "$(family "$candidate")" = "$(family "$exec_resolved")" ]; then
+        continue
+      fi
+    fi
+    printf '%s' "$candidate"
+    return 0
+  done
+  return 1
+}
+
 ROLE=${1:-}
 if [ -z "$ROLE" ]; then
   emit "refuse fail-closed:role-missing"
@@ -125,43 +165,20 @@ case "$PIN" in
     # D-FLEET-24 option A: unavailable Claude aliases use the next provider pin.
     if [ "${MISSION_ANTHROPIC_AVAILABLE:-}" = "0" ]; then
       _fb="MISSION_${ROLE_UC}_FALLBACK"
-      remaining="${!_fb:-}"
-      while [ -n "$remaining" ]; do
-        candidate=${remaining%%,*}
-        case "$remaining" in
-          *,*) remaining=${remaining#*,} ;;
-          *) remaining= ;;
-        esac
-        candidate=$(printf '%s' "$candidate" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
-        case "$candidate" in
-          claude:*) continue ;;
-          *:*) ;;
-          *) continue ;;
-        esac
-        if _rs_over "$candidate"; then
-          continue
-        fi
-        if [ "$ROLE" = "evaluator" ]; then
-          EXEC_RESOLVED="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
-          if [ "$candidate" = "$EXEC_RESOLVED" ] || \
-             [ "$(family "$candidate")" = "$(family "$EXEC_RESOLVED")" ]; then
-            continue
-          fi
-        fi
+      if candidate=$(_rs_first_eligible "${!_fb:-}" 0); then
         emit "reroute $candidate anthropic-unavailable"
-      done
+      fi
       emit "refuse fail-closed:anthropic-unavailable-no-fallback"
     fi
     # Bare alias. Evaluator collision check: generator != judge.
     if [ "$ROLE" = "evaluator" ]; then
       EXEC_RESOLVED="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
       if [ "$(family "$PIN")" = "$(family "$EXEC_RESOLVED")" ]; then
-        FALLBACK="${MISSION_EVALUATOR_FALLBACK:-}"
-        if [ -z "$FALLBACK" ]; then
-          emit "refuse fail-closed:evaluator-collision-no-fallback"
+        # Anthropic is available here, so claude:* and bare aliases are eligible.
+        if candidate=$(_rs_first_eligible "${MISSION_EVALUATOR_FALLBACK:-}" 1); then
+          emit "reroute $candidate generator-equals-judge"
         fi
-        head=${FALLBACK%%,*}
-        emit "reroute $head generator-equals-judge"
+        emit "refuse fail-closed:evaluator-collision-no-fallback"
       fi
     fi
     emit "agent-tool $PIN declared:alias-pin"
```
