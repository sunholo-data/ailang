#!/bin/bash
# Round 6 Phase 2: train, serve and single-shot test f1 then f2 under the compact prompt. Resumable.
cd /Users/voightkampff/dev/sunholo-data/ailang || exit 1
L=$HOME/models/finetune/pilot6/phase2_chain.log
for r in f1 f2; do
  echo "[$(date -u +%FT%TZ)] RUN $r START" >> "$L"
  LR=2.0e-5 SAVE_EVERY=100 FT_GRAD_CLIP=1.0 RUN=$r RANK=32 EPOCHS=1 MIX=$HOME/models/finetune/mix-pilot6-$r-compact BIN=$HOME/models/finetune/bin/ailang-ft4 \
    TEST_ARMS=ft-compact-v1 TEST_MAX_OUTPUT_TOKENS=12000 /bin/bash tools/finetune/pilot5_run.sh train serve test >> "$L" 2>&1
  rc=$?; echo "[$(date -u +%FT%TZ)] RUN $r DONE rc=$rc" >> "$L"
  [ $rc = 0 ] && [ -f $HOME/models/finetune/pilot5/$r/state/test.done ] || { echo "[$(date -u +%FT%TZ)] CHAIN STOPPED: $r failed" >> "$L"; exit 1; }
done
echo "[$(date -u +%FT%TZ)] CHAIN COMPLETE" >> "$L"
