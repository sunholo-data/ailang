# Fleet iteration 180 — attribute late-kill records to the current fire

Base `109f11983`. One slot, no blockers. World iteration 489 exited 1 after fast-forwarding over records committed before it started. The false late-kill notice left the bookkeeping issue without the crash comment consumed by the next fire’s Gate 0 step 6a.

## Decision

After a nonzero exit, require both a changed final `## ` heading and Git attribution to this fire. Find the last fixed-string whole-line match and blame that single working-tree line in the log’s repository. Accept an all-zero object ID or a porcelain `committer-time` at or after the existing `START_EPOCH`. Log an older commit or an attribution failure once and fall through to the existing paused and rc-fail branches, in that order. Keep the notice texts and episode handling, with a verified landed record taking precedence over pause.

At HEAD, a read-only `git blame --contents -` probe appended a duplicate of the final Fleet heading. `grep -nxF` matched lines 1349 and 1417, and blame gave line 1417 a zero SHA, but the heading-text comparison still found no change. Also, blame for line 848 attributes it to `1970f04ae` with author epoch `1796396001` and committer epoch `1796417837`, so the required committer clock can classify an older authored record as current if the fire starts between those stamps and pulls the commit. Keep the specified comparison and cutoff. V1 R7 (`design_docs/v1-mission.md:780`), where detached pin worktrees never see the controller’s record, is outside this ticket.

## Driver edit

In `tools/launchd/mission-control.sh`, add the function immediately after `_mc_exit_notice`. Five seconds uses the driver’s existing bound and termination grace for one local Git process. `-C` handles relative and absolute log paths, including a work repository distinct from the driver pin. Disable lazy fetch, text conversion and ignored revisions for this read. Apple Git 2.50.1 accepts `--no-lazy-fetch`.

```bash
_mc_record_written_this_fire() {
  local file="$1" heading="$2" start_epoch="$3" dir=. match line git_rc
  local sha source_line blamed_line span extra at iso
  if ! match=$(grep -nxF -- "$heading" "$file" 2>/dev/null | tail -1) || [ -z "$match" ]; then
    printf '%s\n' 'mission-log record attribution failed: exact heading line unavailable'
    return 1
  fi
  line=${match%%:*}
  case "$file" in */*) dir=${file%/*}; dir=${dir:-/} ;; esac
  LC_ALL=C _mc_bounded 5 git --no-lazy-fetch -C "$dir" --no-pager blame --no-textconv \
    --ignore-revs-file '' --porcelain -L "$line,$line" -- "${file##*/}" || {
    git_rc=$?
    case "$MC_BOUNDED_OUT" in
      *'not a git repository'*|*'must be run in a work tree'*)
        printf '%s\n' 'mission-log record attribution failed: log is outside a Git work tree' ;;
      *) printf 'mission-log record attribution failed: git blame failed (rc=%s)\n' "$git_rc" ;;
    esac
    return 1 # record blame unavailable
  }
  if ! read -r sha source_line blamed_line span extra <<< "$MC_BOUNDED_OUT" ||
     ! [[ $sha =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ && $source_line =~ ^[0-9]+$ ]] ||
     [ "$blamed_line" != "$line" ] || [ "$span" != 1 ] || [ -n "$extra" ] ||
     [ "${MC_BOUNDED_OUT##*$'\n'}" != $'\t'"$heading" ]; then
    printf '%s\n' 'mission-log record attribution failed: invalid blame header or heading'
    return 1
  fi
  if ! at=$(printf '%s\n' "$MC_BOUNDED_OUT" | awk '
    $1 == "committer-time" { n++; if (NF == 2 && $2 ~ /^[0-9]+$/) stamp=$2 }
    END { if (n != 1 || stamp == "") exit 1; print stamp }
  '); then
    printf '%s\n' 'mission-log record attribution failed: missing or invalid committer-time'
    return 1
  fi
  if [[ $sha =~ ^0+$ ]]; then return 0; fi # uncommitted record
  if [ "$at" -ge "$start_epoch" ] 2>/dev/null; then return 0; fi # record age cutoff
  if ! [ "$at" -lt "$start_epoch" ] 2>/dev/null ||
     ! iso=$(date -ur "$at" '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null); then
    printf '%s\n' 'mission-log record attribution failed: unusable epoch'
    return 1
  fi
  printf 'last mission-log heading changed during the run but was committed before this fire started (%s at %s) — pulled from existing history\n' "${sha:0:7}" "$iso"
  return 1
}
```

Append these two comment lines to the iter-145 comment just above `MISSION_LOG_FILE` and `pre_last_record` (~2832). Keep both assignments. Read `START_EPOCH` from the existing line 58 assignment at the call site below.

```bash
# driver:late-kill-misreads-ff-pulled-record-as-landed: a fast-forward can change
# the last heading by importing an earlier fire's record, so attribute the line before reporting a late kill.
```

In the `FINAL RC NOTICE` markers, replace the opening through the two landed-branch comment lines with the following. Preserve the landed log and notice, then the existing `elif`, `else`, episode logic and exit.

```bash
if [ "$RC" -ne 0 ]; then
  post_last_record=$(grep '^## ' "$MISSION_LOG_FILE" 2>/dev/null | tail -1)
  record_landed=0
  if [ -n "$post_last_record" ] && [ "$post_last_record" != "$pre_last_record" ]; then
    if record_reason=$(_mc_record_written_this_fire "$MISSION_LOG_FILE" "$post_last_record" "$START_EPOCH"); then
      record_landed=1
    else
      log "$record_reason"
    fi
  fi
  if [ "$record_landed" -eq 1 ]; then
```

## Notice and capacity fixtures

- Append `awk '/^_mc_record_written_this_fire\(\) \{/,/^\}$/' "$DRV"` to `exit_helper.sh` via `>>` in `test_driver_notify.sh`, and source it as before. Keep E0’s `_mc_exit_notice` check by grepping its definition since the file will now hold two helpers. Keep marker extraction and the existing notifier stubs. Inside `run_exit`, extend argument 4 (`0`/`1`) to also accept `pulled`, `current`, `uncommitted`, `outside`, `literal`, and `unchanged`. Set `START_EPOCH=1796609319` in the child. Keep mode `0`’s empty-heading behavior. Mode `1` uses the `uncommitted` setup and retains the original record text. Keep E2’s timeout and warning assertions and E7b’s store/reason checks, adding a late-kill label check inside their existing assertions. E5 keeps its exact notice assertions.
- For each record mode, create `git init --template= "$sd/repo"` in its existing disposable state dir. Use a fixture HOME and TMPDIR, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, and `GIT_CEILING_DIRECTORIES="$sd"` after clearing inherited `GIT_*` (`for git_var in "${!GIT_@}"; do unset "$git_var"; done`). Commit with per-command fixture identity, `commit.gpgsign=false`, a fixture `core.hooksPath` and both Git dates set to `@<epoch> +0000`. In the child `cd "$sd/repo"`, use `MISSION_LOG_FILE=mission-log.md` and `LOG="$sd/driver.log"`. Track an initial log with a heading at `START_EPOCH - 2`, then obtain `pre_last_record` with the driver’s heading selection before the mode-specific worktree change. Setup failures exit 90 and fail the named arm. In `outside`, use the sibling `$sd/outside/mission-log.md` with the same initial heading and snapshot before appending, and keep the Git fixture in `$sd/repo` as a control.
- Add one `ok` or `bad` per case after E9. For crash cases run `RC=1`, `MC_PAUSED=0` with a fresh marker path. Check exactly one stub inbox `Mission iteration FAILED (rc=1)` and one bookkeeping issue `FAILED to complete` comment, `EX_RC=1`, marker contents `1`, and zero late-kill notices. For landed cases use `RC=143` with the marker preseeded to `1`. Check exactly one inbox `killed post-record` and one issue `after landing its record` comment, `EX_RC=143`, no marker, and zero FAILED notices.

| Arm | Work after snapshot and extra observations |
|---|---|
| RA-a pulled | Before the snapshot, make the incoming heading commit at `START_EPOCH - 1`, save its SHA, and detach at the base SHA. After the snapshot, `git merge --ff-only "$incoming"` within the fixture. Crash plus one `pulled from existing history` log line with incoming SHA7 and UTC stamp, preceding the FAILED sends. |
| RA-b current | Append a different heading and commit with `GIT_COMMITTER_DATE` equal to `START_EPOCH`. Landed, including equality at the cutoff. |
| RA-c uncommitted | Append a different heading to the tracked log in the worktree and leave it uncommitted. Landed. |
| RA-d outside | Append a different heading to the sibling non-Git log. Crash plus exactly one `mission-log record attribution failed: log is outside a Git work tree` before FAILED. |
| RA-e literal | Use a quoted heredoc with a heading containing `` `touch backtick-ran` ``, `$(touch dollar-ran)`, `*`, `[`, quotes and Unicode. Include the same heading above the initial final heading, then append it again and commit at `START_EPOCH + 1`. Landed, which distinguishes the last occurrence from the old copy, and both sentinel paths absent. |
| RA-f unchanged | Leave the tracked heading equal to the snapshot. Crash, with zero attribution or pulled diagnostics. |

In `test_controller_capacity.sh`, append the same awk extract to `$X/fns.sh` and guard its presence next to `_mc_exit_notice`. Keep the `landed-record-precedence` case and fake pi’s `$MC_LAB/landed` append exactly where they are. In `runcase`, after preparing `$LAB/mission-log.md` and before sourcing `$X/vars.sh`, initialize Git **at `$LAB`** only when `$LAB/landed` exists, seed `# Mission log` and commit the absolute-path log’s starting contents with the fixture config isolation above. The lab already uses a synthetic HOME and sets `START_EPOCH`. Use a `$LAB/tmp` TMPDIR for the case. Keep fake pi’s appended heading uncommitted and preserve all four existing assertions.

## Mutations and gates

Use the existing `MC_NOTIFY_DRIVER` scratch override. The notice suite has no mutation mode. In Bash from the repo root, use a fresh `q=$(mktemp -d "${TMPDIR:-/tmp}/iter180-gates.XXXXXX")` and point `driver` at `tools/launchd/mission-control.sh`. Generate each mutant independently with BSD `sed`.

```bash
sed '/^    if record_reason=.*_mc_record_written_this_fire .*; then$/s/.*/    if :; then/' "$driver" > "$q/m1"
sed '/# record age cutoff$/s/ -ge / -lt /' "$driver" > "$q/m2"
sed '/# record blame unavailable$/s/return 1/return 0/' "$driver" > "$q/m3"
sed '/# uncommitted record$/s/return 0/return 1/' "$driver" > "$q/m4"
```

- For each mutant, `cmp -s "$driver" "$q/$m"` must return 1, `diff -U0 "$driver" "$q/$m"` must show exactly one replaced line, and `/bin/bash -n "$q/$m"` must return 0. All four substitutions were confirmed to change one line in the in-memory draft driver. `MC_NOTIFY_DRIVER="$q/$m" /bin/bash tools/launchd/test_driver_notify.sh` must exit 1 with `FAIL: RA-a` for m1, `FAIL: RA-a` and `FAIL: RA-b` for m2, `FAIL: RA-d` for m3, and `FAIL: RA-c` for m4. Require the named behavior failure after successful extraction and setup.
- `/bin/bash tools/launchd/test_driver_notify.sh` returns 0 and prints `==== 121 passed, 0 failed ====` (115 + six). `/bin/bash tools/launchd/test_controller_capacity.sh` returns 0 with `21 cases passed, fail=0`. Both are already in `LAUNCHD_SUITES` in `make/test.mk`.
- Run the following syntax and ShellCheck comparison in Bash from the repo root. Expected syntax rc 0 for each file and an empty `comm` result for each. Compare the diagnostic multiset without line numbers so insertion shifts are ignored. The supplied baseline had 26 driver findings and 23 notice-suite findings.

```bash
for f in tools/launchd/{mission-control,test_driver_notify,test_controller_capacity}.sh; do
  /bin/bash -n "$f" || exit 1
  git show "109f11983:$f" > "$q/base-${f##*/}" || exit 1
  for side in base after; do
    input="$f"; [ "$side" = after ] || input="$q/base-${f##*/}"
    rc=0; shellcheck -x -f json "$input" > "$q/$side.json" || rc=$?
    [ "$rc" -le 1 ] || exit "$rc"
    jq -r '.[] | [.level,.code,.message] | @tsv' "$q/$side.json" > "$q/$side.raw" || exit 1
    LC_ALL=C sort "$q/$side.raw" > "$q/$side.sorted" || exit 1
  done
  LC_ALL=C comm -13 "$q/base.sorted" "$q/after.sorted" > "$q/new" || exit 1
  if [ -s "$q/new" ]; then cat "$q/new"; exit 1; fi
done
```

- `make check-changelog` returns 0. A permission or socket denial is **UNINFORMATIVE UNDER SANDBOX**. Keep runtime output and mutations in disposable fixtures.
- Controller only, outside sandbox: `make test-launchd-drivers` returns 0. For healthy and degraded dry-runs, copy the candidate driver and its `tools/launchd/lib` into a disposable tree and redirect both `LOG=` assignments in the copy to `LOG="$TMPDIR/driver.log"` before running. Invoke `/bin/bash "$lab/tools/launchd/mission-control.sh"` via `env -i` with fixture HOME and TMPDIR, `PATH="$lab/bin:/usr/bin:/bin"`, `MISSION_DRY_RUN=1`, `AILANG_DRIVER_PINNED=worktree-test`, and `MISSION_WORKDIR` set to the disposable checkout. Set all four role model pins to `pi:probe-ok`. In the degraded run set `MISSION_PLANNER_MODEL=pi:probe-fail` and `MISSION_PLANNER_CHAIN_REMAINING=pi:probe-ok`, which is what the Pi loop reads after a failure. Stub `ailang mission quota --over` to exit 0 with empty output and `pi` to succeed for `--model probe-ok` and fail for `--model probe-fail`. Expect rc 0 with `DRY RUN ok`, `lanes=ok` or `lanes=DEGRADED(1)` with the planner handoff, respectively. All acceptance evidence comes from fixture output, state and stub traces. No writes to real checkouts, live mission logs, or operator state.

## Prose and release note

`rg -ni -L --hidden --no-ignore -g '!.git' 'late[ -]kill|post-record|pre_last_record' docs .claude/skills/mission-control .agents/skills/mission-control` found zero hits in all three roots. Keep each root as-is. The R7 charter entry is historical and outside those roots.

Create `changelogs/unreleased/2026-12-07-late-kill-ff-pulled-record.md` using the fragment README format.

```markdown
### Fixed — Mission crash notices after a fast-forward (2026-12-07)

The mission driver now checks Git blame for a changed final log heading before reporting a late kill. Pulling an older record during a failed fire preserves the crash notice used by the next fire’s bookkeeping check.

This fixes driver:late-kill-misreads-ff-pulled-record-as-landed.
```
