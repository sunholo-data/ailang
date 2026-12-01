#!/usr/bin/env bash
# test_rig_watchdog_lender.sh — a rotation chunk that LENT the rig is not a wedge.
#
# 2026-11-30: the filler's eval-suite lent the GPU to a fine-tune and waited, silent,
# to take the lock back. After 101 minutes rig-watchdog killed it as "no-progress",
# and the filler's EXIT trap then deleted the lock the fine-tune held. A lender is
# the pid in a live reclaim claim (rig.reclaim); wedge_reason must spare it from the
# no-progress rule and still apply hard-max to it.
set -u
here=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$here/lib/test-tmp.sh" || exit 1
tmp=$(mc_test_mktemp_d rig-watchdog-lender) || exit 1
trap 'kill "$lender" 2>/dev/null; rm -rf "$tmp"' EXIT
export RIG_LOCK_DIR="$tmp/rig.lock.d" RIG_HANDOFF_FILE="$tmp/rig.handoff"
# shellcheck source=tools/launchd/rig-lock.sh
. "$here/rig-lock.sh"
fns="$tmp/fns.sh"
sed -n '/^wedge_reason() {/,/^}/p' "$here/rig-watchdog.sh" > "$fns"
# shellcheck disable=SC1090
. "$fns"
command -v wedge_reason >/dev/null || { echo "FAIL: wedge_reason not found in rig-watchdog.sh"; exit 1; }

HARD_SECS=28800 SOFT_SECS=7200 STALL_MIN=100 stall_min=101
sleep 300 & lender=$!
other=99999999
fail=0
check() { # name want got
    if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fail=1; fi
}

# No claim: a silent chunk past the soft limit is a wedge.
lender_pid=$(rig_reclaim_pid 2>/dev/null) || lender_pid=""
case "$(wedge_reason "$lender" 9074)" in no-progress*) echo "ok   no claim -> no-progress";; *) echo "FAIL no claim"; fail=1;; esac

# Live claim naming the chunk: lending, not a wedge.
printf 'holder=eval-suite pid=%s until=%s\n' "$lender" "$(date -u -v+3H +%FT%TZ 2>/dev/null || date -u -d '+3 hours' +%FT%TZ)" > "$RIG_RECLAIM_FILE"
lender_pid=$(rig_reclaim_pid 2>/dev/null) || lender_pid=""
check "live claim read" "$lender" "$lender_pid"
check "lender spared" "lending" "$(wedge_reason "$lender" 9074)"
# ...but only that chunk.
case "$(wedge_reason "$other" 9074)" in no-progress*) echo "ok   other chunk still a wedge";; *) echo "FAIL other chunk spared"; fail=1;; esac
# ...and hard-max still applies to the lender.
case "$(wedge_reason "$lender" 30000)" in hard-max*) echo "ok   hard-max applies to a lender";; *) echo "FAIL hard-max skipped for a lender"; fail=1;; esac

# A claim whose pid is dead is no claim.
kill "$lender" 2>/dev/null; wait "$lender" 2>/dev/null
lender_pid=$(rig_reclaim_pid 2>/dev/null) || lender_pid=""
check "dead claim ignored" "" "$lender_pid"

[ "$fail" = 0 ] && echo "PASS: wedge_reason spares a lender from no-progress"
exit "$fail"
