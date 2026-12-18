# Fleet iteration 165 — independent judge

Evaluator: sonnet via the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only. 67,383 tok, 10 tool calls, 70 s.
Generator ≠ judge: the controller is `claude:claude-opus-5-5`; no other role generated anything this fire.

**Verdict: AGREE, 90%: no ticket in the `509146d24` trio is resolvable this fire; route the finding.**

| Claim | Verdict | Judge's evidence |
|---|---|---|
| C1 none of T1/T2/T3 resolvable | CONFIRMED | T1/T2 rest on the inert lane fix; T3 unfixed |
| C2 T3 unfixed at HEAD | CONFIRMED | `pubsub_completion_handler.go:117-121` terminal-status skip; prod `14:42:07.930Z … already in terminal state "failed", skipping` |
| C3 T1 repro recurred 11-28 | CONFIRMED (release link unmeasured by the judge) | coordinator logs 14:36–14:43Z: a2ab3af9 failed 14:38:27, 0a62d908 dispatched 14:41:02, two failed completions |
| C4 root cause (CAS writes only `status`) | CONFIRMED, by mutation | temp test (deleted): seed running sprint-executor, `CompareAndSetTaskStatus(…, TaskStatusFailed)`, then `credentialLaneHolder` for a pending sprint-planner → `status=failed completed_at=<nil>`, `holder=""` (SQLite store; the Firestore CAS was read, not run) |
| C5 prod data | CONFIRMED | 60 rows, 40 without `completed_at`; a2ab3af9 and 0a62d908 near the top of the scan, so not outside the 50-row window |
| C6 outside fleet scope | CONFIRMED | charter Authority names `internal/mission/**` and `internal/config/mission.go`, not `internal/coordinator/**` or `internal/storage/**` |

The judge's one unmeasured link (the release contains the fix) was measured by the controller: `git merge-base --is-ancestor 509146d24 v0.64.1` → true, and the 11-28 revision's image digest is tagged `v0.64.1`.

**Objections and notes from the judge**
- A local or attended codex holder on 11-28 is not excluded by the logs alone, and a dead-owner lease was not checked. The lane failure stands on its own either way: it was reproduced.
- T2's first ask is met only within one dispatch tick (`claimedLanes`); across ticks a failed task with no `completed_at` holds nothing. T2's second ask (retryable lease contention) is untouched.
- Fix shape: write `completed_at` in `CompareAndSetTaskStatus` for terminal statuses in both stores, and seed the lane test through the CAS. A fallback timestamp in `credentialLaneHolder` would be a silent guessed value (CLAUDE.md principle 2).
- Once `completed_at` is written, a failed codex task will hold the lane for its agent timeout plus 15 min, delaying legitimate codex dispatch. That is the ruled behaviour (D-FLEET-39 A2), but the attended owner should expect it.
