#!/bin/bash
set -u

suite_dir=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$suite_dir/lib/test-tmp.sh" || exit 1
ROOT=$(cd "$suite_dir/../.." && pwd)
HELPER="$ROOT/tools/launchd/mission-heartbeat.sh"
DRIVER="$ROOT/tools/launchd/mission-control.sh"
pass=0
fail=0

ok() { pass=$((pass + 1)); echo "ok $pass - $1"; echo "PASS: $1"; }
bad() { fail=$((fail + 1)); echo "not ok - $1"; }
check() { if eval "$2"; then ok "$1"; else bad "$1"; fi; }
tmpdir() { mc_test_mktemp_d mission-heartbeat; }

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" MISSION_ATTEMPT=1 "$HELPER" stamp gate-1 >/dev/null
check "valid stamp records label and attempt" "awk -F '\t' '\$3==\"gate-1\" && \$4==1 { found=1 } END { exit !found }' '$t/mission-v1-heartbeat'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME= AILANG_STATE_DIR="$t" "$HELPER" stamp gate-0 >"$t/out"
check "MISSION_NAME unset writes no file" "[ \"\$(find '$t' -type f ! -name out | wc -l | tr -d ' ')\" -eq 0 ] && grep -q 'MISSION_NAME unset' '$t/out'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-0 >/dev/null
MISSION_NAME=world AILANG_STATE_DIR="$t" "$HELPER" stamp gate-0 >/dev/null
check "v1 and world stamps land in distinct files" "[ -s '$t/mission-v1-heartbeat' ] && [ -s '$t/mission-world-heartbeat' ]"
rm -rf "$t"

t=$(tmpdir) || exit 1
( MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-1 >/dev/null; sleep 30 ) & pid=$!
sleep 1; kill -9 "$pid" 2>/dev/null; wait "$pid" 2>/dev/null || true
check "sigkill mid-gate-1 leaves last label gate-1" "[ \"\$(tail -1 '$t/mission-v1-heartbeat' | awk -F '\t' '{print \$3}')\" = gate-1 ]"
rm -rf "$t"

state_block=$(tmpdir) || exit 1
state_block="$state_block/state-dir.sh"
awk '/^# --- HEARTBEAT STATE DIR START ---/,/^# --- HEARTBEAT STATE DIR END ---/' "$DRIVER" > "$state_block"
if [ ! -s "$state_block" ]; then echo "FATAL: extraction of heartbeat state dir produced nothing" >&2; exit 2; fi
t=$(tmpdir) || exit 1
fallback=$(tmpdir) || exit 1
AILANG_STATE_DIR="$t"; STATE_DIR="$fallback"; MISSION_NAME=v1; MISSION_ATTEMPT=1
. "$state_block"
printf '0\tnow\tfired\t1\t\n' > "$_mc_slot_state/mission-v1-heartbeat"
MISSION_NAME=v1 MISSION_ATTEMPT=1 AILANG_STATE_DIR="$AILANG_STATE_DIR" "$HELPER" stamp gate-0 >/dev/null
check "S-1 driver and helper resolve AILANG_STATE_DIR identically" "[ \"\$(wc -l < '$t/mission-v1-heartbeat' | tr -d ' ')\" -eq 2 ] && [ ! -e '$fallback/mission-v1-heartbeat' ]"
rm -rf "$t" "$fallback"

verdict_block=$(tmpdir) || exit 1
verdict_block="$verdict_block/slot-verdict.sh"
awk '/^# --- SLOT VERDICT START ---/,/^# --- SLOT VERDICT END ---/' "$DRIVER" > "$verdict_block"
if [ ! -s "$verdict_block" ]; then echo "FATAL: extraction of slot_verdict produced nothing" >&2; exit 2; fi

run_verdict() {
  state="$1"; rc="$2"; run_attempt="${3:-1}"; fallback_state="${4:-$state}"; inline_state="${5:-$state}"
  (
    set -u
    AILANG_STATE_DIR="$inline_state"; STATE_DIR="$fallback_state"; _mc_slot_state="$state"; MISSION_NAME=v1; MISSION_ATTEMPT="$run_attempt"
    MC_PAUSED="${6:-0}"; TRANSIENT_RETRIES=3; RC="$rc"; START_EPOCH=$(date +%s); CONTROLLER_ID=test:test; LOG="$state/driver.log"
    log() { echo "$*" >> "$LOG"; }
    . "$verdict_block"
    grep 'slot-verdict:' "$LOG" | tail -1
  )
}

t=$(tmpdir) || exit 1
out=$(run_verdict "$t" 0)
check "deleted artifact => HEARTBEAT-MISSING" "printf '%s' \"$out\" | grep -q 'HEARTBEAT-MISSING'"
rm -rf "$t"

t=$(tmpdir) || exit 1
printf '0\tnow\tfired\t1\t\n' > "$t/mission-v1-heartbeat"; out=$(run_verdict "$t" 0)
check "empty-stamps => DIED-PRE-GATE-0" "printf '%s' \"$out\" | grep -q 'DIED-PRE-GATE-0'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-5 >/dev/null; out=$(run_verdict "$t" 0)
check "rc=0 last=gate-5 => REAPED at=gate-5" "printf '%s' \"$out\" | grep -q 'REAPED at=gate-5'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-1 >/dev/null; out=$(run_verdict "$t" 0)
check "sigkill mid-gate-1 => REAPED at=gate-1" "printf '%s' \"$out\" | grep -q 'REAPED at=gate-1'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp abort "operator requested stop" >/dev/null; out=$(run_verdict "$t" 0)
check "rc=0 last=abort => ABORTED" "printf '%s' \"$out\" | grep -q 'slot-verdict: ABORTED rc=0'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp abort operator requested immediate stop >/dev/null
check "unquoted multi-word abort reason fills complete note column" "awk -F '\t' '\$3==\"abort\" && \$5==\"operator requested immediate stop\" { found=1 } END { exit !found }' '$t/mission-v1-heartbeat'"
rm -rf "$t"

t=$(tmpdir) || exit 1
fallback=$(tmpdir) || exit 1
inline=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp complete >/dev/null; out=$(run_verdict "$t" 0 1 "$fallback" "$inline")
check "rc=0 last=complete => COMPLETED from consolidated state dir" "printf '%s' \"$out\" | grep -q 'slot-verdict: COMPLETED rc=0' && grep -q 'verdict=COMPLETED' '$t/mission-v1-slot-verdicts.log' && [ ! -e '$fallback/mission-v1-slot-verdicts.log' ]"
rm -rf "$t" "$fallback" "$inline"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-3 >/dev/null; out=$(run_verdict "$t" 143)
check "rc=143 last=gate-3 => KILLED" "printf '%s' \"$out\" | grep -q 'slot-verdict: KILLED at=gate-3 rc=143'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-2 >/dev/null; out=$(run_verdict "$t" 1)
check "rc=1 last=gate-2 => CRASHED" "printf '%s' \"$out\" | grep -q 'slot-verdict: CRASHED at=gate-2 rc=1'"
rm -rf "$t"

# Invalid labels bypass the writer only to model a corrupted heartbeat artifact.
t=$(tmpdir) || exit 1
printf '0\tnow\t\t1\t\n' > "$t/mission-v1-heartbeat"; out=$(run_verdict "$t" 0)
check "rc=0 empty last label => DIED-PRE-GATE-0" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: DIED-PRE-GATE-0 rc=0'"
rm -rf "$t"
t=$(tmpdir) || exit 1
printf '0\tnow\tbogus\t1\t\n' > "$t/mission-v1-heartbeat"; out=$(run_verdict "$t" 0)
check "rc=0 last=bogus => UNCLASSIFIED at=bogus" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: UNCLASSIFIED at=bogus rc=0'"
out=$(run_verdict "$t" 1)
check "rc=1 last=bogus => CRASHED at=bogus" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: CRASHED at=bogus rc=1'"
kill_controls_ok=1
for kill_rc in 143 137; do
  out=$(run_verdict "$t" "$kill_rc")
  printf '%s' "$out" | grep -Fq "slot-verdict: KILLED at=bogus rc=$kill_rc" || kill_controls_ok=0
done
check "rc=143 and rc=137 last=bogus => KILLED at=bogus" "[ '$kill_controls_ok' -eq 1 ]"
out=$(run_verdict "$t" 0 1 "$t" "$t" 1)
check "paused rc=0 last=bogus => PAUSED-NO-CAPACITY at=bogus" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: PAUSED-NO-CAPACITY at=bogus rc=0'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-3 >/dev/null; out=$(run_verdict "$t" 0)
check "rc=0 last=gate-3 => REAPED at=gate-3" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: REAPED at=gate-3 rc=0'"
rm -rf "$t"

t=$(tmpdir) || exit 1
printf '0\tnow\tgate-bogus\t1\t\n' > "$t/mission-v1-heartbeat"; out=$(run_verdict "$t" 0)
check "rc=0 last=gate-bogus => UNCLASSIFIED at=gate-bogus" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: UNCLASSIFIED at=gate-bogus rc=0'"
rm -rf "$t"

t=$(tmpdir) || exit 1
MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-3b >/dev/null; out=$(run_verdict "$t" 0)
check "rc=0 last=gate-3b => REAPED at=gate-3b" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: REAPED at=gate-3b rc=0'"
rm -rf "$t"

t=$(tmpdir) || exit 1
printf '0\tnow\tbogus label\t1\t\n' > "$t/mission-v1-heartbeat"; out=$(run_verdict "$t" 0)
check "UNCLASSIFIED history verdict stays one whitespace-free token" "printf '%s' \"$out\" | grep -Fq 'slot-verdict: UNCLASSIFIED at=bogus label rc=0' && tail -1 '$t/mission-v1-slot-verdicts.log' | awk 'NF==7 && \$2==\"verdict=UNCLASSIFIED_at=bogus_label\" && \$3==\"rc=0\" { found=1 } END { exit !found }' && ! tail -1 '$t/mission-v1-slot-verdicts.log' | grep -q ' at='"
rm -rf "$t"

t=$(tmpdir) || exit 1
i=1; while [ "$i" -le 250 ]; do MISSION_NAME=v1 AILANG_STATE_DIR="$t" "$HELPER" stamp complete >/dev/null; run_verdict "$t" 0 >/dev/null; i=$((i + 1)); done
check "250 appends leave exactly 200 lines" "[ \"\$(wc -l < '$t/mission-v1-slot-verdicts.log' | tr -d ' ')\" -eq 200 ]"
rm -rf "$t"

retry_block=$(tmpdir) || exit 1
retry_block="$retry_block/retry-history.sh"
awk '/^    # --- RETRY HISTORY START ---/,/^    # --- RETRY HISTORY END ---/' "$DRIVER" > "$retry_block"
if [ ! -s "$retry_block" ]; then echo "FATAL: extraction of retry history produced nothing" >&2; exit 2; fi
t=$(tmpdir) || exit 1
_mc_slot_state="$t"; MISSION_NAME=v1; RC=75; attempt=1; TRANSIENT_RETRIES=3; CONTROLLER_ID=test:retry; START_EPOCH=$(( $(date +%s) - 4 ))
printf '0\tnow\tgate-2\t1\t\n' > "$t/mission-v1-heartbeat"
. "$retry_block"
check "superseded attempt appends runtime RETRIED history row" "awk '/verdict=RETRIED/ && /at=gate-2/ && /rc=75/ && /attempt=1\/3/ && /elapsed_s=[1-9][0-9]*/ && /stamps= *1/ && /controller=test:retry/ { found=1 } END { exit !found }' '$t/mission-v1-slot-verdicts.log'"
rm -rf "$t"
attempt_block=$(tmpdir) || exit 1
attempt_block="$attempt_block/attempt-heartbeat.sh"
awk '/^  # --- ATTEMPT HEARTBEAT START ---/,/^  # --- ATTEMPT HEARTBEAT END ---/' "$DRIVER" > "$attempt_block"
if [ ! -s "$attempt_block" ]; then echo "FATAL: extraction of attempt heartbeat produced nothing" >&2; exit 2; fi
t=$(tmpdir) || exit 1
fallback=$(tmpdir) || exit 1
inline=$(tmpdir) || exit 1
AILANG_STATE_DIR="$inline"; STATE_DIR="$fallback"; _mc_slot_state="$t"; MISSION_NAME=v1; attempt=1
. "$attempt_block"
MISSION_NAME=v1 MISSION_ATTEMPT=1 AILANG_STATE_DIR="$t" "$HELPER" stamp gate-4 >/dev/null
attempt=2; . "$attempt_block"; out=$(run_verdict "$t" 0 2)
check "attempt consumers use consolidated state dir" "[ \"$_mc_heartbeat\" = '$t/mission-v1-heartbeat' ] && [ \"$_mc_history\" = '$t/mission-v1-slot-verdicts.log' ] && [ ! -e '$fallback/mission-v1-heartbeat' ]"
check "attempt 2 pre-gate-0 => DIED-PRE-GATE-0 attempt=2" "printf '%s' \"$out\" | grep -q 'DIED-PRE-GATE-0.*attempt=2/3'"
rm -rf "$t" "$fallback" "$inline"

end_line=$(grep -n '^# --- SLOT VERDICT END ---' "$DRIVER" | cut -d: -f1)
release_line=$(grep -n 'rm -f "$PIDFILE"   # this instance owns' "$DRIVER" | cut -d: -f1)
start_line=$(grep -n '^# --- SLOT VERDICT START ---' "$DRIVER" | cut -d: -f1)
run_line=$(grep -n '^  _mc_run_once; RC=\$?' "$DRIVER" | cut -d: -f1)
check "slot verdict completes before PIDFILE guard release" "case '$end_line:$release_line' in *[!0-9:]*|:*|*:) false ;; *) [ '$end_line' -lt '$release_line' ] ;; esac"
check "slot verdict starts after _mc_run_once retry call" "case '$start_line:$run_line' in *[!0-9:]*|:*|*:) false ;; *) [ '$start_line' -gt '$run_line' ] ;; esac"

notify_block=$(tmpdir) || exit 1
notify_block="$notify_block/slot-notify.sh"
awk '/^# --- SLOT NOTIFY START ---/,/^# --- SLOT NOTIFY END ---/' "$DRIVER" > "$notify_block"
if [ ! -s "$notify_block" ]; then echo "FATAL: extraction of slot notify produced nothing" >&2; exit 2; fi
t=$(tmpdir) || exit 1
_mc_slot_state="$t"; MISSION_NAME=v1; RC=0; MISSION_ATTEMPT=1; TRANSIENT_RETRIES=3; LOG="$t/driver.log"; MSG_FROM=test; MISSION_GH_ISSUE=; calls="$t/calls"
_mc_bounded() { printf '%s\n' "$*" >> "$calls"; }
_mc_slot_verdict='REAPED at=gate-2'; . "$notify_block"; . "$notify_block"
_mc_slot_verdict='REAPED at=gate-3'; . "$notify_block"
_mc_slot_verdict=COMPLETED; . "$notify_block"
_mc_slot_verdict='REAPED at=gate-3'; . "$notify_block"
check "phase-2 notices use _mc_bounded and dedupe verdict episodes" "[ \"\$(wc -l < '$calls' | tr -d ' ')\" -eq 3 ] && [ \"\$(grep -c '^30 env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=[^ ]* ailang messages send' '$calls')\" -eq 3 ] && [ -f '$t/mission-v1-reaped.episode' ]"
calls_before=$(wc -l < "$calls" | tr -d ' '); _mc_slot_verdict=DIED-PRE-GATE-0; . "$notify_block"
check "phase-2 notifies DIED-PRE-GATE-0 through _mc_bounded" "[ \"\$(wc -l < '$calls' | tr -d ' ')\" -eq $((calls_before + 1)) ] && tail -1 '$calls' | grep -q 'DIED-PRE-GATE-0'"
calls_before=$(wc -l < "$calls" | tr -d ' '); _mc_slot_verdict=HEARTBEAT-MISSING; . "$notify_block"
check "phase-2 notifies HEARTBEAT-MISSING through _mc_bounded" "[ \"\$(wc -l < '$calls' | tr -d ' ')\" -eq $((calls_before + 1)) ] && tail -1 '$calls' | grep -q 'HEARTBEAT-MISSING'"
rm -rf "$t"

# Reuse the recording-only _mc_bounded stub; all episode/log/call paths are fresh temp files.
t=$(tmpdir) || exit 1
_mc_slot_state="$t"; LOG="$t/driver.log"; MISSION_GH_ISSUE=; calls="$t/calls"; : > "$calls"
_mc_slot_verdict='UNCLASSIFIED at=bogus'
# shellcheck source=/dev/null
. "$notify_block"
check "phase-2 notifies UNCLASSIFIED once through _mc_bounded" "[ \"\$(wc -l < '$calls' | tr -d ' ')\" -eq 1 ] && grep -q '^30 env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=[^ ]* ailang messages send controlplane Mission slot verdict: UNCLASSIFIED at=bogus (rc=0,' '$calls' && [ -f '$t/mission-v1-reaped.episode' ] && [ \"\$(cat '$t/mission-v1-reaped.episode')\" = 'UNCLASSIFIED at=bogus' ] && [ \"\$(wc -c < '$t/mission-v1-reaped.episode' | tr -d ' ')\" -eq 21 ]"
# shellcheck source=/dev/null
. "$notify_block"
check "phase-2 dedupes repeated UNCLASSIFIED verdict" "[ \"\$(wc -l < '$calls' | tr -d ' ')\" -eq 1 ] && [ -f '$t/mission-v1-reaped.episode' ] && [ \"\$(cat '$t/mission-v1-reaped.episode')\" = 'UNCLASSIFIED at=bogus' ] && [ \"\$(wc -c < '$t/mission-v1-reaped.episode' | tr -d ' ')\" -eq 21 ]"
_mc_slot_verdict=COMPLETED
# shellcheck source=/dev/null
. "$notify_block"
episode_reset=0; [ ! -e "$t/mission-v1-reaped.episode" ] && episode_reset=1
_mc_slot_verdict='UNCLASSIFIED at=bogus'
# shellcheck source=/dev/null
. "$notify_block"
check "phase-2 COMPLETED resets UNCLASSIFIED episode" "[ '$episode_reset' -eq 1 ] && [ \"\$(wc -l < '$calls' | tr -d ' ')\" -eq 2 ] && [ \"\$(grep -c '^30 env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=[^ ]* ailang messages send controlplane Mission slot verdict: UNCLASSIFIED at=bogus (rc=0,' '$calls')\" -eq 2 ] && [ -f '$t/mission-v1-reaped.episode' ] && [ \"\$(cat '$t/mission-v1-reaped.episode')\" = 'UNCLASSIFIED at=bogus' ]"
rm -rf "$t"

skill="$ROOT/.claude/skills/mission-control/SKILL.md"
# THE SKILL IS CORE + RESOURCES since the 2026-09-06 context split: each gate's rules —
# including its stamp instruction — moved to resources/gate-*.md so the always-loaded
# prefix fell 63k -> 12k tokens. The per-gate stamp rules still exist; asserting them
# against the core alone would report their ABSENCE when they merely moved, which is a
# test failing for the wrong reason. Concatenate, and keep asserting all eight.
skill=$(mc_test_mktemp_f mission-heartbeat) || exit 1
cat "$(dirname "$0")/../../.claude/skills/mission-control/SKILL.md" \
    "$(dirname "$0")/../../.claude/skills/mission-control/resources"/gate-*.md > "$skill" 2>/dev/null
trap 'rm -f "$skill"' EXIT
# EACH GATE NOW OWNS A FILE (2026-09-06 context split), so the old "scan the span between
# two ## Gate headings" logic is obsolete — and worse than obsolete: the concatenation has
# a stub AND a real section per gate, so a span scan stops at the stub and reports the rule
# missing when it is merely one file over. Check each gate's own resource instead, which is
# both simpler and says what it means.
_res="$ROOT/.claude/skills/mission-control/resources"
span_ok=0
for pair in 'gate-0-preflight:gate-0' 'gate-1-observe:gate-1' 'gate-2-pick:gate-2' \
            'gate-3-route:gate-3' 'gate-3b-ci-green:gate-3b' 'gate-4-record:gate-4' \
            'gate-5-retro:gate-5'; do
  file=${pair%%:*}; label=${pair#*:}
  if grep -q "stamp $label" "$_res/$file.md" 2>/dev/null; then
    span_ok=$((span_ok + 1))
  else
    echo "    $file.md carries no 'stamp $label' instruction"
  fi
done
# Gate 5 additionally stamps completion.
grep -q 'stamp complete' "$_res/gate-5-retro.md" 2>/dev/null && span_ok=$((span_ok + 1))
check "every gate section carries its own stamp instruction (8/8)" "[ '$span_ok' -eq 8 ] && grep -q 'stamp abort <reason>' '$skill'"

# Every arm above extracts a block from the driver and supplies its variables by hand.
# That seam cannot see a variable the DRIVER forgets to set: run_verdict assigned
# START_EPOCH itself, so both the SLOT VERDICT and RETRY HISTORY arms stayed green
# from iter-315 to 2026-09-03 while every real v1/docs/motoko iteration died on
# `START_EPOCH: unbound variable` under `set -u`, after its work had landed.
#
# So: for each extracted block, assert the driver actually assigns every bare
# variable it reads. Arithmetic matters — inside $(( )) a variable is named with no
# `$`, which is how the original slipped past review and past shellcheck (SC2154 is
# silent on ALL-CAPS names, verified against a positive control on this rig).
unassigned=""
for block in 'SLOT VERDICT' 'SLOT NOTIFY' 'RETRY HISTORY' 'ATTEMPT HEARTBEAT' 'HEARTBEAT STATE DIR' 'DRIVER PIN DECISION'; do
  blk=$(awk -v s="# --- $block START ---" -v e="# --- $block END ---" \
        'index($0,s){f=1} f{print} index($0,e){f=0}' "$DRIVER")
  if [ -z "$blk" ]; then unassigned="$unassigned [$block:NOT-FOUND]"; continue; fi
  # Drop nested $(...) so a command substitution's contents are not read as refs.
  stripped=$(printf '%s\n' "$blk" | sed 's/\$([^()]*)//g')
  # Match the MAXIMAL identifier, then keep only all-caps ones: matching
  # [A-Z_]+ directly truncates `$_mc_slot_state` to a bare `_`.
  refs=$(
    { printf '%s\n' "$stripped" | grep -oE '\$\{?[A-Za-z_][A-Za-z0-9_]*' | tr -d '${'
      printf '%s\n' "$stripped" | grep -F '$((' | sed 's/.*\$((//' | grep -oE '[A-Za-z_][A-Za-z0-9_]*'
    } | grep -E '^[A-Z_][A-Z0-9_]*$' | grep -E '[A-Z]' | sort -u
  )
  for v in $refs; do
    # ${VAR:-default} is safe under set -u even when unassigned.
    printf '%s\n' "$blk" | grep -q "\${$v:-" && continue
    grep -qE "(^|[[:space:]]|;|\()${v}=|export[[:space:]]+${v}\b" "$DRIVER" \
      || unassigned="$unassigned $block:$v"
  done
done
check "driver assigns every bare variable its extracted blocks read" "[ -z '$unassigned' ]"
[ -n "$unassigned" ] && echo "   unassigned:$unassigned" >&2

if [ "$fail" -eq 0 ]; then
  echo "PASS: $pass heartbeat arms ran"
  exit 0
fi
echo "FAIL: $fail heartbeat arms failed"
exit 1
