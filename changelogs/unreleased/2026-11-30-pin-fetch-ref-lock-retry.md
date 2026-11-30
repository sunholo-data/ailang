### Fixed — Driver pins retry a fetch ref-lock race (2026-11-30)

Concurrent mission fetches can update the shared origin/dev ref while a driver pin fetch is in progress. The pin retries once after one second when Git reports a ref-lock failure, logs a successful retry, and reports the retry in the stale-pin reason if it fails.

The first pin pass runs the shared source clone's copy of the helper, so the retry protects a fire's initial fetch only once that clone has this commit.

This fixes the ticket driver:pin-fetch-ref-lock-race.
