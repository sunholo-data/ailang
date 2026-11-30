### Fixed — Driver pins retry a fetch ref-lock race (2026-11-30)

Concurrent mission fetches can update the shared origin/dev ref while a driver pin fetch is in progress. The pin retries once after one second when Git reports a ref-lock failure, logs a successful retry, and reports the retry in the stale-pin reason if it fails.

This fixes the ticket driver:pin-fetch-ref-lock-race.
