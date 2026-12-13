### Changed — fleet idle pre-check: 7-day expiry, PR-gated dev checks, sonnet re-screen (D-FLEET-54 = A)

The fleet mission's idle record now lasts 7 days instead of 24 hours (product missions keep 24 h),
and dev's required-check verdicts enter the fleet fingerprint only while an open `fleet/*` PR exists.
Otherwise a single constant row `required-gated no-open-fleet-pr` is hashed and no protection or
check-runs are read, so unrelated dev CI churn no longer wakes a full fleet fire. A failed, empty or
truncated `gh pr list` refuses, so the fire runs in full.
