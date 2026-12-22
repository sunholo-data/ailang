### Fixed — `Dockerfile.agent-motoko` updated to Arni's latest `motoko_agent` (`e74e20e9`) for AILANG `v1.4.x` (2026-12-22)

Updated `docker/Dockerfile.agent-motoko` from stale `abe9c116` (which broke `ailang-core-release`
on `v1.1.0`–`v1.4.0` over 1-arg vs 3-arg `ProcessError::Timeout`) to `8e66888a` on
`sunholo/main-dst-20261222` (upstream `arniwesth/motoko_agent` `main` `e74e20e9` with PRs `#362`,
`#287`, `#365`, `#366`, `#367`, `#368` absorbed, plus 1 carried eval-profiles commit) and upgraded
its Bun runtime from `bun-v1.3.14` to `bun-v1.4.5`.
