### Fixed — the driver's iter-state prune deleted a live plan's scratch dir (2026-12-15)

`_mc_prune_iter_state` (`tools/launchd/mission-control.sh`) keeps the newest 2
`~/.ailang/state/<mission>-iter*` dirs plus any whose own mtime is within 24 h, and deletes the
rest. A directory's mtime moves only when an entry directly in it is added or removed, so a dir that
later fires only read (or write deep inside) ages out while still in use: World's sprint plan
named `world-iter528/plan-scratch` (reference trial tree, patch, mutation driver) for checkpoints
S2a1..S2a8 at iterations 529..535+, and the prune deleted it before S2a6 ran. A mission can now
mark such a dir: a regular file `<dir>/.mission-keep` whose own mtime is within
`MISSION_ITER_STATE_MARK_MAX_AGE_H` hours (default 72) keeps an otherwise-pruned dir, for at most
`MISSION_ITER_STATE_MARK_MAX` (default 2) dirs per mission, newest marker first. Both bounds keep
the 2026-12-04 337 GB disk-full failure closed: a forgotten marker lapses after 72 h, and a
controller that marks every fire keeps two extra dirs, not all of them. Dirs already kept by the
newest-2 or 24 h rules never use a marker slot, and a future-dated marker is ignored. The driver
logs every marker it honours or ignores (`iter-state: kept … by its .mission-keep marker`,
`iter-state: ignored the .mission-keep marker on …`). The mission-control skill (gate-3-route.md,
both copies) tells controllers to `touch` the marker when a plan's run contract names the dir and
at each fire that still uses it. Ticket `prune:iter-state-deletes-live-plan-scratch` (world
iteration 535); 17 new arms in `tools/launchd/test_mission_fire_env.sh`.
