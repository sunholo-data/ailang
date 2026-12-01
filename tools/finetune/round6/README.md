# Round 6 queue scripts

The scripts that ran round 6 of the 12B fine-tune on the rig, copied as run from
`~/models/finetune/pilot6/`. They are a record, not a general tool: paths are absolute to the rig
user, and each one chains calls to `tools/finetune/pilot5_run.sh` and `pilot5_baseline.sh`.

| Script | What it ran |
|---|---|
| `phase0_chain.sh` | Baseline arms on the fixed harness (untrained, run e, run c; slim and full prompts) |
| `phase2_chain.sh` | f1 then f2: train, serve, single-shot test |
| `phase3_chain.sh` | After f1: f3 train, serve, Core agent run, test; then f2 |
| `phase4_chain.sh` | After the rig restart of 2026-12-01: f1 test again, f3 continued from its checkpoint, f3 evaluation, f2. Also writes a once-a-minute memory log |

`phase4_chain.sh` is the current one. The record of what each produced is in
`docs/docs/finetuning/pilot-5.md`.
