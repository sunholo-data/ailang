#!/bin/bash
# Round 7.2 (g2c) overnight on-policy squeeze orchestrator:
#   cleanup_tags -> harvest_ss -> harvest_agent -> mix_g2c -> train_g2c -> serve_g2c -> agent_g2c -> agent_g2c_autocheck
#
# Resumable via $P7C/state/<stage>.done. Never holds rig.lock across pilot5_run.sh calls
# (pilot5_run.sh acquires rig.lock itself).
set -u

REPO=${REPO:-/Users/voightkampff/dev/sunholo-data/ailang}
FT=${FT:-$HOME/models/finetune}
P7C=${P7C:-$FT/pilot7c}
PY=${PY:-$FT/.venv/bin/python}
BASE=${BASE:-$HOME/models/gemma-4-12B-it-4bit}
EVALROOT=${EVALROOT:-$FT/evalroot}
BIN=${BIN:-$FT/bin/ailang-ft6}
PINNED=${PINNED:-$FT/bin/pinned}

SRC_MODEL=${SRC_MODEL:-gemma4-12b-ailang-p5g2b}
SRC_ADAPTER=${SRC_ADAPTER:-$FT/pilot5/g2b/adapters/adapters.safetensors}
RUN_ID=${RUN_ID:-g2c}
MIX_G2C=${MIX_G2C:-$FT/mix-pilot7-$RUN_ID}
ROLLOUTS=${ROLLOUTS:-$FT/data-p7/g2c_rollouts.jsonl}
AGENT_TRACE=${AGENT_TRACE:-$P7C/onpolicy_agent.trace.jsonl}

HARVEST_TRIALS=${HARVEST_TRIALS:-6}
AGENT_HARVEST_WALL=${AGENT_HARVEST_WALL:-75m}
LR=${LR:-5.0e-6}
FT_GRAD_CLIP=${FT_GRAD_CLIP:-0.5}
SAVE_EVERY=${SAVE_EVERY:-250}
RANK=${RANK:-32}
PORT=11437

mkdir -p "$P7C/state"
LOG=$P7C/run.log
log(){ echo "[$(date -u +%FT%TZ)] $*" | tee -a "$LOG"; }
die(){ log "FATAL: $*"; exit 1; }
mark(){ date -u +%FT%TZ > "$P7C/state/$1.done"; log "STAGE $1 DONE"; }
cd "$REPO" || exit 1

with_gpu_lock(){
  (
    source tools/launchd/rig-lock.sh
    rig_lock_request_yield finetune-g2c 1800 || log "handoff pending; waiting for rig lock"
    rig_lock_acquire wait finetune-g2c || exit 1
    rig_lock_clear_yield finetune-g2c
    log "rig lock held by subshell $$ (lease=${AILANG_RIG_LEASE:0:8}...)"
    ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
    local hb=$!
    "$@"
    local rc=$?
    kill "$hb" 2>/dev/null || true
    exit "$rc"
  )
}

stage_cleanup_tags(){
  for tag in gemma4-12b-ailang-p5g2b-bf16-t02 gemma4-12b-ailang-p5g2b-bf16-t06 gemma4-12b-ailang-p5g2b-t02 gemma4-12b-ailang-p5g2b-t06; do
    if ollama list 2>/dev/null | awk '{print $1}' | grep -qx "${tag}:latest" || ollama list 2>/dev/null | awk '{print $1}' | grep -qx "$tag"; then
      log "removing temporary tag $tag"
      ollama rm "$tag" >> "$LOG" 2>&1 || true
    fi
  done
  log "disk free after tag cleanup: $(df -h /System/Volumes/Data | awk 'NR==2{print $4}')"
}

stage_harvest_ss(){
  with_gpu_lock "$PY" -I tools/finetune/build_g2c_onpolicy.py harvest \
    --model "$SRC_MODEL" --trials "$HARVEST_TRIALS" --evalroot "$EVALROOT" \
    --out "$ROLLOUTS" >> "$LOG" 2>&1 || die "harvest_ss failed"
}

stage_harvest_agent(){
  local bench
  bench=$(python3 -I - "$FT/train_benchmarks.txt" <<'EOF'
import json, sys
h = json.load(open("tools/finetune/heldout.json"))
H = set(h["core"] + h["stretch"] + h.get("retired_excluded", []))
b = [l.strip() for l in open(sys.argv[1]) if l.strip() and not l.strip().startswith("#")]
bad = [x for x in b if x in H]
if bad:
    sys.exit(f"FATAL: heldout in train_benchmarks: {bad}")
print(",".join(b))
EOF
  ) || die "train_benchmarks validation failed"

  python3 -I - "$REPO/internal/modelreg/models.yml" "$P7C/models.onpolicy.yml" "pi-gemma4-12b-g2b-op-trace" "$SRC_MODEL" <<'EOF' || die "models.onpolicy.yml failed"
import re, sys
src, out, lane, name = sys.argv[1:5]
s = open(src).read()
i = s.index("\n  pi-gemma4-12b:\n") + 1
j = re.compile(r"^  [A-Za-z0-9#]", re.M).search(s, i + 5).start()
blk = (s[i:j]
       .replace("  pi-gemma4-12b:", f"  {lane}:", 1)
       .replace('api_name: "gemma4:12b-mxfp8"', f'api_name: "{name}"')
       .replace('agent_model_name: "ollama-rig/gemma4:12b-mxfp8"', f'agent_model_name: "ollama-trace/{name}"')
       .replace("hard_timeout_secs: 3600", "hard_timeout_secs: 180"))
k = s.index("\nmodels:\n") + len("\nmodels:\n")
open(out, "w").write(s[:k] + blk + s[k:])
EOF

  (
    source tools/launchd/rig-lock.sh
    rig_lock_request_yield finetune-g2c-op 1800 || log "handoff pending; waiting for rig lock"
    rig_lock_acquire wait finetune-g2c-op || exit 1
    rig_lock_clear_yield finetune-g2c-op
    ( while :; do sleep 300; [ -d "$RIG_LOCK_DIR" ] && touch "$RIG_LOCK_DIR"; done ) &
    hb=$!
    python3 -I tools/finetune/trace_proxy.py --listen "$PORT" --upstream http://127.0.0.1:11434 \
      --out "$AGENT_TRACE" >> "$P7C/proxy.log" 2>&1 &
    px=$!
    trap 'kill $px $hb 2>/dev/null || true; rig_lock_release_owned' EXIT
    sleep 1
    kill -0 "$px" 2>/dev/null || exit 2
    ( cd "$EVALROOT" && env AILANG_STDLIB_PATH="$FT/std-ft3/std" AILANG_MODELS_PATH="$P7C/models.onpolicy.yml" \
        PATH="$PINNED:$PATH" AILANG_EVAL_TRAPS_CARD=off AILANG_OLLAMA_HTTP_TIMEOUT_SEC=1800 \
        "$BIN" eval-suite --agent --models pi-gemma4-12b-g2b-op-trace --benchmarks "$bench" \
        --langs ailang --trials 1 --parallel 1 --skip-existing --max-wall-clock "$AGENT_HARVEST_WALL" \
        --tool-policy lean --prompt-version ft-compact-v1 --output "$P7C/onpolicy_run" > "$P7C/onpolicy_eval.log" 2>&1 )
    rc=$?
    log "harvest_agent eval-suite exited rc=$rc (trace lines: $(wc -l < "$AGENT_TRACE" 2>/dev/null || echo 0))"
    exit 0
  ) || die "harvest_agent failed"
}

stage_mix_g2c(){
  "$PY" -I tools/finetune/build_g2c_onpolicy.py mix \
    --rollouts "$ROLLOUTS" --agent-trace "$AGENT_TRACE" \
    --evalroot "$EVALROOT" --prompts "$EVALROOT/prompts" \
    --tokenizer "$BASE" --out "$MIX_G2C" >> "$LOG" 2>&1 || die "mix_g2c failed"
  local nt nv
  nt=$(wc -l < "$MIX_G2C/train.jsonl" | tr -d ' ')
  nv=$(wc -l < "$MIX_G2C/valid.jsonl" | tr -d ' ')
  log "mix_g2c ready: train=$nt valid=$nv"
  [ "$nt" -ge 300 ] && [ "$nv" -ge 80 ] || die "mix_g2c counts too small (train=$nt valid=$nv)"
}

stage_train_g2c(){
  [ -f "$SRC_ADAPTER" ] || die "missing g2b adapter: $SRC_ADAPTER"
  local nt
  nt=$(wc -l < "$MIX_G2C/train.jsonl" | tr -d ' ')
  env RUN="$RUN_ID" MIX="$MIX_G2C" EPOCHS=1.0 LR="$LR" FT_GRAD_CLIP="$FT_GRAD_CLIP" \
    SAVE_EVERY="$SAVE_EVERY" RANK="$RANK" BIN="$BIN" \
    RESUME_FROM="$SRC_ADAPTER" RESUME_ITERS="$nt" RESUME_SEED=19 \
    /bin/bash tools/finetune/pilot5_run.sh train >> "$LOG" 2>&1 || die "train_g2c failed"
}

stage_serve_g2c(){
  env RUN="$RUN_ID" MIX="$MIX_G2C" EPOCHS=1.0 LR="$LR" FT_GRAD_CLIP="$FT_GRAD_CLIP" \
    SAVE_EVERY="$SAVE_EVERY" RANK="$RANK" BIN="$BIN" \
    /bin/bash tools/finetune/pilot5_run.sh serve >> "$LOG" 2>&1 || die "serve_g2c failed"
}

stage_agent_g2c(){
  env RUN="$RUN_ID" MIX="$MIX_G2C" EPOCHS=1.0 BIN="$BIN" \
    HELD_SET=core AGENT_PV=ft-compact-v1 AGENT_TRIALS=2 AGENT_HARD_TIMEOUT=480 AGENT_TAG=ft6-compact \
    /bin/bash tools/finetune/pilot5_run.sh agent >> "$LOG" 2>&1 || die "agent_g2c failed"
}

stage_agent_g2c_autocheck(){
  local ext="$REPO/tools/pi-extensions/eval-autocheck-v2.ts"
  [ -f "$ext" ] || die "missing $ext"
  rm -f "$FT/pilot5/$RUN_ID/state/agent.done"
  env RUN="$RUN_ID" MIX="$MIX_G2C" EPOCHS=1.0 BIN="$BIN" \
    HELD_SET=core AGENT_PV=ft-compact-v1 AGENT_TRIALS=2 AGENT_HARD_TIMEOUT=480 \
    AGENT_TAG=ft6-compact-autocheckv2 AILANG_PI_EXTRA_EXT="$ext" \
    /bin/bash tools/finetune/pilot5_run.sh agent >> "$LOG" 2>&1 || die "agent_g2c_autocheck failed"
}

ALL_STAGES=(cleanup_tags harvest_ss harvest_agent mix_g2c train_g2c serve_g2c agent_g2c agent_g2c_autocheck)
STAGES=("${@:-${ALL_STAGES[@]}}")
[ "$#" -eq 0 ] && STAGES=("${ALL_STAGES[@]}")

for s in "${STAGES[@]}"; do
  [ -f "$P7C/state/$s.done" ] && { log "skip $s (done)"; continue; }
  log "STAGE $s START"; "stage_$s"; mark "$s"
done
log "g2c runner finished: ${STAGES[*]}"
