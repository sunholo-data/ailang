#!/usr/bin/env bash
# os-rotation-filler.sh — incremental, background OS cross-language/harness eval
# (M-EVAL-OS-CONTINUOUS-ROTATION). Runs a SMALL, time-boxed chunk of the
# 4-language sweep on otherwise-idle rig time, between releases, NEVER overlapping
# the nightlies (shared rig lock; yields immediately if busy). Accumulates into a
# rolling rotation dir and refreshes the OS/Local dashboard JSON once per full pass.
#
# Schedule via launchd StartInterval (see dev.ailang.os-rotation-filler.plist).
# Portable to macOS bash 3.2 (no mapfile/flock).
set -uo pipefail

REPO="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO" || exit 1

# eval-suite runs in ailang-ops, which embeds the registry of the last AILANG release it was
# built against. Point it at this checkout so a row added here works before the next release.
export AILANG_MODELS_PATH="${AILANG_MODELS_PATH:-$REPO/pkg/modelreg/models.yml}"

# The launchd plist PATH is restricted (no ~/go/bin), so go-installed CLIs like
# the `motoko` shim aren't found by the eval executors' exec.LookPath — the motoko
# arm health-checks fail with "motoko CLI not found". ailang survives via its
# ~/.local/bin symlink; ensure ~/go/bin is also on PATH so motoko (and any other
# go-installed tool) resolves for eval-suite and the executors it spawns.
export PATH="$HOME/go/bin:$HOME/.local/bin:$PATH"

# Load API keys (OPENROUTER_API_KEY, etc.) — the motoko executor's pre-flight
# health check requires OPENROUTER_API_KEY even for the local ollama profile, and
# the non-login launchd env doesn't have it. secrets.env uses `export KEY=...`.
[ -f "$HOME/.config/ailang/secrets.env" ] && . "$HOME/.config/ailang/secrets.env"

# shellcheck source=tools/launchd/rig-lock.sh
source "$(dirname "$0")/rig-lock.sh"

LOG=/tmp/ailang-os-filler.log
# APPEND ONLY, no tee. The plist sets BOTH StandardOutPath and StandardErrorPath
# to this same file, so a `| tee -a "$LOG"` wrote every line twice — once by tee
# and once by launchd capturing the same line on stdout. Harmless to read, but it
# silently doubled every count taken from this log, which is the instrument we
# use to judge how much rig time the filler is actually getting. Sub-command
# output still lands here via launchd's capture, so nothing is lost.
log() { printf '[%s] %s\n' "$(date '+%F %H:%M:%S')" "$*" >> "$LOG"; }

# Cross-harness TRIO on the SAME local qwen3.6: opencode (multi-turn) vs pi
# (minimal) vs motoko (AILANG-native). All three drive the ONE loaded qwen3.6
# model, so adding motoko adds runs but no extra VRAM pressure. Run serially
# (--parallel 1 below) so they never contend for the single GPU. This fills the
# harness-comparison columns on the OS/Local leaderboard — the motoko-vs-pi-vs-
# opencode KPI (see m-motoko-self-improvement-loop). Override with
# OS_FILLER_MODELS=a,b. (OS_FILLER_MODEL kept as single-model back-compat alias.)
# motoko ADDED 2026-06-16 after the ollama-loop-convergence fix (lean profile;
# validated 88.5% core single-trial — the rotation gives it 3-trial comparable
# numbers vs pi 95.6% / opencode 88.9%).
# qwen3.5 retired 2026-06-15: it already has a full 39/39 banked pass, and keeping
# it here halved qwen3.6's throughput + added ~100min/cycle of hangs. Now qwen3.6-only
# (the upgrade); compare qwen3.6-fresh vs qwen3.5-banked. Re-add the 3.5 pair to
# OS_FILLER_MODELS if a regression check is ever needed.
#
# qwen3.6 -> qwen3.8 on 2026-08-18 (Mark). SAME single-LLM rule as the 3.5 retirement
# above, and we now know the MECHANISM behind those "hangs": ollama holds
# OLLAMA_MAX_LOADED_MODELS=2 slots = ONE on-device LLM + ONE embedder. List two LLMs
# here and they evict each other every arm-switch — the interleaved 2026-08-17 A/B
# forced 87 model swaps across 92 runs and lost 11% of them to silently killed
# streams banked as api_error. So this is a REPLACEMENT, never an addition.
# Evidence for the swap: OpenRouter screen +15.9pp AILANG (McNemar p=0.0094);
# opencode 6-0 on-device; pi all ties. COST: qwen3.8 is dense 27B vs 3B-active MoE,
# measured 2.5-3.4x slower per turn, so expect cycles to lengthen — the token WORK
# gate (max_tokens_per_bench 3.0M), not wall-clock, is what bounds runs now.
# CAVEAT at time of switching: the clean motoko A/B was still running. If motoko
# regresses, revert this line to the qwen3-6 triple — banked qwen3.6 rows stay valid.
# The rotation trio is UNCHANGED through the motoko_agent refactor (Mark,
# 2026-09-02). What is paused is motoko A/B TESTING — an A/B needs a stable
# harness on both arms, so a treatment measured against a moving motoko would be
# uninterpretable. The plain rotation has no such problem: it is a single-arm
# capability measurement, its rows are stamped with resolved_profile /
# resolved_extensions, and dropping motoko here would blank the harness-comparison
# columns this filler exists to fill.
#
# motoko REMOVED 2026-09-27 (Mark: "we are updating to a new motoko so can remove that
# until the new motoko is stable"), superseding the 09-02 ruling above. Measured
# reason it was not filling the columns anyway: 31 canary pre-flight failures
# ("canary did not finish within 4m0s") since ~09-17, so it banked 0-8 rows/day and
# none 09-23..09-25. Re-add motoko-local-qwen3-8-27b once motoko main (ABI 8.0,
# ~/dev/mk-main) is the eval checkout and passes its canary; see MOTOKO.md §9.
# motoko RE-ADDED 2026-09-29 (Mark: "can we continue?", after the canary): mk-main
# passed the eval-suite pre-flight and 3/4 benches on qwen3.8 through the rig
# gateway (lease admitted on every call). It runs the FULL local stack
# (ollama_microrag = the cloud profile's extensions), so its column is a new model
# name, not a continuation of the old lean motoko-local-qwen3-8-27b. Needs
# ailang >= v0.48.0: older clients do not send the rig lease and every motoko call
# is refused (423).
#
# qwen3.8 -> qwen4 on 2026-12-29 (Mark). REPLACEMENT again, same single-LLM rule. Qwen4
# 35B-A3B has ~3B active parameters against a dense 27B, so cycles get much shorter.
# Evidence: 21/24 on Held-Out 24 via motoko with this build (2026-12-22). COST: standard
# mode was weaker than qwen3.8 on OpenRouter (~81% vs ~88%, comparison.md). The same day
# ollama went 0.40.19 -> 0.40.25, so do not pool local rows across 2026-12-29.
MODELS="${OS_FILLER_MODELS:-${OS_FILLER_MODEL:-opencode-qwen4-35b-a3b,pi-qwen4-35b-a3b,motoko-local-qwen4-35b-a3b-microrag}}"
# First-party AILANG-specialized local models (M-EVAL-AILANG-12B-ROTATION, 2026-12-17):
# rotated in the primary AILANG-only pass (`core,stretch,frontier`) alongside $MODELS,
# excluded from the secondary 4-language (python/javascript/go) pass. Co-resident with
# qwen4:35b-a3b + embeddinggemma under OLLAMA_MAX_LOADED_MODELS=3.
AILANG_ONLY_MODELS="${OS_FILLER_AILANG_ONLY_MODELS:-motoko-ailang-12b,pi-ailang-12b}"
AILANG_PASS_MODELS="${MODELS}${AILANG_ONLY_MODELS:+,$AILANG_ONLY_MODELS}"
LANGS="${OS_FILLER_LANGS:-ailang,python,javascript,go}"
CHUNK="${OS_FILLER_CHUNK:-3}"                  # benchmarks per cycle
CHUNK_TIMEOUT="${OS_FILLER_TIMEOUT:-1500s}"    # per-benchmark code-execution timeout (--timeout), NOT chunk wall clock
CHUNK_WALL="${OS_FILLER_WALL:-25m}"            # whole-chunk wall-clock budget (--max-wall-clock); releases rig lock between ticks
ROLL="eval_results/rotation/os-rolling"        # accumulating rotation dir
CURSOR="$HOME/.ailang/state/os-filler-cursor"
# AILANG-FULL tier pass (M-EVAL-OS-FRONTIER-COVERAGE): the 4-language set above is only
# 41/91 benchmarks (2/16 frontier) because it demands ailang+python+js+go. Set
# PRIMARY PASS: rotate the local models through the FULL core+stretch+frontier
# tiers in AILANG ONLY (own independent cursor). AILANG is the point of the
# server, so full AILANG coverage is the default — every core/stretch/frontier
# benchmark enters the local rotation and local ELO becomes comparable to cloud.
# Set OS_FILLER_AILANG_FULL=0 to disable the AILANG-first pass.
AILANG_FULL="${OS_FILLER_AILANG_FULL:-1}"
# long-frontier is deliberately absent: attended evals only (see spec.go TierLongFrontier).
FULL_TIERS="${OS_FILLER_FULL_TIERS:-core,stretch,frontier}"
FULL_CHUNK="${OS_FILLER_FULL_CHUNK:-3}"        # benchmarks per cycle for the ailang-only pass
# Lap budget: one cursor wrap is NOT proof of coverage — a cycle that times out or
# api_errors leaves that benchmark unbanked, so lap 1 routinely ends with holes
# (v0.30.0 sat at 10/56 covered by offset 33). Re-lap to fill them: --skip-existing
# makes each extra lap cheap, since it only re-runs the cells that never banked.
# Hand off to cross-language on coverage-complete, or once the lap budget is spent
# (a benchmark the local model genuinely can't pass must not block forever).
FULL_MAX_LAPS="${OS_FILLER_FULL_MAX_LAPS:-3}"
# FULL_CURSOR / LAP_MARKER / LAP_COUNTER are per-VERSION (set in-block below) so laps are
# true full AILANG laps for that release and coverage resets automatically on a new one.

# CROSS-LANGUAGE pass control. By default the cross-language (python/javascript/go)
# sweep runs AUTOMATICALLY once AILANG coverage is complete for the version — AILANG
# stays FIRST, then the rig keeps going into the other languages on its own. Set
# OS_FILLER_4LANG=1 to FORCE it to interleave early (run every cycle alongside the
# AILANG-first pass) for cross-language signal before AILANG fully fills. Set
# OS_FILLER_AILANG_FULL=0 for a legacy pure cross-language rig.
FORCE_4LANG="${OS_FILLER_4LANG:-0}"
# CROSS-LANGUAGE is OFF by default (2026-10-06). It was never switched off — it only
# looked off because AILANG coverage never completed, so the hand-off never fired.
# Once the chronic timeouts moved to the attended-only long-frontier tier, the set
# became completable and the hand-off would have started python/js/go on its own.
# With it off, a version whose AILANG coverage is complete leaves the rig IDLE, which
# is the point: the GPU is shared with the desktop, and idle rig is not wasted rig.
# OS_FILLER_CROSS_LANG=1 restores the automatic hand-off.
CROSS_LANG="${OS_FILLER_CROSS_LANG:-0}"
# PRE-NIGHTLY GUARD (replaced a fixed 04:00-07:00 blackout, 2026-09-11).
#
# The old window was sized for a ~3-hour nightly and had stopped being true: the
# nightly now runs 03:00 to roughly 13:00 (9h45m measured on 09-10), so the
# window never covered the job it was named for, and on the days the nightly DID
# finish early it skipped the filler for three hours of free rig. Both halves of
# a fixed window are wrong once the thing it guards has variable length.
#
# What actually covers the nightly is the rig lock, which the filler yields to on
# every cycle (step 3). The one thing a lock CANNOT do is stop us starting a
# multi-hour chunk ten minutes before the nightly is due and making the priority
# job queue behind it — a lock has no notion of a job that has not started yet.
# So that, and only that, is what this guard does: stay out of the run-up.
#
# NIGHTLY_START must match dev.ailang.nightly-eval.plist's StartCalendarInterval.
# It is read from the installed plist when one is present, so the two cannot
# drift; the literal is the fallback for a box with no plist installed (CI, a
# fresh checkout) and is logged when it is used.
NIGHTLY_START="${OS_FILLER_NIGHTLY_START:-}"
if [ -z "$NIGHTLY_START" ]; then
  _np="$HOME/Library/LaunchAgents/dev.ailang.nightly-eval.plist"
  if [ -f "$_np" ]; then
    _nh=$(/usr/libexec/PlistBuddy -c "Print :StartCalendarInterval:Hour" "$_np" 2>/dev/null)
    _nm=$(/usr/libexec/PlistBuddy -c "Print :StartCalendarInterval:Minute" "$_np" 2>/dev/null)
    [ -n "$_nh" ] && NIGHTLY_START=$(printf '%02d:%02d' "$_nh" "${_nm:-0}")
  fi
fi
NIGHTLY_START="${NIGHTLY_START:-03:00}"
# One filler interval (45 min) plus headroom: long enough that a chunk started
# just before the guard has a fair chance of being done by NIGHTLY_START.
PRE_NIGHTLY_MIN="${OS_FILLER_PRE_NIGHTLY_MIN:-60}"
BLACKOUT_START="$(rig_time_minus "$NIGHTLY_START" "$PRE_NIGHTLY_MIN")"
BLACKOUT_END="$NIGHTLY_START"
AUTOPUSH="${OS_FILLER_PUSH:-0}"   # 0 = accumulate + commit LOCALLY only (safe default);
                                  # set OS_FILLER_PUSH=1 to autonomously push -> docs deploy.
# M-EVAL-DATA-HOSTING-DECOUPLE W5: the routine per-cycle data commits are RETIRED.
# The site fetches the benchmark JSONs at runtime from the bucket (step 9), so a
# git commit + push + full site rebuild every 45 min bought nothing but churn — it
# only refreshed the in-build FALLBACK copy. That fallback is now refreshed once per
# release by post-release (W4), which is the provenance snapshot we actually want.
#
# Consequence, by design: between releases the working tree carries the 3 regenerated
# JSONs as modified-but-uncommitted. That drift is the honest signal "the bucket has
# newer data than HEAD", and the release snapshot sweeps it up. We deliberately do NOT
# `git checkout` them back — restoring tracked files from an unattended 45-min loop is
# exactly the kind of destructive git op that must never run without a human.
#
# Set BENCH_GIT_COMMIT=1 to restore the old per-cycle commit behaviour.
BENCH_GIT_COMMIT="${BENCH_GIT_COMMIT:-0}"
# ELO-driven pick priority (M-EVAL-ELO-PRIORITY-ROTATION): order each lap so
# non-saturated ("signal") benchmarks bank FIRST and saturated ones (ELO band
# Trivial in the published ratings) run as a cheap once-per-version
# re-confirmation TAIL at reduced trials — they can un-saturate after a
# regression, so they are reordered, never skipped. Saturation is read from the
# unified dashboard JSON (ratings.agent[.byLang.ailang]), which step 8 below
# refreshes each cycle from the cloud+local merged fit — a closed loop. Fail-open:
# if jq/JSON/ratings are unavailable the order degrades to today's ls-order.
ELO_PRIORITY="${OS_FILLER_ELO_PRIORITY:-1}"   # 0 = legacy ls-order round-robin
SAT_TRIALS="${OS_FILLER_SAT_TRIALS:-1}"       # trials for saturated re-confirmation runs
RATINGS_JSON="docs/static/benchmarks/latest.json"
# PARKING (2026-11-03): a benchmark NO harness passes (tools/eval-park-set.sh: zero
# passes in >=4 rows from >=2 models over the last 3 version banks) separates nothing
# and was the rig's biggest GPU sink — cp_60166/cp_60159 timed out for hours per
# release. Parked benchmarks leave the coverage gate and run as ONE probe trial on
# $PROBE_MODEL per release; a passing probe un-parks them. 0 = old behaviour.
PARK="${OS_FILLER_PARK:-1}"
# SIGNAL-ONLY (Mark, 2026-11-05): the rig exists to produce FAILURES that feed the
# AILANG roadmap and the motoko harness (PROGRAM.md §4/§7). A benchmark every local
# harness already passes (tools/eval-park-set.sh --mode saturated: every active
# model >= 3 valid rows in the benchmark's last 3 banks, all passing) is dropped
# from the AILANG pass entirely, instead of re-confirmed at SAT_TRIALS. Unmeasured
# benchmarks count as signal until measured once. The global ELO band no longer
# thins trials here: it blends cloud models, and trivial-for-haiku is not
# trivial-for-qwen. Core regressions on device stay covered by the nightly eval.
# 0 = the old full-coverage rotation (every tier benchmark, ELO-thinned tail).
SIGNAL_ONLY="${OS_FILLER_SIGNAL_ONLY:-1}"
PROBE_MODEL="${OS_FILLER_PROBE_MODEL:-pi-qwen4-35b-a3b}"
# The probe's agent wall clock. The parked CP benchmarks all died at the 1h local
# hard timeout, and pi SOLVED cp_60149 in 53 min (34/34 hidden tests): the 1h wall,
# not the model, may be the limit. One 3h probe per release answers that for ~3
# GPU-hours instead of 9 one-hour failures. Banked as agent_timeout_secs, so a
# probe row is never confused with a 1h trial.
PROBE_TIMEOUT="${OS_FILLER_PROBE_TIMEOUT:-10800}"
case ",$MODELS," in (*",$PROBE_MODEL,"*) ;; (*) PROBE_MODEL="${MODELS%%,*}";; esac

# sat_set [lang] — echo the saturated ids as a ,-wrapped membership set (",a,b,")
# for `case` matching; "," (empty set) when priority is off or ratings unreadable.
# Prefers the per-language fit (byLang.<lang>) when a lang is given.
sat_set() {
  ids=""
  if [ "$ELO_PRIORITY" = "1" ]; then
    ids="$(bash tools/eval-signal-set.sh --json "$RATINGS_JSON" --mode agent ${1:+--lang "$1"} 2>>"$LOG")" || ids=""
  fi
  if [ -n "$ids" ]; then printf ',%s,\n' "$(printf '%s' "$ids" | tr '\n' ',')" | sed 's/,,/,/g'
  else echo ","; fi
}

# prioritize_benches NAME... — echo the names reordered signal-first then
# saturated-tail (input order preserved within each group), one per line.
# Membership set is read from $SAT_SET. Lap/cursor/coverage semantics are
# untouched: same list, same length, front-loaded by signal.
prioritize_benches() {
  sig=""; sat=""
  for pb in "$@"; do
    case "$SAT_SET" in
      *",$pb,"*) sat="${sat}${pb}
";;
      *)         sig="${sig}${pb}
";;
    esac
  done
  printf '%s%s' "$sig" "$sat"
}

# split_pick CSV — split a comma pick-list into PICK_PARK / PICK_SIG / PICK_SAT
# globals by $PARK_SET then $SAT_SET membership, so trial count follows the
# benchmark, not the chunk. Parking wins: a parked benchmark is never "saturated".
PARK_SET=","
split_pick() {
  PICK_PARK=""; PICK_SIG=""; PICK_SAT=""
  _SOIFS="$IFS"; IFS=','
  for sp in $1; do
    case "$PARK_SET" in *",$sp,"*) PICK_PARK="${PICK_PARK:+$PICK_PARK,}$sp"; continue;; esac
    case "$SAT_SET" in
      *",$sp,"*) PICK_SAT="${PICK_SAT:+$PICK_SAT,}$sp";;
      *)         PICK_SIG="${PICK_SIG:+$PICK_SIG,}$sp";;
    esac
  done
  IFS="$_SOIFS"
}

# run_chunk LABEL PICKS LANGS TRIALS [MODELS] [AGENT_TIMEOUT_SECS] — one eval-suite
# invocation for a comma pick-list; no-op on an empty list. AGENT_TIMEOUT_SECS is
# passed as an explicit --agent-timeout, which FLOORS the per-run agent wall clock
# (EffectiveAgentTimeoutSecs); without it a run gets max(spec timeout, model
# hard_timeout_secs) — 1h for the rig's local models.
# CHUNK_TIMEOUT (--timeout) is the per-benchmark CODE-EXECUTION timeout, not a
# chunk budget. CHUNK_WALL (--max-wall-clock) bounds the whole eval-suite call:
# once elapsed >= CHUNK_WALL the in-flight trial finishes and no new trial starts,
# so the filler releases the rig lock between ticks and resumes via --skip-existing.
# Preserves the reimplement special case (single trial + long timeout) per group,
# exactly as the old whole-chunk logic.
run_chunk() {
  rc_label="$1"; rc_picks="$2"; rc_langs="$3"; rc_trials="$4"; rc_tmo="$CHUNK_TIMEOUT"
  rc_models="${5:-$MODELS}"
  rc_agent_tmo=()
  [ -n "${6:-}" ] && rc_agent_tmo=(--agent-timeout "$6")
  [ -n "$rc_picks" ] || return 0
  case "$rc_picks" in *reimplement*) rc_trials=1; rc_tmo="5400s";; esac
  ailang eval-suite --agent --models "$rc_models" --benchmarks "$rc_picks" --langs "$rc_langs" \
    ${rc_agent_tmo[@]+"${rc_agent_tmo[@]}"} \
    --parallel 1 --microrag on --trials "$rc_trials" --skip-existing --bank-by-version \
    --timeout "$rc_tmo" --max-wall-clock "$CHUNK_WALL" \
    --output "$ROLL" >>"$LOG" 2>&1 || log "$rc_label chunk had failures (continuing)"
}

# 0. WEEKLY VALUE REPORT (no GPU, no lock) — runs before every guard so a rig that
#    yields all week still reports that it learned nothing. OS_FILLER_REPORT=0 disables.
REPORT_STAMP="$HOME/.ailang/state/rig-value-report.last"
if [ "${OS_FILLER_REPORT:-1}" = "1" ] && \
   { [ ! -f "$REPORT_STAMP" ] || [ $(( $(date +%s) - $(stat -f %m "$REPORT_STAMP" 2>/dev/null || echo 0) )) -ge 604800 ]; }; then
  if bash tools/rig-value-report.sh --send >>"$LOG" 2>&1; then
    : > "$REPORT_STAMP"; log "weekly rig value report sent to the user inbox"
  else
    log "weekly rig value report FAILED (see above) — retrying next cycle"
  fi
fi
# 0b. WEEKLY FRICTION ROUTING (no GPU, no lock) — the point of signal-only: NEW
#     AILANG error kinds -> ailang-core (dispatches triage), NEW harness gaps -> the
#     motoko mission (the user inbox while it is paused). tools/rig-friction-digest.sh
#     remembers what it routed, so a week with nothing new sends nothing.
#     OS_FILLER_FRICTION=0 disables.
FRICTION_STAMP="$HOME/.ailang/state/rig-friction-digest.last"
if [ "${OS_FILLER_FRICTION:-1}" = "1" ] && \
   { [ ! -f "$FRICTION_STAMP" ] || [ $(( $(date +%s) - $(stat -f %m "$FRICTION_STAMP" 2>/dev/null || echo 0) )) -ge 604800 ]; }; then
  if bash tools/rig-friction-digest.sh --route >>"$LOG" 2>&1; then
    : > "$FRICTION_STAMP"; log "weekly friction digest routed (new items only)"
  else
    log "weekly friction digest routing FAILED (see above) — retrying next cycle"
  fi
fi

# 1. Pre-nightly guard — do not start a chunk the priority job would queue behind.
#    Everything AFTER the nightly starts is handled by the rig lock in step 3.
if rig_in_blackout "$BLACKOUT_START" "$BLACKOUT_END"; then
  log "pre-nightly guard ${BLACKOUT_START}-${BLACKOUT_END} (nightly starts ${NIGHTLY_START}) — skip"; exit 0
fi

# 2. ollama up?
if ! curl -s --max-time 3 http://127.0.0.1:11434/api/version >/dev/null 2>&1; then
  log "ollama unreachable — skip"; exit 0
fi

# 2b. Someone is using the desktop — the GPU draws it, so leave it alone
#     (rig-operator-presence.sh). Mid-chunk, eval-suite lends the GPU between
#     benchmarks instead (AILANG_RIG_YIELD_TO_OPERATOR, exported below).
if rig_operator_present; then
  log "operator at the desktop — skip"; exit 0
fi
export AILANG_RIG_YIELD_TO_OPERATOR=1

# 3. Yield if any rig job (nightly / lang-eval) holds the lock.
if ! rig_lock_acquire nowait; then
  log "rig busy — yielding"; exit 0
fi
log "rig lock acquired (filler)"
CYCLE_LOG_START=$(wc -l < "$LOG" | tr -d ' ')   # step 10 reads this cycle's canary lines from here
# 3a. LOCK HEARTBEAT. rig-lock.sh treats a lock dir whose mtime is older than
# RIG_LOCK_STALE_MIN (6h) as a crashed holder and steals it, and nothing refreshed
# that mtime — so any cycle over 6h was stealable mid-run (11-02 20:03 -> 11-03
# 03:43 ran 7.7h; parked probes are 3h each). Touch it every 10 min, but ONLY
# while this filler is alive AND is still the recorded holder: a dead filler stops
# refreshing within one tick, so crash recovery still works. No trap — it would
# replace rig-lock.sh's EXIT trap that releases the lock.
FILLER_PID=$$
( while sleep 600; do
    kill -0 "$FILLER_PID" 2>/dev/null || exit 0
    [ "$(cut -d' ' -f1 "$RIG_LOCK_DIR/holder" 2>/dev/null)" = "$FILLER_PID" ] || exit 0
    touch "$RIG_LOCK_DIR" 2>/dev/null || exit 0
  done ) >/dev/null 2>&1 &
mkdir -p "$ROLL"   # ensure the rolling dir exists for both passes (was previously only created inside the 4-lang block)

# 3b. RELEASE PICKUP (auto): a release bumps std/VERSION on origin/dev. When the
# remote version differs from the checkout's, this cycle becomes the handover
# cycle: update the checkout + reinstall the ailang binary, finalize the outgoing
# release's history entry, clear ACTIVE models from the rolling accumulator
# (os-release-snapshot --reset), and END the cycle. The next cycle then banks
# fresh under the new version with the new binary — no post-release manual step
# needed for the version trend to pick up a release. The whole handover lives
# inside ONE compound block: bash parses it fully before executing, so it is safe
# to run even though `git pull` rewrites this very script file mid-block; that is
# also why the block must exit rather than fall through to the rest of the cycle.
OLD_VERSION="$(tr -d '[:space:]' < std/VERSION 2>/dev/null || true)"
git fetch -q origin dev >>"$LOG" 2>&1 || true
REMOTE_VERSION="$(git show origin/dev:std/VERSION 2>/dev/null | tr -d '[:space:]')"
if [ -n "$OLD_VERSION" ] && [ -n "$REMOTE_VERSION" ] && [ "$REMOTE_VERSION" != "$OLD_VERSION" ]; then
  log "release pickup: $OLD_VERSION -> $REMOTE_VERSION (pull + reinstall + snapshot/reset)"
  if git pull --rebase --autostash origin dev >>"$LOG" 2>&1; then
    make quick-install >>"$LOG" 2>&1 \
      || log "release pickup: quick-install FAILED — binary may lag checkout (investigate)"
    # Finalize the outgoing version (its per-version rotation dir is authoritative)
    # and reset the ACTIVE-model rolling accumulator so "Current data" re-measures
    # against the new release. Runs at most once per release: after this pull the
    # version-diff trigger above is gone.
    bash tools/os-release-snapshot.sh "$OLD_VERSION" --reset >>"$LOG" 2>&1 \
      || log "release pickup: snapshot/reset for $OLD_VERSION failed — run post-release skill step manually"
    log "release pickup complete: rig on $REMOTE_VERSION — next cycle banks fresh"
  else
    log "release pickup: git pull failed (dirty tree?) — staying on $OLD_VERSION, retry next cycle"
  fi
  exit 0
fi

# 3c. BINARY PICKUP — the binary on PATH must BE the checkout's release.
# 3b only fires when origin/dev is ahead of the checkout. A release cut IN this
# checkout (the attended norm) moves std/VERSION locally, so 3b never sees a
# difference and nothing reinstalls: 2026-10-29..11-03 the rig ran a v0.55.0-dirty
# binary while std/VERSION said v0.56.1 then v0.57.0. eval-suite banks by the
# BINARY's version, the coverage gate below counts by std/VERSION — so 220 runs
# landed under v0.55.0, coverage read 0/56 forever, and no release after v0.55.0
# was measured at all. Reinstall on mismatch; if it still disagrees, bank nothing.
# Same reduction as eval_harness.ReleaseTag (what --bank-by-version buckets by):
# drop git-describe "-N-g<sha>" and "-dirty", KEEP a pre-release tag like -rc1.
bin_version() { ailang --version 2>/dev/null | head -1 | sed -E 's/^AILANG[[:space:]]+//; s/-[0-9]+-g[0-9a-f]+//g; s/-dirty$//' | tr -d '[:space:]'; }
BIN_VERSION="$(bin_version)"
if [ -n "$OLD_VERSION" ] && [ "$BIN_VERSION" != "$OLD_VERSION" ]; then
  log "binary pickup: ailang on PATH is '${BIN_VERSION:-<none>}' but std/VERSION is $OLD_VERSION — make quick-install"
  # eval-suite is not running (we hold the rig lock and have not started a chunk),
  # and `go install` writes a fresh inode, so live serve-api processes are untouched.
  make quick-install >>"$LOG" 2>&1 || log "binary pickup: quick-install FAILED"
  NEW_BIN="$(bin_version)"
  if [ "$NEW_BIN" != "$OLD_VERSION" ]; then
    log "binary pickup: STILL '${NEW_BIN:-<none>}' != $OLD_VERSION — REFUSING to bank mislabeled runs this cycle (fix the install)"
    exit 1
  fi
  # Attribute what the old binary banked to ITS version and reset the accumulator,
  # exactly as 3b does for a pulled release.
  if [ -n "$BIN_VERSION" ]; then
    bash tools/os-release-snapshot.sh "$BIN_VERSION" --reset >>"$LOG" 2>&1 \
      || log "binary pickup: snapshot/reset for $BIN_VERSION failed — run post-release step manually"
  fi
  log "binary pickup complete: $BIN_VERSION -> $NEW_BIN — next cycle banks under $OLD_VERSION"
  exit 0
fi

# The rig is AILANG-FIRST: fill EVERY core+stretch+frontier AILANG benchmark for
# the current version FIRST; only once that coverage is "in" does it hand rig time
# to the cross-language (python/javascript/go) pass. A new release banks under a
# fresh $ROLL/<version>/, so coverage resets and AILANG-first resumes automatically.
# Both passes bank into the SAME $ROLL/<version>/ via --bank-by-version + --skip-existing.
VERSION="$(tr -d '[:space:]' < std/VERSION 2>/dev/null || true)"
VDIR="$ROLL/${VERSION}/agent"
OFFSET=0; WRAPPED=0        # surfaced in the step-7 commit/log; set by whichever pass runs

# ── PRIMARY: AILANG-first full-tier pass ────────────────────────────────────
# Rotate the local models through the FULL core+stretch+frontier tiers in AILANG
# ONLY (independent, per-version cursor). This is what pulls EVERY stretch/frontier
# benchmark into the local rotation — the 4-language set can't, since those
# benchmarks aren't implemented in all 4 langs, which is what caps AILANG at ~45%.
AILANG_DONE=0
if [ "$AILANG_FULL" != "1" ]; then
  AILANG_DONE=1   # AILANG-first disabled -> legacy pure cross-language rig
else
  # Full tier set: every benchmark whose `tier:` is one of $FULL_TIERS. Language
  # filtering is left to eval-suite (--langs ailang skips any that don't support it).
  # shellcheck disable=SC2207
  BENCHES_FULL=( $(for f in benchmarks/*.yml; do
    T=$(grep -E '^tier:' "$f" 2>/dev/null | head -1 | sed -E 's/^tier:[[:space:]]*//; s/[[:space:]]*#.*//; s/"//g' | tr -d '[:space:]')
    case ",$FULL_TIERS," in (*",$T,"*) basename "$f" .yml;; esac
  done) )
  # ELO priority: signal benchmarks to the head, saturated to the tail. The
  # per-language fit (byLang.ailang) is preferred for this AILANG-only pass.
  SAT_SET="$(sat_set ailang)"
  if [ "$SAT_SET" != "," ] && [ ${#BENCHES_FULL[@]} -gt 0 ]; then
    # shellcheck disable=SC2207
    BENCHES_FULL=( $(prioritize_benches "${BENCHES_FULL[@]}") )
    nsat=0
    for b in "${BENCHES_FULL[@]}"; do case "$SAT_SET" in *",$b,"*) nsat=$((nsat + 1));; esac; done
    log "elo-priority(ailang-full): $(( ${#BENCHES_FULL[@]} - nsat )) signal first, $nsat saturated tail (source: $RATINGS_JSON)"
  fi
  if [ "$SIGNAL_ONLY" = "1" ] && [ ${#BENCHES_FULL[@]} -gt 0 ]; then
    _lsat="$(bash tools/eval-park-set.sh --mode saturated --roll "$ROLL" --models "$AILANG_PASS_MODELS" 2>/dev/null)" || _lsat=""
    _lsat_set=",$(printf '%s' "$_lsat" | tr '\n' ','),"
    _kept=()
    for b in "${BENCHES_FULL[@]}"; do case "$_lsat_set" in *",$b,"*) ;; *) _kept+=( "$b" );; esac; done
    log "signal-only(ailang-full): ${#_kept[@]} of ${#BENCHES_FULL[@]} benchmarks kept, $(( ${#BENCHES_FULL[@]} - ${#_kept[@]} )) locally saturated dropped (OS_FILLER_SIGNAL_ONLY=0 restores full coverage)"
    BENCHES_FULL=( ${_kept[@]+"${_kept[@]}"} )
    SAT_SET=","   # every kept benchmark is signal locally: full trials, no ELO thinning
  fi
  FULL_TOTAL=${#BENCHES_FULL[@]}
  # Parked benchmarks stay in the cursor list (they still get their one probe per
  # release) but leave the coverage set, so coverage can complete without them.
  COV_BENCHES=( ${BENCHES_FULL[@]+"${BENCHES_FULL[@]}"} )
  if [ "$PARK" = "1" ] && [ "$FULL_TOTAL" -gt 0 ]; then
    _park_ids="$(bash tools/eval-park-set.sh --roll "$ROLL" --models "$AILANG_PASS_MODELS" 2>>"$LOG")" || _park_ids=""
    if [ -n "$_park_ids" ]; then
      PARK_SET="$(printf ',%s,\n' "$(printf '%s' "$_park_ids" | tr '\n' ',')" | sed 's/,,/,/g')"
      COV_BENCHES=()
      for b in "${BENCHES_FULL[@]}"; do case "$PARK_SET" in *",$b,"*) ;; *) COV_BENCHES+=( "$b" );; esac; done
      log "parked(ailang-full): $(( FULL_TOTAL - ${#COV_BENCHES[@]} )) benchmark(s) out of coverage, 1 probe trial on $PROBE_MODEL per release: $(printf '%s' "$_park_ids" | tr '\n' ' ')"
    fi
  fi
  COV_TOTAL=${#COV_BENCHES[@]}
  FULL_CURSOR="$ROLL/${VERSION}/.ailang-full-cursor"   # per-version: a wrap == a true full lap for this release
  LAP_MARKER="$ROLL/${VERSION}/.ailang-full-lapped"
  LAP_COUNTER="$ROLL/${VERSION}/.ailang-full-laps"     # laps completed for this release
  if [ "$FULL_TOTAL" -eq 0 ]; then
    log "ailang-full: no benchmarks for tiers $FULL_TIERS — skip"
    AILANG_DONE=1
  elif [ -f "$LAP_MARKER" ]; then
    # Already made one full AILANG lap for this version — coverage is "in". (A
    # benchmark the local model genuinely can't pass must not block forever.)
    AILANG_DONE=1
    log "ailang-full: version $VERSION already lapped — cross-language pass active"
  else
    # Coverage signal: AILANG is "in" when EVERY full-tier benchmark has a banked
    # ailang result for EVERY local model (== what --skip-existing treats as done).
    # Min distinct-ailang-benches across models = the bottleneck harness.
    # Coverage counts a benchmark as done for a model only when it has at least one
    # VALID ailang row. The previous version counted FILE EXISTENCE and its comment
    # claimed that equalled "what --skip-existing treats as done" — which was false:
    # eval_skip_existing.go only treats a row as done `if row.IsValid()`.
    #
    # The gap latched. A crash row counted as coverage, so v0.34.0 was declared
    # "coverage COMPLETE", .ailang-full-lapped was written, and the AILANG pass
    # short-circuited to cross-language FOREVER for this release — leaving 5
    # (benchmark, model) tuples that had never actually been measured and could
    # never be retried. Same bug class as the aggregator fix in c8c841e24: a
    # non-measurement being read as a measurement, here in the coverage gate.
    MIN_COV=$(python3 - "$VDIR" "$(IFS=,; printf '%s' "${COV_BENCHES[*]:-}")" "$AILANG_PASS_MODELS" <<'PYEOF'
import glob, json, os, sys
vdir, benches, models = sys.argv[1], sys.argv[2], sys.argv[3]
want = {b for b in benches.split(",") if b}
best = None
for m in [x for x in models.split(",") if x]:
    covered = set()
    for path in glob.glob(os.path.join(vdir, "*_ailang_%s_*.json" % m)):
        try:
            d = json.load(open(path))
        except Exception:
            continue
        v = d.get("validity")
        if v is not None and not v.get("valid"):
            continue          # a crash is not coverage
        bid = d.get("id")
        if bid in want:
            covered.add(bid)
    n = len(covered)
    best = n if best is None else min(best, n)
print(best if best is not None else 0)
PYEOF
)
    case "$MIN_COV" in (''|*[!0-9]*) MIN_COV=0;; esac

    if [ "$MIN_COV" -ge "$COV_TOTAL" ]; then
      AILANG_DONE=1
      : > "$LAP_MARKER"   # coverage complete -> mark so future cycles short-circuit to cross-language
      log "ailang-full: coverage COMPLETE for $VERSION ($MIN_COV/$COV_TOTAL per model, $((FULL_TOTAL - COV_TOTAL)) parked) — handing rig time to cross-language pass"
    else
      # Not complete -> spend this cycle advancing AILANG coverage.
      F_OFFSET=$(cat "$FULL_CURSOR" 2>/dev/null || echo 0)
      case "$F_OFFSET" in (*[!0-9]*) F_OFFSET=0;; esac
      F_PICK=""; j=0
      while [ "$j" -lt "$FULL_CHUNK" ] && [ "$j" -lt "$FULL_TOTAL" ]; do
        fidx=$(((F_OFFSET + j) % FULL_TOTAL))
        F_PICK="${F_PICK:+$F_PICK,}${BENCHES_FULL[$fidx]}"
        j=$((j + 1))
      done
      F_NEXT=$(((F_OFFSET + FULL_CHUNK) % FULL_TOTAL))
      F_WRAPPED=0; [ "$F_NEXT" -le "$F_OFFSET" ] && F_WRAPPED=1
      mkdir -p "$(dirname "$FULL_CURSOR")"; echo "$F_NEXT" > "$FULL_CURSOR"
      # A wrap means the cursor visited every benchmark once — NOT that every benchmark
      # banked. Spend the lap budget re-lapping the holes before handing off.
      if [ "$F_WRAPPED" = "1" ]; then
        F_LAPS=$(cat "$LAP_COUNTER" 2>/dev/null || echo 0)
        case "$F_LAPS" in (*[!0-9]*) F_LAPS=0;; esac
        F_LAPS=$((F_LAPS + 1))
        echo "$F_LAPS" > "$LAP_COUNTER"
        if [ "$F_LAPS" -ge "$FULL_MAX_LAPS" ]; then
          : > "$LAP_MARKER"
          log "ailang-full: lap $F_LAPS/$FULL_MAX_LAPS done, coverage $MIN_COV/$COV_TOTAL — lap budget spent, handing off to cross-language"
        else
          log "ailang-full: lap $F_LAPS/$FULL_MAX_LAPS done, coverage $MIN_COV/$COV_TOTAL — re-lapping to fill $((COV_TOTAL - MIN_COV)) holes (--skip-existing)"
        fi
      fi
      OFFSET="$F_OFFSET"; WRAPPED="$F_WRAPPED"
      log "ailang-full cycle: $F_PICK (offset $F_OFFSET/$FULL_TOTAL -> $F_NEXT, coverage $MIN_COV/$COV_TOTAL, wrapped=$F_WRAPPED)"
      # --bank-by-version (M-EVAL-VERSION-BANKING): bank under $ROLL/<ailang-version>/ so a new
      # build/release re-evals from scratch and history accumulates per release.
      # Saturated picks (boundary/tail chunks) run at $SAT_TRIALS — one failing
      # re-confirmation trial is enough to move the fit and un-saturate them.
      split_pick "$F_PICK"
      run_chunk "ailang-full" "$PICK_SIG" ailang 3 "$AILANG_PASS_MODELS"
      run_chunk "ailang-full(saturated)" "$PICK_SAT" ailang "$SAT_TRIALS" "$AILANG_PASS_MODELS"
      # Parked: one probe trial on one model. --skip-existing keeps it once per release.
      run_chunk "ailang-full(parked-probe)" "$PICK_PARK" ailang 1 "$PROBE_MODEL" "$PROBE_TIMEOUT"
    fi
  fi
fi

# ── SECONDARY: cross-language comparisons (python/javascript/go) ─────────────
# Runs once AILANG coverage is "in" for the version (automatic hand-off above), or
# immediately when forced early via OS_FILLER_4LANG=1. Same rule as nightly-lang-eval:
# the 4-language-capable benchmark pool. ailang cells are already banked from the
# AILANG-first pass, so --skip-existing effectively adds only python/javascript/go here.
if [ "$AILANG_DONE" = "1" ] && [ "$CROSS_LANG" != "1" ] && [ "$FORCE_4LANG" != "1" ]; then
  log "AILANG coverage complete for $VERSION; cross-language pass is off (OS_FILLER_CROSS_LANG=0) — rig left idle"
elif [ "$AILANG_DONE" = "1" ] || [ "$FORCE_4LANG" = "1" ]; then
  # shellcheck disable=SC2207
  BENCHES=( $(for f in benchmarks/*.yml; do
    # M-EVAL-RELIABLE-GRADING: ailang-only reimplement benchmarks (grade_entrypoint marker) join
    # the rotation alongside the 4-language set. Checked FIRST because their block-list languages
    # ('languages:\n- ailang') wouldn't pass the single-line 4-language grep below.
    if grep -qE '^grade_entrypoint:' "$f"; then basename "$f" .yml; continue; fi
    L=$(grep -E '^languages:' "$f" 2>/dev/null)
    echo "$L" | grep -q ailang || continue
    echo "$L" | grep -q python || continue
    echo "$L" | grep -q javascript || continue
    echo "$L" | grep -qE '\bgo\b' || continue
    basename "$f" .yml
  done) )
  # ELO priority for the cross-language pass: blended top-level agent set (no
  # per-language fits exist yet for python/js/go — see design doc, deferred).
  SAT_SET="$(sat_set)"
  if [ "$SAT_SET" != "," ] && [ ${#BENCHES[@]} -gt 0 ]; then
    # shellcheck disable=SC2207
    BENCHES=( $(prioritize_benches "${BENCHES[@]}") )
    nsat=0
    for b in "${BENCHES[@]}"; do case "$SAT_SET" in *",$b,"*) nsat=$((nsat + 1));; esac; done
    log "elo-priority(cross-language): $(( ${#BENCHES[@]} - nsat )) signal first, $nsat saturated tail (source: $RATINGS_JSON)"
  fi
  TOTAL=${#BENCHES[@]}
  if [ "$TOTAL" -eq 0 ]; then
    log "no 4-language benchmarks — skipping cross-language pass"
  else
    # Round-robin cursor: take the next CHUNK benchmarks.
    OFFSET=$(cat "$CURSOR" 2>/dev/null || echo 0)
    case "$OFFSET" in (*[!0-9]*) OFFSET=0;; esac
    PICK=""; i=0
    while [ "$i" -lt "$CHUNK" ] && [ "$i" -lt "$TOTAL" ]; do
      idx=$(((OFFSET + i) % TOTAL))
      PICK="${PICK:+$PICK,}${BENCHES[$idx]}"
      i=$((i + 1))
    done
    NEXT=$(((OFFSET + CHUNK) % TOTAL))
    WRAPPED=0; [ "$NEXT" -le "$OFFSET" ] && WRAPPED=1
    mkdir -p "$(dirname "$CURSOR")"; echo "$NEXT" > "$CURSOR"
    log "cross-language cycle: $PICK (offset $OFFSET/$TOTAL -> $NEXT, wrapped=$WRAPPED)"
    PARK_SET=","   # parking is measured on ailang rows; it never thins the other languages
    split_pick "$PICK"
    run_chunk "cross-language" "$PICK_SIG" "$LANGS" 3
    run_chunk "cross-language(saturated)" "$PICK_SAT" "$LANGS" "$SAT_TRIALS"
  fi
fi

# 7. Regenerate the OS/Local JSON from the CURRENT VERSION's bank dir. Publishing is
#    the BUCKET SYNC in step 9 (runtime fetch, live in ~1 min) — the per-cycle git
#    commit is retired (W5); see BENCH_GIT_COMMIT above to restore it.
#    NEVER publish from the rolling ROOT: findSummaryFiles walks recursively, so a
#    root publish pools EVERY version's summaries into one table (the mixed-
#    attribution bug found 2026-07-20). --summarize regenerates the bank dir's
#    summary from raw files (interrupted suites never finalize one).
if [ -d "$ROLL/$VERSION" ] && ailang eval-publish "rolling-$(date +%Y%m%d)" --rotation "$ROLL/$VERSION" \
      --summarize --ailang-version "$VERSION" \
      --os-json docs/static/benchmarks/os/latest.json >>"$LOG" 2>&1; then
  # Stage first, THEN check the staged diff — `git diff --quiet -- <file>` ignores
  # untracked files, so on the first cycle (file not yet in git) it would silently
  # skip the commit and the dashboard would never publish. `git add` + --cached
  # detects both new and modified files.
  if [ "$BENCH_GIT_COMMIT" != "1" ]; then
    log "os/latest.json refreshed (offset $OFFSET) — bucket sync publishes it; git commit retired (W5)"
  else
  git add docs/static/benchmarks/os/latest.json 2>>"$LOG" || true
  if ! git diff --cached --quiet -- docs/static/benchmarks/os/latest.json 2>/dev/null; then
    git commit -q -m "data(os): incremental OS/Local rotation (offset $OFFSET)" \
      -m "Co-Authored-By: Claude Opus 4.8 (1M context) <noreply@anthropic.com>" 2>>"$LOG" || true
    if [ "$AUTOPUSH" = "1" ]; then
      # Publish every cycle that adds data so the dashboard fills incrementally.
      git pull --rebase --autostash origin dev >>"$LOG" 2>&1 || true
      git push origin dev >>"$LOG" 2>&1 && log "published + pushed (cycle; wrapped=$WRAPPED)" \
        || log "push failed (retry next cycle)"
    else
      log "committed locally (auto-push OFF — set OS_FILLER_PUSH=1 to publish)"
    fi
  fi
  fi
fi

# 7a. HARNESS-HEALTH ESCALATION. summary.json now separates "the subject was
#     measured and did badly" from "we failed to measure it" (RunMetrics.IsValid,
#     dominantly the api_error backstop). Those non-measurements are excluded from
#     every published pass rate — which is correct, and which is exactly why they
#     need a voice of their own: silently dropping them turns a harness outage
#     into a quietly smaller sample instead of an alert.
#
#     WHY: before the aggregator filtered, motoko published 86.0% on AILANG vs
#     pi's 92.7% and was read for weeks as the weakest AILANG harness. 11 of its
#     12 failures were zero-token non-starts; on rows where it actually ran it was
#     98.7%, the BEST of the three. The crash rate was being read as a model
#     result. Nobody was told, because nothing escalated.
#
#     Threshold is a RATE, not a count: a big rotation legitimately accumulates a
#     few transient ollama overloads. Fires to the controlplane inbox, which is
#     where a human triages — Discord is reserved for pass-rate regressions.
SUMMARY_JSON="$ROLL/$VERSION/summary.json"
INVALID_ALERT_PCT="${OS_FILLER_INVALID_ALERT_PCT:-5}"
if [ -f "$SUMMARY_JSON" ]; then
  INVALID_REPORT=$(python3 - "$SUMMARY_JSON" "$INVALID_ALERT_PCT" <<'PYEOF'
import json, sys
path, thresh = sys.argv[1], float(sys.argv[2])
try:
    d = json.load(open(path))
except Exception:
    sys.exit(0)
inv = d.get("invalid_excluded", 0)
total = d.get("total_result_files", 0)
if not inv or not total:
    sys.exit(0)
pct = 100.0 * inv / total
# A GLOBAL rate hides the thing worth alerting on. Measured 2026-09-02: motoko's
# AILANG non-start rate was 11/86 = 12.8% — the failure that made it look like the
# weakest AILANG harness — while the global rate was 2.0% and would not have
# tripped a 5% threshold. So alert on the worst (model, lang) slice too.
worst, worst_pct = None, 0.0
slice_tot, slice_inv = {}, {}
for bs in d.get("benchmarks", []):
    k = (bs.get("model", "?"), bs.get("lang", "?"))
    slice_tot[k] = slice_tot.get(k, 0) + bs.get("trials", 0) + bs.get("invalid_excluded", 0)
    slice_inv[k] = slice_inv.get(k, 0) + bs.get("invalid_excluded", 0)
for k, n in slice_tot.items():
    if n < 20:
        continue          # too few rows for a rate to mean anything
    p = 100.0 * slice_inv[k] / n
    if p > worst_pct:
        worst, worst_pct = k, p
if pct < thresh and worst_pct < thresh:
    sys.exit(0)
hotspot = ""
if worst and worst_pct >= thresh:
    hotspot = (" WORST SLICE: %s/%s at %.1f%% (%d of %d rows)."
               % (worst[0], worst[1], worst_pct, slice_inv[worst], slice_tot[worst]))
reasons = ", ".join(f"{k}={v}" for k, v in sorted(d.get("invalid_reasons", {}).items()))
unmeasured = d.get("unmeasured_tuples", 0)
print(f"{inv}/{total} rows ({pct:.1f}%) were NOT measurements and are excluded from "
      f"every published pass rate.{hotspot} reasons: {reasons or 'unspecified'}. "
      f"unmeasured (benchmark,model,lang) tuples: {unmeasured}. "
      f"This is a HARNESS health signal, not a model result — the subject never ran. "
      f"Triage: grep the excluded rows' stderr in {path.rsplit('/',1)[0]}/agent for the "
      f"failure mode (motoko startup crash / ollama 'maximum pending requests' / stdlib "
      f"type error), then re-run those tuples: --skip-existing retries invalid rows.")
PYEOF
)
  if [ -n "$INVALID_REPORT" ]; then
    log "HARNESS HEALTH: $INVALID_REPORT"
    ailang messages send controlplane "$INVALID_REPORT" \
      --title "OS rotation harness health: non-measurement rate >= ${INVALID_ALERT_PCT}% (${VERSION})" \
      --from "os-rotation-filler" >>"$LOG" 2>&1 || true
  fi
fi

# 7b. Version-trend: keep docs/static/benchmarks/os/history.json fresh for the
#     CURRENT version EVERY cycle (idempotent append/replace of the $VERSION entry;
#     NO --reset — that's a post-release-only action). This is what makes the
#     "Local-rig version trend" panel fill in as coverage grows. Previously
#     history.json was updated ONLY by the manual post-release snapshot, so between
#     releases the trend went stale/empty (the "weeks of no data" bug). Now the rig
#     refreshes it itself as the AILANG-first pass banks results.
if [ -n "$VERSION" ] && [ -d "$ROLL/$VERSION" ]; then
  if bash tools/os-release-snapshot.sh "$VERSION" >>"$LOG" 2>&1; then
    if [ "$BENCH_GIT_COMMIT" != "1" ]; then
      log "version-trend history refreshed (${VERSION}) — bucket sync publishes it; git commit retired (W5)"
    else
    # snapshot rewrites BOTH history.json and latest.json (per-version source)
    git add docs/static/benchmarks/os/history.json docs/static/benchmarks/os/latest.json 2>>"$LOG" || true
    if ! git diff --cached --quiet -- docs/static/benchmarks/os/history.json docs/static/benchmarks/os/latest.json 2>/dev/null; then
      git commit -q -m "data(os): refresh version-trend history for ${VERSION}" \
        -m "Co-Authored-By: Claude Opus 4.8 (1M context) <noreply@anthropic.com>" 2>>"$LOG" || true
      if [ "$AUTOPUSH" = "1" ]; then
        git pull --rebase --autostash origin dev >>"$LOG" 2>&1 || true
        git push origin dev >>"$LOG" 2>&1 && log "version-trend history pushed (${VERSION})" \
          || log "version-trend push failed (retry next cycle)"
      else
        log "version-trend history committed locally (auto-push OFF)"
      fi
    fi
    fi
  else
    log "version-trend snapshot failed for ${VERSION} (continuing)"
  fi
fi

# 8. UNIFIED dashboard: fold the local rotation into the MAIN leaderboard
#    (docs/static/benchmarks/latest.json) so on-device models sit alongside the
#    cloud frontier in the primary tables — the whole point of the on-device
#    roster is cloud comparison. This re-runs eval-report on the CLOUD baseline
#    of the current release WITH --merge <this rotation version>, but only when
#    that release's cloud baseline already exists (mid-cycle before a release it
#    won't, and cloud-only stays authoritative until post-release re-publishes).
#    Committed to the same LOCAL-only-by-default policy as the OS JSON above.
# 8a) Agent-mode rating persist (M-EVAL-ROLLING-ELO M2): keep observatory.db's
#     agent ratings fresh from the rotation bank instead of manual-only refits
#     (they were 4 weeks stale, 3 models, when this landed). Standard mode is
#     persisted at release time by the post-release skill; the rotation is the
#     agent-mode corpus. Failure is logged, never fatal — ratings staleness must
#     not block publishing.
if [ -d "$ROLL/$VERSION" ]; then
  if go run ./tools/eval-elo "$ROLL/$VERSION" --mode agent --persist "$HOME/.ailang/state/observatory.db" >>"$LOG" 2>&1; then
    log "agent ratings + trial_history persisted from $ROLL/$VERSION"
  else
    log "agent rating persist FAILED (non-fatal; see log)"
  fi
fi

AILANG_VER="$(tr -d '[:space:]' < std/VERSION 2>/dev/null || true)"
if [ -n "$AILANG_VER" ] && { [ -d "eval_results/baselines/${AILANG_VER}" ] || [ -d eval_results/rotation/cloud-rolling ]; }; then
  if bash tools/publish-unified-dashboard.sh "$AILANG_VER" >>"$LOG" 2>&1; then
    if [ "$BENCH_GIT_COMMIT" != "1" ]; then
      log "unified dashboard refreshed (${AILANG_VER}) — bucket sync publishes it; git commit retired (W5)"
    else
    git add docs/static/benchmarks/latest.json 2>>"$LOG" || true
    if ! git diff --cached --quiet -- docs/static/benchmarks/latest.json 2>/dev/null; then
      git commit -q -m "data(dashboard): unify local rotation into main leaderboard (${AILANG_VER})" \
        -m "Co-Authored-By: Claude Opus 4.8 (1M context) <noreply@anthropic.com>" 2>>"$LOG" || true
      if [ "$AUTOPUSH" = "1" ]; then
        git pull --rebase --autostash origin dev >>"$LOG" 2>&1 || true
        git push origin dev >>"$LOG" 2>&1 && log "unified dashboard pushed (${AILANG_VER})" \
          || log "unified push failed (retry next cycle)"
      else
        log "unified dashboard committed locally (auto-push OFF)"
      fi
    fi
    fi
  else
    log "unified dashboard publish skipped/failed for ${AILANG_VER} (continuing)"
  fi
else
  log "no cloud baseline for ${AILANG_VER:-unknown} yet — unified publish deferred to post-release"
fi

# 9. Bucket sync (M-EVAL-DATA-HOSTING-DECOUPLE): push the 3 refreshed JSONs to the
#    private GCS bucket EVERY cycle so the docs site — which fetches them at runtime
#    via the dashboard's /benchmarks/ route — shows new data within ~1 min, with no
#    site rebuild / GitHub Pages deploy. This is now the ONLY publish path between
#    releases (W5 retired the per-cycle git commits); the in-build fallback copy is
#    refreshed once per release by post-release (W4). Opt out with BENCH_BUCKET_SYNC=0.
#    Never fails the cycle — but note that with git retired, a sync failure means the
#    site keeps serving the previous cycle's data rather than silently going stale.
BENCH_SYNC="${BENCH_BUCKET_SYNC:-1}"
BENCH_BUCKET="${BENCHMARKS_BUCKET:-ailang-multivac-dev-benchmarks}"
if [ "$BENCH_SYNC" = "1" ] && command -v gsutil >/dev/null 2>&1; then
  synced=0
  for rel in latest.json os/latest.json os/history.json; do
    src="docs/static/benchmarks/$rel"
    [ -f "$src" ] || continue
    if gsutil -q -h "Cache-Control:public, max-age=60" cp "$src" "gs://$BENCH_BUCKET/$rel" >>"$LOG" 2>&1; then
      synced=$((synced + 1))
    else
      log "bucket sync failed for $rel (continuing)"
    fi
  done
  [ "$synced" -gt 0 ] && log "bucket sync: $synced/3 JSONs → gs://$BENCH_BUCKET (runtime dashboard fetch)"
elif [ "$BENCH_SYNC" = "1" ]; then
  log "bucket sync skipped: gsutil not on PATH"
fi

# 10. DARK-MODEL ALARM — an active model banking ZERO rows for this version must
#     reach a human, not just this log (tools/rig-model-health.sh has the 11-03
#     motoko incident). Alerts the prod user inbox once per (version, dark set);
#     re-alerts when the set changes, and says so when it clears.
DARK_STATE="$HOME/.ailang/state/rig-model-dark"
DARK_STAMP="$DARK_STATE/${VERSION:-unknown}"
HEALTH_OUT="$(bash tools/rig-model-health.sh --vdir "$VDIR" --models "$AILANG_PASS_MODELS" 2>&1)"; HEALTH_RC=$?
send_user_alert() { # TITLE BODY
  AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac \
    ailang messages send user "$2" --title "$1" --from os-rotation-filler --force >>"$LOG" 2>&1 \
    || log "dark-model alarm: SEND FAILED — the alert below did not reach the user inbox"
}
case "$HEALTH_RC" in
  3)
    DARK_SET="$(printf '%s\n' "$HEALTH_OUT" | sed -n 's/^DARK //p' | sort | tr '\n' ' ' | sed 's/ $//')"
    log "MODEL DARK ($VERSION): $DARK_SET — banking zero valid rows while peers bank"
    if [ "$(cat "$DARK_STAMP" 2>/dev/null)" != "$DARK_SET" ]; then
      WHY=""
      for m in $DARK_SET; do
        r="$(tail -n +"${CYCLE_LOG_START:-1}" "$LOG" | grep -F "$m: " | grep -iE "canary|fail|error" | tail -1 | cut -c1-600)"
        WHY="${WHY}- \`$m\`: ${r:-no failure line in this cycle log — check /tmp/ailang-os-filler.log}"$'\n'
      done
      send_user_alert "Rig: model(s) banking nothing on $VERSION" "$(printf '**The local-rig rotation is running without:** %s\n\nVersion bank `%s`:\n```\n%s\n```\nLast failure seen this cycle:\n%s\nThe coverage gate cannot complete while a model is dark, so the rotation keeps spending GPU on the other models only. Fix the model (usually its pre-flight canary: `$TMPDIR/motoko-stderr-canary-*.log`) or drop it from `OS_FILLER_MODELS`.' "$DARK_SET" "$VDIR" "$HEALTH_OUT" "$WHY")"
      mkdir -p "$DARK_STATE"; printf '%s' "$DARK_SET" > "$DARK_STAMP"
    fi
    ;;
  0)
    if [ -f "$DARK_STAMP" ]; then
      log "dark-model alarm cleared ($VERSION): $(cat "$DARK_STAMP") banking again"
      send_user_alert "Rig: dark model(s) recovered on $VERSION" "$(printf 'Previously dark: %s. Every active model now banks valid rows on `%s`:\n```\n%s\n```' "$(cat "$DARK_STAMP")" "$VERSION" "$HEALTH_OUT")"
      rm -f "$DARK_STAMP"
    fi
    ;;
  *) log "dark-model alarm: health check FAILED (rc=$HEALTH_RC): $HEALTH_OUT" ;;
esac

log "cycle done"
