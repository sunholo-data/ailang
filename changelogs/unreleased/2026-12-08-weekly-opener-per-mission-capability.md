### Fixed — Weekly mission openers use a reporter that can generate the mission digest

Weekly thread rotation tries the pinned driver first and falls back when a reporter fails or produces an empty digest. In stapledon iteration 153, a stale motoko checkout advertised `--mission` but produced no report for stapledon. Exhausted lookups now log the attempted paths, exit codes, and output sizes while rotation continues.

The ticket signature is `skill:weekly-report-lookup-picks-copy-without-mission`.
