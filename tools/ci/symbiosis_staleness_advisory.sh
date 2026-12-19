#!/usr/bin/env bash
# symbiosis_staleness_advisory.sh — Non-blocking GitHub Actions CI advisory for Symbiosis Clause 1.
#
# Runs tools/symbiosis_staleness/main.ail (--mode ci-advisory, --caps IO,FS,Env)
# against the PR or push diff. Whenever a change touches the AILANG language surface
# (syntax/compiler, stdlib exports, or teaching prompts), emits a ::notice::
# annotation and appends the Studio rig command to $GITHUB_STEP_SUMMARY.
#
# Reports only; never blocks CI (Clause 1).
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO"

AILANG_BIN="${AILANG_BIN:-$REPO/bin/ailang}"
if [ ! -x "$AILANG_BIN" ]; then
  if command -v ailang >/dev/null 2>&1; then
    AILANG_BIN="$(command -v ailang)"
  else
    echo "[symbiosis-staleness-advisory] ailang binary not found at $AILANG_BIN" >&2
    exit 2
  fi
fi

WORK_TMP="${RUNNER_TEMP:-${TMPDIR:-/tmp}}"
DIFF_OUT="$WORK_TMP/symbiosis-changed-files.$$"
trap 'rm -f "$DIFF_OUT"' EXIT

BASE_REF="${SYMBIOSIS_BASE_REF:-}"
HEAD_REF="${SYMBIOSIS_HEAD_REF:-HEAD}"

if [ -n "${SYMBIOSIS_DIFF_FILE:-}" ]; then
  cp "$SYMBIOSIS_DIFF_FILE" "$DIFF_OUT"
  [ -n "$BASE_REF" ] || BASE_REF="origin/dev"
elif [ "${GITHUB_EVENT_NAME:-}" = "pull_request" ] && [ -n "${GITHUB_EVENT_PATH:-}" ] && [ -f "${GITHUB_EVENT_PATH:-}" ]; then
  BASE_REF="$(python3 -I -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["pull_request"]["base"]["sha"])' "$GITHUB_EVENT_PATH")"
  HEAD_REF="$(python3 -I -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["pull_request"]["head"]["sha"])' "$GITHUB_EVENT_PATH")"
  git diff --name-only "${BASE_REF}...${HEAD_REF}" > "$DIFF_OUT"
else
  BASE_REF="${BASE_REF:-HEAD^}"
  git diff --name-only "${BASE_REF}..${HEAD_REF}" > "$DIFF_OUT"
fi

PROMPT_SHA="$(python3 -I -c 'import hashlib; print(hashlib.sha256(open("prompts/ft-compact-v1.md","rb").read()).hexdigest())')"

"$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_staleness/main.ail \
  --mode ci-advisory \
  --manifest tools/finetune/ailang_12b_releases.json \
  --diff-file "$DIFF_OUT" \
  --base-ref "$BASE_REF" \
  --head-ref "$HEAD_REF" \
  --head-prompt-sha256 "$PROMPT_SHA" \
  --github-step-summary "${GITHUB_STEP_SUMMARY:-}"
