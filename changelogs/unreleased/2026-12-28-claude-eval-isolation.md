### Fixed — Claude agent evals loaded the machine's own Claude setup (2026-12-28)

An agent eval on Claude inherited whatever was installed for the user running it. On the eval rig that was 41 skills, including
`use-ailang` and the sprint skills, a plugin's MCP tools and personal hooks. Evals now load only what the benchmark puts in its
workspace, as pi evals already do for skills and context files. Coordinator tasks are unchanged. Claude agent results from
before this change ran without isolation. Audit: `design_docs/planned/m-scaffold-inventory.md`.
