### Changed

- Retired the legacy launchd mission runner (`internal/ops/mission/{activation,comms,dispatch,iteration}`, `internal/ops/cli/mission_*.go`, `missions/`, legacy `tools/launchd/mission-*` drivers/plists/tests, `scripts/mission_*.sh`, and legacy mission skills) now that autonomous missions run on AILANG World schedules.
- Relocated the three active shared subsystems out of `internal/ops/mission/` into `internal/ops/policy/`, `internal/ops/quorum/`, and `internal/ops/quota/`, and exposed `ailang quota` (replacing `ailang mission quota`) for provider usage checks and Cloud Run subscription ration overrides.
