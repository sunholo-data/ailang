### Fixed — Anthropic quota reader: one endpoint read per cache window for the whole fleet

- `ailang mission quota` reads `/api/oauth/usage` under a cross-process lock
  (`~/.ailang/state/anthropic-quota-cache.json.lock`, mkdir-based, stolen after 2 minutes).
  Measured 2026-12-16: after a boot seven missions ran the reader inside 22 seconds, all missed
  the unlocked cache, and each asked the endpoint. The endpoint answered with HTTP 429 and a
  one-hour `Retry-After`. Now one process reads and the others take its answer. A process that
  waits more than 45 seconds for the lock reports `unknown` and does not call the endpoint.
- Every outcome is cached, not only successes and 429s. A 401, a 403 or a timeout is shared for
  5 minutes. A 429 is shared for its `Retry-After`, capped at 1 hour, and the cached copy now
  includes the `claude -p /usage` fallback's result. A cached failure says so:
  `[cached HH:MM:SSZ; the endpoint is not asked again before HH:MM:SSZ]`.
- A 429 on the login credential no longer falls through to `CLAUDE_CODE_OAUTH_TOKEN`, which was a
  second request inside the penalty window. `Retry-After` also parses as an HTTP-date.
- When no login credential can be read, the reason now says so and names `claude /login`. On
  2026-12-16 the keychain read was denied and `~/.claude/.credentials.json` held empty tokens, so
  the "login first" order had nothing to try.
- The `claude -p /usage` fallback recognises the session-cost-only output that claude 2.1.348
  prints when it has no subscription login. It no longer reports `no "Current session" line`. It
  names the missing login, and a real-output fixture is in
  `internal/mission/testdata/claude_p_usage_cost_only_2.1.348.txt`.
