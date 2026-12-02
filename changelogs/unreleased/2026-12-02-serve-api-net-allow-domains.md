### Fixed — `serve-api` gains `--net-allow-domains` / `--net-timeout`, matching `run`

`ailang serve-api --caps Net` had no host allowlist and no Net timeout flag:
`--net-allow-domains` exited with "flag provided but not defined", a Net-granted
route could reach any public host, and every request ran under the fixed 30s
timeout (reported by Daneel, 2026-10-26). serve-api now accepts
`--net-allow-domains`, `--net-timeout` and `--stream-allow-domains`, registered by
the same helper as `ailang run` (`registerNetDestFlags`, which also owns
`--net-max-bytes`) and applied through the same `runner.SetupNet` that `run` and
`run --batch` use, so the two commands cannot drift. serve-api keeps its own
defaults (http://, localhost and the metadata server allowed); with an allowlist
set, those destinations are reachable only when listed too (for example
`metadata.google.internal` on Cloud Run). Without `--caps Net` the allowlist and
timeout flags are inert, as in `run`.
