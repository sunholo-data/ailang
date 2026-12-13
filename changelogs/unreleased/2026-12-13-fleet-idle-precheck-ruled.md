### Changed — fleet idle pre-check: 7-day expiry, PR-gated dev checks, sonnet re-screen (D-FLEET-54 = A)

The fleet mission's idle record now lasts 7 days instead of 24 hours (product missions keep 24 h),
and dev's required-check verdicts enter the fleet fingerprint only while an open `fleet/*` PR exists.
Otherwise a single constant row `required-gated no-open-fleet-pr` is hashed and no protection or
check-runs are read, so unrelated dev CI churn no longer wakes a full fleet fire. A failed, empty or
truncated `gh pr list` refuses, so the fire runs in full.

When a fleet record has expired but its inputs still match, the driver runs a re-screen fire instead
of a full iteration: `claude:claude-sonnet-5-5`, a 1200-second hard timeout, one attempt, no Agent,
Edit or Write tools, and a short self-contained prompt. A single `RESCREEN-VERDICT: NO` refreshes the
record through `idle-fingerprint.sh --record`; YES or an unclear reply records nothing, and the next
scheduled fire runs in full. Slot rows read `verdict=RESCREEN-*`. Ruling D-FLEET-54 = A (Mark,
attended 2026-12-13); the cause-3 lookback change was dropped. Ticket
`fleet:idle-precheck-woken-by-expiry-and-unrelated-ci`.

Takes effect only once a fleet idle record exists: Gate 5 writes one only after a full fire with no
role fallback, which no fleet fire can satisfy while the codex lanes are over their daily ration.
Once a record exists, re-screens keep it alive; a re-screen NO refreshes the record, so unchanged
inputs mean one sonnet re-screen a week and no full fire until an input changes.
