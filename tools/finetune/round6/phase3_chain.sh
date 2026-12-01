#!/bin/bash
# Round 6: after f1, run f3 (the candidate: f2 + agent episodes) through train, serve, single-shot
# test and the Core agent run; then f2 (the reference-entry measurement). Waits for phase2_chain.
cd /Users/voightkampff/dev/sunholo-data/ailang || exit 1
FT=$HOME/models/finetune; L=$FT/pilot6/phase3_chain.log
say(){ echo "[$(date -u +%FT%TZ)] $*" >> "$L"; }
say "waiting for phase2_chain (f1)"
while pgrep -f phase2_chain.sh >/dev/null; do sleep 60; done
for s in train serve test; do grep -q placeholder "$FT/pilot5/f2/state/$s.done" 2>/dev/null && rm -f "$FT/pilot5/f2/state/$s.done"; done
[ -f "$FT/pilot5/f1/state/train.done" ] || { say "CHAIN STOPPED: f1 did not finish training"; exit 1; }
common="LR=2.0e-5 SAVE_EVERY=100 FT_GRAD_CLIP=1.0 RANK=32 EPOCHS=1 BIN=$FT/bin/ailang-ft4 TEST_ARMS=ft-compact-v1 TEST_MAX_OUTPUT_TOKENS=12000"
say "RUN f3 START"
env $common RUN=f3 MIX=$FT/mix-pilot6-f3-compact HELD_SET=core AGENT_PV=ft-compact-v1 AGENT_TRIALS=2 AGENT_TAG=ft4-compact \
  /bin/bash tools/finetune/pilot5_run.sh train serve agent test >> "$L" 2>&1
[ -f "$FT/pilot5/f3/state/test.done" ] && say "RUN f3 DONE" || { say "CHAIN STOPPED: f3 failed"; exit 1; }
say "RUN f2 START"
env $common RUN=f2 MIX=$FT/mix-pilot6-f2-compact /bin/bash tools/finetune/pilot5_run.sh train serve test >> "$L" 2>&1
[ -f "$FT/pilot5/f2/state/test.done" ] && say "RUN f2 DONE" || { say "CHAIN STOPPED: f2 failed"; exit 1; }
say "CHAIN COMPLETE"
