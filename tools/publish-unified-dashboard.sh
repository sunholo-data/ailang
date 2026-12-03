#!/usr/bin/env bash
# publish-unified-dashboard.sh — regenerate the MAIN dashboard JSON
# (docs/static/benchmarks/latest.json) with CLOUD baseline results AND
# LOCAL on-device rotation results UNIFIED into a single leaderboard.
#
# The on-device roster (opencode/pi/motoko qwen3.6, gemma4) exists to be
# compared against the cloud frontier — but it banks into a separate rotation
# dir (eval_results/rotation/os-rolling/<version>/) and never reaches the main
# tables on its own. This script is the single command that publishes both
# together, using `eval-report --merge` to concatenate the two result sets
# before aggregation (cloud + local models share one ratings.agent leaderboard).
#
# Usage:
#   tools/publish-unified-dashboard.sh <version>
#   tools/publish-unified-dashboard.sh v0.29.2
#
# If no version is given, falls back to std/VERSION (the current build's
# release tag). The rotation dir is included via --merge ONLY when it exists,
# so a release with no local data yet still publishes the cloud-only view.
#
# IMPORTANT: eval-report writes latest.json itself and preserves history — do
# NOT redirect its stdout (see .claude/rules/eval.md). This script therefore
# lets stdout flow to the terminal.
set -uo pipefail

REPO="$(cd "$(dirname "$0")/.." && pwd)"
cd "$REPO" || exit 1

# Prefer the freshly-built binary if present, else fall back to PATH `ailang`.
AILANG="$REPO/bin/ailang"
[ -x "$AILANG" ] || AILANG="ailang"

VERSION="${1:-}"
if [ -z "$VERSION" ]; then
  VERSION="$(tr -d '[:space:]' < std/VERSION 2>/dev/null || true)"
fi
if [ -z "$VERSION" ]; then
  echo "error: no version given and std/VERSION is empty" >&2
  echo "usage: $0 <version>" >&2
  exit 1
fi

BASELINE_DIR="eval_results/baselines/${VERSION}"
# Cloud models are measured over time, one placement at a time (model-manager
# §5.5), not in a per-release baseline. Between releases the cloud side of the
# dashboard is the rolling bank; each model's row carries its own lastRun date.
CLOUD_ROLLING_DIR="eval_results/rotation/cloud-rolling"

ROLLING=0
if [ ! -d "$BASELINE_DIR" ]; then
  if [ -d "$CLOUD_ROLLING_DIR" ]; then
    BASELINE_DIR="$CLOUD_ROLLING_DIR"
    ROLLING=1
  else
    echo "error: no cloud results: neither $BASELINE_DIR nor $CLOUD_ROLLING_DIR exists" >&2
    exit 1
  fi
fi

echo "== publishing unified dashboard for ${VERSION} =="
echo "   cloud baseline : $BASELINE_DIR"

# Both modes merge the WHOLE rolling bank: the cloud rolling dir and EVERY
# version's local rotation. A model is never dropped from the dashboard because
# it was not re-run for this release; its rows keep the newest result per
# (model, benchmark, lang, mode, trial) slot, and benchmarkEvidence carries each
# row's latestVersion and lastRun, so the page shows the version it was last
# measured on. A release baseline is newer than the bank, so it wins its slots.
# (Release mode used to merge only this version's rotation: publishing the
# v1.0.0 baseline on 2026-12-03 cut the dashboard from 19 models to 6.)
# Local rotation: the filler resets its accumulator at each release, so the
# current version's dir is usually near empty (v0.52.5 had 0 files).
MERGE_ARGS=()
if [ "$ROLLING" = "0" ] && [ -d "$CLOUD_ROLLING_DIR" ]; then
  MERGE_ARGS+=(--merge "$CLOUD_ROLLING_DIR")
  echo "   cloud rolling  : $CLOUD_ROLLING_DIR (models not in the baseline keep their last measured version)"
fi
n_local=0
for d in eval_results/rotation/os-rolling/*/; do
  [ -d "$d" ] && MERGE_ARGS+=(--merge "${d%/}") && n_local=$((n_local + 1))
done
echo "   local rotation : all versions (${n_local} dirs, newest result wins)"

# ${arr[@]+...}: bash 3.2 under set -u treats an empty array expansion as unbound.
"$AILANG" eval-report "$BASELINE_DIR" "$VERSION" \
  ${MERGE_ARGS[@]+"${MERGE_ARGS[@]}"} --format=json

status=$?
if [ "$status" -ne 0 ]; then
  echo "error: eval-report failed (exit $status)" >&2
  exit "$status"
fi

echo "== done: docs/static/benchmarks/latest.json refreshed (cloud + local) =="
