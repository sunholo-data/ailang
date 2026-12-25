#!/usr/bin/env bash
#
# check_boundaries.sh — Architecture boundary gate for AILANG.
#
# Enforces the LOGICAL layering documented in ARCHITECTURE.md over the
# CURRENT physical repository tree (#584, updated in M-PLATFORM-SPLIT Stage 3C
# after dashboard/ops services moved to private sunholo-data/ailang-ops):
#   CORE      = the compiler/runtime: parser, types, eval, core, elaborate,
#               effects, builtins, lexer, ast, pipeline, runtime, link, iface
#   BRIDGE    = pkg/embed — the public Go embedding surface for external
#               consumers (including private sunholo-data/ailang-ops).
#   HOST      = composition roots: cmd, internal/apiserver, serveapi — may
#               import the compiler directly (like cmd/), must never be
#               imported by CORE.
#   SHARED    = classified internal/ helper/tooling/platform packages not in
#               CORE/HOST (third_party is vendored, exempt).
#   TOOLING   = top-level non-layer-policed Go dirs: scripts, tools, tests,
#               examples, std.
#
# Rules enforced:
#   Rule 1: no CORE package imports any HOST package (or removed internal/ops).
#   Rule 2: completeness census — every non-third_party dir in internal/ must
#           appear in exactly one layer array; every top-level dir containing
#           .go files must be classified as HOST, PUBLIC, INTERNAL, or TOOLING;
#           every policed dir must exist (prevents silent drift on package rename).
#
# Matching is anchored on quoted Go import paths of the form
#   "github.com/sunholo-data/ailang/..."
# (NOT a naive un-anchored grep, which never matches real import lines).
#
# Environment overrides (used by scripts/test_check_boundaries.sh):
#   AILANG_BOUNDARIES_ROOT  Repo root to check (default: parent of scripts/).
#
# Exit 0 = clean. Exit 1 = at least one BOUNDARY VIOLATION (offending
# file:line printed). Exit 2 = usage/setup/census error.

set -euo pipefail

# Go module path (from go.mod). Validated against go.mod below so drift fails loudly.
MODULE="github.com/sunholo-data/ailang"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEFAULT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
ROOT_DIR="${AILANG_BOUNDARIES_ROOT:-$DEFAULT_ROOT}"

if [ ! -d "$ROOT_DIR" ]; then
  echo "SETUP ERROR: root directory does not exist: $ROOT_DIR" >&2
  exit 2
fi
cd "$ROOT_DIR"

# Layer package sets.
CORE_PKGS=(parser types eval core elaborate effects builtins lexer ast pipeline runtime link iface)
BRIDGE_PATHS=(pkg/embed)
HOST_INTERNAL_PKGS=(apiserver)
HOST_TOP_DIRS=(cmd serveapi)
# Combined HOST paths relative to repo root (for existence + documentation clarity).
HOST_PKGS=(cmd internal/apiserver serveapi)
# Public Go library surface promoted under pkg/ (M-PLATFORM-SPLIT Stage 3A).
PUBLIC_TOP_DIRS=(pkg)
TOOLING_TOP_DIRS=(scripts tools tests examples std)

# Remaining non-third_party internal/ packages (explicitly classified so new
# packages cannot enter unpoliced without a recorded layer decision).
# Note: internal/ops/ was extracted to private sunholo-data/ailang-ops in
# M-PLATFORM-SPLIT Stage 3C and is intentionally absent here so reintroducing it
# fails the census gate.
SHARED_PKGS=(
  astedit bestof bytecode check cihygiene clikit config dashboard_transforms
  diag display docsearch dtree embedprefix errors format fsyncdir gen gitexec
  gitutil httpjson importhint kernel linked loader lsp manifest mathx mcp_client
  mcpcheck microrag pcoll pkg planning platform proctree projecteval prompt
  quickfix repl replay repo runlife runner schema secrets sid smt stateaudit
  stdlib stdlibhistory stdlibindex stdlibroot strutil telemetry test testing
  testutil trace typedast verification vm
)

# Guard against module-path drift (a wrong MODULE => every match silently
# fails => false pass). Fail loudly instead.
if [ -f go.mod ]; then
  GOMOD_MODULE="$(awk '/^module /{print $2; exit}' go.mod)"
  if [ "$GOMOD_MODULE" != "$MODULE" ]; then
    echo "SETUP ERROR: MODULE ('$MODULE') does not match go.mod ('$GOMOD_MODULE')." >&2
    echo "Update MODULE in scripts/check_boundaries.sh — otherwise the gate is a no-op." >&2
    exit 2
  fi
fi

# join_alt a b c -> a|b|c
join_alt() {
  local IFS='|'
  echo "$*"
}

# in_list needle elem1 elem2 ...
in_list() {
  local needle="$1"
  shift
  local item
  for item in "$@"; do
    if [ "$item" = "$needle" ]; then
      return 0
    fi
  done
  return 1
}

# Rule 2a: every policed directory must exist (catches renames like runtime/ -> internal/runtime).
for pkg in "${CORE_PKGS[@]}"; do
  if [ ! -d "internal/${pkg}" ]; then
    echo "SETUP ERROR: policed CORE package 'internal/${pkg}' does not exist — update scripts/check_boundaries.sh" >&2
    exit 2
  fi
done
for path in "${BRIDGE_PATHS[@]}"; do
  if [ ! -d "${path}" ]; then
    echo "SETUP ERROR: policed BRIDGE package '${path}' does not exist — update scripts/check_boundaries.sh" >&2
    exit 2
  fi
done
for path in "${HOST_PKGS[@]}"; do
  if [ ! -d "$path" ]; then
    echo "SETUP ERROR: policed HOST directory '${path}' does not exist — update scripts/check_boundaries.sh" >&2
    exit 2
  fi
done

# Rule 2b: no duplicate classifications across internal/ layer arrays.
ALL_INTERNAL_CLASSIFIED=("${CORE_PKGS[@]}" "${HOST_INTERNAL_PKGS[@]}" "${SHARED_PKGS[@]}")
DUPES="$(printf '%s\n' "${ALL_INTERNAL_CLASSIFIED[@]}" | sort | uniq -d)"
if [ -n "$DUPES" ]; then
  echo "SETUP ERROR: internal/ package(s) classified in multiple layer arrays:" >&2
  printf '%s\n' "$DUPES" | sed 's/^/  /' >&2
  exit 2
fi

# Rule 2c: every non-third_party directory in internal/ must be classified.
UNCLASSIFIED_INTERNAL=""
for entry in internal/*; do
  [ -d "$entry" ] || continue
  pkg="$(basename "$entry")"
  [ "$pkg" = "third_party" ] && continue
  if ! in_list "$pkg" "${ALL_INTERNAL_CLASSIFIED[@]}"; then
    UNCLASSIFIED_INTERNAL="${UNCLASSIFIED_INTERNAL}internal/${pkg}\n"
  fi
done
if [ -n "$UNCLASSIFIED_INTERNAL" ]; then
  echo "SETUP ERROR: unclassified internal/ package(s) — classify in scripts/check_boundaries.sh (or add to SHARED_PKGS):" >&2
  printf '%b' "$UNCLASSIFIED_INTERNAL" | sed 's/^/  /' >&2
  exit 2
fi

# Rule 2d: every top-level directory containing .go files must be classified as HOST, PUBLIC, INTERNAL, or TOOLING.
ALLOWED_TOP_DIRS=("internal" "${HOST_TOP_DIRS[@]}" "${PUBLIC_TOP_DIRS[@]}" "${TOOLING_TOP_DIRS[@]}")
UNCLASSIFIED_TOP=""
for top in $(find . -mindepth 2 -name '*.go' \
  -not -path './.git/*' \
  -not -path '*/third_party/*' \
  -not -path '*/vendor/*' \
  -not -path '*/node_modules/*' \
  -not -path '*/.claude/worktrees/*' \
  -not -path './eval_results/*' \
  | cut -d/ -f2 | sort -u); do
  if ! in_list "$top" "${ALLOWED_TOP_DIRS[@]}"; then
    UNCLASSIFIED_TOP="${UNCLASSIFIED_TOP}${top}/\n"
  fi
done
if [ -n "$UNCLASSIFIED_TOP" ]; then
  echo "SETUP ERROR: unclassified top-level Go directory(ies) — classify in scripts/check_boundaries.sh (HOST_TOP_DIRS or TOOLING_TOP_DIRS):" >&2
  printf '%b' "$UNCLASSIFIED_TOP" | sed 's/^/  /' >&2
  exit 2
fi

VIOLATIONS=0

# search_imports_regex <src-dir> <regex> — print matching file:line import lines.
search_imports_regex() {
  local src_dir="$1"
  local pattern="$2"
  if command -v rg >/dev/null 2>&1; then
    rg --no-heading --line-number --glob '*.go' -e "$pattern" "$src_dir" 2>/dev/null || true
  else
    grep -rEn --include='*.go' -e "$pattern" "$src_dir" 2>/dev/null || true
  fi
}

report_rule() {
  local title="$1"
  local out="$2"
  if [ -n "$out" ]; then
    echo ""
    echo "BOUNDARY VIOLATION: $title"
    echo "$out" | sed 's/^/  /'
    VIOLATIONS=1
  fi
}

echo "Checking architecture boundaries (CORE / BRIDGE / HOST + census)..."

# Rule 1: CORE must not import HOST (internal or top-level) or ops packages.
denied_internal_alt="$(join_alt "ops" "${HOST_INTERNAL_PKGS[@]}")"
denied_top_alt="$(join_alt "${HOST_TOP_DIRS[@]}")"
rule1_pattern="\"${MODULE}/(internal/(${denied_internal_alt})|(${denied_top_alt}))(/[^\"]*)?\""
for pkg in "${CORE_PKGS[@]}"; do
  dir="internal/${pkg}"
  out="$(search_imports_regex "$dir" "$rule1_pattern")"
  report_rule "core package '${dir}' imports a host or ops package (core must never depend on hosts/ops)" "$out"
done

echo ""
if [ "$VIOLATIONS" -ne 0 ]; then
  echo "FAILED: architecture boundary violations found (see above)."
  echo "See ARCHITECTURE.md > 'Architecture boundaries' for the allowed import directions."
  exit 1
fi

echo "OK: no architecture boundary violations (all internal/ and top-level Go dirs classified)."
exit 0
