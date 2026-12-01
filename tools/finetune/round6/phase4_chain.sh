#!/bin/bash
# Round 6 after the rig reboot of 2026-12-01: f1 single-shot test (the first was refused by the rig
# gateway, 50 of 50 api_error), f3 continued from its iteration-1000 checkpoint, f3 serve/agent/test,
# then f2. Each evaluation runs in its own launcher call so it holds a fresh rig lease.
cd /Users/voightkampff/dev/sunholo-data/ailang || exit 1
FT=$HOME/models/finetune; L=$FT/pilot6/phase4_chain.log
say(){ echo "[$(date -u +%FT%TZ)] $*" >> "$L"; }
( while :; do echo "$(date -u +%FT%TZ) $(memory_pressure 2>/dev/null | tail -1) swap:$(sysctl -n vm.swapusage | awk "{print \$6}") train_rss_mb:$(ps -axo rss,command | awk "/train2.py/ && !/awk/ {s+=\$1} END{print int(s/1024)}") disk_free_gb:$(df -g /System/Volumes/Data | awk "NR==2{print \$4}")" >> "$FT/pilot6/memlog.txt"; sync; sleep 60; done ) &
ML=$!; trap "kill $ML 2>/dev/null" EXIT
common="SAVE_EVERY=100 FT_GRAD_CLIP=1.0 RANK=32 EPOCHS=1 BIN=$FT/bin/ailang-ft4 TEST_ARMS=ft-compact-v1 TEST_MAX_OUTPUT_TOKENS=12000"
run(){ say "START $*"; env $common "$@" >> "$L" 2>&1; }
ok(){ [ -f "$FT/pilot5/$1/state/$2.done" ] || { say "CHAIN STOPPED: $1 $2 failed"; exit 1; }; say "STAGE-OK $1 $2"; }
rm -f "$FT/pilot5/f1/state/test.done"
run LR=2.0e-5 RUN=f1 /bin/bash tools/finetune/pilot5_run.sh test; ok f1 test
run LR=1.5e-5 RUN=f3 MIX=$FT/mix-pilot6-f3-compact RESUME_FROM=$FT/pilot5/f3/adapters/0001000_adapters.safetensors RESUME_ITERS=1937 /bin/bash tools/finetune/pilot5_run.sh train; ok f3 train
run LR=2.0e-5 RUN=f3 MIX=$FT/mix-pilot6-f3-compact HELD_SET=core AGENT_PV=ft-compact-v1 AGENT_TRIALS=2 AGENT_TAG=ft4-compact /bin/bash tools/finetune/pilot5_run.sh serve agent test; ok f3 test
run LR=2.0e-5 RUN=f2 MIX=$FT/mix-pilot6-f2-compact /bin/bash tools/finetune/pilot5_run.sh train; ok f2 train
run LR=2.0e-5 RUN=f2 MIX=$FT/mix-pilot6-f2-compact /bin/bash tools/finetune/pilot5_run.sh serve test; ok f2 test
say "CHAIN COMPLETE"
