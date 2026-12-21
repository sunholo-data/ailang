#!/usr/bin/env bash
# mission-control.sh — continuous outer-loop iterations for ONE mission (default: V1).
# PORTABLE (M-MISSION-PORTABILITY M1, 2026-07-21, attended): MISSION_PROFILE=<name>
# sources ~/.config/ailang/mission-<name>.env (MISSION_NAME/REPO/DOC/...). MISSION_NAME=v1
# (the default) keeps the LEGACY state paths + log name EXACTLY as before — bit-for-bit,
# no migration; any other name gets fully namespaced state so two missions never collide.
#
# Fires a headless controller session that runs the mission-control skill:
# observe mission state → pick top backlog item → route through the inner-loop
# skills (design-doc → sprint-plan → execute → evaluate) → record → retro.
# See design_docs/v1-mission.md for the charter and guardrails.
#
# Scheduled via launchd StartInterval every 2h (see the plist); the overlap
# guard below makes this effectively "back-to-back iterations, ≤2h idle gap".
# Iterations are cloud-model work: they NEVER take rig.lock (GPU mutex only —
# GPU-touching sprint steps take it per-step inside the session).
#
# MODEL SELECTION (fleet Phase A, 2026-07-14): ordered preference probing.
# MISSION_MODEL_PREFS (default "claude-opus-5-6,codex:gpt-6.3-astra"
# — Opus 5 first since 2026-07-27 (Mark); the 4.8 rung was dropped 2026-08-26 — OPUS-FIRST
# since 2026-07-16, Mark: Fable is reserved for high-cognition ROLES — design
# synthesis + evaluation, both bounded pinned sub-agents — never the long
# orchestration session, which burned the weekly Fable bucket at 2h cadence)
# is walked each iteration with a 1-token probe; first usable model wins. A
# quota-limited probe falls through to the next candidate; transient errors
# retry once. Fable last = emergency fallback only (a controller on Fable
# beats no controller). Semantics of the ordered list follow
# internal/ai/routing.go AIRoutingPolicy.Order (the third-vocabulary rule in
# m-mission-adaptive-multiprovider-routing); it lives in bash because the
# driver must select BEFORE any Go/claude process exists.
# Manual pins still win: MISSION_MODEL env (absolute) or
# ~/.ailang/state/mission-model ("<model> [expiry-epoch]", auto-expires).
#
# Transient Anthropic errors (Overloaded/dropped socket) are retried with backoff
# (TRANSIENT-RETRY block); deliberate watchdog kills are not.
# Kill switch: touch ~/.ailang/state/mission-control.disabled
# Portable to macOS bash 3.2. No GNU timeout on this rig → bash watchdog below.
set -uo pipefail

# MC_DRIVER_ROOT is the repo the DRIVER ships from; REPO is the repo the mission
# WORKS in. For v1/docs/motoko they are the same checkout. For a de-forked mission
# they are NOT: world runs this shared driver out of the ailang repo while its
# charter, log and worktrees live in ailang-world.
#
# Captured HERE, before the `cd`, because $0 is only reliably resolvable relative to
# the invoking directory and everything below runs from $REPO.
MC_DRIVER_ROOT=$(cd "$(dirname "$0")/../.." 2>/dev/null && pwd)
REPO="${MISSION_WORKDIR:-$MC_DRIVER_ROOT}"
cd "$REPO" || exit 1

# Slot clock. Read bare (no `$`) inside $(( )) by the RETRY HISTORY and SLOT VERDICT
# blocks, so a missing assignment is fatal under `set -u` — and it WAS missing from
# 10448bad5 (iter-315) until 2026-09-03: every v1/docs/motoko iteration died here
# after its work had landed, so no slot verdict was ever recorded and no SLOT NOTIFY
# ever fired. Set at script start, not at the attempt loop, so elapsed_s covers the
# whole slot including the pin sync and controller probes — the preamble that burned
# 240s of one v1 slot on opus probe timeouts is exactly what this number is for.
START_EPOCH=$(date +%s)

# launchd PATH is restricted; claude lives in ~/.local/bin, go tools in ~/go/bin.
# /usr/sbin APPENDED 2026-09-05. The v1 and docs plists set an EnvironmentVariables PATH
# that omits it, so `sysctl` was unreachable and _mc_uptime_secs could not read
# kern.boottime — the BOOT STAGGER shipped inert on those two missions the day it
# landed, logging "kern.boottime unreadable" every fire. Fixed HERE rather than in the
# plists: the driver then works whatever a plist sets, which is the property the
# prepend on this line already exists to give. motoko and world set no PATH key and
# inherit launchd's default, which is why world could read it and v1 could not.
export PATH="$HOME/go/bin:$HOME/.local/bin:$PATH:/usr/sbin:/sbin"

# --- MISSION PROFILE + STATE NAMESPACE (M1, 2026-07-21) ----------------------
[ -n "${MISSION_PROFILE:-}" ] && [ -f "$HOME/.config/ailang/mission-${MISSION_PROFILE}.env" ] \
  && . "$HOME/.config/ailang/mission-${MISSION_PROFILE}.env"
MISSION_NAME="${MISSION_NAME:-v1}"
MISSION_REPO="${MISSION_REPO:-sunholo-data/ailang}"
MISSION_DOC="${MISSION_DOC:-design_docs/v1-mission.md}"
export MISSION_NAME MISSION_REPO MISSION_DOC
# D6 rollback pin: always sourced for the RESOLVED mission name, so the documented
# `MISSION_PLANNER_MODEL=opus` rollback works for V1 (whose plist sets no MISSION_PROFILE).
# Convention: entries use ${VAR:-value} so a command-line env pin still wins (the AC fixtures
# depend on that). Double-source for World is idempotent.
[ -f "$HOME/.config/ailang/mission-${MISSION_NAME}.env" ] \
  && . "$HOME/.config/ailang/mission-${MISSION_NAME}.env"
STATE_DIR="$HOME/.ailang/state"
# --- DRIVER PIN STATE PATHS START ---
if [ "$MISSION_NAME" = "v1" ]; then
  # LEGACY paths — bit-for-bit compat with the live V1 loop (no migration).
  LOG=/tmp/ailang-mission-control.log
  KILL_SWITCH="$STATE_DIR/mission-control.disabled"
  PIDFILE="$STATE_DIR/mission-control.pid"
  OVERRIDE_FILE="$STATE_DIR/mission-model"
  LAST_MODEL_FILE="$STATE_DIR/mission-model-last"
  EXEC_ONCE_FILE="$STATE_DIR/mission-executor-model-once"
  # NAMESPACED, deliberately breaking the legacy-path rule above (iteration 282 found it).
  # Every OTHER mission uses mission-<name>-gh-issue; V1 alone read the fleet-shared bare
  # file, which holds a CLOSED thread (745) while mission-v1-gh-issue holds the live one
  # (852). Gate 0 reads Mark's directives from this issue, so a stale value silently
  # reports "0 directives" against a dead thread — the loop only ever saw real directives
  # because the controller distrusted the env and re-derived the namespaced path by hand.
  GH_ISSUE_FILE="$STATE_DIR/mission-v1-gh-issue"
  BLOCKED_FILE="$STATE_DIR/mission-control.blocked"
  PIN_DRIFT_FILE="$STATE_DIR/mission-control.pin-drift"
  PIN_AGE_FILE="$STATE_DIR/mission-control.pin-age"
  MSG_FROM="mission-control"
else
  LOG="/tmp/ailang-mission-${MISSION_NAME}.log"
  KILL_SWITCH="$STATE_DIR/mission-${MISSION_NAME}.disabled"
  PIDFILE="$STATE_DIR/mission-${MISSION_NAME}.pid"
  OVERRIDE_FILE="$STATE_DIR/mission-${MISSION_NAME}-model"
  LAST_MODEL_FILE="$STATE_DIR/mission-${MISSION_NAME}-model-last"
  EXEC_ONCE_FILE="$STATE_DIR/mission-${MISSION_NAME}-executor-model-once"
  GH_ISSUE_FILE="$STATE_DIR/mission-${MISSION_NAME}-gh-issue"
  BLOCKED_FILE="$STATE_DIR/mission-${MISSION_NAME}.blocked"
  PIN_DRIFT_FILE="$STATE_DIR/mission-${MISSION_NAME}.pin-drift"
  PIN_AGE_FILE="$STATE_DIR/mission-${MISSION_NAME}.pin-age"
  MSG_FROM="mission-${MISSION_NAME}"
fi
# --- DRIVER PIN STATE PATHS END ---
# -----------------------------------------------------------------------------
[ -f "$HOME/.config/ailang/secrets.env" ] && . "$HOME/.config/ailang/secrets.env"
# Defined HERE, before its first caller. It used to sit below the credential block, so
# both provenance lines resolved to macOS /usr/bin/log ("log: Unknown subcommand
# 'anthropic credential: ...'" in the launchd log) and never reached $LOG.
log() { echo "[$(date '+%F %H:%M:%S')] $*" | tee -a "$LOG"; }
# --- QUORUM ARTIFACT INIT START ---
if ! . "$MC_DRIVER_ROOT/tools/launchd/lib/quorum-artifacts.sh"; then
  log "ERROR: cannot source quorum artifact helper"; exit 2
fi
if ! mc_quorum_init; then
  log "ERROR: quorum artifact initialization failed"; exit 2
fi
log "quorum artifact directory: $MISSION_QUORUM_ARTIFACT_DIR"
# --- QUORUM ARTIFACT INIT END ---
# ANTHROPIC CREDENTIAL PROVENANCE — say which path is in play, once per fire.
#
# There are two, and they fail differently. CLAUDE_CODE_OAUTH_TOKEN (from
# `claude setup-token`, captured by tools/attended/set_claude_oauth_token.sh) is
# long-lived and is what anthropic_quota.go prefers. The fallback is the
# `Claude Code-credentials` keychain item, whose access token lives ~8 HOURS and
# which Claude Code refreshes IN MEMORY without writing back — so it goes stale
# while the app keeps working.
#
# That asymmetry cost three World iterations on 2026-09-22: inference was fine,
# only the quota READ failed, `--over` blocks an unreadable bucket by policy, and
# the driver called it "over daily ration" on a subscription at 12% consumed.
# Nothing in the log said which credential was in use, so the diagnosis started
# from the wrong end.
#
# CORRECTED AGAIN 2026-10-07: the keychain path is NOT survivable for inference. Its
# refresh token is shared with every other Claude session on the account, and a REMOTE
# session (no keychain access, so it refreshes ~/.claude/.credentials.json instead)
# rotates it away. The keychain copy then dies for good — "OAuth session expired and
# could not be refreshed" on every fire, 16 hours on 2026-10-07, while `claude` worked
# fine in the operator's shell. The loops need a credential no other session refreshes:
# a setup-token in CLAUDE_CODE_OAUTH_TOKEN. The 2026-09-26 objection (a setup-token is
# 403 at the usage endpoint and, preferred, broke the quota read) is gone: the quota
# reader now reads usage with the login credential first and the env token last.
if [ -n "${CLAUDE_CODE_OAUTH_TOKEN:-}" ]; then
  log "anthropic credential: CLAUDE_CODE_OAUTH_TOKEN (the loops' own token) for inference; the quota reader reads usage with the login credential first"
else
  log "anthropic credential: keychain login SHARED with every other session — a remote session's refresh can expire it; run tools/attended/set_claude_oauth_token.sh once to give the loops their own"
fi

# BILLING GUARD (2026-07-10): the mission MUST bill the Claude subscription,
# never API credits. secrets.env exports ANTHROPIC_API_KEY for other tools —
# strip it so claude's only auth paths are subscription ones (keychain OAuth,
# or CLAUDE_CODE_OAUTH_TOKEN if set). Subscription-or-nothing by construction.
# 2026-07-27 extension (same construction, codex lane): secrets.env also exports the
# METERED OPENAI_API_KEY — strip it so codex's only auth is the ChatGPT-subscription
# OAuth in ~/.codex/auth.json (auth_mode=chatgpt). Metered OpenAI runs happen outside
# mission iterations, deliberately.
unset ANTHROPIC_API_KEY ANTHROPIC_AUTH_TOKEN OPENAI_API_KEY


# _mc_notify TITLE BODY LABEL [CHANNELS] — report a degradation on the human channels.
# CHANNELS=messages skips the bookkeeping issue: routing changes (lane degraded, controller
# switch) reach the thread through the iteration digest's Routing line instead (Mark
# 2026-10-01: per-fire model up/downgrade comments were spam on the thread).
# Extracted from the lane-degradation block (564cc4640) when the driver-pin notice (#558) needed
# the identical shape: two near-identical emit blocks is how one of them silently rots.
# NOT fail-closed: aborting on a failed post would make GitHub/controlplane availability a hard
# dependency of every fire. A failed post is LOUD in the driver log instead — the one thing the
# silent-fallback class never was (Critical Principle 2).
# _mc_notice_title TITLE ISO8601 → the title stamped with the event's UTC DATE.
#
# `ailang messages send` REFUSES a title that already exists in the inbox
# (cmd/ailang/messages_send.go: InboxMessageExistsByTitle → os.Exit(1)), and an inbox
# message is never deleted — only read and acked. So a GENERIC recurring title collides
# FOREVER after its first send, and the rejection is rc=1, indistinguishable to this
# driver from a transport failure.
#
# Measured 2026-09-22: six world rows, the oldest from 2026-09-07, had been retried on
# every fire for fifteen days against a condition NO retry can clear — three attempts
# with backoff in _mc_notify, then once more per fire from the spool, ~16 fires a day.
# The cost was not the wasted sends: every recurring degradation notice after the first
# was invisible on the message plane for that whole period, while the driver log said
# "kept for the next fire", which reads as patience rather than as a wedged queue.
#
# Stamping the DATE (not the full timestamp) keeps dedupe working AS INTENDED — one
# notice per class, per mission, per day — instead of one per class for all time. A
# repeat within the same day is then a DELIBERATE suppression, which is what
# _mc_notice_suppressed reads it as.
_mc_notice_title() {
  printf '%s [%s]' "$1" "$(printf '%s' "$2" | cut -c1-10)"
}

# _mc_notice_suppressed → 0 when the last send was refused as a same-day duplicate.
# TERMINAL, and intended: the notice for this class and day is already in the inbox.
# Retrying is futile by construction, so the caller must count it delivered and must
# NOT spool it. Matched on the CLI's own wording; --force is deliberately not used,
# because the suppression is the behaviour we want once the title carries the date.
_mc_notice_suppressed() {
  case "${MC_BOUNDED_OUT:-}" in *"duplicate message exists"*) return 0 ;; esac
  return 1
}

# _mc_drain_notices — deliver notices spooled by a previous fire.
#
# _mc_notify's spool comment has always said "the next fire's preflight drains this",
# and NOTHING DID. Measured 2026-09-07: three spool files, the oldest from 2026-09-06
# 15:29, holding the notices for the largest degradation this fleet has had — written,
# never sent, and invisible except to someone reading the file. A promised delivery that
# does not exist is worse than no spool, because the log says the notice was preserved.
#
# A notice that still cannot be sent is KEPT, not dropped, so an outage costs a delay
# rather than the record.
_mc_drain_notices() {
  local spool tmp line ts title body sent=0 kept=0 deferred=0 drain_start remaining lineno=0 total=0 DRAIN_BUDGET rc=0
  spool="$STATE_DIR/mission-${MISSION_NAME}-notice-spool.tsv"
  [ -s "$spool" ] || return 0
  tmp="${spool}.draining.$$"
  mv "$spool" "$tmp" 2>/dev/null || return 0
  drain_start=$(date +%s)
  DRAIN_BUDGET="${MISSION_DRAIN_BUDGET:-90}"
  total=$(wc -l < "$tmp" | tr -d ' ')
  while IFS="$(printf '\t')" read -r ts title body; do
    lineno=$((lineno + 1))
    [ -z "${title:-}" ] && continue
    remaining=$(( DRAIN_BUDGET - ( $(date +%s) - drain_start ) ))
    if [ "$remaining" -le $(( NOTIFY_TIMEOUT + 2 )) ]; then
      sed -n "${lineno},\$p" "$tmp" >> "$spool"
      rm -f "$tmp"
      deferred=$(( total - sent - kept ))
      log "notice spool: deferred ${deferred} row(s), aggregate budget ${DRAIN_BUDGET}s exhausted"
      return 0
    fi
    # rc is captured from the send itself, NOT from a later test: _mc_notice_suppressed
    # runs between the send and the failure branch and would otherwise overwrite $?.
    _mc_bounded "$NOTIFY_TIMEOUT" env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT="${AILANG_MESSAGES_PROJECT:-ailang-multivac}" \
       ailang messages send controlplane "[spooled $ts] $body" --title "$(_mc_notice_title "$title" "$ts")" --from "$MSG_FROM"
    rc=$?
    if [ "$rc" -eq 0 ]; then
      sent=$((sent + 1))
    elif _mc_notice_suppressed; then
      # Already in the inbox for that class and day. Dropping the row is the only exit:
      # the duplicate cannot be cleared by waiting, so KEEPING it is how the queue wedged.
      sent=$((sent + 1))
      log "notice spool: [$ts] ${title} — already recorded for that day; dropped (not a failure)"
    else
      printf '%s\t%s\t%s\n' "$ts" "$title" "$body" >> "$spool"
      kept=$((kept + 1))
      # SAY WHY. _mc_bounded already captures the command's stdout+stderr in
      # MC_BOUNDED_OUT, and this branch used to throw it away and log a COUNT.
      # Measured 2026-09-21: three v1 rows, four world rows and one motoko row had
      # been reporting "still undeliverable" on every fire since 2026-09-07 —
      # fourteen days, ~16 fires a day — with the cause sitting in a variable nobody
      # printed. A retry loop that cannot say why it is retrying is not an
      # instrument, and "kept for the next fire" reads as patience rather than as a
      # stuck queue. rc=124 is the bounded-timeout code, 125 a mktemp failure.
      # TAIL, not head. `ailang` prints a ~470-char registry banner ("derived 14 inbox
      # agent(s) from the registry index: ...") BEFORE any error, so `cut -c1-300` showed
      # nothing but the banner on every failure — which is why the duplicate rejection
      # above sat unread for fifteen days behind a diagnostic added to prevent exactly that.
      log "notice spool: send FAILED rc=${rc} for [$ts] ${title} — $(printf '%s' "${MC_BOUNDED_OUT:-<no output captured>}" | tr '\n\t' '  ' | tail -c 300)"
    fi
  done < "$tmp"
  rm -f "$tmp"
  [ "$sent" -gt 0 ] && log "notice spool: delivered $sent notice(s) held from an earlier fire"
  [ "$kept" -gt 0 ] && log "notice spool: $kept notice(s) still undeliverable — kept for the next fire"
  return 0
}

_mc_notify() {
  local title="$1" body="$2" label="$3" channels="${4:-all}" _try rc=1 _rc=1 _ts
  # ONE timestamp for the whole call: it stamps the title (via _mc_notice_title) and, if
  # the send fails, the spool row — so a spooled retry re-derives the SAME title instead
  # of minting a new one per attempt and filling the inbox with near-duplicates.
  _ts="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
  # RETRY, briefly. Measured 2026-09-06: the lane-degradation notice for the fire that
  # dropped the whole fleet to pi lanes failed to send — and the same send succeeded by
  # hand minutes later, so it was a blip. The consequence was not a lost log line: it
  # was that the LARGEST degradation this fleet has had was invisible on the message
  # plane and a human found it by looking. A one-shot send on a transient channel is
  # how the silent-fallback class comes back wearing a warning.
  local _out=""
  for _try in 1 2 3; do
    # The canonical inbox is prod Firestore. WITHOUT these two the CLI falls back to
    # this machine's private SQLite and still exits 0 — so every degradation notice
    # this driver has ever sent under launchd landed somewhere nobody reads. Measured
    # 2026-09-07: the same send is `inbox_...` with them and `msg_...` (local) without.
    # Scoped to THIS command, never exported: AILANG_STORAGE must not move, or the
    # coordinator and observatory follow it to Firestore too (backend.go:83).
    # The D-60 paths stay bounded: a dangling send must be cut off at NOTIFY_TIMEOUT
    # instead of hanging the preflight or a retry. _mc_bounded forks a background subshell
    # (`( exec "$@" )`), so `env` carries the two store vars down to the child with the same
    # per-command scoping (never exported; AILANG_STORAGE untouched) while a `VAR=x` prefix
    # would make exec treat VAR=x as the command name.
    _mc_bounded "$NOTIFY_TIMEOUT" env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT="${AILANG_MESSAGES_PROJECT:-ailang-multivac}" \
      ailang messages send controlplane "$body" --title "$(_mc_notice_title "$title" "$_ts")" --from "$MSG_FROM"; _rc=$?; _out="$MC_BOUNDED_OUT"
    # G5 ARM B: a TIMED-OUT command produced no output, so MC_BOUNDED_OUT is empty and the
    # failure WARNING would degrade to `FAILED ... after 3 attempts:` with nothing after it —
    # the exact blindness _mc_notify's own comment exists to prevent. Synthesise the reason.
    # A cut-off command produced no output (rc=124), and so did a helper that could not
    # even start (rc=125, mktemp failure) — in BOTH cases an empty tail reproduces exactly
    # the blindness this diagnostic exists to prevent, so synthesise on emptiness, not on a
    # single rc value.
    [ "$_rc" -eq 124 ] && _out="timed out after ${NOTIFY_TIMEOUT}s (no output)"
    [ "$_rc" -ne 0 ] && [ -z "$_out" ] && _out="no output (rc=$_rc)"
    if [ "$_rc" -eq 0 ]; then rc=0; break; fi
    # A same-day duplicate is the inbox dedupe doing its job now that the title carries
    # the date: this class has already been reported today. DELIVERED, not failed —
    # without this the call would burn three attempts with backoff and then spool a row
    # the drain could never clear, which is precisely how the queue wedged for fifteen days.
    if _mc_notice_suppressed; then
      log "${label} notice already recorded for $(printf '%s' "$_ts" | cut -c1-10) — suppressed by the inbox dedupe, not retried"
      rc=0; break
    fi
    [ "$_try" -lt 3 ] && sleep $(( _try * 5 ))
  done
  if [ "$rc" -ne 0 ]; then
    # Keep the reason. "FAILED after 3 attempts" with the error discarded is the same
    # blindness that made an Anthropic rc=2 unexplainable for a whole day.
    log "WARNING: ${label} notice FAILED to send via ailang messages after 3 attempts: $(printf '%s' "$_out" | tail -c 300 | tr '\n' ' ')"
    # Spool it. The next fire's preflight drains this, so a notice survives a channel
    # outage instead of existing only in a log nobody is tailing.
    printf '%s\t%s\t%s\n' "$_ts" "$title" "$(printf '%s' "$body" | tr '\n' ' ')" \
      >> "$STATE_DIR/mission-${MISSION_NAME}-notice-spool.tsv" 2>/dev/null || true
  fi
  if [ "$channels" = messages ]; then
    :   # digest-carried (see the header): no issue comment by design
  elif [ -n "${MISSION_GH_ISSUE:-}" ]; then
    # GH is one-shot (not retried): bounding only caps the wall-clock; a hang or
    # failure still yields the loud WARNING below (non-aborting).
    _mc_bounded "$NOTIFY_TIMEOUT" gh issue comment "$MISSION_GH_ISSUE" --repo "$MISSION_REPO" --body "$body" \
      || log "WARNING: ${label} notice FAILED to post to issue #${MISSION_GH_ISSUE}"
  else
    log "WARNING: ${label} notice needed but MISSION_GH_ISSUE is unset — no issue notice possible"
  fi
}

# _mc_exit_notice LABEL TITLE MSG_BODY GH_BODY — one-shot, BOUNDED, NON-FATAL exit-path notice.
# The refusal, late-kill and rc-fail notices used to call `ailang messages send` and
# `gh issue comment` bare. Both are network calls, and a hang there wedged the exiting
# process: launchd does not start a second instance of a live job, so the mission's next
# fire was blocked too, and on the refusal path the blocked mission could not reach its own
# retry. Each channel gets ONE bounded shot (no retry, no spool): the next fire re-derives
# these conditions anyway. The send is store-scoped exactly as _mc_notify scopes it, because
# unscoped it lands in this machine's private SQLite inbox and exits 0 — delivered to nobody.
# A failure is LOUD in the driver log with its reason, and never aborts the exit.
_mc_exit_notice() {
  local label="$1" title="$2" mbody="$3" gbody="$4" _rc _out
  _mc_bounded "$NOTIFY_TIMEOUT" env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT="${AILANG_MESSAGES_PROJECT:-ailang-multivac}" \
    ailang messages send controlplane "$mbody" --title "$title" --from "$MSG_FROM"; _rc=$?
  if [ "$_rc" -ne 0 ]; then
    _out="$MC_BOUNDED_OUT"
    [ "$_rc" -eq 124 ] && _out="timed out after ${NOTIFY_TIMEOUT}s (no output)"
    [ -z "$_out" ] && _out="no output (rc=$_rc)"
    # A same-title repeat is refused by the inbox (titles are not date-stamped here, see the
    # follow-up in the sprint plan). That is the inbox saying it already has the notice, not a
    # channel failure, so it is logged as such rather than as a WARNING.
    if _mc_notice_suppressed; then
      log "${label} notice already in the inbox (duplicate title) — not re-sent"
    else
      log "WARNING: ${label} notice FAILED to send via ailang messages (rc=$_rc): $(printf '%s' "$_out" | tail -c 300 | tr '\n' ' ')"
    fi
  fi
  [ -n "${MISSION_GH_ISSUE:-}" ] || return 0   # silent when unset, as these sites always were
  _mc_bounded "$NOTIFY_TIMEOUT" gh issue comment "$MISSION_GH_ISSUE" --repo "$MISSION_REPO" --body "$gbody"; _rc=$?
  if [ "$_rc" -ne 0 ]; then
    _out="$MC_BOUNDED_OUT"; [ "$_rc" -eq 124 ] && _out="timed out after ${NOTIFY_TIMEOUT}s (no output)"
    [ -z "$_out" ] && _out="no output (rc=$_rc)"
    log "WARNING: ${label} notice FAILED to post to issue #${MISSION_GH_ISSUE} (rc=$_rc): $(printf '%s' "$_out" | tail -c 300 | tr '\n' ' ')"
  fi
  return 0
}

_mc_record_written_this_fire() {
  local file="$1" heading="$2" start_epoch="$3" dir=. match line git_rc
  local sha source_line blamed_line span extra at iso
  if ! match=$(grep -nxF -- "$heading" "$file" 2>/dev/null | tail -1) || [ -z "$match" ]; then
    printf '%s\n' 'mission-log record attribution failed: exact heading line unavailable'
    return 1
  fi
  line=${match%%:*}
  case "$file" in */*) dir=${file%/*}; dir=${dir:-/} ;; esac
  LC_ALL=C _mc_bounded 5 git --no-lazy-fetch -C "$dir" --no-pager blame --no-textconv \
    --ignore-revs-file '' --porcelain -L "$line,$line" -- "${file##*/}" || {
    git_rc=$?
    case "$MC_BOUNDED_OUT" in
      *'not a git repository'*|*'must be run in a work tree'*)
        printf '%s\n' 'mission-log record attribution failed: log is outside a Git work tree' ;;
      *) printf 'mission-log record attribution failed: git blame failed (rc=%s)\n' "$git_rc" ;;
    esac
    return 1 # record blame unavailable
  }
  if ! read -r sha source_line blamed_line span extra <<< "$MC_BOUNDED_OUT" ||
     ! [[ $sha =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ && $source_line =~ ^[0-9]+$ ]] ||
     [ "$blamed_line" != "$line" ] || [ "$span" != 1 ] || [ -n "$extra" ] ||
     [ "${MC_BOUNDED_OUT##*$'\n'}" != $'\t'"$heading" ]; then
    printf '%s\n' 'mission-log record attribution failed: invalid blame header or heading'
    return 1
  fi
  if ! at=$(printf '%s\n' "$MC_BOUNDED_OUT" | awk '
    $1 == "committer-time" { n++; if (NF == 2 && $2 ~ /^[0-9]+$/) stamp=$2 }
    END { if (n != 1 || stamp == "") exit 1; print stamp }
  '); then
    printf '%s\n' 'mission-log record attribution failed: missing or invalid committer-time'
    return 1
  fi
  if [[ $sha =~ ^0+$ ]]; then return 0; fi # uncommitted record
  if [ "$at" -ge "$start_epoch" ] 2>/dev/null; then return 0; fi # record age cutoff
  if ! [ "$at" -lt "$start_epoch" ] 2>/dev/null ||
     ! iso=$(date -ur "$at" '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null); then
    printf '%s\n' 'mission-log record attribution failed: unusable epoch'
    return 1
  fi
  printf 'last mission-log heading changed during the run but was committed before this fire started (%s at %s) — pulled from existing history\n' "${sha:0:7}" "$iso"
  return 1
}

# --- stall detection (see the stall watchdog below) -------------------------
# _mc_descendants PID → echoes PID and every descendant PID (one per line).
_mc_descendants() {
  local pid="$1"; echo "$pid"
  local kids k; kids=$(pgrep -P "$pid" 2>/dev/null)
  for k in $kids; do _mc_descendants "$k"; done
}
# _mc_kill_tree PID GRACE → TERM a snapshot, then KILL surviving members and
# descendants born during grace. Record process birth times so a reused PID is
# never signalled as though it still belonged to this tree.
_mc_kill_tree() {
  local root="$1" grace="$2" pid birth current stat i j seen=0
  local -a pids births
  case "$root" in ''|*[!0-9]*) return 1 ;; esac
  [ "$root" -gt 1 ] 2>/dev/null || return 1
  [ "$root" -ne "$$" ] && [ "$root" -ne "${BASHPID:-$$}" ] || return 1
  birth=$(ps -p "$root" -o lstart= 2>/dev/null) || return 1
  [ -n "$birth" ] || return 1
  for pid in $(_mc_descendants "$root"); do
    case "$pid" in ''|*[!0-9]*) continue ;; esac
    [ "$pid" -ne "$$" ] && [ "$pid" -ne "${BASHPID:-$$}" ] || continue
    current=$(ps -p "$pid" -o lstart= 2>/dev/null) || continue
    [ -n "$current" ] || continue
    pids[${#pids[@]}]="$pid"
    births[${#births[@]}]="$current"
  done
  [ "${#pids[@]}" -gt 0 ] || return 1
  for ((i=${#pids[@]}-1; i>=0; i--)); do
    current=$(ps -p "${pids[i]}" -o lstart= 2>/dev/null) || continue
    [ "$current" = "${births[i]}" ] && kill -TERM "${pids[i]}" 2>/dev/null || true
  done
  sleep "$grace"
  # Each surviving snapshot member is a fresh root: the original parent may
  # have exited and its children may already have been reparented.
  for ((i=0; i<${#pids[@]}; i++)); do
    current=$(ps -p "${pids[i]}" -o lstart= 2>/dev/null) || continue
    [ "$current" = "${births[i]}" ] || continue
    stat=$(ps -p "${pids[i]}" -o stat= 2>/dev/null) || continue
    case "$stat" in *Z*) continue ;; esac
    for pid in $(_mc_descendants "${pids[i]}"); do
      case "$pid" in ''|*[!0-9]*) continue ;; esac
      [ "$pid" -ne "$$" ] && [ "$pid" -ne "${BASHPID:-$$}" ] || continue
      seen=0
      for ((j=0; j<${#pids[@]}; j++)); do
        [ "${pids[j]}" = "$pid" ] && { seen=1; break; }
      done
      [ "$seen" -eq 0 ] || continue
      current=$(ps -p "$pid" -o lstart= 2>/dev/null) || continue
      [ -n "$current" ] || continue
      pids[${#pids[@]}]="$pid"
      births[${#births[@]}]="$current"
    done
  done
  for ((i=${#pids[@]}-1; i>=0; i--)); do
    current=$(ps -p "${pids[i]}" -o lstart= 2>/dev/null) || continue
    [ "$current" = "${births[i]}" ] || continue
    stat=$(ps -p "${pids[i]}" -o stat= 2>/dev/null) || continue
    case "$stat" in *Z*) continue ;; esac
    kill -KILL "${pids[i]}" 2>/dev/null || true
  done
}
# _mc_etime_secs "[[DD-]HH:]MM:SS" → seconds (macOS ps has no `etimes`).
_mc_etime_secs() {
  local t="${1// /}" dd=0 hh=0 mm=0 ss=0 rest nf
  [ -n "$t" ] || { echo 0; return; }
  case "$t" in *-*) dd=${t%%-*}; rest=${t#*-} ;; *) rest="$t" ;; esac
  nf=$(( $(printf '%s' "$rest" | tr -cd ':' | wc -c) + 1 ))
  if [ "$nf" -ge 3 ]; then hh=${rest%%:*}; rest=${rest#*:}; fi
  mm=${rest%%:*}; ss=${rest##*:}
  echo $(( 10#${dd:-0}*86400 + 10#${hh:-0}*3600 + 10#${mm:-0}*60 + 10#${ss:-0} ))
}
# _mc_progress_bytes → a byte counter that GROWS while the controller works,
# or non-zero rc when no such instrument exists for this provider.
#
# WHY THIS REPLACED THE CPU TEST (measured 2026-09-02). The old idleness arm was
# instantaneous `ps %cpu` summed over the tree, and the comment above it claimed
# "a session doing real work reads non-idle and is NOT flagged ... we miss late
# stalls, never kill live work". That claim is false, and it was the load-bearing
# one. Sampled against a LIVE v1 controller whose transcript was growing 15-45KB
# per 30s, the same expression read 0.10 / 0.30 / 0.80 / 1.40 — under the 2%
# floor on most samples, because an agent spends its wall-clock BLOCKED ON THE
# MODEL API, not on CPU. Cost of the false premise in one day: 4 V1 and 3 world
# iterations killed; the 21:13 kill landed on a session at Gate 5 that was
# committing its own iteration-321 record, which is why 321 has no record.
#
# The session transcript is the one signal the controller cannot forget to emit —
# the harness appends to it on every assistant message and every tool result. The
# heartbeat cannot be the primary arm: it is stamped by the AGENT at gate
# boundaries, and that same v1 slot reached Gate 5 having stamped only `gate-0`,
# so a heartbeat-only test reads "dead" on a session writing its own record.
# _mc_pi_session_exists ID → true when pi has already saved session ID for $REPO. pi files
# a session as <sessions>/--<cwd slug>--/<timestamp>_<id>.jsonl (same slug rule as
# _mc_progress_bytes below). Gates the RESUME prompt: an attempt that reaches pi for the
# first time (a re-walk from a claude rung) must get the full prompt, not "continue".
_mc_pi_session_exists() {
  local slug="${REPO#/}"; slug=$(printf '%s' "$slug" | tr '/\\:' '---')
  ls "${PI_CODING_AGENT_DIR:-$HOME/.pi/agent}/sessions/--${slug}--/"*_"$1".jsonl >/dev/null 2>&1
}

# WHY THE TRANSCRIPT ARM KEYS ON THE SESSION ID (fleet iteration 55, ticket
# stall:watchdog:foreground-agent-and-wrong-transcript). The projects directory is
# shared by every claude session with the same cwd, so "newest *.jsonl" measured
# whichever session was touched last: World iter-297 was killed reading
# prog=318821268, a 318 MB file from another session, while its own was ~1 MB.
# The driver now launches claude with --session-id, and claude names the file
# with that id verbatim (case kept) under a slug of the PHYSICAL cwd (/tmp is
# /private/tmp), so it is found by id across project dirs, not by a $PWD slug.
# A foreground Agent-tool sub-agent writes <id>/subagents/agent-*.jsonl while
# the parent transcript stays flat for the whole run (World iters 296 and 297
# were killed mid-judge), so those count too. pi keys on MC_PI_SESSION_ID.
_mc_progress_bytes() {
  local dir f total=0 got=0 sz
  case "${CONTROLLER_PROVIDER:-claude}" in
    claude)
      # Without an id, even an existing LOG cannot safely arm the early kill.
      [ -n "${MC_CLAUDE_SESSION_ID:-}" ] || return 1
      for f in "$HOME"/.claude/projects/*/"$MC_CLAUDE_SESSION_ID".jsonl \
               "$HOME"/.claude/projects/*/"$MC_CLAUDE_SESSION_ID"/subagents/*.jsonl; do
        [ -f "$f" ] || continue
        sz=$(wc -c < "$f" 2>/dev/null | tr -d ' ')
        total=$((total + ${sz:-0})); got=1
      done
      ;;
    pi)
      # `pi -p` BUFFERS to the end exactly like `claude -p`, so the driver log below
      # never moves while a pi controller works — the comment that used to sit here
      # said pi streams into it, and that premise let the watchdog kill 5 of 7 pi
      # World iterations 2026-09-21..24. pi saves a session anyway, appended per
      # message, under <agent dir>/sessions/--<cwd minus leading /, [/\:] -> ->--/
      # (pi's own safePath rule; unlike claude's slug, dots are KEPT).
      local slug="${PWD#/}"; slug=$(printf '%s' "$slug" | tr '/\\:' '---')
      dir="${PI_CODING_AGENT_DIR:-$HOME/.pi/agent}/sessions/--${slug}--"
      if [ -n "${MC_PI_SESSION_ID:-}" ]; then
        for f in "$dir"/*_"$MC_PI_SESSION_ID".jsonl; do
          [ -f "$f" ] || continue
          sz=$(wc -c < "$f" 2>/dev/null | tr -d ' ')
          total=$((total + ${sz:-0})); got=1
        done
      fi
      ;;
  esac
  # The driver log is a second arm, and the only one for codex, which streams
  # into it. claude and pi both buffer `-p` output to the end, which is exactly
  # why they need the transcripts above.
  if [ -n "${LOG:-}" ] && [ -f "$LOG" ]; then
    sz=$(wc -c < "$LOG" 2>/dev/null | tr -d ' ')
    total=$((total + ${sz:-0})); got=1
  fi
  [ "$got" -eq 1 ] || return 1
  echo "$total"
}
# _mc_tree_write_bytes PIDS → total size of the regular files the tree holds open
# for WRITING, or non-zero rc when there are none (or no lsof).
#
# The controller's own transcript goes flat the moment it blocks on a tool call,
# and a sprint executor is one long tool call. Measured 2026-09-24: the World
# controller spent 36 minutes in `mission_pi_run.sh` while the executor it was
# waiting on streamed 2.6MB into /tmp/pi_exec_iter182_m123.ndjson and finished
# M1-M3 at 08:43 — 24 minutes AFTER the watchdog killed its parent at 08:19 for
# "no progress". A child streaming into a file it holds open is progress
# whatever the provider, and the fd is visible without knowing anything about
# how the child was launched. Files opened and closed per append (transcripts)
# are invisible here, which is why this is an extra arm, not a replacement.
_mc_tree_write_bytes() {
  local csv files f sz total=0 got=0
  csv=$(printf '%s\n' $1 | paste -sd, -)
  [ -n "$csv" ] || return 1
  command -v lsof >/dev/null 2>&1 || return 1
  files=$(lsof -nP -a -p "$csv" -F atn 2>/dev/null | awk '
    /^f/ { a=""; t="" }
    /^a/ { a=substr($0,2) }
    /^t/ { t=substr($0,2) }
    /^n/ { if ((a=="w" || a=="u") && t=="REG") print substr($0,2) }' | sort -u)
  [ -n "$files" ] || return 1
  while IFS= read -r f; do
    [ -f "$f" ] || continue
    sz=$(wc -c < "$f" 2>/dev/null | tr -d ' ')
    total=$((total + ${sz:-0})); got=1
  done <<EOF_FILES
$files
EOF_FILES
  [ "$got" -eq 1 ] || return 1
  echo "$total"
}
# Read one bounded process-tree snapshot. The root's own CPU is excluded, but
# its reaped-child CPU is included so a short-lived direct child is not lost.
# Summing each live descendant's own + reaped-child CPU counts each CPU tick
# once: when a child exits, its contribution transfers to its parent's child
# counter. lstart guards a PID reused between the two watchdog samples.
_mc_rusage_read() { python3 "$MC_DRIVER_ROOT/tools/launchd/lib/proc_rusage.py" "$@"; }
_mc_rusage_snapshot() {
  local root="$1" pids="$2" p birth output own child total=0 seen=0 root_seen=0
  local args=()
  [ -n "$MC_DRIVER_ROOT" ] && [ -f "$MC_DRIVER_ROOT/tools/launchd/lib/proc_rusage.py" ] || return 1
  command -v python3 >/dev/null 2>&1 || return 1
  for p in $pids; do args+=("$p"); done
  [ "${#args[@]}" -gt 1 ] || return 1
  output=$(_mc_rusage_read "${args[@]}") || return 1
  _MC_RUSAGE_SNAPSHOT=""
  while IFS=$'\t' read -r p own child; do
    seen=$((seen + 1))
    # A non-root PID may exit between descendant enumeration and rusage/ps.
    # Skip that entry; a live parent's child counter can still account for it.
    # The root is the stable identity anchoring the sample, so losing it fails open.
    if [ "$own" = NA ] && [ "$child" = NA ] && [ "$p" != "$root" ]; then
      continue
    fi
    case "$p:$own:$child" in *[!0-9:]*|::*) return 1 ;; esac
    [ -n "$p" ] && [ -n "$own" ] && [ -n "$child" ] || return 1
    birth=$(ps -o lstart= -p "$p" 2>/dev/null) || birth=""
    if [ -z "$birth" ]; then
      [ "$p" = "$root" ] && return 1
      continue
    fi
    if [ "$p" != "$root" ]; then total=$((total + own + child)); fi
    if [ "$p" = "$root" ]; then total=$((total + child)); root_seen=1; fi
    _MC_RUSAGE_SNAPSHOT="${_MC_RUSAGE_SNAPSHOT}${p}|${birth}"$'\n'
  done <<EOF_RUSAGE
$output
EOF_RUSAGE
  [ "$seen" -eq "${#args[@]}" ] || return 1
  [ "$root_seen" -eq 1 ] || return 1
  _MC_RUSAGE_TOTAL="$total"
}

# _mc_stalled PID → true only when the progress arms agree, sample over sample,
# that the tree has made no progress: a descendant alive ≥ STALL_CHILD_AGE,
# unchanged transcript/open-file bytes and heartbeat, descendant rusage growth
# below 10 CPU-s, and instantaneous tree CPU under STALL_CPU_PCT.
# Any one arm showing movement resets the caller's hit counter, so live work is
# never killed — and unlike the CPU-only predecessor, that is now a property the
# suite can kill a mutant on rather than a claim in a comment.
#
# Fails OPEN: with no progress instrument we cannot tell a wedge from live work,
# so we refuse to guess and say so in the log; HARD_TIMEOUT still bounds the slot.
_mc_stalled() {
  local root="$1" pids p secs cpu long=0 prog hb rusage_total rusage_snapshot old_birth new_birth
  pids=$(_mc_descendants "$root")
  for p in $pids; do
    [ "$p" = "$root" ] && continue
    secs=$(_mc_etime_secs "$(ps -o etime= -p "$p" 2>/dev/null)")
    [ "${secs:-0}" -ge "${STALL_CHILD_AGE:-2400}" ] && { long=1; break; }
  done
  [ "$long" -eq 1 ] || { _MC_STALL_WHY="no-long-child"; return 1; }

  if ! prog=$(_mc_progress_bytes); then
    if [ "${_MC_STALL_NOPROG_LOGGED:-0}" != "1" ]; then
      log "WARNING: stall watchdog has NO progress instrument (provider=${CONTROLLER_PROVIDER:-claude} pwd=$PWD) — early kill DISABLED for this attempt; HARD_TIMEOUT still applies"
      _MC_STALL_NOPROG_LOGGED=1
    fi
    _MC_STALL_WHY="no-progress-instrument"
    return 1
  fi
  # Fold in the tree's open-for-write files (see _mc_tree_write_bytes): a child
  # streaming its output is progress even while the controller's transcript is flat.
  local tw; tw=$(_mc_tree_write_bytes "$pids") && prog="${prog}+w${tw}"
  hb=$(wc -c < "${_mc_heartbeat:-${AILANG_STATE_DIR:-$HOME/.ailang/state}/mission-${MISSION_NAME:-none}-heartbeat}" 2>/dev/null | tr -d ' '); hb="${hb:-0}"

  if ! _mc_rusage_snapshot "$root" "$pids"; then
    _MC_STALL_WHY="rusage-unavailable"
    log "WARNING: stall watchdog descendant rusage unavailable; early kill DISABLED for this sample"
    unset _MC_RUSAGE_PREV _MC_RUSAGE_IDENT_PREV
    return 1
  fi
  rusage_total="$_MC_RUSAGE_TOTAL"; rusage_snapshot="$_MC_RUSAGE_SNAPSHOT"
  # A reused controller or descendant PID invalidates this pair of samples.
  # New and vanished PIDs are ordinary child churn; cumulative parent counters
  # retain their CPU in the tree total.
  if [ -n "${_MC_RUSAGE_IDENT_PREV:-}" ]; then
    while IFS='|' read -r p new_birth; do
      [ -n "$p" ] || continue
      old_birth=$(printf '%s\n' "$_MC_RUSAGE_IDENT_PREV" | awk -F '|' -v pid="$p" '$1==pid {print $2; exit}')
      if [ -n "$old_birth" ] && [ "$old_birth" != "$new_birth" ]; then
        _MC_RUSAGE_PREV="$rusage_total"; _MC_RUSAGE_IDENT_PREV="$rusage_snapshot"
        _MC_STALL_WHY="rusage-pid-reuse:$p"; return 1
      fi
    done <<EOF_IDENT
$rusage_snapshot
EOF_IDENT
  fi

  # A first sample can prove nothing — seed the baseline and report live.
  if [ -z "${_MC_PROG_PREV:-}" ]; then
    _MC_PROG_PREV="$prog"; _MC_HB_PREV="$hb"
    _MC_RUSAGE_PREV="$rusage_total"; _MC_RUSAGE_IDENT_PREV="$rusage_snapshot"
    _MC_STALL_WHY="seeding"; return 1
  fi
  if [ "$prog" != "$_MC_PROG_PREV" ] || [ "$hb" != "${_MC_HB_PREV:-}" ]; then
    _MC_STALL_WHY="progress prog=${_MC_PROG_PREV}->${prog} hb=${_MC_HB_PREV:-}->${hb}"
    _MC_PROG_PREV="$prog"; _MC_HB_PREV="$hb"
    _MC_RUSAGE_PREV="$rusage_total"; _MC_RUSAGE_IDENT_PREV="$rusage_snapshot"
    return 1
  fi
  if [ -z "${_MC_RUSAGE_PREV:-}" ]; then
    _MC_RUSAGE_PREV="$rusage_total"; _MC_RUSAGE_IDENT_PREV="$rusage_snapshot"
    _MC_STALL_WHY="rusage-seeding"; return 1
  fi
  if [ "$rusage_total" -lt "$_MC_RUSAGE_PREV" ]; then
    _MC_RUSAGE_PREV="$rusage_total"; _MC_RUSAGE_IDENT_PREV="$rusage_snapshot"
    _MC_STALL_WHY="rusage-regressed"; return 1
  fi
  if [ "$((rusage_total - _MC_RUSAGE_PREV))" -ge 1000 ]; then
    _MC_STALL_WHY="descendant-cpu=${_MC_RUSAGE_PREV}->${rusage_total}cs"
    _MC_RUSAGE_PREV="$rusage_total"; _MC_RUSAGE_IDENT_PREV="$rusage_snapshot"
    return 1
  fi
  _MC_RUSAGE_PREV="$rusage_total"; _MC_RUSAGE_IDENT_PREV="$rusage_snapshot"
  cpu=$(ps -o %cpu= -p "$(echo $pids | tr ' ' ',')" 2>/dev/null | awk '{s+=$1} END{printf "%d", s+0}')
  [ "${cpu:-0}" -lt "${STALL_CPU_PCT:-2}" ] || { _MC_STALL_WHY="cpu=$cpu"; return 1; }
  _MC_STALL_WHY="flat prog=$prog hb=$hb cpu=$cpu"
  return 0
}

# --- boot stagger + memory gate (2026-09-05, attended) -----------------------
# WHY. Every mission plist carries RunAtLoad=true — deliberately: it is what
# restores the cadence after a reboot (the 18h outage of 2026-07-20). The cost is
# that a boot or GUI login fires ALL FOUR missions within seconds of each other.
# The motoko plist already recorded this shape on 2026-08-17 (world 20:55:45, v1
# 20:55:49, motoko 20:55:50) and fixed the STEADY-STATE half with non-harmonic
# StartIntervals (5400/14400/21600/46800). The boot half was never fixed, and on
# 2026-09-05 13:01 all four fired together again, 33 `claude` processes inside ten
# minutes.
#
# That matters because the rig ran out of memory three times in two days —
# JetsamEvent 09-04 05:08, 09-05 08:29, 09-05 09:23 — each at ~60 MB free, 46 GB
# wired and a compressor holding 131 GB of logical pages. ollama was NOT the
# growth term: its physical footprint was 25.77 GB at all three events, identical
# to two decimals, because OLLAMA_GPU_OVERHEAD/OLLAMA_CONTEXT_LENGTH now hold it
# (it peaked at 90.39 GiB before that fix). The largest identifiable population
# was ours: 22 concurrent Claude Code processes, 12.7 CPU-hours accumulated.
# Nothing bounded the fleet — AILANG_EVAL_MAX_RSS bounds only generated code
# under eval, never the agent processes themselves.
#
# Two mechanisms, deliberately separate:
#   * the stagger acts ONLY inside the post-boot window, so it cannot perturb the
#     tuned non-harmonic phase in steady state;
#   * the gate acts on EVERY fire, because a stampede is not the only way to fill
#     128 GB.

# _mc_uptime_secs — seconds since boot, or rc=1 where kern.boottime is absent.
#
# kern.boottime prints `{ sec = 1788604844, usec = 123456 } Fri Sep  5 13:00:44 2026`.
# The obvious `sed 's/.*sec *= *\([0-9]*\).*/\1/'` captures **usec**, not sec —
# `.*` is greedy, so it runs past `sec` to the `sec` inside `usec`. Written that
# way first here on 2026-09-05 and caught only because the live value read
# 1788394233s of uptime. Splitting on the separator cannot make that mistake:
# field 2 is whatever followed the FIRST `sec =`.
_mc_uptime_secs() {
  local b now
  b=$(sysctl -n kern.boottime 2>/dev/null | awk -F'sec *= *' 'NF>1 {printf "%d", $2+0; exit}')
  [ -n "$b" ] && [ "$b" -gt 0 ] 2>/dev/null || return 1
  now=$(date +%s)
  echo $(( now - b ))
}

# _mc_boot_offset NAME — seconds this mission waits out of a boot stampede.
# Spacing is 7 minutes, which is longer than a controller's probe+startup
# preamble (the v1 slot that burned 240s on opus probes is the worst measured),
# so each mission's spawn burst has finished before the next one begins. v1 is 0
# because it has the shortest interval (90m) and the deepest ladder — it is the
# loop we least want to delay. Unknown missions get 0: a new mission must be
# added here deliberately, and defaulting it into someone else's slot would be
# worse than leaving it at boot.
_mc_boot_offset() {
  case "${1:-}" in
    v1)     echo 0    ;;
    world)  echo 420  ;;
    docs)   echo 840  ;;
    motoko) echo 1260 ;;
    fleet)  echo 1680 ;;
    stapledon) echo 2100 ;;
    triage) echo 2520 ;;
    *)      echo 0    ;;
  esac
}

# _mc_mem_snapshot — echo "AVAIL_MB COMPRESSED_MB", rc=1 if vm_stat cannot answer.
#
# AVAIL = free + inactive + speculative + purgeable. NOT `free` alone: at the
# 09-05 09:23 event free was 4030 pages (66 MB) while inactive held 506169
# (7.7 GB) that the pager could still reclaim, so a free-only threshold would
# have to sit absurdly low to avoid firing constantly. Measured separation with
# this expression: ~7.8 GB at each of the three OOM events, ~104 GB on a healthy
# idle box — two orders of magnitude apart, so the threshold is not delicate.
#
# The compressor arm is the second signal, for the case where `inactive` still
# looks healthy but the machine is already paging hard: 66 GB compressed (holding
# 131 GB) at every event, 0 on a fresh boot.
#
# NOT memoryPressure: the kernel's own flag read `false` throughout the 09-03
# panic. .claude/rules/local-models.md carries that trap.
_mc_mem_snapshot() {
  command -v vm_stat >/dev/null 2>&1 || return 1
  vm_stat 2>/dev/null | awk '
    /page size of/ { for (i=1; i<=NF; i++) if ($i == "of") { ps=$(i+1); break } }
    /^Pages free:/                    { free=$3 }
    /^Pages inactive:/                { inact=$3 }
    /^Pages speculative:/             { spec=$3 }
    /^Pages purgeable:/               { purge=$3 }
    /^Pages occupied by compressor:/  { comp=$5 }
    END {
      if (ps == "" || free == "") exit 1
      gsub(/\./, "", free); gsub(/\./, "", inact); gsub(/\./, "", spec)
      gsub(/\./, "", purge); gsub(/\./, "", comp)
      printf "%d %d\n", (free+inact+spec+purge) * ps / 1048576, comp * ps / 1048576
    }'
}

# _mc_mem_ok AVAIL_MB COMPRESSED_MB — 0 = there is room to start an iteration.
# Thresholds are STARTING VALUES, not measured ones: nobody has profiled an
# iteration's peak footprint. They are chosen to sit far from both observed
# states (refuse at 7.8 GB avail / 66 GB compressed, pass at 104 GB / 0) and are
# logged with the live numbers on every fire so the log tells us the real values.
_mc_mem_ok() {
  [ "${1:-0}" -ge "${MEM_MIN_AVAIL_MB:-16384}" ] || return 1
  [ "${2:-0}" -le "${MEM_MAX_COMP_MB:-49152}" ]  || return 1
  return 0
}

# ----------------------------------------------------------------------------

# --- model selection (fleet Phase A) -----------------------------------------
# claude-opus-4-8 REMOVED 2026-08-26 (Mark, attended). The ladder keeps a
# same-provider step (fable) and then crosses providers via CONTROLLER_FALLBACK
# below, so dropping the middle Anthropic rung costs no cross-provider coverage.
# ASTRA AHEAD OF FABLE (Mark, attended 2026-09-05). Order is the point: opus stays
# the first choice, astra is tried BEFORE fable, and fable remains directly behind
# it as the fallback. Additive — nothing is removed and opus is not displaced.
# Requires the provider dispatch in select_model step 3; before that change this
# list was Anthropic-only and a codex entry here would have been sent to the
# claude CLI probe and failed every fire.
# ⚠️ ASTRA REMOVED FROM THE CONTROLLER LADDER 2026-09-06 (Mark, attended, on measurement).
# This SUPERSEDES the 2026-09-05 ruling that put astra ahead of each fable instance — that
# ruling was made before we had usage data, and the data changed it.
#
# MEASURED: on 2026-09-05 astra was 60% of all codex spend and the weekly bucket emptied in
# a day. Four astra CONTROLLER fires overnight cost 2,121,499 tokens (v1: 511,180 + 527,910
# + 399,933; world: 682,476). The cause is structural, not a bad model: a controller drives
# the WHOLE iteration, so the fixed context prefix is re-sent on every turn — ~63k tokens of
# this skill x ~50 turns is ~3.1M input tokens before it reads anything. A reasoning-heavy
# model takes the most turns, so it pays that prefix the most times.
#
# The controller does NOT author: it delegates designer/planner/executor/evaluator and spends
# its own turns on orchestration, git and verification. Two gates need real judgement (Gate 2's
# reality-check, and adjudicating evaluator/quorum findings); five are plumbing. Sol is the
# right tier for that mix and has months of track record in this fleet.
#
# ASTRA IS UNCHANGED AS DESIGNER — that role is BOUNDED to one run per iteration by the Fable
# diet, which is exactly why it never showed up in the burn.
# ⚠️ ORDER RESTORED 2026-09-06 (Mark: "I didn't want the preferences reordered").
# I had reordered this to opus -> fable -> sol on the premise that Anthropic refills far
# more often than codex. That premise was FALSE — Claude has a weekly cap too — and the
# replacement premise (Claude is $200/mo vs codex $100) is true but does not apply, because
# the case it optimises for does not occur:
#
#   ANTHROPIC'S LIMIT IS ACCOUNT-WIDE, NOT PER-MODEL. The 2026-08-16 drought recorded
#   `claude-opus-5`/`claude-opus-4-8`/`claude-fable-5` ALL quota-limited, 45 refusals each.
#   Today opus-5 and fable-5-1 failed 24 seconds apart. So "opus spent but fable healthy" —
#   the only window the reorder changes — is not a state this account reaches.
#
# The reorder was therefore a no-op that cost one extra failed probe (~20s) on every
# fall-through. Restored. Recorded rather than quietly reverted, because the lesson is the
# reusable part: I changed live routing on an unverified premise, and the verification was
# sitting in our own mission log.
# MODEL UPGRADE 2026-09-22 (attended): claude-opus-5 -> claude-opus-5-5, and every
# codex:gpt-5.6-sol rung -> codex:gpt-6-sol. Both are straight upgrades within the same
# lane and the same subscription — nothing is displaced and no rung is added or removed.
#
#   Opus 5.5 is CHEAPER than Opus 5 at identical capability: $4/$20 per M vs $5/$25, and
#   cache reads $0.20/M vs $0.50/M (0.05x input, not the usual 0.1x). Same 1M context,
#   same 128K output ceiling, same tokenizer. Verified on the SUBSCRIPTION lane
#   (`claude -p --model claude-opus-5-5`, ANTHROPIC_API_KEY stripped) rc=0 with
#   modelUsage key claude-opus-5-5; negative control claude-opus-9-zzz rc=1
#   "unrecognized_model". One behaviour change to know: Opus 5.5 thinking CANNOT be
#   disabled ({type:"disabled"} is a 400 at every effort level, where Opus 5 allowed it
#   <= high) — harmless here, since only evals restrict thinking.
#
#   gpt-6-sol is the GPT-6 generation's mid tier at $2/$10 per M, and it REPLACES a row
#   whose thinking was never verified: gpt5-6-sol still carries default_thinking
#   "unknown", while gpt6-sol is probed (reasoning_tokens=87 of 161). REQUIRES
#   codex-cli >= 0.155.1 — on 0.154.0 `codex exec --model gpt-6-sol` returns 400, which
#   reads as model unavailability and is not. This rig is on 0.155.1 (checked 2026-09-22);
#   a box on 0.154.0 sees a dead lane, so the CLI version is a fleet precondition.
#
# READ THE DIGIT AFTER "gpt". gpt-5.6-sol and gpt-6-sol are different generations, tiers
# and prices, and so are gpt-5.6-luna and gpt-6-luna. Every site below was changed
# individually and asserted by name — a global replace across this file would silently
# cross-wire the fleet onto the wrong model at the wrong price.
# TIER ORDER REPAIRED 2026-09-22 (Mark, attended). Two defects, both introduced by
# accretion rather than by any single decision:
#
#   (a) claude-fable-5-1 sat LAST in an ordered preference list at $10/$50 per 1M —
#       2.5x the price of claude-opus-5-5 at the HEAD. A degrade chain whose last rung
#       is its most expensive model is not degrading. It also bought almost nothing:
#       this file's own 2026-08-16 measurement records opus/fable/opus-4-8 ALL
#       quota-limited together, because ANTHROPIC'S LIMIT IS ACCOUNT-WIDE, NOT
#       PER-MODEL — so "opus spent but fable healthy" is not a state this account
#       reaches, and the rung mostly cost one extra ~20s probe per fall-through.
#       Dropped. It also restores Mark's 2026-07-16 rule that Fable is reserved for
#       high-cognition ROLES (design), which is where it still is: the designer slot
#       held it until today and astra keeps that class in the rotation.
#
#   (b) codex:gpt-6-sol appeared TWICE — here and as CONTROLLER_FALLBACK's first rung.
#       A rung that just failed its probe fails again a moment later, so the duplicate
#       was a guaranteed wasted probe on every fall-through. Removed from the fallback,
#       kept here where it is reached first.
#
# The chain is now monotonically cheaper AND one bucket per rung, which is the property
# that matters when buckets dry out independently:
#
#   claude-opus-5-5 ($4/$20, anthropic) -> codex:gpt-6-sol ($2/$10, codex subscription)
#     -> pi:ollama/glm-5.3:cloud (flat-rate) -> pi:openrouter/z-ai/glm-5.3 (metered)
#
# Deliberately NOT added: a second Anthropic rung between opus and sol. Extra rungs in a
# bucket that is already dry add probes, not availability — which is the (a) defect again.
# RETIERED 2026-09-30 (Mark, attended: "switch over to 6.1 … we are swapping astra for sol 6.1
# as well"): every codex:gpt-6-sol AND codex:gpt-6-astra default -> codex:gpt-6.1-sol.
# Needs codex-cli >= 0.159.2 (earlier builds, and the model list before 2026-09-30 09:05Z,
# reject it as "not supported when using Codex with a ChatGPT account"). Probed rc=0 on the
# subscription lane 2026-09-30. List price $2/$10 per 1M, same as 6.0 Sol, 1/5 of Astra.
# UPGRADE 2026-11-17 (Mark, attended: "upgrade our defaults to these"): every codex:gpt-6.1-sol
# default -> codex:gpt-6.2-sol. Same $2/$10 list. Needs codex-cli >= 0.169.0 — 0.159.2 400s
# gpt-6.2-sol on the ChatGPT account exactly like a nonexistent model (probed 2026-11-17).
# UPGRADE 2026-12-21 (Mark, attended: "migrate to 5.6 in our mission loops"): every live
# claude-opus-5-5 / claude-sonnet-5-5 pin -> 5.6. Same prices, same lanes, no rung added or
# removed; both probed rc=0 on the subscription lane with modelUsage naming the exact id. The
# bare opus/sonnet aliases already ran 5.6 on CLI 2.1.354.
PREFS="${MISSION_MODEL_PREFS:-claude-opus-5-6,codex:gpt-6.3-astra,agy:gemini-4-neon-high}"
# CONTROLLER_FALLBACK is an ordered COMMA CHAIN walked left to right (Mark, attended
# 2026-08-31: "a longer chain of redundancies after codex", explicitly NOT a new default —
# codex keeps its rung; the pi rungs exist so a simultaneous Anthropic+codex dry-out no
# longer refuses the fire outright, which the 08-29..31 weekend did to motoko and docs).
# Rung order mirrors the role chains' philosophy: flat-rate Ollama Cloud first, then the
# same-weights OpenRouter metered twin, so the last rungs change the BILL, not the model.
# Both GLM rungs probed rc=0 on 2026-08-31 (full glm-5.3, not the -flash variant).
# Known residual, deliberately unsolved here: a codex 1-token probe cannot see a spent
# bucket (reference measured 2026-07; the weekend's motoko rc=1s), so the codex rung can
# still pass its probe and die mid-run — the chain below it is the mitigation, not a fix.
# ASTRA ADDED TO THE CHAIN, BEHIND SOL (Mark, attended 2026-09-05). Purely
# ADDITIVE: sol keeps the rung it has always held and nothing is displaced —
# astra is a new rung between sol and the GLM lanes, reached only when BOTH
# Anthropic models AND sol have failed their probes. It costs no more dollars
# than the rung above it: `codex exec --model gpt-6-astra` with OPENAI_API_KEY
# stripped (the state a fire runs in, L110) returns rc=0 and prints
# `model: gpt-6-astra`, so it bills the same ChatGPT subscription as sol.
# Discriminating negative control: a nonexistent model 400s with "not supported
# when using Codex with a ChatGPT account".
# This chain is safe to extend with a `codex:*` entry — unlike the per-role
# chains below — because the controller selector probes EVERY entry it walks
# (_mc_probe_codex per codex:* rung), rather than handing off to a later loop.
# OPENROUTER GLM RUNG RETIRED (Mark, attended 2026-10-07, option B). A controller drives the
# whole iteration and re-sends its context every turn, which a metered bucket cannot carry:
# stapledon's 2026-10-07 GLM controller fire ran 280 turns / 47.9M cache-read tokens (~$15 at
# list) against a $2.33/day OpenRouter ration. Six other fires on this rung died on HTTP 402
# because pi asked for ~935k output tokens (no maxTokens for the model in pi's models.json —
# a config fault, since capped). The model itself was not the problem: across 12 failed GLM
# fires one was model behaviour. The flat-rate Ollama GLM rung stays as the last resort, and
# GLM stays a designer and quorum reviewer.
CONTROLLER_FALLBACK="${MISSION_CONTROLLER_FALLBACK:-pi:ollama/glm-5.4:cloud}"
NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"   # per-notify wall-clock cap, seconds (D-60)

# Model probes + ration gate live in lib/lane-probe.sh (shared with mission-lane-check.sh).
. "$MC_DRIVER_ROOT/tools/launchd/lib/lane-probe.sh"
# --- SECRETS SCOPE LIBRARY START ---
# shellcheck source=/dev/null
. "$MC_DRIVER_ROOT/tools/launchd/lib/secrets-scope.sh"
# --- SECRETS SCOPE LIBRARY END ---
. "$MC_DRIVER_ROOT/tools/launchd/lib/codex-env-args.sh"
. "$MC_DRIVER_ROOT/tools/launchd/lib/codex-auth-profile.sh"
mc_select_codex_profile || exit 1

# ---- runtime bucket exhaustion (M-QUOTA-RATIONING-ROUTING M4) -------------
#
# A start-probe CANNOT see a spent bucket. The probe is one tiny request; the
# limit is on the agent-sized request behind it. The rung therefore probes green
# and dies on its first real call — a FALSE GREEN, and because the walk stopped
# at it, the rungs below are never reached.
#
# Measured 2026-09-07 04:47: world's `pi:ollama/glm-5.3:cloud` rung probed rc=0,
# then died on its FIRST real call with
#   429: you (marked) have reached your session usage limit
# and the fleet crash-looped for hours while `pi:openrouter/z-ai/glm-5.3` — the
# very next rung, healthy, with $93.33 of credit — was never tried. The comment
# at TRANSIENT_SIG says quota is "Phase A's start-probe fall-through job"; that
# assumption is exactly what a false green breaks, and this is what closes it.
#
# A demotion lasts for THIS FIRE ONLY. Buckets refill, and the next fire's probe
# is the right place to re-test one — persisting a demotion would strand a lane
# that recovered minutes later.
MC_DEMOTED=""
MC_PAUSED=0

# _mc_canon_id ENTRY → provider:model, matching _mc_set_controller's parsing, so a
# bare `opus` in PREFS and the `claude:opus` it becomes are the same rung here.
_mc_canon_id() {
  case "$1" in
    codex:*|pi:*|claude:*|agy:*) printf '%s' "$1" ;;
    *) printf 'claude:%s' "$1" ;;
  esac
}

_mc_demote() { MC_DEMOTED="$MC_DEMOTED $1"; }

_mc_is_demoted() {
  case " $MC_DEMOTED " in *" $1 "*) return 0 ;; esac
  return 1
}


_mc_set_controller() {
  local requested="$1"
  MODEL_WHY="$2"
  case "$requested" in
    codex:*) CONTROLLER_PROVIDER=codex; MODEL="${requested#codex:}"; MISSION_ANTHROPIC_AVAILABLE=0 ;;
    pi:*) CONTROLLER_PROVIDER=pi; MODEL="${requested#pi:}"; MISSION_ANTHROPIC_AVAILABLE=0 ;;
    agy:*) CONTROLLER_PROVIDER=agy; MODEL="${requested#agy:}"; MISSION_ANTHROPIC_AVAILABLE=0 ;;
    claude:*) CONTROLLER_PROVIDER=claude; MODEL="${requested#claude:}"; MISSION_ANTHROPIC_AVAILABLE=1 ;;
    *) CONTROLLER_PROVIDER=claude; MODEL="$requested"; MISSION_ANTHROPIC_AVAILABLE=1 ;;
  esac
  CONTROLLER_ID="${CONTROLLER_PROVIDER}:${MODEL}"
  export CONTROLLER_PROVIDER CONTROLLER_ID MODEL MODEL_WHY MISSION_ANTHROPIC_AVAILABLE
}

select_model() {
  # 1. absolute pin
  if [ -n "${MISSION_MODEL:-}" ]; then
    # A demoted pin has a SPENT bucket, so honouring it again just reruns the
    # failure. Fall through to probing and let the chain answer.
    if _mc_is_demoted "$(_mc_canon_id "$MISSION_MODEL")" || _mc_ration_refuses "$MISSION_MODEL"; then
      log "env pin $MISSION_MODEL unavailable (runtime limit or quota admission) — falling through to the chain"
    else
      _mc_set_controller "$MISSION_MODEL" "env pin"; return 0
    fi
  fi
  # 2. override file pin (optional expiry epoch)
  if [ -f "$OVERRIDE_FILE" ]; then
    local ov_model ov_until now
    read -r ov_model ov_until < "$OVERRIDE_FILE" 2>/dev/null || true
    now=$(date +%s)
    if [ -n "${ov_until:-}" ] && [ "$now" -ge "${ov_until:-0}" ]; then
      rm -f "$OVERRIDE_FILE"
      log "model override expired — resuming preference probing"
    elif [ -n "${ov_model:-}" ]; then
      if _mc_is_demoted "$(_mc_canon_id "$ov_model")" || _mc_ration_refuses "$ov_model"; then
        log "override pin $ov_model DEMOTED this fire (runtime bucket limit) — falling through to the chain"
      else
        _mc_set_controller "$ov_model" "override file"; return 0
      fi
    fi
  fi
  # 3. ordered preference probing.
  #
  # PROVIDER-DISPATCHED since 2026-09-05 (Mark, attended: "put astra ahead of each
  # fable instance, that falls back to fable"). This list used to be Anthropic-only —
  # every entry went to `_mc_probe`, the claude CLI probe — so a non-Anthropic model
  # could ONLY be expressed in CONTROLLER_FALLBACK, which is reached after EVERY
  # Anthropic candidate has failed. There was therefore no way to say
  # "opus, then astra, then fable": a codex entry could sit before opus (never) or
  # after fable (too late), but not BETWEEN them. That ordering is the whole ask.
  #
  # Bare and `claude:`-prefixed entries keep the exact 0/1/2 quota-vs-unusable
  # semantics they had; only the dispatch is new. _mc_set_controller already parses
  # every prefix, so a matched entry needs no special-casing beyond its probe.
  local m why rcode
  for m in $(printf '%s' "$PREFS" | tr ',' ' '); do
    if _mc_is_demoted "$(_mc_canon_id "$m")"; then
      log "controller candidate $m DEMOTED this fire (runtime bucket limit) — skipping"
      continue
    fi
    if _mc_ration_refuses "$m"; then
      log "controller candidate $m is OVER RATION (bucket $(_mc_rung_bucket "$m")) — skipping to a cheaper rung"
      continue
    fi
    case "$m" in
      codex:*)
        if _mc_probe_codex "${m#codex:}"; then
          _mc_set_controller "$m" "probe ok"; return 0
        fi
        log "controller preference $m unusable — falling through"
        ;;
      pi:*)
        _mc_probe_pi "${m#pi:}"
        rcode=$?
        if [ "$rcode" -eq 0 ]; then _mc_set_controller "$m" "probe ok"; return 0; fi
        log "controller preference $m probe failed (rc=$rcode within ${PROBE_TIMEOUT}s) — falling through"
        ;;
      agy:*)
        _mc_probe_agy "${m#agy:}"
        rcode=$?
        if [ "$rcode" -eq 0 ]; then _mc_set_controller "$m" "probe ok"; return 0; fi
        log "controller preference $m probe failed (rc=$rcode within ${PROBE_TIMEOUT}s) — falling through"
        ;;
      *)
        _mc_probe "$m"; rcode=$?
        case "$rcode" in
          0) _mc_set_controller "$m" "probe ok"; return 0 ;;
          1) log "model $m quota-limited — falling through" ;;
          2) log "model $m unusable (auth/transient) — falling through" ;;
        esac
        ;;
    esac
  done
  # 4. cross-provider fallback CHAIN, walked in order (Mark 2026-08-31 — see the
  # CONTROLLER_FALLBACK comment above). Every rung is probe-gated; an unsupported
  # entry is skipped loudly rather than aborting the walk, so one typo cannot
  # disable the rungs behind it.
  log "all Anthropic controller candidates unavailable — walking fallback chain ($CONTROLLER_FALLBACK)"
  local fb
  for fb in $(printf '%s' "$CONTROLLER_FALLBACK" | tr ',' ' '); do
    if _mc_is_demoted "$(_mc_canon_id "$fb")"; then
      log "controller fallback rung $fb DEMOTED this fire (runtime bucket limit) — skipping"
      continue
    fi
    if _mc_ration_refuses "$fb"; then
      log "controller fallback rung $fb is OVER RATION (bucket $(_mc_rung_bucket "$fb")) — skipping to a cheaper rung"
      continue
    fi
    case "$fb" in
      codex:*)
        m="${fb#codex:}"
        if _mc_probe_codex "$m"; then
          _mc_set_controller "$fb" "Anthropic unavailable; subscription fallback"
          return 0
        fi
        ;;
      pi:*)
        m="${fb#pi:}"
        # Same probe shape as the role-lane pi loop: --no-tools keeps it ~1 reply
        # token, --no-session avoids polluting ~/.pi/sessions; rc is the verdict.
        # rc captured explicitly: after `if cmd; then...fi` falls through, $? is the
        # IF's status (0), not cmd's — logging it would report every failure as rc=0.
        _mc_probe_pi "$m"
        rcode=$?
        if [ "$rcode" -eq 0 ]; then
          _mc_set_controller "$fb" "Anthropic+codex unavailable; pi fallback rung"
          return 0
        fi
        log "pi controller rung '$m' probe failed (rc=$rcode within ${PROBE_TIMEOUT}s) — falling through"
        ;;
      agy:*)
        m="${fb#agy:}"
        _mc_probe_agy "$m"
        rcode=$?
        if [ "$rcode" -eq 0 ]; then
          _mc_set_controller "$fb" "Anthropic+codex unavailable; agy fallback rung"
          return 0
        fi
        log "agy controller rung '$m' probe failed (rc=$rcode within ${PROBE_TIMEOUT}s) — falling through"
        ;;
      *) log "unsupported CONTROLLER_FALLBACK entry '$fb' (expected codex:<model> or pi:<model>) — skipping" ;;
    esac
  done
  return 1
}
# ----------------------------------------------------------------------------

# D-FLEET-54 = A: a fleet fire whose inputs equal its expired idle record re-screens on
# sonnet with a 20-minute budget. Same demotion, ration and probe gates as select_model;
# an unavailable rung returns 1 and the caller runs a normal full fire instead.
MC_RESCREEN_MODEL=claude-sonnet-5-6
MC_RESCREEN_BUDGET=1200
_mc_select_rescreen() {
  local id="claude:$MC_RESCREEN_MODEL" rcode
  if _mc_is_demoted "$id" || _mc_ration_refuses "$id"; then
    log "re-screen controller $id unavailable (runtime limit or quota admission)"
    return 1
  fi
  _mc_probe "$MC_RESCREEN_MODEL"; rcode=$?
  if [ "$rcode" -ne 0 ]; then
    log "re-screen controller $id probe failed (rc=$rcode)"
    return 1
  fi
  _mc_set_controller "$id" "idle re-screen (D-FLEET-54)"
}

HARD_TIMEOUT="${MISSION_TIMEOUT:-21600}"   # 6h wall-clock kill per iteration
# Stall watchdog (2026-07-12): a wedged unbounded poll loop (iteration 13's
# `until COND; do sleep 30; done`) otherwise burns the whole 6h slot before
# HARD_TIMEOUT. Kill early once the tree has made NO PROGRESS — see _mc_stalled
# for the four arms, and for why the original CPU-only test killed live work.
# The grace and the child-age gate sit past the skill's 30-min bounded-wait cap so
# a COMPLIANT wait can never trip it. All env-overridable.
STALL_GRACE="${MISSION_STALL_GRACE:-2400}"       # 40m before the first check
STALL_CHILD_AGE="${MISSION_STALL_CHILD_AGE:-2400}" # a descendant alive ≥40m = wedged
STALL_INTERVAL="${MISSION_STALL_INTERVAL:-120}"  # 2m between samples
# 5 × 2m = 10 minutes of PROVEN no-progress before a kill. Was 3, on an arm that
# could not see progress at all; with real arms the window is worth widening,
# because what a wrong kill destroys is a whole iteration.
STALL_SAMPLES="${MISSION_STALL_SAMPLES:-5}"      # consecutive no-progress hits → kill
STALL_CPU_PCT="${MISSION_STALL_CPU_PCT:-2}"      # tree %cpu floor — the weakest of the four arms
export STALL_CHILD_AGE

# TRANSIENT-RETRY (2026-07-14): Anthropic capacity is flaky some evenings —
# `claude -p` does its own internal retries then exits rc=1 on a persistent
# "API Error: Overloaded" / dropped socket, losing the whole iteration (2 lost
# 2026-07-14). Retry the run on a TIGHTLY-ANCHORED transient signature (claude's
# own "API Error:" emissions + socket-closed), with backoff. NEVER retried:
# watchdog kills (rc 143/137 = deliberate stall/timeout), quota/429 (that's
# Phase A's start-probe fall-through job, not a same-model retry), or any other
# genuine rc. Signature is anchored so an unrelated "503" in a test's output
# (e.g. the httpbin fixture) cannot trigger a false retry.
# RUNTIME_QUOTA_SIG is the counterpart to TRANSIENT_SIG: a bucket that is SPENT,
# not congested. A same-model retry is guaranteed to fail, so the response is to
# demote the rung and re-walk the chain (see MC_DEMOTED).
#
# Anchored to the five emitters we have actually observed, NOT to loose words like
# "quota" or "rate limit". This log carries mission prose about quota routinely —
# the codex probe's own output is written to it — so a loose pattern would demote
# a healthy controller because the iteration happened to be writing about limits.
# `^402:` is pi text-mode's OpenRouter credit refusal (`402: {"message":...`), fleet+stapledon 2026-10-02.
# `hit your session limit` is claude's 5-hour-window stop (`You've hit your session limit · resets
# 12:40am`), fleet iteration 15 2026-10-02: it read as CRASHED at gate-3 instead of a capacity
# pause. D-FLEET-13 = A (Mark, attended 2026-10-08), D-FLEET-11's narrow scope.
RUNTIME_QUOTA_SIG="${MISSION_RUNTIME_QUOTA_SIG:-reached your session usage limit|hit your usage limit|hit your session limit|Claude usage limit reached|^429:|^402:}"
# Bound the re-walks. The demote list already guarantees progress (each re-walk
# removes one rung, so the chain is finite), but a bound keeps a pathological
# chain from eating the slot.
RUNTIME_QUOTA_REWALKS="${MISSION_RUNTIME_QUOTA_REWALKS:-4}"

TRANSIENT_RETRIES="${MISSION_TRANSIENT_RETRIES:-3}"   # total attempts incl. the first
TRANSIENT_BACKOFF="${MISSION_TRANSIENT_BACKOFF:-45}"  # base seconds, ×attempt (45s,90s)
TRANSIENT_SIG="API Error: Overloaded|socket connection was closed|overloaded_error|API Error: 5[0-9][0-9]|API Error: Internal|API Error: Connection|API Error: Request timed out|Provider finish_reason: error|^(ERROR|Error: Codex daemon turn failed): Selected model is at capacity"
# `Provider finish_reason: error` is OpenRouter's mid-stream upstream failure as pi prints
# it. pi's own retry list (pi-ai isRetryableAssistantError) does NOT match it, so pi exits
# rc=1 on the first one: stapledon 2026-09-29 00:52Z lost an iteration on turn 76 to a
# single occurrence. A pi controller retry RESUMES the same session (see MC_PI_SESSION_ID),
# so it continues from that turn rather than re-running the gates.
# `^(ERROR|Error: Codex daemon turn failed): Selected model is at capacity` is codex's capacity stop
# in both renderings. The controller runs `ailang mission codex-exec` (daemon mode, since 2026-10-09,
# 9d9190082), which prints `Error: Codex daemon turn failed: <turn error>`. Raw `codex exec`
# (codex-cli 0.164.0, measured on a rejected model) prints `ERROR: <error>` at column 0. Both stay,
# because mc_codex_command still has the legacy `codex exec` arm. Per the ticket
# (codex:server-capacity-error-crashes-finished-iteration) codex printed the stop twice, then rc=1.
# World iteration 219 (2026-10-02) finished, hit it, and read CRASHED at gate-3. Line-anchored:
# ledger and ticket quote it mid-line, and codex echoes what it reads into this log. Nothing widens
# beyond the literal. D-FLEET-26 = A, D-FLEET-11's narrow scope.

# PER-ROLE MODEL ROUTING (2026-07-15, m-mission-agentic-provider-routing M1): the charter's routing
# table was never enforced — every inner role ran on the controller's single session --model, so with
# the driver on Fable 100% of each iteration billed Fable (memory:
# project-mission-routing-table-never-enforced). Fix: the controller session keeps $MODEL; the HEAVY
# roles are spawned by mission-control Gate 3 as model-PINNED sub-agents that read these env vars.
# Defaults track the charter routing table; M3 will A/B the planner down-tier — keep it at the proven
# Opus until there's evidence. Cross-provider AGENT executors (codex/motoko) ride the same env once
# fleet Phase C wires them into the spawn (a value like "codex:gpt-5.6" is resolved by the skill).
# 2026-07-16 (Mark): Fable = high-cognition ROLES only. The controller session is opus-first (see
# PREFS above); Fable bills exactly two BOUNDED pinned sub-agents per iteration: the designer
# (deep spec synthesis, fired only when a new doc is needed) and the evaluator (adversarial judge,
# ≠ the opus executor → generator≠judge holds).
# NB: these are in-session Agent/Task-tool model ALIASES (opus|fable|sonnet|haiku) — NOT the full
# IDs (claude-opus-5) the driver's own `claude -p --model` flag takes. Two different interfaces:
# the controller session is launched with a full ID; the sub-agents it spawns are pinned by alias.
# A "provider:model" value (e.g. codex:gpt-5.6-sol) instead signals cross-provider agent routing via
# provider_executor (fleet Phase C), which the skill resolves — not the Agent tool.
# MISSION_EXECUTOR_MODEL specifically accepts EITHER form: an Agent alias (opus) OR a
# provider:model value (codex:gpt-5.6-sol — the DEFAULT since 2026-07-27) which the mission-control
# Gate-3 recipe routes to a bounded `codex exec` run in the sprint worktree (M1b). Default flipped
# to codex 2026-07-27 (Mark, quota relief): codex now authenticates via ChatGPT SUBSCRIPTION
# (auth.json auth_mode=chatgpt; metered API-key backup at ~/.codex/auth.json.apikey.bak), so it is
# a quota lane, not metered $ — the old "never bills metered $ by accident" rationale is moot.
# The pre-flight probe below falls back to opus for the fire when the codex bucket is spent.
# Generator≠judge holds: evaluator stays sonnet regardless of executor lane.
# Weekly rolling bookkeeping issue (2026-07-16, Mark): the issue number lives in a state file so
# the skill's Monday-07:00 rotation (aligned to the quota reset) moves threads without a driver
# edit. Precedence: env pin > state file > 329 (the original thread). Exported so the skill's
# gh snippets see the same number the driver reports to.
MISSION_GH_ISSUE="${MISSION_GH_ISSUE:-$(head -1 "$GH_ISSUE_FILE" 2>/dev/null)}"
[ -z "${MISSION_GH_ISSUE:-}" ] && [ "$MISSION_NAME" = "v1" ] && MISSION_GH_ISSUE=329
export MISSION_GH_ISSUE

# --- DRIVER PIN (#558) -------------------------------------------------------
# Re-exec this driver out of a worktree pinned to committed origin/dev, so the script, the
# skill and the charter all come from the same reviewed commit rather than from whatever the
# shared clone happens to hold. See tools/launchd/lib/pin-root.sh for the full rationale.
#
# PLACED HERE, and the position is load-bearing in both directions:
#   * BEFORE the model probes below — a re-exec restarts the script from the top, so pinning
#     any later would probe every lane twice and bill it twice;
#   * BEFORE the pidfile is written (line ~583) — the re-exec'd copy would otherwise read its
#     own parent's pid and yield to itself as an overlap, turning every fire into a no-op;
#   * AFTER the state block, so a failed pin has LOG, log(), MSG_FROM and MISSION_GH_ISSUE
#     available to report with. Reporting a stale driver on a channel that needs the stale
#     driver's own config to be resolved is not reporting.
# Sourced from MC_DRIVER_ROOT — the repo the DRIVER ships from — which on the first pass is the
# UNPINNED clone: the stale helper re-execs into the pinned driver, which then sources the pinned
# helper. Two passes by construction.
#
# NOT from $REPO. That was the bug: after world was de-forked it runs this shared driver while
# $REPO points at ailang-world, which has no lib/pin-root.sh — so EVERY world fire since the
# de-fork logged `DRIVER PIN FAILED ... is absent — this clone predates the driver pin` and ran
# the WORKING TREE instead of committed code, which is the one thing the pin exists to prevent.
# The helper ships beside the driver, so the driver's own root is where it always is; the helper
# then derives what to pin from its own $0, and MISSION_WORKDIR keeps $REPO pointing at the
# mission's work repo across the re-exec.
if [ -f "$MC_DRIVER_ROOT/tools/launchd/lib/pin-root.sh" ]; then
  . "$MC_DRIVER_ROOT/tools/launchd/lib/pin-root.sh"
  pin_root_to_committed_ref "$@"
else
  # PIN_DRIFT is normally initialised by the helper. It must be set HERE too: this branch is the
  # pre-helper clone, i.e. exactly the case it exists to survive, and `set -u` would otherwise
  # abort at the DRY RUN line below — the fallback crashing only on the fallback path.
  PIN_STATUS="STALE"
  PIN_DRIFT="?"
  PIN_NOTE="$MC_DRIVER_ROOT/tools/launchd/lib/pin-root.sh is absent — this clone predates the driver pin (#558)"
fi
# --- DRIVER PIN DECISION START ---
_pin_degraded=""
_pin_drift_degraded=""
if [ "$PIN_STATUS" = "STALE" ]; then
  # Deliberately NOT fatal: aborting would make network/git availability a hard dependency of
  # every fire, trading rare silent staleness for common loud outage. Loud instead of fatal.
  log "DRIVER PIN FAILED — this fire runs the WORKING TREE at $(git -C "$REPO" rev-parse --short HEAD 2>/dev/null), not committed code: $PIN_NOTE"
  _pin_degraded="
- driver pin: **FAILED** — \`$PIN_NOTE\`. This fire ran \`$REPO\` at \`$(git -C "$REPO" rev-parse --short HEAD 2>/dev/null)\` ($(git -C "$REPO" rev-list --count HEAD..origin/dev 2>/dev/null || echo '?') behind \`origin/dev\`), so any landed driver/skill/charter fix newer than that commit was NOT in effect."
else
  log "driver pin: $PIN_NOTE"
  if [ "$PIN_STATUS" = "pinned" ]; then
    # Normalise once: `set -u` is in force and every reference below is bare. pin-root.sh sets
    # PIN_DRIFT on the line after PIN_STATUS, so an unset value is unreachable today — pinned
    # so the invariant is enforced rather than assumed.
    PIN_DRIFT="${PIN_DRIFT:-}"
    case "$PIN_DRIFT" in
      ''|*[!0-9]*)
        log "driver pin drift: unknown ($PIN_DRIFT); notice suppressed"
        ;;
      *)
        _pin_drift_warn="${AILANG_DRIVER_DRIFT_WARN:-25}"
        # A threshold of 0 persists a previous of 0, and `-ge $((0 * 2))` is then true on
        # every fire — the notice-every-90-minutes outcome this whole block exists to avoid,
        # arriving through its own knob. A default is an instrument too: floor it, loudly.
        case "$_pin_drift_warn" in
          ''|*[!0-9]*|0)
            log "driver pin drift: AILANG_DRIVER_DRIFT_WARN='$_pin_drift_warn' is not a positive integer; using 25"
            _pin_drift_warn=25
            ;;
        esac
        if [ "$PIN_DRIFT" -lt "$_pin_drift_warn" ]; then
          rm -f "$PIN_DRIFT_FILE"
          log "driver pin drift: $PIN_DRIFT below warning threshold $_pin_drift_warn; notice re-armed"
        else
          _pin_drift_previous=""
          [ -r "$PIN_DRIFT_FILE" ] && _pin_drift_previous="$(head -1 "$PIN_DRIFT_FILE" 2>/dev/null)"
          case "$_pin_drift_previous" in
            ''|*[!0-9]*) _pin_drift_emit=1 ;;
            *)
              if [ "$PIN_DRIFT" -ge $((_pin_drift_previous * 2)) ]; then
                _pin_drift_emit=1
              else
                _pin_drift_emit=0
              fi
              ;;
          esac
          if [ "$_pin_drift_emit" -eq 1 ]; then
            _pin_drift_degraded="$PIN_DRIFT"
            printf '%s\n' "$PIN_DRIFT" > "$PIN_DRIFT_FILE"
            log "driver pin drift: $PIN_DRIFT at/above threshold $_pin_drift_warn; notice armed (previous=${_pin_drift_previous:-none})"
          else
            log "driver pin drift: $PIN_DRIFT at/above threshold $_pin_drift_warn; deduped until doubling from $_pin_drift_previous"
          fi
        fi
        ;;
    esac
  else
    log "driver pin drift: skipped (status=$PIN_STATUS)"
  fi
fi
# --- DRIVER PIN AGE DECISION START ---
_pin_age_degraded=""
PIN_AGE="${PIN_AGE:-?}"
if [ "$PIN_STATUS" != "pinned" ]; then
  log "driver pin age: skipped (status=$PIN_STATUS)"
else
  _pin_age_warn="${AILANG_DRIVER_AGE_WARN:-25}"
  # A non-positive threshold floors to 25, loudly; an explicitly positive override remains valid.
  case "$_pin_age_warn" in
    ''|*[!0-9]*|0)
      log "driver pin age: AILANG_DRIVER_AGE_WARN='$_pin_age_warn' is not a positive integer; using 25"
      _pin_age_warn=25
      ;;
  esac
  case "$PIN_AGE" in
    ''|*[!0-9]*)
      log "driver pin age: unknown ($PIN_AGE); notice suppressed"
      ;;
    *)
      if [ "$PIN_AGE" -lt "$_pin_age_warn" ]; then
        rm -f "$PIN_AGE_FILE"
        log "driver pin age: $PIN_AGE below warning threshold $_pin_age_warn; notice re-armed"
      else
        _pin_age_previous=""
        [ -r "$PIN_AGE_FILE" ] && _pin_age_previous="$(head -1 "$PIN_AGE_FILE" 2>/dev/null)"
        case "$_pin_age_previous" in
          ''|*[!0-9]*) _pin_age_emit=1 ;;
          *)
            if [ "$PIN_AGE" -ge $((_pin_age_previous * 2)) ]; then
              _pin_age_emit=1
            else
              _pin_age_emit=0
            fi
            ;;
        esac
        if [ "$_pin_age_emit" -eq 1 ]; then
          _pin_age_degraded="$PIN_AGE"
          printf '%s\n' "$PIN_AGE" > "$PIN_AGE_FILE"
          log "driver pin age: $PIN_AGE at/above threshold $_pin_age_warn; notice armed (previous=${_pin_age_previous:-none})"
        else
          log "driver pin age: $PIN_AGE at/above threshold $_pin_age_warn; deduped until doubling from $_pin_age_previous"
        fi
      fi
      ;;
  esac
fi
# --- DRIVER PIN AGE DECISION END ---
# --- DRIVER PIN DECISION END ---

# designer default is the claude-CLI lane (claude:<full-id>), NOT a bare alias: the Agent
# tool pins only sonnet|opus|haiku (F1, iteration 31), so a bare "fable" silently fell back
# to opus, and a bare "opus" would now resolve to whatever that enum means rather than to
# this exact id. claude:claude-opus-5-6 = a REAL bounded run of the model named.
#
# FABLE 5.1 -> OPUS 5.5 AS THE DESIGNER SEED, 2026-09-22 (Mark, attended). The prior note
# here recorded Fable 5 -> 5.1 as "same price ($10/$50 per 1M), newer generation". Opus 5.5
# is the first move in this slot that is cheaper as well as newer:
#
#     fable-5-1   $10/M in   $50/M out   cache read $0.25/M
#     opus-5-5     $4/M in   $20/M out   cache read $0.20/M
#
# 2.5x cheaper on both input and output for a high-thinking authoring lane — Opus 5.5's
# thinking CANNOT be disabled at all ({type:"disabled"} is a 400 at every effort level),
# which is the property the designer role wants and the reason Fable held this slot.
#
# Unchanged by design: the lane is still Anthropic, so the rotation's provider spread is
# untouched (astra = ChatGPT subscription, deepseek = flat-rate pi). Quorum independence
# is enforced by design-quorum itself since 2026-09-25: the skill passes the designer as
# --author, that vendor sits out, and three seats are drawn from the pool (defaultQuorumPool in
# cmd/ailang/design_quorum.go: codex:gpt-6.3-astra, gemini-4-argon, oc-glm-5-3, oc-kimi-k3,
# claude-sonnet-5@claude-p), so on this Anthropic turn Claude does not review the doc.
#
# Worth knowing rather than acting on: the CONTROLLER is also claude-opus-5-5 as of today,
# so one of the rotation's three entries now shares the controller's model. That is not the
# documented collision — the independence rule is generator != judge (designer vs
# EVALUATOR) on model AND vendor, and the evaluator is sonnet/minimax — but it does mean a
# doc authored on astra's or deepseek's turn is the more independent artifact.
#
# The "Fable diet" (one bounded authoring run per iteration) was premised on this slot
# costing $10/$50. At $4/$20 that premise is 2.5x weaker. NOT relaxed here — a spend-policy
# change is its own attended ruling, not a side effect of a model swap.
#
# This stays the rotation SEED. Astra (2026-09-05) is an ADDITIONAL entry in the skill's
# rotation, not a replacement for this slot, so nothing else here moves.
export MISSION_DESIGNER_MODEL="${MISSION_DESIGNER_MODEL:-claude:claude-opus-5-6}"
# DESIGNER FALLBACK (2026-09-05). The seed above is Anthropic, and until now the
# designer was the one role with NO chain behind it in this driver — the skill's
# four-entry rotation (opus -> astra -> glm-5.3 -> kimi-k3) is what actually spans providers,
# and it is owned by the SKILL, not here. This chain therefore covers only the case
# the rotation cannot: a designer PINNED via MISSION_DESIGNER_MODEL, where a dry
# Anthropic bucket would otherwise leave the role with nowhere to go. Same rungs as
# the rotation, in the same order, so a pinned designer degrades the way a rotating
# one does.
# 2026-09-25 (Mark, attended): the rotation is opus -> astra -> GLM 5.3 -> Kimi K3 (deepseek-v4-flash
# retired), so this chain follows it: flat-rate ollama rungs first, OpenRouter metered after.
export MISSION_DESIGNER_FALLBACK="${MISSION_DESIGNER_FALLBACK:-codex:gpt-6.2-sol,pi:ollama/glm-5.4:cloud,pi:ollama/kimi-k3.1-pro:cloud,pi:openrouter/z-ai/glm-5.4,pi:openrouter/moonshotai/kimi-k3.1-pro}"
# Per-iteration METERED-spend ceiling (2026-07-18, Mark: "make sure costs don't go crazy"):
# the sum of all metered-API spend (codex $ + gemini $) within ONE iteration must stay under
# this. Enforced by the skill's Gate-3 metered ledger; quota-bucket (subscription) spend is
# NOT counted — this caps dollars, not tokens.
export MISSION_METERED_BUDGET_USD="${MISSION_METERED_BUDGET_USD:-5}"
export MISSION_WORK_PROFILE="${MISSION_WORK_PROFILE:-full}"
export MISSION_LIGHT_SPARSE_CONE="${MISSION_LIGHT_SPARSE_CONE:-docs examples tools .claude .agents CLAUDE.md AGENTS.md}"
# THE FLIP (m-planner-codex-lane M4, mission iteration 136): the sprint-planner default
# moves to the ChatGPT-subscription codex bucket so opus stays controller-only (Mark
# quota-offload #1). The CONFIGURED default is not the EFFECTIVE lane: the skill's Gate-3
# step 1b runs tools/launchd/derive-planner-lane.sh on the picked design doc and fails
# CLOSED to opus unless that doc declares **Planner-Lane**: codex-ok AND every path it
# declares is inside the D2 infra allowlist. Rollback = uncomment MISSION_PLANNER_MODEL
# in ~/.config/ailang/mission-<name>.env (delivery mechanism added by M2 above).
# FLEET — Ollama Cloud sits at the FIRST FALLBACK, not primary (Mark 2026-08-26,
# attended; corrected from an earlier over-reach that made these the defaults).
#
# codex keeps both primary roles: it has months of track record in them, whereas
# the cloud lanes have external benchmarks, one fizzbuzz agent eval and an rc=0
# reachability probe — and NO evidence in the planner/executor roles specifically.
# An unattended nightly loop is the wrong place to find that out. The fallback
# slot exercises them for real whenever the codex bucket is spent, so evidence
# accumulates in the actual roles before anything is promoted.
#
# ⚠️ REACH IS NOT FLEET-WIDE, and it is no longer written down here.
# A truth-table listing which mission reaches which driver lived at this spot and was
# maintained BY HAND. It went stale exactly the way such tables do — which is how the
# world fork stayed invisible to every routing fix landed in this file. It is now
# COMPUTED from the mission registry:
#
#     ailang mission list      # name, repo, schedule, pin status, driver, FORK marker
#     ailang mission doctor    # and whether what is installed matches what was reviewed
#
# The rule it encoded still holds: the reach of anything set below is "whichever
# missions re-exec from a pin", never "all four". Ask the tool rather than this comment.
# Codex planning uses Astra. The path-based planner policy still applies.
export MISSION_PLANNER_MODEL="${MISSION_PLANNER_MODEL:-codex:gpt-6.3-astra}"
# MISSION_PLANNER_ALLOWLIST (M-DOCS-MISSION, 2026-08-28 docs iteration 1): the per-mission
# env files (~/.config/ailang/mission-<name>.env) set this WITHOUT `export`, so sourcing
# them only defines a local shell variable in THIS script's process — it never reached the
# spawned claude session, and derive-planner-lane.sh's own fallback default
# (`tools/launchd/*` only) silently took over, re-closing every non-infra docs item to opus
# on "path-not-in-codex-allowlist" even after the path list was correctly widened in the env
# file. Live-measured: `env | grep MISSION_PLANNER_ALLOWLIST` was empty in a real docs-mission
# controller session while every other MISSION_PLANNER_* var was present. Re-export it here,
# same pattern as every other role var on this list, so the sourced value actually propagates.
export MISSION_PLANNER_ALLOWLIST="${MISSION_PLANNER_ALLOWLIST:-tools/launchd/*|.claude/skills/mission-control/SKILL.md|.claude/skills/design-doc-creator/*}"
# Routine execution uses Sol. For an explicitly complex sprint, select
# MISSION_EXECUTOR_MODEL=codex:gpt-6.3-astra before the usual quota probes.
export MISSION_EXECUTOR_MODEL="${MISSION_EXECUTOR_MODEL:-codex:gpt-6.2-sol}"
# EXECUTOR FALLBACK CHAIN — ailang#611 (2026-08-11).
#
# RATIFIED SEMANTICS (Mark 2026-08-06, restated attended 2026-08-10 and 2026-08-11):
# "codex as default but deepseek to be replacement when codex out of quota", then
# opus as the last resort. Until now NEITHER driver implemented it: the codex and
# pi pre-flight loops are independent and each degraded straight to a hardcoded
# `opus`, so deepseek was only ever reached by hard-pinning it in a mission env
# file — which made it the DEFAULT, the opposite of the ratified policy, and left
# the pin running unprobed on World (whose driver has only the codex loop).
#
# Implemented by retargeting the codex loop's fallback rather than adding a third
# probe loop: the pi loop already runs immediately AFTER the codex loop, so handing
# the role to a `pi:*` model here means the very next loop probes it and degrades to
# opus if it is unusable too. One chain, no new probe machinery, and the per-role
# fallback stays overridable for a mission that wants a different tail.
# `:floor` DROPPED 2026-08-18 (was `...-0731:floor`). `:floor` is OpenRouter
# provider.sort=price, so it pins the executor to the CHEAPEST endpoint — and the two
# cheapest for this model carry NEGATIVE health status (StreamLake -2, Decart -5 of 28
# endpoints, measured today). The lane was routed to the least-healthy host by
# construction. World iteration 91 then returned `rc=0` with ZERO BYTES CHANGED twice,
# at 625 output tokens against the 65,536 budget with `stopReason=stop` — the normal
# success state, so the guard's stopReason assertion passes on a total failure and only
# the worktree-diff assertion caught it.
#
# NOT a proven root cause, stated honestly: a live A/B probe today had BOTH `:floor`
# (-> StreamLake) and the bare id (-> DeepInfra) return a correct tool_call, so tool
# support is not categorically broken on either route, and billing is not implicated
# either (OpenRouter credits were $8.33 remaining, and exhaustion returns 402, not a
# clean stop). What survives is a correlation worth settling: the lane's one clear
# big-milestone success (V1 iteration 156) was 2026-08-07, and `:floor` was pinned
# 2026-08-11 — every failure since is on `:floor`.
#
# KNOWN COST OF THIS CHANGE: prompt caches are PER-PROVIDER, so a bare id that
# load-balances across 26 hosts caches far less (measured 2026-08-11: unpinned
# cacheRead=0 on two identical ~27.7k prompts vs :floor caching 27,392 of 27,673 on
# call 2 => ~4.8x cheaper per repeat call). Accepted deliberately: a lane that returns
# zero bytes has worse economics than any cache multiplier can repair. ROLLBACK: re-add
# the `:floor` suffix here, or override MISSION_EXECUTOR_FALLBACK per mission env file.
# ROUTE CHANGE, NOT MODEL CHANGE (2026-08-26): the ratified semantics — "codex as
# default but deepseek to be replacement when codex out of quota", then opus last —
# are preserved exactly. Same deepseek-v4-flash weights; the flat-rate ollama route
# replaces the metered OpenRouter one. Measured 0.029 ollama usage-units/M tokens.
# MODEL CHANGE (2026-09-25, Mark attended): deepseek-v4-flash-0731 -> deepseek-v4.1-flash on
# both rungs. Gate: stretch+frontier 25/29 vs 1/29 on shared benchmarks, core 22/23 vs 21/23,
# cost per pass ~$0.024 vs ~$0.14 (record: models.yml pi-cloud-deepseek-v4-1-flash).
# ROLLBACK: pi:ollama/deepseek-v4-flash:0731-cloud,pi:openrouter/deepseek/deepseek-v4-flash-0731
export MISSION_EXECUTOR_FALLBACK="${MISSION_EXECUTOR_FALLBACK:-agy:gemini-4-neon-high,pi:ollama/deepseek-v4.1-flash:cloud,pi:openrouter/deepseek/deepseek-v4.1-flash}"
# kimi-k3 sits between codex and opus rather than degrading straight to opus:
# strongest open-weight model measured externally (88.3 Terminal-Bench 2.1), and
# a flat-rate lane is the right thing to try before spending Anthropic quota.
# Draws 18x gpt-oss per token (0.124 units/M) — affordable because planning is ONE
# run per iteration. The pi probe loop degrades it to opus if unusable, so opus
# remains the last resort exactly as before. ROLLBACK: set this back to `opus`.
export MISSION_PLANNER_FALLBACK="${MISSION_PLANNER_FALLBACK:-pi:ollama/kimi-k3.1-pro:cloud,pi:openrouter/moonshotai/kimi-k3.1-pro}"
# When a design doc requires the Anthropic planner lane but the controller probe
# has proved the Anthropic subscription unavailable, use Codex Sol rather than
# wedging or silently inheriting the failed controller. derive-planner-lane.sh
# applies this only when MISSION_ANTHROPIC_AVAILABLE=0.
export MISSION_PLANNER_ANTHROPIC_FALLBACK="${MISSION_PLANNER_ANTHROPIC_FALLBACK:-codex:gpt-6.3-astra}"
# evaluator default = sonnet (2026-07-16, Mark directive on #399: "default can be gemini (if able
# to git clone the codebase etc)? otherwise sonnet-5"). gemini managed_agents is NOT viable as the
# evaluator today — VERIFIED iteration 38: (1) architecturally the request body carries only
# Directive+SystemPrompt over a server-side CapRemoteSandbox (managed_agents.go:164), so it cannot
# see the sprint's UNCOMMITTED worktree changes nor re-run local tests — at most it could clone the
# public origin/dev, which lacks the changes; (2) the backend live-timed-out (http2 timeout, same
# class as iters 36-37). So the ladder resolves to sonnet-5: pinnable via the Agent tool (fable is
# not — F1), distinct from the opus executor (generator≠judge holds), cheap, behavioral (re-runs
# tests locally). This also RETIRES the per-iteration fable→sonnet re-route (iters 31/36) into a
# standing default. gemini-as-evaluator is a queued follow-up (diff-bridge + backend reliability).
export MISSION_EVALUATOR_MODEL="${MISSION_EVALUATOR_MODEL:-sonnet}"
# NO-SINGLE-PROVIDER-ROLE (Mark 2026-08-26, attended: "make sure each role is not
# only reliant on one provider"). The evaluator was the last role with no fallback
# at all — sonnet or nothing — so an Anthropic outage wedged Gate 4 while every
# other role had a cross-provider chain.
#
# minimax-m3, after TWO corrections in one session — both caught by a guard, not
# by taste. First pick glm-5.2 (retracted-verdict narrative) carries the SMALLEST
# headroom of the top tier: max_completion 262,144, and thinking-token truncation
# is exactly what produced glm-5.2's bogus 78%. Second pick deepseek-v4-pro fixed
# headroom (943,717) but shares VENDOR AND GENERATION with the executor
# (deepseek-v4-flash) — different models, but a shared systematic blind spot is
# precisely what generator!=judge exists to prevent, and the distinctness test
# went red on it.
#
# minimax-m3 satisfies all three at once: independent vendor (MiniMax, distinct
# from Moonshot/kimi-k3 planner and DeepSeek/deepseek-flash executor), 512,000
# headroom (~2x glm-5.2), and the HIGHEST banked agent-mode score of any model we
# have measured (95.6%, n=160) — which is the right instrument here, because it
# measures driving our harness rather than raw capability.
#
# Runs LOCALLY via pi, so unlike gemini managed_agents it sees the sprint's
# uncommitted worktree and can re-run tests — the requirement that disqualified
# gemini at iteration 38. Both rungs probed rc=0, not assumed.
#
# HONEST LIMIT: the skill's generator!=judge guard compares PROVIDERS. If the
# executor has ALSO degraded to a pi lane, the guard will FLAG the collision.
# That is correct visible behaviour, and the guard stays the authority.
# CODEX RUNG ADDED 2026-09-05 (Mark, attended: keep the loops running past the Friday
# Anthropic exhaustion now that codex is paid for). Deliberately LAST, not first: the
# executor is codex:gpt-5.6-sol, so an astra judge is the vendor-level generator==judge
# collision. minimax (an independent vendor) keeps the first rung; astra stands only
# between 'judged by the executor's own vendor' and NO JUDGE AT ALL, which is the
# trade that buys a weekend. The skill's generator!=judge guard still FLAGS it when it
# fires — that visibility is the point, and the guard stays the authority.
# EVERY RUNG MUST LOAD SKILLS (2026-09-08, attended). The evaluator contract says "act as
# independent evaluator under sprint-evaluator methodology" — and that methodology IS a skill:
# a 100-point rubric plus three executable scripts under .agents/skills/sprint-evaluator/. A
# harness that cannot load it receives the NAME of the procedure and none of its content, so it
# is asked to apply a rubric it never sees and run scripts it is never told exist.
#
# The old chain was pi -> pi -> codex: EVERY rung skill-less. So any Anthropic outage silently
# swapped a judge with a method for one without, and nothing reported it.
#
# Measured 2026-09-08: pi, invoked IN a workspace containing .agents/skills/sprint-evaluator/,
# answered "I don't have any skills available in this session. No skill definitions have been
# loaded into my context." The docs canary's evaluator failed 3/3 on that lane. Meanwhile every
# recorded fleet verdict — hundreds, all in the rubric's NN/100 form — came from a Claude lane,
# and there are ZERO recorded pi evaluator successes in the v1 or motoko ledgers.
#
# So the chain stays inside Anthropic and degrades by MODEL, not by harness. generator != judge
# still holds: the author lanes are codex/pi/deepseek, so a claude judge is cross-vendor by
# construction; where an author is also claude, the model-level difference is what the
# author-vendor exclusion in role-run already enforces.
#
# pi CAN load skills — it has --skill and --no-skills — it simply does not DISCOVER
# .agents/skills/, which is where AGENTS.md says skills live. Fixing that discovery is the
# follow-on that would make a pi evaluator viable again; until then this chain is the honest
# routing. ROLLBACK: restore the pi/codex rungs here.
# PI IS BACK, AHEAD OF THE CLAUDE TAIL (2026-09-08, measured after the workspace-trust fix).
#
# This chain was briefly claude-only because pi could not load the sprint-evaluator skill, so
# every non-claude rung handed the judge the NAME of a methodology and none of its content.
# That is fixed: measured in a FRESH WORKTREE under an untrusted path — the exact shape a
# mission stage runs in — pi answered "sprint-evaluator is available in my skills list.
# Scoring threshold: 70 points out of 100 to pass" without reading a file.
#
# Cross-vendor pi goes FIRST because it is the better judge: minimax is a different vendor from
# every author lane (claude/codex/deepseek), so generator != judge holds at vendor level again
# and D-62's same-vendor concession is not needed. The claude rungs stay as the TAIL because
# pi's skill loading depends on a MACHINE PRECONDITION this chain cannot verify —
# workspace-trust.ts must be installed globally in ~/.pi/agent/extensions/. Where that
# precondition is unmet (a fresh rig, a container that clones but installs nothing), pi loads
# no skills and the claude tail is the lane that still works.
#
# DEPLOYMENT TRAP, measured: install workspace-trust.ts ALONE. `ailang pi install` copies all
# 14 extensions globally, where they collide with the repo's own .pi/extensions/ — fatally, not
# as warnings. Same model outside a checkout: 0 errors, replies ok. Inside: 5 errors, no output
# at all, including workspace-trust.ts itself failing to load.
# EVALUATOR ORDER: REVERTED 2026-09-22 after I broke it, recorded because the reasoning
# that produced the break is the reusable part.
#
# The chain reads as badly interleaved — anthropic, openrouter, anthropic, anthropic,
# ending on a BARE alias — and I reordered it to "escalate within the bucket, then leave
# it", pinning the bare `opus` to claude:claude-opus-5-5 on the way. Three things were
# wrong with that, and tools/launchd/test_evaluator_skill_lane.sh names the first:
#
#   1. THE TAIL MUST BE PRECONDITION-FREE. `claude:*|opus|sonnet|haiku` need nothing from
#      the machine; a `pi:*` rung needs the global workspace-trust.ts. Moving minimax to
#      the tail made the LAST RESORT the rung most likely to be unavailable. The test says
#      so in as many words: "the last resort must not depend on a precondition".
#   2. LEAVING THE BUCKET LATE IS THE WRONG DEFAULT. Anthropic's limit is account-wide
#      (see the 2026-08-16 drought above), so the common evaluator failure is bucket-wide,
#      not model-specific. minimax at rung 1 leaves a dry bucket after ONE failed probe;
#      my version burned three Anthropic probes first, in exactly the state the fallback
#      exists to cover.
#   3. `opus` and `claude:claude-opus-5-5` DISPATCH DIFFERENTLY. resolve-role-spawn.sh
#      routes a bare alias through the Agent tool and anything matching `*:*` through a
#      provider-pin recipe. "Pinning the alias for predictability" silently changed the
#      mechanism.
#
# So the original ordering was deliberate on every count. Restored verbatim.
#
# TWO STANDING PROPERTIES, both real, neither a defect to fix here:
#
#   NO OPENAI RUNG, and that is ENFORCED, not an oversight. The evaluator must load skills
#   and codex cannot: test_evaluator_skill_lane.sh fails any `codex:*` or `opencode:*` rung
#   with "has no measured skill support". The admissible space is claude:* and pi:* only.
#   Adding a codex rung would red that test, not widen the fleet.
#
#   TWO ANTHROPIC RUNGS AT THE SAME PRICE (sonnet primary, sonnet-4-6 at rung 2, both
#   $3/$15). Under an account-wide limit the second adds a probe rather than availability;
#   it earns its place only on a MODEL-specific failure. Left alone deliberately — removing
#   a judge is a capability decision, and this one has never been measured either way.
#   Recorded in design_docs/planned/m-mission-role-elo-and-tier-order.md instead.
export MISSION_EVALUATOR_FALLBACK="${MISSION_EVALUATOR_FALLBACK:-pi:openrouter/minimax/minimax-m3,claude:claude-sonnet-5-6,opus}"

# MISSION_PRINT_CONFIG=1: print the DECLARED routing (env + this driver's defaults) and exit,
# before the kill switch, the lock and any probe. mission-lane-check.sh reads it so the readiness
# check walks exactly the chains a fire would, without a second copy of these defaults; it runs
# before the kill switch because arming a PAUSED mission is precisely when it is needed.
if [ "${MISSION_PRINT_CONFIG:-0}" = 1 ]; then
  printf 'MISSION_NAME=%s\nMISSION_WORKDIR=%s\nMC_DRIVER_ROOT=%s\nPREFS=%s\nCONTROLLER_FALLBACK=%s\n' \
    "$MISSION_NAME" "$REPO" "$MC_DRIVER_ROOT" "$PREFS" "$CONTROLLER_FALLBACK"
  for _pc_role in DESIGNER PLANNER EXECUTOR EVALUATOR; do
    _pc_m="MISSION_${_pc_role}_MODEL"; _pc_f="MISSION_${_pc_role}_FALLBACK"
    printf '%s_MODEL=%s\n%s_FALLBACK=%s\n' "$_pc_role" "${!_pc_m:-}" "$_pc_role" "${!_pc_f:-}"
  done
  exit 0
fi

# Codex-lane pre-flight, ROLE-GENERIC (m-planner-codex-lane): probe once per DISTINCT
# codex model, fall back per-role on ANY non-zero rc (#486: probe MUST carry --model;
# an unusable pin is exactly as fatal as spent quota). Export AFTER fallback so the
# EXPORTED env — what the routing-evidence row reports — stays honest.
# BASH 3.2 (L19): ':'-delimited string sets, NOT associative arrays; no ${var,,}.
#
# The probe MUST carry --model (#486, 2026-07-27): without it codex exercises its DEFAULT model,
# so a pinned-but-unreachable model false-greens the lane. Live evidence that day: codex-cli
# 0.137.0 answered the model-less probe on gpt-5.5 (rc=0) while `--model gpt-5.6-sol` returned a
# 400 "requires a newer version of Codex" — the driver exported the codex pin as healthy and the
# failure only surfaced inside the skill's Gate-3 recipe, one silent fallback later.
#
# Fall back on ANY non-zero rc, not just quota signatures: an unusable model pin is exactly as
# fatal to the lane as a spent quota, and the old quota-only gate is what let #486 through. The
# skill's Gate-3 recipe re-probes and would fall back anyway; doing it here keeps the EXPORTED
# env honest, which is what the routing-evidence row reports.
_cx_probed=":"   # models probed this fire (dedupe: planner+executor share the default model)
_cx_failed=":"   # models whose probe failed
# LANE-DEGRADATION LEDGER (motoko mission iteration 0, 2026-08-12; Mark ratified the fix).
# Until now a lane demotion was `log`ged here and NOWHERE ELSE — none of this driver's four
# `gh issue comment` sites covers it, so the human channel saw nothing. That is exactly how the
# World mission spent FIVE iterations (18/19/21/22) silently demoted from codex to opus, each
# mis-attributed to a spent quota, before iter-23 found the real cause. A fallback visible only in
# a routing-evidence row written AFTER the fact is still a silent fallback (Critical Principle 2):
# by then the iteration has already run on the wrong lane.
# 1. Kill switch — the intended "off" state, exit silently.
#
# THIS MUST STAY ABOVE THE ROLE PROBES. It is numbered 1 because it was gate 1; the probe
# block was later inserted above it, and a disabled mission went on firing every Anthropic,
# Codex and Pi probe before discovering it was off. Measured 2026-09-08: the docs fire began
# at 04:41 and reached this line at 04:49:36 — nineteen minutes and four inference probes on
# a mission that was already disabled, because that fire also hit the Anthropic probe hang.
# A pause that still spends is not a pause.
if [ -f "$KILL_SWITCH" ]; then
  log "kill switch present ($KILL_SWITCH) — skip"; exit 0
fi

# --- FLEET IDLE PRE-CHECK START ---
# The fleet mission (M-HARNESS-MISSION-LOOP) works harness tickets and nothing else, so a fire
# with no open ticket has nothing to do. Exit HERE, below the kill switch and above every
# probe and the notice drain, so an idle fleet spends nothing (charter clause 4).
# A count that cannot be READ is not zero and not work: yield, loudly. An `ailang` too old to
# know `mission ticket` lands here too, and says so every fire until it is reinstalled.
if [ "${MISSION_NAME:-}" = fleet ] && [ -z "${AILANG_MISSION_WORK_ITEM:-}" ]; then
  _mc_bounded 60 ailang mission ticket open --count; _fl_rc=$?
  _fl_open=$(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1 | tr -dc '0-9')
  if [ "$_fl_rc" -ne 0 ] || [ -z "$_fl_open" ]; then
    log "fleet: cannot count open tickets (rc=$_fl_rc: $(printf '%s' "$MC_BOUNDED_OUT" | tail -2 | tr '\n' ' ')) — yielding; a failed read is neither zero nor work"
    exit 0
  fi
  if [ "$_fl_open" -eq 0 ]; then
    log "fleet: no open tickets — idle, nothing spent"
    exit 0
  fi
  log "fleet: $_fl_open open ticket signature(s) — proceeding"
fi
# --- FLEET IDLE PRE-CHECK END ---

# --- TRIAGE IDLE PRE-CHECK START ---
# The triage mission (M-TRIAGE-MISSION Part B) digests the card/PR/issue queue; a fire whose
# queue is unchanged since the last COMPLETED digest has nothing to do (charter clause 5,
# "idle is free"). Same placement rules as fleet's: below the kill switch, above every probe
# and the notice drain. The fingerprint (open PR heads, pending card ids, open issue
# updatedAt minus the bookkeeping thread) comes from ONE helper that the controller also runs
# with --record after posting its digest — the only writer of the state file. A fingerprint
# that cannot be READ is neither unchanged nor changed: yield, loudly.
if [ "${MISSION_NAME:-}" = triage ] && [ -z "${AILANG_MISSION_WORK_ITEM:-}" ]; then
  _mc_bounded 120 /bin/bash "$MC_DRIVER_ROOT/tools/launchd/lib/triage-fingerprint.sh"; _tr_rc=$?
  _tr_now=$(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1)
  _tr_hash=${_tr_now%% *}
  if [ "$_tr_rc" -ne 0 ] || ! printf '%s' "$_tr_hash" | grep -Eq '^[0-9a-f]{64}$'; then
    log "triage: cannot read the queue fingerprint (rc=$_tr_rc: $(printf '%s' "$MC_BOUNDED_OUT" | tail -2 | tr '\n' ' ')) — yielding; a failed read is neither zero nor work"
    exit 0
  fi
  _tr_last=""
  [ -f "$STATE_DIR/mission-triage-queue-fingerprint" ] \
    && _tr_last=$(head -1 "$STATE_DIR/mission-triage-queue-fingerprint" 2>/dev/null)
  if [ "${_tr_last%% *}" = "$_tr_hash" ]; then
    log "triage: queue unchanged since the last digest (${_tr_now#* }) — idle, nothing spent"
    exit 0
  fi
  log "triage: queue changed since the last digest (${_tr_now#* }; last: ${_tr_last:-none recorded}) — proceeding"
fi
# --- TRIAGE IDLE PRE-CHECK END ---

# --- MISSION IDLE PRE-CHECK START ---
# driver:idle-fire-writes-full-block-report: World 341-358 spent 4031-7234s each
# re-deriving the same no-pick verdict. Product missions record completed human-gated
# no-picks. Fleet records a no-pick sustained by the independent judge as NONE when
# the fire owed no fleet PR landing. Both follow Gate 5's no-park and completion rules.
# Equal inputs exit before notices and probes, after the fleet ticket count. Product records
# expire after 24h so inputs outside the fingerprint still get a daily full fire. A fleet
# record lives 7 days (D-FLEET-54 = A); an expired one is still compared, and equal inputs
# make this a re-screen fire (sonnet, 1200 s; IDLE RESCREEN blocks below), not a full fire.
# Product and fleet fingerprint reads fail OPEN: the record is an optimisation.
# Changed/failed reads consume it so "the previous fire was a no-pick" stays true.
# The record is the snapshot taken at the START of that fire (MISSION IDLE SNAPSHOT,
# below), so anything that changed while it ran differs here and wakes this fire.
# A dry run neither consumes nor honours a record: it must stay a pure wiring check.
MC_RESCREEN=0
if [ -n "${MISSION_NAME:-}" ] && [ "$MISSION_NAME" != triage ] \
   && [ -z "${AILANG_MISSION_WORK_ITEM:-}" ] && [ "${MISSION_DRY_RUN:-0}" != 1 ]; then
  _mi_file="$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint"
  if [ -f "$_mi_file" ]; then
    _mi_last=$(head -1 "$_mi_file" 2>/dev/null)
    _mi_at=$(printf '%s\n' "$_mi_last" | sed -n 's/.* at=\([0-9][0-9]*\)$/\1/p')
    _mi_age=604801 # past both expiries
    # Bound the digits before arithmetic (garbage/overflow must expire too).
    if [ -n "$_mi_at" ] && [ "${#_mi_at}" -le 10 ]; then
      _mi_age=$(( $(date +%s) - 10#$_mi_at ))
      [ "$_mi_age" -ge 0 ] || _mi_age=604801
    fi
    _mi_expired=0
    if [ "$_mi_age" -gt 86400 ] && { [ "$MISSION_NAME" != fleet ] || [ "$_mi_age" -gt 604800 ]; }; then
      _mi_expired=1
    fi
    if [ "$_mi_expired" -eq 1 ] && [ "$MISSION_NAME" != fleet ]; then
      rm -f "$_mi_file"
      log "$MISSION_NAME: no-pick idle record expired — proceeding with a full fire"
    else
      # The helper must read the very state directory used above. stdin EOF is
      # required: a redirected launchd loop can otherwise leave an inherited socket.
      IDLE_STATE_DIR="$STATE_DIR" _mc_bounded 180 /bin/bash "$MC_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh" < /dev/null; _mi_rc=$?
      _mi_now=$(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1)
      _mi_hash=${_mi_now%% *}
      if [ "$_mi_rc" -ne 0 ] || ! printf '%s' "$_mi_hash" | grep -Eq '^[0-9a-f]{64}$'; then
        rm -f "$_mi_file" # failed read consumed
        log "$MISSION_NAME: cannot read idle fingerprint (rc=$_mi_rc: $(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1)) — proceeding with a full fire"
      elif [ "${_mi_last%% *}" = "$_mi_hash" ] && [ "$_mi_expired" -eq 1 ]; then
        # Kept until the re-screen launches (IDLE RESCREEN SELECT): a fire that yields
        # before then leaves it for the next fire to re-screen again.
        MC_RESCREEN=1
        MC_RESCREEN_AGE_D=$((_mi_age / 86400)); [ "$MC_RESCREEN_AGE_D" -ge 7 ] || MC_RESCREEN_AGE_D=7
        log "$MISSION_NAME: idle record expired (${MC_RESCREEN_AGE_D}d old) but nothing changed ($_mi_now) — re-screen fire, not a full fire"
      elif [ "${_mi_last%% *}" = "$_mi_hash" ]; then
        log "$MISSION_NAME: nothing changed since the last no-pick fire ($_mi_now) — idle, nothing spent"
        _mi_slot_state="${AILANG_STATE_DIR:-$STATE_DIR}"
        mkdir -p "$_mi_slot_state"
        printf '%s verdict=IDLE rc=0 attempt=%s/%s elapsed_s=0 stamps=0 controller=none\n' \
          "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "${MISSION_ATTEMPT:-1}" "$TRANSIENT_RETRIES" \
          >> "$_mi_slot_state/mission-${MISSION_NAME}-slot-verdicts.log"
        _mi_history="$_mi_slot_state/mission-${MISSION_NAME}-slot-verdicts.log"
        tail -n 200 "$_mi_history" > "${_mi_history}.tmp.$$" && mv "${_mi_history}.tmp.$$" "$_mi_history"
        exit 0
      else
        rm -f "$_mi_file" # changed
        log "$MISSION_NAME: inputs changed since the last no-pick fire ($_mi_now) — proceeding with a full fire"
      fi
    fi
  fi
fi
# --- MISSION IDLE PRE-CHECK END ---

# Deliver anything a previous fire could not. Placed after the pin decision so a drained
# notice is reported by the same driver the rest of this fire runs, and BELOW the kill
# switch for the same reason the probes are: this drain makes up to one bounded network
# send per spooled row (aggregate budget MISSION_DRAIN_BUDGET, default 90s).
#
# It sat 263 lines ABOVE the kill switch until 2026-09-21, so all four paused missions
# were still attempting Firestore sends on every fire — the same "a pause that still
# spends is not a pause" defect this block's own comment records for the probes, in the
# one place that survived the fix. Measured: the v1 spool logged "3 notice(s) still
# undeliverable" at 09:09, 10:38, 12:10, 13:40, 15:09 and 16:44 on 2026-09-21, every one
# of them on a mission that was disabled and exited two lines later.
if [ -z "${AILANG_MISSION_WORK_ITEM:-}" ]; then
_mc_drain_notices
fi

# ROLE FALLBACK CHAINS (2026-08-26). MISSION_<ROLE>_FALLBACK may now be a
# COMMA-SEPARATED chain, walked left to right, with opus as the implicit tail:
#
#   codex -> pi:ollama/<m>:cloud -> pi:openrouter/<twin> -> opus
#            flat-rate             metered                 Anthropic
#
# The Ollama Cloud quota is a subscription with an UNPUBLISHED denominator
# (/api/usage reports consumption but no limit), so we cannot predict exhaustion
# — only survive it. The OpenRouter rung is the same weights on a metered route,
# so exhaustion degrades the ROUTE and not the model.
# bash 3.2 (L19/L21): plain string splitting, no arrays or ${x//}.
_chain_head() { printf '%s' "${1%%,*}"; }
_chain_tail() { case "$1" in *,*) printf '%s' "${1#*,}" ;; *) printf '' ;; esac; }

# Accumulate here; emit ONCE below, AFTER every early exit and BEFORE the iteration starts.
# bash 3.2 (L19/L21): no associative arrays — ';'-delimited "model=rc", newline-delimited ledger.
_lane_degraded=""   # newline-delimited markdown bullets, one per degraded role
_cx_rcmap=""        # "model=rc;" so the emit site names the probe's exit code, not just the lane
_pi_rcmap=""
# ANTHROPIC-LANE PRE-FLIGHT, ROLE-GENERIC (2026-09-05, Mark attended: "give me rotation
# and fallbacks to codex so we can keep going on the missions ... before we usually ran out
# of quota on friday"). THIS is the rung that was missing, and its absence is why a drought
# did not pause the fleet so much as half-run it.
#
# The two loops below only ever look at `codex:*` and `pi:*` values, so a role pinned to an
# ANTHROPIC model — the `sonnet` evaluator, a `claude:*` designer — was never probed by
# anything. On a dry bucket the controller would fall to its own codex rung and the
# iteration would START, then die at the first Anthropic-only gate. Continues the
# NO-SINGLE-PROVIDER-ROLE directive (Mark 2026-08-26) from declaring chains to actually
# walking them: MISSION_<ROLE>_FALLBACK existed for the evaluator since that day, and
# nothing on any code path read it (the skill greps zero MISSION_*_FALLBACK, verified).
#
# Placed BEFORE the codex loop on purpose: a role handed from anthropic to `codex:gpt-6-astra`
# is then probed by that loop, and on to pi by the next — one chain across three providers,
# not three disconnected pre-flights.
#
# Cost is one `claude -p` per DISTINCT anthropic model per fire (deduped, same as the codex
# and pi loops), and `_mc_probe` already distinguishes quota-limited (rc=1) from unusable
# (rc=2) — a distinction the degradation ledger reports, because "Friday" and "broken pin"
# have very different resume conditions.
# BASH 3.2 (L19/L21): ':'-delimited string sets, no associative arrays, no ${var,,}.
if [ -z "${AILANG_MISSION_WORK_ITEM:-}" ]; then
_an_probed=":"   # anthropic models probed this fire
_an_failed=":"   # anthropic models whose probe failed
_an_rcmap=""     # "model=rc;" so the emit site names the probe's exit code
for role in DESIGNER PLANNER EXECUTOR EVALUATOR; do
  var="MISSION_${role}_MODEL"; val="${!var:-}"
  # Only anthropic-shaped values: a bare Agent alias (sonnet/opus) or an explicit claude: pin.
  case "$val" in
    ""|codex:*|pi:*|agy:*) continue ;;
  esac
  an_model="${val#claude:}"
  case "$_an_probed" in *":${an_model}:"*) : ;; *)   # not yet probed
    _an_probed="${_an_probed}${an_model}:"
    _mc_probe "$an_model"; an_rc=$?
    if [ "$an_rc" -ne 0 ]; then
      _an_failed="${_an_failed}${an_model}:"
      # 75 is the ration gate, not a broken lane. "Friday" and "broken pin" have very
      # different resume conditions, and so does "over our own daily ration".
      if [ "$an_rc" -eq 1 ]; then an_why="quota-limited"
      elif [ "$an_rc" -eq 75 ]; then an_why="$(_mc_ration_reason anthropic)"
      else an_why="unusable (rc=$an_rc)"; fi
      log "anthropic model '$an_model' $an_why"
      _an_rcmap="${_an_rcmap}${an_model}=${an_rc};"
    fi
  ;; esac
  case "$_an_failed" in *":${an_model}:"*)
    role_lc=$(printf '%s' "$role" | tr 'A-Z' 'a-z')   # ${role,,} is bash-4.0-only (L21)
    fbvar="MISSION_${role}_FALLBACK"; _chain="${!fbvar:-}"
    _an_rc_for=$(printf '%s' "$_an_rcmap" | tr ';' '\n' | grep "^${an_model}=" | head -1 | cut -d= -f2)
    [ -n "$_an_rc_for" ] || _an_rc_for="unknown"
    # NO implicit opus tail here, unlike the codex loop. Opus IS anthropic, so on the exact
    # failure this loop exists for it is the one destination guaranteed to be dry too —
    # handing to it would launder a drought into a second failure one gate later. A role
    # with no chain keeps its pin and is reported, which the skill can see and act on.
    if [ -z "$_chain" ]; then
      log "anthropic ${role_lc} lane '$an_model' $an_why and NO fallback chain configured — pin kept, reported to the ledger"
      _lane_degraded="${_lane_degraded}
- \`${role_lc}\`: **anthropic** lane \`${an_model}\` unusable (probe rc=\`${_an_rc_for}\`) → NO fallback chain, pin kept"
      continue
    fi
    fb=$(_chain_head "$_chain")
    remvar="MISSION_${role}_CHAIN_REMAINING"
    printf -v "$remvar" '%s' "$(_chain_tail "$_chain")"; export "$remvar"
    log "anthropic ${role_lc} lane -> falling back to '$fb' for this fire (model '$an_model', $an_why)"
    _lane_degraded="${_lane_degraded}
- \`${role_lc}\`: **anthropic** lane \`${an_model}\` unusable (probe rc=\`${_an_rc_for}\` — ${an_why}) → handed to \`${fb}\`"
    printf -v "$var" '%s' "$fb"; export "$var"
  ;; esac
done

for role in DESIGNER PLANNER EXECUTOR EVALUATOR; do
  var="MISSION_${role}_MODEL"; val="${!var}"
  case "$val" in codex:*)
    cx_model="${val#codex:}"
    case "$_cx_probed" in *":${cx_model}:"*) : ;; *)   # not yet probed
      _cx_probed="${_cx_probed}${cx_model}:"
      _mc_probe_codex "$cx_model"
      cx_rc=$?; cx_out="$MC_BOUNDED_OUT"
      if [ "$cx_rc" -ne 0 ]; then
        _cx_failed="${_cx_failed}${cx_model}:"
        # why-classification happens ONCE, at probe time (timeout / quota-sig / other)
        if [ "$cx_rc" -eq 124 ]; then cx_why="probe timed out after ${PROBE_TIMEOUT}s"
        elif printf '%s' "$cx_out" | grep -qiE "$QUOTA_SIG"; then cx_why="quota-limited"
        else cx_why="probe failed (rc=$cx_rc)"; fi
        log "codex model '$cx_model' unusable: $cx_why"
        log "codex probe output: $(printf '%s' "$cx_out" | tail -3 | tr '\n' ' ')"
        _cx_rcmap="${_cx_rcmap}${cx_model}=${cx_rc};"
      fi
    ;; esac
    case "$_cx_failed" in *":${cx_model}:"*)
      role_lc=$(printf '%s' "$role" | tr 'A-Z' 'a-z')   # ${role,,} is bash-4.0-only (L21)
      # Hand off to the NEXT link, not straight to opus (#611). A `pi:*` value here
      # is probed by the pi loop below, which degrades to opus on its own failure —
      # that is what makes codex -> deepseek -> opus a real chain. `%s` rather than
      # a bare format string: the value is data, and a stray % would be a directive.
      # Continue an in-flight chain if the anthropic pre-flight already started one,
      # otherwise start this role's chain from the top. Without this an
      # anthropic->codex handoff whose codex rung then fails would RESTART at the
      # head of _FALLBACK — i.e. hand back to the codex rung that just failed.
      remvar="MISSION_${role}_CHAIN_REMAINING"; _chain="${!remvar:-}"
      [ -n "$_chain" ] || { fbvar="MISSION_${role}_FALLBACK"; _chain="${!fbvar:-opus}"; }
      fb=$(_chain_head "$_chain")
      # Remember what is left so the pi loop can advance instead of jumping to opus.
      remvar="MISSION_${role}_CHAIN_REMAINING"
      printf -v "$remvar" '%s' "$(_chain_tail "$_chain")"; export "$remvar"
      # EXECUTOR RUNG 2 (Mark attended 2026-09-29; model changed 2026-10-08, below): when codex
      # is dry, the executor goes to the Anthropic rung BEFORE the pi chain, on every mission that uses this default.
      # Grounds: anchored standard ELO 2295.8 vs gpt6-sol's 2288.7 at the same $2/$10, and
      # 41/42 agent smoke+core on this exact lane (claude CLI, subscription) — models.yml
      # claude-sonnet-5-5. Probed like the opus rung (_mc_probe carries the Anthropic ration
      # gate), so a drought or an over-ration week walks the pi chain exactly as before.
      # The generator != judge check compares model FAMILIES (resolve-role-spawn.sh), so the
      # `sonnet` evaluator reroutes when this rung is taken. The pi head stays in the
      # remaining chain. Disable per mission with MISSION_EXECUTOR_ANTHROPIC_RUNG=''.
      # 2026-10-08 (Mark): the rung is claude-haiku-5-5 — agent 32/32 core+frontier+long-frontier
      # on this lane at ~1/17 of Sonnet's list cost per solved benchmark, and the lightest draw
      # on the shared Anthropic allowance. Sonnet is not a second rung here: both are probed
      # against the same allowance, so if Haiku's probe fails Sonnet's would too. Set
      # MISSION_EXECUTOR_ANTHROPIC_RUNG=claude:claude-sonnet-5-5 to go back.
      # 2026-12-08 (Mark, attended model upgrade, 4a0668a1e): back to claude-sonnet-5-5.
      # MISSION_EXECUTOR_ANTHROPIC_RUNG=claude:claude-haiku-5-5 restores the 10-08 rung.
      # 2026-12-21 (Mark, attended): claude-sonnet-5-6, same price.
      _ex_rung="${MISSION_EXECUTOR_ANTHROPIC_RUNG-claude:claude-sonnet-5-6}"
      if [ "$role" = EXECUTOR ] && [ -n "$_ex_rung" ] && [ "$fb" != "$_ex_rung" ]; then
        _ex_m="${_ex_rung#claude:}"
        case "${_an_probed:-:}" in *":${_ex_m}:"*) : ;; *)
          _an_probed="${_an_probed:-:}${_ex_m}:"
          _mc_probe "$_ex_m" || _an_failed="${_an_failed:-:}${_ex_m}:"
        ;; esac
        case "${_an_failed:-:}" in
          *":${_ex_m}:"*) log "codex executor lane: ${_ex_rung} rung skipped (anthropic probe failed or over ration) — walking the chain" ;;
          *) fb="$_ex_rung"; printf -v "$remvar" '%s' "$_chain"; export "$remvar" ;;
        esac
      fi
      # OPUS BEFORE PI (Mark attended 2026-09-26, World first). When codex is dry and the
      # Anthropic subscription has headroom, opus takes the role BEFORE the pi rungs. The
      # pi lanes stay as the tail for an Anthropic drought, not the first thing we try.
      # Measured the day it landed: codex+ollama blocked, Anthropic 59% of a 69% weekly
      # allowance, and the fire that went codex -> pi:openrouter was STALL-killed at gate 3
      # after 4602s, while the two fires that fell through to opus the previous day both
      # completed. _mc_probe carries the Anthropic ration gate (rc=75 when measurably over),
      # so a drought or an over-ration week walks the pi chain exactly as before. One
      # `claude -p` per fire, deduped with the anthropic loop's set.
      if [ "${MISSION_OPUS_BEFORE_PI:-0}" = 1 ] && [ "$fb" != opus ] && [ "$fb" = "${fb#claude:}" ]; then
        case "${_an_probed:-:}" in *":opus:"*) : ;; *)
          _an_probed="${_an_probed:-:}opus:"
          _mc_probe opus || _an_failed="${_an_failed:-:}opus:"
        ;; esac
        case "${_an_failed:-:}" in
          *":opus:"*) log "codex ${role_lc} lane: opus-before-pi skipped (anthropic probe failed or over ration) — walking the pi chain" ;;
          *) fb=opus ;;
        esac
      fi
      log "codex ${role_lc} lane -> falling back to '$fb' for this fire (model '$cx_model')"
      _cx_rc_for=$(printf '%s' "$_cx_rcmap" | tr ';' '\n' | grep "^${cx_model}=" | head -1 | cut -d= -f2)
      [ -n "$_cx_rc_for" ] || _cx_rc_for="unknown"
      _lane_degraded="${_lane_degraded}
- \`${role_lc}\`: **codex** lane \`${cx_model}\` unusable (probe rc=\`${_cx_rc_for}\`$([ "$_cx_rc_for" = "124" ] && printf ' — TIMEOUT after %ss' "$PROBE_TIMEOUT")$([ "$_cx_rc_for" = "75" ] && printf ' — %s' "$(_mc_ration_reason codex)")) → handed to \`${fb}\`"
      printf -v "$var" '%s' "$fb"; export "$var"
    ;; esac
  ;; esac
done
# pi-lane pre-flight, ROLE-GENERIC (mirrors the codex loop above; added 2026-08-06,
# Mark: DeepSeek executor lane — trial record in models.yml pi-or-deepseek-v4-flash).
# Probe once per DISTINCT pi model, fall back per-role on ANY non-zero rc — an
# unusable pin is exactly as fatal as a spent bucket (#486). The OpenRouter key
# rides ~/.pi/agent/models.json (custom provider), not env, so this probe is
# headless-safe. --no-tools keeps it ~1 reply-token; --no-session avoids polluting
# ~/.pi/sessions. BASH 3.2 (L19): ':'-delimited string sets, NOT associative arrays.
_pi_probed=":"   # models probed this fire (dedupe: planner+executor could share one)
_pi_failed=":"   # models whose probe failed
for role in DESIGNER PLANNER EXECUTOR EVALUATOR; do
  var="MISSION_${role}_MODEL"
  # while-loop so a chain advance re-enters the probe for the NEW value; a
  # non-pi value (or a settled pi value) breaks out at the bottom.
  while :; do
  val="${!var}"
  # agy:* (internal/executor/agy, via `ailang exec agy`) rides this loop: same probe-
  # then-advance-along-the-chain contract, its own probe. lane_prov is "pi" for every
  # pi value, so pi's log lines and ledger entries read exactly as before.
  case "$val" in pi:*|agy:*)
    lane_prov="${val%%:*}"
    pi_model="${val#*:}"
    case "$_pi_probed" in *":${val}:"*) : ;; *)   # not yet probed
      _pi_probed="${_pi_probed}${val}:"
      if [ "$lane_prov" = agy ]; then
        _mc_probe_agy "$pi_model"
      else
        _mc_probe_pi "$pi_model"
      fi
      pi_rc=$?; pi_out="$MC_BOUNDED_OUT"
      if [ "$pi_rc" -ne 0 ]; then
        _pi_failed="${_pi_failed}${val}:"
        if [ "$pi_rc" -eq 124 ]; then pi_why="probe timed out after ${PROBE_TIMEOUT}s"
        else pi_why="probe failed (rc=$pi_rc)"; fi
        log "${lane_prov} model '$pi_model' unusable: $pi_why"
        log "${lane_prov} probe output: $(printf '%s' "$pi_out" | tail -3 | tr '\n' ' ')"
        _pi_rcmap="${_pi_rcmap}${val}=${pi_rc};"
      fi
    ;; esac
    case "$_pi_failed" in *":${val}:"*)
      role_lc=$(printf '%s' "$role" | tr 'A-Z' 'a-z')   # ${role,,} is bash-4.0-only (L21)
      _pi_rc_for=$(printf '%s' "$_pi_rcmap" | tr ';' '\n' | awk -F= -v k="$val" '$1 == k {print $2; exit}')
      [ -n "$_pi_rc_for" ] || _pi_rc_for="unknown"
      # Advance along the chain rather than jumping to opus. The Ollama Cloud rung
      # can be exhausted by a quota whose denominator is unpublished, so the
      # OpenRouter twin — same weights, metered route — is the rung that keeps the
      # loop on the SAME model instead of degrading capability.
      remvar="MISSION_${role}_CHAIN_REMAINING"; _rem="${!remvar:-}"
      if [ -n "$_rem" ]; then
        _next=$(_chain_head "$_rem")
        printf -v "$remvar" '%s' "$(_chain_tail "$_rem")"; export "$remvar"
        log "${lane_prov} ${role_lc} lane '$pi_model' unusable -> advancing to '$_next'"
        _lane_degraded="${_lane_degraded}
- \`${role_lc}\`: **${lane_prov}** lane \`${pi_model}\` unusable (probe rc=\`${_pi_rc_for}\`$([ "$_pi_rc_for" = "124" ] && printf ' — TIMEOUT after %ss' "$PROBE_TIMEOUT")) → advanced to \`${_next}\`"
        printf -v "$var" '%s' "$_next"; export "$var"
        continue
      fi
      log "${lane_prov} ${role_lc} lane -> falling back to opus for this fire (model '$pi_model')"
      _lane_degraded="${_lane_degraded}
- \`${role_lc}\`: **${lane_prov}** lane \`${pi_model}\` unusable (probe rc=\`${_pi_rc_for}\`$([ "$_pi_rc_for" = "124" ] && printf ' — TIMEOUT after %ss' "$PROBE_TIMEOUT")) → handed to \`opus\` (end of chain)"
      printf -v "$var" 'opus'; export "$var"
    ;; esac
  ;; esac
  break
  done
done

fi # legacy role probes; binary iteration owns its own admission

# 1b. ONE iteration at a time (2026-07-10, continuous mode): two concurrent
#     controllers would stomp the charter/log in the main tree and could pick
#     the same queue item. If one is still running, yield this slot.
#     PIDFILE-based (2026-07-16): the old `pgrep -f "claude -p Run one mission"`
#     matched ANY process whose cmdline contained the phrase — including a
#     human's monitoring shell (`pgrep -f "claude -p Run one mission"` itself!),
#     which made a kickstarted fire yield against its own observer. A pidfile
#     + liveness check cannot false-positive.
if [ -f "$PIDFILE" ]; then
  oldpid=$(head -1 "$PIDFILE" 2>/dev/null)
  if [ -n "$oldpid" ] && kill -0 "$oldpid" 2>/dev/null; then
    log "previous iteration still running (pid $oldpid) — yield (next interval retries)"; exit 0
  fi
  rm -f "$PIDFILE"   # stale pidfile from a crashed/killed run — proceed
fi

# 3. Dry run — verify wiring without spending tokens (probes DO fire; they are ~1 reply-token).
# `lanes=` reports the degradation ledger's state HERE, ~90 lines before the notice's own emit
# site. That is deliberate: it makes the seam between accumulation (the probe loops) and emission
# testable without spending an iteration, which is otherwise the one part of the notice path a
# cheap test cannot reach. Prove BOTH arms:
#   MISSION_PROFILE=<m> MISSION_DRY_RUN=1                                      -> lanes=ok
#   MISSION_PROFILE=<m> MISSION_DRY_RUN=1 MISSION_EXECUTOR_MODEL=codex:bogus \
#     MISSION_PROBE_TIMEOUT=10                                                 -> lanes=DEGRADED(...)
# Refresh the shared skill surface after disabled/overlap guards; never on dry-run.
SKILL_SYNC_STATUS="error:helper-missing"; SKILL_SYNC_NOTE="skill-sync helper absent"
if [ -f "$MC_DRIVER_ROOT/tools/launchd/lib/skill-sync.sh" ]; then
  . "$MC_DRIVER_ROOT/tools/launchd/lib/skill-sync.sh"
fi

if [ "${MISSION_DRY_RUN:-0}" = "1" ]; then
  if type mc_skill_sync >/dev/null 2>&1; then mc_skill_sync report; fi
  if [ -n "$_lane_degraded" ]; then
    _dry_lanes="DEGRADED($(printf '%s' "$_lane_degraded" | grep -c '^- '))$(printf '%s' "$_lane_degraded" | tr '\n' ' ')"
  else
    _dry_lanes="ok"
  fi
  # --- TRANSCRIPT SCAN DRY RUN START ---
  log "DRY RUN transcript scan: a real legacy controller fire would create a per-fire marker and take a bounded 30-second metadata snapshot before spawning, then scan afterward with a 120-second limit"
  # --- TRANSCRIPT SCAN DRY RUN END ---
  # --- SECRETS SCOPE DRY RUN START ---
  if [ -n "${MISSION_MODEL:-}" ]; then
    if ( # scoped preview child: never strip the parent driver's environment
      _mc_set_controller "$MISSION_MODEL" "dry-run env pin"
      # shellcheck disable=SC2030 # Child-only marker; parent isolation is intentional.
      export AILANG_SECRETS_LANE="${CONTROLLER_PROVIDER}-controller" MISSION_DRIVER_ROOT="$MC_DRIVER_ROOT"
      [ "$CONTROLLER_PROVIDER" != pi ] || unset BASH_ENV
      # Keep the library's names-only stderr visible in the captured dry-run log.
      mc_secrets_scope_apply "$AILANG_SECRETS_LANE"
      _dry_scope_rc=$?
      if [ "$_dry_scope_rc" -ne 0 ]; then
        log "DRY RUN secrets-scope: lane=$AILANG_SECRETS_LANE marker=failed rc=$_dry_scope_rc"
        exit "$_dry_scope_rc"
      fi
      if [ "$CONTROLLER_PROVIDER" = codex ]; then
        # Same scoped-child forwarding path as the real Codex spawn. Inspect names only.
        mc_codex_env_args 2>>"$LOG"
        _dry_forward_rc=$?
        _dry_marker_forward=failed; _dry_root_forward=failed
        for _dry_arg in ${MC_CODEX_ENV_ARGS[@]+"${MC_CODEX_ENV_ARGS[@]}"}; do
          case "$_dry_arg" in
            shell_environment_policy.set.AILANG_SECRETS_LANE=*) _dry_marker_forward=ok ;;
            shell_environment_policy.set.MISSION_DRIVER_ROOT=*) _dry_root_forward=ok ;;
          esac
        done
        log "DRY RUN secrets-scope: codex-marker-forward=$_dry_marker_forward driver-root-forward=$_dry_root_forward"
        [ "$_dry_forward_rc" -eq 0 ] || exit "$_dry_forward_rc"
        [ "$_dry_marker_forward" = ok ] && [ "$_dry_root_forward" = ok ] || exit 78
      fi
      case "$CONTROLLER_PROVIDER" in
        codex) _mc_probe_codex "$MODEL" ;;
        pi) _mc_probe_pi "$MODEL" ;;
        agy) _mc_probe_agy "$MODEL" ;;
        claude) _mc_probe "$MODEL" ;;
      esac < /dev/null # bash 3.2 drops the async /dev/null stdin default after any redirected loop
      _dry_probe_rc=$?
      if [ "$_dry_probe_rc" -ne 0 ]; then
        log "DRY RUN secrets-scope: lane=$AILANG_SECRETS_LANE marker=ok controller-probe=failed rc=$_dry_probe_rc"
        exit "$_dry_probe_rc"
      fi
      log "DRY RUN secrets-scope: lane=$AILANG_SECRETS_LANE marker=ok controller-probe=ok"
    ) ; then # scoped preview child
      :
    else
      _dry_scope_rc=$?
      log "DRY RUN failed: secrets-scope rc=$_dry_scope_rc"
      exit "$_dry_scope_rc"
    fi
  else
    log "DRY RUN secrets-scope: preview=skipped reason=no-env-pin"
  fi
  # --- SECRETS SCOPE DRY RUN END ---
  log "DRY RUN ok: mission=$MISSION_NAME repo-slug=$MISSION_REPO doc=$MISSION_DOC workdir=$REPO pidfile=$PIDFILE prefs=$PREFS timeout=${HARD_TIMEOUT}s | roles: designer=$MISSION_DESIGNER_MODEL planner=$MISSION_PLANNER_MODEL executor=$MISSION_EXECUTOR_MODEL evaluator=$MISSION_EVALUATOR_MODEL | lanes=$_dry_lanes | pin=$PIN_STATUS($PIN_DRIFT behind) | skill-sync=$SKILL_SYNC_STATUS"; exit 0
fi

if type mc_skill_sync >/dev/null 2>&1; then mc_skill_sync apply; fi
log "skill-sync=$SKILL_SYNC_STATUS $SKILL_SYNC_NOTE"
# The mission's own clone, opt-in (lib/skill-sync.sh mc_workdir_sync for the why).
if [ "${MISSION_WORKDIR_SYNC:-0}" = 1 ] && type mc_workdir_sync >/dev/null 2>&1; then
  mc_workdir_sync "$REPO"
  log "workdir-sync=$SKILL_SYNC_STATUS $SKILL_SYNC_NOTE ($REPO)"
fi

# 3b. BOOT STAGGER (2026-09-05). See _mc_boot_offset for the measurement. Placed
#     AFTER the kill switch, the overlap yield and the dry run — a disabled
#     mission, a yielding one and a wiring check must all still be instant — and
#     BEFORE the probes, so a staggered fire spends zero tokens while it waits.
#     Holding the job for the offset is safe: launchd will not start a second
#     copy of a StartInterval job while the first is still running, so the worst
#     case is one skipped slot on a mission whose interval is 90m or longer.
BOOT_WINDOW="${MISSION_BOOT_WINDOW:-900}"
_up=$(_mc_uptime_secs || echo "")
_off=$(_mc_boot_offset "$MISSION_NAME")
if [ -z "$_up" ]; then
  log "boot stagger: kern.boottime unreadable — stagger SKIPPED this fire (not silent: gate disabled, not passed)"
elif [ "$_up" -lt "$BOOT_WINDOW" ] && [ "$_off" -gt 0 ]; then
  log "boot stagger: up ${_up}s (< ${BOOT_WINDOW}s window) — waiting ${_off}s so $MISSION_NAME does not start alongside the other missions"
  sleep "$_off"
fi

# 3c. MEMORY GATE (2026-09-05). Refuses to ADD an iteration to a box that is
#     already out of memory. Waits rather than skipping outright, because a
#     skipped slot costs motoko 13h — a transient spike should delay a fire, not
#     cancel it. On expiry it yields exactly like the overlap guard above:
#     exit 0, no notification, mission-recovery and the next interval retry.
MEM_MIN_AVAIL_MB=$(( ${MISSION_MIN_AVAIL_GB:-16} * 1024 ))
MEM_MAX_COMP_MB=$(( ${MISSION_MAX_COMPRESSED_GB:-48} * 1024 ))
MEM_WAIT="${MISSION_MEM_WAIT:-600}"
MEM_POLL="${MISSION_MEM_POLL:-60}"
_mem_deadline=$(( $(date +%s) + MEM_WAIT ))
while :; do
  _snap=$(_mc_mem_snapshot || echo "")
  if [ -z "$_snap" ]; then
    # Fail OPEN, loudly. vm_stat is macOS-only; refusing on a box that cannot
    # answer would wedge every mission rather than protect anything, and the
    # gate is an admission control, not a correctness guarantee.
    log "memory gate: vm_stat unavailable — gate DISABLED for this fire"
    break
  fi
  _avail=${_snap%% *}; _comp=${_snap##* }
  if _mc_mem_ok "$_avail" "$_comp"; then
    log "memory gate: ok (avail=${_avail}MB >= ${MEM_MIN_AVAIL_MB}MB, compressed=${_comp}MB <= ${MEM_MAX_COMP_MB}MB)"
    break
  fi
  if [ "$(date +%s)" -ge "$_mem_deadline" ]; then
    log "memory gate: STILL SHORT after ${MEM_WAIT}s (avail=${_avail}MB, compressed=${_comp}MB) — yield (next interval retries)"
    exit 0
  fi
  log "memory gate: low memory (avail=${_avail}MB, compressed=${_comp}MB) — waiting ${MEM_POLL}s"
  sleep "$MEM_POLL"
done

# Pin the shared registry for child processes. The registry lives beside the driver in
# the driver's own tree; a missing root is a misconfiguration.
_mc_export_mission_registry() {
  if [ ! -d "$MC_DRIVER_ROOT/missions" ]; then
    log "AILANG_MISSION_REGISTRY root $MC_DRIVER_ROOT/missions is missing — refusing to spawn children without the pinned registry"
    exit 2
  fi
  export AILANG_MISSION_REGISTRY="$MC_DRIVER_ROOT/missions"
}

# Binary iteration is admitted after the existing host guards, before any controller.
# Keep cwd as the work project; the registry location belongs to the driver source.
# exec preserves the overlap PID and signal delivery. No legacy retry on this path.
if [ -n "${AILANG_MISSION_WORK_ITEM:-}" ]; then
  case "$AILANG_MISSION_WORK_ITEM" in
    /*) ;;
    *) log "AILANG_MISSION_WORK_ITEM must be absolute"; exit 2 ;;
  esac
  mkdir -p "$STATE_DIR"
  printf '%s\n' "$$" > "$PIDFILE"
  _mc_export_mission_registry
  exec ailang mission iterate --work-item "$AILANG_MISSION_WORK_ITEM"
fi

# 4. Select the model (probe doubles as the subscription-auth check: API keys
#    are stripped above, so a passing probe proves keychain/token auth too).
# --- IDLE RESCREEN SELECT START ---
# Here, after every yield (overlap, boot stagger, memory gate), the re-screen either launches
# or falls back to a full fire, so the expired record is consumed either way.
if [ "${MC_RESCREEN:-0}" = 1 ]; then
  rm -f "$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint"
  if _mc_select_rescreen; then
    [ "$HARD_TIMEOUT" -le "$MC_RESCREEN_BUDGET" ] || HARD_TIMEOUT=$MC_RESCREEN_BUDGET
    TRANSIENT_RETRIES=1               # one attempt: the budget is the whole fire
    EXEC_ONCE_FILE=/dev/null/rescreen # a one-shot executor override belongs to a full fire
    MC_CLAUDE_TOOL_ARGS=(--disallowedTools "Agent,Edit,Write,NotebookEdit")
    log "$MISSION_NAME: re-screen fire on $CONTROLLER_ID, budget ${HARD_TIMEOUT}s, one attempt"
  else
    MC_RESCREEN=0
    log "$MISSION_NAME: re-screen controller unavailable — proceeding with a full fire"
  fi
fi
# --- IDLE RESCREEN SELECT END ---
# --- REFUSAL NOTICE START ---
if [ "${MC_RESCREEN:-0}" != 1 ] && ! select_model; then
  log "NO usable controller in Anthropic prefs ($PREFS) or fallback ($CONTROLLER_FALLBACK). Refusing."
  # Announce ONCE per blocked episode, not once per refusal. mission-recovery.sh
  # retries every ~20 min while a stall lasts (instead of waiting out the 90-min
  # StartInterval), so notifying per refusal would post a dozen identical GH
  # comments and controlplane messages during a single API incident. The marker
  # is cleared the moment a probe succeeds, so the NEXT episode announces again.
  if [ -f "$BLOCKED_FILE" ]; then
    log "refusal already announced this episode ($BLOCKED_FILE) — staying quiet"
  else
    : > "$BLOCKED_FILE"
    _mc_load_ration
    _ref_reserve=$(_mc_reset_hint | sed 's/^/- 💳 /')
    _mc_exit_notice refusal "Mission iteration blocked: no usable model" \
      "mission-control refused to start: no usable controller in Anthropic prefs ($PREFS) or fallback ($CONTROLLER_FALLBACK). Per-model reasons are in the driver log. Zero tokens spent beyond probes. Further refusals in this episode are silent; mission-recovery retries automatically.${_ref_reserve:+ Held in reserve (attended decision): $(printf '%s' "$_ref_reserve" | tr '\n' ' ')}" \
      "⚠️ Mission iteration did not start: **no usable controller** in Anthropic preferences (\`$PREFS\`) or fallback (\`$CONTROLLER_FALLBACK\`). Per-model detail is in the driver log. \`mission-recovery\` retries automatically; further refusals in this episode are silent to avoid comment spam.${_ref_reserve:+

**Held in reserve** (an attended decision — the loop never spends these):
${_ref_reserve}}"
  fi
  exit 1
fi
# --- REFUSAL NOTICE END ---
rm -f "$BLOCKED_FILE"   # a probe succeeded — the blocked episode (if any) is over

# Controller model CHANGES (transitions only) go into MISSION_ROUTING_NOTE, which the
# controller folds into its iteration digest's Routing line (gate-5-retro.md). They used to be
# their own issue comment — Mark 2026-10-01: model up/downgrade comments were thread spam, and a
# fire that switches model always posts a digest anyway. Fires that never reach an iteration
# (no usable controller, PAUSED) still comment: there is no digest to carry them.
MISSION_ROUTING_NOTE=""
PREV_MODEL=$(cat "$LAST_MODEL_FILE" 2>/dev/null || true)
if [ -n "$CONTROLLER_ID" ] && [ "$CONTROLLER_ID" != "${PREV_MODEL:-}" ] && [ "${MC_RESCREEN:-0}" != 1 ]; then
  printf '%s\n' "$CONTROLLER_ID" > "$LAST_MODEL_FILE"
  if [ -n "${PREV_MODEL:-}" ]; then
    log "controller model change: ${PREV_MODEL} → ${CONTROLLER_ID} (${MODEL_WHY})"
    MISSION_ROUTING_NOTE="controller ${PREV_MODEL} → ${CONTROLLER_ID} (${MODEL_WHY})"
  fi
fi

# ONE-SHOT executor override (2026-07-16, Mark: fleet live-fire tests). If armed, the file's value
# overrides MISSION_EXECUTOR_MODEL for exactly THIS iteration and is deleted on consumption.
# Placed after every early-exit (kill switch, overlap yield, no-model refusal) so a fire that does
# not actually run can never burn the shot. Arm with e.g.:
#   echo "codex:gpt-5.6-sol" > ~/.ailang/state/mission-executor-model-once
if [ -f "$EXEC_ONCE_FILE" ]; then
  once=$(head -1 "$EXEC_ONCE_FILE" 2>/dev/null)
  if [ -n "$once" ] && _mc_is_over_ration "$once"; then
    log "one-shot executor override deferred by quota admission: $once; keeping checked executor $MISSION_EXECUTOR_MODEL"
  else
    rm -f "$EXEC_ONCE_FILE"
    if [ -n "$once" ]; then
      export MISSION_EXECUTOR_MODEL="$once"
      log "one-shot executor override consumed: executor=$once (this iteration only)"
    fi
  fi
fi

# Background-task ceiling (2026-08-08, mission-world iter-65 + V1 iter-167). `claude -p` terminates
# still-running BACKGROUND tasks 600s after the assistant's last turn ends, prints
# "Background tasks still running after 600s; terminating." and exits **rc=0**. The controller
# spawns its planner/executor as a background Agent and stops its turn to wait, so the slot dies
# with a plausible transcript, zero commits, zero charter rows — and NEITHER watchdog fires,
# because rc=0 is a clean exit. Attribution is exact and first-party: 2 hits in this driver's own
# log (/tmp/ailang-mission-control.log lines 3193, 3420) = the 2026-08-07 12:26 fire (iteration
# 159) and the 2026-08-08 09:09 fire (iteration 167 attempt 1); 2 hits in mission-world's log = its
# only 2 orphaned slots in 67 iterations. Zero misses, zero false positives across both missions.
# 0 = wait indefinitely — that is not an UNBOUNDED wait (Standing rule 6): it hands the bound to
# HARD_TIMEOUT (${HARD_TIMEOUT}s, logs "HARD TIMEOUT") and the stall watchdog (idle tree + a
# descendant ≥${STALL_CHILD_AGE}s → "STALL … killing early"), BOTH of which are LOUD. It replaces a
# silent 10-minute rc=0 with two noisy bounds that already exist. A live background agent keeps the
# tree non-idle, so the stall watchdog cannot false-fire on it.
export CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS="${CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS:-0}"

# LANE-DEGRADATION NOTICE — emit the ledger accumulated by the probe loops (see their header).
# HERE, not at the probe: this point is after EVERY early exit (kill switch, overlap yield, dry
# run, no-model refusal) and after the one-shot override, so a fire that does not actually run
# can never post a notice, and the notice names the model the iteration is ABOUT to use rather
# than the one it was configured with. Two channels, mirroring the driver's four existing
# report sites: `ailang messages` (controlplane) + the bookkeeping issue.
# NOT fail-closed on the post: aborting the iteration would make GitHub availability a hard
# dependency of every fire. Instead, a post failure is itself LOUD in the driver log — the one
# thing the old code never was.
if [ -n "$_lane_degraded" ]; then
  # EPISODE-GATED (Mark 2026-08-31: identical per-fire notices train the channel to be ignored —
  # the motoko thread was 10/12 machine boilerplate during one weekend dry-out). Same protocol as
  # BLOCKED_FILE: announce on the FIRST fire of an episode and on any CHANGE, stay quiet while the
  # fingerprint holds, clear the marker the moment the condition heals so the next episode
  # announces again. The fingerprint strips digits so a moving counter (drift, rc) cannot defeat
  # the gate. Suppressed fires still log — the driver log keeps the full series.
  _lane_ep="$STATE_DIR/mission-${MISSION_NAME:-control}-lane-degraded.episode"
  _lane_fp=$(printf '%s' "$_lane_degraded" | tr -d '0-9')
  log "LANE DEGRADED this fire:$(printf '%s' "$_lane_degraded" | tr '\n' ' ')"
  # Every degraded fire's digest says so, even when the controlplane notice is episode-suppressed.
  MISSION_ROUTING_NOTE="${MISSION_ROUTING_NOTE:+${MISSION_ROUTING_NOTE}; }lanes degraded: $(printf '%s' "$_lane_degraded" | sed 's/^- *//' | tr '\n' ';' | sed 's/;$//; s/;/; /g')"
  if [ -f "$_lane_ep" ] && [ "$(cat "$_lane_ep" 2>/dev/null)" = "$_lane_fp" ]; then
    log "lane degradation unchanged this episode — notice suppressed ($_lane_ep)"
  else
    printf '%s' "$_lane_fp" > "$_lane_ep"
    _deg_reserve=$(_mc_reset_hint | sed 's/^/- 💳 /')
    _deg_body="**Executor/planner lane degraded on this fire** — recorded before the iteration ran.
${_lane_degraded}${_deg_reserve:+

**Held in reserve** (an attended decision — the loop never spends these):
${_deg_reserve}}

Controller: \`${MODEL}\` (${MODEL_WHY}). Effective roles now: designer=\`${MISSION_DESIGNER_MODEL}\` planner=\`${MISSION_PLANNER_MODEL}\` executor=\`${MISSION_EXECUTOR_MODEL}\` evaluator=\`${MISSION_EVALUATOR_MODEL}\`.
Driver log: \`${LOG}\`. If this repeats across fires, the lane is down — check the bucket, and check that this mission's plist carries a PATH that reaches the CLI (the World mission lost five iterations to exactly that). Identical notices are suppressed until the degradation changes or heals."
    _mc_notify "Mission ${MISSION_NAME}: executor/planner lane degraded" "$_deg_body" "lane-degradation" messages
  fi
else
  rm -f "$STATE_DIR/mission-${MISSION_NAME:-control}-lane-degraded.episode"
fi

# DRIVER-PIN NOTICE — same site and same reasoning as the lane notice above: after every early
# exit, so a fire that does not run cannot post. Emitted only when the pin actually FAILED, i.e.
# only when stale code really did run. Source-clone drift is reported separately below because it
# is hazardous to interactive sessions; a persisted doubling threshold replaces posting it every
# 90 minutes, which would train the channel to be ignored.
if [ -n "$_pin_degraded" ]; then
  # EPISODE-GATED — same gate and reasoning as the lane notice above (Mark 2026-08-31). The
  # digit-stripped fingerprint means a growing behind-count alone does not re-post; the REASON
  # changing (different clone, different failure) does.
  _pin_ep="$STATE_DIR/mission-${MISSION_NAME:-control}-driver-pin.episode"
  _pin_fp=$(printf '%s' "$_pin_degraded" | tr -d '0-9')
  if [ -f "$_pin_ep" ] && [ "$(cat "$_pin_ep" 2>/dev/null)" = "$_pin_fp" ]; then
    log "driver-pin failure unchanged this episode — notice suppressed ($_pin_ep)"
  else
    printf '%s' "$_pin_fp" > "$_pin_ep"
    _pin_body="**Driver ran UNPINNED on this fire** — recorded before the iteration ran.
${_pin_degraded}

Mission \`${MISSION_NAME}\`. Driver log: \`${LOG}\`. The fire still ran; only its code provenance is
unknown. Fix: reconcile that clone with \`origin/dev\`, or find why the fetch failed. Until then
every fire silently runs whatever that working tree happens to hold — the class \`#558\` tracks,
measured twice (2026-08-03 \`#556\`, 2026-08-12 \`564cc4640\`). Identical notices are suppressed
until the failure changes or the pin recovers."
    _mc_notify "Mission ${MISSION_NAME}: driver ran UNPINNED (code provenance unknown)" "$_pin_body" "driver-pin"
  fi
else
  rm -f "$STATE_DIR/mission-${MISSION_NAME:-control}-driver-pin.episode"
fi

if [ -n "$_pin_drift_degraded" ]; then
  _pin_drift_body="**Pinned driver held, but the source clone drifted** — this fire ran correctly pinned.

Source clone: \`${AILANG_DRIVER_SRC:-$REPO}\`. Drift: **${_pin_drift_degraded} commits behind** \`origin/dev\`.
The hazard is an interactive session started in that clone: it resolves that clone's own
\`.claude/skills/\` and \`design_docs/\`, not the pinned driver's copies. Fix: reconcile
\`${AILANG_DRIVER_SRC:-$REPO}\` with \`origin/dev\`. This notice repeats only when the measured
drift doubles.

\`\$REPO\` is NOT the path to reconcile: pin-root.sh exports MISSION_WORKDIR=<pin worktree> before
re-execing, and REPO is derived from it, so on the pinned pass REPO names the throwaway worktree —
whose drift is 0 by construction. AILANG_DRIVER_SRC is the source clone."
  _mc_notify "Mission ${MISSION_NAME}: pinned source clone drifted (${_pin_drift_degraded} behind)" "$_pin_drift_body" "pin-drift"
fi

if [ -n "$_pin_age_degraded" ]; then
  _pin_age_body="**The driver is executing code ${_pin_age_degraded} commits behind origin/dev.**

Pinned ref: ${AILANG_DRIVER_REF:-origin/dev}. Target SHA: ${AILANG_DRIVER_PINNED:-?}.
Baseline origin/dev SHA: ${AILANG_DRIVER_AGE_BASE_SHA:-?}

Every landed driver/skill fix newer than this pin is NOT in effect.

This notice repeats only when the measured pin age doubles."
  _mc_notify "Mission ${MISSION_NAME}: driver pin is stale (${_pin_age_degraded} behind)" "$_pin_age_body" "pin-age"
fi

# Layer 3 (M-SPAWN-PIN-ENFORCEMENT): export the RESOLVED plan, post-degradation.
# MUST be here and not beside the MISSION_<ROLE>_MODEL exports at 544/569/586/793:
# the codex lane loop rewrites those vars in place at :722 and the pi loop at :770/:779,
# and the one-shot override at :904 — exporting earlier would publish a plan the driver
# then silently changed, which is the exact silent-degradation class this closes.
export MISSION_CONTROL_ACTIVE=1
# One id per fire: keys the D-FLEET-2 dead-lane ledger (tools/launchd/mission-lane-dead.sh),
# so a new fire always starts with every declared lane presumed alive.
MISSION_FIRE_ID="${MISSION_NAME:-mission}-$(date +%s)-$$"; export MISSION_FIRE_ID
# Routing changes on this fire (controller switch, degraded lanes) for the digest's Routing line.
export MISSION_ROUTING_NOTE
# The pinned driver's own tree, for skill steps that call driver tools from a mission
# repo that has none (world, stapledon). NOT AILANG_DRIVER_SRC: that is the source clone,
# which can be far behind what actually runs.
MISSION_DRIVER_ROOT="${MC_DRIVER_ROOT:-}"; export MISSION_DRIVER_ROOT

# --- MISSION SLOT FIRE ENV START ---
# M-MISSION-WORKTREE-SLOTS M3 (design_docs/planned/v0_64_2/m-mission-worktree-slots.md).
# (1) Worktree slots belong to THIS fire: their locks name MISSION_FIRE_ID, i.e. this PID and
# its start time. So the driver, which outlives the controller and every role (V11), releases
# them when it exits, including on TERM/INT/HUP (bash runs EXIT then). A recipe cannot do it:
# each Bash tool call is its own shell, so a recipe trap would release at once (V12). There is
# no other trap in this script to chain with (V13). The PID guard stops a subshell that
# inherits the trap from releasing a running fire's slots. SIGKILL skips the trap; the next
# acquire then reclaims the slots because the owner PID is dead.
MC_SLOT_OWNER_PID=$$
_mc_release_slots() {
  # shellcheck disable=SC2016  # $PPID is the child sh's, expanded there on purpose
  [ "$(exec /bin/sh -c 'echo $PPID')" = "$MC_SLOT_OWNER_PID" ] || return 0
  log "slots: $(/bin/bash "$MC_DRIVER_ROOT/tools/launchd/mission-worktree.sh" release-fire "$MISSION_FIRE_ID" 2>&1 | tail -1)"
}
trap _mc_release_slots EXIT
# (2) Mission Go builds use their own cache (D3, amended by D-FLEET-55 A).
# At the size cap, one guarded pass expires entries older than 72 hours.
: "${HOME=}"
export GOCACHE="$HOME/.cache/ailang-mission-go"
_mc_gocache_decimal() {
  local value="$1" max="$2"
  case "$value" in ''|*[!0-9]*) return 1 ;; esac
  value="${value#"${value%%[!0]*}"}"; value="${value:-0}"
  if [ "${#value}" -gt "${#max}" ] ||
     { [ "${#value}" -eq "${#max}" ] && [[ "$value" > "$max" ]]; }; then return 1; fi
  printf '%s\n' "$value"
}
_mc_gocache_path() {
  local parent="$HOME/.cache" expected="${1%/}/.cache" physical
  if [ -L "$GOCACHE" ]; then echo root-link; return 1; fi
  if [ "$2" = create ] && [ ! -e "$parent" ] && [ ! -L "$parent" ]; then
    mkdir -p "$parent" 2>/dev/null || { echo cache-parent-error; return 1; }
  fi
  if ! physical=$(CDPATH="" cd -P -- "$parent" 2>/dev/null && pwd -P) ||
     [ "$physical" != "$expected" ]; then echo unsafe-cache-parent; return 1; fi
  if [ "$2" = create ] && [ ! -e "$GOCACHE" ]; then
    mkdir -p "$GOCACHE" 2>/dev/null || { echo cache-root-error; return 1; }
  fi
  if ! physical=$(CDPATH="" cd -P -- "$GOCACHE" 2>/dev/null && pwd -P) ||
     [ "$physical" != "$expected/ailang-mission-go" ]; then echo unsafe-cache-root; return 1; fi
}
_mc_gocache_measure() {
  # Update the owning pass's measurement and error together.
  local cmd="$1" rc value=""
  local du_row='^([0-9]+)[[:blank:]]+.+$'
  kib='?'; probe_error=""
  if [ "$cmd" = du ]; then
    _mc_bounded 120 du -sk "$GOCACHE" 9>&-; rc=$?
    if [ "$rc" -eq 0 ] && [[ "$MC_BOUNDED_OUT" != *$'\n'* && "$MC_BOUNDED_OUT" =~ $du_row ]]; then
      value="${BASH_REMATCH[1]}"
    fi
  else
    _mc_bounded 5 df -k "$GOCACHE" 9>&-; rc=$?
    if [ "$rc" -eq 0 ]; then
      value=$(printf '%s\n' "$MC_BOUNDED_OUT" | awk 'NR == 2 && NF >= 6 {v=$4} END {if (NR == 2) print v}')
    fi
  fi
  if [ "$rc" -ne 0 ]; then probe_error="$cmd-failed rc=$rc"
  elif ! kib=$(_mc_gocache_decimal "$value" 9223372036854775807); then kib='?'; probe_error="$cmd-invalid"; fi
}
_mc_gocache_gib() {
  if [ "$1" = '?' ]; then printf '?'; return; fi
  local hundredths=$(( ($1 / 1048576) * 100 + (($1 % 1048576) * 100 + 524288) / 1048576 ))
  printf '%d.%02d' "$((hundredths / 100))" "$((hundredths % 100))"
}
_mc_gocache_pass() {
  export LC_ALL=C
  local physical_home reason rc cap before legacy started trigger root_dev bucket_dev bucket
  local kib='?' probe_error="" MC_BOUNDED_OUT="" after free_after remaining result=ok find_rc=- detail=""
  local -a buckets=()
  case "$HOME" in /*) ;; *) echo 'skip|?|-|reason=invalid-home'; return ;; esac
  if ! physical_home=$(CDPATH="" cd -P -- "$HOME" 2>/dev/null && pwd -P) || [ -z "$physical_home" ]; then
    echo 'skip|?|-|reason=invalid-home'; return
  fi
  if ! reason=$(_mc_gocache_path "$physical_home" create); then echo "skip|?|-|reason=$reason"; return; fi
  mkdir -p "$HOME/.ailang/state" 2>/dev/null; rc=$?
  if [ "$rc" -eq 0 ]; then { exec 9>>"$HOME/.ailang/state/mission-gocache.lock"; } 2>/dev/null; rc=$?; fi
  if [ "$rc" -eq 0 ]; then
    /usr/bin/lockf -t 0 9 2>/dev/null; rc=$?
    if [ "$rc" -eq 75 ]; then echo 'skip|?|-|reason=busy'; return; fi
  fi
  if [ "$rc" -ne 0 ]; then echo "skip|?|-|reason=lock-error rc=$rc"; return; fi

  if ! cap=$(_mc_gocache_decimal "${MISSION_GOCACHE_NOTICE_GB-40}" 8796093022207); then
    echo 'skip|?|-|reason=invalid-cap'; return
  fi
  cap=$((cap * 1048576))
  _mc_gocache_measure du
  if [ -n "$probe_error" ]; then echo "skip|?|-|reason=$probe_error"; return; fi
  before=$kib; legacy=$((before / 1048576))
  if [ "$before" -ge "$cap" ]; then
    started=$(date +%s)
  else
    echo "under|$legacy|-|-"; return
  fi
  _mc_gocache_measure df
  trigger="trigger=cap cap_kib=$cap before_kib=$before before_gib=$(_mc_gocache_gib "$before") free_before_kib=$kib"
  if [ -n "$probe_error" ]; then trigger="$trigger free_before_reason=$probe_error"; fi
  after=$before; free_after=$kib; remaining=yes; reason=trimmed
  if ! root_dev=$(/usr/bin/stat -f %d "$GOCACHE" 2>/dev/null) || [[ ! "$root_dev" =~ ^[0-9]+$ ]]; then
    result=failed; reason="stat-failed"; detail="cache-root"
  else
    for bucket in "$GOCACHE"/[0123456789abcdef][0123456789abcdef]; do
      [ -d "$bucket" ] && [ ! -L "$bucket" ] || continue
      if ! bucket_dev=$(/usr/bin/stat -f %d "$bucket" 2>/dev/null) || [[ ! "$bucket_dev" =~ ^[0-9]+$ ]]; then
        result=failed; reason="stat-failed"; detail="bucket=${bucket##*/}"; break
      fi
      if [ "$bucket_dev" = "$root_dev" ]; then buckets+=("$bucket"); fi
    done
  fi
  if [ "$result" = ok ]; then
    if [ "${#buckets[@]}" -eq 0 ]; then
      result=noop; reason=no-real-buckets; detail="no rescan"
    elif ! reason=$(_mc_gocache_path "$physical_home" check); then
      result=failed; detail="no rescan"
    else
      reason=trimmed
      _mc_bounded 60 /usr/bin/find -P "${buckets[@]}" -xdev -maxdepth 1 -type f \
        \( -name '*-a' -o -name '*-d' \) -mmin +4320 -delete 9>&-
      find_rc=$?; detail=$MC_BOUNDED_OUT
      detail=$(printf '%s' "${detail:0:240}" | tr '[:cntrl:]|' ' ')
      if [ "$find_rc" -eq 124 ]; then
        result=failed; reason=timeout; detail="possibly partial${detail:+ $detail}"
      elif [ "$find_rc" -ne 0 ]; then result=failed; reason=find-failed
      elif [ -n "$detail" ]; then result=failed; reason=find-diagnostic; fi
      _mc_gocache_measure du
      after=$kib
      if [ -n "$probe_error" ]; then
        if [ "$result" = ok ]; then reason="post-${probe_error%% *}"; fi
        result=failed; remaining=unknown; detail="${detail:+$detail; }post-$probe_error"
      elif [ "$after" -lt "$cap" ]; then remaining=no; fi
      _mc_gocache_measure df
      free_after=$kib
      if [ -n "$probe_error" ]; then detail="${detail:+$detail; }free-after-$probe_error"; fi
    fi
  fi
  printf 'pass|%s|%s|result=%s rc=%s reason=%s after_kib=%s after_gib=%s free_after_kib=%s elapsed_s=%s remaining=%s%s\n' \
    "$legacy" "$trigger" "$result" "$find_rc" "$reason" "$after" "$(_mc_gocache_gib "$after")" "$free_after" \
    "$(( $(date +%s) - started ))" "$remaining" "${detail:+ detail=$detail}"
}
_mc_gocache_report() {
  local record rc class legacy trigger outcome title=""
  local shape='^[^|]+[|]([0-9]+|\?)[|][^|]+[|][^|]+$'
  # This command substitution owns fd 9. Logs and notices happen after it closes.
  record=$(_mc_gocache_pass); rc=$?
  if [ "$rc" -eq 0 ] && [[ "$record" != *$'\n'* && "$record" =~ $shape ]]; then
    IFS='|' read -r class legacy trigger outcome <<< "$record"
    case "$class:$trigger:$outcome" in
      under:-:-|skip:-:reason=*|pass:trigger=cap\ *:result=*) ;;
      *) class=invalid; legacy='?' ;;
    esac
  else
    class=invalid; legacy='?'
  fi
  log "mission GOCACHE: $GOCACHE = $legacy GB"
  case "$class" in
    under) ;;
    skip) log "mission GOCACHE trim: skip $outcome" ;;
    pass)
      log "mission GOCACHE trim: $trigger"
      log "mission GOCACHE trim: $outcome"
      case "$outcome" in
        'result=failed '*) title="trim failed" ;;
        *' remaining=yes'|*' remaining=yes detail='*) title="still at or above cap" ;;
      esac
      if [ -n "$title" ]; then
        _mc_notify "Mission ${MISSION_NAME}: mission Go cache $title" \
          "GOCACHE=$GOCACHE, retention window 72 hours. $trigger. $outcome. Inspect the driver log and the Go build working set if pressure persists." \
          "mission-gocache" messages
      fi ;;
    *) log "mission GOCACHE trim: skip reason=invalid-result rc=$rc" ;;
  esac
}
_mc_gocache_report
# (3) Prune finished per-iteration state scratch dirs ($STATE_DIR/${MISSION_NAME}-iter*).
# Measured 2026-12-04: 74 unpruned world-iterN dirs (private go-cache + plan-scratch copies)
# grew ~/.ailang/state to 337 GB (97% disk full). Runs here — after the mission overlap lock
# and before the controller starts — so no active fire of this mission can be touched, and only
# matches this mission's own "${MISSION_NAME}-iter*" directories. Keeps the newest
# MISSION_ITER_STATE_KEEP (default 2) dirs plus anything modified within the last
# MISSION_ITER_STATE_MIN_AGE_H hours (default 24); chmod u+w handles read-only go-mod trees.
# Keep-marker (ticket prune:iter-state-deletes-live-plan-scratch, world 535): a dir's mtime moves
# only when an entry directly in it is added or removed, so a multi-fire plan's scratch that later
# fires only read aged out mid-plan (world-iter528/plan-scratch). A regular file
# "<dir>/.mission-keep" whose own mtime is within MISSION_ITER_STATE_MARK_MAX_AGE_H hours
# (default 72) keeps an otherwise-pruned dir, at most MISSION_ITER_STATE_MARK_MAX (default 2) per
# mission, newest marker first. Both bounds hold the 337 GB failure off: a forgotten marker lapses,
# and a controller that marks every fire keeps two extra dirs, not all of them. Dirs kept by the
# newest-N or 24 h rules never use a marker slot. A future-dated marker is ignored.
_mc_prune_iter_rm() {
  chmod -R u+w "$1" 2>/dev/null || true
  rm -rf "$1" 2>/dev/null
}
_mc_prune_iter_state() {
  local st="${STATE_DIR:-$HOME/.ailang/state}" name="${MISSION_NAME:-}"
  local keep="${MISSION_ITER_STATE_KEEP:-2}" min_age_h="${MISSION_ITER_STATE_MIN_AGE_H:-24}"
  local mark_h="${MISSION_ITER_STATE_MARK_MAX_AGE_H:-72}" mark_max="${MISSION_ITER_STATE_MARK_MAX:-2}"
  [ -n "$name" ] && [ -d "$st" ] || return 0
  case "$keep" in ''|*[!0-9]*) keep=2 ;; esac
  case "$min_age_h" in ''|*[!0-9]*) min_age_h=24 ;; esac
  case "$mark_h" in ''|*[!0-9]*) mark_h=72 ;; esac
  case "$mark_max" in ''|*[!0-9]*) mark_max=2 ;; esac
  local now cutoff mark_cutoff
  now=$(date +%s)
  cutoff=$(( now - min_age_h * 3600 ))
  mark_cutoff=$(( now - mark_h * 3600 ))
  local -a pairs=() marked=()
  local d mtime m mm
  for d in "$st/${name}-iter"*; do
    [ -d "$d" ] && [ ! -L "$d" ] || continue
    mtime=$(stat -f '%m' "$d" 2>/dev/null || stat -c '%Y' "$d" 2>/dev/null || echo "$now")
    case "$mtime" in ''|*[!0-9]*) mtime="$now" ;; esac
    pairs+=( "$(printf '%012d %s' "$mtime" "$d")" )
  done
  [ "${#pairs[@]}" -gt "$keep" ] || return 0
  local sorted line idx=0 pruned=0 kept=0
  sorted=$(printf '%s\n' "${pairs[@]}" | sort -r)
  while IFS= read -r line; do
    [ -n "$line" ] || continue
    mtime=${line%% *}; mtime=$((10#$mtime))
    d=${line#* }
    idx=$((idx + 1))
    if [ "$idx" -le "$keep" ] || [ "$mtime" -gt "$cutoff" ]; then
      kept=$((kept + 1))
      continue
    fi
    m="$d/.mission-keep"
    if [ -f "$m" ] && [ ! -L "$m" ]; then
      mm=$(stat -f '%m' "$m" 2>/dev/null || stat -c '%Y' "$m" 2>/dev/null || echo 0)
      case "$mm" in ''|*[!0-9]*) mm=0 ;; esac
      if [ "$mm" -gt "$now" ]; then
        log "iter-state: ignored the .mission-keep marker on ${d##*/} (dated in the future)"
      elif [ "$mm" -gt "$mark_cutoff" ]; then
        marked+=( "$(printf '%012d %s' "$mm" "$d")" )
        continue
      else
        log "iter-state: ignored the .mission-keep marker on ${d##*/} (touched $(( (now - mm) / 3600 )) h ago, over ${mark_h} h)"
      fi
    fi
    if _mc_prune_iter_rm "$d"; then
      pruned=$((pruned + 1))
    fi
  done <<EOF_PRUNE
$sorted
EOF_PRUNE
  if [ "${#marked[@]}" -gt 0 ]; then
    idx=0
    sorted=$(printf '%s\n' "${marked[@]}" | sort -r)
    while IFS= read -r line; do
      [ -n "$line" ] || continue
      mm=${line%% *}; mm=$((10#$mm))
      d=${line#* }
      idx=$((idx + 1))
      if [ "$idx" -le "$mark_max" ]; then
        kept=$((kept + 1))
        log "iter-state: kept ${d##*/} by its .mission-keep marker (touched $(( (now - mm) / 3600 )) h ago, lapses after ${mark_h} h)"
        continue
      fi
      log "iter-state: ignored the .mission-keep marker on ${d##*/} (over the cap of ${mark_max} marked dirs)"
      if _mc_prune_iter_rm "$d"; then
        pruned=$((pruned + 1))
      fi
    done <<EOF_MARKED
$sorted
EOF_MARKED
  fi
  if [ "$pruned" -gt 0 ]; then
    log "iter-state: pruned $pruned ${name}-iter* dirs (kept $kept)"
  fi
}
_mc_prune_iter_state
# --- MISSION SLOT FIRE ENV END ---

# --- MISSION IDLE SNAPSHOT START ---
# driver:idle-fire-writes-full-block-report, evaluator finding (fleet iteration 91): the
# controller's `--record` used to fingerprint the inputs at the END of a 1-2 h fire, so an
# attended ruling landing at minute 30 — which the controller read at Gate 0 and never acted
# on — was baked into the record, and the next fires matched it and skipped for up to 24 h.
# Snapshot the inputs HERE instead: after the overlap guard and the dry-run exit (a yielding
# fire must not overwrite a running fire's snapshot; a dry run writes no state), after
# MISSION_FIRE_ID exists, before the controller starts. This covers product and fleet fires.
# `--record` only promotes the snapshot after Gate 5 eligibility is met, including fleet's
# independent NONE verdict. It promotes only the snapshot
# whose fire= matches this fire. A failed snapshot leaves none, so the fire cannot record.
if [ -n "${MISSION_NAME:-}" ] && [ "$MISSION_NAME" != triage ] \
   && [ -z "${AILANG_MISSION_WORK_ITEM:-}" ]; then
  rm -f "$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint.pending"
  IDLE_STATE_DIR="$STATE_DIR" _mc_bounded 180 /bin/bash "$MC_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh" --snapshot < /dev/null; _mi_rc=$?
  if [ "$_mi_rc" -eq 0 ] && [ -f "$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint.pending" ]; then
    log "$MISSION_NAME: idle snapshot taken for $MISSION_FIRE_ID ($(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1))"
  else
    rm -f "$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint.pending"
    log "$MISSION_NAME: no idle snapshot this fire (rc=$_mi_rc: $(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1)) — a no-pick verdict cannot be recorded"
  fi
fi
# --- MISSION IDLE SNAPSHOT END ---
_mc_export_mission_registry
# The over-ration buckets travel with the resolved plan, so resolve-role-spawn.sh can
# refuse a role recipe the driver itself would have refused (see that script's gate).
MISSION_OVER_RATION=$(_mc_spawn_over_ration); export MISSION_OVER_RATION
for _role in DESIGNER PLANNER EXECUTOR EVALUATOR; do
  _mv="MISSION_${_role}_MODEL"; _rv="${!_mv:-}"
  printf -v "MISSION_${_role}_RESOLVED" '%s' "$_rv"; export "MISSION_${_role}_RESOLVED"
  case "$_rv" in
    *:*) printf -v "MISSION_${_role}_PATH" '%s' 'recipe' ;;
    "")  printf -v "MISSION_${_role}_PATH" '%s' 'unset'  ;;
    *)   printf -v "MISSION_${_role}_PATH" '%s' 'agent-tool' ;;
  esac
  export "MISSION_${_role}_PATH"
done
unset _role _mv _rv

log "=== mission iteration starting (controller=$CONTROLLER_ID via ${MODEL_WHY}, timeout=${HARD_TIMEOUT}s | bg-wait-ceiling=${CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS}ms | roles: designer=$MISSION_DESIGNER_MODEL planner=$MISSION_PLANNER_MODEL executor=$MISSION_EXECUTOR_MODEL evaluator=$MISSION_EVALUATOR_MODEL) ==="

# MISSION SCOPE GUARD (M-HARNESS-MISSION-LOOP, HD-4). Product loops may not push loop-harness
# paths (they file `ailang mission ticket` instead); the fleet loop may not push language-core
# paths. Enabled through git's env config so no repo config changes and attended sessions (no
# MISSION_NAME) never see it. Appended after any GIT_CONFIG_* entries already in the env.
_gc_n="${GIT_CONFIG_COUNT:-0}"
export "GIT_CONFIG_KEY_${_gc_n}=core.hooksPath" "GIT_CONFIG_VALUE_${_gc_n}=$MC_DRIVER_ROOT/tools/launchd/githooks"
export GIT_CONFIG_COUNT=$((_gc_n + 1)) MISSION_NAME
unset _gc_n
log "scope guard: git pre-push hooks from $MC_DRIVER_ROOT/tools/launchd/githooks (MISSION_NAME=$MISSION_NAME)"

# The skill path is given ABSOLUTE. A relative `.claude/skills/...` only resolves in the
# ailang repo; world and stapledon run in their own repos, where claude finds the skill via
# ~/.claude/skills but a pi or codex controller reads the sentence literally. Measured
# 2026-09-28: a pi glm-5.3 controller in stapledons-godot could not find it, ran
# `find ~ -maxdepth 6` to look, and that command never returned (killed 50 min later).
MC_SKILL_PATH="$REPO/.claude/skills/mission-control/SKILL.md"
[ -f "$MC_SKILL_PATH" ] || MC_SKILL_PATH="$HOME/.claude/skills/mission-control/SKILL.md"
if [ -f "$MC_SKILL_PATH" ]; then
  MC_SKILL_PATH=$(cd "$(dirname "$MC_SKILL_PATH")" && pwd -P)/SKILL.md
else
  log "WARNING: mission-control skill not found at \$REPO/.claude/skills or ~/.claude/skills — the controller prompt names a path that does not exist"
fi
# --- PROMPT ROLE SENTENCE START ---
# The role sentence is per-mission (M-TRIAGE-MISSION Part B). Every mission except triage gets
# the designer/planner/executor/evaluator sentence BYTE-IDENTICAL to before the split —
# test_mission_prompt_role.sh pins it against a golden. Triage runs no inner loop: it spawns
# read-only verifiers and a different-vendor judge (resources/gate-3-triage.md). Both keep
# generator-not-equal-judge as a requirement, not a preference.
MC_PROMPT_HEAD="Run one mission-control iteration: invoke the mission-control skill for \
${MISSION_DOC} and follow its gates. You are a scheduled run; \
there is no human present — park anything needing human input and report via \
ailang messages and the GitHub bookkeeping issue, per the skill. \
The authoritative runtime instructions are ${MC_SKILL_PATH}; \
read and follow that file even when the controller provider is Codex. "
if [ "${MISSION_NAME:-}" = triage ]; then
MC_PROMPT_ROLES="This prompt carries the operator's standing request for this run, written in advance \
because the run is unattended: USE THE AGENT TOOL to spawn read-only VERIFIER agents and a \
JUDGE from a different vendor exactly as the skill's resources/gate-3-triage.md specifies \
(verifiers on the executor role, the judge on the evaluator role). Do NOT spawn designer, \
planner or executor roles for code work: this mission runs no inner loop, and it never \
approves, rejects or merges. Treat that as the user asking for sub-agents, so any standing \
instruction to avoid the Agent tool unless the user asks is satisfied here and does not apply. \
The judge in particular is REQUIRED: generator-not-equal-judge is a non-negotiable property \
of this loop, so no action and no VERIFIED attestation may rest on the verifier's or the \
controller's own verdict, and the judge must not share a vendor with the verifier. If a role \
genuinely cannot be spawned, record WHICH role, the error, and the fallback you used in the \
routing block; do not silently proceed without a judge."
else
MC_PROMPT_ROLES="This prompt carries the operator's standing request for this run, written in advance \
because the run is unattended: USE THE AGENT TOOL to spawn the designer, planner, executor \
and evaluator roles exactly as the skill's routing table specifies. Treat that as the user \
asking for sub-agents, so any standing instruction to avoid the Agent tool unless the user \
asks is satisfied here and does not apply. The evaluator in particular is REQUIRED: \
generator-not-equal-judge is a non-negotiable property of this loop, and an iteration that \
lands work on the controller's own verdict has no independent review at all. If a role \
genuinely cannot be spawned, record WHICH role, the error, and the fallback you used in \
the routing block; do not silently proceed without a judge."
fi
PROMPT="${MC_PROMPT_HEAD}${MC_PROMPT_ROLES}"
# --- PROMPT ROLE SENTENCE END ---
# --- IDLE RESCREEN PROMPT START ---
# Self-contained: the re-screen must not load the mission-control skill. The driver parses the
# verdict line (IDLE RESCREEN VERDICT) and records a NO itself; the controller writes nothing.
if [ "${MC_RESCREEN:-0}" = 1 ]; then
  PROMPT="Fleet idle re-screen (ruling D-FLEET-54 = A). You are an unattended scheduled run with a \
hard ${HARD_TIMEOUT}-second budget; no human is present. This is NOT a mission-control iteration: do \
not read or invoke the mission-control skill, do not spawn agents, do not edit, commit or push \
anything, do not open, merge or comment on any PR or issue, and do not send ailang messages. \
Every fleet idle input (the open-ticket set with slots_lost and last_seen, decision-ledger \
statuses, allowlisted directives, the unread mission-fleet inbox, and dev's required checks while \
a fleet PR is open) is identical to the fire that last judged NONE, ${MC_RESCREEN_AGE_D:-7} days ago. \
Answer one question: is any open fleet ticket now workable even though those inputs are \
unchanged? What can change outside them: a commit landed on origin/dev, a non-fleet PR merged or \
closed, a lane or quota recovered, or a ticket's own stated wait (a date, a release, another \
item) has passed. A ticket that waits on an OPEN ledger row or on a human is not workable. \
Read-only, from ${REPO}: (1) ailang mission ticket open --json; (2) the newest NONE entry in \
${MISSION_DOC%.md}-log.md (grep -n 'NONE' on its '## ' headings, then read that entry) for why \
each ticket was unworkable; (3) git fetch -q origin dev, then git log --oneline \
--since='$(( ${MC_RESCREEN_AGE_D:-7} + 1 )) days ago' origin/dev, plus gh pr list / gh pr view as \
needed, to test each ticket's blocker against what changed. If unsure, answer YES: a YES costs \
one full fire later, a wrong NO hides work until an input changes. Finish with exactly one plain \
line, unformatted, as the last line of your reply: either RESCREEN-VERDICT: NO or \
RESCREEN-VERDICT: YES <ticket signature> - <one-sentence reason>. Write that token nowhere else."
fi
# --- IDLE RESCREEN PROMPT END ---

# One pi session per FIRE (not per attempt): see the pi spawn in _mc_run_once.
MC_PI_SESSION_ID="mission-${MISSION_NAME}-$(date +%s)-$$"
MC_PI_RESUME_PROMPT="Your previous turn in this mission-control iteration was cut off by a \
transient provider error. Continue the SAME iteration from where you stopped: do not \
restart gates you have already completed or re-launch roles that are already running — \
check their output files first. The original instructions are earlier in this session."

# Resolve the heartbeat/history state root once. Every producer and consumer below
# uses this value so the helper/driver seam cannot drift between attempts.
# --- HEARTBEAT STATE DIR START ---
_mc_slot_state="${AILANG_STATE_DIR:-$STATE_DIR}"
# --- HEARTBEAT STATE DIR END ---

# --- TRANSCRIPT SCAN MARKER START ---
_mc_scan_marker="$_mc_slot_state/mission-${MISSION_NAME}-transcript-scan-${MISSION_FIRE_ID}.since"
_mc_scan_ready=0
if { mkdir -p "$_mc_slot_state" && : > "$_mc_scan_marker"; } 2>/dev/null; then
  _mc_scan_baseline="${_mc_scan_marker}.baseline"
  _mc_scan_ready=1
  if _mc_bounded 30 /bin/bash \
    "$MC_DRIVER_ROOT/tools/launchd/transcript-secret-scan.sh" \
    --snapshot-out "$_mc_scan_baseline"; then
    :
  else
    rm -f "$_mc_scan_baseline" "${_mc_scan_baseline}.tmp"
    log "transcript scan: metadata snapshot unavailable; whole-file fallback will run after fire"
  fi
else
  log "transcript scan: INSTRUMENT FAILURE creating per-fire marker"
fi
# --- TRANSCRIPT SCAN MARKER END ---

_mc_uuid() {
  /usr/bin/uuidgen 2>/dev/null ||
    python3 -c 'import uuid; print(uuid.uuid4())' 2>/dev/null
}

_mc_claude_session_prepare() {
  MC_CLAUDE_SESSION_ARGS=()
  if [ "$CONTROLLER_PROVIDER" = "claude" ]; then
    # Claude retries start fresh; set the id before launch and watchdog forks.
    MC_CLAUDE_SESSION_ID=$(_mc_uuid) || MC_CLAUDE_SESSION_ID=""
    log "Claude session id: ${MC_CLAUDE_SESSION_ID:-unavailable (early stall kill disabled)}"
    [ -z "$MC_CLAUDE_SESSION_ID" ] || MC_CLAUDE_SESSION_ARGS=(--session-id "$MC_CLAUDE_SESSION_ID")
  else
    MC_CLAUDE_SESSION_ID=""
  fi
}

# _mc_run_once → runs the selected provider with BOTH watchdogs, waits, sets global RC.
# Watchdogs are per-attempt (fresh PIDs each retry).
# shellcheck disable=SC2030,SC2031 # Scope exports intentionally belong only to each child.
_mc_run_once() {
  # --- ATTEMPT HEARTBEAT START ---
  MISSION_ATTEMPT="$attempt"
  export MISSION_ATTEMPT
  mkdir -p "$_mc_slot_state"
  _mc_heartbeat="$_mc_slot_state/mission-${MISSION_NAME}-heartbeat" # mission-heartbeat, namespaced
  _mc_history="$_mc_slot_state/mission-${MISSION_NAME}-slot-verdicts.log"
  _mc_hard_trigger="$_mc_slot_state/mission-${MISSION_NAME}-attempt-${MISSION_ATTEMPT}-driver-$$-hard-trigger"
  _mc_stall_trigger="$_mc_slot_state/mission-${MISSION_NAME}-attempt-${MISSION_ATTEMPT}-driver-$$-stall-trigger"
  rmdir "$_mc_hard_trigger" "$_mc_stall_trigger" 2>/dev/null || true
  printf '%s\t%s\tfired\t%s\t\n' "$(date +%s)" "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$MISSION_ATTEMPT" > "$_mc_heartbeat"
  # --- ATTEMPT HEARTBEAT END ---
  _mc_claude_session_prepare
  # --- CODEX CONTROLLER EXEC START ---
  if [ "$CONTROLLER_PROVIDER" = "codex" ]; then
    # codex's shell_environment_policy (inherit=core on the rig) strips the driver's exports from
    # the controller's shells; forward the role env + scope guard per-variable (lib/codex-env-args.sh).
    # ${arr[@]+…} because an empty array under `set -u` aborts in bash 3.2.
    # --- SECRETS SCOPE CODEX CHILD START ---
    (
    export AILANG_SECRETS_LANE=codex-controller MISSION_DRIVER_ROOT="$MC_DRIVER_ROOT"
    mc_secrets_scope_apply "$AILANG_SECRETS_LANE" 2>>"$LOG" || exit $?
    # --- SECRETS SCOPE CODEX CHILD END ---
    MC_CODEX_ENV_ARGS=()
    mc_codex_env_args 2>>"$LOG" || exit $?
    mc_codex_exec ${MC_CODEX_ENV_ARGS[@]+"${MC_CODEX_ENV_ARGS[@]}"} --skip-git-repo-check \
      --dangerously-bypass-approvals-and-sandbox \
      --model "$MODEL" -C "$REPO" "$PROMPT" >>"$LOG" 2>&1
    ) &
  # --- CODEX CONTROLLER EXEC END ---
  elif [ "$CONTROLLER_PROVIDER" = "pi" ]; then
    # Last-resort rungs (Mark 2026-08-31): a pi-driven GLM controller is weaker than
    # opus/codex but keeps the loop breathing through a joint Anthropic+codex dry-out —
    # a degraded iteration that parks honestly beats a refused fire. Tools stay ON
    # (unlike the probe) — the controller's job IS shell work. Text mode, not
    # --mode json: pi's message_update replay is quadratic in emitted tokens and this
    # log is append-only. cwd via subshell — pi has no -C/--cwd equivalent here, and
    # the parent shell's cwd must not move (the driver's own paths are relative-safe
    # but the overlap guard's pidfile is not re-derived).
    # Session kept (no --no-session): a controller run's transcript is forensic
    # evidence the observatory can import; only probes suppress sessions.
    # < /dev/null IS LOAD-BEARING. pi waits on stdin even with -p, and hangs
    # FOREVER if stdin never reaches EOF — no output, no network connection, no
    # children, 0% CPU, main thread parked in uv__io_poll/kevent.
    #
    # Measured 2026-09-22 in ailang-world, the same command with a trivial prompt:
    #   stdin inherited  -> 0 bytes, still alive at 3m, 0.0% CPU
    #   stdin </dev/null -> "ok", exited cleanly
    #
    # It cost World three consecutive iterations overnight (23:33, 03:36, 07:34),
    # each killed by the stall watchdog at ~50 minutes with the identical
    # signature `flat prog=… cpu=0`. The watchdog was RIGHT every time; the
    # controller had genuinely never written a byte.
    #
    # The probe above does not hit this because --no-tools takes a different
    # startup path, which is exactly why a green probe never predicted a hung
    # controller: the probe and the thing it certifies are not the same program.
    #
    # -e controller-bash-cap.ts: pi's bash tool has no default timeout; this caps each
    # command at 540s so a wait or a wedged command returns inside the stall watchdog's
    # 600s window instead of getting the controller killed (world iter-208, 2026-09-29).
    # --session-id: fixed per fire, so a transient retry REOPENS this session and the
    # model continues from where the provider dropped it (pi opens an existing id,
    # creates a missing one).
    _mc_pi_prompt="$PROMPT"
    _mc_pi_session_exists "$MC_PI_SESSION_ID" && _mc_pi_prompt="$MC_PI_RESUME_PROMPT"
    # Controller-only protocol note (ticket gate0:session-protocol-deadlock:agent-policy-unset):
    # sent as --append-system-prompt AND as the first lines of -p. lib/pi-controller-note.sh has the why.
    # shellcheck source=/dev/null
    . "$MC_DRIVER_ROOT/tools/launchd/lib/pi-controller-note.sh"
    _mc_pi_note=$(_mc_pi_controller_note)
    _mc_pi_prompt="$_mc_pi_note"$'\n\n'"$_mc_pi_prompt"
    # Each extension once (lib/pi-ext-args.sh): global + repo copies otherwise conflict.
    . "$MC_DRIVER_ROOT/tools/launchd/lib/pi-ext-args.sh"
    _mc_pi_ext=(); while IFS= read -r _l; do _mc_pi_ext+=("$_l"); done < <(_mc_pi_ext_args "$REPO")
    # The note's system-prompt copy (same ticket; the -p prefix above is the other copy).
    # --- SECRETS SCOPE PI CHILD START ---
    (
      export AILANG_SECRETS_LANE=pi-controller MISSION_DRIVER_ROOT="$MC_DRIVER_ROOT"
      unset BASH_ENV
      mc_secrets_scope_apply "$AILANG_SECRETS_LANE" || exit $?
    # --- SECRETS SCOPE PI CHILD END ---
    cd "$REPO" && exec pi --model "$MODEL" ${_mc_pi_ext[@]+"${_mc_pi_ext[@]}"} -e "$MC_DRIVER_ROOT/tools/pi-extensions/controller-bash-cap.ts" --append-system-prompt "$_mc_pi_note" --session-id "$MC_PI_SESSION_ID" -p "$_mc_pi_prompt" < /dev/null ) >>"$LOG" 2>&1 &
  elif [ "$CONTROLLER_PROVIDER" = "agy" ]; then
    # AGY Neon controller lane (Mark, attended 2026-12-08): runs the full controller
    # iteration through `ailang exec agy` under the agy-controller secrets scope.
    # --- SECRETS SCOPE AGY CHILD START ---
    (
    export AILANG_SECRETS_LANE=agy-controller MISSION_DRIVER_ROOT="$MC_DRIVER_ROOT"
    mc_secrets_scope_apply "$AILANG_SECRETS_LANE" 2>>"$LOG" || exit $?
    # --- SECRETS SCOPE AGY CHILD END ---
    exec ailang exec agy --model "$MODEL" --workspace "$REPO" --timeout "${HARD_TIMEOUT}s" "$PROMPT" < /dev/null >>"$LOG" 2>&1
    ) &
  else
    # --- SECRETS SCOPE CLAUDE CHILD START ---
    (
    export AILANG_SECRETS_LANE=claude-controller MISSION_DRIVER_ROOT="$MC_DRIVER_ROOT"
    mc_secrets_scope_apply "$AILANG_SECRETS_LANE" 2>>"$LOG" || exit $?
    # --- SECRETS SCOPE CLAUDE CHILD END ---
    # exec: $! must stay the controller PID, not this subshell (_mc_stalled skips its root and
    # counts older descendants as long children; _mc_rusage_snapshot keys on the root).
    exec claude -p "$PROMPT" \
      ${MC_CLAUDE_SESSION_ARGS[@]+"${MC_CLAUDE_SESSION_ARGS[@]}"} \
      ${MC_CLAUDE_TOOL_ARGS[@]+"${MC_CLAUDE_TOOL_ARGS[@]}"} \
      --model "$MODEL" \
      --permission-mode bypassPermissions \
      >>"$LOG" 2>&1
    ) &
  fi
  CONTROLLER_PID=$!
  printf '%s\n' "$CONTROLLER_PID" > "$PIDFILE"   # overlap guard reads this (per-attempt: retries refresh it)

  # Watchdog: TERM at the wall limit, KILL 60s later. (No GNU timeout on macOS.)
  (
    sleep "$HARD_TIMEOUT"
    if kill -0 "$CONTROLLER_PID" 2>/dev/null; then
      # mkdir arbitrates atomically with the parent cancelling this attempt.
      mkdir "$_mc_hard_trigger" 2>/dev/null || exit 0
      echo "[$(date '+%F %H:%M:%S')] HARD TIMEOUT ${HARD_TIMEOUT}s — killing $CONTROLLER_PID" >>"$LOG"
      _mc_kill_tree "$CONTROLLER_PID" 60
    fi
  ) &
  WATCHDOG_PID=$!

  # Stall watchdog: after the grace window, sample for the wedged-tool fingerprint
  # (no progress + a descendant alive ≥ STALL_CHILD_AGE). STALL_SAMPLES consecutive
  # hits → kill early so the slot recycles instead of idling to HARD_TIMEOUT. hits
  # resets on ANY arm showing movement, so live work is never killed — and the
  # progress arms make that a property the suite can kill a mutant on (2026-09-02).
  (
    sleep "$STALL_GRACE"
    hits=0
    while kill -0 "$CONTROLLER_PID" 2>/dev/null; do
      if _mc_stalled "$CONTROLLER_PID"; then hits=$((hits + 1)); else hits=0; fi
      if [ "$hits" -ge "$STALL_SAMPLES" ]; then
        mkdir "$_mc_stall_trigger" 2>/dev/null || exit 0
        echo "[$(date '+%F %H:%M:%S')] STALL: $CONTROLLER_PROVIDER $CONTROLLER_PID made NO PROGRESS across $STALL_SAMPLES samples ($((STALL_SAMPLES * STALL_INTERVAL))s) with a descendant alive ≥${STALL_CHILD_AGE}s — killing early [${_MC_STALL_WHY:-unknown}]" >>"$LOG"
        _mc_kill_tree "$CONTROLLER_PID" 30
        break
      fi
      sleep "$STALL_INTERVAL"
    done
  ) &
  STALL_PID=$!

  wait "$CONTROLLER_PID"; RC=$?
  local _mc_hard_active=0 _mc_stall_active=0
  if mkdir "$_mc_hard_trigger" 2>/dev/null; then
    kill "$WATCHDOG_PID" 2>/dev/null
  else
    _mc_hard_active=1
  fi
  if mkdir "$_mc_stall_trigger" 2>/dev/null; then
    kill "$STALL_PID" 2>/dev/null
  else
    _mc_stall_active=1
  fi
  [ "$_mc_hard_active" -eq 1 ] && wait "$WATCHDOG_PID"
  [ "$_mc_stall_active" -eq 1 ] && wait "$STALL_PID"
  rmdir "$_mc_hard_trigger" "$_mc_stall_trigger" 2>/dev/null || true
  return "$RC"
}

# Snapshot the mission log's last record heading before the run, so the rc!=0
# notice below can tell "iteration lost" from "iteration recorded itself, then a
# watchdog killed a lingering child" (iter-145, 2026-08-05: report landed 14:35,
# SIGTERM 14:41, and the FAILED comment sent a human to re-check landed work).
# driver:late-kill-misreads-ff-pulled-record-as-landed: a fast-forward can change
# the last heading by importing an earlier fire's record, so attribute the line before reporting a late kill.
MISSION_LOG_FILE="${MISSION_DOC%.md}-log.md"
pre_last_record=$(grep '^## ' "$MISSION_LOG_FILE" 2>/dev/null | tail -1)

# Run with transient-retry. On a non-zero exit that is NOT a deliberate watchdog
# kill (143/137) AND whose THIS-attempt output carries a transient signature,
# back off and re-run — up to TRANSIENT_RETRIES total attempts.
attempt=1
_mc_rewalks=0
while : ; do
  logpos=$(wc -l < "$LOG" 2>/dev/null || echo 0)
  _mc_run_once; RC=$?
  [ "$RC" -eq 0 ] && break
  case "$RC" in 143|137) break ;; esac   # watchdog kill — never retry
  # Runtime bucket exhaustion is checked FIRST, because it is the one failure a
  # same-model retry cannot fix: the rung is spent, not congested.
  if tail -n +$((logpos + 1)) "$LOG" 2>/dev/null | grep -qE "$RUNTIME_QUOTA_SIG"; then
    _mc_demote "$CONTROLLER_ID"
    _mc_prev_controller="$CONTROLLER_ID"
    log "RUNTIME BUCKET LIMIT on $_mc_prev_controller — probe passed but the real call did not; demoting for this fire"
    # A re-screen never re-walks: its prompt is not a mission iteration. No record; next fire runs in full.
    [ "${MC_RESCREEN:-0}" != 1 ] || break
    if [ "$_mc_rewalks" -lt "$RUNTIME_QUOTA_REWALKS" ] && select_model \
       && [ "$CONTROLLER_ID" != "$_mc_prev_controller" ]; then
      _mc_rewalks=$((_mc_rewalks + 1))
      attempt=$((attempt + 1))
      log "controller re-walk $_mc_rewalks/$RUNTIME_QUOTA_REWALKS: $_mc_prev_controller → $CONTROLLER_ID (previous rung's bucket is spent)"
      continue
    fi
    # D-4: nothing left to walk to. PAUSE rather than crash-loop — the slot is
    # not spent on a run that cannot succeed, and the pause is announced, because
    # a fleet that stops silently is indistinguishable from one that is working.
    MC_PAUSED=1
    log "PAUSE: every controller rung is unusable or spent (demoted:$MC_DEMOTED) — not burning the slot on a doomed run"
    _mc_notify "Mission ${MISSION_NAME}: PAUSED — no capacity" \
      "Every controller rung is unusable or its bucket is spent. Demoted this fire:$MC_DEMOTED. The fleet is not working until a bucket refills or a lane is restored. Log: $LOG" \
      "pause" || true
    break
  fi
  if [ "$attempt" -lt "$TRANSIENT_RETRIES" ] \
     && tail -n +$((logpos + 1)) "$LOG" 2>/dev/null | grep -qiE "$TRANSIENT_SIG"; then
    # --- RETRY HISTORY START ---
    _mc_retry_last=$(tail -1 "$_mc_slot_state/mission-${MISSION_NAME}-heartbeat" 2>/dev/null | awk -F '\t' '{print $3}')
    _mc_retry_iso=$(date -u '+%Y-%m-%dT%H:%M:%SZ')
    _mc_retry_history="$_mc_slot_state/mission-${MISSION_NAME}-slot-verdicts.log"
    _mc_retry_elapsed=$(( $(date +%s) - START_EPOCH ))
    printf '%s verdict=RETRIED at=%s rc=%s attempt=%s/%s elapsed_s=%s stamps=%s controller=%s\n' \
      "$_mc_retry_iso" "${_mc_retry_last:-fired}" "$RC" "$attempt" "$TRANSIENT_RETRIES" \
      "$_mc_retry_elapsed" "$(wc -l < "$_mc_slot_state/mission-${MISSION_NAME}-heartbeat" 2>/dev/null || echo 0)" "$CONTROLLER_ID" >> "$_mc_retry_history"
    tail -n 200 "$_mc_retry_history" > "${_mc_retry_history}.tmp.$$" && mv "${_mc_retry_history}.tmp.$$" "$_mc_retry_history"
    # --- RETRY HISTORY END ---
    backoff=$(( TRANSIENT_BACKOFF * attempt ))
    log "transient API error (rc=$RC) attempt $attempt/$TRANSIENT_RETRIES — retrying in ${backoff}s (provider capacity)"
    sleep "$backoff"
    attempt=$((attempt + 1))
    continue
  fi
  break
done

# --- IDLE RESCREEN VERDICT START ---
# Exactly one line naming RESCREEN-VERDICT in this (single) attempt's output, and it must be the
# exact NO or YES form; any other count or shape is unclear. NO promotes this fire's own
# start snapshot through the same --record path Gate 5 uses; anything else writes no record,
# so the next scheduled fire runs in full on the normal lane (D-FLEET-56 A text).
_mc_rescreen_verdict=""
if [ "${MC_RESCREEN:-0}" = 1 ]; then
  _mc_rs_lines=$(tail -n +$((logpos + 1)) "$LOG" 2>/dev/null | grep -F 'RESCREEN-VERDICT:')
  _mc_rs_n=$(printf '%s' "$_mc_rs_lines" | grep -c .)
  if [ "$RC" -ne 0 ]; then
    log "$MISSION_NAME: re-screen exited rc=$RC — no idle record; the next fire runs in full"
  elif [ "$_mc_rs_n" -ne 1 ]; then
    _mc_rescreen_verdict=RESCREEN-UNCLEAR
    log "$MISSION_NAME: re-screen gave $_mc_rs_n verdict lines (expected 1) — no idle record; the next fire runs in full"
  else
    case "$_mc_rs_lines" in
      'RESCREEN-VERDICT: NO')
        IDLE_STATE_DIR="$STATE_DIR" _mc_bounded 120 /bin/bash "$MC_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh" --record < /dev/null; _mc_rs_rc=$?
        if [ "$_mc_rs_rc" -eq 0 ]; then
          _mc_rescreen_verdict=RESCREEN-NO
          log "$MISSION_NAME: re-screen NO — idle record refreshed ($(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1))"
        else
          _mc_rescreen_verdict=RESCREEN-NO-UNRECORDED
          log "$MISSION_NAME: re-screen NO but --record failed (rc=$_mc_rs_rc: $(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1)) — the next fire runs in full"
        fi ;;
      'RESCREEN-VERDICT: YES'|'RESCREEN-VERDICT: YES '*)
        _mc_rescreen_verdict=RESCREEN-YES
        log "$MISSION_NAME: re-screen YES (${_mc_rs_lines#RESCREEN-VERDICT: YES}) — no idle record; the next scheduled fire runs in full on the normal lane" ;;
      *)
        _mc_rescreen_verdict=RESCREEN-UNCLEAR
        log "$MISSION_NAME: re-screen verdict malformed ($_mc_rs_lines) — no idle record; the next fire runs in full" ;;
    esac
  fi
fi
# --- IDLE RESCREEN VERDICT END ---

# --- SLOT VERDICT START ---
_mc_slot_hb="$_mc_slot_state/mission-${MISSION_NAME}-heartbeat"
_mc_slot_history="$_mc_slot_state/mission-${MISSION_NAME}-slot-verdicts.log"
_mc_slot_now=$(date +%s)
_mc_slot_iso=$(date -u '+%Y-%m-%dT%H:%M:%SZ')
_mc_slot_stamps=0
_mc_slot_last=""
_mc_slot_epoch=""
if [ -f "$_mc_slot_hb" ]; then
  _mc_slot_stamps=$(wc -l < "$_mc_slot_hb" 2>/dev/null | tr -d ' ')
  _mc_slot_line=$(tail -1 "$_mc_slot_hb" 2>/dev/null)
  _mc_slot_epoch=$(printf '%s\n' "$_mc_slot_line" | awk -F '\t' '{print $1}')
  _mc_slot_last=$(printf '%s\n' "$_mc_slot_line" | awk -F '\t' '{print $3}')
  case "$RC:$_mc_slot_last" in
    0:complete) _mc_slot_verdict="COMPLETED" ;;
    0:abort) _mc_slot_verdict="ABORTED" ;;
    0:fired|0:) _mc_slot_verdict="DIED-PRE-GATE-0" ;;
    0:gate-0|0:gate-1|0:gate-2|0:gate-3|0:gate-3b|0:gate-4|0:gate-5) _mc_slot_verdict="REAPED at=$_mc_slot_last" ;;
    0:*) _mc_slot_verdict="UNCLASSIFIED at=$_mc_slot_last" ;;
    143:*|137:*) _mc_slot_verdict="KILLED at=${_mc_slot_last:-fired}" ;;
    *:*) _mc_slot_verdict="CRASHED at=${_mc_slot_last:-fired}" ;;
  esac
  # A pause is a DECISION, not a failure, and must read as one: "CRASHED" here
  # would send someone debugging a mission that did exactly the right thing.
  [ "$MC_PAUSED" -eq 1 ] && _mc_slot_verdict="PAUSED-NO-CAPACITY at=${_mc_slot_last:-fired}"
  # A re-screen stamps no gates; its verdict line decides, and RESCREEN-* never notifies as REAPED.
  if [ "${MC_RESCREEN:-0}" = 1 ]; then
    _mc_slot_verdict="${_mc_rescreen_verdict:-RESCREEN-$_mc_slot_verdict}"
  fi
else
  _mc_slot_verdict="HEARTBEAT-MISSING"
fi
[ -n "$_mc_slot_epoch" ] && _mc_slot_age=$((_mc_slot_now - _mc_slot_epoch)) || _mc_slot_age=-1
_mc_slot_elapsed=$((_mc_slot_now - START_EPOCH))
log "slot-verdict: $_mc_slot_verdict rc=$RC attempt=${MISSION_ATTEMPT:-1}/$TRANSIENT_RETRIES stamps=$_mc_slot_stamps last_age_s=$_mc_slot_age elapsed_s=$_mc_slot_elapsed mission=$MISSION_NAME hb=$_mc_slot_hb"
printf '%s verdict=%s rc=%s attempt=%s/%s elapsed_s=%s stamps=%s controller=%s\n' \
  "$_mc_slot_iso" "$(printf '%s' "$_mc_slot_verdict" | tr ' ' '_')" "$RC" "${MISSION_ATTEMPT:-1}" "$TRANSIENT_RETRIES" \
  "$_mc_slot_elapsed" "$_mc_slot_stamps" "$CONTROLLER_ID" >> "$_mc_slot_history"
tail -n 200 "$_mc_slot_history" > "${_mc_slot_history}.tmp.$$" && mv "${_mc_slot_history}.tmp.$$" "$_mc_slot_history"
# --- SLOT VERDICT END ---

# --- TRANSCRIPT SCAN START ---
# The slot verdict is durable, and the overlap PID is still held. Never change RC.
if [ "$_mc_scan_ready" -eq 1 ]; then
  _mc_bounded 120 /bin/bash \
    "$MC_DRIVER_ROOT/tools/launchd/transcript-secret-scan.sh" \
    --since "$_mc_scan_marker" --baseline "$_mc_scan_baseline"
  _mc_scan_rc=$?
  _mc_scan_summary=""; _mc_scan_hits=""; _mc_scan_hit_count=0
  _mc_scan_valid=1; _mc_scan_summaries=0; _mc_scan_verdict=""
  _mc_scan_leaks=""; _mc_scan_keys=0; _mc_scan_baseline_status=""; _mc_scan_whole_file=0
  while IFS= read -r _mc_scan_line; do
    # A summary is terminal: any subsequent output makes the result suspect.
    if [ "$_mc_scan_summaries" -ne 0 ]; then _mc_scan_valid=0; fi
    if [[ "$_mc_scan_line" =~ ^LEAK\ key=[a-zA-Z_][a-zA-Z0-9_]*\ file=.+$ ]]; then
      _mc_scan_hits="${_mc_scan_hits}${_mc_scan_line}"$'\n'
      _mc_scan_hit_count=$((_mc_scan_hit_count + 1))
    elif [[ "$_mc_scan_line" =~ ^transcript-secret-scan:\ verdict=(clean|LEAK|instrument-failure)\ files=([0-9]+)\ keys=([0-9]+)\ leaks=([0-9]+)\ baseline=([0-9]+|none|failed)\ since=.+$ ]]; then
      _mc_scan_verdict=${BASH_REMATCH[1]}
      _mc_scan_keys=${BASH_REMATCH[3]}; _mc_scan_leaks=${BASH_REMATCH[4]}
      _mc_scan_baseline_status=${BASH_REMATCH[5]}
      _mc_scan_summary=$_mc_scan_line
      _mc_scan_summaries=$((_mc_scan_summaries + 1))
    else
      case "$_mc_scan_line" in
        'transcript-secret-scan: whole-file fallback for truncated file: '*) _mc_scan_whole_file=1 ;;
        'transcript-secret-scan: baseline unavailable; using whole-file fallback: '*) ;;
        'transcript-secret-scan: skipped missing root: '*|'transcript-secret-scan: INSTRUMENT FAILURE '*) ;;
        *) _mc_scan_valid=0 ;;
      esac
    fi
  done <<< "$MC_BOUNDED_OUT"
  [ "$_mc_scan_summaries" -eq 1 ] || _mc_scan_valid=0
  [ "$_mc_scan_leaks" = "$_mc_scan_hit_count" ] || _mc_scan_valid=0
  case "$_mc_scan_rc:$_mc_scan_verdict" in
    0:clean) [ "$_mc_scan_hit_count" -eq 0 ] && [ "$_mc_scan_keys" -gt 0 ] || _mc_scan_valid=0 ;;
    1:LEAK) [ "$_mc_scan_hit_count" -gt 0 ] && [ "$_mc_scan_keys" -gt 0 ] || _mc_scan_valid=0 ;;
    2:instrument-failure) ;;
    *) _mc_scan_valid=0 ;;
  esac
  if [ "$_mc_scan_valid" -ne 1 ]; then
    log "transcript scan: INSTRUMENT FAILURE (rc=$_mc_scan_rc; missing, malformed, or inconsistent terminal summary)"
  else
    log "$_mc_scan_summary"
    case "$_mc_scan_rc" in
      1)
        log "${_mc_scan_hits%$'\n'}"
        # Key names and paths go to the private controlplane inbox only. The bookkeeping
        # issue is PUBLIC, so it gets a count: naming which credential sits in which local
        # file, before anyone has rotated it, is a disclosure the detector must not make.
        case "$_mc_scan_baseline_status:$_mc_scan_whole_file" in
          none:*|failed:*|*:1)
            _mc_scan_notice="Exposure detected after fire $MISSION_FIRE_ID using a whole-file fallback; write time is unknown." ;;
          *) _mc_scan_notice="Exposure written during fire $MISSION_FIRE_ID's window (including concurrent sessions)." ;;
        esac
        _mc_exit_notice transcript-leak "Transcript secret exposure: $MISSION_NAME fire=$MISSION_FIRE_ID" \
          "$_mc_scan_notice"$'\n'"${_mc_scan_hits%$'\n'}" \
          "Transcript secret scan after fire $MISSION_FIRE_ID: $_mc_scan_hit_count key/file hit(s)."
        ;;
      2) log "transcript scan: INSTRUMENT FAILURE" ;;
    esac
  fi
  if ! rm -f "$_mc_scan_marker" "$_mc_scan_baseline" "${_mc_scan_baseline}.tmp"; then
    log "transcript scan: INSTRUMENT FAILURE removing per-fire scan artifacts"
  fi
fi
# --- TRANSCRIPT SCAN END ---

rm -f "$PIDFILE"   # this instance owns the run; yield paths above never reach here

# --- SLOT NOTIFY START ---
case "$_mc_slot_verdict" in
  REAPED*|DIED-PRE-GATE-0|HEARTBEAT-MISSING|UNCLASSIFIED*)
    _mc_slot_episode="$_mc_slot_state/mission-${MISSION_NAME}-reaped.episode"
    if [ ! -f "$_mc_slot_episode" ] || [ "$(cat "$_mc_slot_episode" 2>/dev/null)" != "$_mc_slot_verdict" ]; then
      printf '%s' "$_mc_slot_verdict" > "$_mc_slot_episode"
      _mc_bounded 30 env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT="${AILANG_MESSAGES_PROJECT:-ailang-multivac}" \
        ailang messages send controlplane \
        "Mission slot verdict: $_mc_slot_verdict (rc=$RC, attempt=${MISSION_ATTEMPT:-1}/$TRANSIENT_RETRIES). Log: $LOG" \
        --title "Mission slot reaped: $_mc_slot_verdict" --from "$MSG_FROM" || true
      [ -n "${MISSION_GH_ISSUE:-}" ] && _mc_bounded 30 gh issue comment "$MISSION_GH_ISSUE" --repo "$MISSION_REPO" \
        --body "⚠️ Mission slot verdict: **$_mc_slot_verdict** (rc=$RC, attempt=${MISSION_ATTEMPT:-1}/$TRANSIENT_RETRIES). Log: \`$LOG\`." || true
    fi
    ;;
  COMPLETED) rm -f "$_mc_slot_state/mission-${MISSION_NAME}-reaped.episode" ;;
esac
# --- SLOT NOTIFY END ---

# --- FINAL RC NOTICE START ---
if [ "$RC" -ne 0 ]; then
  post_last_record=$(grep '^## ' "$MISSION_LOG_FILE" 2>/dev/null | tail -1)
  record_landed=0
  if [ -n "$post_last_record" ] && [ "$post_last_record" != "$pre_last_record" ]; then
    if record_reason=$(_mc_record_written_this_fire "$MISSION_LOG_FILE" "$post_last_record" "$START_EPOCH"); then
      record_landed=1
    else
      log "$record_reason"
    fi
  fi
  if [ "$record_landed" -eq 1 ]; then
    log "iteration exited rc=$RC AFTER recording itself — late kill, work landed"
    rm -f "$STATE_DIR/mission-${MISSION_NAME:-control}-rcfail.episode"   # not a crash episode
    _mc_exit_notice late-kill "Mission iteration killed post-record (rc=$RC) — work landed" \
      "mission-control iteration exited rc=$RC AFTER its mission-log record landed (late watchdog kill of a lingering child, not a lost iteration). Record: ${post_last_record:0:160}. Log: $LOG" \
      "ℹ️ Mission iteration exited **rc=$RC after landing its record** at $(date '+%F %H:%M %Z') — the mission log gained an entry during this run, so this was a late watchdog kill of a lingering child, not a lost iteration. The queue advanced normally. Log on the rig: \`$LOG\`."
  elif [ "${MC_PAUSED:-0}" -eq 1 ]; then
    # Already announced by the PAUSE branch's _mc_notify. Not a crash: no generic notice,
    # and the rcfail episode is left as-is (only rc change or completion ends it).
    log "iteration paused for provider capacity (rc=$RC) — not a crash"
  else
    log "iteration exited rc=$RC"
    # EPISODE-GATED on the rc value (Mark 2026-08-31): consecutive identical crashes post ONCE,
    # then stay quiet until the rc changes or an iteration completes — motoko's weekend dry-out
    # put four identical rc=1 comments on the thread with zero new information. The driver log
    # keeps every occurrence; the marker clears on any rc=0 (and on the landed-record branch,
    # which posts its own distinct notice).
    _rc_ep="$STATE_DIR/mission-${MISSION_NAME:-control}-rcfail.episode"
    if [ -f "$_rc_ep" ] && [ "$(cat "$_rc_ep" 2>/dev/null)" = "$RC" ]; then
      log "rc=$RC failure unchanged this episode — notice suppressed ($_rc_ep)"
    else
      printf '%s' "$RC" > "$_rc_ep"
      _mc_exit_notice rc-fail "Mission iteration FAILED (rc=$RC)" \
        "mission-control iteration exited rc=$RC (timeout or crash). Log: $LOG" \
        "⚠️ Mission iteration **FAILED to complete** (rc=$RC — timeout or crash) at $(date '+%F %H:%M %Z'). Log on the rig: \`$LOG\`. The queue is untouched; the next interval will retry. Further identical failures are silent until the rc changes or an iteration completes."
    fi
  fi
else
  log "iteration complete (rc=0)"
  rm -f "$STATE_DIR/mission-${MISSION_NAME:-control}-rcfail.episode"
  # The skill itself sends the substantive report (Gate 5, both channels).
fi
exit "$RC"
# --- FINAL RC NOTICE END ---
