# Fleet 209 — Judge the author of the artifact

Ticket `resolver:evaluator-collision-assumes-executor-generator` · World 569 · one slot, one execution pass.

**Use `evaluator --generator planner` for plans.** In the reported environment the judge must be
`agent-tool sonnet declared:alias-pin`. Omit the flag for executor work. Keep the hook intact and
document its bare-alias denial. Measurements below use Bash from the slot root, with the after
runs from an isolated copy under `.fleet_i209/`. The executor can run the blocks from its own
root in order. Keep all scratch files out of the change.

## 1. Before editing — record the baseline

```bash
set -e
mkdir -p .fleet_i209/home
cp tools/launchd/test_mission_routing.sh .fleet_i209/base-test.sh
cp tools/launchd/spawn-pin-hook.sh .fleet_i209/base-hook.sh
cp tools/launchd/test_spawn_pin_hook.sh .fleet_i209/base-hook-test.sh
cp tools/launchd/resolve-role-spawn.sh .fleet_i209/base-resolver.sh
git rev-parse --short=9 HEAD
/bin/bash --version | head -1
export TMPDIR="$PWD/.fleet_i209" HOME="$PWD/.fleet_i209/home"
for t in test_mission_routing test_agents_skills_sync; do
  env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash "tools/launchd/$t.sh" > "$TMPDIR/$t.base" 2>"$TMPDIR/$t.err" || exit 1
  tail -1 "$TMPDIR/$t.base"
done
awk '/command not found/ {print $(NF-3)}' "$TMPDIR/test_mission_routing.err" | sort | uniq -c
```

```text
ff093335f
GNU bash, version 3.2.57(1)-release (arm64-apple-darwin25)
==== 157 passed, 0 failed ====
==== 7 passed, 0 failed ====
   4 _mc_canon_id:
   1 _mc_export_mission_registry:
   4 _mc_is_demoted:
   4 _mc_ration_refuses:
   1 _mc_spawn_over_ration:
```

The last five rows count baseline routing stderr diagnostics by missing function. Keep stderr for
comparison. Require both suites to exit 0 and the exact totals below even with those diagnostics.

### Reproduce the ticket

```bash
ticket() {
  env -i PATH="$PATH" HOME="$PWD/.fleet_i209/home" TMPDIR="$PWD/.fleet_i209" \
    MISSION_PLANNER_RESOLVED=opus MISSION_EXECUTOR_RESOLVED="$1" MISSION_EVALUATOR_MODEL=sonnet \
    MISSION_EVALUATOR_FALLBACK=pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus \
    MISSION_OVER_RATION=openrouter MISSION_ANTHROPIC_AVAILABLE=1 "${@:2}"
}
r=tools/launchd/resolve-role-spawn.sh
ticket claude:claude-sonnet-5-5 "$r" evaluator
ticket claude:claude-sonnet-5-5 "$r" evaluator --generator planner
ticket opus "$r" evaluator
ticket sonnet "$r" evaluator
```

```text
reroute opus generator-equals-judge
reroute opus generator-equals-judge
agent-tool sonnet declared:alias-pin
reroute opus generator-equals-judge
```

The first two results send the Opus plan back to Opus even with the proposed flag. Changing
only the executor to Opus yields Sonnet. Naming **both** roles would exclude Sonnet and Opus
while OpenRouter is over ration in this fixture. Use one author per judgment, with separate
calls for the plan and the implementation. A joint judgment would need a separate policy decision.

### Source checks

```bash
r=tools/launchd/resolve-role-spawn.sh
grep -nE 'exit 0|EXECUTOR_RESOLVED|family "|_rs_first_eligible "|emit_recipe "\$PIN"|designer\|planner|doc=|\$\{!_v|\$\{2:-\}' "$r"
grep -n '^want "R[0-9]' tools/launchd/test_mission_routing.sh | tail -1
sed -n '2839,2841p' tools/launchd/mission-control.sh
sed -n '11p;205,207p' tools/launchd/spawn-pin-hook.sh
sed -n '87,89p' tools/launchd/test_spawn_pin_hook.sh
grep -n 'rsync -a ' tools/launchd/sync-agents-skills.sh
grep -n '^### Fixed' changelogs/unreleased/README.md
sed -n '59p;65p;70p' .claude/skills/mission-control/resources/gate-3-route.md
sed -n '105p' "$r"
sed -n '611p;613p;677p' tools/launchd/test_mission_routing.sh
```

```text
13:  exit 0
85:  exec_resolved="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
106:         [ "$(family "$candidate")" = "$(family "$exec_resolved")" ]; then
122:  designer|planner|executor|evaluator) ;;
134:  doc=${2:-}
155:PIN="${!_v:-}"
162:    emit_recipe "$PIN" "declared:provider-pin"
168:      if candidate=$(_rs_first_eligible "${!_fb:-}" 0); then
175:      EXEC_RESOLVED="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
176:      if [ "$(family "$PIN")" = "$(family "$EXEC_RESOLVED")" ]; then
178:        if candidate=$(_rs_first_eligible "${MISSION_EVALUATOR_FALLBACK:-}" 1); then
675:want "R47 anthropic over ration skips bare-alias and claude: collision reroutes" "$out" "reroute pi:ollama/z:cloud generator-equals-judge"
for _role in DESIGNER PLANNER EXECUTOR EVALUATOR; do
  _mv="MISSION_${_role}_MODEL"; _rv="${!_mv:-}"
  printf -v "MISSION_${_role}_RESOLVED" '%s' "$_rv"; export "MISSION_${_role}_RESOLVED"
PAYLOAD=$(cat)
if [ "$ROLE" = "evaluator" ]; then
  EXEC_RESOLVED="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
  if [ "$PIN" = "$EXEC_RESOLVED" ]; then
run_hook "$payload_eval" MISSION_CONTROL_ACTIVE=1 MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=sonnet || exit 1
if [ "$DEC" = "deny" ] && contains "$REASON" "generator!=judge"; then
  ok "arm4 deny generator-equals-judge"
36:    mkdir -p "$dst" && rsync -a --delete "$src/" "$dst/" || rc=1
9:### Fixed — `ailang foo` crashed on empty input (2026-09-28)
`tools/launchd/resolve-role-spawn.sh <role> [<design-doc>]`. Its output is exactly one line,
not the executor's model family (bare aliases and `claude:` entries count, since Anthropic is up);
(evaluator only) not the executor's model family; run it under its own lane recipe, not the Agent
      if [ "$candidate" = "$exec_resolved" ] || \
  MISSION_EXECUTOR_RESOLVED=claude:pi:ollama/a:cloud MISSION_EXECUTOR_MODEL=codex:gpt-6.1-sol \
want "R35 family-equivalent generator spelling is skipped" "$out" "reroute pi:openrouter/b/c anthropic-unavailable"
# --- M2 SPAWN-PIN HOOK WIRING (M-SPAWN-PIN-ENFORCEMENT, 2026-09-03) -----------
```

* Resolver lines 85 and 175 independently read the executor. Lines 168 and 178 call the same
  walk with opposite availability settings. Select the author once before either call. Preserve
  the exact match and `family` checks, the provider-pin dispatch at 162 and the planner's
  design-doc argument at 134. A per-call flag lets two judgments in one shell use different
  authors without a persistent environment override.
* Use the three author roles from the role set at 122. The driver export loop above supplies
  role-specific values. Look up `MISSION_<G>_RESOLVED` first and fall back on empty or unset to
  `MISSION_<G>_MODEL`, as at 85. Construct variable names only from allowlisted constants.
  Reject lists, evaluator, empty role and unknown names with `refuse fail-closed:generator-unknown`.
  Reject malformed evaluator argument counts, repeated flags or a different option with
  `refuse fail-closed:generator-arguments`. This reserves the evaluator's argument tail for
  exactly one flag pair. The design-doc positional belongs only to planner.
* Fail closed on an explicitly selected role with neither lane via
  `refuse fail-closed:generator-lane-missing`. Preserve the legacy unflagged empty case
  (paired probe in §4). Validate before pin dispatch so even a provider pin cannot hide bad
  arguments. Never treat the role string as shell input or echo it in a reason token.
* Keep routing policy fixed. No edits to fallback or lane order, bucket mapping, ration thresholds,
  availability precedence or direct provider recipes. R48/R49 isolate the flag, R51/R53 allow
  the idle executor, and §6 compares the entire old suite and its PASS rows.

## 2. Resolver — `tools/launchd/resolve-role-spawn.sh`

Apply exactly these four hunks. Use Bash 3.2 indirect expansion like the read at 155.
All new refusals go through `emit` in the parent shell. The helper reads the new variable
only inside its evaluator guard.

```diff
--- a/tools/launchd/resolve-role-spawn.sh
+++ b/tools/launchd/resolve-role-spawn.sh
@@ -79,10 +79,9 @@
 # list head blind and rerouted onto an over-ration bucket or back onto the executor's
 # own model). Eligible: non-empty after trimming; with allow-anthropic=0, provider-
 # pinned and not claude:*; not on an over-ration bucket (a bare alias is bucket
-# anthropic via _rs_bucket); for the evaluator, not the executor's model or family.
+# anthropic via _rs_bucket); for the evaluator, skip the selected generator's model and family.
 _rs_first_eligible() {
-  local remaining="$1" allow_anthropic="$2" candidate exec_resolved
-  exec_resolved="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
+  local remaining="$1" allow_anthropic="$2" candidate
   while [ -n "$remaining" ]; do
     candidate=${remaining%%,*}
     case "$remaining" in
@@ -102,8 +101,8 @@
       continue
     fi
     if [ "$ROLE" = "evaluator" ]; then
-      if [ "$candidate" = "$exec_resolved" ] || \
-         [ "$(family "$candidate")" = "$(family "$exec_resolved")" ]; then
+      if [ "$candidate" = "$GENERATOR_LANE" ] || \
+         [ "$(family "$candidate")" = "$(family "$GENERATOR_LANE")" ]; then
         continue
       fi
     fi
@@ -150,6 +149,30 @@
   esac
 fi
 
+# evaluator [--generator designer|planner|executor] names one artifact's author.
+# Resolve it once for the alias check and both fallback walks. Keep the unflagged
+# executor lookup permissive even when no executor lane was exported.
+if [ "$ROLE" = "evaluator" ]; then
+  generator_uc=EXECUTOR
+  if [ "$#" -gt 1 ]; then
+    if [ "$2" != "--generator" ] || [ "$#" -ne 3 ]; then
+      emit "refuse fail-closed:generator-arguments"
+    fi
+    case "$3" in
+      designer) generator_uc=DESIGNER ;;
+      planner)  generator_uc=PLANNER ;;
+      executor) generator_uc=EXECUTOR ;;
+      *) emit "refuse fail-closed:generator-unknown" ;;
+    esac
+  fi
+  _gr="MISSION_${generator_uc}_RESOLVED"
+  _gm="MISSION_${generator_uc}_MODEL"
+  GENERATOR_LANE="${!_gr:-${!_gm:-}}"
+  if [ "$#" -gt 1 ] && [ -z "$GENERATOR_LANE" ]; then
+    emit "refuse fail-closed:generator-lane-missing"
+  fi
+fi
+
 # Non-planner roles: read the role's model pin (bash-3.2 indirect form).
 _v="MISSION_${ROLE_UC}_MODEL"
 PIN="${!_v:-}"
@@ -172,8 +195,7 @@
     fi
     # Bare alias. Evaluator collision check: generator != judge.
     if [ "$ROLE" = "evaluator" ]; then
-      EXEC_RESOLVED="${MISSION_EXECUTOR_RESOLVED:-${MISSION_EXECUTOR_MODEL:-}}"
-      if [ "$(family "$PIN")" = "$(family "$EXEC_RESOLVED")" ]; then
+      if [ "$(family "$PIN")" = "$(family "$GENERATOR_LANE")" ]; then
         # Anthropic is available here, so claude:* and bare aliases are eligible.
         if candidate=$(_rs_first_eligible "${MISSION_EVALUATOR_FALLBACK:-}" 1); then
           emit "reroute $candidate generator-equals-judge"
```

## 3. Routing tests — `tools/launchd/test_mission_routing.sh`

R47 at line 675 is the last numbered arm in §1. Insert the following after line 676,
before the M2 heading. Include the trailing blank line. Preserve every old line.

```bash
# R48-R59: one author per evaluation (World 569). Compare both reroute paths.
out=$(MISSION_PLANNER_RESOLVED=opus MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EVALUATOR_FALLBACK=pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus \
  MISSION_OVER_RATION=openrouter MISSION_ANTHROPIC_AVAILABLE=1 "$RESOLVE" evaluator --generator planner)
want "R48 plan judge keeps sonnet for an opus plan" "$out" "agent-tool sonnet declared:alias-pin"

out=$(MISSION_PLANNER_RESOLVED=opus MISSION_EXECUTOR_RESOLVED=claude:claude-sonnet-5-5 \
  MISSION_EVALUATOR_MODEL=sonnet MISSION_EVALUATOR_FALLBACK=pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-5,opus \
  MISSION_OVER_RATION=openrouter MISSION_ANTHROPIC_AVAILABLE=1 "$RESOLVE" evaluator)
want "R49 default still judges the executor" "$out" "reroute opus generator-equals-judge"

out=$(MISSION_EVALUATOR_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=opus "$RESOLVE" evaluator --generator typo)
want "R50 unknown generator fails closed" "$out" "refuse fail-closed:generator-unknown"

out=$(MISSION_ANTHROPIC_AVAILABLE=0 MISSION_OVER_RATION='' MISSION_EVALUATOR_MODEL=sonnet \
  MISSION_PLANNER_RESOLVED=pi:ollama/a:cloud MISSION_PLANNER_MODEL=codex:b MISSION_EXECUTOR_RESOLVED=codex:b \
  MISSION_EVALUATOR_FALLBACK=pi:ollama/a:cloud,codex:b,agy:c "$RESOLVE" evaluator --generator planner)
want "R51 unavailable skips planner and permits idle executor" "$out" "reroute codex:b anthropic-unavailable"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' MISSION_EVALUATOR_MODEL=sonnet \
  MISSION_DESIGNER_RESOLVED=haiku MISSION_DESIGNER_MODEL=sonnet MISSION_EXECUTOR_RESOLVED=sonnet \
  MISSION_EVALUATOR_FALLBACK=opus "$RESOLVE" evaluator --generator designer)
want "R52 distinct resolved designer keeps alias despite raw and executor matches" "$out" "agent-tool sonnet declared:alias-pin"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' MISSION_EVALUATOR_MODEL=sonnet \
  MISSION_PLANNER_RESOLVED=claude:claude-sonnet-5-5 MISSION_PLANNER_MODEL=haiku MISSION_EXECUTOR_RESOLVED=opus \
  MISSION_EVALUATOR_FALLBACK=claude:claude-sonnet-4-6,sonnet,opus "$RESOLVE" evaluator --generator planner)
want "R53 collision walk skips planner family and allows executor" "$out" "reroute opus generator-equals-judge"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' MISSION_EVALUATOR_MODEL=opus \
  MISSION_PLANNER_RESOLVED='' MISSION_PLANNER_MODEL=opus MISSION_EXECUTOR_RESOLVED=sonnet \
  MISSION_EVALUATOR_FALLBACK=opus,haiku "$RESOLVE" evaluator --generator planner)
want "R54 empty resolved planner uses raw model" "$out" "reroute haiku generator-equals-judge"

out=$(MISSION_EVALUATOR_MODEL=sonnet "$RESOLVE" evaluator --generator)
want "R55 missing flag argument fails closed" "$out" "refuse fail-closed:generator-arguments"

out=$(MISSION_EVALUATOR_MODEL=sonnet MISSION_PLANNER_RESOLVED='' MISSION_PLANNER_MODEL='' \
  MISSION_EXECUTOR_RESOLVED=opus "$RESOLVE" evaluator --generator planner)
want "R56 explicit generator needs a lane" "$out" "refuse fail-closed:generator-lane-missing"

out=$(MISSION_EVALUATOR_MODEL=sonnet MISSION_PLANNER_RESOLVED=opus \
  "$RESOLVE" evaluator --generator planner --generator executor)
want "R57 repeated generator fails closed" "$out" "refuse fail-closed:generator-arguments"

out=$(MISSION_ANTHROPIC_AVAILABLE=1 MISSION_OVER_RATION='' MISSION_EVALUATOR_MODEL=sonnet \
  MISSION_EXECUTOR_RESOLVED=sonnet MISSION_PLANNER_RESOLVED=opus MISSION_EVALUATOR_FALLBACK=opus \
  "$RESOLVE" evaluator --generator executor)
want "R58 explicit executor still checks the executor" "$out" "reroute opus generator-equals-judge"

# As in R35, a synthetic claude: prefix separates family from literal equality.
out=$(MISSION_ANTHROPIC_AVAILABLE=0 MISSION_OVER_RATION='' MISSION_EVALUATOR_MODEL=sonnet \
  MISSION_PLANNER_RESOLVED=claude:pi:ollama/a:cloud MISSION_EXECUTOR_RESOLVED=agy:c \
  MISSION_EVALUATOR_FALLBACK=pi:ollama/a:cloud,codex:b "$RESOLVE" evaluator --generator planner)
want "R59 unavailable skips family-equivalent planner" "$out" "reroute codex:b anthropic-unavailable"

```

## 4. Hook decision and compatibility probes

**Leave both hook files untouched.** The step 10 excerpt in §1 compares the configured PIN to the
executor string. Arm 4 explicitly requires denial for Sonnet/Sonnet. Feed the exact selected
judge into the real hook with the marker active and a scratch HOME. Reuse `ticket` from §1
or run both blocks in one shell.

```bash
set -eo pipefail
for e in claude:claude-sonnet-5-5 sonnet opus; do
  for mode in before after; do
    if [ "$mode" = before ]; then
      line=$(ticket "$e" .fleet_i209/base-resolver.sh evaluator)
    else
      line=$(ticket "$e" tools/launchd/resolve-role-spawn.sh evaluator --generator planner)
    fi
    read -r kind judge reason <<< "$line"
    printf '%s %s | %s | ' "$e" "$mode" "$line"
    jq -nc --arg m "$judge" '{tool_name:"Agent",tool_input:{model:$m,subagent_type:"general-purpose",prompt:"MISSION-ROLE: evaluator"}}' |
      ticket "$e" MISSION_CONTROL_ACTIVE=1 tools/launchd/spawn-pin-hook.sh |
      jq -er '.hookSpecificOutput | .permissionDecision+" "+(.permissionDecisionReason|split(" ")[0])'
  done
done
```

```text
claude:claude-sonnet-5-5 before | reroute opus generator-equals-judge | allow allow:alias-pin
claude:claude-sonnet-5-5 after | agent-tool sonnet declared:alias-pin | allow allow:alias-pin
sonnet before | reroute opus generator-equals-judge | deny deny:generator-equals-judge
sonnet after | agent-tool sonnet declared:alias-pin | deny deny:generator-equals-judge
opus before | agent-tool sonnet declared:alias-pin | allow allow:alias-pin
opus after | agent-tool sonnet declared:alias-pin | allow allow:alias-pin
```

The full ID permits the corrected judge. Bare `sonnet` denies both the old Opus request and
the corrected Sonnet request. Bare `opus` permits Sonnet. This is a pre-existing false denial
for the matching bare alias. The hook receives a spawn payload, with no resolver flag.
For bare `sonnet`, the corrected payload also describes the executor self-judgment denied
by arm 4. Relaxing that check without independent author information would lose that protection.
Record the failure and skip the judge in that case. Do not spoof executor variables, bypass
the hook or infer an author from the existence of a planner lane.

Additional before/after and input checks, run after §2.

```bash
for r in .fleet_i209/base-resolver.sh tools/launchd/resolve-role-spawn.sh; do
  env -i PATH="$PATH" MISSION_EVALUATOR_MODEL=sonnet "$r" evaluator
done
for g in planner,executor evaluator 'bad[name]' ''; do
  env -i PATH="$PATH" MISSION_EVALUATOR_MODEL=codex:b tools/launchd/resolve-role-spawn.sh evaluator --generator "$g"
done
env -i PATH="$PATH" MISSION_EVALUATOR_MODEL=codex:b MISSION_PLANNER_MODEL=codex:b tools/launchd/resolve-role-spawn.sh evaluator --generator planner
```

```text
agent-tool sonnet declared:alias-pin
agent-tool sonnet declared:alias-pin
refuse fail-closed:generator-unknown
refuse fail-closed:generator-unknown
refuse fail-closed:generator-unknown
refuse fail-closed:generator-unknown
recipe codex:b declared:provider-pin
```

The first pair protects the unflagged default without any executor environment. The last line
bounds the fix to alias routing. Even a matching directly pinned provider still takes its recipe.

## 5. Controller instructions and release note

Replace lines 58–71 inclusive of `.claude/skills/mission-control/resources/gate-3-route.md`
(the spawn heading through the unavailable refusal token) with this text. Keep the continuation
beginning `is an ordinary`. The two executor-family references are shown in §1. Generate the
mirror in §6 only. Require the clean baseline sync check before running the copy command because
the measured sync line uses `rsync --delete`.

```markdown
**Spawn pattern (heavy roles) — run the resolver, follow its output VERBATIM.** Run
`tools/launchd/resolve-role-spawn.sh <role>`, appending `<design-doc>` only for the planner.
The evaluator defaults to judging the executor. When judging another role's work, pass
`--generator <role>` for that one author (`planner`, `designer` or `executor`). For a plan,
including a planner-only fire, run `tools/launchd/resolve-role-spawn.sh evaluator --generator planner`.
If the spawn hook denies a judge because the evaluator pin exactly matches the executor alias,
record a routing failure and skip that judge. Never override the hook.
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
```

Create `changelogs/unreleased/2026-12-19-evaluator-generator-role.md` following the heading
example in §1.

```markdown
### Fixed — plan judges could be routed to the planner's model (2026-12-19)

In World iteration 569, the evaluator compared Sonnet with an idle executor and sent an
Opus plan back to Opus for review. Controllers can now run
`tools/launchd/resolve-role-spawn.sh evaluator --generator planner` to check the plan's author
when selecting an alias or walking either fallback path. The default author remains the executor.
Ticket `resolver:evaluator-collision-assumes-executor-generator` (R48–R59).
```

## 6. Gate the five files

Run in Bash from the root after §1 and edits. The only generated file to include is
`.agents/skills/mission-control/resources/gate-3-route.md`. Compare both hook files byte for byte in lieu of running the conditional hook suite. Run each syntax check separately.

```bash
set -eo pipefail
export HOME="$PWD/.fleet_i209/home" TMPDIR="$PWD/.fleet_i209"
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash -n tools/launchd/resolve-role-spawn.sh
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash -n tools/launchd/test_mission_routing.sh
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/sync-agents-skills.sh
cmp .claude/skills/mission-control/resources/gate-3-route.md .agents/skills/mission-control/resources/gate-3-route.md
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_mission_routing.sh > "$TMPDIR/routing.log" 2> "$TMPDIR/routing.err"
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_agents_skills_sync.sh > "$TMPDIR/sync.log" 2> "$TMPDIR/sync.err"
tail -1 "$TMPDIR/routing.log"
tail -1 "$TMPDIR/sync.log"
grep '^  PASS:' "$TMPDIR/test_mission_routing.base" > "$TMPDIR/old"
grep '^  PASS:' "$TMPDIR/routing.log" | sed -E '/^  PASS: R(4[89]|5[0-9]) /d' | cmp - "$TMPDIR/old"
sed '/^# R48-R59:/,/^want "R59 /d' tools/launchd/test_mission_routing.sh | sed '676d' | cmp - "$TMPDIR/base-test.sh"
cmp tools/launchd/spawn-pin-hook.sh "$TMPDIR/base-hook.sh"
cmp tools/launchd/test_spawn_pin_hook.sh "$TMPDIR/base-hook-test.sh"
echo 'syntax, mirror, old PASS rows, old test text and both hook files checked'
```

Measured on the prototype and required for acceptance, with exit 0.

```text
==== 169 passed, 0 failed ====
==== 7 passed, 0 failed ====
syntax, mirror, old PASS rows, old test text and both hook files checked
```

## 7. Mutation proof — run on scratch copies after the gates

Run the following in a fresh `/bin/bash` from the root. Keep the per-mutant logs showing
actual wrong outputs. The probe preserves the exit status check and counts trailing newlines
before command substitution can discard them. Each mutant must fail exactly the indicated
arms, then the byte-identical fixed copy must pass all twelve.

```bash
export HOME="$PWD/.fleet_i209/home" TMPDIR="$PWD/.fleet_i209"
set -eo pipefail
s=$(mktemp -d "$PWD/.fleet_i209/proof.XXXXXX")
r=tools/launchd/resolve-role-spawn.sh
t=tools/launchd/test_mission_routing.sh
# Reuse the suite's assertions and just the new arms.
{
  sed -n '/^PASS=0;/,/^want() /p' "$t"
  cat <<'BASH'
bin=$1
probe209() {
  local data
  data=$("$bin" "$@" && printf .) || { echo bad-status; return; }
  case "$data" in
    *$'\n'.) data=${data%$'\n'.} ;;
    *) echo no-final-newline; return ;;
  esac
  case "$data" in *$'\n'*) echo extra-line ;; *) printf '%s' "$data" ;; esac
}
RESOLVE=probe209
BASH
  sed -n '/^# R48-R59:/,/^# --- M2 SPAWN-PIN/p' "$t"
  echo 'echo "$PASS passed, $FAIL failed"; [ "$FAIL" -eq 0 ] && [ "$PASS" -eq 12 ]'
} > "$s/run"
check209() {
  local name="$1" expected="$2" edit="$3" rc=0 got
  sed "$edit" "$r" > "$s/$name"
  chmod +x "$s/$name"
  /bin/bash -n "$s/$name"
  env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash "$s/run" "$s/$name" > "$s/$name.log" || rc=$?
  got=$(awk '$1=="FAIL:" {print $2}' "$s/$name.log" | paste -sd ',' -)
  echo "$name rc=$rc kills=$got $(tail -1 "$s/$name.log")"
  if [ "$name" = fixed ]; then
    cmp "$r" "$s/$name"
    [ "$rc" = 0 ] && [ -z "$got" ] || exit 1
  else
    [ "$rc" = 1 ] && [ "$got" = "$expected" ] && [ "$(awk 'END {print $1+$3}' "$s/$name.log")" = 12 ] || exit 1
  fi
}
check209 ignore R48,R51,R53,R54,R56,R59 's/planner)  generator_uc=PLANNER/planner)  generator_uc=EXECUTOR/'
check209 alias R48,R52,R53,R54 '/family "\$PIN"/s/\$GENERATOR_LANE/${MISSION_EXECUTOR_RESOLVED:-}/g'
check209 default R49 's/^  generator_uc=EXECUTOR$/  generator_uc=PLANNER/'
check209 unknown R50 's/\*) emit "refuse fail-closed:generator-unknown"/\*) generator_uc=EXECUTOR/'
check209 walk R51,R53,R54,R59 '/^_rs_first_eligible()/,/^}/s/\$GENERATOR_LANE/${MISSION_EXECUTOR_RESOLVED:-}/g'
check209 raw R54 's/${!_gr:-${!_gm:-}}/${!_gr:-}/'
check209 args R55,R57 's/emit "refuse fail-closed:generator-arguments"/emit "agent-tool sonnet declared:alias-pin"/'
check209 missing R56 '/^  if .*\[ -z "\$GENERATOR_LANE" \]/,/^  fi$/d'
check209 executor R58 's/executor) generator_uc=EXECUTOR/executor) generator_uc=PLANNER/'
check209 fixed '' ''
```

Measured kill matrix, also the expected output.

```text
ignore rc=1 kills=R48,R51,R53,R54,R56,R59 6 passed, 6 failed
alias rc=1 kills=R48,R52,R53,R54 8 passed, 4 failed
default rc=1 kills=R49 11 passed, 1 failed
unknown rc=1 kills=R50 11 passed, 1 failed
walk rc=1 kills=R51,R53,R54,R59 8 passed, 4 failed
raw rc=1 kills=R54 11 passed, 1 failed
args rc=1 kills=R55,R57 10 passed, 2 failed
missing rc=1 kills=R56 11 passed, 1 failed
executor rc=1 kills=R58 11 passed, 1 failed
fixed rc=0 kills= 12 passed, 0 failed
```

`ignore` maps planner to executor. `alias` and `walk` independently restore the wrong
executor comparison in each path. `default` changes the implicit author. `unknown` accepts
a typo. `raw` drops model fallback. `args` allows incomplete or repeated flags. `missing`
deletes the missing-lane refusal. `executor` misroutes an explicit executor selection.
Require all nine kills, all original checks, and the measured hook outcomes before handoff.
