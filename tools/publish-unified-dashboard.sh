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
# A rolling publish (no baseline for this exact version) still carries the newest
# release baseline: the rolling bank does not hold baseline rows. Without this,
# publishing as v1.0.0-rc.4 on 2026-12-05 fell back to the rolling bank alone and
# dropped the whole v1.0.0 baseline (729 Python + 765 AILANG rows), leaving the
# standard Python ELO with one model last run on v0.41.0. Only the newest baseline:
# merging all 43 would bring back long-retired models.
if [ "$ROLLING" = "1" ]; then
  LATEST_BASELINE="$(ls -d eval_results/baselines/v*/ 2>/dev/null | sed 's#/$##' | grep -v -- '-candidate$' | sort -V | tail -1)"
  if [ -n "$LATEST_BASELINE" ]; then
    MERGE_ARGS+=(--merge "$LATEST_BASELINE")
    echo "   last baseline  : $LATEST_BASELINE (no baseline for ${VERSION}; newest release baseline merged)"
  fi
fi
if [ "$ROLLING" = "0" ] && [ -d "$CLOUD_ROLLING_DIR" ]; then
  MERGE_ARGS+=(--merge "$CLOUD_ROLLING_DIR")
  echo "   cloud rolling  : $CLOUD_ROLLING_DIR (models not in the baseline keep their last measured version)"
fi
n_local=0
for d in eval_results/rotation/os-rolling/*/; do
  [ -d "$d" ] && MERGE_ARGS+=(--merge "${d%/}") && n_local=$((n_local + 1))
done
echo "   local rotation : all versions (${n_local} dirs, newest result wins)"

# The bucket copy is what the site serves (see the sync at the end), and other
# publishers write it too (the local-model filler). Before regenerating, carry
# over any history entry the bucket has and this checkout lacks, keyed by
# version: eval-report preserves the local history, so a blind upload would
# erase them (2026-12-03: 10 entries, v0.54.19..v0.60.6, existed only there).
if [ "${BENCH_BUCKET_SYNC:-1}" = "1" ]; then
  BENCH_BUCKET="${BENCHMARKS_BUCKET:-ailang-multivac-dev-benchmarks}"
  command -v gsutil >/dev/null 2>&1 || { echo "error: gsutil not on PATH (needed to merge and publish gs://$BENCH_BUCKET/latest.json); BENCH_BUCKET_SYNC=0 publishes locally only" >&2; exit 1; }
  BUCKET_COPY="$(mktemp)"; MERGED="$(mktemp)"
  if ! gsutil -q cp "gs://$BENCH_BUCKET/latest.json" "$BUCKET_COPY"; then
    echo "error: cannot read gs://$BENCH_BUCKET/latest.json to merge its history; refusing to publish over it" >&2
    exit 1
  fi
  if ! jq --slurpfile b "$BUCKET_COPY" '
      (.history // []) as $h | ($h | map(.version)) as $have
      | .history = ($h + [($b[0].history // [])[] | select(.version as $v | ($have | index($v)) | not)]
                    | sort_by(.timestamp) | reverse)' \
      docs/static/benchmarks/latest.json > "$MERGED"; then
    echo "error: merging the bucket history failed; nothing published" >&2
    exit 1
  fi
  added=$(( $(jq '.history | length' "$MERGED") - $(jq '.history // [] | length' docs/static/benchmarks/latest.json) ))
  mv "$MERGED" docs/static/benchmarks/latest.json; rm -f "$BUCKET_COPY"
  echo "   bucket history : $added entr$( [ "$added" = 1 ] && echo y || echo ies) only in gs://$BENCH_BUCKET carried over"
fi

# ${arr[@]+...}: bash 3.2 under set -u treats an empty array expansion as unbound.
"$AILANG" eval-report "$BASELINE_DIR" "$VERSION" \
  ${MERGE_ARGS[@]+"${MERGE_ARGS[@]}"} --format=json

status=$?
if [ "$status" -ne 0 ]; then
  echo "error: eval-report failed (exit $status)" >&2
  exit "$status"
fi

echo "== done: docs/static/benchmarks/latest.json refreshed (cloud + local) =="

# Make it live. The docs page reads latest.json from the dashboard's
# /benchmarks/ route (gs://$BENCH_BUCKET) FIRST and uses the in-build copy only
# when that fails (docs/src/lib/benchmarkFetch.js), so a publish that skips the
# bucket is invisible on the site however often the site redeploys. Until
# 2026-12-03 only the local-model filler synced the bucket; with it paused, the
# page kept serving the 11-24 snapshot after the v1.0.0 baseline was published.
# Same bucket and opt-out as tools/launchd/os-rotation-filler.sh step 9. Only
# latest.json: os/*.json belong to the filler. History was merged above.
if [ "${BENCH_BUCKET_SYNC:-1}" = "1" ]; then
  if ! gsutil -q -h "Cache-Control:public, max-age=60" cp docs/static/benchmarks/latest.json "gs://$BENCH_BUCKET/latest.json"; then
    echo "error: bucket sync failed — latest.json is written locally but NOT live on the site." >&2
    exit 1
  fi
  echo "== live: latest.json → gs://$BENCH_BUCKET (the site picks it up within ~1 min) =="
else
  echo "== bucket sync skipped (BENCH_BUCKET_SYNC=0): the site still serves the previous copy =="
fi
