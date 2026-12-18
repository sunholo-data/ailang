# Fleet iteration 199 — plan: `prune:iter-state-deletes-live-plan-scratch`

Planner: opus (MISSION-ROLE planner), read-only on slot `plan-1` at origin/dev `9ed54dcaa`.
All numbers below were measured by the planner unless labelled UNVERIFIED.

## Root cause

- `tools/launchd/mission-control.sh:2577-2617` `_mc_prune_iter_state` ranks
  `$STATE_DIR/${MISSION_NAME}-iter*` dirs by the TOP-LEVEL dir mtime (`stat -f %m`), keeps the
  newest `MISSION_ITER_STATE_KEEP` (2) plus any with mtime inside `MISSION_ITER_STATE_MIN_AGE_H`
  (24 h), and `rm -rf`s the rest. Nothing lets a mission say "still in use".
- Controller's inference VERIFIED (probe `/tmp/fleet_i199/plan/mtime-probe`): reading a file,
  appending to a file in a subdir, creating a file in a subdir and `mkdir` in a subdir all left
  the top dir mtime unchanged (1767222000 before and after); only creating an entry directly in
  the top dir moved it. So a plan scratch that later fires only read, or write deep inside
  (`world-iter528/plan-scratch/...`), ages out while live.
- World plan `ailang-world/design_docs/planned/w-ui-profile-propose-and-presets-s2-sprint-plan.md`
  :112-115 and :869-877 names `$S = ~/.ailang/state/world-iter528/plan-scratch` for S2a1..S2a8;
  :1100-1105 records it gone at iteration 535. `/tmp/ailang-mission-world.log` lines 27/158/222:
  `iter-state: pruned 2|2|1 world-iter* dirs (kept 5)` on 2026-12-14.

## Decision

**(a) bounded keep-marker**, two bounds:
- Marker = regular file (not a symlink) `<iter-dir>/.mission-keep`. Its OWN mtime is the signal;
  content is free text for humans, never parsed.
- Honoured only for a dir that the existing rules would prune (not newest-$KEEP, not within 24 h),
  and only when `now - MISSION_ITER_STATE_MARK_MAX_AGE_H*3600 < marker_mtime <= now`
  (default 72 h). Future-dated markers are ignored (else `touch -t 2099…` defeats the bound).
- At most `MISSION_ITER_STATE_MARK_MAX` (default 2) such dirs per mission, ranked by MARKER mtime
  (newest refresh wins), not dir mtime — a refreshed live plan's dir is old by construction.
- Interaction with newest-$KEEP: ranking is unchanged; the marker only adds a keep reason. Kept
  set = old kept set ∪ marker-held set, so nothing previously kept can be pruned. Dirs kept by
  newest-$KEEP or 24 h never consume a marker slot (tested: cap 1 with marked newest-2 dirs still
  holds the old marked dir).
- `MARK_MAX=0` or `MARK_MAX_AGE_H=0` disables markers (falls out of the comparisons).
- Logging: one line per honoured marker (`iter-state: kept <dir> by its .mission-keep marker
  (touched N h ago, lapses after 72 h)`), one per ignored marker (lapsed / future-dated / over
  cap). Existing summary line format unchanged (`kept` now includes marker-held dirs).
- Controllers learn it from `.claude/skills/mission-control/resources/gate-3-route.md` (new
  paragraph right after the slot salvage paragraph, ~line 717) and its byte-identical mirror
  `.agents/skills/mission-control/` (enforced by `tools/launchd/sync-agents-skills.sh --check` via
  `tools/launchd/test_agents_skills_sync.sh`, in LAUNCHD_SUITES). Usage: `touch
  "$HOME/.ailang/state/${MISSION_NAME}-iter<N>/.mission-keep"` when a plan's run contract names
  the dir for later fires and at each fire that still uses it; delete it when the plan lands.

### Rejected
- **(b) parse open plans' run contracts**: cross-repo (the plan lives in ailang-world), free-prose
  `$S = …` contracts with no schema, the driver would need every mission's plan dir and an
  "open plan" definition; a parse miss deletes silently and a parse hit keeps forever (no bound).
- **(c) newest mtime anywhere in the tree**: reads never update mtime (measured above), so the
  live-but-read-only case — the one in this ticket — still prunes; and a `find` over 6 dirs ×
  280–410 MB on every fire, in the pre-controller window, is unbounded work for no gain.
- **Marker content = expiry epoch**: needs a parser and a cap anyway (else `9999999999`); mtime
  is the same information with refresh = `touch`.
- **Marker mtime folded into the dir's rank mtime**: would let a marked old dir displace a newer
  unmarked dir from newest-$KEEP (the brief's forbidden interaction) and binds refresh to 24 h.
- **Age bound alone (no count cap)**: a controller that marks every fire keeps every dir for 72 h:
  world fires every ~4 h (531..536 on 12-14 at 03:11/07:13/11:59/15:58/20:00/23:59) → ~18 dirs.

## Disk bound (measured, read-only `du -sh`)

- world-iter531..535: 278M, 280M, 278M, 410M, 395M (536: 8.2M, in progress). Each is 3–4 ×
  ~126M `git archive` copies of the world repo (`ctl-scratch/copy`, `exec-scratch/mut`,
  `judge-scratch/copy`; 101M of each is `design_docs`) plus 16–32M `run-scratch`. No Go cache in
  any current dir (the gate-3 shared-GOCACHE rule from #2635 holds).
- 337 GB / 74 dirs ≈ 4.55 GB/dir in the 2026-12-04 incident (UNVERIFIED per-dir split; derived).
- Bound with the patch: at most +MARK_MAX (2) dirs per mission over today, for ≤72 h after the
  last touch. Today: +0.8 GB worst case. Go-cache era sizing: +9.1 GB. Disk now 174 GiB free (81%).
  Only `world` has `*-iter<N>` dirs today (`ls -d ~/.ailang/state/*-iter*/`). Adequate.
- world-iter528's actual size: UNVERIFIED (gone).

## HD-2a verdict: MECHANICAL

Disk-retention hygiene in the driver's pre-controller block. It touches no routing, lane order,
quota or ration threshold, or billing guard; the two new knobs bound scratch-dir retention only.
Files are all inside fleet Authority (`tools/launchd/**`, `.claude/skills/mission-*/**`,
`.agents/skills/mission-*/**`, `changelogs/**`).

## Env knobs — convention followed exactly

`MISSION_ITER_STATE_KEEP` / `_MIN_AGE_H` exist ONLY in the driver (comment block + `${VAR:-default}`
with a `case` digit guard) and the test (grep across the repo: no `internal/config`,
`docs/docs/reference/env-vars.md`, runbook or `check-env` entry; `make/code-health.mk` file-size
gate is Go-only). The two new knobs follow that: driver comment + `${…:-72}` / `${…:-2}` + the same
`case` guard, and the skill paragraph names them.

## Files (5) — patch `/tmp/fleet_i199/plan/full.patch`

sha256 `f40bd3c8cfc09bcb01d0324394fbe1282e041c80fe3fd84036d966c433cbb0f1`
`git apply --check` from the slot root: rc 0. Applied to a fresh `git archive HEAD` copy, it
reproduces the prototype byte-for-byte (`diff -rq` empty).

| file | change |
|---|---|
| tools/launchd/mission-control.sh | +54/−5: comment, `_mc_prune_iter_rm` helper (2585), marker logic in `_mc_prune_iter_state` (2589) |
| tools/launchd/test_mission_fire_env.sh | +50: 3 scenarios, 17 arms |
| .claude/skills/mission-control/resources/gate-3-route.md | +12: keep-marker paragraph |
| .agents/skills/mission-control/resources/gate-3-route.md | +12: identical |
| changelogs/unreleased/2026-12-15-iter-state-prune-keep-marker.md | new fragment |

## Measured — suites (bash 3.2.57, `env -i … suite-env.sh`, TMPDIR=/var/folders/…)

| suite | unpatched driver | patched |
|---|---|---|
| test_mission_fire_env.sh, base tests | rc 0, 25/0 | — |
| test_mission_fire_env.sh, new tests | rc 1, 33 pass / 9 fail | rc 0, 42 pass / 0 fail |
| test_agents_skills_sync.sh (full skill trees + patched gate-3 pair) | — | rc 0, 7/0 |
| scripts/changelog_fold.sh --check (scratch) | — | rc 0, 26 fragments valid |

Arms failing on the unpatched driver: `marked m-iter300 pruned`, `held log`, `lapsed log`,
`future log`, `prune log` (scenario A); `a marked dir under the cap was pruned`, `cap log`
(default-cap scenario); `m-iter400 pruned`, `cap-1 log` (cap-1 scenario). The 8 new arms that pass
unpatched are the controls (lapsed/future/unmarked pruned, newest 2 kept, over-cap pruned, no stderr).

`/bin/bash -n`: both changed .sh files OK (base and patched). shellcheck 0.11.0, finding codes
base vs patched: mission-control.sh identical (no new code); test_mission_fire_env.sh only
SC2015 25→39 (the suite's existing `cond && ok || bad` idiom), no new code.

## Mutants (scratch copies of the patched tree; suite run per mutant) — 12/12 killed

| mutant | killed | failing arms |
|---|---|---|
| M1 ignore marker entirely | yes | 9 |
| M2 drop age bound | yes | lapsed marker kept m-iter301; lapsed log; prune log |
| M3 invert age comparison (`-lt`) | yes | 8 |
| M4 drop future-date check | yes | future marker kept m-iter303; future log; prune log |
| M5 drop count cap | yes | m-iter502 kept over default cap; cap logs; m-iter401 kept |
| M6 rank marked by dir mtime not marker mtime | yes | 7 |
| M7 bound unit minutes (`*60`) | yes | 7 |
| M8 cap off-by-one (`-lt`) | yes | a marked dir under the cap was pruned; m-iter400 pruned |
| M9 drop the held log line | yes | held log |
| M10 marked dirs bypass rank-keep (marker checked first) | yes | m-iter400 pruned; newest 2 missing |
| M11 marked dirs not counted in newest-$KEEP rank | yes | 7 |
| M12 default cap 2 → 99 | yes | m-iter502 kept over the default cap; cap log |

(First-draft tests let M12 survive and killed M2 only via a log line; the arms were restructured
so the age bound and the default cap each have an independent dir-presence arm. Results above are
for the final tests.)

## Executor — exact steps

From the exec slot root at origin/dev (`9ed54dcaa` or later):
```
shasum -a 256 /tmp/fleet_i199/plan/full.patch   # f40bd3c8cfc09bcb01d0324394fbe1282e041c80fe3fd84036d966c433cbb0f1
git apply --check /tmp/fleet_i199/plan/full.patch && git apply /tmp/fleet_i199/plan/full.patch
/bin/bash -n tools/launchd/mission-control.sh && /bin/bash -n tools/launchd/test_mission_fire_env.sh
env -i HOME="$HOME" PATH="$PATH" USER="$USER" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_mission_fire_env.sh
#   expect rc 0 AND "mission fire env: 42 passed, 0 failed". TMPDIR under /tmp makes the suite
#   print SKIP and exit 0 — a SKIP is not a pass.
env -i HOME="$HOME" PATH="$PATH" USER="$USER" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/lib/suite-env.sh tools/launchd/test_agents_skills_sync.sh   # 7/0
/bin/bash tools/launchd/sync-agents-skills.sh --check
make check-changelog
diff <(git show HEAD:tools/launchd/mission-control.sh | shellcheck -s bash -f gcc - | sed -E 's/.*\[(SC[0-9]+)\]$/\1/' | sort | uniq -c) \
     <(shellcheck -s bash -f gcc tools/launchd/mission-control.sh | sed -E 's/.*\[(SC[0-9]+)\]$/\1/' | sort | uniq -c)   # empty
```
Controller after apply: `make test-launchd-drivers` (not run by the planner) and the charter
done-gate dry-runs (healthy + degraded, `AILANG_DRIVER_PINNED=<sha>`).

## Reach and residuals

- Driver: world's plist runs this repo's driver, pin re-exec at origin/dev (controller VERIFIED),
  so the prune change reaches world's next fire after merge.
- Skill text: world has no mission-control skill of its own (no hit in ailang-world); per memory
  mission skills load from the MAIN ailang worktree, not the pin — so the paragraph reaches
  controllers only when `~/dev/sunholo-data/ailang` is updated. UNVERIFIED for this fire.
- The fix is opt-in: world's current plan must touch the marker itself. `world-iter528` is already
  gone; nothing restores it. World's later fires would mark their own re-pinned scratch
  (e.g. `world-iter535/run-scratch`), a world-side action, out of fleet scope.
- Deleting the marker on plan landing adds/removes an entry, so the dir looks fresh for 24 h more —
  harmless, bounded by the existing rule.
