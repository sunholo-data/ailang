#!/usr/bin/env bash
# Fetch scidonia/vericode-benchmark (Tessera, Apache-2.0) at a pinned commit.
# Usage: tools/thirdparty-bench/tessera/fetch.sh <dest-dir>
set -euo pipefail

DEST="${1:?usage: fetch.sh <dest-dir>}"
PINNED_SHA="5e65628148f19ec1dcf939a1bc91206bd3a62af4"

if [ -d "$DEST/.git" ]; then
  cur="$(git -C "$DEST" rev-parse HEAD 2>/dev/null || true)"
  if [ "$cur" = "$PINNED_SHA" ]; then
    echo "tessera already at $PINNED_SHA in $DEST"
    exit 0
  fi
fi

rm -rf "$DEST"
git clone --depth 1 https://github.com/scidonia/vericode-benchmark.git "$DEST"
if [ "$(git -C "$DEST" rev-parse HEAD)" != "$PINNED_SHA" ]; then
  git -C "$DEST" fetch --depth 1 origin "$PINNED_SHA"
  git -C "$DEST" checkout --detach "$PINNED_SHA"
fi
echo "tessera pinned at $PINNED_SHA in $DEST"
