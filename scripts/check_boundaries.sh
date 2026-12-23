#!/usr/bin/env bash
#
# check_boundaries.sh — Architecture boundary gate for AILANG.
#
# Enforces the LOGICAL layering documented in ARCHITECTURE.md over the
# CURRENT physical repository tree (#584, ruled 2026-12-15):
#   CORE      = the compiler/runtime: parser, types, eval, core, elaborate,
#               effects, builtins, lexer, ast, pipeline, runtime, link, iface
#   DASHBOARD = the apps/services: server, coordinator, observatory, messaging
#   BRIDGE    = internal/embed — the ONLY sanctioned path for the dashboard to
#               reach the compiler.
#   HOST      = composition roots: cmd, internal/apiserver, serveapi — may
#               import the compiler directly (like cmd/), must never be
#               imported by CORE.
#   SHARED    = classified internal/ helper/tooling/platform packages not in
#               CORE/DASHBOARD/BRIDGE/HOST (third_party is vendored, exempt).
#   TOOLING   = top-level non-layer-policed Go dirs: scripts, tools, tests,
#               examples, std.
#
# Rules enforced:
#   Rule 1: no CORE package imports any DASHBOARD or HOST package.
#   Rule 2: no DASHBOARD package imports the compiler surface
#           (parser/types/core/elaborate/pipeline) DIRECTLY — it must go
#           through internal/embed. HOST is exempt from Rule 2 by ruling.
#   Rule 3: completeness census — every non-third_party dir in internal/ must
#           appear in exactly one layer array; every top-level dir containing
#           .go files must be classified as HOST, INTERNAL, or TOOLING; every
#           policed dir must exist (prevents silent drift on package rename).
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
DASHBOARD_PKGS=(ops/server ops/coordinator ops/observatory ops/messaging)
BRIDGE_PKGS=(embed)
HOST_INTERNAL_PKGS=(apiserver)
HOST_TOP_DIRS=(cmd serveapi)
# Combined HOST paths relative to repo root (for existence + documentation clarity).
HOST_PKGS=(cmd internal/apiserver serveapi)
# Public Go library surface promoted under pkg/ (M-PLATFORM-SPLIT Stage 3A).
PUBLIC_TOP_DIRS=(pkg)
TOOLING_TOP_DIRS=(scripts tools tests examples std)

# Remaining non-third_party internal/ packages (explicitly classified so new
# packages cannot enter unpoliced without a recorded layer decision).
# M-PLATFORM-SPLIT M3: the 30 Internal-tier and message-plane packages live
# under the single `ops` directory (internal/ops/).
SHARED_PKGS=(
  ai astedit auth bestof bytecode check cihygiene clikit config dashboard_transforms
  diag display docsearch dtree embedder embedprefix errors fileguard format
  fsyncdir gen gitexec gitutil httpjson importhint linked loader lsp manifest
  mathx mcp_client mcpcheck microrag modelreg ops pcoll pkg pkgmsg planning
  platform policy proctree projecteval prompt quickfix repl replay repo
  riglease runlife runner schema secrets sid simhash smt sqliteopen stateaudit
  statedir stdlib stdlibhistory stdlibindex stdlibroot strutil telemetry test
  testing testutil trace typedast verification version vm
)

# The compiler surface a dashboard package must NOT import directly (must go
# through internal/embed). `eval` is intentionally excluded because
# internal/embed's own public API takes/returns eval.Value (documented in
# ARCHITECTURE.md > "Architecture boundaries").
CORE_SURFACE_PKGS=(parser types core elaborate pipeline)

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

# Rule 3a: every policed directory must exist (catches renames like runtime/ -> internal/runtime).
for pkg in "${CORE_PKGS[@]}"; do
  if [ ! -d "internal/${pkg}" ]; then
    echo "SETUP ERROR: policed CORE package 'internal/${pkg}' does not exist — update scripts/check_boundaries.sh" >&2
    exit 2
  fi
done
for pkg in "${DASHBOARD_PKGS[@]}"; do
  if [ ! -d "internal/${pkg}" ]; then
    echo "SETUP ERROR: policed DASHBOARD package 'internal/${pkg}' does not exist — update scripts/check_boundaries.sh" >&2
    exit 2
  fi
done
for pkg in "${BRIDGE_PKGS[@]}"; do
  if [ ! -d "internal/${pkg}" ]; then
    echo "SETUP ERROR: policed BRIDGE package 'internal/${pkg}' does not exist — update scripts/check_boundaries.sh" >&2
    exit 2
  fi
done
for path in "${HOST_PKGS[@]}"; do
  if [ ! -d "$path" ]; then
    echo "SETUP ERROR: policed HOST directory '${path}' does not exist — update scripts/check_boundaries.sh" >&2
    exit 2
  fi
done

# Rule 3b: no duplicate classifications across internal/ layer arrays.
ALL_INTERNAL_CLASSIFIED=("${CORE_PKGS[@]}" "${DASHBOARD_PKGS[@]}" "${BRIDGE_PKGS[@]}" "${HOST_INTERNAL_PKGS[@]}" "${SHARED_PKGS[@]}")
DUPES="$(printf '%s\n' "${ALL_INTERNAL_CLASSIFIED[@]}" | sort | uniq -d)"
if [ -n "$DUPES" ]; then
  echo "SETUP ERROR: internal/ package(s) classified in multiple layer arrays:" >&2
  printf '%s\n' "$DUPES" | sed 's/^/  /' >&2
  exit 2
fi

# Rule 3c: every non-third_party directory in internal/ must be classified.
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

# Rule 3d: every top-level directory containing .go files must be classified as HOST, PUBLIC, INTERNAL, or TOOLING.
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

echo "Checking architecture boundaries (CORE / DASHBOARD / BRIDGE / HOST + census)..."

# Rule 1: CORE must not import DASHBOARD or HOST (internal or top-level).
denied_internal_alt="$(join_alt "${DASHBOARD_PKGS[@]}" "${HOST_INTERNAL_PKGS[@]}")"
denied_top_alt="$(join_alt "${HOST_TOP_DIRS[@]}")"
rule1_pattern="\"${MODULE}/(internal/(${denied_internal_alt})|(${denied_top_alt}))(/[^\"]*)?\""
for pkg in "${CORE_PKGS[@]}"; do
  dir="internal/${pkg}"
  out="$(search_imports_regex "$dir" "$rule1_pattern")"
  report_rule "core package '${dir}' imports a dashboard or host package (core must never depend on apps/hosts)" "$out"
done

# Rule 2: DASHBOARD must not import the compiler surface directly (go via internal/embed).
# HOST (cmd, internal/apiserver, serveapi) is intentionally exempt per #584 ruling.
surface_alt="$(join_alt "${CORE_SURFACE_PKGS[@]}")"
rule2_pattern="\"${MODULE}/internal/(${surface_alt})(/[^\"]*)?\""
for pkg in "${DASHBOARD_PKGS[@]}"; do
  dir="internal/${pkg}"
  out="$(search_imports_regex "$dir" "$rule2_pattern")"
  report_rule "dashboard package '${dir}' imports the compiler directly (must go through internal/embed)" "$out"
done

echo ""
if [ "$VIOLATIONS" -ne 0 ]; then
  echo "FAILED: architecture boundary violations found (see above)."
  echo "See ARCHITECTURE.md > 'Architecture boundaries' for the allowed import directions."
  exit 1
fi

echo "OK: no architecture boundary violations (all internal/ and top-level Go dirs classified)."
exit 0
