### Fixed — plan judges could be routed to the planner's model (2026-12-19)

In World iteration 569, the evaluator compared Sonnet with an idle executor and sent an
Opus plan back to Opus for review. Controllers can now run
`tools/launchd/resolve-role-spawn.sh evaluator --generator planner` to check the plan's author
when selecting an alias or walking either fallback path. The default author remains the executor.
A single legacy non-option design-doc argument is ignored and keeps the executor default.
Ticket `resolver:evaluator-collision-assumes-executor-generator` (R48–R62).
