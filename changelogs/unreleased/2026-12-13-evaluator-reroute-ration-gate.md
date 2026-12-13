### Fixed — evaluator collision reroute ignored the ration gate and generator ≠ judge (2026-12-13)

When the evaluator's alias collided with the executor's model, `tools/launchd/resolve-role-spawn.sh`
rerouted to the head of `MISSION_EVALUATOR_FALLBACK` without checking it. It could pick a lane on an
over-ration bucket (World iteration 524: `pi:openrouter/minimax/minimax-m3` with openrouter over
ration), or the executor's own model (`claude:claude-sonnet-5-5`), recreating the collision it exists
to avoid. Both reroute branches now share one walk (`_rs_first_eligible`): the first entry in declared
order that is non-empty after trimming, in ration, and not the executor's model or family. Bare
aliases and `claude:` entries stay eligible on this branch because Anthropic is available. With no
eligible entry the resolver emits the existing `refuse fail-closed:evaluator-collision-no-fallback`.
Ticket `resolver:evaluator-reroute-ignores-over-ration`; arms R39–R47 in `test_mission_routing.sh`.
