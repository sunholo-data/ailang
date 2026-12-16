### Changed — Bound the shared legacy mission Go build cache

When the cache reaches its configured size threshold (40 GiB by default), an eligible legacy mission fire runs one bounded trim of regular Go cache entries older than 72 hours in the cache's hex buckets. A shared lock lets overlapping fires continue while one trims.

The driver logs the result and sends an inbox notice on failure or if the cache remains at or above the threshold. Same-day notices are deduplicated by mission and outcome. A hot working set can still exceed the threshold, and evicted entries may have to be rebuilt. See [the design](../../design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md).
