#!/usr/bin/env bash
# Agent-side download of the PLE pilot tasks (M-EVAL-LONG-HORIZON-PLE).
#
# Fetches task.toml, instruction.md and environment/ for each task in
# SELECTION.ids at the pinned dataset commit. It NEVER fetches a task's tests/
# (the graders) or solution/: fair play (PLE docs/rules.md) — graders are fetched
# only by grade.py, into a private directory that no worktree or prompt sees.
#
# Usage: fetch.sh <dest-dir>
# Needs: uv, and a Hugging Face login with access to the gated dataset
#        (`uvx --from 'huggingface_hub[cli]' hf auth login`).
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
DEST="${1:?usage: fetch.sh <dest-dir>}"
REPO="google/physical-engineerings-last-exam"
REV="9ca4de831267dd81750f958c6c6c58df6407104b"   # SELECTION.md pins this commit
IDS="$(tr -d ' \n' < "$HERE/SELECTION.ids")"

mkdir -p "$DEST"
uvx --from huggingface_hub python -I - "$REPO" "$REV" "$DEST" "$IDS" <<'PY'
import sys
from pathlib import Path
from huggingface_hub import snapshot_download

repo, rev, dest, ids = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4].split(",")
allow = []
for t in ids:
    allow += [f"tasks/{t}/task.toml", f"tasks/{t}/instruction.md",
              f"tasks/{t}/environment/*", f"tasks/{t}/environment/**"]
snapshot_download(repo, repo_type="dataset", revision=rev, local_dir=dest,
                  allow_patterns=allow,
                  ignore_patterns=["*/tests/*", "*/tests/**", "*/solution/*", "*/solution/**"])
# Belt and braces: a wildcard once caught tests/ files (2026-12-06). Refuse loudly.
leaked = [p for p in Path(dest).rglob("*") if "tests" in p.relative_to(dest).parts[:3] and p.is_file()]
if leaked:
    sys.exit(f"fetch.sh: refusing — {len(leaked)} grader path(s) under tests/ were downloaded; delete {dest} unread")
print(f"fetched {len(ids)} task(s) at {rev[:8]} into {dest}")
PY
