### Changed — mission-control: the `.agents` skill mirror sync is a controller step on codex lanes (2026-12-19)

`gate-3-route.md`'s codex recipe now says that the `workspace-write` sandbox refuses writes to
`.agents/**`, so a directive that edits a mirrored skill file names
`tools/launchd/sync-agents-skills.sh` and `test_agents_skills_sync.sh` as controller steps after
the run, not as executor gates. Recorded at fleet iterations 35, 36, 38, 43 and 209.
