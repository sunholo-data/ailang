#!/bin/bash
# Controller e2e smoke, fleet iteration 201. Disposable HOME only.
set -u
WT=/Users/voightkampff/.ailang-slots/ailang/fleet/exec-1
S=$(mktemp -d "${TMPDIR:-/var/tmp}/fleet-i201-smoke.XXXXXX") || exit 1
case "$S" in /tmp/*|/private/tmp/*) echo "refuse /tmp"; exit 1 ;; esac
H="$S/home"; mkdir -p "$H/.ailang/state" "$S/src" "$S/out" || exit 1
REALGO=$(command -v go)
export HOME="$H" MISSION_WORKTREE_STATE="$S/wtstate" GOTOOLCHAIN=local GOPROXY=off GOFLAGS= GOPATH="$H/go"
unset STATE_DIR MISSION_GOCACHE_NOTICE_GB GOCACHE
C="$H/.cache/ailang-mission-go"
# Tiny dependency-free module that pulls a few std packages (many cache entries).
cat > "$S/src/go.mod" <<'M'
module smoke
go 1.22
M
cat > "$S/src/main.go" <<'G'
package main
import ("encoding/json"; "fmt"; "net/http"; "regexp"; "text/template")
func main(){ b,_:=json.Marshal(1); fmt.Println(string(b), http.StatusOK, regexp.MustCompile("a"), template.New("x")) }
G
mkdir -p "$C"
(cd "$S/src" && GOCACHE="$C" "$REALGO" build -o "$S/out/warm" . ) || { echo "prewarm failed"; exit 1; }
echo "physical cache: $(cd -P "$C" && pwd -P)  expect $(cd -P "$H" && pwd -P)/.cache/ailang-mission-go"
total=$(/usr/bin/find -P "$C" -mindepth 2 -maxdepth 2 -type f \( -name '*-a' -o -name '*-d' \) | wc -l | tr -d ' ')
# Age every other entry to 80 h; keep trim.txt fresh (Go's own trim must not fire).
n=0; now=$(date +%s); stamp=$(date -u -r $((now-288000)) +%Y%m%d%H%M.%S)
/usr/bin/find -P "$C" -mindepth 2 -maxdepth 2 -type f \( -name '*-a' -o -name '*-d' \) | while read -r f; do n=$((n+1)); [ $((n%2)) -eq 0 ] && TZ=UTC touch -t "$stamp" "$f"; done
touch "$C/trim.txt"
old_before=$(/usr/bin/find -P "$C" -mindepth 2 -maxdepth 2 -type f \( -name '*-a' -o -name '*-d' \) -mmin +4320 | wc -l | tr -d ' ')
echo "entries total=$total aged=$old_before"
# Stand-in driver: real block, real watchdog, recording notifier.
awk '/^# --- MISSION SLOT FIRE ENV START ---/,/^# --- MISSION SLOT FIRE ENV END ---/' "$WT/tools/launchd/mission-control.sh" > "$S/block.sh"
cat > "$S/driver.sh" <<D
#!/bin/bash
set -uo pipefail
LOG="$S/driver.log"; MISSION_NAME=smoke; MC_DRIVER_ROOT="$WT"; STATE_DIR="$H/.ailang/state"
log() { echo "\$*" >> "\$LOG"; }
. "$WT/tools/launchd/lib/lane-probe.sh"
_mc_notify() { printf '%s|%s|%s\n' "\$1" "\$3" "\${4:-all}" >> "$S/notices"; }
MISSION_FIRE_ID="smoke-\$(date +%s)-\$\$"; export MISSION_FIRE_ID
. "$S/block.sh"
/bin/bash -c 'printf "%s\n" "\$GOCACHE"' > "$S/child"
D
# Concurrent builds of the same target (fresh output names force link + cache lookups).
deadline=$(( $(date +%s) + 60 )); : > "$S/builds"
( i=0; while [ $(date +%s) -lt $deadline ] && [ ! -e "$S/stop" ]; do i=$((i+1)); (cd "$S/src" && GOCACHE="$C" "$REALGO" build -a -o "$S/out/b$i" . >/dev/null 2>>"$S/build.err"); echo "$i rc=$?" >> "$S/builds"; done ) &
bp=$!
sleep 2
MISSION_GOCACHE_NOTICE_GB=0 /bin/bash "$S/driver.sh"; echo "driver rc=$?"
sleep 3; touch "$S/stop"; wait $bp
old_after=$(/usr/bin/find -P "$C" -mindepth 2 -maxdepth 2 -type f \( -name '*-a' -o -name '*-d' \) -mmin +4320 | wc -l | tr -d ' ')
echo "aged entries after=$old_after"
echo "--- driver.log"; cat "$S/driver.log"; echo "--- notices"; cat "$S/notices" 2>/dev/null; echo "--- child GOCACHE: $(cat $S/child)"
echo "--- builds: $(wc -l < "$S/builds") total, failed=$(grep -vc 'rc=0' "$S/builds")"; cat "$S/build.err" 2>/dev/null | head -5
# A clean build after the trim, reusing the cache.
(cd "$S/src" && GOCACHE="$C" "$REALGO" build -o "$S/out/final" . && "$S/out/final") ; echo "post-trim build+run rc=$?"
# Second fire below cap: quiet.
: > "$S/driver.log"; MISSION_GOCACHE_NOTICE_GB=40 /bin/bash "$S/driver.sh"; echo "fire2 rc=$?"; cat "$S/driver.log"
ls -la "$H/.ailang/state/mission-gocache.lock"
echo "SCRATCH=$S"
