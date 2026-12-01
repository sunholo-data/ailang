#!/bin/bash
# Round 6, Phase 0 agent arms on the fixed harness (design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md).
# Detached so it survives the supervising session. Resumable: each arm is a pilot5_run.sh stage with its own state.
#   0a untrained + slim (already started by the supervising session; this script waits for it)
#   0b run e + slim     0c run c + slim     0d untrained + FULL prompt, two runs per task (the bar)
set -u
REPO=/Users/voightkampff/dev/sunholo-data/ailang; FT=$HOME/models/finetune; L=$FT/pilot6/phase0_chain.log
cd "$REPO" || exit 1
say(){ echo "[$(date -u +%FT%TZ)] $*" >> "$L"; }
say "chain start (pid $$); waiting for arm 0a"
while [ ! -f "$FT/pilot5/x4base/state/agent.done" ]; do
  pgrep -f "pilot5_run.sh agent" >/dev/null || { say "arm 0a is not running and not done; starting it"; RUN=x4base NAME=gemma4:12b-mxfp8 BIN=$FT/bin/ailang-ft4 HELD_SET=core AGENT_TAG=ft4 bash tools/finetune/pilot5_run.sh agent >> "$L" 2>&1; break; }
  sleep 60
done
say "ARM 0a DONE: $(grep -E '^agent ' "$FT/pilot5/x4base/run.log" | tail -1)"
arm(){ # label run name tag pv trials
  say "ARM $1 START"
  RUN=$2 NAME=$3 BIN=$FT/bin/ailang-ft4 HELD_SET=core AGENT_TAG=$4 AGENT_PV=$5 AGENT_TRIALS=$6 bash tools/finetune/pilot5_run.sh agent >> "$L" 2>&1
  say "ARM $1 DONE rc=$?: $(grep -E '^agent ' "$FT/pilot5/$2/run.log" | tail -1)"
}
arm 0b x4e    gemma4-12b-ailang-p5e-textonly ft4      ft-slim-v1 1
arm 0c x4c    gemma4-12b-ailang-p5c          ft4      ft-slim-v1 1
arm 0d x4full gemma4:12b-mxfp8               ft4-full v0.16.12   2
say "CHAIN COMPLETE"
