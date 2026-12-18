# Iteration 178 — independent judge (sonnet, Agent tool, judge slot at `5179f651a`)

Spawned foreground with `MISSION-ROLE: evaluator`, `model=sonnet`; 78,271 tok, 10 tool calls, 678 s.
The directive gave the ticket, the change, the plan path and six questions; it did not carry the
controller's own gate results or candidate findings. Report verbatim below.

---

Iteration 178 passes: the ticket's scenario is fixed, every prior property I checked is preserved, and all gates are green. Score 91/100.

## Score breakdown
| Criterion | Pts | Notes |
|---|---|---|
| Correctness of the fix | 28/30 | Reproduced end to end. The empty-inbox case (inbox 1 acknowledged, then 0) has no dedicated test arm. |
| Preservation and failure semantics | 20/20 | Details in the failure table below. |
| Consumers | 10/10 | No consumer breaks. |
| Test non-vacuity | 18/20 | Suite mutants 39/39 killed. Of my 10 hand mutations, 9 were killed. One survivor is an equivalent mutant. |
| Gates | 10/10 | All green. |
| Scope and prose | 5/10 | Scope is clean and the prose is accurate, so the only deduction is the 1 point for the format edge case in finding 2. The rest of the missing points are the two NON-BLOCKING items. |

## 1. Correctness (own repro)
I ran a scratch copy of the test with extra arms appended, against the stub fixtures. The scratch file was deleted afterwards.
- **Ticket scenario:** snapshot with `msg-only` unread, controller acknowledges it, mail goes to `null`, `--record` runs.
  - The recorded hash `2c2c54b1…` equals the next bare read (`live`).
  - It differs from the snapshot hash `68e97f91…`.
  - The record's `inbox=` field is 0.
  - So the next fire sees a matching fingerprint and no longer re-wakes.
- **Acknowledge plus arrival:** snapshot with a and b unread, a acknowledged, c arrives. The record hash differs from the live hash, so the next fire still wakes.
- **Mid-fire change:** the existing arm (a commit to the product plus a push to main during the fire) still promotes the snapshot hash and not the live one.
- **Wrong fire:** a record under another fire id returns rc 1, keeps the pending file and writes no record.
- **Preserved properties:**
  - The bare-read hash goes through the same sort and hash; `hash_rows` is a refactor of the old inline hash.
  - The store pin, now inside `read_inbox`, is killed by the `store-pin` mutant.
  - The `--limit` check is kept and is killed by the `limit` mutant.
  - The fleet path is unchanged: the fleet pinned-project override sits inside `read_inbox`, and `test_mission_fleet_idle.sh` passes.

## 2. Consumers
I grepped the repo for the pending and record files.
- **Pending file:** its only readers are the helper's `--record` and the test files. The driver (`tools/launchd/mission-control.sh` lines 2535 to 2540) only does `rm -f` and an existence check, and takes the log line from the `--snapshot` stdout via `tail -1`. The multi-line file breaks nothing.
- **Record file:** it stays a single line, so the driver's `at=` expiry parse is unaffected.
- **Test edits:** the three edits in `test_mission_fleet_idle.sh` only change how it reads the pending file (`head -1`). The one assertion change is that fleet `--record` now makes exactly one `ailang` read where it made none before. That is the intended new behaviour.

## 3. Failure handling in `--record`
| Path | Behaviour | Silent? |
|---|---|---|
| Inbox read fails | stderr warning, promotes line 1 unchanged, rc 0. Test arm `command`. | No. The warning is asserted. |
| Invalid JSON | Same, with an "inbox JSON unparseable" warning. Test arm `json`. | No. |
| Limit hit | Same, with "inbox list hit --limit 1000". Test arm `limit`. | No. |
| Legacy single-line pending | stderr warning, promotes line 1 unchanged. | No. |
| Corrupted rows | `die` (rc≠0). No stdout, no record written, pending kept. | No. |
| Missing pending | `die` (pre-existing). | No. |
| Wrong fire | `die`; pending kept. | No. |

The promote-unchanged fallbacks keep the old behaviour, so the next fire at worst re-wakes. None of them writes a record that was not either the verified snapshot or the filtered rows.

## 4. Mutations
Production hunks that change behaviour: `read_inbox` extraction, `hash_rows`, the row storage in `--snapshot`, the `--record` row verification and filter, and the summary rewrite. `--mutations` printed 39 `MUTATION ... KILLED` lines and ended rc=0 (the file contains no survivors). The 5 new mutants were killed:

| Suite mutant | Failing test |
|---|---|
| promote-unchanged | acknowledged inbox ID kept record awake |
| inbox-union | record absorbed a mid-fire inbox arrival |
| drop-non-inbox | record recomputed instead of promoting the snapshot |
| keep-inbox-count | record inbox count did not match kept rows |
| skip-row-check | corrupt snapshot rows were accepted |

My own hand mutations, restored afterwards:

| Hand mutation | Failing test |
|---|---|
| Snapshot writes no rows | snapshot rows empty |
| Silence the read-failure warning | command fallback warning |
| Digest mismatch made non-fatal | corrupt snapshot rows were accepted |
| Limit check removed (record path) | failed read accepted rc=0 |
| Drop `fire=`/`at=` from the record | record timestamp |
| Drop every inbox row | acknowledged inbox ID kept record awake |
| Replace `FILENAME==ARGV[1]` with `NR==FNR` (breaks the empty unread file) | record recomputed instead of promoting the snapshot |
| Remove the sort of kept rows | none, rc 0; equivalent mutant, because the awk filter preserves the already-sorted order |
| Legacy rowless pending made fatal | legacy record |
| Read failure made fatal | command fallback |

Worktree after restore: `git status --porcelain` is empty and `git diff --quiet` is clean.

## 5. Gates (all run outside any sandbox)
| Command | rc | Result |
|---|---|---|
| `test_mission_idle_fingerprint.sh` | 0 | all PASS |
| `test_mission_idle_fingerprint.sh --mutations` | 0 | 39 KILLED, 0 survivors |
| `test_mission_fleet_idle.sh` | 0 | all PASS |
| `shellcheck -x -s bash` on the helper and the idle-fingerprint test | 0 | clean |
| `shellcheck -x -s bash` on `test_mission_fleet_idle.sh` | not read | 15 findings at HEAD and 15 at base, so no change |
| `make check-changelog` | 0 | 37 fragments valid |

## 6. Scope and prose
- **Scope:** the diff touches only `tools/launchd/**`, `.claude/skills/mission-control/**`, `.agents/skills/mission-control/**` and `changelogs/unreleased/`. Nothing is outside the allowed paths.
- **Mirrors:** the two `gate-5-retro.md` copies are identical (`diff` reports no difference).
- **Prose:** the `gate-5-retro.md` paragraph matches the code.

## Findings
1. NON-BLOCKING: no dedicated test arm for the ticket's exact shape (inbox goes to empty at record time). It is covered indirectly: the mid-fire arm runs with an empty inbox, and my `NR==FNR` mutant was killed by it. My own repro above confirms the behaviour. A one-line explicit arm would make the coverage direct.
2. NON-BLOCKING: the plan documents that an inbox ID containing an embedded newline can alias another ID. The CLI generates single-line IDs, so this is theoretical. The plan accepts it.
3. NON-BLOCKING: the "sort kept rows" step is an equivalent mutant, so it is harmless but redundant. It is a safety net if the saved rows were ever unsorted.

No BLOCKING findings.

EVALUATION_VERDICT: PASS 91
