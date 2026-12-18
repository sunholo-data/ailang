VERDICT: PASS 90/100

Suites (worktree ca309c91d, /bin/bash 3.2.57, Darwin): test_driver_notify.sh rc=0, "131 passed, 0 failed" (RA-g and RU-1..RU-9 all PASS). test_controller_capacity.sh: "controller-capacity: 21 cases passed, fail=0".
Mutants ran in scratch trees (tools/launchd + tools/pi-extensions copies); the worktree was never edited.

N1-N4
- N1 CLOSED. Three fail-closed branches now pinned: invalid header `return 1->0` (M1) killed by RU-1/2/3; `exact heading line unavailable` return->0 (M2) killed by RU-7; `missing committer-time` return->0 (M3) killed by RU-5.
- N2 mostly CLOSED. Dropped TAB+heading check (M4): FAIL RU-4. Dropped span!=1 (M5): FAIL RU-3. Dropped blamed_line!=line (M6): FAIL RU-2. committer-time->author-time (M7): FAIL RA-g, RU-5, RU-8 (3 failed). All-zero never matches (M8): FAIL RU-6. Dropping the unusable-epoch guard (M9): SURVIVED (131 pass), unreachable (the preceding -ge test and numeric regex make it dead), accept as equivalent.
- N3 CLOSED. Changelog is now a clear three-sentence statement.
- N4 OPEN, NON-BLOCKING. Round 2 did not document the false-crash cost cases (record committed during the fire then topped by an older ff-pulled one, clock skew, blame timeout). Cheap to add as a comment.

Mutation table
M1 invalid-header rc 1->0: KILLED (FAIL: RU-1, RU-2, RU-3)
M2 heading-unavailable rc->0: KILLED (FAIL: RU-7)
M3 committer-time-missing rc->0: KILLED (FAIL: RU-5)
M4 drop TAB+heading check: KILLED (FAIL: RU-4)
M5 drop span check: KILLED (FAIL: RU-3)
M6 drop blamed_line check: KILLED (FAIL: RU-2)
M7 author-time for committer-time: KILLED (FAIL: RA-g, RU-5, RU-8)
M8 all-zero sha never matches: KILLED (FAIL: RU-6)
M9 drop unusable-epoch guard: SURVIVED (unreachable)
New:
N1 `-ge` -> `-gt` at START_EPOCH: KILLED (FAIL: RA-b, RA-g, RU-8)
N2 drop `-n "$extra"` check: SURVIVED (real -L n,n header has exactly 4 fields; equivalent in practice, no arm pins it)
N3 awk `n != 1` -> `n < 1` (duplicate committer-time accepted): SURVIVED (cannot occur in porcelain for one line; unpinned)
N4 grep `tail -1` -> `head -1` (first matching heading line): KILLED (FAIL: RA-e)
N5 blame-failure branch rc 1->0: KILLED (FAIL: RA-d)
N6 final "existing history" rc 1->0: KILLED (FAIL: RA-a)
N7 loosen source_line numeric regex: SURVIVED (real blame always numeric; unpinned)
N8 loosen sha regex to `^[0-9a-f]+$` (drops 40/64 length): SURVIVED (unpinned; harmless, the timestamp check still decides)
N9 awk drop `NF == 2`: SURVIVED (extra tokens on committer-time line impossible in real output)
N10 `-L "$line,$line"` -> `-L "1,1"`: KILLED (FAIL: E2, E5, E7b)
N11 `-C "$dir"` -> `-C .`: KILLED (FAIL: RA-d)
Every survivor is a defence-in-depth shape check that real git output never trips; none changes a decision a real log can reach. No survivor reverses landed/crash direction.

Stub honesty (item 3)
- The canned sample was compared byte for byte with `git blame --porcelain -L 2,2` from a disposable repo (git 2.54.0): identical (13 lines incl. `boundary`, `filename`, TAB+heading), only the sha differs by repo content. Honest.
- Positive control: RU-9 asserts the stub's sha prefix `a5641b1` and a time derived from it, and RU-8/RU-6 need the stub's return to reach rc=0. With no stub on PATH the real git would fail on a non-repo temp dir and give a "git blame failed" message, so these arms fail. RU-7 (the only arm that never needs git) is run without the stub and legitimately returns before git. The arms pass for the right reason. Minor gap: the stub ignores its arguments, so arg shape (-L, -C) is covered only by the real-git RA arms (N10, N11 killed there).

Bash 3.2 / leakage (item 4)
- Everything passes on 3.2.57. RU arms use mc_test_mktemp_d, rm -rf the dir, and set PATH/HOME/TMPDIR in a subshell, so the stub does not leak. Both suites are not wired into Makefile/.github (grep found no references), so no CI exposure.
- Production-side note (unchanged from round 1): `date -ur "$at"` is BSD-only; on GNU date it fails and the function returns the "unusable epoch" message, still rc=1 (safe direction) but RU-9's exact text would differ on Linux. The driver is launchd/macOS-only.

BLOCKING: none.

NON-BLOCKING
1. N4 not addressed (comments on the false-crash costs).
2. Survivors N2, N3, N7, N8, N9, M9 have no unit arm; each could get a one-line RU case if the author wants full pinning.
3. RU stub ignores args (see above).
4. Harness exits at first failing arm, so a mutant's FAIL list is only the first failures; the kill evidence is still valid.

Strongest objection to merging: the fix deliberately fails toward the crash notice on any attribution doubt (including blame timeout and clock skew) with no comment documenting that cost, and six defence-in-depth guards remain unpinned. Both are harmless to correctness of the ticket (every real-world path I could reach is killed), so I do not consider them a reason to block.

Worktree left at ca309c91d, `git status --porcelain` empty.
