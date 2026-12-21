#!/usr/bin/env bash
# Self-test for scripts/check_boundaries.sh (bash 3.2 compatible, #584).
set -u

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GATE="$REPO_ROOT/scripts/check_boundaries.sh"
TMP_DIR="$(mktemp -d)" || exit 2
trap 'rm -rf "$TMP_DIR"' EXIT

FAILED=0
ARMS_RUN=0
ARMS_EXPECTED=10

pass() { ARMS_RUN=$((ARMS_RUN + 1)); printf '  PASS — %s\n' "$1"; }
fail() { ARMS_RUN=$((ARMS_RUN + 1)); FAILED=1; printf '  FAIL — %s\n' "$1"; }

mkfixture() {
  local d="$1"
  rm -rf "$d"
  mkdir -p "$d"
  printf 'module github.com/sunholo-data/ailang\n\ngo 1.24\n' > "$d/go.mod"
  local pkg
  for pkg in parser types eval core elaborate effects builtins lexer ast pipeline runtime link iface ops/server ops/coordinator ops/observatory ops/messaging embed apiserver; do
    mkdir -p "$d/internal/$pkg"
  done
  mkdir -p "$d/cmd" "$d/serveapi"
}

run_gate() {
  AILANG_BOUNDARIES_ROOT="$1" /bin/bash "$GATE" > "$TMP_DIR/out" 2>&1
  RC=$?
  OUT="$(cat "$TMP_DIR/out")"
}

# S1: real repo passes.
/bin/bash "$GATE" > "$TMP_DIR/out" 2>&1
RC=$?
OUT="$(cat "$TMP_DIR/out")"
[ "$RC" -eq 0 ] && printf '%s' "$OUT" | grep -q 'OK:' && pass "S1 real repo" || fail "S1 real repo rc=$RC: $OUT"

# S2: CORE imports DASHBOARD -> rc=1.
F="$TMP_DIR/s2"; mkfixture "$F"
printf 'package parser\nimport _ "github.com/sunholo-data/ailang/internal/ops/server"\n' > "$F/internal/parser/bad.go"
run_gate "$F"
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'BOUNDARY VIOLATION' && pass "S2 CORE->DASHBOARD fails" || fail "S2 rc=$RC: $OUT"

# S3: CORE imports HOST internal/apiserver -> rc=1 (Rule 1 extension).
F="$TMP_DIR/s3"; mkfixture "$F"
printf 'package parser\nimport _ "github.com/sunholo-data/ailang/internal/apiserver"\n' > "$F/internal/parser/bad.go"
run_gate "$F"
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'BOUNDARY VIOLATION' && pass "S3 CORE->internal/apiserver fails" || fail "S3 rc=$RC: $OUT"

# S3b: CORE imports HOST serveapi -> rc=1 (Rule 1 extension).
F="$TMP_DIR/s3b"; mkfixture "$F"
printf 'package parser\nimport _ "github.com/sunholo-data/ailang/serveapi"\n' > "$F/internal/parser/bad.go"
run_gate "$F"
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'BOUNDARY VIOLATION' && pass "S3b CORE->serveapi fails" || fail "S3b rc=$RC: $OUT"

# S4: DASHBOARD imports internal/parser directly -> rc=1 (Rule 2 unchanged).
F="$TMP_DIR/s4"; mkfixture "$F"
printf 'package server\nimport _ "github.com/sunholo-data/ailang/internal/parser"\n' > "$F/internal/ops/server/bad.go"
run_gate "$F"
[ "$RC" -eq 1 ] && printf '%s' "$OUT" | grep -q 'BOUNDARY VIOLATION' && pass "S4 DASHBOARD->parser fails" || fail "S4 rc=$RC: $OUT"

# S5: DASHBOARD imports internal/embed -> rc=0 (bridge sanctioned).
F="$TMP_DIR/s5"; mkfixture "$F"
printf 'package server\nimport _ "github.com/sunholo-data/ailang/internal/embed"\n' > "$F/internal/ops/server/ok.go"
run_gate "$F"
[ "$RC" -eq 0 ] && pass "S5 DASHBOARD->embed passes" || fail "S5 rc=$RC: $OUT"

# S6: HOST (internal/apiserver and serveapi) imports internal/pipeline -> rc=0 (ruling arm).
F="$TMP_DIR/s6"; mkfixture "$F"
printf 'package apiserver\nimport _ "github.com/sunholo-data/ailang/internal/pipeline"\n' > "$F/internal/apiserver/ok.go"
printf 'package serveapi\nimport _ "github.com/sunholo-data/ailang/internal/pipeline"\n' > "$F/serveapi/ok.go"
run_gate "$F"
[ "$RC" -eq 0 ] && pass "S6 HOST->pipeline passes" || fail "S6 rc=$RC: $OUT"

# S7: unclassified internal/ directory -> rc=2.
F="$TMP_DIR/s7"; mkfixture "$F"; mkdir -p "$F/internal/unclassified_pkg"
run_gate "$F"
[ "$RC" -eq 2 ] && printf '%s' "$OUT" | grep -q 'unclassified internal/' && pass "S7 unclassified internal/ rc=2" || fail "S7 rc=$RC: $OUT"

# S8: missing policed directory -> rc=2.
F="$TMP_DIR/s8"; mkfixture "$F"; rmdir "$F/internal/parser"
run_gate "$F"
[ "$RC" -eq 2 ] && printf '%s' "$OUT" | grep -q 'does not exist' && pass "S8 missing policed dir rc=2" || fail "S8 rc=$RC: $OUT"

# S9: module-path mismatch in go.mod -> rc=2.
F="$TMP_DIR/s9"; mkfixture "$F"
printf 'module github.com/example/wrong\n\ngo 1.24\n' > "$F/go.mod"
run_gate "$F"
[ "$RC" -eq 2 ] && printf '%s' "$OUT" | grep -q 'does not match go.mod' && pass "S9 module mismatch rc=2" || fail "S9 rc=$RC: $OUT"

[ "$ARMS_RUN" -eq "$ARMS_EXPECTED" ] || { FAILED=1; printf '  FAIL — %s of %s arms ran\n' "$ARMS_RUN" "$ARMS_EXPECTED"; }
if [ "$FAILED" -eq 0 ]; then
  printf 'boundary gate self-test: OK (%s arms)\n' "$ARMS_RUN"
  exit 0
fi
printf 'boundary gate self-test: FAILED\n'
exit 1
