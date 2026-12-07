VERDICT: PASS 82/100  (fix 32/35, direction+exit-path 18/20, mutation non-vacuity 15/25, isolation+bash3.2 14/15, changelog 3/5)

## Q1 Fix correctness
- Mechanism: on rc!=0 and heading != pre-snapshot, `git blame --porcelain -L n,n` on the LAST exact occurrence of the heading; "landed" only if committer-time >= START_EPOCH (or all-zero sha = uncommitted). ff-pulled older record: blame resolves to the commit that introduced the line (the branch commit for a merge-commit PR, not the merge commit), whose committer-time precedes the fire -> crash notice. Ticket evidence: world 488's PR merge 0f202d05 is dated 00:37:09 +0100, the fire-489 slot-verdict is 00:57; the introducing commit is older still. Fix covers that.
- True late kill: local commit during fire (time >= start, even same second: RA-b commits exactly at START_EPOCH), uncommitted record (zero sha), PR squash/merge during fire (committer time = merge time, or the branch commit made during the fire) -> landed. Rebase/cherry-pick/amend rewrite committer-time, so those also read as now. Detached pin worktree whose log never changes: pre==post, attribution never called (RA-f).
- Cost (false crash notice, safe direction): record committed during fire, then a later ff-pull imports another older record on top (last heading is then the older one); record committed with a back-dated GIT_COMMITTER_DATE or on a clock-skewed box; blame/timeout failure. All err to the crash notice.
- Residual: grep -nxF picks the last line textually equal to the heading, which is not necessarily a `## ` line (a code-fenced duplicate later in the file). Negligible.

## Q2 Failure direction
Every attribution failure path in the helper returns 1 (not landed) and logs the reason; the caller defaults record_landed=0. I found no path where an attribution problem yields "landed". Sole fail-open-by-design case: zero sha (uncommitted line), which is genuinely written in this checkout (blame stamps it "now").
NOTE the helper's non-landed return-1 paths for malformed blame (410), missing heading (391) and bad committer-time (417) are NOT covered by tests (see mutants), so the direction is right by reading but unprotected.

## Q3 Exit-path safety
Bounded (`_mc_bounded 5`, M14 shows rc=124 -> "git blame failed", crash notice, E2 bound still holds); local git only, no network (--no-lazy-fetch, --no-pager, --ignore-revs-file ''); heading never evaluated (grep -F, here-string, [ != ] against literal; RA-e covers backtick/$()). Bash 3.2: suites pass under /bin/bash 3.2.57; `${!GIT_@}`, `[[ =~ ]]`, `<<<` are all 3.2-safe; no declare -A/mapfile/${v,,}. No new env vars. `date -ur` is BSD-only, but on GNU it only degrades to return 1 on the non-landed path (still crash notice).

## Q4 Suites (my worktree, /bin/bash)
- test_controller_capacity.sh: rc=0, "controller-capacity: 21 cases passed, fail=0"
- test_driver_notify.sh: rc=0, "==== 121 passed, 0 failed ====" (3:49)

## Mutation table (copies of tools/ in /tmp/fleet_i180/mut.*, full test_driver_notify.sh each)
| id | line | change | result |
| M01 | 3064 | attribution call -> `$(:)` (always landed) | KILLED: FAIL RA-a, RA-d (119/121) |
| M02 | 420 | -ge -> -lt (inverted time compare) | KILLED: RA-a, RA-b, RA-e |
| M03a | 410 | invalid-blame-header `return 1`->0 | SURVIVED |
| M03b | 403 | blame-failure `return 1`->0 | KILLED: RA-d |
| M03c | 391 | heading-unavailable `return 1`->0 | SURVIVED |
| M03d | 427 | final non-landed `return 1`->0 | KILLED: RA-a |
| M03e | 417 | bad committer-time `return 1`->0 | SURVIVED |
| M04 | 419 | zero-sha check never matches | SURVIVED (essentially equivalent: uncommitted lines get committer-time = now >= start) |
| M05 | 389 | tail -1 -> head -1 | KILLED: RA-e (literal heading, wrong occurrence) |
| M06 | 408 | drop blame-line == heading check | SURVIVED |
| M07 | 413 | committer-time -> author-time | SURVIVED (fixtures set author=committer date) |
| M08 | 407 | drop span != 1 check | SURVIVED |
| M09 | 407 | drop blamed_line != line check | SURVIVED |
| M10 | 396 | -L line,line -> -L 1,1 | KILLED: E2, E5, E7b, RA-a (+) |
| M11 | 3062 | record_landed default 0 -> 1 | KILLED: E6, E8b, RA-a, RA-d, RA-f |
| M12 | 3063 | `!=` -> `==` pre-snapshot compare | KILLED: E2, E5, E7b, RA-a |
| M13 | 421 | drop unusable-epoch guard | SURVIVED (unreachable in practice) |
| M14 | 395 | bound 5 -> 0 | KILLED: E2, E5, E7b, RA-a |
| M15 | 406 | sha/line regex made unsatisfiable | KILLED: E2, E5, E7b, RA-a |
| M16 | 3067 | drop diagnostic log | KILLED: RA-a, RA-d |
Verbatim example: `FAIL: RA-a: fast-forwarded older record sends the crash notice` (M01), `FAIL: RA-b: record committed at fire start sends the late-kill notice` (M02).
Summary: 12 killed, 8 survived (1 equivalent, 1 unreachable).

## BLOCKING findings
None. (The score is held back by test gaps below; none make the fix wrong.)

## NON-BLOCKING findings
1. Three fail-safe `return 1` branches (invalid blame header 410, missing heading 391, invalid committer-time 417) flipped to `return 0` produce a green suite. These are exactly the "attribution failure returns success" mutation class; RA-d only covers the blame-failure branch. Needs arms: malformed/missing heading (e.g. log rewritten mid-run), stubbed git emitting a bad header.
2. M06/M08/M09 (blame output shape validation) and M07 (author-time vs committer-time) unguarded; M07 matters in reality for rebased/cherry-picked records (author-time older than committer-time) and would silently turn into false crash notices.
3. Changelog fragment is vague/garbled ("preserves the crash notice used by the next fire's bookkeeping check"); should say: ff-pulled older heading no longer reported as a late kill. Format `### Fixed — ...` is fine.
4. False-crash cost cases listed in Q1 are undocumented in the comments.

## Q5 Fixture isolation
Good: GIT_* vars unset, GIT_CONFIG_GLOBAL=/dev/null, GIT_CONFIG_NOSYSTEM=1, GIT_CEILING_DIRECTORIES, HOME/TMPDIR redirected into the mktemp dir (notify test), `--template=` (no hooks), core.hooksPath to an empty dir, gpgsign off, fixed identity. Writes stay under `mc_test_mktemp_d`/$LAB. The capacity test exports TMPDIR/GIT_* in runcase (env leak within that script only) and writes only into $LAB. Nothing under $HOME/.ailang/state touched by the new arms. Note the notify fixture hardcodes START_EPOCH=1796609319 (fine, but the date -ur literal 1796609318 in RA-a is BSD-only).

## Strongest objection to merging
The change's safety rests on fail-closed branches that no test pins; a later edit to the blame-validation block could invert them to fail-open (the exact defect class of the ticket) with a green suite. Also behaviour for a record committed during the fire then topped by an ff-pulled older record reports a false crash.

Worktree: untouched (mutants ran in /tmp copies); `git status --porcelain` empty, HEAD 37398143c.
