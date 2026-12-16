# Fleet i199 — independent judge (opus, MISSION-ROLE evaluator)

Change under review: `622e105b5` (parent `9ed54dcaa` = origin/dev), judge slot
`/Users/voightkampff/.ailang-slots/ailang/fleet/judge-1`. Ticket `prune:iter-state-deletes-live-plan-scratch`.
Scratch for all drills: `$HOME/.ailang/state/tmp-fleet-i199-judge/` (not under /tmp).

## Verdict: PASS, score 92/100. 0 BLOCKING, 8 NON-BLOCKING.

| Category | Pts | Score | Basis |
|---|---|---|---|
| Tests pass | 20 | 20 | fire-env suite 42/0 under /bin/bash 3.2.57, no SKIP; skills-sync suite 7/0; check-changelog 0 |
| Lint clean | 10 | 10 | `bash -n` both files rc 0; shellcheck code multiset base vs patched identical; 0 findings in 2577-2666 |
| Acceptance (ticket) | 30 | 28 | replay: old deletes world-iter528, new keeps it with a marker; unmarked input byte-identical. -2: opt-in (a controller must touch), lost iter528 not recoverable, skill reach rides the main checkout |
| Code quality | 15 | 12 | bounds hold under fuzz; -3 for untested safety claims (symlink/dir marker, env fallbacks, stderr on no-marker path) and the octal knob abort it extends |
| Documentation | 15 | 13 | changelog format and facts correct (17 arms, 42 total); skill text usable; -2 for imprecise "modified" wording and implicit over-cap/pause consequences |
| Design fidelity | 10 | 9 | implements exactly the ticket's first ask; plan's stated decision matches code |
| **Total** | 100 | **92** | |

Conditional categories: not triggered (no language-core paths; not a perf sprint).

## 1. Ticket failure mode: is it actually fixed?

APFS probe (`~/.ailang/state/tmp-fleet-i199-judge/mtime`, `diskutil` → APFS). Top-level dir mtime after each op:
read deep file, append deep file, create file in subdir, mkdir in subdir, **append to a direct child**,
**touch an existing direct child**, **re-touch an existing `.mission-keep`** → all unchanged (1767222000).
Creating `.mission-keep`, renaming a direct child, removing the marker → mtime moved.
So the ticket's inference holds, and is if anything understated: only add/remove/rename of a direct entry
counts. A re-touched marker does not refresh the dir's own 24 h rule; the marker's own mtime is the
only signal, which is what the code reads.

Ticket replay (`diff/replay.sh`: world-iter528..536 at 4 h spacing, plan-scratch read-only after 528,
marker touched once at plan write):
- old fn, no marker: 528/529/530 pruned. old fn, marker: 528 still pruned (the bug).
- new fn, no marker: identical to old (same set, same log line).
- new fn, marker: `iter-state: kept world-iter528 by its .mission-keep marker (touched 32 h ago, lapses after 72 h)`, 528 kept.

The fix is opt-in. It covers the ticket only if the controller touches the marker; the skill tells it when.

## 2. Safety against the 337 GB regression

Differential fuzz (`diff/harness.sh`, old fn from HEAD~1 vs new fn from HEAD, both under
`/bin/bash` 3.2 `set -uo pipefail`, random 1-9 dirs, random dir ages straddling 24 h, KEEP 0-3, MARK_MAX 0-3):
- unmarked inputs: 80 trials, 0 differences in surviving set, log, or stderr.
- marked inputs (fresh / lapsed / future / symlink marker / directory marker / none): 120 trials, 0 violations of
  (a) old-kept ⊆ new-kept, (b) |new − old| ≤ MARK_MAX, (c) every extra dir has a fresh regular-file marker.
- Positive control: with the cap removed (`-le 999`), the same harness flagged `extra>cap` in 2/25 trials, so it can see a violation.

By construction the marker branch is reached only for dirs the old code deleted. It can only ADD keeps,
and those adds are capped. Env values (`diff/edge.sh`, 7 dirs, 4 fresh markers):
- MARK_MAX empty / `abc` / `-1` → 2. `0` → markers off. `999…9` (overflow) → `[: integer expression expected` on stderr, all marked dirs pruned (fails closed).
- MARK_MAX_AGE_H empty / `x7` → 72. `0` → off. `99999999999999999999` wraps → all ignored (fails closed). `2562047788015216` → held, still capped at 2.
- MARK_MAX_AGE_H=`08` → `value too great for base`; the whole prune call aborts and **nothing is pruned that fire**.
  This class is pre-existing: old code with MIN_AGE_H=`08` does the same. No live config sets any of these knobs
  (`grep ~/.config/ailang ~/Library/LaunchAgents`: none). NB-1.
- Symlinked marker / directory marker: rejected, dir pruned (fuzz). Symlinked iter dir: skipped by the pre-existing `! -L`.
- Clock skew: a future marker is ignored and its dir pruned. Pre-change code would have pruned it too, so skew can
  only lose the feature, never delete more than before.
- Many marked dirs: the cap holds (fuzz, up to 9). Worst case is +MARK_MAX dirs per mission for ≤72 h after the last touch.

## 3. bash 3.2 / stat / log wording

Suite and all drills ran under /bin/bash 3.2.57. The empty `marked` array is guarded. I checked that the guard
matters: unguarded, bash 3.2 `set -u` prints `marked[@]: unbound variable` (J13). BSD `stat -f %m` works.
The GNU fallback (`stat -f '%m' x || stat -c '%Y' x`) cannot work on GNU coreutils: there `-f` is file-system
mode, so it prints fs text plus a non-zero rc, and the outputs concatenate into a non-digit, which becomes mm=0.
Reasoned, not measured (no gstat on the rig). The same pattern pre-exists for the dir mtime (→ now, nothing pruned),
the driver is launchd/macOS-only, and CI runs macos-latest. NB-5.
Log lines are clear. Small grammar nit: "over the cap of 1 marked dirs".

## 4. Tests and mutants

`env -i HOME PATH USER TMPDIR=$HOME/.ailang/state/tmp-fleet-i199-judge/runs /bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mission_fire_env.sh`
→ rc 0, `mission fire env: 42 passed, 0 failed` (no SKIP).

Judge-designed mutants (sed on copies of the patched driver, run via `MISSION_CONTROL_UNDER_TEST`, same env -i form, 5 parallel, 94 s):

| id | mutant | killed | failing arms / note |
|---|---|---|---|
| J01 | future check `-gt now` → `-ge now` | no | equivalent at 1 s resolution; harmless |
| J02 | drop `! -L` (symlink marker honoured) | **no** | regular-file claim untested; still capped. NB-2 |
| J03 | `-f` → `-e` (dir/symlink marker honoured) | **no** | same as J02 |
| J04 | age bound uses min_age_h | yes | 5 (m-iter300 pruned, held log, …) |
| J05 | marked ranked oldest-marker first | yes | 6 |
| J06 | non-numeric/empty cap falls back to 99 | **no** | env fallback untested; a typo'd env would silently uncap. NB-2 |
| J07 | non-numeric/empty age falls back to 100000 h | **no** | as J06 |
| J08 | default cap 2 → 3 | yes | m-iter502 kept; cap log |
| J09 | default age 72 → 96 | yes | 4 |
| J10 | over-cap marked dirs not deleted | yes | m-iter502 kept; m-iter401 kept |
| J11 | over-cap deletes not counted in summary | no | cosmetic (summary count) |
| J12 | `idx` not reset before marked loop | yes | 5 |
| J13 | drop `${#marked[@]} -gt 0` guard | **no** | bash 3.2 prints `unbound variable` on every no-marker fire. No arm checks stderr on the no-marker prune scenario. NB-2 |
| J14 | helper drops `chmod -R u+w` | yes | m-iter100 remained; prune log |
| J15 | marker filename typo | yes | 9 |
| J16 | future-dated marker keeps dir | yes | 3 |
| J17 | marker age read from the DIR mtime | yes | 10 |
| J18 | age boundary `-gt` → `-ge` | no | equivalent at 1 s resolution |
| J19 | marked keeps not counted in `kept` | yes | prune log |

11/19 killed. Of the 8 survivors, J01/J18/J11 are equivalent or cosmetic. J02/J03/J06/J07/J13 are real but low-impact
test gaps. In every one of them the cap or the fail-closed direction still bounds disk. The core safety properties
are all pinned: age bound, cap, ranking, future rejection, the superset relation, and over-cap deletion.
The planner's 12 and the executor's 5 mutants were all killed, and none of them overlapped J02/J03/J06/J07/J13.

## 5. Policy class / Authority

MECHANICAL: disk-retention hygiene in the pre-controller block. It touches no routing, lane order, quota or ration
threshold (rations here are model-spend rations), or billing guard, and nothing in `.pi/extensions/**`. The five files
are all in the Authority allowlist: `tools/launchd/**`, `.claude/skills/mission-*/**`,
`.agents/skills/mission-*/**`, `changelogs/**`.
Done-gate note: the driver's dry-run exit (`mission-control.sh:2186`) is before the prune block (2538+), so the
charter's dry-runs prove the driver still starts but do NOT exercise the new code. The suite and these drills are the evidence. NB-8.

## 6. Skill text (both gate-3-route.md copies)

`cmp` rc 0; `sync-agents-skills.sh --check` rc 0; `test_agents_skills_sync.sh` 7/0. Accurate on: path
(`STATE_DIR` is hardcoded `$HOME/.ailang/state` at :83, and `MISSION_NAME` is exported at :76), newest-2 + 24 h,
what to touch, when (at plan write and at each fire that uses it), 72 h from the last touch, cap 2 newest-marker-first,
future marker ignored, delete when the plan lands, log lines. Gaps (NB-3):
(a) "reading it, or writing deep inside it, does not count" understates it: rewriting or appending to a file
DIRECTLY in the dir also does not count (probe). A controller that rewrites `<dir>/plan.md` each fire may
think it is safe.
(b) It never states that a dir over the cap, or with a lapsed or future marker, is **deleted**, nor that the prune runs
at fire start, before the controller can re-touch. So a mission paused or quota-stalled for more than 72 h loses
the dir on its first fire back.
(c) Reach: the skill loads from the main checkout, not the pin (residual already noted by the planner, outside this diff).

## 7. Changelog

`changelogs/unreleased/2026-12-15-iter-state-prune-keep-marker.md`: correctly named, opens with `### Fixed — … (2026-12-15)`,
no `#`/`##` headings. `make check-changelog` rc 0 (26 fragments valid). Claims checked: "17 new arms" (9+3+5) is correct,
42 total = 25 + 17 is correct, and the default values are correct.

## NON-BLOCKING findings

- NB-1: `MISSION_ITER_STATE_MARK_MAX_AGE_H` with a leading-zero 8/9 (`08`) aborts the whole prune (octal error), so nothing is pruned on that fire. Pre-existing class (same with MIN_AGE_H=`08`); the patch adds a third knob to it. A `10#` or a `case 0*` guard would close all three.
- NB-2: test gaps found by survivors J02/J03 (symlink and directory marker rejection), J06/J07 (non-numeric/empty env fallbacks) and J13 (no stderr assertion on the no-marker prune path, where an unguarded array expansion would spam stderr every fire).
- NB-3: skill text understates what does not count as "modified" (direct-child writes too). It leaves implicit that over-cap, lapsed and future-marked dirs are deleted, and that a pause of more than 72 h loses the dir.
- NB-4: the test's `ago()` + `touch -t` use local time, so the 71 h/73 h arms can flake within about an hour of a DST transition. A UTC `touch -d …Z` would avoid it.
- NB-5: the GNU `stat` fallback is non-functional (`stat -f` is fs mode on GNU). Pre-existing pattern; macOS-only driver.
- NB-6: J11: over-cap deletions are counted, but no arm pins the summary count in the over-cap scenarios.
- NB-7: log grammar "over the cap of 1 marked dirs".
- NB-8: the done-gate dry-runs cannot exercise the prune (it sits after the dry-run exit). The controller should not cite the dry-runs as evidence for this hunk.

## Commands run (rc · summary)

- `git diff HEAD~1 HEAD --stat` · 0 · 5 files, +147/−5
- fire-env suite, env -i, TMPDIR=$HOME/.ailang/state/tmp-fleet-i199-judge/runs, /bin/bash 3.2.57 · 0 · `mission fire env: 42 passed, 0 failed`
- APFS mtime probe · 0 · only direct-entry add/remove/rename moves the top mtime
- `diff/harness.sh unmarked 80` · 0 · `unmarked: 80 trials, 0 failures` (first attempt was void: my harness had a path bug, fixed and re-run)
- `diff/harness.sh marked 120` · 0 · `marked: 120 trials, 0 failures`
- harness positive control (cap mutant, 25 trials) · 0 · 2 `cap=` violations detected
- `diff/edge.sh` × 12 env values (new) + 2 (old fn) · 0 · table in §2
- `diff/replay.sh` old/new × mark 0/1 · 0 · §1
- 19 judge mutants via `MISSION_CONTROL_UNDER_TEST` · per table · 11 killed / 8 survived
- `cmp` gate-3-route.md pair · 0 · identical
- `sync-agents-skills.sh --check` · 0 · in sync
- `test_agents_skills_sync.sh` (env -i) · 0 · `7 passed, 0 failed`
- `make check-changelog` · 0 · `26 changelog fragment(s) valid`
- `/bin/bash -n` mission-control.sh, test_mission_fire_env.sh · 0, 0
- shellcheck code-multiset diff base vs patched · 0 · empty
- bash 3.2 empty-array probe under set -u · 0 · `marked[@]: unbound variable` (guard is load-bearing)
- `grep test-launchd-drivers .github/workflows/ci.yml` · runs-on macos-latest
- judge slot `git status --porcelain` at end · empty

EVALUATION_SCORE: 92/100
EVALUATION_ROUND: 1
FEEDBACK_SUMMARY: pass; non-blocking test gaps (symlink/env-fallback/no-marker stderr) and skill-text precision
EVALUATION_VERDICT: PASS score=92
