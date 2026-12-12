# Fleet iteration 194: pick judge (read-only)

- Agent tool, `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only.
- Cost: 56,454 tok, 3 tool calls, about 19 s.
- The brief named the inputs: the charter (Authority, STATUS, ledger rows D-FLEET-49/53/54/55), Gate 2's fleet branch, the 192 and 193 log entries with their **Next**, 191's judge (comparison only, not binding), this fire's tickets.json, OPEN rows and dev check-runs, the commits since 193's base, and the directive reader for #2670. It asked the judge to look for a workable item, including any mechanical part of the open ticket separable from the ruling. It did not carry the controller's verdict.

**Verdict: NONE. Confidence about 88%.**

## Q1. What changed since 193
- Only 193's record merged (#2723, `aad1821e0`), docs only.
- Tickets: one open, `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (row 87). The disk ticket resolved.
- Ledger: OPEN D-FLEET-54 and D-FLEET-55, unanswered. D-FLEET-49, 52, 53 RESOLVED.
- Directives: 0 allowlisted on #2670 (17 comments) and #2504 (38).
- Dev CI at `aad1821e0`: 19/19 success.

## Q2. Workability
- Row 87: causes 1 (24-h expiry) and 2 (dev required-check verdict as a fingerprint input) change what D-FLEET-49 = A ruled; the cheaper re-screen is routing. All are parked as D-FLEET-54.
- Its one mechanical part, cause 3 (the snapshot dying on a required context absent from the lookback), was BLOCKED by 192's quorum twice (r1: pending folded into absent; r2: a longer walk lets a pending-at-tip context resolve to an older green and skip a fire, and a renamed context reads absent forever). Under D-FLEET-54 = A it becomes moot, because the lookback only runs while a fleet PR is open. Building it now would likely be thrown away and risks a skipped fire.
- D-FLEET-54: needs Mark (ratified ruling + routing).
- D-FLEET-55: needs Mark (amends D3's "never auto-cleaned"); default C; the one-off trim is already done.

## Q3. 193's Next
- (1) row 87 once D-FLEET-54 is answered: unanswered. (2) the D-FLEET-55 build once A is ruled: unanswered. (3) the codex-lane `completed_at` fix: attended, not the loop's. (4) otherwise idle: applies.

## Q4. Strongest objection
- Cause 3 is mechanical with a measured cost; a narrower fail-safe (an absent context means "do not record idle") could land without a ruling. Counter: 192 tried the equivalent twice and quorum blocked it; retrying with no new input is self-sourcing, and D-FLEET-54 = A makes it moot.
- Controller check, first-hand: "absent context → do not record idle" is the CURRENT behaviour (the snapshot fails and no idle record is written; that is the cost the ticket reports), so the "narrower fix" changes nothing. The objection does not yield a pick.

## Verified first-hand by the judge
- Commit list and diff stat since `87e53fe5b`; the ticket list; the OPEN rows; both directive reads; 19 successes on dev; the text of D-FLEET-49, 52, 53, 54, 55; 193's Next and the STATUS stamps.
- On trust: 192's quorum objection details (taken from the charter and log, not the quorum artifacts), the two design docs (not opened), the gate-2 fleet section, 191's judge, 193's trim figures.
