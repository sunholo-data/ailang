#!/usr/bin/env bash
# staleness_gate.sh — Symbiosis Clause 1 path-filtered staleness gate & held-out log banker.
#
# Checks whether a commit range or PR touches the AILANG language surface
# (syntax/compiler, stdlib exports, or teaching prompts) via the AILANG
# decision tool (tools/symbiosis_staleness/main.ail, D-6).
#
# - If NO language-surface files changed (and --force is not set): writes a
#   skipped_no_surface_change report and exits 0 without touching rig.lock or Ollama.
# - If language-surface files DID change (or --force / --init-baseline is set):
#   1. Enforces durable non-/tmp paths for OUT_DIR, BASELINE_DIR, and MOTOKO_REPO
#      (Item 1 fault 3b: never /tmp so motoko session_*.jsonl tool results persist).
#   2. Acquires rig.lock (`symbiosis-staleness-gate`) with operator yield enabled.
#   3. Runs 2 x 12 = 24 Held-Out Core (`tools/finetune/heldout.json` `.core`)
#      through `motoko-ailang-12b` (`internal/modelreg/models.yml`).
#   4. Archives every newly produced `$MOTOKO_REPO/.motoko/logfile/session_*.jsonl`
#      into `<out>/motoko_sessions/`, imports each via `ailang chains import-motoko`,
#      and writes `<out>/motoko_sessions/manifest.json`.
#   5. Compares `<out>/eval` against `<baseline>/eval` via
#      `ailang eval-paired --wire=false --json` and renders `<out>/staleness_report.md`
#      + `<out>/staleness_report.json` via `tools/symbiosis_staleness/main.ail`.
#   6. Reports only — NEVER blocks (exits 0 even on negative `delta_pp`, per Clause 1).
#
# Usage:
#   # One-time baseline banking (also satisfies Queue Item 1 fresh Held-Out Core log banking):
#   tools/finetune/staleness_gate.sh --init-baseline
#
#   # Run path-filtered gate on a PR or commit range:
#   tools/finetune/staleness_gate.sh --base origin/dev --head HEAD
#   tools/finetune/staleness_gate.sh --base v1.0.0 --head origin/dev --bank-md design_docs/planned/v1_1_0/m-symbiosis-staleness-report-v1_0_2.md

set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO"

BASE_REF="origin/dev"
HEAD_REF="HEAD"
MANIFEST="tools/finetune/ailang_12b_releases.json"
HELDOUT_JSON="tools/finetune/heldout.json"
MODEL_ID="${SYMBIOSIS_EVAL_MODEL:-motoko-ailang-12b}"
TRIALS="${SYMBIOSIS_EVAL_TRIALS:-2}"
MOTOKO_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}"
BASELINE_DIR="${SYMBIOSIS_BASELINE_DIR:-$HOME/models/finetune/baselines/ailang-12b-v1.1.0-heldout-core}"
STAMP_UTC="$(date -u +%Y%m%dT%H%M%SZ)"
OUT_DIR="${SYMBIOSIS_OUT_DIR:-$HOME/models/finetune/staleness_runs/staleness_${STAMP_UTC}}"
AILANG_BIN="${AILANG_BIN:-}"
DIFF_FILE_OVERRIDE=""
BANK_MD=""
BANK_JSON=""
INIT_BASELINE=0
CLASSIFY_ONLY=0
FORCE_RUN=0
SKIP_RIG_LOCK="${SYMBIOSIS_SKIP_RIG_LOCK:-0}"

die() { echo "[staleness-gate] ERROR: $*" >&2; exit 2; }
log() { echo "[staleness-gate $(date -u +%H:%M:%SZ)] $*"; }

while [ $# -gt 0 ]; do
  case "$1" in
    --base) BASE_REF="$2"; shift 2 ;;
    --head) HEAD_REF="$2"; shift 2 ;;
    --out-dir) OUT_DIR="$2"; shift 2 ;;
    --baseline-dir) BASELINE_DIR="$2"; shift 2 ;;
    --motoko-repo) MOTOKO_REPO="$2"; shift 2 ;;
    --manifest) MANIFEST="$2"; shift 2 ;;
    --heldout) HELDOUT_JSON="$2"; shift 2 ;;
    --model) MODEL_ID="$2"; shift 2 ;;
    --trials) TRIALS="$2"; shift 2 ;;
    --ailang-bin) AILANG_BIN="$2"; shift 2 ;;
    --diff-file) DIFF_FILE_OVERRIDE="$2"; shift 2 ;;
    --bank-md) BANK_MD="$2"; shift 2 ;;
    --bank-json) BANK_JSON="$2"; shift 2 ;;
    --init-baseline) INIT_BASELINE=1; shift ;;
    --classify-only) CLASSIFY_ONLY=1; shift ;;
    --force) FORCE_RUN=1; shift ;;
    -h|--help)
      sed -n '2,32p' "${BASH_SOURCE[0]}"
      exit 0
      ;;
    *)
      die "unknown flag: $1"
      ;;
  esac
done

assert_durable_path() {
  local label=$1
  local target=$2
  if [ "${SYMBIOSIS_ALLOW_EPHEMERAL_TEST_DIR:-0}" = "1" ]; then
    return 0
  fi
  [ -n "$target" ] || die "$label must be non-empty"
  case "$target" in
    /tmp|/tmp/*|/private/tmp|/private/tmp/*|/var/folders/*|/private/var/folders/*)
      die "$label ($target) points to an ephemeral temp directory; Clause 1 requires durable storage so motoko session_*.jsonl tool results survive reboot"
      ;;
  esac
  if [ -n "${TMPDIR:-}" ]; then
    local clean_tmp="${TMPDIR%/}"
    case "$target" in
      "$clean_tmp"|"$clean_tmp"/*)
        die "$label ($target) is inside TMPDIR ($clean_tmp); choose a durable path outside TMPDIR"
        ;;
    esac
  fi
}

resolve_ailang_bin() {
  if [ -n "$AILANG_BIN" ]; then
    [ -x "$AILANG_BIN" ] || die "--ailang-bin ($AILANG_BIN) is not executable"
    return 0
  fi
  if [ -x "$REPO/bin/ailang" ]; then
    AILANG_BIN="$REPO/bin/ailang"
  elif command -v ailang >/dev/null 2>&1; then
    AILANG_BIN="$(command -v ailang)"
  else
    log "building ./bin/ailang from working tree..."
    make -C "$REPO" build >/dev/null
    AILANG_BIN="$REPO/bin/ailang"
  fi
}

sha256_file() {
  python3 -I - "$1" <<'PYEOF'
import hashlib, sys
p = sys.argv[1]
with open(p, "rb") as f:
    print(hashlib.sha256(f.read()).hexdigest())
PYEOF
}

archive_and_import_sessions() {
  local run_root=$1
  local stamp_file=$2
  local log_dir="$MOTOKO_REPO/.motoko/logfile"
  [ -d "$log_dir" ] || die "missing motoko logfile directory: $log_dir"
  local dest_dir="$run_root/motoko_sessions"
  mkdir -p "$dest_dir"

  local archived=0
  local imported=0
  while IFS= read -r -d '' f; do
    local base
    base="$(basename "$f")"
    cp "$f" "$dest_dir/$base"
    archived=$((archived + 1))
    if "$AILANG_BIN" chains import-motoko "$dest_dir/$base" >/dev/null 2>&1; then
      imported=$((imported + 1))
    else
      log "WARN: ailang chains import-motoko failed on $dest_dir/$base"
    fi
  done < <(find "$log_dir" -maxdepth 1 -name 'session_*.jsonl' -newer "$stamp_file" -print0 | sort -z)

  python3 -I - "$dest_dir" "$archived" "$imported" <<'PYEOF'
import glob, hashlib, json, os, sys
dest, arch_n, imp_n = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
files = []
for p in sorted(glob.glob(os.path.join(dest, "session_*.jsonl"))):
    with open(p, "rb") as fh:
        b = fh.read()
    files.append({
        "file": os.path.basename(p),
        "bytes": len(b),
        "sha256": hashlib.sha256(b).hexdigest(),
    })
manifest = {
    "schema": "ailang.symbiosis.motoko_sessions_manifest/v1",
    "new_sessions_archived": arch_n,
    "chains_imported": imp_n,
    "total_sessions_in_dir": len(files),
    "sessions": files,
}
with open(os.path.join(dest, "manifest.json"), "w", encoding="utf-8") as out:
    json.dump(manifest, out, indent=2)
    out.write("\n")
PYEOF
  [ "$archived" -gt 0 ] || die "0 motoko session_*.jsonl logs were archived into $dest_dir (fault 3b guard)"
  ARCHIVED_COUNT="$archived"
  IMPORTED_COUNT="$imported"
}

run_heldout_core_into() {
  local target_root=$1
  assert_durable_path "target_root" "$target_root"
  assert_durable_path "MOTOKO_REPO" "$MOTOKO_REPO"
  [ -d "$MOTOKO_REPO" ] || die "MOTOKO_REPO does not exist: $MOTOKO_REPO"

  local eval_dir="$target_root/eval"
  mkdir -p "$eval_dir" "$target_root/motoko_sessions"
  local stamp_file="$target_root/.session_stamp"
  touch "$stamp_file"
  # Ensure filesystem timestamp granularity separates pre-existing sessions from new ones
  sleep 1

  local held_core
  held_core="$(python3 -I - "$HELDOUT_JSON" <<'PYEOF'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print(",".join(json.load(f)["core"]))
PYEOF
)"

  log "running Held-Out Core (${TRIALS} trials x 12 tasks) via $MODEL_ID -> $eval_dir"
  MOTOKO_REPO="$MOTOKO_REPO" "$AILANG_BIN" eval-suite \
    --agent \
    --no-canary \
    --models "$MODEL_ID" \
    --benchmarks "$held_core" \
    --langs ailang \
    --trials "$TRIALS" \
    --parallel 1 \
    --output "$eval_dir"

  archive_and_import_sessions "$target_root" "$stamp_file"
  log "archived $ARCHIVED_COUNT motoko session(s) ($IMPORTED_COUNT imported to chains) -> $target_root/motoko_sessions"
}

acquire_gpu_lock_if_needed() {
  if [ "$SKIP_RIG_LOCK" = "1" ]; then
    return 0
  fi
  # shellcheck source=tools/launchd/rig-lock.sh
  source "$REPO/tools/launchd/rig-lock.sh"
  export AILANG_RIG_YIELD_TO_OPERATOR=1
  rig_lock_request_yield "symbiosis-staleness-gate" 1800 || true
  rig_lock_acquire wait "symbiosis-staleness-gate" || die "failed acquiring rig.lock"
  rig_lock_clear_yield "symbiosis-staleness-gate"
  trap 'rig_lock_release_owned' EXIT
}

# Enforce durable paths up front (before doing any work)
assert_durable_path "OUT_DIR" "$OUT_DIR"
assert_durable_path "BASELINE_DIR" "$BASELINE_DIR"
assert_durable_path "MOTOKO_REPO" "$MOTOKO_REPO"
if [ -n "$BANK_MD" ]; then assert_durable_path "--bank-md" "$BANK_MD"; fi
if [ -n "$BANK_JSON" ]; then assert_durable_path "--bank-json" "$BANK_JSON"; fi

resolve_ailang_bin

PROMPT_FILE="$(python3 -I - "$MANIFEST" <<'PYEOF'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    m = json.load(f)
cur = m["current_release"]
rel = next(r for r in m["releases"] if r["model_version"] == cur)
print(rel["three_versions"].get("prompt_file", "prompts/ft-compact-v1.md"))
PYEOF
)"
HEAD_PROMPT_SHA=""
if [ -f "$REPO/$PROMPT_FILE" ]; then
  HEAD_PROMPT_SHA="$(sha256_file "$REPO/$PROMPT_FILE")"
fi

if [ "$INIT_BASELINE" = "1" ]; then
  log "initializing Held-Out Core baseline in $BASELINE_DIR (MOTOKO_REPO=$MOTOKO_REPO)"
  mkdir -p "$BASELINE_DIR"
  acquire_gpu_lock_if_needed
  ARCHIVED_COUNT=0
  IMPORTED_COUNT=0
  run_heldout_core_into "$BASELINE_DIR"
  python3 -I tools/finetune/error_recovery_rate.py \
    --eval-dir "$BASELINE_DIR" \
    --min-exposures 5 \
    --out-md "$BASELINE_DIR/error_recovery_heldout_core.md" \
    --out-json "$BASELINE_DIR/error_recovery_heldout_core.json"
  log "baseline banked at $BASELINE_DIR (eval/, motoko_sessions/, error_recovery_heldout_core.{md,json})"
  exit 0
fi

mkdir -p "$OUT_DIR"
DIFF_FILE="$OUT_DIR/changed_files.txt"
if [ -n "$DIFF_FILE_OVERRIDE" ]; then
  cp "$DIFF_FILE_OVERRIDE" "$DIFF_FILE"
else
  git -C "$REPO" diff --name-only "${BASE_REF}...${HEAD_REF}" > "$DIFF_FILE"
fi

FORCE_ARGS=()
if [ "$FORCE_RUN" = "1" ]; then
  FORCE_ARGS=(--force)
fi

CLASSIFY_JSON="$OUT_DIR/classify.json"
"$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_staleness/main.ail \
  --mode classify \
  --manifest "$MANIFEST" \
  --diff-file "$DIFF_FILE" \
  --head-prompt-sha256 "$HEAD_PROMPT_SHA" \
  --out-json "$CLASSIFY_JSON" \
  "${FORCE_ARGS[@]+"${FORCE_ARGS[@]}"}" >/dev/null

SHOULD_RUN="$(python3 -I - "$CLASSIFY_JSON" <<'PYEOF'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    print("1" if json.load(f).get("should_run") else "0")
PYEOF
)"

if [ "$CLASSIFY_ONLY" = "1" ]; then
  cat "$CLASSIFY_JSON"
  exit 0
fi

REPORT_MD="$OUT_DIR/staleness_report.md"
REPORT_JSON="$OUT_DIR/staleness_report.json"

if [ "$SHOULD_RUN" != "1" ]; then
  log "no language-surface changes in ${BASE_REF}...${HEAD_REF}; skipping GPU Held-Out Core eval"
  "$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_staleness/main.ail \
    --mode report \
    --manifest "$MANIFEST" \
    --diff-file "$DIFF_FILE" \
    --base-ref "$BASE_REF" \
    --head-ref "$HEAD_REF" \
    --head-prompt-sha256 "$HEAD_PROMPT_SHA" \
    --out-md "$REPORT_MD" \
    --out-json "$REPORT_JSON"
  [ -n "$BANK_MD" ] && { mkdir -p "$(dirname "$BANK_MD")"; cp "$REPORT_MD" "$BANK_MD"; }
  [ -n "$BANK_JSON" ] && { mkdir -p "$(dirname "$BANK_JSON")"; cp "$REPORT_JSON" "$BANK_JSON"; }
  exit 0
fi

[ -d "$BASELINE_DIR/eval" ] || die "missing baseline eval directory $BASELINE_DIR/eval (run tools/finetune/staleness_gate.sh --init-baseline first)"

acquire_gpu_lock_if_needed
ARCHIVED_COUNT=0
IMPORTED_COUNT=0
run_heldout_core_into "$OUT_DIR"

PAIRED_JSON="$OUT_DIR/paired.json"
log "computing paired delta ($OUT_DIR/eval vs $BASELINE_DIR/eval)..."
"$AILANG_BIN" eval-paired --wire=false --json "$OUT_DIR/eval" "$BASELINE_DIR/eval" > "$PAIRED_JSON"

"$AILANG_BIN" run --caps IO,FS,Env --entry main tools/symbiosis_staleness/main.ail \
  --mode report \
  --manifest "$MANIFEST" \
  --diff-file "$DIFF_FILE" \
  --paired-json "$PAIRED_JSON" \
  --base-ref "$BASE_REF" \
  --head-ref "$HEAD_REF" \
  --head-prompt-sha256 "$HEAD_PROMPT_SHA" \
  --motoko-sessions-count "$ARCHIVED_COUNT" \
  --chains-imported-count "$IMPORTED_COUNT" \
  --out-md "$REPORT_MD" \
  --out-json "$REPORT_JSON"

if [ -n "$BANK_MD" ]; then
  mkdir -p "$(dirname "$BANK_MD")"
  cp "$REPORT_MD" "$BANK_MD"
  log "banked Markdown report -> $BANK_MD"
fi
if [ -n "$BANK_JSON" ]; then
  mkdir -p "$(dirname "$BANK_JSON")"
  cp "$REPORT_JSON" "$BANK_JSON"
  log "banked JSON report -> $BANK_JSON"
fi

log "staleness gate completed (report-only, non-blocking): $REPORT_MD"
exit 0
