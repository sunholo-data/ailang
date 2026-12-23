#!/usr/bin/env bash
# Temporary M-PLATFORM-SPLIT Stage 3B path freeze check.
#
# Records the exact Stage 3B copy anchor (v1.6.0-rc.1 @ 412865e4d07715bfd14a5221ac5174196774ca52)
# and blocks uncoordinated edits to trees being migrated into private
# sunholo-data/ailang-ops so Stage 3C-2 pruning cannot silently drop work.
#
# Emergency prod hotfixes during Stage 3B must include a paired PR link in the
# PR title/body:
#   stage3b-paired-ops-pr: sunholo-data/ailang-ops#<N>
#
# Removed in Stage 3C-2 when the frozen trees are pruned from sunholo-data/ailang.
set -euo pipefail

export STAGE3B_COPY_TAG="v1.6.0-rc.1"
export STAGE3B_COPY_SHA="412865e4d07715bfd14a5221ac5174196774ca52"

BASE_SHA="${1:-}"
HEAD_SHA="${2:-HEAD}"
PR_TEXT_FILE="${3:-}"

if [ -z "$BASE_SHA" ]; then
  echo "stage3b-freeze: no base SHA provided (non-PR run); anchor=${STAGE3B_COPY_TAG} (${STAGE3B_COPY_SHA})"
  exit 0
fi

CHANGED=$(git diff --name-only "${BASE_SHA}...${HEAD_SHA}" || true)
if [ -z "$CHANGED" ]; then
  echo "stage3b-freeze: no changed files"
  exit 0
fi

FROZEN=$(printf '%s\n' "$CHANGED" | grep -E '^(internal/ops/|cmd/ailang-ops/|docker/|deploy/|executor_oauth/|tools/finetune/|cloudbuild-.*\.yaml$)' || true)
if [ -z "$FROZEN" ]; then
  echo "stage3b-freeze: OK (0 frozen ops/deploy paths touched; anchor=${STAGE3B_COPY_TAG})"
  exit 0
fi

if [ -n "$PR_TEXT_FILE" ] && [ -f "$PR_TEXT_FILE" ] && grep -qE 'stage3b-paired-ops-pr:[[:space:]]*[^[:space:]]+' "$PR_TEXT_FILE"; then
  echo "stage3b-freeze: ALLOWED via stage3b-paired-ops-pr override (anchor=${STAGE3B_COPY_TAG}):"
  printf '%s\n' "$FROZEN" | sed 's/^/  /'
  exit 0
fi

echo "::error::M-PLATFORM-SPLIT Stage 3B freeze: these paths are frozen at ${STAGE3B_COPY_TAG} (${STAGE3B_COPY_SHA}) during migration to sunholo-data/ailang-ops:"
printf '%s\n' "$FROZEN" | sed 's/^/  /'
echo ""
echo "Land ops/deploy changes in private sunholo-data/ailang-ops instead."
echo "For an emergency prod hotfix that must land in both repos, include in the PR body:"
echo "  stage3b-paired-ops-pr: sunholo-data/ailang-ops#<PR_NUMBER>"
exit 1
