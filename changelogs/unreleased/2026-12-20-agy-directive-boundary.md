### Fixed — agy role directives could send work outside the sandbox (2026-12-20)

A refused registry read and a checkpoint write ended Stapledon agy runs 193 and 194.
The [Gate 3 recipe](https://github.com/sunholo-data/ailang/blob/dev/.claude/skills/mission-control/resources/gate-3-route.md)
now checks outside paths before launch, distinguishes execute-only pins and prepends the workspace
and route-specific scratch limits. Inspect the snapshot before retrying unfinished work.
Tracks `soft-deny:agy-executor-read_file` and `soft-deny:agy-executor-write_file`.
