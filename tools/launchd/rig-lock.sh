#!/usr/bin/env bash
# rig-lock.sh — shared mutual-exclusion for ALL local-rig eval jobs
# (M-EVAL-OS-CONTINUOUS-ROTATION). The rig is a single GPU / bandwidth-bound box;
# concurrent runs thrash and an ollama model reload mid-run silently kills a stream.
# Every rig job (nightly-eval, nightly-lang-eval, os-rotation-filler) takes this
# lock so they never overlap. Scheduled jobs wait; the background filler yields.
#
# macOS has no flock(1), so this uses an atomic mkdir lock with a staleness steal.
#
# Usage:
#   source "$(dirname "$0")/rig-lock.sh"
#   rig_lock_acquire wait    # block until free (scheduled jobs)
#   rig_lock_acquire nowait  # return 1 immediately if held (background filler)
# The lock is auto-released on process exit (EXIT trap).

# WHERE THE LOCK LIVES — the same rule as internal/riglock.lockDir, so a shell
# job and a Go job on the same rig cannot disagree: an explicit RIG_LOCK_DIR;
# else the machine-wide directory IF an operator has created it (two OS users
# sharing one GPU must share one lock — group-owned, inheritable ACL, never
# created here); else the per-user path. The handoff marker follows the lock.
RIG_SHARED_DIR="${RIG_SHARED_DIR:-/Users/Shared/ailang}"
if [ -z "${RIG_LOCK_DIR:-}" ]; then
  if [ -d "$RIG_SHARED_DIR" ]; then RIG_LOCK_DIR="$RIG_SHARED_DIR/rig.lock.d"
  else RIG_LOCK_DIR="$HOME/.ailang/state/rig.lock.d"; fi
fi
RIG_LOCK_POLL_SEC="${RIG_LOCK_POLL_SEC:-30}"   # wait-mode retry interval on a held lock (tests shorten it)
RIG_LOCK_STALE_MIN="${RIG_LOCK_STALE_MIN:-360}" # steal a lock older than 6h (crash recovery)
RIG_HANDOFF_FILE="${RIG_HANDOFF_FILE:-$(dirname "$RIG_LOCK_DIR")/rig.handoff}"
RIG_YIELD_WINDOW_SEC="${RIG_YIELD_WINDOW_SEC:-180}"
# The yielding holder's claim on the gap it opened (internal/riglock/reclaim.go).
RIG_RECLAIM_FILE="$(dirname "$RIG_HANDOFF_FILE")/rig.reclaim"

# --- cooperative yield (M-RIG-LOCK-YIELD) -----------------------------------
# The shell half of internal/riglock/yield.go; read that file's header for why
# this exists. Same marker, same format, same expiry rule, so a shell requester
# and a Go holder (or the reverse) speak to each other.
#
# The marker deliberately lives OUTSIDE $RIG_LOCK_DIR. A holder that yields
# REMOVES the lock directory, so anything stored inside it would vanish at the
# exact moment it is needed, and the gap would read as an ordinary free lock —
# which the 45-minute background filler would win. NoWait acquirers that are not
# the named requester are refused for as long as a handoff is in force.

# rig_yield_pending [requester] — true if a handoff is in force. With a
# requester argument, true only if the handoff belongs to SOMEONE ELSE.
# An expired marker, or one whose requester pid is gone, is removed and
# reported absent: a stuck marker would refuse every NoWait acquirer until a
# human noticed, which is worse than the contention it prevents.
rig_yield_pending() {
  local mine="${1:-}" line req pid until_s now_s until_epoch
  line=$(head -1 "$RIG_HANDOFF_FILE" 2>/dev/null) || return 1
  [ -n "$line" ] || return 1
  req=$(printf '%s' "$line" | tr ' ' '\n' | sed -n 's/^requester=//p' | head -1) || true
  pid=$(printf '%s' "$line" | tr ' ' '\n' | sed -n 's/^pid=//p' | head -1) || true
  until_s=$(printf '%s' "$line" | tr ' ' '\n' | sed -n 's/^until=//p' | head -1) || true
  # No requester or no deadline = unparseable. Do not guess at an unbounded grant.
  if [ -z "$req" ] || [ -z "$until_s" ]; then
    rm -f "$RIG_HANDOFF_FILE" 2>/dev/null; return 1
  fi
  # Parse the RFC3339 stamp as UTC, which is what it is. Parsing it in the local
  # zone is the CEST bug daneel already paid for once.
  #
  # BSD form first (the rig is macOS), GNU form second. `date -j -f` is BSD-only:
  # on Linux it fails, until_epoch comes back empty, and the branch below then
  # treats "cannot parse" as "expired" and DELETES the handoff. So a Linux caller
  # silently destroyed every handoff it looked at — and the Go test that drives
  # this script runs on ubuntu in CI, where it failed exactly that way
  # (2026-09-11: "shell read ABSENT" plus "filler got ACQUIRED", both from this
  # one line). Production is macOS so the rig never saw it, which is precisely
  # why it survived: the only platform that exercised it was the one it worked on.
  until_epoch=$(TZ=UTC date -j -u -f '%Y-%m-%dT%H:%M:%SZ' "$until_s" +%s 2>/dev/null) \
    || until_epoch=$(date -u -d "$until_s" +%s 2>/dev/null) \
    || true
  now_s=$(date -u +%s)
  if [ -z "$until_epoch" ] || [ "$now_s" -ge "$until_epoch" ]; then
    rm -f "$RIG_HANDOFF_FILE" 2>/dev/null; return 1
  fi
  if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then
    rm -f "$RIG_HANDOFF_FILE" 2>/dev/null; return 1
  fi
  [ -n "$mine" ] && [ "$req" = "$mine" ] && return 1
  return 0
}

# rig_handoff_for REQUESTER — true if the in-force handoff names REQUESTER.
# Call after rig_yield_pending, which has already removed a dead or expired marker.
rig_handoff_for() {
  local req
  [ -n "${1:-}" ] || return 1
  req=$(head -1 "$RIG_HANDOFF_FILE" 2>/dev/null | tr ' ' '\n' | sed -n 's/^requester=//p' | head -1) || true
  [ "$req" = "$1" ]
}

# rig_reclaim_pending — true while a holder that lent the lock (a cooperative
# yield, or lending to the operator) still claims the gap it opened. Same file and
# line as internal/riglock/reclaim.go: "holder=<name> pid=<n> until=<RFC3339>".
# Before this claim existed, a job waiting for the lock took the gap the moment
# the borrower left, and the lender then sat idle through that job's entire run
# (2h42m on 2026-11-25). A dead, expired or unparseable claim is removed and
# reported absent, so a crashed holder cannot leave the rig refusing everyone.
rig_reclaim_pending() {
  local line pid until_s until_epoch
  line=$(head -1 "$RIG_RECLAIM_FILE" 2>/dev/null) || return 1
  [ -n "$line" ] || return 1
  pid=$(printf '%s' "$line" | tr ' ' '\n' | sed -n 's/^pid=//p' | head -1) || true
  until_s=$(printf '%s' "$line" | tr ' ' '\n' | sed -n 's/^until=//p' | head -1) || true
  if [ -z "$pid" ] || [ -z "$until_s" ]; then
    rm -f "$RIG_RECLAIM_FILE" 2>/dev/null; return 1
  fi
  until_epoch=$(TZ=UTC date -j -u -f '%Y-%m-%dT%H:%M:%SZ' "$until_s" +%s 2>/dev/null) \
    || until_epoch=$(date -u -d "$until_s" +%s 2>/dev/null) \
    || true
  if [ -z "$until_epoch" ] || [ "$(date -u +%s)" -ge "$until_epoch" ] || ! kill -0 "$pid" 2>/dev/null; then
    rm -f "$RIG_RECLAIM_FILE" 2>/dev/null; return 1
  fi
  return 0
}

# rig_reclaim_pid — print the pid of the live reclaim claim (nothing if none).
# rig-watchdog uses it: a lender waiting to take its lock back writes nothing to
# its log for as long as the borrower runs, which is not a wedge.
rig_reclaim_pid() {
  rig_reclaim_pending || return 1
  head -1 "$RIG_RECLAIM_FILE" 2>/dev/null | tr ' ' '\n' | sed -n 's/^pid=//p' | head -1
}

# rig_lock_admitted [REQUESTER] — may REQUESTER take the lock right now? The
# borrower a live handoff names may enter. With no handoff in force, the gap
# belongs to the holder that is lending it, while its reclaim claim stands.
# Mirrors admitted() in internal/riglock/riglock.go.
rig_lock_admitted() {
  local requester="${1:-}"
  if rig_yield_pending; then
    rig_handoff_for "$requester"
    return
  fi
  ! rig_reclaim_pending
}

# rig_lock_request_yield REQUESTER [WINDOW_SEC] — ask the holder to step aside
# at its next checkpoint. Does NOT acquire; the caller then races for the lock
# normally, passing its own name to rig_lock_acquire so this guard lets it in.
# Refuses to overwrite a handoff owned by someone else: two short jobs may queue
# behind one holder, but the second must not inherit the first one's grant.
rig_lock_request_yield() {
  local requester="${1:?rig_lock_request_yield needs a requester name}"
  local window="${2:-$RIG_YIELD_WINDOW_SEC}"
  rig_yield_pending "$requester" && return 1
  mkdir -p "$(dirname "$RIG_HANDOFF_FILE")" 2>/dev/null
  printf 'requester=%s pid=%s until=%s\n' "$requester" "$$" \
    "$(date -u -v+"${window}"S +%FT%TZ 2>/dev/null || date -u -d "+${window} seconds" +%FT%TZ)" \
    > "$RIG_HANDOFF_FILE"
}

# rig_lock_clear_yield REQUESTER — hand the GPU back EARLY. The holder is
# blocked polling for this; skipping it costs it the whole remaining window.
rig_lock_clear_yield() {
  local requester="${1:?rig_lock_clear_yield needs a requester name}" req
  req=$(head -1 "$RIG_HANDOFF_FILE" 2>/dev/null | tr ' ' '\n' | sed -n 's/^requester=//p' | head -1) || true
  [ "$req" = "$requester" ] && rm -f "$RIG_HANDOFF_FILE" 2>/dev/null
  return 0
}

# --- operator presence --------------------------------------------------------
# The shell half of internal/riglock/operator.go. rig-operator-presence.sh keeps
# this marker in force while someone is using the desktop: the GPU also draws the
# screen, so a local model generating makes window focus lag by seconds. Batch
# jobs check it before starting and export AILANG_RIG_YIELD_TO_OPERATOR=1 so
# their eval-suite lends the GPU between benchmarks. NOT a handoff — see operator.go.
RIG_OPERATOR_FILE="$(dirname "$RIG_LOCK_DIR")/rig.operator"

# rig_operator_present — true while the marker is unexpired and its watcher alive.
rig_operator_present() {
  local line pid until_s until_epoch
  line=$(head -1 "$RIG_OPERATOR_FILE" 2>/dev/null) || return 1
  pid=$(printf '%s' "$line" | tr ' ' '\n' | sed -n 's/^pid=//p' | head -1) || true
  until_s=$(printf '%s' "$line" | tr ' ' '\n' | sed -n 's/^until=//p' | head -1) || true
  [ -n "$until_s" ] || return 1
  until_epoch=$(TZ=UTC date -j -u -f '%Y-%m-%dT%H:%M:%SZ' "$until_s" +%s 2>/dev/null) \
    || until_epoch=$(date -u -d "$until_s" +%s 2>/dev/null) || return 1
  [ "$(date -u +%s)" -lt "$until_epoch" ] || return 1
  if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then return 1; fi
  return 0
}

# rig_lock_acquire MODE [REQUESTER]
rig_lock_acquire() {
  local mode="${1:-wait}" requester="${2:-}"
  mkdir -p "$(dirname "$RIG_LOCK_DIR")" 2>/dev/null
  # The guard (rig_lock_admitted) is consulted on EVERY attempt and again right
  # after a successful mkdir. Checked once up front, a waiter sleeping in the
  # mkdir loop takes the next gap a yielding holder opens: on 2026-11-25 an
  # attended test that had been queued here since the day before took a
  # fine-tune's yield gap and held the rig for 2h42m. Every lender writes its
  # marker before it removes the directory, so a mkdir that won a gap sees the
  # marker on the second check and gives the directory straight back.
  while :; do
    if ! rig_lock_admitted "$requester"; then
      [ "$mode" = "nowait" ] && return 1
      sleep 2
      continue
    fi
    if mkdir "$RIG_LOCK_DIR" 2>/dev/null; then
      if rig_lock_admitted "$requester"; then break; fi
      rmdir "$RIG_LOCK_DIR" 2>/dev/null   # won a gap that is not ours: hand it back
      continue
    fi
    # Steal a stale lock (holder crashed without releasing).
    if [ -d "$RIG_LOCK_DIR" ] && [ -n "$(find "$RIG_LOCK_DIR" -maxdepth 0 -mmin +"$RIG_LOCK_STALE_MIN" 2>/dev/null)" ]; then
      rm -rf "$RIG_LOCK_DIR"
      continue
    fi
    if [ "$mode" = "nowait" ]; then
      return 1
    fi
    sleep "$RIG_LOCK_POLL_SEC"
  done
  echo "$$ $(date -u +%FT%TZ)" > "$RIG_LOCK_DIR/holder" 2>/dev/null || true
  # Tell descendant `ailang eval-suite` processes that an ancestor already holds
  # the rig lock, so its native riglock.Acquire (internal/riglock) is a no-op and
  # does not deadlock against this wrapper's lock. Must match riglock.EnvHeld.
  export AILANG_RIG_LOCK_HELD=1
  # Lease token (M-RIG-GPU-ADMISSION-GATEWAY): the same file internal/riglock
  # mints (lease.go). The rig gateway admits long GPU work only with the live
  # token while the lock is held; removing the directory revokes it. 0640 so the
  # setgid "rig" group can read it.
  AILANG_RIG_LEASE=$(od -An -N16 -tx1 /dev/urandom 2>/dev/null | tr -d ' \n')
  ( umask 027; printf '%s\n' "$AILANG_RIG_LEASE" > "$RIG_LOCK_DIR/token" ) 2>/dev/null || true
  export AILANG_RIG_LEASE
  RIG_LOCK_MY_TOKEN="$AILANG_RIG_LEASE"
  RIG_LOCK_MY_PID="$$"
  trap 'rig_lock_release_owned' EXIT
  return 0
}

# rig_lock_release_owned — release the lock only if it is still OURS: the token in
# the directory is the one we minted (or, if no token was written, the holder pid
# is ours). The EXIT trap of every holder calls this; a script that needs its own
# EXIT trap must call it from there instead of removing the directory itself.
#
# Unconditional `rm -rf` was the bug (2026-11-30): a holder's eval-suite lent the
# GPU to a fine-tune, rig-watchdog then killed the waiting holder, and this trap
# deleted the lock the fine-tune now held. The fine-tune trained for hours with no
# lock while other jobs took the GPU beside it. After a lend the holder takes its
# lock back with the same token (riglock.restoreHold), so ownership survives it.
rig_lock_release_owned() {
  local cur="" hpid=""
  if [ -d "$RIG_LOCK_DIR" ]; then
    cur=$(head -1 "$RIG_LOCK_DIR/token" 2>/dev/null) || cur=""
    hpid=$(head -1 "$RIG_LOCK_DIR/holder" 2>/dev/null | cut -d' ' -f1) || hpid=""
    if [ -n "${RIG_LOCK_MY_TOKEN:-}" ] && [ -n "$cur" ]; then
      [ "$cur" = "$RIG_LOCK_MY_TOKEN" ] && rm -rf "$RIG_LOCK_DIR"
    elif [ -n "${RIG_LOCK_MY_PID:-}" ] && [ "$hpid" = "$RIG_LOCK_MY_PID" ]; then
      rm -rf "$RIG_LOCK_DIR"
    fi
  fi
  unset AILANG_RIG_LOCK_HELD
  export AILANG_RIG_LEASE=none
  return 0
}

# rig_time_minus HH:MM MINUTES — print HH:MM shifted MINUTES earlier, wrapping
# at midnight. Lets a caller express "the hour before the nightly starts" from
# the nightly's own start time, instead of hard-coding a second constant that
# then drifts when the schedule moves.
rig_time_minus() {
  local hhmm="$1" mins="$2" h m total
  h=${hhmm%%:*}; m=${hhmm##*:}
  # Strip a leading zero before arithmetic: bash reads 08 and 09 as invalid octal.
  total=$(( 10#$h * 60 + 10#$m - mins ))
  while [ "$total" -lt 0 ]; do total=$(( total + 1440 )); done
  total=$(( total % 1440 ))
  printf '%02d:%02d' $(( total / 60 )) $(( total % 60 ))
}

# rig_in_blackout START END  — true if the current HH:MM is within [START,END)
# (24h "HH:MM"). Used by the filler to avoid the nightly windows + model reloads.
rig_in_blackout() {
  local now start end
  now=$(date +%H%M); start=${1//:/}; end=${2//:/}
  if [ "$start" -le "$end" ]; then
    [ "$now" -ge "$start" ] && [ "$now" -lt "$end" ]
  else # window wraps midnight
    [ "$now" -ge "$start" ] || [ "$now" -lt "$end" ]
  fi
}
