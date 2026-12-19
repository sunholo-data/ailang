#!/usr/bin/env bash
#
# check_file_sizes.sh — First-party Go file-size gate (>800 lines).
#
# Widened from `find internal cmd` (#584, ruled 2026-12-15) to cover every
# first-party Go file in the repository using a deny-list enumeration so new
# top-level Go directories are automatically in scope.
#
# Modes:
#   check_file_sizes.sh               Run the gate (exit 0 clean, 1 violation, 2 setup/vacuity).
#   check_file_sizes.sh --print-files Print enumerated first-party Go paths (relative, sorted).
#
# Environment overrides (used by scripts/test_check_file_sizes.sh):
#   AILANG_FILE_SIZES_ROOT            Repo root to scan (default: parent of scripts/).
#   AILANG_FILE_SIZES_BASELINE        Baseline file path (default: <root>/scripts/file_size_baseline.txt).
#   AILANG_FILE_SIZES_MIN             Minimum enumerated file count floor (default: 4000).
#   AILANG_FILE_SIZES_REQUIRED_ROOTS  Space-separated roots that must each yield >=1 file
#                                     (default: "cmd internal serveapi scripts tools").
#                                     Set explicitly to "" in small fixture tests.
#
# Exclusions:
#   .git             — VCS metadata, not source.
#   third_party      — vendored code (ruled exempt #584; internal/third_party has 10 files >800 LOC).
#   vendor           — defensive; standard Go vendored dependencies.
#   node_modules     — defensive; JS dependencies.
#   .claude/worktrees — nested agent-harness checkouts.
#   ./eval_results   — generated/mostly-gitignored scratch output.

set -euo pipefail

LIMIT=800
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEFAULT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
SCAN_ROOT="${AILANG_FILE_SIZES_ROOT:-$DEFAULT_ROOT}"
BASELINE="${AILANG_FILE_SIZES_BASELINE:-$SCAN_ROOT/scripts/file_size_baseline.txt}"
MIN_GO_FILES="${AILANG_FILE_SIZES_MIN:-4000}"
if [ "${AILANG_FILE_SIZES_REQUIRED_ROOTS+x}" = "x" ]; then
  REQUIRED_ROOTS="$AILANG_FILE_SIZES_REQUIRED_ROOTS"
else
  REQUIRED_ROOTS="cmd internal serveapi scripts tools"
fi

PRINT_ONLY=0
if [ "${1:-}" = "--print-files" ]; then
  PRINT_ONLY=1
elif [ "${1:-}" != "" ]; then
  echo "Usage: $0 [--print-files]" >&2
  exit 2
fi

if [ ! -d "$SCAN_ROOT" ]; then
  echo "SETUP ERROR: scan root does not exist: $SCAN_ROOT" >&2
  exit 2
fi

case "$MIN_GO_FILES" in
  ''|*[!0-9]*)
    echo "SETUP ERROR: AILANG_FILE_SIZES_MIN must be a non-negative integer, got '$MIN_GO_FILES'" >&2
    exit 2
    ;;
esac

cd "$SCAN_ROOT"

TMP_DIR="$(mktemp -d)" || exit 2
trap 'rm -rf "$TMP_DIR"' EXIT

# Single definition of "first-party Go file".
find . -name '*.go' \
  -not -path './.git/*' \
  -not -path '*/third_party/*' \
  -not -path '*/vendor/*' \
  -not -path '*/node_modules/*' \
  -not -path '*/.claude/worktrees/*' \
  -not -path './eval_results/*' \
  | sed 's|^\./||' | sort > "$TMP_DIR/files.txt"

FILE_COUNT="$(wc -l < "$TMP_DIR/files.txt" | tr -d ' ')"

if [ "$PRINT_ONLY" -eq 1 ]; then
  if [ "$FILE_COUNT" -eq 0 ]; then
    echo "INSTRUMENT BROKEN: enumerated ZERO first-party Go files under $SCAN_ROOT" >&2
    exit 2
  fi
  cat "$TMP_DIR/files.txt"
  exit 0
fi

# Anti-vacuity floor: a broken find expression must fail loudly, not pass empty.
if [ "$FILE_COUNT" -lt "$MIN_GO_FILES" ]; then
  echo "INSTRUMENT BROKEN: enumerated only $FILE_COUNT first-party Go files (floor: $MIN_GO_FILES) — the enumeration came back short; fix the find expression or floor" >&2
  exit 2
fi

for root in $REQUIRED_ROOTS; do
  if ! grep -q "^${root}/" "$TMP_DIR/files.txt"; then
    echo "INSTRUMENT BROKEN: required root '${root}/' contributed ZERO Go files — the enumeration came back short; fix the find expression or floor" >&2
    exit 2
  fi
done

if [ ! -f "$BASELINE" ]; then
  echo "SETUP ERROR: missing baseline file: $BASELINE" >&2
  exit 2
fi

# Count lines in batches (avoids one wc subprocess per file).
: > "$TMP_DIR/sizes.txt"
if [ "$FILE_COUNT" -gt 0 ]; then
  while IFS= read -r relpath; do
    printf '%s\0' "$relpath"
  done < "$TMP_DIR/files.txt" | xargs -0 wc -l | awk '$2 != "total" { sub(/^\.\//, "", $2); print $1, $2 }' > "$TMP_DIR/sizes.txt"
fi

# Normalize baseline (skip empty lines and # comments).
awk 'NF >= 2 && $1 !~ /^#/ { print $1, $2 }' "$BASELINE" > "$TMP_DIR/baseline.txt"

# Check every enumerated file against baseline (if listed) or LIMIT, and verify
# every baseline entry still exists on disk — in one awk pass (bash 3.2 safe).
# Uses FILENAME == base_file rather than NR == FNR so an empty baseline file
# never causes sizes.txt to be misread as the baseline.
AWK_RC=0
awk -v limit="$LIMIT" -v baseline_path="$BASELINE" -v base_file="$TMP_DIR/baseline.txt" -v seen_count="$FILE_COUNT" '
  FILENAME == base_file {
    if (NF >= 2 && $1 !~ /^#/) {
      if ($2 !~ /^[0-9]+$/) {
        printf "SETUP ERROR: invalid baseline count '\''%s'\'' for %s in %s\n", $2, $1, baseline_path > "/dev/stderr"
        setup_err = 1
        exit 2
      }
      base[$1] = $2 + 0
      base_count++
    }
    next
  }
  {
    size = $1 + 0
    file = $2
    seen[file] = 1
    if (file in base) {
      b = base[file]
      if (size > b) {
        printf "FAIL: %s: %d lines (grew past grandfathered size %d)\n", file, size, b
        violations = 1
      } else if (size < b) {
        printf "FAIL: %s: %d lines (below grandfathered size %d; tighten the baseline in %s)\n", file, size, b, baseline_path
        violations = 1
      }
    } else if (size > limit) {
      printf "FAIL: %s: %d lines (exceeds %d)\n", file, size, limit
      violations = 1
    }
  }
  END {
    if (setup_err) exit 2
    for (f in base) {
      if (!(f in seen)) {
        printf "FAIL: %s: baseline entry (size %d) missing on disk — delete from %s\n", f, base[f], baseline_path
        violations = 1
      }
    }
    if (violations) {
      printf "WARNING: Files exceed %d-line limit or drift from grandfather baseline. Split for AI maintainability.\n", limit
      exit 1
    }
    printf "OK: all %d first-party Go files within %d-line limit (%d grandfathered)\n", seen_count, limit, base_count
  }
' "$TMP_DIR/baseline.txt" "$TMP_DIR/sizes.txt" || AWK_RC=$?
exit "$AWK_RC"
