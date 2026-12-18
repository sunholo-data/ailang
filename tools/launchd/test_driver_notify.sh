#!/bin/bash
# Stubbed-channel tests over the REAL emit blocks in mission-control.sh.
# The blocks are awk-extracted from the file, never retyped: a retyped copy tests the copy.
set -uo pipefail

SP=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$SP/lib/test-tmp.sh" || exit 1
REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
# MC_NOTIFY_DRIVER: a scratch copy of the driver, for mutation drills (same as MC_CAPACITY_DRIVER).
DRV="${MC_NOTIFY_DRIVER:-$REPO_ROOT/tools/launchd/mission-control.sh}"
LAB="${TMPDIR:-/tmp}/emitlab.$$"; rm -rf "$LAB"; mkdir -p "$LAB" "$LAB/bin"

# --- M1: suite-owned PATH notifier stubs ---------------------------------------
# _mc_bounded runs `( exec "$@" )`; exec resolves EXTERNAL binaries only — a shell
# function is invisible to it (measured: `( exec f )` on a function -> rc=127). So
# the notifier stubs MUST be PATH executables, or the bounded production sends would
# exec the REAL ailang/gh and hit prod Firestore + GitHub from CI (forbidden). Each
# stub appends one ordered record to $MC_TRACE_FILE (per-arm, unified medium G1),
# honours AILANG_RC/GH_RC, and the ailang one prints the store/project env it saw so
# the child's env is observable (V4). STUB_HANG_AILANG / STUB_HANG_GH=1 select a
# never-returning variant for the bounded-cutoff arms; STUB_HANG_AILANG still counts an
# attempt first so the retry-3x/spool arm can assert attempts via the file counter even
# though the send never returns.
cat > "$LAB/bin/ailang" <<'STUB'
#!/bin/bash
if [ "${STUB_HANG:-0}" = "1" ] || [ "${STUB_HANG_AILANG:-0}" = "1" ]; then
  if [ -n "${MC_ATTEMPT_FILE:-}" ]; then
    n=0
    [ -f "$MC_ATTEMPT_FILE" ] && n=$(cat "$MC_ATTEMPT_FILE" 2>/dev/null || echo 0)
    n=$(( 10#$n + 1 ))
    printf '%s\n' "$n" > "$MC_ATTEMPT_FILE"
  fi
  while :; do sleep 1; done
fi
if [ -n "${MC_TRACE_FILE:-}" ]; then
  printf 'AILANG:%s\n' "$*" >> "$MC_TRACE_FILE"
fi
if [ -n "${MC_ATTEMPT_FILE:-}" ]; then
  n=0
  [ -f "$MC_ATTEMPT_FILE" ] && n=$(cat "$MC_ATTEMPT_FILE" 2>/dev/null || echo 0)
  n=$(( 10#$n + 1 ))
  printf '%s\n' "$n" > "$MC_ATTEMPT_FILE"
fi
printf 'store=<%s> proj=<%s>\n' "${AILANG_STORAGE_MESSAGING:-}" "${AILANG_MESSAGES_PROJECT:-}"
# STUB_AILANG_OUT lets an arm reproduce what the REAL CLI writes — notably the
# duplicate-title rejection, and the ~470-char registry banner it prints BEFORE any
# error. Both are load-bearing: the driver reads the first to classify a send, and the
# second is what hid that classification behind a head-truncated diagnostic.
[ -n "${STUB_AILANG_OUT:-}" ] && printf '%s\n' "$STUB_AILANG_OUT"
exit "${AILANG_RC:-0}"
STUB
chmod +x "$LAB/bin/ailang"

cat > "$LAB/bin/gh" <<'STUB'
#!/bin/bash
if [ "${STUB_HANG_GH:-0}" = "1" ]; then
  while :; do sleep 1; done
fi
if [ -n "${MC_TRACE_FILE:-}" ]; then
  printf 'GH:%s\n' "$*" >> "$MC_TRACE_FILE"
fi
exit "${GH_RC:-0}"
STUB
chmod +x "$LAB/bin/gh"

export PATH="$LAB/bin${PATH:+:$PATH}"

# HERMETICITY (evaluator B2): `_mc_bounded` runs `( exec "$@" )`, and a subshell inherits
# whatever the CALLING shell exported — independent of any `env VAR=val` prefix. CLAUDE.md
# tells every machine doing AILANG work to export AILANG_STORAGE_MESSAGING/PROJECT at session
# start, so in the documented operating environment the store/project guard below would stay
# green with the production `env` prefix DELETED. Measured: mutation green 37/0 with the vars
# ambient, red 36/1 without. Unset them here so the prefix is the only possible source.
unset AILANG_STORAGE_MESSAGING AILANG_MESSAGES_PROJECT

awk '/^_mc_notify\(\) \{/,/^\}/' "$DRV"                        > "$LAB/notify.sh"
awk '/^# --- DRIVER PIN DECISION START ---/,/^# --- DRIVER PIN DECISION END ---/' "$DRV" > "$LAB/pin_decision.sh"
awk '/^if \[ -n "\$_pin_degraded" \]; then/,/^fi$/' "$DRV"     > "$LAB/pin_block.sh"
awk '/^if \[ -n "\$_pin_drift_degraded" \]; then/,/^fi$/' "$DRV" > "$LAB/pin_drift_block.sh"
awk '/^if \[ -n "\$_pin_age_degraded" \]; then/,/^fi$/' "$DRV"    > "$LAB/pin_age_block.sh"
awk '/^if \[ -n "\$_lane_degraded" \]; then/,/^fi$/' "$DRV"    > "$LAB/lane_block.sh"
# M2: the age consumer (state paths + the age-degrade notice) must be awk-extracted by
# anchor too, so a retyped copy is never what the arms test (extraction guard below).
awk '/^# --- DRIVER PIN STATE PATHS START ---/,/^# --- DRIVER PIN STATE PATHS END ---/' "$DRV" > "$LAB/state_paths.sh"
# M2 fixture: bound the three D-60 paths with the REAL helpers the production wraps
# use, so the hang-cutoff and drain arms exercise the production code, not a retype.
awk '/^_mc_bounded\(\) \{/,/^\}/' "$DRV" "$REPO_ROOT/tools/launchd/lib/lane-probe.sh"                    > "$LAB/bounded.sh"
awk '/^_mc_drain_notices\(\) \{/,/^\}/' "$DRV"              > "$LAB/drain.sh"
# The drain and the notifier both classify a send through these, so the arms must load
# the PRODUCTION copies — a retyped duplicate-matcher would pass while the driver's rots.
awk '/^_mc_notice_title\(\) \{/,/^\}/' "$DRV"               > "$LAB/notice_helpers.sh"
awk '/^_mc_notice_suppressed\(\) \{/,/^\}/' "$DRV"         >> "$LAB/notice_helpers.sh"
# APPEND them to both callers' fixtures rather than making every arm source a third file.
# An arm that forgets is not a clean failure: an undefined function inside `$(...)` yields
# the EMPTY STRING, so the send goes out with `--title ''` and the arm fails somewhere far
# from the cause. Twelve arms did exactly that on the first run of this change.
cat "$LAB/notice_helpers.sh" >> "$LAB/notify.sh"
cat "$LAB/notice_helpers.sh" >> "$LAB/drain.sh"

export MC_BND="$LAB/bounded.sh"

for f in notify pin_decision pin_block pin_drift_block pin_age_block lane_block state_paths bounded drain notice_helpers; do
  if [ ! -s "$LAB/$f.sh" ]; then echo "FATAL: extraction of $f produced nothing"; exit 1; fi
done
echo "extracted: notify=$(wc -l < "$LAB/notify.sh") pin-decision=$(wc -l < "$LAB/pin_decision.sh") pin=$(wc -l < "$LAB/pin_block.sh") pin-drift=$(wc -l < "$LAB/pin_drift_block.sh") pin-age=$(wc -l < "$LAB/pin_age_block.sh") lane=$(wc -l < "$LAB/lane_block.sh") state-paths=$(wc -l < "$LAB/state_paths.sh") bounded=$(wc -l < "$LAB/bounded.sh") drain=$(wc -l < "$LAB/drain.sh") lines"

PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "  PASS: $1"; }
bad(){ FAIL=$((FAIL+1)); echo "  FAIL: $1"; echo "        trace: $2"; }
check(){ case "$2" in *"$3"*) ok "$1";; *) bad "$1" "$(printf '%s' "$2"|tr '\n' '|')";; esac; }
checkno(){ case "$2" in *"$3"*) bad "$1" "$(printf '%s' "$2"|tr '\n' '|')";; *) ok "$1";; esac; }

run() { # $1=block  $2=degraded-value  -> prints trace; env AILANG_RC/GH_RC/ISSUE tweak it
  local block="$1" val="$2"
  # A FRESH state dir per arm, not a shared one: the blocks now episode-GATE on files under
  # STATE_DIR, so two arms sharing it would let the first arm's episode marker silently
  # suppress the second's notice — an arm passing because it was deduped, not because the
  # code is right.
  local state_dir
  state_dir=$(mc_test_mktemp_d driver-notify) || return 1
  local mc_trace
  mc_trace=$(mc_test_mktemp_f driver-notify) || return 1
  local attempt_file
  attempt_file=$(mc_test_mktemp_f driver-notify) || return 1
  MC_TRACE_FILE="$mc_trace" MC_ATTEMPT_FILE="$attempt_file" /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"   # _mc_bounded (M2 production wraps the D-60 sends)
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    # log() stays a function (called directly, never through _mc_bounded) but appends to
    # the SAME unified medium the PATH stubs write, so positive AND negative checks both
    # read one trace (G1). The old split-trace medium lost AILANG records inside the
    # command-substitution subshell, so checkno assertions could pass vacuously.
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    MISSION_GH_ISSUE="${ISSUE-635}"; LOG=/tmp/x.log; REPO=/tmp/repo
    MODEL=claude-opus-5; MODEL_WHY="probe ok"
    MISSION_DESIGNER_MODEL=d; MISSION_PLANNER_MODEL=p; MISSION_EXECUTOR_MODEL=e; MISSION_EVALUATOR_MODEL=v
    STATE_DIR="$5"   # episode gating (_lane_ep/_pin_ep) reads this; unbound => set -u abort
    _pin_degraded=""; _lane_degraded=""
    . "$1"            # _mc_notify
    eval "$3=\"$4\""  # set the ledger under test
    if [ "${MC_RUN_UNSET_STATE:-0}" = "1" ]; then
      # B1 guard (evaluator finding): every other arm runs a block that exits 0, so the
      # OWN capture position of run() was untested and the G2 defect could come back silently.
      # Unsetting STATE_DIR makes the block abort under `set -u`; the subshell keeps that
      # abort from killing this script, so a non-zero rc must reach _blk_rc.
      ( unset STATE_DIR; . "$2" )
    else
      . "$2"          # the block
    fi
    _blk_rc=$?        # capture rc BEFORE any printf (G2: the old `$?` after `printf`
                      # read the rc that printf left behind, masking the block failure)
    TRACE="$(cat "$MC_TRACE_FILE" 2>/dev/null || true)"
    printf "%s" "$TRACE"
    printf "\nROUTING:%s" "${MISSION_ROUTING_NOTE:-}"
    printf "\nATTEMPTS:%s" "$(cat "$MC_ATTEMPT_FILE" 2>/dev/null || printf 0)"
    printf "\nRC:%s\n" "$_blk_rc"
  ' _ "$LAB/notify.sh" "$LAB/$block.sh" \
    "$( [ "$block" = pin_block ] && echo _pin_degraded || echo _lane_degraded )" "$val" "$state_dir" 2>&1
  rm -rf "$state_dir" "$mc_trace" "$attempt_file"
}

run_drift() { # $1=status $2=drift $3=threshold $4=state-value (absent for no file)
  local state_dir="$LAB/state.$$.${RUN_SEQ:-0}"
  RUN_SEQ=$((${RUN_SEQ:-0}+1))
  rm -rf "$state_dir"; mkdir -p "$state_dir"
  if [ "$4" != absent ]; then printf '%s\n' "$4" > "$state_dir/pin-drift"; fi
  local mc_trace
  mc_trace=$(mc_test_mktemp_f driver-notify) || return 1
  local attempt_file
  attempt_file=$(mc_test_mktemp_f driver-notify) || return 1
  MC_TRACE_FILE="$mc_trace" MC_ATTEMPT_FILE="$attempt_file" /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"   # _mc_bounded
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=motoko; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-motoko
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/pinned/driver-worktree
    AILANG_DRIVER_SRC=/source/ailang-motoko
    PIN_STATUS="$1"; PIN_DRIFT="$2"; AILANG_DRIVER_DRIFT_WARN="$3"
    PIN_DRIFT_FILE="$4/pin-drift"; PIN_NOTE="pinned test note"
    # M2 neutral: the age consumer is sourced on EVERY drift arm too (its inputs are
    # supplied to the same $4 state dir) but PIN_AGE=0 keeps it below any warn threshold,
    # so no existing drift arm changes its inputs, its sends, or its PASS name (D-3).
    PIN_AGE=0; PIN_AGE_FILE="$4/pin-age"
    # The extracted blocks read STATE_DIR (episode gating: _lane_ep, _pin_ep). The lab
    # supplies every other driver variable but never this one, so under `set -u` the block
    # aborts on an unbound variable before any assertion runs — 9 arms here failing for the
    # harness rather than for the code. Point it at the same per-arm temp dir as $4.
    STATE_DIR="$4"
    _pin_degraded=""; _pin_drift_degraded=""
    . "$5"
    . "$6"
    echo "DECISION_RC:$?"
    . "$7"            # pin_drift_block
    . "$8"            # pin_age_block (sourced between drift and pin; PIN_AGE=0 neutral)
    . "$9"            # pin_block
    TRACE="$(cat "$MC_TRACE_FILE" 2>/dev/null || true)"
    if [ -f "$PIN_DRIFT_FILE" ]; then
      echo "STATE:$(cat "$PIN_DRIFT_FILE")"
    else
      echo "STATE:absent"
    fi
    printf "%s" "$TRACE"
  ' _ "$1" "$2" "$3" "$state_dir" "$LAB/notify.sh" "$LAB/pin_decision.sh" "$LAB/pin_drift_block.sh" "$LAB/pin_age_block.sh" "$LAB/pin_block.sh" 2>&1
  rm -rf "$state_dir" "$mc_trace" "$attempt_file"
}

arm_ok() { # $1=name $2=trace $3=required substring; remaining args are forbidden substrings
  local name="$1" trace="$2" required="$3" forbidden
  shift 3
  case "$trace" in *"DECISION_RC:0"*) ;; *) bad "$name" "$(printf '%s' "$trace"|tr '\n' '|')"; return;; esac
  case "$trace" in *"$required"*) ;; *) bad "$name" "$(printf '%s' "$trace"|tr '\n' '|')"; return;; esac
  for forbidden in "$@"; do
    case "$trace" in *"$forbidden"*) bad "$name" "$(printf '%s' "$trace"|tr '\n' '|')"; return;; esac
  done
  ok "$name"
}

# --- M2: PIN_AGE consumer harnesses ---------------------------------------------
# run_age: modeled on run_drift with the same discipline — per-arm mktemp -d state,
# stubbed channels, the extracted blocks sourced from $LAB, DECISION_RC surfaced, and
# the AGE state file echoed. $1=status $2=age $3=warn ("" leaves AILANG_DRIVER_AGE_WARN
# genuinely unset) $4=age-state-value (absent = no pre-seeded state file). Identity
# fixtures come from AGE_REF/AGE_SHA/AGE_BASE (defaults match the drift harness), so the
# age-q arm can rebind the pinned ref to origin/feature by setting AGE_REF.
run_age() {
  local state_dir="$LAB/age.$$.${RUN_SEQ:-0}"
  RUN_SEQ=$((${RUN_SEQ:-0}+1))
  rm -rf "$state_dir"; mkdir -p "$state_dir"
  if [ "$4" != absent ]; then printf '%s\n' "$4" > "$state_dir/pin-age"; fi
  local mc_trace
  mc_trace=$(mc_test_mktemp_f driver-notify) || return 1
  MC_TRACE_FILE="$mc_trace" /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"   # _mc_bounded
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=motoko; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-motoko
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/pinned/driver-worktree
    AILANG_DRIVER_SRC=/source/ailang-motoko
    PIN_STATUS="$1"; PIN_AGE="$2"
    if [ -n "$3" ]; then AILANG_DRIVER_AGE_WARN="$3"; else unset AILANG_DRIVER_AGE_WARN; fi
    PIN_AGE_FILE="$4/pin-age"; PIN_DRIFT=0; PIN_DRIFT_FILE="$4/pin-drift"; PIN_NOTE="pinned test note"
    STATE_DIR="$4"
    AILANG_DRIVER_REF="${AGE_REF:-origin/dev}"
    AILANG_DRIVER_PINNED="${AGE_SHA:-deadbee}"
    AILANG_DRIVER_AGE_BASE_SHA="${AGE_BASE:-<40-hex-fixture>}"
    _pin_degraded=""; _pin_drift_degraded=""; _pin_age_degraded=""
    . "$5"   # notify
    . "$6"   # pin_decision
    echo "DECISION_RC:$?"
    . "$7"   # pin_age_block
    . "$8"   # pin_block (so the STALE arm can prove the ORIGINAL pin-failure notice survives)
    TRACE="$(cat "$MC_TRACE_FILE" 2>/dev/null || true)"
    if [ -f "$PIN_AGE_FILE" ]; then
      echo "AGE_STATE:$(cat "$PIN_AGE_FILE")"
    else
      echo "AGE_STATE:absent"
    fi
    printf "%s" "$TRACE"
  ' _ "$1" "$2" "$3" "$state_dir" "$LAB/notify.sh" "$LAB/pin_decision.sh" "$LAB/pin_age_block.sh" "$LAB/pin_block.sh" 2>&1
  rm -rf "$state_dir" "$mc_trace"
}

# run_both: AC-L (age-independent) — ONE shared mktemp -d STATE_DIR across four sequential
# fires (drift,age), each sourcing notify+decision+drift-block+age-block into its OWN fresh
# MC_TRACE_FILE (so sends are attributable to a single fire), echoed as fire-delimited
# blocks so the four assertions can scope state files AND per-type sends per step.
run_both() { # $1..$8 = four (drift,age) pairs
  local state_dir
  state_dir=$(mc_test_mktemp_d driver-notify) || return 1
  local out
  out=$(mc_test_mktemp_f driver-notify) || return 1
  local i=1
  while [ $i -le 4 ]; do
    eval "local _d=\"\$$((i*2-1))\""
    eval "local _a=\"\$$((i*2))\""
    local t
    t=$(mc_test_mktemp_f driver-notify) || return 1
    printf "===FIRE:%s===\n" "$i" >> "$out"
    MC_TRACE_FILE="$t" /bin/bash -c '
      set -uo pipefail
      . "$MC_BND"
      NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
      log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
      MISSION_NAME=motoko; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-motoko
      MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/pinned/driver-worktree
      AILANG_DRIVER_SRC=/source/ailang-motoko
      PIN_STATUS=pinned; PIN_DRIFT="$1"; PIN_AGE="$2"
      AILANG_DRIVER_DRIFT_WARN=25; AILANG_DRIVER_AGE_WARN=25
      PIN_DRIFT_FILE="$3/pin-drift"; PIN_AGE_FILE="$3/pin-age"; PIN_NOTE="pinned test note"
      STATE_DIR="$3"
      AILANG_DRIVER_REF=origin/dev; AILANG_DRIVER_PINNED=deadbee; AILANG_DRIVER_AGE_BASE_SHA=fixture
      _pin_degraded=""; _pin_drift_degraded=""; _pin_age_degraded=""
      . "$4"   # notify
      . "$5"   # pin_decision
      . "$6"   # pin_drift_block
      . "$7"   # pin_age_block
      printf "DRIFT_STATE:%s\n" "$( [ -f "$3/pin-drift" ] && head -1 "$3/pin-drift" || printf absent )"
      printf "AGE_STATE:%s\n" "$( [ -f "$3/pin-age" ] && head -1 "$3/pin-age" || printf absent )"
      cat "$MC_TRACE_FILE" 2>/dev/null || true
    ' _ "$_d" "$_a" "$state_dir" "$LAB/notify.sh" "$LAB/pin_decision.sh" "$LAB/pin_drift_block.sh" "$LAB/pin_age_block.sh" >> "$out"
    i=$((i+1))
  done
  printf "===END===\n" >> "$out"
  cat "$out"
  rm -rf "$state_dir" "$out"
}

# _fireblock $output $fire# — print the block for a single fire, delimited by the next
# FIRE marker (or ==END== for the last).
_fireblock() {
  local out="$1" f="$2" start end
  start="===FIRE:$f==="
  if [ "$f" -ge 4 ]; then end="===END==="; else end="===FIRE:$((f+1))==="; fi
  awk -v s="$start" -v e="$end" 'index($0,s){p=1;next} p&&index($0,e){exit} p' <<<"$out"
}

echo "== pin notice =="
T=$(run pin_block "- driver pin: FAILED") || exit 1
check "fires on both channels (ailang)"     "$T" "AILANG:messages send controlplane"
check "posts to the bookkeeping issue"      "$T" "GH:issue comment 635"
check "titled as UNPINNED"                  "$T" "driver ran UNPINNED"
check "names the tracking issue"            "$T" "#558"
# M1 G1 tripwire: this fires genuinely, so the SAME "no ailang call" checkno assertions
# below MUST be able to see AILANG: here — proves they read the unified medium.
check "positive control: unified medium shows genuine AILANG fire (checkno would FAIL)" "$T" "AILANG:"

echo "== pin notice: SILENT when healthy (the control) =="
T=$(run pin_block "") || exit 1
checkno "no ailang call"                    "$T" "AILANG:"
checkno "no gh call"                        "$T" "GH:"

echo "== failed post is LOUD, and never aborts =="
T=$(AILANG_RC=1 run pin_block "- x") || exit 1
check "warns on send failure"               "$T" "LOG:WARNING: driver-pin notice FAILED to send"
check "block still exits 0"                 "$T" "RC:0"
check "retry: attempts recorded across subshells (file counter)" "$T" "ATTEMPTS:3"
T=$(GH_RC=1 run pin_block "- x") || exit 1
check "warns on issue failure"              "$T" "LOG:WARNING: driver-pin notice FAILED to post"
check "block still exits 0"                 "$T" "RC:0"

echo "== unset issue warns rather than silently skipping =="
T=$(ISSUE= run pin_block "- x") || exit 1
check "warns on unset issue"                "$T" "MISSION_GH_ISSUE is unset"
checkno "no gh call attempted"              "$T" "GH:issue"

echo "== REGRESSION: lane block still works through the extracted _mc_notify =="
T=$(run lane_block "- codex lane down") || exit 1
check "lane fires on ailang"                "$T" "AILANG:messages send controlplane"
checkno "lane does NOT comment on the issue (digest carries it)" "$T" "GH:issue"
check "lane sets the digest routing note"   "$T" "ROUTING:lanes degraded: codex lane down"
check "lane keeps its own title"            "$T" "executor/planner lane degraded"
check "lane logs its summary"               "$T" "LOG:LANE DEGRADED this fire"
T=$(run lane_block "") || exit 1
checkno "lane SILENT when healthy"          "$T" "AILANG:"
check "no routing note when healthy"        "$T" "ROUTING:
ATTEMPTS"

echo "== EPISODE GATING: suppression + recovery reset (#978) =="
# #978: both dedupe guards (_lane_ep/_pin_ep fingerprints over a digit-stripped
# ledger) had NO test at any level — both guards could be deleted with the suite
# still green. These arms pin, against the EXTRACTED production blocks:
#   (a) the second identical notice is suppressed (sends stay at 1) and the
#       suppression is logged,
#   (b) a CHANGED reason re-announces,
#   (c) healing clears the marker so the NEXT episode announces again,
#   (d) the fingerprint strips digits, so a moving counter cannot defeat the gate.
run_episode_seq() { # $1=block; remaining args = ledger values, in fire order ("" = healed)
  local block="$1"; shift
  local state_dir="$LAB/epstate.$$.$block"
  rm -rf "$state_dir"; mkdir -p "$state_dir"
  local mc_trace
  mc_trace=$(mc_test_mktemp_f driver-notify) || return 1
  local attempt_file
  attempt_file=$(mc_test_mktemp_f driver-notify) || return 1
  MC_TRACE_FILE="$mc_trace" MC_ATTEMPT_FILE="$attempt_file" /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/tmp/repo
    MODEL=claude-opus-5; MODEL_WHY="probe ok"
    MISSION_DESIGNER_MODEL=d; MISSION_PLANNER_MODEL=p; MISSION_EXECUTOR_MODEL=e; MISSION_EVALUATOR_MODEL=v
    STATE_DIR="$1"   # episode gating (_lane_ep/_pin_ep) reads this
    _pin_degraded=""; _lane_degraded=""
    . "$2"            # _mc_notify
    ledger_var=$( [ "$3" = pin_block ] && echo _pin_degraded || echo _lane_degraded )
    ep_file="$STATE_DIR/mission-v1-$( [ "$3" = pin_block ] && echo driver-pin || echo lane-degraded ).episode"
    # positional args: $1=STATE_DIR $2=notify.sh $3=block name $4=block path
    # $5.. = the ledger values, one per fire
    phase=0
    for val in "${@:5}"; do
      phase=$((phase+1))
      : > "$MC_TRACE_FILE"   # per-phase medium: each phase gets its own send count
      eval "$ledger_var=\"\$val\""
      . "$4"                 # the REAL extracted block
      n=$(grep -c "^AILANG:messages send controlplane" "$MC_TRACE_FILE" 2>/dev/null || true); n=${n:-0}
      if [ -f "$ep_file" ]; then m=present; else m=absent; fi
      suppressed=no
      case "$(cat "$MC_TRACE_FILE" 2>/dev/null)" in *"unchanged this episode"*|*"notice suppressed"*) suppressed=yes;; esac
      printf "PHASE%s:sends=%s marker=%s suppressed=%s\n" "$phase" "$n" "$m" "$suppressed"
    done
  ' _ "$state_dir" "$LAB/notify.sh" "$block" "$LAB/$block.sh" "$@" 2>&1
  rm -rf "$state_dir" "$mc_trace" "$attempt_file"
}

T=$(run_episode_seq lane_block "- codex lane down" "- codex lane down" "- planner lane down" "") || exit 1
check "lane ep: first fire announces"           "$T" "PHASE1:sends=1 marker=present"
check "lane ep: second identical fire suppressed" "$T" "PHASE2:sends=0 marker=present suppressed=yes"
check "lane ep: changed reason re-announces"    "$T" "PHASE3:sends=1 marker=present suppressed=no"
check "lane ep: heal clears the marker"         "$T" "PHASE4:sends=0 marker=absent"
checkno "lane ep: heal announces nothing"       "$T" "PHASE4:sends=1"

T=$(run_episode_seq lane_block "- codex lane down rc=17" "- codex lane down rc=99") || exit 1
check "lane ep: moving rc (digit strip) does not re-announce" "$T" "PHASE2:sends=0 marker=present suppressed=yes"

T=$(run_episode_seq pin_block "- driver pin: FAILED" "- driver pin: FAILED" "- driver pin: FAILED (other clone)" "") || exit 1
check "pin ep: first fire announces"            "$T" "PHASE1:sends=1 marker=present"
check "pin ep: second identical fire suppressed" "$T" "PHASE2:sends=0 marker=present suppressed=yes"
check "pin ep: changed reason re-announces"     "$T" "PHASE3:sends=1 marker=present suppressed=no"
check "pin ep: heal clears the marker"          "$T" "PHASE4:sends=0 marker=absent"

echo "== RC capture: not masked by printf (G2) =="
# Drop the STATE_DIR assignment; the sourced pin_block reads $STATE_DIR for spool/episode
# gating, so under `set -u` it aborts rc=1. With the old code the `$?`-after-`printf`
# masked this as RC:0; the capture-before-printf fix must surface RC:1.
_rc_trace=$(mc_test_mktemp_f driver-notify) || exit 1
T=$(AILANG_RC=1 MC_TRACE_FILE="$_rc_trace" /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"   # _mc_bounded
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/tmp/repo
    MODEL=claude-opus-5; MODEL_WHY="probe ok"
    # STATE_DIR deliberately NOT set => the block aborts under `set -u`. Source it in a
    # subshell so the abort returns rc=1 to us instead of killing this whole shell
    # before we can capture it.
    _pin_degraded="- x"; _lane_degraded="- x"
    . "$1"
    ( . "$2" )
    _rc=$?
    printf "RC:%s\n" "$_rc"
  ' _ "$LAB/notify.sh" "$LAB/pin_block.sh" 2>&1)
rm -f "$_rc_trace"
check "RC capture: block failure visible, not masked by printf" "$T" "RC:1"

# The check above exercises a standalone reimplementation. This one exercises run() ITSELF —
# the harness behind 20+ of this suite's assertions, and the only place the G2 fix actually
# ships. Without it, moving run()'s `_blk_rc=$?` back after the printfs leaves the suite
# fully green (measured 37/0 before this arm existed).
export MC_RUN_UNSET_STATE=1
_rc_run=$(run pin_block "- x") || exit 1
unset MC_RUN_UNSET_STATE
check "RC capture: run() itself surfaces a failing block, not printf's status" "$_rc_run" "RC:1"

echo "== held pin source-clone drift =="
T=$(run_drift pinned 170 25 absent) || exit 1
case "$T" in *"DECISION_RC:0"*"AILANG:messages send controlplane"*"GH:issue comment 635"*"/source/ailang-motoko"*"170"*) ok "drift-a: first threshold notice reaches both channels with path/count";; *) bad "drift-a: first threshold notice reaches both channels with path/count" "$(printf '%s' "$T"|tr '\n' '|')";; esac
T=$(run_drift pinned 170 25 170) || exit 1
arm_ok "drift-b: equal state dedupes" "$T" "STATE:170" "AILANG:" "GH:"
T=$(run_drift pinned 340 25 170) || exit 1
arm_ok "drift-c: doubling notifies" "$T" "AILANG:messages send controlplane" "STATE:170"
T=$(run_drift pinned 3 25 170) || exit 1
arm_ok "drift-d: below threshold is silent and re-arms" "$T" "STATE:absent" "AILANG:" "GH:"
T=$(run_drift disabled 170 25 absent) || exit 1
arm_ok "drift-e: disabled pin is silent" "$T" "STATE:absent" "AILANG:" "GH:"
T=$(run_drift pinned '?' 25 absent) || exit 1
arm_ok "drift-f: unknown drift is log-only" "$T" "LOG:driver pin drift: unknown" "AILANG:" "GH:"
T=$(run_drift STALE 170 25 absent) || exit 1
case "$T" in *"DECISION_RC:0"*"driver ran UNPINNED"*) case "$T" in *"source clone drifted"*) bad "drift-g: STALE keeps original notice only" "$(printf '%s' "$T"|tr '\n' '|')";; *) ok "drift-g: STALE keeps original notice only";; esac;; *) bad "drift-g: STALE keeps original notice only" "$(printf '%s' "$T"|tr '\n' '|')";; esac

# drift-h: the body must name the SOURCE CLONE, never $REPO. On the pinned pass pin-root.sh has
# already exported MISSION_WORKDIR=<pin worktree>, and REPO is derived from it — so a body built
# from $REPO tells the human to reconcile a detached throwaway whose drift is 0 by construction.
# Measured live 2026-08-23: MISSION_WORKDIR=/Users/.../.ailang-driver-pin/motoko while
# AILANG_DRIVER_SRC=/Users/.../dev/sunholo-data/ailang-motoko at 170 behind.
T=$(run_drift pinned 170 25 absent) || exit 1
arm_ok "drift-h: notice names the source clone, not the pin worktree" "$T" "/source/ailang-motoko" "/pinned/driver-worktree"

# drift-i: a threshold of 0 persists a previous of 0, after which `-ge $((0 * 2))` is TRUE on every
# fire — the post-every-90-minutes outcome the doubling rule exists to prevent, reached through the
# block's own config knob. The floor coerces it to 25, so a drift of 3 is BELOW threshold and stays
# silent. Remove the floor and this arm reds, because 3 -ge 0 notifies.
T=$(run_drift pinned 3 0 absent) || exit 1
arm_ok "drift-i: a non-positive threshold is floored, not obeyed" "$T" "using 25" "AILANG:" "GH:"

# drift-j: PIN_DRIFT unset under `set -u` must be handled, not abort. Unreachable through
# pin-root.sh today (it sets PIN_STATUS and PIN_DRIFT on consecutive lines) — pinned here so the
# invariant is enforced rather than assumed, per the evaluator's finding 4.
_drj_trace=$(mc_test_mktemp_f driver-notify) || exit 1
T=$(MC_TRACE_FILE="$_drj_trace" /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"   # _mc_bounded
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=motoko; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-motoko
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/pinned/driver-worktree
    AILANG_DRIVER_SRC=/source/ailang-motoko
    PIN_STATUS=pinned; PIN_DRIFT_FILE=/tmp/nonexistent.$$/pin-drift; PIN_NOTE=n
    _pin_degraded=""; _pin_drift_degraded=""
    . "$1"
    . "$2"
    echo "DECISION_RC:$?"
    . "$3"
    TRACE="$(cat "$MC_TRACE_FILE" 2>/dev/null || true)"
    printf "%s" "$TRACE"
  ' _ "$LAB/notify.sh" "$LAB/pin_decision.sh" "$LAB/pin_drift_block.sh" 2>&1)
rm -f "$_drj_trace"
arm_ok "drift-j: unset PIN_DRIFT is log-only, not a set -u abort" "$T" "LOG:driver pin drift: unknown" "AILANG:" "GH:"

# --- M2: PIN_AGE consumer arms (AC-E..M, AC-O, AC-Q notice) ---------------
echo "== age state paths =="
_apv=$(mc_test_mktemp_d driver-notify) || exit 1
_apm=$(mc_test_mktemp_d driver-notify) || exit 1
STATE_DIR="$_apv" MISSION_NAME=v1 . "$LAB/state_paths.sh"
if [ "$PIN_AGE_FILE" = "$_apv/mission-control.pin-age" ]; then
  ok "age-paths-v1: v1 resolves mission-control.pin-age"
else
  bad "age-paths-v1: v1 resolves mission-control.pin-age" "got $PIN_AGE_FILE"
fi
if [ "$PIN_AGE_FILE" != "$PIN_DRIFT_FILE" ]; then
  ok "age-paths-v1: age path is distinct from the drift path"
else
  bad "age-paths-v1: age path is distinct from the drift path" "age=$PIN_AGE_FILE drift=$PIN_DRIFT_FILE"
fi
STATE_DIR="$_apm" MISSION_NAME=motoko . "$LAB/state_paths.sh"
if [ "$PIN_AGE_FILE" = "$_apm/mission-motoko.pin-age" ]; then
  ok "age-paths-mission: motoko resolves mission-motoko.pin-age"
else
  bad "age-paths-mission: motoko resolves mission-motoko.pin-age" "got $PIN_AGE_FILE"
fi
if [ "$PIN_AGE_FILE" != "$PIN_DRIFT_FILE" ]; then
  ok "age-paths-mission: age path is distinct from the drift path"
else
  bad "age-paths-mission: age path is distinct from the drift path" "age=$PIN_AGE_FILE drift=$PIN_DRIFT_FILE"
fi
rm -rf "$_apv" "$_apm"

echo "== age notification arms =="
T=$(run_age pinned 25 25 absent) || exit 1
case "$T" in
  *"AILANG:messages send controlplane"*"driver pin is stale (25 behind)"*"GH:issue comment 635"*)
    ok "age-a: first threshold age notice reaches both channels with count";;
  *) bad "age-a: first threshold age notice reaches both channels with count" "$(printf '%s' "$T"|tr '\n' '|')";; esac
case "$T" in
  *"Pinned ref: origin/dev"*"Target SHA: deadbee"*"Baseline origin/dev SHA:"*)
    ok "age-a: notice carries pinned ref, target SHA and baseline SHA";;
  *) bad "age-a: notice carries pinned ref, target SHA and baseline SHA" "$(printf '%s' "$T"|tr '\n' '|')";; esac
case "$T" in
  *"executing code 25 commits behind origin/dev"*)
    ok "age-a: notice carries the executing-old-code wording";;
  *) bad "age-a: notice carries the executing-old-code wording" "$(printf '%s' "$T"|tr '\n' '|')";; esac
# The two trailing explanatory sentences are asserted too (judge r1 finding: inverting them left the
# suite green). Both sentences are design-frozen wording, so a substring of each is pinned.
case "$T" in
  *"newer than this pin is NOT in effect"*"repeats only when the measured pin age doubles"*)
    ok "age-a: notice carries the not-in-effect and repeat-on-doubling sentences";;
  *) bad "age-a: notice carries the not-in-effect and repeat-on-doubling sentences" "$(printf '%s' "$T"|tr '\n' '|')";; esac
case "$T" in
  *"AGE_STATE:25"*) ok "age-a: age state stores 25";;
  *) bad "age-a: age state stores 25" "$(printf '%s' "$T"|tr '\n' '|')";; esac

T=$(run_age pinned 170 25 170) || exit 1
arm_ok "age-b: equal age dedupes, state unchanged, no sends" "$T" "AGE_STATE:170" "AILANG:" "GH:"
case "$T" in *"deduped until doubling from 170"*) ok "age-b: dedupe is logged positively with the previous count";; *) bad "age-b: dedupe is logged positively with the previous count" "$(printf '%s' "$T"|tr '\n' '|')";; esac

T=$(run_age pinned 340 25 170) || exit 1
case "$T" in *"AGE_STATE:340"*"AILANG:messages send controlplane"*"driver pin is stale (340 behind)"*"GH:issue comment 635"*) ok "age-c: doubling notifies both channels and stores 340";; *) bad "age-c: doubling notifies both channels and stores 340" "$(printf '%s' "$T"|tr '\n' '|')";; esac
T=$(run_age pinned 339 25 170) || exit 1
arm_ok "age-c2: one below doubling (339) dedupes" "$T" "AGE_STATE:170" "AILANG:" "GH:"

T=$(run_age pinned 3 25 170) || exit 1
arm_ok "age-d: below threshold re-arms and removes age state" "$T" "AGE_STATE:absent" "AILANG:" "GH:"
T=$(run_age pinned 25 25 absent) || exit 1
case "$T" in *"AGE_STATE:25"*"AILANG:messages send controlplane"*"driver pin is stale (25 behind)"*"GH:issue comment 635"*) ok "age-d-followup: threshold age emits again after re-arm";; *) bad "age-d-followup: threshold age emits again after re-arm" "$(printf '%s' "$T"|tr '\n' '|')";; esac

T=$(run_age pinned '?' 25 170) || exit 1
case "$T" in *"AGE_STATE:170"*) arm_ok "age-f: unknown age is log-only and preserves state" "$T" "LOG:driver pin age: unknown" "AILANG:" "GH:";; *) bad "age-f: unknown age is log-only and preserves state" "$(printf '%s' "$T"|tr '\n' '|')";; esac
T=$(run_age pinned abc 25 170) || exit 1
case "$T" in *"AGE_STATE:170"*) arm_ok "age-f2: malformed age is log-only and preserves state" "$T" "LOG:driver pin age: unknown" "AILANG:" "GH:";; *) bad "age-f2: malformed age is log-only and preserves state" "$(printf '%s' "$T"|tr '\n' '|')";; esac

T=$(run_age pinned 3 0 absent) || exit 1
check "age-i1: zero warn is floored loudly to 25" "$T" "AILANG_DRIVER_AGE_WARN='0' is not a positive integer; using 25"
T=$(run_age pinned 3 -1 absent) || exit 1
check "age-i2: negative warn is floored loudly to 25" "$T" "AILANG_DRIVER_AGE_WARN='-1' is not a positive integer; using 25"
T=$(run_age pinned 3 abc absent) || exit 1
check "age-i3: malformed warn is floored loudly to 25" "$T" "AILANG_DRIVER_AGE_WARN='abc' is not a positive integer; using 25"
T=$(run_age pinned 3 '' absent) || exit 1
checkno "age-i4: unset warn defaults quietly (no floor log)" "$T" "is not a positive integer"
T=$(run_age pinned 3 2 absent) || exit 1
case "$T" in *"AILANG:messages send controlplane"*"driver pin is stale (3 behind)"*) ok "age-i5: positive override below 25 stays valid (2 emits at age 3)";; *) bad "age-i5: positive override below 25 stays valid (2 emits at age 3)" "$(printf '%s' "$T"|tr '\n' '|')";; esac

# age-j: PIN_AGE genuinely unset under `set -u` (drift-j's standalone heredoc shape).
_agj_trace=$(mc_test_mktemp_f driver-notify) || exit 1
T=$(MC_TRACE_FILE="$_agj_trace" /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=motoko; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-motoko
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/pinned/driver-worktree
    AILANG_DRIVER_SRC=/source/ailang-motoko
    PIN_STATUS=pinned; PIN_AGE_FILE=/tmp/nonexistent.$$/pin-age; PIN_NOTE=n
    _pin_degraded=""; _pin_drift_degraded=""; _pin_age_degraded=""
    . "$1"
    . "$2"
    echo "DECISION_RC:$?"
    . "$3"
    TRACE="$(cat "$MC_TRACE_FILE" 2>/dev/null || true)"
    printf "%s" "$TRACE"
  ' _ "$LAB/notify.sh" "$LAB/pin_decision.sh" "$LAB/pin_age_block.sh" 2>&1)
rm -f "$_agj_trace"
arm_ok "age-j: unset PIN_AGE under set -u is log-only, not an abort" "$T" "LOG:driver pin age: unknown" "AILANG:" "GH:"

# previous state ABSENT on purpose: with prev=170 the doubling dedupe hid a deleted status guard
# (MUT-R survived the drill at iter-354); absent state makes the guard the only suppressor.
T=$(run_age STALE 30 25 absent) || exit 1
case "$T" in *"AGE_STATE:absent"*"driver ran UNPINNED"*)
  case "$T" in *"driver pin is stale"*) bad "age-m1: STALE skips age with no pin-age send, state untouched" "$(printf '%s' "$T"|tr '\n' '|')";; *) ok "age-m1: STALE skips age with no pin-age send, state untouched";; esac;;
  *) bad "age-m1: STALE skips age with no pin-age send, state untouched" "$(printf '%s' "$T"|tr '\n' '|')";; esac
case "$T" in *"driver ran UNPINNED"*) ok "age-m2: the original pin-failure notice still works";; *) bad "age-m2: the original pin-failure notice still works" "$(printf '%s' "$T"|tr '\n' '|')";; esac
T=$(run_age disabled 30 25 absent) || exit 1
arm_ok "age-m3: disabled skips age silently with state untouched" "$T" "AGE_STATE:absent" "AILANG:" "GH:"

# AC-L: four sequential fires over ONE shared STATE_DIR; both state files AND the per-type
# sends are asserted at EACH step (titles: `source clone drifted` vs `driver pin is stale`).
echo "== age-independent (AC-L) =="
T=$(run_both 170 30 170 60 340 60 340 3) || exit 1
_fb=$(_fireblock "$T" 1)
case "$_fb" in *"DRIFT_STATE:170"*"AGE_STATE:30"*"pinned source clone drifted (170 behind)"*"driver pin is stale (30 behind)"*) ok "age-independent-1: drift 170 + age 30 emits both notices";; *) bad "age-independent-1: drift 170 + age 30 emits both notices" "$(printf '%s' "$_fb"|tr '\n' '|')";; esac
_fb=$(_fireblock "$T" 2)
case "$_fb" in *"DRIFT_STATE:170"*"AGE_STATE:60"*"driver pin is stale (60 behind)"*)
  case "$_fb" in *"source clone drifted (170 behind)"*) bad "age-independent-2: age 60 emits age only, drift state stays 170" "$(printf '%s' "$_fb"|tr '\n' '|')";; *) ok "age-independent-2: age 60 emits age only, drift state stays 170";; esac;;
  *) bad "age-independent-2: age 60 emits age only, drift state stays 170" "$(printf '%s' "$_fb"|tr '\n' '|')";; esac
_fb=$(_fireblock "$T" 3)
case "$_fb" in *"DRIFT_STATE:340"*"AGE_STATE:60"*"pinned source clone drifted (340 behind)"*)
  case "$_fb" in *"driver pin is stale (60 behind)"*) bad "age-independent-3: drift 340 emits drift only, age state stays 60" "$(printf '%s' "$_fb"|tr '\n' '|')";; *) ok "age-independent-3: drift 340 emits drift only, age state stays 60";; esac;;
  *) bad "age-independent-3: drift 340 emits drift only, age state stays 60" "$(printf '%s' "$_fb"|tr '\n' '|')";; esac
_fb=$(_fireblock "$T" 4)
case "$_fb" in *"DRIFT_STATE:340"*"AGE_STATE:absent"*)
  case "$_fb" in *"driver pin is stale"*|*"source clone drifted"*) bad "age-independent-4: age 3 removes age state only, drift state stays 340" "$(printf '%s' "$_fb"|tr '\n' '|')";; *) ok "age-independent-4: age 3 removes age state only, drift state stays 340";; esac;;
  *) bad "age-independent-4: age 3 removes age state only, drift state stays 340" "$(printf '%s' "$_fb"|tr '\n' '|')";; esac

echo "== age-q: ref binding =="
T=$(AGE_REF=origin/feature AGE_SHA=ffffffffffffffffffffffffffffffffffffffff AGE_BASE=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb run_age pinned 26 25 absent) || exit 1
case "$T" in *"AILANG:messages send controlplane"*"GH:issue comment 635"*"origin/feature"*)
  case "$T" in *"Pinned ref: origin/dev"*|*"Pinned ref: \`origin/dev\`"*) bad "age-q: notice sends on both channels and names origin/feature, never a hardcoded origin/dev ref" "$(printf '%s' "$T"|tr '\n' '|')";; *) ok "age-q: notice sends on both channels and names origin/feature, never a hardcoded origin/dev ref";; esac;;
  *) bad "age-q: notice sends on both channels and names origin/feature, never a hardcoded origin/dev ref" "$(printf '%s' "$T"|tr '\n' '|')";; esac
case "$T" in *"AGE_STATE:26"*"Baseline origin/dev SHA: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"*) ok "age-q: baseline SHA is printed and age state stores 26";; *) bad "age-q: baseline SHA is printed and age state stores 26" "$(printf '%s' "$T"|tr '\n' '|')";; esac

# --- M2: bounded production D-60 paths -------------------------------------------
# run_bounded DEADLINE OUTPUTFILE CMD... — run CMD in a background subshell with an
# outer test-level deadline; SIGKILL the whole tree at the deadline and return 124.
# Bounded-wait discipline: a removed production bound must FAIL this arm cleanly
# rather than wedge CI (rule 7).
_run_bounded_killtree() {
  local p="$1" c
  for c in $(pgrep -P "$p" 2>/dev/null); do _run_bounded_killtree "$c"; done
  kill -9 "$p" 2>/dev/null
}
run_bounded() {
  local dl="$1" out="$2"; shift 2
  ( "$@" >"$out" 2>&1 ) &
  local pid=$!
  local outer=$(( $(date +%s) + dl ))
  while kill -0 "$pid" 2>/dev/null; do
    if [ "$(date +%s)" -ge "$outer" ]; then _run_bounded_killtree "$pid"; return 124; fi
    sleep 1
  done
  wait "$pid" 2>/dev/null; return $?
}

# (1) single-shot _mc_bounded against a never-returning send stub: rc=124, <=7s.
# Uses the REAL _mc_bounded helper directly (production-independent), outer 15s.
_ss_trace=$(mc_test_mktemp_f driver-notify) || exit 1
_ss_outf=$(mc_test_mktemp_f driver-notify) || exit 1
_ss_beg=$(date +%s)
run_bounded 15 "$_ss_outf" env MC_TRACE_FILE="$_ss_trace" STUB_HANG_AILANG=1 \
  /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    _mc_bounded 2 env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac \
      ailang messages send controlplane "hang" --from mission-control
    echo "HANG_RC:$?"
  '
_ss_rc=$?; _ss_elapsed=$(( $(date +%s) - _ss_beg )); _ss_out="$(cat "$_ss_outf")"
if [ "$_ss_rc" = "124" ]; then
  bad "production: hanging direct send is cut off at the bound" "outer 15s watchdog tripped (bound removed)"
else
  case "$_ss_out" in
    *"HANG_RC:124"*) [ "$_ss_elapsed" -le 7 ] && ok "production: hanging direct send is cut off at the bound" \
      || bad "production: hanging direct send is cut off at the bound" "rc=124 but elapsed=${_ss_elapsed}s > 7s ($_ss_out)";;
    *) bad "production: hanging direct send is cut off at the bound" "expected HANG_RC:124, got: rc=$_ss_rc ($_ss_out)";; esac
fi
rm -f "$_ss_trace" "$_ss_outf"

# (2) full _mc_notify against a hanging direct send: 3 retries -> spool 1 row, GH still
# called once. Outer 60s. Also (3) carries the synthesised rc=124 diagnostic (G5).
_ms_spool=$(mc_test_mktemp_d driver-notify) || exit 1
_ms_att=$(mc_test_mktemp_f driver-notify) || exit 1
_ms_tr=$(mc_test_mktemp_f driver-notify) || exit 1
_ms_outf=$(mc_test_mktemp_f driver-notify) || exit 1
run_bounded 60 "$_ms_outf" env MC_TRACE_FILE="$_ms_tr" MC_ATTEMPT_FILE="$_ms_att" \
  STUB_HANG_AILANG=1 MISSION_NOTIFY_TIMEOUT=2 \
  /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/tmp/repo
    STATE_DIR="$3"
    _pin_degraded="- driver pin: hang"
    . "$1"
    . "$2"
    _rc=$?
    echo "BLOCK_RC:$_rc"
    printf "%s" "$(cat "$MC_TRACE_FILE" 2>/dev/null || true)"
    echo ""
    echo "ATTEMPTS:$(cat "$MC_ATTEMPT_FILE" 2>/dev/null || echo 0)"
  ' _ "$LAB/notify.sh" "$LAB/pin_block.sh" "$_ms_spool"
_ms_rc=$?; _ms_out="$(cat "$_ms_outf")"
_ms_rows=0; [ -f "$_ms_spool/mission-v1-notice-spool.tsv" ] && _ms_rows=$(wc -l < "$_ms_spool/mission-v1-notice-spool.tsv" | tr -d ' ')
_ms_good=0
case "$_ms_out" in *"BLOCK_RC:0"*) _ms_good=1;; esac
case "$_ms_out" in *"ATTEMPTS:3"*) : ;; *) _ms_good=0;; esac
case "$_ms_out" in *"GH:issue comment 635"*) : ;; *) _ms_good=0;; esac
[ "$_ms_rows" -eq 1 ] || _ms_good=0
if [ "$_ms_good" -eq 1 ]; then
  ok "production: direct send retries 3x then spools on timeout"
else
  bad "production: direct send retries 3x then spools on timeout" "rc=$_ms_rc rows=$_ms_rows got: ($_ms_out)"
fi
case "$_ms_out" in *"timed out after 2s (no output)"*) ok "synthesised timeout diagnostic";; *) bad "synthesised timeout diagnostic" "no synthesised tail, got: rc=$_ms_rc ($_ms_out)";; esac
rm -rf "$_ms_spool" "$_ms_att" "$_ms_tr" "$_ms_outf"

# (4) hanging drain send: one-row spool + hanging ailang -> cut off, row retained. 15s.
_dn_spool=$(mc_test_mktemp_d driver-notify) || exit 1
printf 'TS\tTitle\tBody line one\n' > "$_dn_spool/mission-v1-notice-spool.tsv"
_dn_tr=$(mc_test_mktemp_f driver-notify) || exit 1
_dn_outf=$(mc_test_mktemp_f driver-notify) || exit 1
run_bounded 15 "$_dn_outf" env MC_TRACE_FILE="$_dn_tr" STUB_HANG_AILANG=1 MISSION_NOTIFY_TIMEOUT=2 \
  /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    STATE_DIR="$1"
    . "$2"
    _mc_drain_notices
    echo "DRAIN_RC:$?"
  ' _ "$_dn_spool" "$LAB/drain.sh"
_dn_rc=$?; _dn_out="$(cat "$_dn_outf")"
_dn_rows=0; [ -f "$_dn_spool/mission-v1-notice-spool.tsv" ] && _dn_rows=$(wc -l < "$_dn_spool/mission-v1-notice-spool.tsv" | tr -d ' ')
if [ "$_dn_rc" = "124" ]; then
  bad "production: hanging drain send is cut off and row retained" "outer 15s watchdog tripped - drain send unbounded"
else
  case "$_dn_out" in
    *"DRAIN_RC:0"*) [ "$_dn_rows" -eq 1 ] && ok "production: hanging drain send is cut off and row retained" \
      || bad "production: hanging drain send is cut off and row retained" "drain rc0 but spool rows=$_dn_rows ($_dn_out)";;
    *) bad "production: hanging drain send is cut off and row retained" "no DRAIN_RC:0, rc=$_dn_rc ($_dn_out)";; esac
fi
rm -rf "$_dn_spool" "$_dn_tr" "$_dn_outf"

# (4b) large-backlog drain: 5-row spool + hanging ailang + aggregate budget -> whole
# drain bounded, 1 attempt, 4 deferred. Outer 30s. Instrument hygiene: the driver log
# (MC_TRACE_FILE) is the ONLY thing asserted; the bounded helper's job-control stderr
# lands in the run_bounded output file, never the trace file.
_dl_spool=$(mc_test_mktemp_d driver-notify) || exit 1
for _i in 1 2 3 4 5; do printf 'TS\tTitle%s\tBody%s\n' "$_i" "$_i" >> "$_dl_spool/mission-v1-notice-spool.tsv"; done
_dl_tr=$(mc_test_mktemp_f driver-notify) || exit 1
_dl_att=$(mc_test_mktemp_f driver-notify) || exit 1
_dl_outf=$(mc_test_mktemp_f driver-notify) || exit 1
_dl_beg=$(date +%s)
run_bounded 30 "$_dl_outf" env MC_TRACE_FILE="$_dl_tr" MC_ATTEMPT_FILE="$_dl_att" \
  STUB_HANG_AILANG=1 MISSION_NOTIFY_TIMEOUT=2 MISSION_DRAIN_BUDGET=8 \
  /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    STATE_DIR="$1"
    . "$2"
    _mc_drain_notices
    echo "DRAIN_RC:$?"
  ' _ "$_dl_spool" "$LAB/drain.sh"
_dl_rc=$?; _dl_elapsed=$(( $(date +%s) - _dl_beg ))
_dl_rows=0; [ -f "$_dl_spool/mission-v1-notice-spool.tsv" ] && _dl_rows=$(wc -l < "$_dl_spool/mission-v1-notice-spool.tsv" | tr -d ' ')
_dl_attn=$(cat "$_dl_att" 2>/dev/null || echo 0)
_dl_log="$(cat "$_dl_tr" 2>/dev/null || true)"
if [ "$_dl_rc" = "124" ]; then
  bad "drain: whole drain returns within aggregate budget and preserves unattempted rows" "outer 30s watchdog tripped - aggregate budget removed"
else
  _dl_good=1
  [ "$_dl_elapsed" -le 15 ] || _dl_good=0
  [ "$_dl_rows" -eq 5 ] || _dl_good=0
  [ "$_dl_attn" -eq 1 ] || _dl_good=0
  if [ "$_dl_good" -eq 1 ]; then
    ok "drain: whole drain returns within aggregate budget and preserves unattempted rows"
  else
    bad "drain: whole drain returns within aggregate budget and preserves unattempted rows" "elapsed=${_dl_elapsed}s rows=$_dl_rows attempts=$_dl_attn rc=$_dl_rc"
  fi
fi
case "$_dl_log" in
  *"deferred 4 row(s), aggregate budget 8s exhausted"*) ok "drain: deferred-drain diagnostic names deferred row count";;
  *) bad "drain: deferred-drain diagnostic names deferred row count" "$(printf '%s' "$_dl_log"|tr '\n' '|')";;
esac
rm -rf "$_dl_spool" "$_dl_tr" "$_dl_att" "$_dl_outf"

# (4c) DUPLICATE-TITLE REJECTION. `ailang messages send` exits 1 when the title already
# exists in the inbox, and an inbox message is never deleted — so the rejection is
# TERMINAL. The drain used to read rc=1 as transport failure and keep the row, which
# retried a provably-unclearable condition on every fire for fifteen days (six world
# rows, oldest 2026-09-07) while reporting "kept for the next fire".
# Three facts in one fixture: the row is DROPPED, the log says why, and the title the
# send carried is stamped with the ROW's date (not today's) so a retry is idempotent.
_dup_spool=$(mc_test_mktemp_d driver-notify) || exit 1
_dup_tr=$(mc_test_mktemp_f driver-notify) || exit 1
_dup_outf=$(mc_test_mktemp_f driver-notify) || exit 1
printf '2026-09-07T14:26:28Z\tMission v1: lane degraded\tBody line one\n' > "$_dup_spool/mission-v1-notice-spool.tsv"
run_bounded 15 "$_dup_outf" env MC_TRACE_FILE="$_dup_tr" AILANG_RC=1 \
  STUB_AILANG_OUT='⚠: duplicate message exists (ID: inbox_17)' MISSION_NOTIFY_TIMEOUT=5 \
  /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    . "$3"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    STATE_DIR="$1"
    . "$2"
    _mc_drain_notices
    echo "DRAIN_RC:$?"
  ' _ "$_dup_spool" "$LAB/drain.sh" "$LAB/notice_helpers.sh"
_dup_rc=$?; _dup_out="$(cat "$_dup_outf")"; _dup_log="$(cat "$_dup_tr" 2>/dev/null || true)"
_dup_rows=0
[ -f "$_dup_spool/mission-v1-notice-spool.tsv" ] && _dup_rows=$(wc -l < "$_dup_spool/mission-v1-notice-spool.tsv" | tr -d ' ')
if [ "$_dup_rc" = "124" ]; then
  bad "drain: a duplicate-title rejection DROPS the row (retry cannot clear it)" "outer watchdog tripped"
elif [ "$_dup_rows" -eq 0 ]; then
  ok "drain: a duplicate-title rejection DROPS the row (retry cannot clear it)"
else
  bad "drain: a duplicate-title rejection DROPS the row (retry cannot clear it)" "spool still holds $_dup_rows row(s): $(printf '%s' "$_dup_log"|tr '\n' '|')"
fi
case "$_dup_log" in
  *"already recorded for that day; dropped (not a failure)"*) ok "drain: the dropped row is reported as recorded, NOT as a failed send";;
  *) bad "drain: the dropped row is reported as recorded, NOT as a failed send" "$(printf '%s' "$_dup_log"|tr '\n' '|')";;
esac
# The title must carry the SPOOLED row's date. Today's date would mint a new title on
# every fire, so a genuinely-undeliverable row would accumulate one inbox copy per day.
case "$_dup_log" in
  *"--title Mission v1: lane degraded [2026-09-07]"*) ok "drain: the send title is stamped with the ROW's date, so a retry is idempotent";;
  *) bad "drain: the send title is stamped with the ROW's date, so a retry is idempotent" "$(printf '%s' "$_dup_log"|tr '\n' '|')";;
esac
rm -rf "$_dup_spool" "$_dup_tr" "$_dup_outf"

# (4d) A REAL failure must still be KEPT — the drop above is scoped to the one rejection
# that no retry can clear, not widened into "rc=1 means give up".
# Same fixture, only the stub's OUTPUT differs: the classifier reads the cause, not the code.
_rf_spool=$(mc_test_mktemp_d driver-notify) || exit 1
_rf_tr=$(mc_test_mktemp_f driver-notify) || exit 1
_rf_outf=$(mc_test_mktemp_f driver-notify) || exit 1
printf '2026-09-07T14:26:28Z\tMission v1: lane degraded\tBody line one\n' > "$_rf_spool/mission-v1-notice-spool.tsv"
# >300 chars of banner BEFORE the error, exactly as the real CLI prints it. This is also
# the tail-truncation arm: `cut -c1-300` from the head showed nothing but the banner,
# which is why the duplicate above went unread for fifteen days behind a diagnostic that
# existed to prevent precisely that blindness.
_rf_banner="$(printf 'package agents: derived 14 inbox agent(s) from the registry index: %s' "$(printf 'pkg-sunholo-filler-%s, ' 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20)")"
run_bounded 15 "$_rf_outf" env MC_TRACE_FILE="$_rf_tr" AILANG_RC=1 \
  STUB_AILANG_OUT="${_rf_banner}
Error: permission denied on prod Firestore" MISSION_NOTIFY_TIMEOUT=5 \
  /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    . "$3"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    STATE_DIR="$1"
    . "$2"
    _mc_drain_notices
    echo "DRAIN_RC:$?"
  ' _ "$_rf_spool" "$LAB/drain.sh" "$LAB/notice_helpers.sh"
_rf_rc=$?; _rf_log="$(cat "$_rf_tr" 2>/dev/null || true)"
_rf_rows=0
[ -f "$_rf_spool/mission-v1-notice-spool.tsv" ] && _rf_rows=$(wc -l < "$_rf_spool/mission-v1-notice-spool.tsv" | tr -d ' ')
if [ "$_rf_rows" -eq 1 ]; then
  ok "drain: a NON-duplicate failure is still kept for the next fire"
else
  bad "drain: a NON-duplicate failure is still kept for the next fire" "rows=$_rf_rows rc=$_rf_rc ($(printf '%s' "$_rf_log"|tr '\n' '|'))"
fi
case "$_rf_log" in
  *"permission denied on prod Firestore"*) ok "drain: the failure diagnostic shows the TAIL, past the registry banner";;
  *) bad "drain: the failure diagnostic shows the TAIL, past the registry banner" "cause truncated away: $(printf '%s' "$_rf_log"|tr '\n' '|')";;
esac
rm -rf "$_rf_spool" "$_rf_tr" "$_rf_outf"

# (5) hanging gh comment: ailang healthy, gh hangs -> bounded cutoff, WARNING, exit 0.
_gh_tr=$(mc_test_mktemp_f driver-notify) || exit 1
_gh_outf=$(mc_test_mktemp_f driver-notify) || exit 1
_gh_sp=$(mc_test_mktemp_d driver-notify) || exit 1
_gh_beg=$(date +%s)
run_bounded 15 "$_gh_outf" env MC_TRACE_FILE="$_gh_tr" STUB_HANG_GH=1 MISSION_NOTIFY_TIMEOUT=2 \
  /bin/bash -c '
    set -uo pipefail
    . "$MC_BND"
    NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
    log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
    MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
    MISSION_GH_ISSUE=635; LOG=/tmp/x.log; REPO=/tmp/repo
    STATE_DIR="$3"
    _pin_degraded="- driver pin: gh"
    . "$1"
    . "$2"
    _gh_rc2=$?
    echo "BLOCK_RC:$_gh_rc2"
    printf "%s" "$(cat "$MC_TRACE_FILE" 2>/dev/null || true)"
    echo ""
  ' _ "$LAB/notify.sh" "$LAB/pin_block.sh" "$_gh_sp"
_gh_rc=$?; _gh_out="$(cat "$_gh_outf")"; _gh_elapsed=$(( $(date +%s) - _gh_beg ))
if [ "$_gh_rc" = "124" ]; then
  bad "production: hanging gh comment is cut off and warns" "outer 15s watchdog tripped - gh bound removed"
else
  _gh_good=0
  case "$_gh_out" in *"BLOCK_RC:0"*) _gh_good=1;; esac
  case "$_gh_out" in *"LOG:WARNING: driver-pin notice FAILED to post to issue #635"*) : ;; *) _gh_good=0;; esac
  # The gh bound is 2s; an unbounded gh trips the outer 15s watchdog (rc=124, above).
  # 12s sits between the two: a 7s ceiling failed on slow macOS runners at 8s with the
  # bound working (rc=0, BLOCK_RC:0, WARNING present — PR #1362, and #1124 on 09-09).
  [ "$_gh_elapsed" -le 12 ] || _gh_good=0
  if [ "$_gh_good" -eq 1 ]; then
    ok "production: hanging gh comment is cut off and warns"
  else
    bad "production: hanging gh comment is cut off and warns" "rc=$_gh_rc elapsed=${_gh_elapsed}s got: ($_gh_out)"
  fi
fi
rm -rf "$_gh_tr" "$_gh_outf" "$_gh_sp"

# (6) guard (green/green): the env prefix delivers store/project to the child, visible in
# the failure-arm WARNING tail. Exists so the env-prefix mutation has a named victim.
_ge_t=$(AILANG_RC=1 run pin_block "- x") || exit 1
check "direct send reaches child with store=gcp" "$_ge_t" "store=<gcp> proj=<ailang-multivac>"

# (7) guard (green/green): exactly one preflight drain invocation after the pin decision.
_wiring=$(awk '/^# --- DRIVER PIN DECISION END ---/,0' "$DRV" | grep -c '^_mc_drain_notices$')
[ "$_wiring" -eq 1 ] && ok "wiring: exactly one preflight drain call" || bad "wiring: exactly one preflight drain call" "got $_wiring"

# (8) guard (green/red): the preflight drain is BELOW the kill switch.
#
# It sat 263 lines above it until 2026-09-21, so every paused mission kept attempting
# Firestore sends on every fire — the same "a pause that still spends is not a pause"
# defect the kill-switch block's own comment records for the role probes. A line-order
# assertion is the right shape here: the drain is reached by falling through, so no
# behavioural arm distinguishes "ran before the pause" from "ran after" without actually
# firing a disabled mission.
_kill_line=$(grep -n '^if \[ -f "\$KILL_SWITCH" \]; then$' "$DRV" | head -1 | cut -d: -f1)
_drain_line=$(grep -n '^_mc_drain_notices$' "$DRV" | head -1 | cut -d: -f1)
if [ -n "$_kill_line" ] && [ -n "$_drain_line" ] && [ "$_drain_line" -gt "$_kill_line" ]; then
  ok "wiring: preflight drain runs BELOW the kill switch (a paused mission sends nothing)"
else
  bad "wiring: preflight drain runs BELOW the kill switch (a paused mission sends nothing)" \
      "kill switch at line ${_kill_line:-none}, drain at line ${_drain_line:-none}"
fi

# (9) guard (green/red): a failed drain send LOGS ITS CAUSE, not just a count.
#
# _mc_bounded captures the child's stdout+stderr in MC_BOUNDED_OUT and the keep-branch
# used to discard it. Measured 2026-09-21: v1 had been logging "3 notice(s) still
# undeliverable" on every fire since 2026-09-07 with the reason sitting unread in that
# variable, so fourteen days of retries produced no diagnosis at all.
_keep_branch=$(awk '/^_mc_drain_notices\(\)/,/^}/' "$DRV")
if printf '%s' "$_keep_branch" | grep -q 'send FAILED rc=' && \
   printf '%s' "$_keep_branch" | grep -q 'MC_BOUNDED_OUT'; then
  ok "drain: a failed send logs rc and the captured cause"
else
  bad "drain: a failed send logs rc and the captured cause" "keep-branch does not log MC_BOUNDED_OUT"
fi

# (10) guard (green/red): the pi CONTROLLER spawn closes stdin.
#
# pi waits on stdin even with -p and hangs forever if it never reaches EOF —
# 0% CPU, no output, no network, parked in uv__io_poll. It cost World three
# consecutive iterations on 2026-09-22 before anyone looked, because the symptom
# is indistinguishable from "the model is thinking" until the stall watchdog
# fires 50 minutes later.
#
# A line-shape assertion, not a behavioural one: reproducing the hang in a test
# would mean spending a real model call and waiting for it NOT to answer.
_pi_spawn=$(grep -n 'pi --model "\$MODEL" .* -p "\$_mc_pi_prompt"' "$DRV" | head -1)
if printf '%s' "$_pi_spawn" | grep -q '< */dev/null'; then
  ok "wiring: pi controller spawn closes stdin (< /dev/null)"
else
  bad "wiring: pi controller spawn closes stdin (< /dev/null)" \
      "pi hangs forever on an stdin that never EOFs; got: ${_pi_spawn:-<no pi spawn found>}"
fi

# (11) guard (green/red): the ration gate distinguishes UNREADABLE from OVER.
#
# The driver reported every rc=75 as "over daily ration". On 2026-09-22 Anthropic
# sat at ~89% free while three World iterations were told the lane was over
# ration and descended to a hung pi — the gate was right to block an unmeasurable
# bucket, but the sentence a human reads was false, and "over" clears when the
# window rolls while "unreadable" never clears without an operator.
_rr=$(awk '/^_mc_ration_reason\(\)/,/^}/' "$DRV" "$REPO_ROOT/tools/launchd/lib/lane-probe.sh")
if printf '%s' "$_rr" | grep -q 'UNREADABLE' && printf '%s' "$_rr" | grep -q 'STALE' \
   && printf '%s' "$_rr" | grep -q 'over daily ration'; then
  ok "ration gate: unreadable / stale / over are reported as DIFFERENT states"
else
  bad "ration gate: unreadable / stale / over are reported as DIFFERENT states" \
      "_mc_ration_reason does not distinguish all three"
fi
if grep -q 'an_why="\$(_mc_ration_reason anthropic)"' "$DRV"; then
  ok "ration gate: the anthropic lane notice uses the real reason, not a fixed phrase"
else
  bad "ration gate: the anthropic lane notice uses the real reason, not a fixed phrase" \
      "rc=75 is still mapped to a hardcoded string"
fi

# (12) guard (green/red): the pi controller spawn carries the bash cap and a fixed session.
#
# pi's bash tool has no default timeout. World iter-208 (2026-09-29) waited on its codex
# executor in ONE 28-minute command, its transcript went flat, and the stall watchdog
# killed it six minutes before codex finished rc=0 — the work was stranded. The cap
# extension bounds every command under the watchdog's window; the fixed session id lets
# a transient retry resume instead of restarting.
if printf '%s' "$_pi_spawn" | grep -q 'controller-bash-cap.ts' \
   && [ -f "$(dirname "$DRV")/../pi-extensions/controller-bash-cap.ts" ]; then
  ok "wiring: pi controller loads controller-bash-cap.ts, and the file exists"
else
  bad "wiring: pi controller loads controller-bash-cap.ts, and the file exists" \
      "got: ${_pi_spawn:-<no pi spawn found>}"
fi
if printf '%s' "$_pi_spawn" | grep -q -- '--session-id "\$MC_PI_SESSION_ID"' \
   && grep -q '^MC_PI_SESSION_ID="mission-' "$DRV" \
   && grep -q '_mc_pi_session_exists "\$MC_PI_SESSION_ID" && _mc_pi_prompt="\$MC_PI_RESUME_PROMPT"' "$DRV"; then
  ok "wiring: pi retry resumes one session per fire, and only once that session exists"
else
  bad "wiring: pi retry resumes one session per fire, and only once that session exists" \
      "session id / resume gate missing"
fi

# (13) guard: OpenRouter's mid-stream `Provider finish_reason: error` is transient.
# pi's own retry classifier does not match it; stapledon lost iteration on 2026-09-29 to one.
_sig=$(grep '^TRANSIENT_SIG=' "$DRV")
if printf '%s' "Provider finish_reason: error" | grep -qiE "$(printf '%s' "$_sig" | sed 's/^TRANSIENT_SIG="//; s/"$//')"; then
  ok "retry: Provider finish_reason: error matches TRANSIENT_SIG"
else
  bad "retry: Provider finish_reason: error matches TRANSIENT_SIG" "got: $_sig"
fi

# (14) guard: the controller prompt names the skill by an ABSOLUTE path.
# A relative `.claude/skills/...` does not exist in world or stapledon; a pi controller read
# it literally and ran `find ~ -maxdepth 6`, which never returned (2026-09-28).
if grep -q 'The authoritative runtime instructions are \${MC_SKILL_PATH}' "$DRV" \
   && ! grep -q 'The authoritative runtime instructions are \.claude/skills' "$DRV"; then
  ok "prompt: skill path is resolved to an absolute MC_SKILL_PATH"
else
  bad "prompt: skill path is resolved to an absolute MC_SKILL_PATH" "prompt still names a relative path"
fi

# --- EXIT-PATH NOTICES: bounded, store-scoped, non-fatal (fleet i33) -------------------
# The three exit-path notices are awk-extracted BY MARKER from the driver, never retyped.
# The helper _mc_exit_notice is extracted too, but its absence is an ARM failure (E0), not a
# suite abort: pre-fix the marker blocks hold the bare sends, so the arms run the unfixed code
# and show exactly which path hangs, drops its store scope or drops its reason.
awk '/^# --- REFUSAL NOTICE START ---/,/^# --- REFUSAL NOTICE END ---/' "$DRV" > "$LAB/refusal_notice.sh"
awk '/^# --- FINAL RC NOTICE START ---/,/^# --- FINAL RC NOTICE END ---/'   "$DRV" > "$LAB/final_notice.sh"
awk '/^_mc_exit_notice\(\) \{/,/^\}$/'                                    "$DRV" > "$LAB/exit_helper.sh"
awk '/^_mc_record_written_this_fire\(\) \{/,/^\}$/'                       "$DRV" >> "$LAB/exit_helper.sh"
for f in refusal_notice final_notice; do
  if [ ! -s "$LAB/$f.sh" ]; then echo "FATAL: extraction of $f produced nothing"; exit 1; fi
done

# run_exit BLOCK STATE_DIR RC RECORD — one exit-path block in a bounded subshell (run_bounded
# is the outer watchdog). BLOCK is refusal_notice or final_notice. RECORD=0 leaves the log empty,
# RECORD=1 appends the original uncommitted record, and the named modes set up attribution fixtures.
# Env prefixes (STUB_HANG_*, AILANG_RC, ...)
# reach the stubs through the function call. Sets EX_RC (124 = outer watchdog), EX_SECS, EX_TRACE.
run_exit() {
  local block="$1" sd="$2" rc_val="$3" rec="$4" tr outf att beg
  tr=$(mc_test_mktemp_f driver-notify) || return 1
  outf=$(mc_test_mktemp_f driver-notify) || return 1
  att=$(mc_test_mktemp_f driver-notify) || return 1
  beg=$(date +%s)
  run_bounded 30 "$outf" env MC_TRACE_FILE="$tr" MC_ATTEMPT_FILE="$att" MC_BOUNDED_TERMINATION_GRACE=0 \
    /bin/bash -c '
      set -uo pipefail
      . "$MC_BND"   # _mc_bounded
      type _mc_bounded >/dev/null || exit 90
      NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"
      log() { printf "LOG:%s\n" "$*" >> "$MC_TRACE_FILE"; }
      MISSION_NAME=v1; MISSION_REPO=sunholo-data/ailang; MSG_FROM=mission-control
      MISSION_GH_ISSUE=635; LOG="$2/driver.log"; REPO=/tmp/repo
      STATE_DIR="$2"; BLOCKED_FILE="$2/mission-control.blocked"
      MISSION_LOG_FILE="$2/mission-log.md"; PREFS=/tmp/prefs; CONTROLLER_FALLBACK=fallback
      RC="$3"; MC_PAUSED=0; pre_last_record=""; START_EPOCH=1796609319
      select_model() { return 1; }; _mc_load_ration() { :; }; _mc_reset_hint() { :; }
      . "$6"   # notice_helpers: _mc_notice_title, _mc_notice_suppressed
      . "$5"   # exit helpers: _mc_exit_notice, _mc_record_written_this_fire
      if [ "$4" != 0 ]; then
        type _mc_record_written_this_fire >/dev/null || exit 90
        for git_var in "${!GIT_@}"; do unset "$git_var"; done
        export HOME="$2/home" TMPDIR="$2/tmp"
        export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CEILING_DIRECTORIES="$2"
        mkdir -p "$HOME" "$TMPDIR" "$2/no-hooks" || exit 90
        git init -q --template= "$2/repo" && cd "$2/repo" || exit 90
        MISSION_LOG_FILE=mission-log.md
        fixture_commit() {
          git add -- mission-log.md &&
          GIT_AUTHOR_DATE="@${3:-$1} +0000" GIT_COMMITTER_DATE="@$1 +0000" \
            git -c user.name="Notice Fixture" -c user.email=fixture@example.invalid \
              -c commit.gpgsign=false -c core.hooksPath="$STATE_DIR/no-hooks" \
              commit -qm "$2"
        }
        literal_heading=$(cat <<"HEADING"
## Literal `touch backtick-ran` $(touch dollar-ran) * [ "quotes" — 火
HEADING
        ) || exit 90
        if [ "$4" = literal ]; then printf "%s\n\n" "$literal_heading" > "$MISSION_LOG_FILE" || exit 90; fi
        printf "## Previous iteration\n" >> "$MISSION_LOG_FILE" || exit 90
        fixture_commit "$((START_EPOCH - 2))" base || exit 90
        case "$4" in
          pulled)
            base=$(git rev-parse HEAD) || exit 90
            printf "## Pulled iteration\n" >> "$MISSION_LOG_FILE" || exit 90
            fixture_commit "$((START_EPOCH - 1))" incoming || exit 90
            incoming=$(git rev-parse HEAD) || exit 90
            printf "%s\n" "$incoming" > "$STATE_DIR/incoming-sha" || exit 90
            git checkout -q --detach "$base" || exit 90
            ;;
          outside)
            mkdir "$2/outside" || exit 90
            cp "$MISSION_LOG_FILE" "$2/outside/mission-log.md" || exit 90
            MISSION_LOG_FILE="$2/outside/mission-log.md"
            ;;
        esac
        pre_last_record=$(grep "^## " "$MISSION_LOG_FILE" | tail -1) || exit 90
        case "$4" in
          pulled) git merge -q --ff-only "$incoming" || exit 90 ;;
          current)
            printf "## Current iteration\n" >> "$MISSION_LOG_FILE" || exit 90
            fixture_commit "$START_EPOCH" current || exit 90
            ;;
          rebased)
            printf "## Rebased iteration\n" >> "$MISSION_LOG_FILE" || exit 90
            fixture_commit "$START_EPOCH" rebased "$((START_EPOCH - 1))" || exit 90
            ;;
          1|uncommitted|outside)
            printf "## 2026-10-12 iteration record\n" >> "$MISSION_LOG_FILE" || exit 90
            ;;
          literal)
            printf "%s\n" "$literal_heading" >> "$MISSION_LOG_FILE" || exit 90
            fixture_commit "$((START_EPOCH + 1))" literal || exit 90
            ;;
          unchanged) ;;
          *) exit 90 ;;
        esac
      fi
      . "$1"   # the REAL block
    ' _ "$LAB/$block.sh" "$sd" "$rc_val" "$rec" "$LAB/exit_helper.sh" "$LAB/notice_helpers.sh"
  EX_RC=$?
  EX_SECS=$(( $(date +%s) - beg ))
  EX_TRACE="$(cat "$tr" 2>/dev/null || true)"
  if [ "$EX_RC" = 90 ]; then EX_TRACE="$EX_TRACE"$'\n'"$(cat "$outf")"; fi
  rm -f "$tr" "$outf" "$att"
}

# hang_arm NAME BLOCK RC RECORD WANT_RC — both channels hang; must return inside the bound.
# The 2 s bound gives about 4 s per path; the 14 s ceiling is the arm's, and the 30 s watchdog
# in run_exit turns an UNBOUNDED send into rc 124, a FAIL, never a wedged suite.
hang_arm() {
  local name="$1" sd
  sd=$(mc_test_mktemp_d driver-notify) || return 1
  STUB_HANG_AILANG=1 STUB_HANG_GH=1 MISSION_NOTIFY_TIMEOUT=2 run_exit "$2" "$sd" "$3" "$4" || return 1
  rm -rf "$sd"
  if [ "$EX_RC" = 124 ]; then bad "$name" "outer watchdog tripped: an exit-path send is UNBOUNDED"; return; fi
  if [ "$EX_SECS" -gt 14 ]; then bad "$name" "took ${EX_SECS}s (ceiling 14s)"; return; fi
  if [ "$EX_RC" != "$5" ]; then bad "$name" "exit rc=$EX_RC, want $5"; return; fi
  local nw; nw=$(printf '%s\n' "$EX_TRACE" | grep -c 'WARNING:.*FAILED to send.*timed out after 2s')
  local ng; ng=$(printf '%s\n' "$EX_TRACE" | grep -c 'WARNING:.*FAILED to post to issue #635.*timed out after 2s')
  if [ "$4" = 1 ] && ! printf '%s\n' "$EX_TRACE" | grep -q 'WARNING: late-kill notice FAILED to send'; then
    bad "$name" "late-kill warning missing :: $(printf '%s' "$EX_TRACE" | tr '\n' '|')"; return
  fi
  if [ "$nw" -eq 1 ] && [ "$ng" -eq 1 ]; then ok "$name"; else bad "$name" "send-warn=$nw post-warn=$ng :: $(printf '%s' "$EX_TRACE" | tr '\n' '|')"; fi
}

echo "== exit-path notices: E0 helper present =="
if grep -q '^_mc_exit_notice()' "$LAB/exit_helper.sh"; then ok "E0: _mc_exit_notice is defined in the driver"
else bad "E0: _mc_exit_notice is defined in the driver" "absent (pre-fix)"; fi

echo "== exit-path notices: hang arms (E1-E3) =="
hang_arm "E1: refusal path returns inside the bound with both channels hung" refusal_notice 1 0 1 || exit 1
hang_arm "E2: late-kill path returns inside the bound with both channels hung" final_notice 143 1 143 || exit 1
hang_arm "E3: rc-fail path returns inside the bound with both channels hung" final_notice 1 0 1 || exit 1

echo "== exit-path notices: normal arms (E4-E6, preservation) =="
_sd=$(mc_test_mktemp_d driver-notify) || exit 1
run_exit refusal_notice "$_sd" 1 0 || exit 1
case "$EX_TRACE" in *"AILANG:messages send controlplane"*"--title Mission iteration blocked: no usable model --from"*"GH:issue comment 635"*"**no usable controller**"*)
  if [ "$EX_RC" = 1 ] && [ -f "$_sd/mission-control.blocked" ]; then ok "E4: refusal sends title + GH body, exits 1, arms the episode marker"
  else bad "E4: refusal sends title + GH body, exits 1, arms the episode marker" "rc=$EX_RC"; fi;;
  *) bad "E4: refusal sends title + GH body, exits 1, arms the episode marker" "$(printf '%s' "$EX_TRACE" | tr '\n' '|')";; esac
rm -rf "$_sd"

_sd=$(mc_test_mktemp_d driver-notify) || exit 1
printf 1 > "$_sd/mission-v1-rcfail.episode"
run_exit final_notice "$_sd" 143 1 || exit 1
case "$EX_TRACE" in *"AILANG:messages send controlplane"*"--title Mission iteration killed post-record (rc=143) — work landed --from"*"GH:issue comment 635"*"rc=143 after landing its record"*)
  if [ "$EX_RC" = 143 ] && [ ! -f "$_sd/mission-v1-rcfail.episode" ]; then ok "E5: late-kill title + GH body, exit 143, rc-fail episode cleared"
  else bad "E5: late-kill title + GH body, exit 143, rc-fail episode cleared" "rc=$EX_RC"; fi;;
  *) bad "E5: late-kill title + GH body, exit 143, rc-fail episode cleared" "$(printf '%s' "$EX_TRACE" | tr '\n' '|')";; esac
rm -rf "$_sd"

_sd=$(mc_test_mktemp_d driver-notify) || exit 1
run_exit final_notice "$_sd" 1 0 || exit 1
case "$EX_TRACE" in *"AILANG:messages send controlplane"*"--title Mission iteration FAILED (rc=1) --from"*"GH:issue comment 635"*"--body ⚠️ Mission iteration **FAILED to complete** (rc=1 — timeout or crash)"*)
  if [ "$EX_RC" = 1 ] && [ "$(cat "$_sd/mission-v1-rcfail.episode" 2>/dev/null)" = 1 ]; then ok "E6: rc-fail title + F8 GH body, exit 1, episode recorded"
  else bad "E6: rc-fail title + F8 GH body, exit 1, episode recorded" "rc=$EX_RC"; fi;;
  *) bad "E6: rc-fail title + F8 GH body, exit 1, episode recorded" "$(printf '%s' "$EX_TRACE" | tr '\n' '|')";; esac
rm -rf "$_sd"

echo "== exit-path notices: store scoping + reason (E7) =="
# The stub prints its own store/project env and STUB_AILANG_OUT. A WARNING must carry BOTH:
# the scope the send ran under, and the CLI's reason. Pre-fix the 2>/dev/null hid both.
_e7_check() { # $1=name $2=block $3=rc $4=record
  local sd warning='WARNING:'
  sd=$(mc_test_mktemp_d driver-notify) || return 1
  AILANG_RC=1 STUB_AILANG_OUT='Error: boom' run_exit "$2" "$sd" "$3" "$4" || return 1
  rm -rf "$sd"
  if [ "$4" = 1 ]; then warning='WARNING: late-kill notice FAILED to send'; fi
  if printf '%s\n' "$EX_TRACE" | grep -F "$warning" | grep -F 'store=<gcp> proj=<ailang-multivac>' | grep -qF 'Error: boom'; then
    ok "$1"
  else bad "$1" "$(printf '%s' "$EX_TRACE" | tr '\n' '|')"; fi
}
_e7_check "E7a: refusal send is store-scoped to gcp and its failure reason is logged" refusal_notice 1 0 || exit 1
_e7_check "E7b: late-kill send is store-scoped to gcp and its failure reason is logged" final_notice 143 1 || exit 1
_e7_check "E7c: rc-fail send is store-scoped to gcp and its failure reason is logged"   final_notice 1 0 || exit 1

echo "== exit-path notices: episode gates (E8) =="
_sd=$(mc_test_mktemp_d driver-notify) || exit 1
run_exit refusal_notice "$_sd" 1 0 || exit 1
_e8a_rc=$EX_RC
run_exit refusal_notice "$_sd" 1 0 || exit 1
_e8b_rc=$EX_RC; _e8b_tr=$EX_TRACE
if [ "$_e8a_rc" = 1 ] && [ "$_e8b_rc" = 1 ] && ! printf '%s' "$_e8b_tr" | grep -q 'AILANG:\|GH:' \
   && printf '%s' "$_e8b_tr" | grep -q 'already announced this episode'; then
  ok "E8a: second identical refusal is silent, logged, exit 1"
else bad "E8a: second identical refusal is silent, logged, exit 1" "rc=$_e8b_rc :: $(printf '%s' "$_e8b_tr" | tr '\n' '|')"; fi
rm -rf "$_sd"

_sd=$(mc_test_mktemp_d driver-notify) || exit 1
run_exit final_notice "$_sd" 1 0 || exit 1
_e8c_rc=$EX_RC
run_exit final_notice "$_sd" 1 0 || exit 1
_e8d_rc=$EX_RC; _e8d_tr=$EX_TRACE
if [ "$_e8c_rc" = 1 ] && [ "$_e8d_rc" = 1 ] && ! printf '%s' "$_e8d_tr" | grep -q 'AILANG:\|GH:' \
   && printf '%s' "$_e8d_tr" | grep -q 'notice suppressed'; then
  ok "E8b: second identical rc-fail is silent, logged, exit 1"
else bad "E8b: second identical rc-fail is silent, logged, exit 1" "rc=$_e8d_rc :: $(printf '%s' "$_e8d_tr" | tr '\n' '|')"; fi
rm -rf "$_sd"

echo "== exit-path notices: duplicate title is not a failure (E9) =="
_sd=$(mc_test_mktemp_d driver-notify) || exit 1
AILANG_RC=1 STUB_AILANG_OUT='duplicate message exists (ID: x)' run_exit final_notice "$_sd" 1 0 || exit 1
if printf '%s' "$EX_TRACE" | grep -q 'already in the inbox' && ! printf '%s' "$EX_TRACE" | grep -q 'WARNING:.*FAILED to send'; then
  ok "E9: same-day duplicate is logged as already in the inbox, not a WARNING"
else bad "E9: same-day duplicate is logged as already in the inbox, not a WARNING" "$(printf '%s' "$EX_TRACE" | tr '\n' '|')"; fi
rm -rf "$_sd"

echo "== exit-path notices: mission-log record attribution (RA) =="
record_diagnostic_before_failure() {
  [ "$(grep -cF -- "$1" <<< "$EX_TRACE")" -eq 1 ] || return 1
  case "$EX_TRACE" in
    *"$1"*'--title Mission iteration FAILED (rc=1) --from'*'GH:issue comment 635'*) return 0 ;;
    *) return 1 ;;
  esac
}

record_arm() { # label mode expected rc
  local name="$1" mode="$2" want_rc="$3" sd marker incoming stamp result=0
  sd=$(mc_test_mktemp_d driver-notify) || return 1
  marker="$sd/mission-v1-rcfail.episode"
  if [ "$want_rc" = 143 ]; then printf 1 > "$marker" || return 1; fi
  run_exit final_notice "$sd" "$want_rc" "$mode" || return 1
  [ "$EX_RC" = "$want_rc" ] || result=1
  if [ "$want_rc" = 1 ]; then
    [ "$(grep -c '^AILANG:.*--title Mission iteration FAILED (rc=1) --from' <<< "$EX_TRACE")" -eq 1 ] &&
    [ "$(grep -c '^GH:issue comment 635 .*FAILED to complete' <<< "$EX_TRACE")" -eq 1 ] &&
    [ "$(cat "$marker" 2>/dev/null)" = 1 ] &&
    ! grep -qE '^(AILANG:.*killed post-record|GH:.*after landing its record)' <<< "$EX_TRACE" || result=1
  else
    [ "$(grep -c '^AILANG:.*--title Mission iteration killed post-record (rc=143)' <<< "$EX_TRACE")" -eq 1 ] &&
    [ "$(grep -c '^GH:issue comment 635 .*after landing its record' <<< "$EX_TRACE")" -eq 1 ] &&
    [ ! -e "$marker" ] &&
    ! grep -qE '^(AILANG:.*Mission iteration FAILED|GH:.*FAILED to complete)' <<< "$EX_TRACE" || result=1
  fi
  if [ "$result" = 0 ]; then
    case "$mode" in
      pulled)
        incoming=$(cat "$sd/incoming-sha") &&
        stamp=$(date -ur 1796609318 '+%Y-%m-%dT%H:%M:%SZ') &&
        [ "$(grep -cF 'pulled from existing history' <<< "$EX_TRACE")" -eq 1 ] &&
        record_diagnostic_before_failure "(${incoming:0:7} at $stamp) — pulled from existing history" || result=1
        ;;
      outside)
        record_diagnostic_before_failure 'mission-log record attribution failed: log is outside a Git work tree' || result=1
        ;;
      literal)
        [ ! -e "$sd/repo/backtick-ran" ] && [ ! -e "$sd/repo/dollar-ran" ] || result=1
        ;;
      unchanged)
        if grep -qE 'mission-log record attribution failed|pulled from existing history' <<< "$EX_TRACE"; then result=1; fi
        ;;
    esac
  fi
  if [ "$result" = 0 ]; then ok "$name"
  else bad "$name" "rc=$EX_RC :: $(printf '%s' "$EX_TRACE" | tr '\n' '|')"; fi
  rm -rf "$sd"
}

record_arm "RA-a: fast-forwarded older record sends the crash notice" pulled 1 || exit 1
record_arm "RA-b: record committed at fire start sends the late-kill notice" current 143 || exit 1
record_arm "RA-c: uncommitted record sends the late-kill notice" uncommitted 143 || exit 1
record_arm "RA-d: heading outside Git sends the crash notice" outside 1 || exit 1
record_arm "RA-e: last literal heading is blamed without shell evaluation" literal 143 || exit 1
record_arm "RA-f: unchanged heading sends the crash notice without attribution" unchanged 1 || exit 1
record_arm "RA-g: older author date with current committer date sends the late-kill notice" rebased 143 || exit 1

echo "== mission-log record attribution: direct blame parsing (RU) =="
# Captured with git blame --porcelain -L 2,2 -- mission-log.md in a disposable repo.
# Each stubbed arm uses this output or edits one field of it.
cat > "$LAB/record-blame" <<'BLAME' || exit 1
a5641b1e6384823ea071ac386d6e43ca324d5080 2 2 1
author Notice Fixture
author-mail <fixture@example.invalid>
author-time 1796609200
author-tz +0000
committer Notice Fixture
committer-mail <fixture@example.invalid>
committer-time 1796609200
committer-tz +0000
summary Attribution unit sample
boundary
filename mission-log.md
	## Attribution unit record
BLAME

record_unit_arm() { # label expected rc expected stdout [sed program for canned blame]
  local name="$1" want_rc="$2" want_out="$3" sd out rc=0
  local heading='## Attribution unit record'
  sd=$(mc_test_mktemp_d driver-notify) || return 1
  printf '# Mission log\n' > "$sd/mission-log.md" || return 1
  if [ "$#" -eq 4 ]; then
    printf '%s\n' "$heading" >> "$sd/mission-log.md" || return 1
    sed "$4" "$LAB/record-blame" > "$sd/blame" || return 1
    cat > "$sd/git" <<'STUB' || return 1
#!/bin/bash
exec /bin/cat "${0%/*}/blame"
STUB
    chmod +x "$sd/git" || return 1
  fi
  out=$(
    cd "$sd" || exit 90
    export PATH="$sd:$PATH" HOME="$sd" TMPDIR="$sd"
    # shellcheck source=/dev/null
    . "$MC_BND" || exit 90
    # shellcheck source=/dev/null
    . "$LAB/exit_helper.sh" || exit 90
    _mc_record_written_this_fire "$sd/mission-log.md" "$heading" 1796609319
  ) || rc=$?
  if [ "$rc" = "$want_rc" ] && [ "$out" = "$want_out" ]; then
    ok "$name"
  else
    bad "$name" "rc=$rc (want $want_rc), stdout=<$out> (want <$want_out>)"
  fi
  rm -rf "$sd"
}

_ru_invalid='mission-log record attribution failed: invalid blame header or heading'
record_unit_arm "RU-1: malformed blame SHA fails attribution" 1 "$_ru_invalid" \
  '1s/^[0-9a-f]*/invalid/' || exit 1
record_unit_arm "RU-2: blame for a different line fails attribution" 1 "$_ru_invalid" \
  '1s/ 2 2 1$/ 2 3 1/' || exit 1
record_unit_arm "RU-3: blame span of two lines fails attribution" 1 "$_ru_invalid" \
  '1s/ 2 2 1$/ 2 2 2/' || exit 1
record_unit_arm "RU-4: different heading in blame fails attribution" 1 "$_ru_invalid" \
  's/Attribution unit record$/Different unit record/' || exit 1
record_unit_arm "RU-5: missing committer-time fails attribution" 1 \
  'mission-log record attribution failed: missing or invalid committer-time' '/^committer-time /d' || exit 1
record_unit_arm "RU-6: all-zero SHA counts despite an older timestamp" 0 '' \
  '1s/^[0-9a-f]*/0000000000000000000000000000000000000000/' || exit 1
record_unit_arm "RU-7: heading absent from the log fails attribution" 1 \
  'mission-log record attribution failed: exact heading line unavailable' || exit 1
record_unit_arm "RU-8: valid blame at fire start counts" 0 '' \
  's/^committer-time .*/committer-time 1796609319/' || exit 1
record_unit_arm "RU-9: valid older blame reports existing history" 1 \
  'last mission-log heading changed during the run but was committed before this fire started (a5641b1 at 2026-12-07T02:06:40Z) — pulled from existing history' \
  '' || exit 1

echo "== exit-path notices: source guards (G1-G3) =="
# G_SEL: logical-line selector for the driver. Joins \-continued lines, drops comment lines,
# prints "START: joined-text" for every logical line matching PAT. This is what a reviewer
# reads as one statement, so a multi-line send is judged whole.
G_SEL='
  BEGIN { cont = 0 }
  {
    if (!cont) { if ($0 ~ /^[ \t]*#/) next; cur = $0; start = NR }
    else { cur = cur " " $0 }
    if ($0 ~ /\\$/) { sub(/\\$/, "", cur); cont = 1; next }
    cont = 0
    if (cur ~ PAT) print start ": " cur
  }'
_g1_sel=$(awk -v PAT='ailang messages send|gh issue comment' "$G_SEL" "$DRV")
_g1_n=$(printf '%s\n' "$_g1_sel" | grep -c .)
_g1_bad=$(printf '%s\n' "$_g1_sel" | grep -v '_mc_bounded' | cut -d: -f1 | tr '\n' ' ')
if [ -z "$_g1_bad" ] && [ "$_g1_n" -ge 6 ]; then
  ok "G1: every ailang-send / gh-comment is bounded (selected $_g1_n, need >=6)"
else bad "G1: every ailang-send / gh-comment is bounded (selected $_g1_n, need >=6)" "unbounded at lines: ${_g1_bad:-none, but only $_g1_n selected}"; fi

_g2_sel=$(awk -v PAT='ailang messages send' "$G_SEL" "$DRV")
_g2_bad=$(printf '%s\n' "$_g2_sel" | grep -v 'env AILANG_STORAGE_MESSAGING=gcp' | grep . | cut -d: -f1 | tr '\n' ' ')
if [ -z "$_g2_bad" ] && [ -n "$_g2_sel" ]; then
  ok "G2: every ailang-send is store-scoped (env AILANG_STORAGE_MESSAGING=gcp)"
else bad "G2: every ailang-send is store-scoped (env AILANG_STORAGE_MESSAGING=gcp)" "unscoped at lines: ${_g2_bad:-none}"; fi

# G3a is the tripwire: the F8 literal (gate0 keys on it) appears exactly once, before and after.
_g3_n=$(grep -c -F '⚠️ Mission iteration **FAILED to complete** (rc=' "$DRV")
if [ "$_g3_n" -eq 1 ]; then ok "G3a: F8 literal present exactly once in the driver"
else bad "G3a: F8 literal present exactly once in the driver" "count=$_g3_n"; fi
# G3b: that one literal is the GH-body argument of an _mc_exit_notice call (post-fix only).
_g3_in=$(awk '
  /^[ \t]*_mc_exit_notice / { open = 1 }
  open && index($0, "**FAILED to complete** (rc=") { hit++ }
  open { if ($0 !~ /\\$/) open = 0 }
  END { print hit + 0 }' "$DRV")
if [ "$_g3_in" -eq 1 ]; then ok "G3b: the F8 literal is the GH body of an _mc_exit_notice call"
else bad "G3b: the F8 literal is the GH body of an _mc_exit_notice call" "found inside a helper call: $_g3_in"; fi

echo ""
echo "==== $PASS passed, $FAIL failed ===="
[ "$FAIL" -eq 0 ]
