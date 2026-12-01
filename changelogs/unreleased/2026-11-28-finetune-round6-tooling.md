
### Added — resume an interrupted fine-tune run
- `tools/finetune/pilot5_run.sh`: `RESUME_FROM=<step checkpoint> RESUME_ITERS=<n> [RESUME_SEED=n]` continues training from a saved step checkpoint after an interruption. The schedule restarts over the remaining updates and a new seed reshuffles the data.
