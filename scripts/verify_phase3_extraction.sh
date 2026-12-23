#!/usr/bin/env bash
# verify_phase3_extraction.sh — Dual pre-tag smoke proof for M-PLATFORM-SPLIT Stage 3A.
#
# Arm 1 (Extracted ops module): copies cmd/ailang-ops + internal/ops into a fresh
#   temp Go module `github.com/sunholo-data/ailang-ops` with GOWORK=off and a local
#   `replace github.com/sunholo-data/ailang => <repo>`, rewrites internal/ops ->
#   github.com/sunholo-data/ailang-ops/internal, and verifies `go build ./...` and
#   unit tests compile and pass as an external Go module.
#
# Arm 2 (Pruned public repo): copies the public tree with internal/ops/,
#   cmd/ailang-ops/, tools/finetune/, and cmd/ailang/ops_default.go deleted,
#   verifies `go mod tidy` drops go.mod require count to <=76 (0 ops-only GCP /
#   Firebase / Envoy modules), and verifies `-tags ailang_lang ./cmd/ailang` and
#   `./cmd/ailang-eval` build cleanly.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "=== Arm 1: Extracted external ailang-ops module (GOWORK=off) ==="
OPS_DIR="$TMP_DIR/ailang-ops"
mkdir -p "$OPS_DIR/cmd" "$OPS_DIR/internal"
cp -R "$REPO_ROOT/cmd/ailang-ops" "$OPS_DIR/cmd/ailang-ops"
cp -R "$REPO_ROOT/internal/ops/." "$OPS_DIR/internal/"

python3 - "$OPS_DIR" "$REPO_ROOT" <<'PY'
import sys
from pathlib import Path

ops_dir = Path(sys.argv[1])
repo_root = Path(sys.argv[2])

# Rewrite internal/ops imports -> github.com/sunholo-data/ailang-ops/internal
for p in ops_dir.rglob("*.go"):
    txt = p.read_text()
    new = txt.replace(
        '"github.com/sunholo-data/ailang/internal/ops/',
        '"github.com/sunholo-data/ailang-ops/internal/',
    ).replace(
        '"github.com/sunholo-data/ailang/internal/ops"',
        '"github.com/sunholo-data/ailang-ops/internal"',
    )
    if new != txt:
        p.write_text(new)

# Seed go.mod from the main repo's require block + replace pointing to local checkout
src_gomod = (repo_root / "go.mod").read_text()
lines = src_gomod.splitlines()
out = ["module github.com/sunholo-data/ailang-ops", ""]
skip_first = True
for ln in lines:
    if skip_first and ln.startswith("module "):
        skip_first = False
        continue
    out.append(ln)
out.append("")
out.append("require github.com/sunholo-data/ailang v0.0.0")
out.append(f"replace github.com/sunholo-data/ailang => {repo_root}")
(ops_dir / "go.mod").write_text("\n".join(out) + "\n")
(ops_dir / "go.sum").write_text((repo_root / "go.sum").read_text())
PY

(
  cd "$OPS_DIR"
  GOWORK=off go build -o "$TMP_DIR/extracted-ailang-ops" ./cmd/ailang-ops
  GOWORK=off go build ./...
  GOWORK=off go test -short ./internal/opsconfig -run TestEveryGetenvNameIsRegistered
  GOWORK=off go test -short ./internal/opskit/telemetry/...
)
echo "PASS Arm 1: extracted github.com/sunholo-data/ailang-ops compiles and passes tests (GOWORK=off)"

echo ""
echo "=== Arm 2: Pruned public repo module-closure proof ==="
PUB_DIR="$TMP_DIR/ailang-public"
mkdir -p "$PUB_DIR"
# Copy Go source tree without git objects or heavy untracked dirs
tar -C "$REPO_ROOT" \
  --exclude='.git' \
  --exclude='bin' \
  --exclude='eval_results' \
  --exclude='docs/node_modules' \
  --exclude='docs/build' \
  --exclude='internal/ops' \
  --exclude='cmd/ailang-ops' \
  --exclude='tools/finetune' \
  --exclude='tools/chain-export' \
  -cf - . | tar -C "$PUB_DIR" -xf -

# Remove legacy dual-build bridge file that imports internal/ops/cli
rm -f "$PUB_DIR/cmd/ailang/ops_default.go"
# Remove the two cmd/ailang tests that import internal/ops/policytool (moved to ops in Stage 3C)
rm -f "$PUB_DIR/cmd/ailang/docs_search_policy_tool_test.go" "$PUB_DIR/cmd/ailang/pkg_confinement_matrix_test.go"

(
  cd "$PUB_DIR"
  GOWORK=off go build -tags ailang_lang -o "$TMP_DIR/pruned-ailang" ./cmd/ailang
  GOWORK=off go build -o "$TMP_DIR/pruned-ailang-eval" ./cmd/ailang-eval
  GOWORK=off go build -o "$TMP_DIR/pruned-microrag-mcp" ./cmd/ailang-microrag-mcp
  # Count distinct third-party modules reachable from the pruned public packages
  MOD_COUNT=$(GOWORK=off go list -deps -tags ailang_lang -f '{{if .Module}}{{.Module.Path}}{{end}}' ./cmd/ailang ./cmd/ailang-eval ./pkg/... | grep -v '^$' | grep -v '^github.com/sunholo-data/ailang$' | sort -u | wc -l | tr -d ' ')
  echo "Pruned public third-party module count (cmd/ailang + cmd/ailang-eval + pkg/...): $MOD_COUNT"
  # V13 check: ./pkg/... and ./cmd/ailang-eval/... must reach ZERO GCP/Firebase/Envoy/OTel-ops modules.
  PKG_LEAKS=$(GOWORK=off go list -deps -f '{{if .Module}}{{.Module.Path}}{{end}}' ./pkg/... ./cmd/ailang-eval/... | sort -u | grep -E '(cloud\.google\.com/go/(firestore|pubsub|storage|trace)|firebase\.google\.com|envoyproxy|opentelemetry-operations-go)' || true)
  if [ -n "$PKG_LEAKS" ]; then
    echo "FAIL: ops-only modules leaked into ./pkg/... or ./cmd/ailang-eval/...:" >&2
    echo "$PKG_LEAKS" >&2
    exit 1
  fi
  # Pruned public binary check: ./cmd/ailang (-tags ailang_lang) must reach ZERO Firestore/PubSub/Storage/Firebase/Envoy modules.
  OPS_LEAKS=$(GOWORK=off go list -deps -tags ailang_lang -f '{{if .Module}}{{.Module.Path}}{{end}}' ./cmd/ailang ./cmd/ailang-eval ./pkg/... | sort -u | grep -E '(cloud\.google\.com/go/(firestore|pubsub|storage)|firebase\.google\.com|envoyproxy)' || true)
  if [ -n "$OPS_LEAKS" ]; then
    echo "FAIL: ops-only modules leaked into pruned public build:" >&2
    echo "$OPS_LEAKS" >&2
    exit 1
  fi
  if [ "$MOD_COUNT" -gt 76 ]; then
    echo "FAIL: pruned public module count $MOD_COUNT exceeds ratchet max 76" >&2
    exit 1
  fi
)
echo "PASS Arm 2: pruned public repo compiles cleanly with <=76 third-party modules and 0 ops-only GCP/Firebase/Envoy modules"
