# Fleet iteration 168 — independent judge

Evaluator: sonnet via the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 53,607 tokens, 6 tool calls. The brief gave the ticket, the ruling and the fix SHA, and asked for independent measurement, not for confirmation of the controller's reading.

**Verdict: RESOLVE, 90% confidence.**

| # | Question | Result |
|---|---|---|
| 1 | Is the fix on origin/dev, and what did it change? | It is an ancestor. One line, the `verify-gap-map` entry in `notWiredIntoCIVerify` (`gate_wiring_test.go:45`). The same commit fixed siblings 72 and 73. |
| 2 | Does it cover the ticket's own repro, and is the test non-vacuous? | At HEAD `ok`. With an `-overlay` mutant that removes the line, it fails with `not wired into any workflow: verify-gap-map`. |
| 3 | Is the guard kept intact, as the ticket asked? | Yes. One map entry; the check at line 187 is unchanged. The only later commit to the package, `5bf2c4f23`, edits an unrelated timeout. |
| 4 | Has it recurred on dev? | The latest 100 dev runs (11-30 14:52Z to 12-03 19:02Z): 69 success, 31 failure. Failed jobs were 16 `lint`, 17 `checks` and 2 `launchd drivers`. `test` failed 0 times. One `checks` log (178 KB) failed on the planned-status step and has 0 hits for this test. |
| 5 | Is there anything that makes resolving wrong? | None found. The ticket names no sibling target, and nothing reverts the exemption. |

**Strongest objection:** the ticket asked the target owner to choose between wiring the target into a workflow and an exemption. The fix chose the exemption, and no owner ruling is recorded. The reason "not checked out in CI" was not independently verified. The judge's CI sample also started on 11-30.

**Closed by the controller:** the controller read every failed `test` job from 11-25 to 11-30, 37 logs. It found 0 failures of this test, and one `cihygiene` failure on a different test (`TestGoTestTimeoutIsDerived`, 11-26). One run's job list returned HTTP 502 and was not read.

**Residuals carried into the resolution text:**
- The fix is an exemption, not a wiring.
- No owner ruling between the two is recorded.
- One run (the 502) was not read.
- Dev is red on `lint` and `checks`, both unrelated to this ticket.
