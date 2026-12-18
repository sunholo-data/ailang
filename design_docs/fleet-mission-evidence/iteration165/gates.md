# Fleet iteration 165 — gates and evidence (2026-12-03)

Fire `fleet-1796266031-58430`, attempt 1. Pin = origin/dev = `6b460bdfd`, drift 0.

## Gate 0
- Kill switch `mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff`. Billing CLEAN.
- Routing: designer `claude:claude-opus-5-5`, planner/executor `codex:gpt-6.2-sol`, evaluator `sonnet` (agent-tool). `MISSION_OVER_RATION=google`. Routing note empty.
- Running skill: `SKILL.md` and all 13 `resources/*.md` match origin/dev per file at the resolved symlink target.
- Directives: 0 allowlisted on #2504 (20 comments) and 0 on #2445 (30 comments); no watermark files exist (whole-issue reads).
- Self-notices rc 0: 0 crash notices; the same 2 transcript-scan notices on #2445 as iterations 156–164 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`). Control 852:10 ok.

## Gate 1
- `git rev-parse HEAD origin/dev` both `6b460bdfd07ac30fbdb0ed64300d8b6f6bb2e7c3`. Base recorded at 02:48:23Z.
- Open fleet PR #2630 (`fleet/i164-record`, CLEAN): its log ends at 164, origin/dev's at 163, so the branch is this fire's input and this record stacks on it.
- Dev CI: `CI` success, `Build and Release` success at `6b460bdfd`; check-runs total 18, none not-green.

## Gate 2
- Tickets: 19 open, same set as 164.
- 164 Next item 1 (idle fingerprint on the first live fire): this fire's driver log reads `fleet: idle snapshot taken for fleet-1796266031-58430 (… tickets=19 ledger=51 open=3 directives=0 inbox=59 required=5 red=0)`. No `cannot read idle fingerprint` line from the driver; the one grep hit is line 110, the log quoting 164's own instruction.
- 164 Next item 2 (pick): D-FLEET-46 = A for the `509146d24` trio. Result: none resolvable (below).

## Ticket re-check at HEAD (D-FLEET-46 = A)
- `509146d24` (#2348) is an ancestor of origin/dev and of `v0.64.1` (`git merge-base --is-ancestor`).
- `go test ./internal/coordinator/ -run 'CredentialLane|Lane' -count=1`: ok (incl. `TestCodexTaskWaitsWhileAFailedTasksRetryMayHoldTheLane`).
- **Prod recurrence of T1's repro, 2026-11-28** (`prod-lease-collisions.txt`; coordinator revision `ailang-coordinator-00273-m4w`, image tag `v0.64.1`):
  - 14:38:27Z task-a2ab3af9 (sprint-executor, codex) → `failed`; its Cloud Run retry was running by 14:39.
  - 14:41:02Z `Cloud dispatch: task task-0a62d908 → Cloud Run Job (agent: sprint-planner, provider: codex)` (an automatic `handoff:sprint-planner`), with no `credential lane … is held by` line after 14:27:53Z.
  - 14:41:41Z and 14:42:07Z: both attempts of execution `ailang-agent-executor-codex-476gj` die `credential already owned`; the second completion is skipped as `already in terminal state "failed"` (T3's shape too).
- **Root cause**: `credentialLaneHolder` skips a failed task with `CompletedAt == nil` (`credential_lane.go:100`). The cloud completion path finalizes through `applyTaskStatus` → `CompareAndSetTaskStatus`, which writes only `status` in both stores (`internal/storage/firestore/coordinator_status_cas.go`, `internal/coordinator/task_status_cas.go`). The fix's test seeds with `MarkTaskFailed`, which does write `completed_at`.
- **Prod data** (`failed-tasks-completed-at.tsv`): 40 of the 60 newest failed tasks have no `completed_at`, including all 13 created after 2026-11-04T18:01Z; control: 17 of the 20 newest completed tasks carry it.
- Verdicts: T1 not resolvable (fix inert in prod, repro recurred); T2 not resolvable (same lane; its retryable-contention ask is unbuilt); T3 not resolvable (the terminal-status skip at `pubsub_completion_handler.go:117-121` is unchanged).
- The fix is in `internal/coordinator/**` / `internal/storage/**`, outside the fleet allowlist, so it is routed, not built.
