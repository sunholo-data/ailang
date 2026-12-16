### Changed — symbiosis mission charter: AILANG World integration and naming rule

- `design_docs/symbiosis-mission.md` gains a "World integration" section (World's state checked
  2026-12-16: 1.0 bar met, `host/swarm` built, uniform ACP transcripts, episode checkpoint and
  summary tools), a boundary row for AILANG World, and queue items 7 (World episodes as a labelled
  data source) and 8 (the 12B package swarm on World `host/swarm`).
- Ledger D-7: the naming rule for a model on a new base (display name "AILANG <size>", total-A-active
  for MoE or looped bases; the base only in slug and `base_model`; versions per line).
- Queue item 1 records where the AILANG 12B v1.1.0 held-out runs are (`~/models/finetune/pilot7d/`)
  and that their tool results were not kept (motoko ran from `/tmp`); banking them becomes a clause 1
  prerequisite. Queue item 4 records the reading of the 2026-11-24 Inkling 2 Mini A/B (80/81 for both
  arms, no separation; no comparison with untrained Gemma 4 12B yet).
