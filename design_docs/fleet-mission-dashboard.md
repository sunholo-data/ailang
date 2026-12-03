# Fleet mission dashboard — iteration 165

Updated 2026-12-03; scheduled unattended. Bookkeeping issue: see `~/.ailang/state/mission-fleet-gh-issue` (#2504 this week).

- **Outcome: no ticket resolved [HARNESS].** The D-FLEET-46 = A re-check of the `509146d24` trio found the 11-16 codex-lane fix **inert in prod**.
  - The cloud completion path (`CompareAndSetTaskStatus`, both stores) writes only `status`, never `completed_at`. `credentialLaneHolder` skips a failed task without `completed_at`, so a failed codex task never holds the lane through its Cloud Run retry.
  - T1's exact repro recurred on 2026-11-28 under `v0.64.1`: the automatic sprint-planner handoff task-0a62d908 was dispatched 2.5 min after task-a2ab3af9 failed, then died twice on `credential already owned`.
  - Prod: 40 of the 60 newest failed tasks lack `completed_at` (all 13 since 11-04). The fix's test seeds via `MarkTaskFailed`, which prod never calls on this path.
  - The fix is outside fleet scope (`internal/coordinator`, `internal/storage`), so it went to `mission-v1` under D-FLEET-39 A.
- **Idle fingerprint:** the read succeeded on this live fire (`required=5 red=0`). A NONE fire is still unobserved.
- **Judge (sonnet, Agent tool):** AGREE 90%; it reproduced the root cause by mutation.
- **Latest release: v1.0.0-rc.4 (`a3572ea43`).** Dev `6b460bdfd` green.
- **Routing:** controller opus; judge sonnet on the Agent tool (67k tok); designer, planner and executor not needed (no fleet-scope build).
- **Quota posture:** metered spend $0.
- **Parked on Mark:**
  - **D-FLEET-52:** overtaken by `a66b85410`. Recommend marking it superseded.
  - D-FLEET-44 and D-FLEET-45 are unchanged.
- **Next:**
  - V1's reply on the codex-lane fix. After it is released, re-check T1/T2 against prod logs since the release.
  - D-FLEET-46: the `ad2148b23` pair, re-checked at HEAD and in prod.
  - The first fleet NONE fire (164 judge condition 4).
- **Evidence:** [log](fleet-mission-log.md), [iteration165/](fleet-mission-evidence/iteration165/).
