### Changed — Bound the shared legacy mission Go build cache

When the cache reaches its configured size threshold (40 GiB by default), an eligible legacy mission fire runs one bounded trim of regular Go cache entries older than 72 hours in the cache's hex buckets. A shared lock lets overlapping fires continue while one trims.

The driver logs the result and sends an inbox notice on failure or if the cache remains at or above the threshold. Same-day notices are deduplicated by mission and outcome. A hot working set can still exceed the threshold, and evicted entries may have to be rebuilt. See [the design](../../design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md).

### Fixed — Driver routing test no longer writes to the real mission state

The Layer-3 export test in `tools/launchd/test_mission_routing.sh` sourced a slice of the driver that also contains the slot fire-env and idle-snapshot blocks, under the caller's home directory. Run via `make test-launchd-drivers`, it created the real `~/.ailang/state/mission-gocache.lock` and ran the cache measurement against the real cache path. The test now drops those two blocks, which have their own suites, and runs under a scratch home with an assertion that nothing was written.
