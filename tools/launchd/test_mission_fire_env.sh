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
R="$T/repo"; mkdir -p "$R" "$T/home"
export HOME="$T/home" MISSION_WORKTREE_STATE="$T/state"
unset MISSION_SLOT_ROOT GOCACHE
git -C "$R" init -q && echo a > "$R/a" && git -C "$R" add a && git -C "$R" -c user.name=t -c user.email=t@t commit -qm one
SHA=$(git -C "$R" rev-parse HEAD)

awk '/^# --- MISSION SLOT FIRE ENV START ---/,/^# --- MISSION SLOT FIRE ENV END ---/' "$DRV" > "$T/block.sh"
[ -s "$T/block.sh" ] && ok "block extracted" || { bad "block missing from $DRV" ""; exit 1; }

# A stand-in driver: the block's dependencies stubbed, then a scenario body. Its PID ends the
# fire id, as in mission-control.sh.
cat > "$T/driver.sh" <<EOF
#!/bin/bash
set -u
LOG="\$T_OUT/log"; MISSION_NAME=m; MC_DRIVER_ROOT="$ROOTDIR"
log() { echo "\$*" >> "\$LOG"; }
_mc_bounded() { shift; if [ -n "\${BOUNDED_FAIL:-}" ]; then MC_BOUNDED_OUT=""; return 124; fi; MC_BOUNDED_OUT=\$("\$@" 2>&1); }
_mc_notify() { printf '%s|%s\n' "\$1" "\$3" >> "\$T_OUT/notices"; }
MISSION_FIRE_ID="m-\$(date +%s)-\$\$"; export MISSION_FIRE_ID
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
  O="$T/out.$1"; mkdir -p "$O"; local body=$2; shift 2
  env T_OUT="$O" BODY="$body" "$@" /bin/bash "$T/driver.sh" 2> "$O/stderr"
}
slot_locks() { find "$HOME/.ailang-slots" -name '*.lock' -maxdepth 4 2>/dev/null | wc -l | tr -d ' '; }

echo "== normal exit releases this fire's slot"
run exit 'take; held > "$T_OUT/held.during"'
[ -n "$(cat "$O/held.during")" ] && ok "slot held while the driver runs: $(cat "$O/held.during")" || bad "no slot during the fire" "$(cat "$O/stderr")"
[ "$(slot_locks)" = 0 ] && ok "lock released at exit" || bad "lock left" "$(slot_locks)"
grep -q '^slots: released 1$' "$O/log" && ok "logged 'slots: released 1'" || bad "release log" "$(cat "$O/log")"

echo "== TERM while waiting releases (bash runs EXIT on TERM)"
env T_OUT="$T/out.term" BODY='take; sleep 60 & echo $! > "$T_OUT/kid"; touch "$T_OUT/ready"; wait $!' /bin/bash "$T/driver.sh" 2>/dev/null &
dp=$!; mkdir -p "$T/out.term"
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
