#!/bin/bash
# test_mission_fire_env.sh — the driver's per-fire slot release + mission GOCACHE
# (M-MISSION-WORKTREE-SLOTS M3; design_docs/planned/v0_64_2/m-mission-worktree-slots.md).
# Runs the real "MISSION SLOT FIRE ENV" block from mission-control.sh inside a stand-in driver,
# against the real mission-worktree.sh and a scratch repo. bash 3.2.
set -u
HERE=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$HERE/lib/test-tmp.sh" || exit 1
ROOTDIR=$(cd "$HERE/../.." && pwd)
DRV="${MISSION_CONTROL_UNDER_TEST:-$HERE/mission-control.sh}"
MW="$ROOTDIR/tools/launchd/mission-worktree.sh"
PASS=0; FAIL=0
ok(){ PASS=$((PASS+1)); echo "  PASS: $1"; }
bad(){ FAIL=$((FAIL+1)); echo "  FAIL: $1 — got: $2"; }

T=$(mc_test_mktemp_d mission-fire-env) || exit 1
trap 'chmod -R u+w "${T:?}" 2>/dev/null; rm -rf "${T:?}"' EXIT
case "$T" in /tmp/*|/private/tmp/*) echo "SKIP: TMPDIR is under /tmp; slot roots there are refused"; exit 0 ;; esac
R="$T/repo"; mkdir -p "$R" "$T/home/.ailang/state" || exit 1
export HOME="$T/home" MISSION_WORKTREE_STATE="$T/state"
unset MISSION_SLOT_ROOT GOCACHE STATE_DIR MISSION_GOCACHE_NOTICE_GB BOUNDED_FAIL PROBE_FIXTURE FIRE_NAME
unset MISSION_CONTROL_UNDER_TEST MISSION_ITER_STATE_KEEP MISSION_ITER_STATE_MIN_AGE_H MISSION_ITER_STATE_MARK_MAX MISSION_ITER_STATE_MARK_MAX_AGE_H
git -C "$R" init -q && echo a > "$R/a" && git -C "$R" add a && git -C "$R" -c user.name=t -c user.email=t@t commit -qm one || exit 1
SHA=$(git -C "$R" rev-parse HEAD) || exit 1

awk '/^# --- MISSION SLOT FIRE ENV START ---/,/^# --- MISSION SLOT FIRE ENV END ---/' "$DRV" > "$T/block.sh" || exit 1
[ -s "$T/block.sh" ] && ok "block extracted" || { bad "block missing from $DRV" ""; exit 1; }
# Check the fixed export before sourcing even a mutated copy of the block.
grep -Fxq "export GOCACHE=\"\$HOME/.cache/ailang-mission-go\"" "$T/block.sh" || exit 1
export FIRE_SCRATCH="$T"

# A stand-in driver: the block's dependencies stubbed, then a scenario body. Its PID ends the
# fire id, as in mission-control.sh.
cat > "$T/driver.sh" <<'STUB' || exit 1
#!/bin/bash
set -uo pipefail
physical_home=$(CDPATH= cd -P -- "$HOME" && pwd -P) || exit 1
case "$physical_home" in "$FIRE_SCRATCH/home"|"$FIRE_SCRATCH/home/"*) ;; *) exit 1 ;; esac
LOG="$T_OUT/log"; MISSION_NAME="${FIRE_NAME:-m}"
log() { echo "$*" >> "$LOG"; }
reject_probe() { echo "unexpected cache probe" >> "$T_OUT/rejected"; return 125; }
_mc_bounded() {
  local cache="$HOME/.cache/ailang-mission-go" budget=$1 cmd=$2 fd=closed n rc value
  shift 2
  MC_BOUNDED_OUT=
  if [ -n "${PROBE_FIXTURE:-}" ]; then
    [ ! -e /dev/fd/9 ] || fd=open
    { printf '%s %s %s' "$cmd" "$budget" "$fd"; printf ' %q' "$@"; printf '\n'; } >> "$T_OUT/calls"
  fi
  case "$cmd:$budget" in
    du:120|df:5)
      if [ "$#" -ne 2 ] || [ "$2" != "$cache" ] ||
         { [ "$cmd" = du ] && [ "$1" != -sk ]; } ||
         { [ "$cmd" = df ] && [ "$1" != -k ]; }; then reject_probe; return $?; fi
      if [ -z "${PROBE_FIXTURE:-}" ]; then
        if [ -n "${BOUNDED_FAIL:-}" ]; then return 124; fi
        MC_BOUNDED_OUT=$("$cmd" "$@" 2>&1)
        return $?
      fi
      n=$(grep -c "^$cmd " "$T_OUT/calls")
      read -r rc value < <(sed -n "${n}p" "$PROBE_FIXTURE/$cmd") || { reject_probe; return $?; }
      if [ "$cmd" = du ] && [ -n "$value" ]; then
        MC_BOUNDED_OUT=$(printf '%s\t%s' "$value" "$cache")
      elif [ "$cmd" = df ]; then
        MC_BOUNDED_OUT=$(printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/test 300000000 100 %s 1%% /\n' "$value")
      fi
      return "$rc" ;;
    /usr/bin/find:60)
      # Only the vetted fixture bucket and exact predicates may reach real find.
      if [ -z "${PROBE_FIXTURE:-}" ] || [ "$#" -ne 17 ] ||
         [ "$1" != -P ] || [ "$2" != "$cache/00" ] ||
         [ "$(CDPATH= cd -P -- "$2" && pwd -P)" != "$physical_home/.cache/ailang-mission-go/00" ]; then
        reject_probe; return $?
      fi
      shift 2
      if [ "$(printf '%q\n' "$@")" != "$(printf '%q\n' -xdev -maxdepth 1 -type f '(' -name '*-a' -o -name '*-d' ')' -mmin +4320 -delete)" ]; then
        reject_probe; return $?
      fi
      MC_BOUNDED_OUT=$(/usr/bin/find -P "$cache/00" "$@" 2>&1)
      return $? ;;
    *) reject_probe; return $? ;;
  esac
}
_mc_notify() { printf '%s|%s|%s|%s\n' "$1" "$3" "${4:-all}" "$2" >> "$T_OUT/notices"; }
STUB
cat >> "$T/driver.sh" <<EOF || exit 1
MC_DRIVER_ROOT="$ROOTDIR"
MISSION_FIRE_ID="\$MISSION_NAME-\$(date +%s)-\$\$"; export MISSION_FIRE_ID
echo "\$MISSION_FIRE_ID" > "\$T_OUT/fire"
. "$T/block.sh"
held() { /bin/bash "$MW" held "\$MISSION_FIRE_ID" exec; }
take() {  # acquire the exec slot for this fire and wait until it is ready
  local o p; o=\$(cd "$R" && /bin/bash "$MW" acquire m exec "$SHA" 2>/dev/null); p=\${o#pending }
  for _ in 1 2 3 4 5 6 7 8 9 10; do [ "\$(cd "$R" && /bin/bash "$MW" wait "\$p" 5)" = ready ] && break; done
}
eval "\$BODY"
EOF

run() { # NAME BODY [env...] -> output dir in $O
  O="$T/out.$1"; mkdir -p "$O" || exit 1; local body=$2; shift 2
  env T_OUT="$O" BODY="$body" "$@" /bin/bash "$T/driver.sh" 2> "$O/stderr"
}
slot_locks() { find "$HOME/.ailang-slots" -name '*.lock' -maxdepth 4 2>/dev/null | wc -l | tr -d ' '; }

echo "== normal exit releases this fire's slot"
run exit 'take; held > "$T_OUT/held.during"'
[ -n "$(cat "$O/held.during")" ] && ok "slot held while the driver runs: $(cat "$O/held.during")" || bad "no slot during the fire" "$(cat "$O/stderr")"
[ "$(slot_locks)" = 0 ] && ok "lock released at exit" || bad "lock left" "$(slot_locks)"
grep -q '^slots: released 1$' "$O/log" && ok "logged 'slots: released 1'" || bad "release log" "$(cat "$O/log")"

echo "== TERM while waiting releases (bash runs EXIT on TERM)"
mkdir -p "$T/out.term" || exit 1
env T_OUT="$T/out.term" BODY='take; sleep 60 & echo $! > "$T_OUT/kid"; touch "$T_OUT/ready"; wait $!' /bin/bash "$T/driver.sh" 2>/dev/null &
dp=$!
for _ in $(seq 1 100); do [ -e "$T/out.term/ready" ] && break; /bin/sleep 0.1; done
[ "$(slot_locks)" = 1 ] || bad "term: slot not taken" "$(slot_locks)"
kill -TERM "$dp"; wait "$dp" 2>/dev/null
[ "$(slot_locks)" = 0 ] && ok "TERM: lock released" || bad "TERM: lock left" "$(slot_locks)"
kill "$(cat "$T/out.term/kid")" 2>/dev/null; true   # by PID: a pattern kill can hit another suite's sleeps

echo "== a subshell that inherits the trap does not release a running fire's slots"
# The handler is called from a subshell directly: that is what a subshell inheriting the trap
# would run. (Plain, background and killed subshells did not run it on bash 3.2.57 when probed
# 2026-11-30; they are kept below as a regression check.)
run sub 'take; ( _mc_release_slots ); ( _mc_release_slots ) & wait $!; ( sleep 30; : ) & k=$!; /bin/sleep 0.3; kill $k; wait $k 2>/dev/null; ( exit 0 ); held > "$T_OUT/held.after"'
[ -n "$(cat "$O/held.after")" ] && ok "slot still held after the subshells exited" || bad "a subshell released the fire's slots" "$(cat "$O/log")"
[ "$(grep -c '^slots:' "$O/log")" = 1 ] && ok "exactly one release (the driver's own)" || bad "release count" "$(grep -c '^slots:' "$O/log")"

echo "== GOCACHE: exported to children, created, sized, logged"
run env '/bin/bash -c '"'"'printf %s "$GOCACHE"'"'"' > "$T_OUT/child"; command -v go >/dev/null && (cd / && GOTOOLCHAIN=local go env GOCACHE) > "$T_OUT/goenv" || echo "$HOME/.cache/ailang-mission-go" > "$T_OUT/goenv"'
want="$HOME/.cache/ailang-mission-go"
[ "$(cat "$O/child")" = "$want" ] && ok "child sees GOCACHE=$want" || bad "child GOCACHE" "$(cat "$O/child")"
[ "$(cat "$O/goenv")" = "$want" ] && ok "go env GOCACHE agrees" || bad "go env GOCACHE" "$(cat "$O/goenv")"
[ -d "$want" ] && ok "cache dir created" || bad "cache dir" "missing"
grep -q "^mission GOCACHE: $want = 0 GB$" "$O/log" && ok "size logged" || bad "size log" "$(cat "$O/log")"
[ ! -s "$O/notices" ] && ok "no notice under 40 GB" || bad "unexpected notice" "$(cat "$O/notices")"

echo "== notice at the threshold (once per call; _mc_notify date-stamps for daily dedupe)"
run notice ':' MISSION_GOCACHE_NOTICE_GB=0
[ "$(cut -d'|' -f2 "$O/notices" 2>/dev/null)" = mission-gocache ] && ok "notice sent with label mission-gocache" || bad "notice" "$(cat "$O/notices" 2>/dev/null)"

echo "== du failing: size '?', no notice, no shell error"
run dufail ':' BOUNDED_FAIL=1 MISSION_GOCACHE_NOTICE_GB=0
grep -q "= ? GB$" "$O/log" && ok "logged '?'" || bad "du-fail log" "$(cat "$O/log")"
[ ! -s "$O/notices" ] && ok "no notice on an unknown size" || bad "notice on unknown" "$(cat "$O/notices")"
[ ! -s "$O/stderr" ] && ok "no stderr" || bad "stderr" "$(cat "$O/stderr")"

scenario() {
  local name=$1 bucket=$2 du=$3 df=$4 now stamp attempt
  shift 4
  H="$T/home/$name"; F="$H/.cache/ailang-mission-go/$bucket/old-a"
  mkdir "$H" || exit 1
  [ "$(CDPATH="" cd -P -- "$H" && pwd -P)" = "$H" ] || exit 1
  mkdir -p "$H/.ailang/state" "${F%/*}" || exit 1
  printf '%s\n' "$du" > "$H/du" && printf '%s\n' "$df" > "$H/df" || exit 1
  for attempt in 1 2; do
    now=$(date +%s) && stamp=$(date -u -r "$((now - 80 * 3600))" +%Y%m%d%H%M.%S) || exit 1
    printf 'old fixture\n' > "$F" && TZ=UTC touch -t "$stamp" "$F" || exit 1
    if [ "$(( $(date +%s) - now ))" -lt 30 ]; then break; fi
    [ "$attempt" -eq 1 ] || exit 1
  done
  # shellcheck disable=SC2016  # Expanded by the stand-in after it sources the block.
  run "$name" 'printf "%s\n" "$GOCACHE" > "$T_OUT/continued"' HOME="$H" PROBE_FIXTURE="$H" FIRE_NAME="$name" "$@" || exit 1
  printf '%s\n' "$(( $(date +%s) - now ))" > "$O/elapsed" || exit 1
}
checked_fire() {
  [ "$(cat "$O/continued")" = "$H/.cache/ailang-mission-go" ] && [ ! -s "$O/rejected" ] && [ ! -s "$O/stderr" ]
}
calls_are() {
  [ "$(awk '{print $1, $2, $3}' "$O/calls" 2>/dev/null)" = "$1" ]
}
quiet() { [ ! -s "$O/notices" ]; }
scenario_result() {
  if [ "$2" -eq 0 ]; then ok "$1"; else bad "$1" "$(cat "$O/log" "$O/stderr"; cat "$O/calls" 2>/dev/null)"; fi
}

scenario cap_equal 00 $'0 41943040\n0 1048576' $'0 125829120\n0 167772160'
checked_fire && [ ! -e "$F" ] && quiet &&
  calls_are $'du 120 closed\ndf 5 closed\n/usr/bin/find 60 closed\ndu 120 closed\ndf 5 closed' &&
  grep -q '= 40 GB$' "$O/log" &&
  grep -Fxq 'mission GOCACHE trim: trigger=cap cap_kib=41943040 before_kib=41943040 before_gib=40.00 free_before_kib=125829120' "$O/log" &&
  grep -Eq '^mission GOCACHE trim: result=ok rc=0 reason=[^ ]+ after_kib=1048576 after_gib=1.00 free_after_kib=167772160 elapsed_s=[0-9]+ remaining=no$' "$O/log"
scenario_result cap_equal "$?"

scenario below_low_space 00 '0 41943039' '0 1'
checked_fire && [ -f "$F" ] && quiet && calls_are 'du 120 closed' &&
  [ "$(grep -c '^mission GOCACHE' "$O/log")" -eq 1 ] && grep -q '= 39 GB$' "$O/log"
scenario_result below_low_space "$?"

scenario empty_buckets zz '0 41943040' '0 125829120'
checked_fire && [ -f "$F" ] && calls_are $'du 120 closed\ndf 5 closed' &&
  grep -Eq 'result=noop rc=- reason=no-real-buckets after_kib=41943040 after_gib=40.00 free_after_kib=125829120 elapsed_s=[0-9]+ remaining=yes detail=no rescan$' "$O/log" &&
  [ -f "$O/notices" ] && [ "$(wc -l < "$O/notices")" -eq 1 ] &&
  grep -Fq 'Mission empty_buckets: mission Go cache still at or above cap|mission-gocache|messages|' "$O/notices"
scenario_result empty_buckets "$?"

for cap in '' -1 1.5 text 8796093022208 '1+1'; do
  scenario "bad_cap-${cap:-empty}" 00 '0 41943040' '0 125829120' MISSION_GOCACHE_NOTICE_GB="$cap"
  checked_fire && [ -f "$F" ] && quiet && [ ! -s "$O/calls" ] &&
    grep -Fxq 'mission GOCACHE trim: skip reason=invalid-cap' "$O/log"
  scenario_result "bad_cap [${cap}]" "$?"
done
for cap in 0 0008; do
  scenario "cap_decimal-$cap" zz '0 8388608' '0 125829120' MISSION_GOCACHE_NOTICE_GB="$cap"
  checked_fire && [ -f "$F" ] && calls_are $'du 120 closed\ndf 5 closed' &&
    grep -Fq "trigger=cap cap_kib=$((10#$cap * 1048576)) " "$O/log"
  scenario_result "bad_cap decimal control [$cap]" "$?"
done

for probe in '1 41943040' '124' '0' '0 nonnumeric'; do
  scenario "bad_du-${probe// /_}" 00 "$probe" '0 125829120'
  reason="du-invalid"
  if [ "${probe%% *}" -ne 0 ]; then reason="du-failed rc=${probe%% *}"; fi
  checked_fire && [ -f "$F" ] && quiet && calls_are 'du 120 closed' &&
    grep -Fxq "mission GOCACHE trim: skip reason=$reason" "$O/log" && grep -q '= ? GB$' "$O/log"
  scenario_result "bad_du [$probe]" "$?"
done

echo "== iter-state prune: keeps newest 2 + recent, removes old (including read-only go-mod) and ignores other missions/files"
ST="$T/iter-state"; mkdir -p "$ST"
mkdir -p "$ST/m-iter100/go-mod/pkg" "$ST/m-iter101" "$ST/m-iter102" "$ST/m-iter103" "$ST/other-iter1"
echo x > "$ST/m-iter100/go-mod/pkg/f"; chmod 0555 "$ST/m-iter100/go-mod/pkg" "$ST/m-iter100/go-mod"
echo log > "$ST/m-iter100.log"
# Age m-iter100, m-iter101, other-iter1 past 24 h; keep m-iter102/103 fresh (and newest 2).
touch -t 202601010000 "$ST/m-iter100" "$ST/other-iter1"
touch -t 202601020000 "$ST/m-iter101"
run prune ':' STATE_DIR="$ST" MISSION_ITER_STATE_KEEP=2 MISSION_ITER_STATE_MIN_AGE_H=24
[ ! -e "$ST/m-iter100" ] && ok "pruned old read-only m-iter100" || bad "m-iter100 remained" ""
[ ! -e "$ST/m-iter101" ] && ok "pruned old m-iter101" || bad "m-iter101 remained" ""
[ -d "$ST/m-iter102" ] && [ -d "$ST/m-iter103" ] && ok "kept newest 2 (m-iter102, m-iter103)" || bad "newest 2 missing" ""
[ -d "$ST/other-iter1" ] && ok "untouched other mission dir (other-iter1)" || bad "other-iter1 touched" ""
[ -f "$ST/m-iter100.log" ] && ok "untouched regular file (m-iter100.log)" || bad "m-iter100.log touched" ""
grep -q '^iter-state: pruned 2 m-iter\* dirs (kept 2)$' "$O/log" && ok "logged prune count" || bad "prune log" "$(cat "$O/log")"
[ ! -s "$O/stderr" ] && ok "no stderr on the no-marker path (an empty marked array under set -u)" || bad "no-marker stderr" "$(cat "$O/stderr")"

echo "== iter-state keep-marker: the 72 h bound (default) — fresh marker holds an old dir; lapsed, future-dated, unmarked go"
# touch -t stamp for N seconds ago: BSD date -r first, GNU date -d fallback.
ago() { local t=$(( $(date +%s) - $1 )); date -r "$t" +%Y%m%d%H%M.%S 2>/dev/null || date -d "@$t" +%Y%m%d%H%M.%S; }
SM="$T/iter-mark"; mkdir -p "$SM"
for n in 300 301 302 303 304 305; do mkdir -p "$SM/m-iter$n/plan-scratch"; done
touch -t "$(ago $((71 * 3600)))" "$SM/m-iter300/.mission-keep"   # inside 72 h: held
touch -t "$(ago $((73 * 3600)))" "$SM/m-iter301/.mission-keep"   # past 72 h: lapsed
touch -t 209901010000 "$SM/m-iter303/.mission-keep"              # future-dated: ignored
# Dir mtimes AFTER the markers (creating one moves its dir's mtime): all past 24 h, 304/305 the
# newest 2. Only 300 and 301 hold live-shaped markers, so the default cap (2) has room for both
# and only the age bound can prune 301.
touch -t 202601010000 "$SM/m-iter300" "$SM/m-iter301" "$SM/m-iter302" "$SM/m-iter303"
touch -t 202601100000 "$SM/m-iter304"; touch -t 202601110000 "$SM/m-iter305"
run mark ':' STATE_DIR="$SM" MISSION_ITER_STATE_KEEP=2 MISSION_ITER_STATE_MIN_AGE_H=24
[ -d "$SM/m-iter300/plan-scratch" ] && ok "kept old m-iter300: marker touched 71 h ago (inside 72 h)" || bad "marked m-iter300 pruned" "$(cat "$O/log")"
[ ! -e "$SM/m-iter301" ] && ok "pruned m-iter301: marker touched 73 h ago (lapsed)" || bad "lapsed marker kept m-iter301" "$(cat "$O/log")"
[ ! -e "$SM/m-iter302" ] && ok "pruned unmarked old m-iter302 (control)" || bad "m-iter302 remained" ""
[ ! -e "$SM/m-iter303" ] && ok "pruned m-iter303: future-dated marker ignored" || bad "future marker kept m-iter303" "$(cat "$O/log")"
[ -d "$SM/m-iter304" ] && [ -d "$SM/m-iter305" ] && ok "newest 2 still kept (m-iter304, m-iter305)" || bad "newest 2 missing" ""
grep -q '^iter-state: kept m-iter300 by its .mission-keep marker (touched 71 h ago, lapses after 72 h)$' "$O/log" && ok "logged the held dir and its marker age" || bad "held log" "$(cat "$O/log")"
grep -q '^iter-state: ignored the .mission-keep marker on m-iter301 (touched 73 h ago, over 72 h)$' "$O/log" && ok "logged the lapsed marker" || bad "lapsed log" "$(cat "$O/log")"
grep -q '^iter-state: ignored the .mission-keep marker on m-iter303 (dated in the future)$' "$O/log" && ok "logged the future-dated marker" || bad "future log" "$(cat "$O/log")"
grep -q '^iter-state: pruned 3 m-iter\* dirs (kept 3)$' "$O/log" && ok "logged prune count (kept includes marked)" || bad "prune log" "$(cat "$O/log")"

echo "== iter-state keep-marker: default cap of 2 marked dirs, newest marker first"
SD="$T/iter-cap2"; mkdir -p "$SD"
for n in 500 501 502 503 504; do mkdir -p "$SD/m-iter$n"; done
touch -t "$(ago 3600)" "$SD/m-iter500/.mission-keep"; touch -t "$(ago 7200)" "$SD/m-iter501/.mission-keep"
touch -t "$(ago 10800)" "$SD/m-iter502/.mission-keep"
touch -t 202601010000 "$SD/m-iter500" "$SD/m-iter501" "$SD/m-iter502"
touch -t 202601100000 "$SD/m-iter503"; touch -t 202601110000 "$SD/m-iter504"
run cap2 ':' STATE_DIR="$SD" MISSION_ITER_STATE_KEEP=2 MISSION_ITER_STATE_MIN_AGE_H=24
[ -d "$SD/m-iter500" ] && [ -d "$SD/m-iter501" ] && ok "default cap: kept the 2 newest markers (m-iter500, m-iter501)" || bad "a marked dir under the cap was pruned" "$(cat "$O/log")"
[ ! -e "$SD/m-iter502" ] && ok "default cap: pruned the third marked dir (m-iter502)" || bad "m-iter502 kept over the default cap" "$(cat "$O/log")"
grep -q '^iter-state: ignored the .mission-keep marker on m-iter502 (over the cap of 2 marked dirs)$' "$O/log" && ok "logged the over-cap marker" || bad "cap log" "$(cat "$O/log")"

echo "== iter-state keep-marker: cap 1 — newest MARKER wins, not newest dir; rank-kept marked dirs use no slot"
SC="$T/iter-cap"; mkdir -p "$SC"
for n in 400 401 402 403; do mkdir -p "$SC/m-iter$n"; done
touch -t 202601050000 "$SC/m-iter400/.mission-keep"; touch -t 202601040000 "$SC/m-iter401/.mission-keep"
touch "$SC/m-iter402/.mission-keep" "$SC/m-iter403/.mission-keep"   # newest markers, on the newest-2 dirs
touch -t 202601010000 "$SC/m-iter400"; touch -t 202601030000 "$SC/m-iter401"
touch -t 202601100000 "$SC/m-iter402"; touch -t 202601110000 "$SC/m-iter403"
run cap ':' STATE_DIR="$SC" MISSION_ITER_STATE_KEEP=2 MISSION_ITER_STATE_MIN_AGE_H=24 MISSION_ITER_STATE_MARK_MAX=1 MISSION_ITER_STATE_MARK_MAX_AGE_H=100000
[ -d "$SC/m-iter400" ] && ok "cap 1: kept m-iter400 (newest marker among old dirs; 402/403 took no slot)" || bad "m-iter400 pruned" "$(cat "$O/log")"
[ ! -e "$SC/m-iter401" ] && ok "cap 1: pruned m-iter401 (older marker, newer dir)" || bad "m-iter401 kept over the cap" "$(cat "$O/log")"
[ -d "$SC/m-iter402" ] && [ -d "$SC/m-iter403" ] && ok "cap 1: newest 2 kept" || bad "newest 2 missing" ""
grep -q '^iter-state: ignored the .mission-keep marker on m-iter401 (over the cap of 1 marked dirs)$' "$O/log" && ok "logged the over-cap marker (cap 1)" || bad "cap-1 log" "$(cat "$O/log")"
[ ! -s "$O/stderr" ] && ok "no stderr from the marker paths" || bad "stderr" "$(cat "$O/stderr")"

echo "== seam: placement in the real driver"
lineof() { grep -n -E "$1" "$DRV" | head -1 | cut -d: -f1; }
p_pin=$(lineof 'lib/pin-root.sh" \]; then'); p_fire=$(lineof '^MISSION_FIRE_ID='); p_blk=$(lineof '^# --- MISSION SLOT FIRE ENV START'); p_ctl=$(lineof 'CONTROLLER_PID=\$!')
[ -n "$p_pin" ] && [ -n "$p_ctl" ] && [ "$p_pin" -lt "$p_fire" ] && [ "$p_fire" -lt "$p_blk" ] && [ "$p_blk" -lt "$p_ctl" ] \
  && ok "pin re-exec ($p_pin) < fire id ($p_fire) < block ($p_blk) < controller start ($p_ctl)" || bad "order" "$p_pin $p_fire $p_blk $p_ctl"
[ "$(grep -c -E '^[[:space:]]*trap ' "$DRV")" = 1 ] && ok "the block's trap is the driver's only trap (nothing replaces it)" || bad "trap count" "$(grep -n -E '^[[:space:]]*trap ' "$DRV")"
/bin/bash -n "$DRV" && ok "bash -n mission-control.sh" || bad "syntax" ""

echo
echo "mission fire env: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
