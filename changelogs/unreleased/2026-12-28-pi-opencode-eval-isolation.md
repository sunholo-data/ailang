### Changed — Pi and OpenCode agent evals no longer use what is installed on the machine (2026-12-28)

On the eval rig, every ordinary pi eval gave the model 12 extra tools, including web search, `ailang_check` and
`examples_search`, and OpenCode evals were offered 52 personal skills and the AILANG docs server. None of it was recorded.
All of it is now off in evals. `AILANG_EVAL_EXTRAS` switches items back on by name, for example
`pi:examples-search,opencode:ailang-docs`; an unknown name fails the run. `--microrag on` still works, and loads its pi extension.
Agent results carry `eval_extras` with what was switched on, or `none`. **This starts a new baseline for pi and OpenCode agent
evals:** do not compare rows without `eval_extras` with rows that have it. Coordinator and mission runs are unchanged.
