#!/bin/bash
# Round 7 resumable orchestrator (state/<stage>.done under $P7).
# Stages: distill mix_g1 train_g1 serve_g1 test_g1 gate_g1 mix_g2 train_g2 serve_g2 test_g2 agent_g2
set -u

REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7=${P7:-$FT/pilot7}
PY=${PY:-$FT/.venv/bin/python}
BASE=${BASE:-$HOME/models/gemma-4-12B-it-4bit}
EVALROOT=${EVALROOT:-$FT/evalroot}
BIN=${BIN:-$HOME/models/finetune/bin/ailang-ft5}

G1_RUN=${G1_RUN:-g1}
G2_RUN=${G2_RUN:-g2}
LR=${LR:-3.0e-5}
FT_GRAD_CLIP=${FT_GRAD_CLIP:-1.0}
SAVE_EVERY=${SAVE_EVERY:-200}
EPOCHS_G1=${EPOCHS_G1:-1.5}
EPOCHS_G2=${EPOCHS_G2:-1.5}
RANK=${RANK:-32}
TEST_ARMS=${TEST_ARMS:-ft-compact-v1}
TEST_MAX_OUTPUT_TOKENS=${TEST_MAX_OUTPUT_TOKENS:-12000}

MIX_G1=${MIX_G1:-$FT/mix-pilot7-$G1_RUN}
MIX_G2=${MIX_G2:-$FT/mix-pilot7-$G2_RUN}
G1_SS_DIR=${G1_SS_DIR:-$REPO/eval_results/finetune-pilot5/singleshot/ollama-gemma4-12b-p5$G1_RUN/ft-compact-v1-max12000}
BASE_SS_DIR=${BASE_SS_DIR:-$REPO/eval_results/finetune-pilot5/singleshot/ollama-gemma4-12b/ft-compact-v1-max12000}
GATE6_CMD=${GATE6_CMD:-"python3 -I tools/finetune/gate6.py"}
DRY_RUN=${DRY_RUN:-0}

mkdir -p "$P7/state"
LOG=$P7/run.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
mark(){ date -u +%FT%TZ > "$P7/state/$1.done"; log "STAGE $1 DONE"; }
cd "$REPO" || exit 1

with_gpu_lock(){
  [ "$DRY_RUN" = "1" ] && { "$@"; return $?; }
  (
    source tools/launchd/rig-lock.sh
    rig_lock_request_yield finetune-round7 1800 || log "handoff pending; waiting for rig lock"
    rig_lock_acquire wait finetune-round7 || exit 1
    rig_lock_clear_yield finetune-round7
    ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
    local hb=$!
    "$@"
    local rc=$?
    kill "$hb" 2>/dev/null || true
    exit "$rc"
  )
}

run_p5(){
  local run_id=$1 mix=$2 epochs=$3 stage=$4; shift 4
  if [ "$DRY_RUN" = "1" ]; then
    log "[DRY_RUN] RUN=$run_id MIX=$mix EPOCHS=$epochs LR=$LR FT_GRAD_CLIP=$FT_GRAD_CLIP pilot5_run.sh $stage"
    return 0
  fi
  env RUN="$run_id" MIX="$mix" EPOCHS="$epochs" LR="$LR" FT_GRAD_CLIP="$FT_GRAD_CLIP" \
    SAVE_EVERY="$SAVE_EVERY" RANK="$RANK" BIN="$BIN" TEST_ARMS="$TEST_ARMS" \
    TEST_MAX_OUTPUT_TOKENS="$TEST_MAX_OUTPUT_TOKENS" "$@" /bin/bash tools/finetune/pilot5_run.sh "$stage" >> "$LOG" 2>&1
}

stage_distill(){
  [ "$DRY_RUN" = "1" ] && { log "[DRY_RUN] distill_gemma4.py"; return 0; }
  with_gpu_lock "$PY" -I tools/finetune/distill_gemma4.py \
    --evalroot "$EVALROOT" --out "$FT/data-p7/context_distilled.jsonl" >> "$LOG" 2>&1 || die "distill failed"
}

stage_mix_g1(){
  [ "$DRY_RUN" = "1" ] && { log "[DRY_RUN] build_mix7.py --mode g1 --out $MIX_G1"; return 0; }
  "$PY" -I tools/finetune/build_mix7.py --mode g1 \
    --prompts "$EVALROOT/prompts" --out "$MIX_G1" --tokenizer "$BASE" >> "$LOG" 2>&1 || die "mix_g1 failed"
}

stage_train_g1(){ run_p5 "$G1_RUN" "$MIX_G1" "$EPOCHS_G1" train || die "train_g1 failed"; }
stage_serve_g1(){ run_p5 "$G1_RUN" "$MIX_G1" "$EPOCHS_G1" serve || die "serve_g1 failed"; }
stage_test_g1(){ run_p5 "$G1_RUN" "$MIX_G1" "$EPOCHS_G1" test || die "test_g1 failed"; }

stage_gate_g1(){
  local rc=0
  read -r -a gate_cmd <<< "$GATE6_CMD"
  "${gate_cmd[@]}" "$G1_SS_DIR" "$BASE_SS_DIR" --limit "$TEST_MAX_OUTPUT_TOKENS" 2>&1 | tee -a "$LOG"
  rc=${PIPESTATUS[0]}
  if [ "$rc" -eq 0 ]; then
    log "gate6 PASS (rc=0)"; return 0
  elif [ "$rc" -eq 2 ] && [ ! -f "$P7/state/gate_g1_rerun.done" ]; then
    log "gate6 RERUN band (+5..+7); running single documented re-run"
    date -u +%FT%TZ > "$P7/state/gate_g1_rerun.done"
    rm -f "$FT/pilot5/$G1_RUN/state/test.done"
    [ "$DRY_RUN" != "1" ] && rm -rf "$G1_SS_DIR"
    stage_test_g1
    rc=0
    "${gate_cmd[@]}" "$G1_SS_DIR" "$BASE_SS_DIR" --limit "$TEST_MAX_OUTPUT_TOKENS" 2>&1 | tee -a "$LOG"
    rc=${PIPESTATUS[0]}
    [ "$rc" -eq 0 ] && { log "gate6 PASS on re-run (rc=0)"; return 0; }
    log "CHAIN STOPPED: g1 failed gate6 after rerun (rc=$rc)"; exit 1
  elif [ "$rc" -eq 3 ]; then
    log "CHAIN STOPPED: g1 did not pass gate6 (void, rc=$rc)"; exit 1
  else
    log "CHAIN STOPPED: g1 failed gate6 (did not pass gate6, rc=$rc)"; exit 1
  fi
}

stage_mix_g2(){
  [ "$DRY_RUN" = "1" ] && { log "[DRY_RUN] build_mix7.py --mode g2 --out $MIX_G2"; return 0; }
  "$PY" -I tools/finetune/build_mix7.py --mode g2 \
    --prompts "$EVALROOT/prompts" --out "$MIX_G2" --tokenizer "$BASE" \
    --long-splits "$FT/data-p7/long_splits.jsonl" --examples-dir "$REPO/examples" \
    --repairs "$FT/stale/stale_pairs_opus.jsonl,$FT/onpolicy/onpolicy_pairs_v2.jsonl,$FT/onpolicy-r2/onpolicy_pairs.jsonl" \
    --episodes "$FT/mix-pilot6-f3-compact/episodes.jsonl" --episodes-repeat "${EPISODES_REPEAT:-2}" >> "$LOG" 2>&1 || die "mix_g2 failed"
}

stage_train_g2(){ run_p5 "$G2_RUN" "$MIX_G2" "$EPOCHS_G2" train || die "train_g2 failed"; }
stage_serve_g2(){ run_p5 "$G2_RUN" "$MIX_G2" "$EPOCHS_G2" serve || die "serve_g2 failed"; }
stage_test_g2(){ run_p5 "$G2_RUN" "$MIX_G2" "$EPOCHS_G2" test || die "test_g2 failed"; }
stage_agent_g2(){
  run_p5 "$G2_RUN" "$MIX_G2" "$EPOCHS_G2" agent \
    HELD_SET=core AGENT_PV=ft-compact-v1 AGENT_TRIALS=2 AGENT_TAG=ft5-compact || die "agent_g2 failed"
}

ALL_STAGES=(distill mix_g1 train_g1 serve_g1 test_g1 gate_g1 mix_g2 train_g2 serve_g2 test_g2 agent_g2)
STAGES=("${@:-${ALL_STAGES[@]}}")
[ "$#" -eq 0 ] && STAGES=("${ALL_STAGES[@]}")

for s in "${STAGES[@]}"; do
  [ -f "$P7/state/$s.done" ] && { log "skip $s (done)"; continue; }
  log "STAGE $s START"; "stage_$s"; mark "$s"
done
log "round 7 runner finished: ${STAGES[*]}"
