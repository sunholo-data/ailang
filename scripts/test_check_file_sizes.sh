#!/usr/bin/env bash
# Self-test for scripts/check_file_sizes.sh (bash 3.2 compatible, #584).
set -u

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GATE="$REPO_ROOT/scripts/check_file_sizes.sh"
TMP_DIR="$(mktemp -d)" || exit 2
trap 'rm -rf "$TMP_DIR"' EXIT

FAILED=0
ARMS_RUN=0
ARMS_EXPECTED=9

pass() { ARMS_RUN=$((ARMS_RUN + 1)); printf '  PASS — %s\n' "$1"; }
fail() { ARMS_RUN=$((ARMS_RUN + 1)); FAILED=1; printf '  FAIL — %s\n' "$1"; }

write_lines() {
  local path="$1"
  local n="$2"
  mkdir -p "$(dirname "$path")"
  awk -v n="$n" 'BEGIN { print "package fixture"; for (i = 2; i <= n; i++) printf "// line %d\n", i }' > "$path"
}

run_gate() {
  local root="$1"
  local base="$2"
  local min="$3"
  local req="$4"
  AILANG_FILE_SIZES_ROOT="$root" \
  AILANG_FILE_SIZES_BASELINE="$base" \
  AILANG_FILE_SIZES_MIN="$min" \
  AILANG_FILE_SIZES_REQUIRED_ROOTS="$req" \
  /bin/bash "$GATE" > "$TMP_DIR/out" 2>&1
  RC=$?
  OUT="$(cat "$TMP_DIR/out")"
}

# S1: real repo passes with default floor & required roots.
/bin/bash "$GATE" > "$TMP_DIR/out" 2>&1
RC=$?
OUT="$(cat "$TMP_DIR/out")"
[ "$RC" -eq 0 ] && printf '%s' "$OUT" | grep -q 'OK:' && pass "S1 real repo" || fail "S1 real repo rc=$RC: $OUT"

# Shared minimal fixture helper.
mkfixture() {
  local d="$1"
  rm -rf "$d"
  mkdir -p "$d/internal/a" "$d/tools/t" "$d/serveapi" "$d/scripts" "$d/cmd/c"
  write_lines "$d/internal/a/small.go" 10
  : > "$d/scripts/file_size_baseline.txt"
}

# S2: 900-line file under tools/ fails (#584 regression arm).
F="$TMP_DIR/s2"; mkfixture "$F"; write_lines "$F/tools/t/big.go" 900
run_gate "$F" "$F/scripts/file_size_baseline.txt" 1 ""
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'tools/t/big.go: 900 lines' && pass "S2 tools/ >800 fails" || fail "S2 tools/ rc=$RC: $OUT"

# S3: 900-line file under serveapi/ fails.
F="$TMP_DIR/s3"; mkfixture "$F"; write_lines "$F/serveapi/big.go" 900
run_gate "$F" "$F/scripts/file_size_baseline.txt" 1 ""
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'serveapi/big.go: 900 lines' && pass "S3 serveapi/ >800 fails" || fail "S3 serveapi/ rc=$RC: $OUT"

# S4: 900-line file under internal/ fails (known-positive control).
F="$TMP_DIR/s4"; mkfixture "$F"; write_lines "$F/internal/a/big.go" 900
run_gate "$F" "$F/scripts/file_size_baseline.txt" 1 ""
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'internal/a/big.go: 900 lines' && pass "S4 internal/ >800 fails" || fail "S4 internal/ rc=$RC: $OUT"

# S5: 1642-line file under third_party/ passes (ruled exempt).
F="$TMP_DIR/s5"; mkfixture "$F"; write_lines "$F/internal/third_party/vendored/big.go" 1642
run_gate "$F" "$F/scripts/file_size_baseline.txt" 1 ""
[ "$RC" -eq 0 ] && pass "S5 third_party/ exempt" || fail "S5 third_party/ rc=$RC: $OUT"

# S6: grandfathered file at exact baseline passes.
F="$TMP_DIR/s6"; mkfixture "$F"; write_lines "$F/tools/t/legacy.go" 950
printf 'tools/t/legacy.go 950\n' > "$F/scripts/file_size_baseline.txt"
run_gate "$F" "$F/scripts/file_size_baseline.txt" 1 ""
[ "$RC" -eq 0 ] && pass "S6 baseline exact passes" || fail "S6 baseline exact rc=$RC: $OUT"

# S7: grandfathered file at baseline+1 fails.
F="$TMP_DIR/s7"; mkfixture "$F"; write_lines "$F/tools/t/legacy.go" 951
printf 'tools/t/legacy.go 950\n' > "$F/scripts/file_size_baseline.txt"
run_gate "$F" "$F/scripts/file_size_baseline.txt" 1 ""
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'grew past grandfathered size' && pass "S7 baseline+1 fails" || fail "S7 baseline+1 rc=$RC: $OUT"

# S8: grandfathered file at baseline-1 fails (forces tightening).
F="$TMP_DIR/s8"; mkfixture "$F"; write_lines "$F/tools/t/legacy.go" 949
printf 'tools/t/legacy.go 950\n' > "$F/scripts/file_size_baseline.txt"
run_gate "$F" "$F/scripts/file_size_baseline.txt" 1 ""
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'tighten the baseline' && pass "S8 baseline-1 forces tighten" || fail "S8 baseline-1 rc=$RC: $OUT"

# S9: empty enumeration triggers vacuity guard (rc=2).
F="$TMP_DIR/s9"; rm -rf "$F"; mkdir -p "$F/scripts"; : > "$F/scripts/file_size_baseline.txt"
run_gate "$F" "$F/scripts/file_size_baseline.txt" 4000 "cmd internal serveapi scripts tools"
[ "$RC" -eq 2 ] && printf '%s' "$OUT" | grep -q 'INSTRUMENT BROKEN' && pass "S9 empty enumeration rc=2" || fail "S9 empty rc=$RC: $OUT"

[ "$ARMS_RUN" -eq "$ARMS_EXPECTED" ] || { FAILED=1; printf '  FAIL — %s of %s arms ran\n' "$ARMS_RUN" "$ARMS_EXPECTED"; }
if [ "$FAILED" -eq 0 ]; then
  printf 'file-size gate self-test: OK (%s arms)\n' "$ARMS_RUN"
  exit 0
fi
printf 'file-size gate self-test: FAILED\n'
exit 1
