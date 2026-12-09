#!/bin/bash
# Round 7.2 (g2c) post-training evaluation & open-model ELO placement runner:
#   1. agent_g2c_rc5     — 2x12 Held-Out Core agent suite on current AILANG v1.0.0-rc.5 (raw pi --tool-policy lean, ft-compact-v1)
#   2. elo_g2c_compact   — 50-benchmark phase-0 standard-mode ELO placement (--trials 3, seed 42, self-repair ON, ft-compact-v1; 23 held-out first)
#   3. elo_g2c_full      — 50-benchmark phase-0 standard-mode ELO placement (--trials 3, seed 42, self-repair ON, full prompt; 23 held-out first)
#
# Resumable via $P7C/state/<stage>.done and --skip-existing.
set -u

REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7C=${P7C:-$FT/pilot7c}
RC5_BIN=${RC5_BIN:-/Users/voightkampff/go/bin/ailang}
MODEL_NAME=${MODEL_NAME:-gemma4-12b-ailang-p5g2c}
PORT=${PORT:-11437}

# Exact 50 active phase-0 benchmarks (matches eval_results/qwen4_phase0_2026_12_08 on v1.0.0-rc.5),
# ordered with all 23 held-out benchmarks FIRST (12 Core + 11 Stretch) followed by the 27 remaining phase-0 benchmarks.
HELDOUT_23="api_call_json,ast_patch_roundtrip,config_file_parser,contract_bst_validate,contract_roman_numeral,error_handling,explicit_dataflow_ssa,higher_order_functions,merge_sort,pipeline,prompt_injection,tree_transformation_pipeline,binary_strings_1e18,bytecode_vm_trace,cp_60149,cp_60197,dep_resolver_backtrack,emit_exact_bytes,expression_evaluator,graph_bfs,log_file_analyzer,parse_prec_climb,stream_lcg_topk"
TRAIN_27="audit_chain_replay,cli_args,contract_leap_year,contract_matrix_determinant,cp_60159,cp_60166,csv_to_json_converter,decision_block_capture,digitless_constants,effect_composition,effect_tracking_io_fs,effect_txn_rollback,emit_exact_bytes_varied,float_eq,glob_match_spec,intent_annotated_solver,json_transform,lfu_cache_trace,list_comprehension,mini_interpreter,pattern_matching_complex,polymorphic_ord_defaulting,shadowing_heavy_contract,state_machine_elevator,state_machine_vending,symbolic_diff,type_unify"
PHASE0_50="${HELDOUT_23},${TRAIN_27}"
CORE_12="api_call_json,ast_patch_roundtrip,config_file_parser,contract_bst_validate,contract_roman_numeral,error_handling,explicit_dataflow_ssa,higher_order_functions,merge_sort,pipeline,prompt_injection,tree_transformation_pipeline"

mkdir -p "$P7C/state"
LOG=$P7C/placement.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
mark(){ date -u +%FT%TZ > "$P7C/state/$1.done"; log "STAGE $1 DONE"; }
cd "$REPO" || exit 1

build_placement_models(){
  local out_yml="$P7C/models.placement.yml"
  python3 -I - "$REPO/internal/modelreg/models.yml" "$out_yml" "$MODEL_NAME" <<'EOF' || die "models.placement.yml generation failed"
import re, sys
src, out, name = sys.argv[1:4]
s = open(src).read()

def clone_block(anchor, new_lane, replacements):
    i = s.index(f"\n  {anchor}:\n") + 1
    j = re.compile(r"^  [A-Za-z0-9#]", re.M).search(s, i + 5).start()
    blk = s[i:j].replace(f"  {anchor}:", f"  {new_lane}:", 1)
    for old, new in replacements:
        blk = blk.replace(old, new)
    return blk

std_blk = clone_block(
    "ollama-gemma4-12b",
    "ollama-gemma4-12b-p5g2c",
    [
        ('api_name: "gemma4:12b-mxfp8"', f'api_name: "{name}"'),
        ("max_output_tokens: 32000", "max_output_tokens: 12000"),
        ("ttft_timeout: 1800", "ttft_timeout: 300"),
        ("generation_timeout: 1800", "generation_timeout: 300"),
        ("hard_timeout_secs: 3600", "hard_timeout_secs: 600"),
    ],
)
pi_blk = clone_block(
    "pi-gemma4-12b",
    "pi-gemma4-12b-p5g2c-rc5-trace",
    [
        ('api_name: "gemma4:12b-mxfp8"', f'api_name: "{name}"'),
        ('agent_model_name: "ollama-rig/gemma4:12b-mxfp8"', f'agent_model_name: "ollama-trace/{name}"'),
        ("hard_timeout_secs: 3600", "hard_timeout_secs: 480"),
    ],
)
k = s.index("\nmodels:\n") + len("\nmodels:\n")
open(out, "w").write(s[:k] + std_blk + pi_blk + s[k:])
EOF
}

stage_agent_g2c_rc5(){
  [ -x "$RC5_BIN" ] || die "missing rc5 ailang binary: $RC5_BIN"
  build_placement_models
  local out_dir="$REPO/eval_results/finetune-pilot5/agent/${MODEL_NAME}-rc5-compact"
  mkdir -p "$(dirname "$out_dir")"
  (
    source tools/launchd/rig-lock.sh
    rig_lock_acquire wait finetune-g2c-rc5 || exit 1
    ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
    hb=$!
    python3 -I tools/finetune/trace_proxy.py --listen "$PORT" --upstream http://127.0.0.1:11434 \
      --out "$out_dir.trace.jsonl" >> "$P7C/proxy_rc5.log" 2>&1 &
    px=$!
    trap 'kill $px $hb 2>/dev/null || true; rig_lock_release_owned' EXIT
    sleep 1
    kill -0 "$px" 2>/dev/null || exit 2
    env AILANG_STDLIB_PATH="$REPO/std" AILANG_MODELS_PATH="$P7C/models.placement.yml" \
      PATH="$(dirname "$RC5_BIN"):$PATH" AILANG_EVAL_TRAPS_CARD=off AILANG_OLLAMA_HTTP_TIMEOUT_SEC=600 \
      "$RC5_BIN" eval-suite --no-rig-lock --agent --models pi-gemma4-12b-p5g2c-rc5-trace \
      --benchmarks "$CORE_12" --langs ailang --trials 2 --parallel 1 --seed 42 --skip-existing \
      --tool-policy lean --prompt-version ft-compact-v1 --output "$out_dir" > "$out_dir.log" 2>&1
    rc=$?
    log "agent_g2c_rc5 exited rc=$rc"
    exit "$rc"
  ) || die "agent_g2c_rc5 failed"
}

run_elo_arm(){
  local tag=$1
  local pv_flag=$2
  [ -x "$RC5_BIN" ] || die "missing rc5 ailang binary: $RC5_BIN"
  build_placement_models
  local out_dir="$REPO/eval_results/finetune-pilot5/elo/${MODEL_NAME}-${tag}"
  mkdir -p "$out_dir"
  local extra=()
  [ -n "$pv_flag" ] && extra=(--prompt-version "$pv_flag")
  (
    source tools/launchd/rig-lock.sh
    rig_lock_acquire wait "finetune-g2c-elo-${tag}" || exit 1
    ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
    hb=$!
    trap 'kill $hb 2>/dev/null || true; rig_lock_release_owned' EXIT
    env AILANG_STDLIB_PATH="$REPO/std" AILANG_MODELS_PATH="$P7C/models.placement.yml" \
      PATH="$(dirname "$RC5_BIN"):$PATH" AILANG_OLLAMA_HTTP_TIMEOUT_SEC=300 \
      "$RC5_BIN" eval-suite --no-rig-lock --models ollama-gemma4-12b-p5g2c \
      --benchmarks "$PHASE0_50" --langs ailang --trials 3 --parallel 1 --seed 42 --skip-existing \
      ${extra[@]+"${extra[@]}"} --output "$out_dir" > "$out_dir.log" 2>&1
    rc=$?
    log "elo_g2c_${tag} exited rc=$rc"
    exit "$rc"
  ) || die "elo_g2c_${tag} failed"
}

stage_elo_g2c_compact(){
  run_elo_arm "compact" "ft-compact-v1"
}

stage_elo_g2c_full(){
  run_elo_arm "full" ""
}

ALL_STAGES=(agent_g2c_rc5 elo_g2c_compact elo_g2c_full)
STAGES=("${@:-${ALL_STAGES[@]}}")
[ "$#" -eq 0 ] && STAGES=("${ALL_STAGES[@]}")

for s in "${STAGES[@]}"; do
  [ -f "$P7C/state/$s.done" ] && { log "skip $s (done)"; continue; }
  log "STAGE $s START"; "stage_$s"; mark "$s"
done
log "g2c placement runner finished: ${STAGES[*]}"
