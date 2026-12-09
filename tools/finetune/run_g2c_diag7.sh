#!/bin/bash
# Pure causal A/B of M-DIAG-12B-ROUND7 (commit 2be61ef62 / f456e5783) on Gemma 4 12B g2c:
# Identical to agent_g2c_rc5 (2x12 Held-Out Core, raw pi --tool-policy lean, ft-compact-v1, seed 42, $REPO/std),
# swapping ONLY the compiler binary from pre-fix 8d1b21319 to post-fix f456e5783 ($FT/bin/ailang-diag7/ailang).
set -u

REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7C=${P7C:-$FT/pilot7c}
DIAG_BIN=${DIAG_BIN:-$FT/bin/ailang-diag7/ailang}
MODEL_NAME=${MODEL_NAME:-gemma4-12b-ailang-p5g2c}
PORT=${PORT:-11437}

CORE_12="api_call_json,ast_patch_roundtrip,config_file_parser,contract_bst_validate,contract_roman_numeral,error_handling,explicit_dataflow_ssa,higher_order_functions,merge_sort,pipeline,prompt_injection,tree_transformation_pipeline"

mkdir -p "$P7C/state"
LOG=$P7C/diag7.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
cd "$REPO" || exit 1

[ -f "$P7C/state/agent_g2c_diag7.done" ] && { log "skip agent_g2c_diag7 (done)"; exit 0; }
[ -x "$DIAG_BIN" ] || die "missing diag7 ailang binary: $DIAG_BIN"
[ -f "$P7C/models.placement.yml" ] || die "missing $P7C/models.placement.yml"

out_dir="$REPO/eval_results/finetune-pilot5/agent/${MODEL_NAME}-diag7-compact"
mkdir -p "$(dirname "$out_dir")"

log "STAGE agent_g2c_diag7 START (waiting for rig lock)"
(
  source tools/launchd/rig-lock.sh
  rig_lock_acquire wait finetune-g2c-diag7 || exit 1
  log "rig lock acquired by agent_g2c_diag7 ($$)"
  ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
  hb=$!
  python3 -I tools/finetune/trace_proxy.py --listen "$PORT" --upstream http://127.0.0.1:11434 \
    --out "$out_dir.trace.jsonl" >> "$P7C/proxy_diag7.log" 2>&1 &
  px=$!
  trap 'kill $px $hb 2>/dev/null || true; rig_lock_release_owned' EXIT
  sleep 1
  kill -0 "$px" 2>/dev/null || exit 2
  env AILANG_STDLIB_PATH="$REPO/std" AILANG_MODELS_PATH="$P7C/models.placement.yml" \
    PATH="$(dirname "$DIAG_BIN"):$PATH" AILANG_EVAL_TRAPS_CARD=off AILANG_OLLAMA_HTTP_TIMEOUT_SEC=600 \
    "$DIAG_BIN" eval-suite --no-rig-lock --agent --models pi-gemma4-12b-p5g2c-rc5-trace \
    --benchmarks "$CORE_12" --langs ailang --trials 2 --parallel 1 --seed 42 --skip-existing \
    --tool-policy lean --prompt-version ft-compact-v1 --output "$out_dir" > "$out_dir.log" 2>&1
  rc=$?
  log "agent_g2c_diag7 exited rc=$rc"
  exit "$rc"
) || die "agent_g2c_diag7 failed"

date -u +%FT%TZ > "$P7C/state/agent_g2c_diag7.done"
log "STAGE agent_g2c_diag7 DONE"
