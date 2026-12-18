# Fleet i207 plan — pi runner: batch the untracked-file fingerprint

Ticket `slow:pi-run-untracked-fingerprint:per-file-hash` (blocking none). Slot: `fleet/exec-1` @ 898853dc9.
Patch: `/tmp/fleet_i207/full.patch` (`git -C <slot> apply --check` → OK). Scratch: `/tmp/fleet_i207/{base,work,basenew,mut,timing}`.

## Problem
`worktree_fingerprint` (scripts/mission_pi_run.sh:278-306) hashed untracked files with one
`git hash-object -- "$f"` per file. An evaluator's 12 repo copies under `.judge/` (~97k untracked
files) meant ~97k processes for POST_FP, delaying the verdict 15+ min. Wall time only; PRE_FP/POST_FP
are compared in-process (line 465) and are not persisted or read anywhere else (grep: only consumer).

## Design (and why)
- New helper `fp_hash_entry <path>`: the old per-entry body verbatim (hash, else stand-in: name,
  symlink target, nested repo HEAD + porcelain). The xargs-rejection comment moves onto it.
- New helper `fp_classify <prefix>`: builtin-only loop over `ls-files -o -z`. A path goes to the batch
  iff `[ -f ] && [ ! -L ] && [ -r ]` AND its name contains no newline, does not start with `"`, and
  does not end in CR. Everything else -> `fp_hash_entry` with output on fd 5 (written straight to the
  fingerprint stream while classifying). Batch paths are printed newline-separated, prefixed with
  `git rev-parse --show-prefix`.
- `worktree_fingerprint`: `_batch=$(git ls-files -o --exclude-standard -z | fp_classify "$_pfx")`,
  then ONE `git hash-object --stdin-paths`. Accepted only if rc==0, output non-empty and line count ==
  input count; otherwise every batch entry is redone with `fp_hash_entry` (prefix stripped).
  `{ ... } 5>&1` around it. Constant process count: ls-files, 2x wc, 1 batch hash-object.
- Mode independence: on success the batch prints exactly what `fp_hash_entry` prints for a hashable
  entry (hash + LF), so a fallback alone never moves the fingerprint (arms 9.6/9.7 assert equality).
  For a tree of only regular files the fingerprint is BYTE-IDENTICAL to the old code's (measured:
  20k-file repo, old and new both `b2facbcb…`).

Verified by experiment (git 2.54 Homebrew and Apple git 2.50.1):
- `--stdin-paths` applies the same path-based filters as `-- <path>` (autocrlf, `ident`, a clean
  filter driver: identical hashes; `--no-filters` differs) — both call hash_object(path, vpath=path).
- A LIVE symlink to a file is followed by both forms (hash = target bytes). Old behavior kept: symlinks
  still take the per-entry route (same result). Dangling symlink / symlink-to-dir / unreadable: both
  die (rc 128) after printing the earlier hashes.
- Three `--stdin-paths` traps not in the ticket: (1) a name starting with `"` is C-unquoted (`"a"`
  silently hashed file `a`); (2) a trailing CR is stripped (`c\r` silently hashed `c`); (3) paths are
  read relative to the TOP LEVEL, not cwd (a subdirectory --workdir fails every batch). (1)+(2) route
  per-entry; (3) is handled with `--show-prefix` (and the fallback would be correct anyway).
- Ticket options rejected per constraints: no `.judge/` exclusion, no mtimes.

## Files changed
1. `scripts/mission_pi_run.sh` (+48/-14): `fp_hash_entry`, `fp_classify`, rewritten untracked section.
2. `scripts/test_mission_pi_run.sh` (+123): TEST 9.1–9.10 (already wired via `LAUNCHD_SUITES` in
   make/test.mk:80; no new suite needed). Function-level arms lift `fp_*`/`worktree_fingerprint`
   out of the SUT with `sed -E -n '/^(fp_[a-z_]+|worktree_fingerprint)\(\) \{/,/^\}/p'` (precedent:
   tools/launchd/test_rig_watchdog_lender.sh) and run them in a child `$BASH` with a `git` shim on
   PATH that counts `hash-object` processes and on request makes `--stdin-paths` answer short (rc 0,
   last line dropped), lie (rc 1, right count, last line garbage) or revoke (chmod 000 a classified
   file, then exec real git). 9.10 is end-to-end through the SUT. No arm reads a clock.
3. `changelogs/unreleased/2026-12-18-pi-run-batched-fingerprint.md` (text below).

## Arms (full suite, /bin/bash 3.2.57)
| Arm | base (new suite on old SUT) | patched |
|---|---|---|
| TEST 1–8.11 (36 existing assertions, incl. 8.8–8.11 unhashable/nested) | PASS | PASS |
| 9.1 200 files -> <=3 hash-object procs | **FAIL (201)** | PASS (2) |
| 9.2 mixed tree exact count (dangling+live symlink, nested repo, NL/quote/CR names, unreadable) | **FAIL (58, want 9)** | PASS (9) |
| 9.3 x4 later/middle file edit moves; dangling symlink retarget moves; nested-repo commit moves | PASS | PASS |
| 9.4 x3 newline / leading-quote / trailing-CR names: edit moves (decoy siblings present) | PASS | PASS |
| 9.5 unchanged tree -> same fingerprint twice | PASS | PASS |
| 9.6 x2 short batch (5 files; 1 file empty answer) == reference | PASS | PASS |
| 9.7 lying batch rc 1, right count == reference | PASS | PASS |
| 9.8 file revoked between classify and hash: later edit still moves (skips as root) | PASS | PASS |
| 9.9 subdir workdir <=3 procs; edit moves; short batch == reference | **FAIL (51)**, PASS, PASS | PASS (2) x3 |
| 9.10 E2E no-op pi, 200 untracked: empty_worktree; whole run <=6 procs | PASS; **FAIL (402)** | PASS; PASS (4) |
| Totals | passed=51 failed=4 | passed=55 failed=0 |
Also: patched (fast subset) under Apple git 2.50.1: 49/0.

## Mutants (fast suite = full minus stall arms 3–5; control 49/0)
| Mutant | Killed by |
|---|---|
| a drop line-count check | 9.6 (5-file short), 9.9 short |
| h drop `[ -n "$_sums" ]` | 9.6 (1-file empty answer) |
| b symlinks sent to batch | 9.2 (exact count). Output-equivalent otherwise: both forms follow a live symlink |
| c drop rc check (keep count) | 9.7 lie |
| c2 drop fallback entirely | 9.6 x2, 9.7, 9.8 revoke, 9.9 short |
| d drop newline guard | 9.4 newline, 9.2 |
| d2 drop leading-quote guard | 9.4 quote, 9.2 |
| d3 drop trailing-CR guard | 9.4 CR, 9.2 |
| e non-batchable entries go nowhere | 9.3 symlink retarget, 9.3 nested commit, 9.2 |
| e2 stand-in dropped in fp_hash_entry | 9.3 symlink retarget, 9.3 nested commit |
| f drop `-r` guard | 9.2 |
| g drop top-level prefix | 9.9 count |
| i fallback keeps prefix | 9.9 short |
| j drop `5>&1` | 9.2, 9.3 x2, 9.4 x3 |
All 14 killed. Existing 8.8–8.11 kill none of them (they stay green on every mutant — they pin
semantics the new code also keeps).

## Timing (record only; 20,000 small untracked files in one dir, function extracted, /bin/bash 3.2)
- old: 124.1 s (one run)
- new: 1.29 / 1.23 / 1.26 s (three runs)
- same fingerprint value both ways. Extrapolated to the ticket's 97k: old ~10 min, new ~6 s.

## Checks
- `/bin/bash -n` both scripts: OK.
- shellcheck 0.11.0 `-s bash -f gcc`: mission_pi_run.sh old 4 findings / new 4, same codes
  (SC2015, 3x SC1091), no delta. test_mission_pi_run.sh: identical code histogram (one SC2016
  suppressed inline on the child-bash `-c` string, where `$1/$2` are meant for the child).
- `git -C <slot> apply --check /tmp/fleet_i207/full.patch`: OK.

## Risks / behavior differences
- Fingerprint byte format changes for trees with non-batchable entries (stand-ins/per-entry lines now
  precede the batch hashes). Harmless: PRE_FP and POST_FP come from the same function in one run and
  are compared only there. All-regular trees produce the identical value as before.
- A batch that fails falls back to per-entry for ALL batch entries (old speed for that one call), not
  just from the failing entry. Only on a race or a git oddity.
- `_batch`/`_sums` live in memory (~5 MB + ~4 MB at 97k entries). Fine.
- The classify loop is still a bash `read -d ''` loop (byte-at-a-time reads); measured 1.3 s / 20k.
- A `rev-parse --show-prefix` failure falls back to an empty prefix; worst case is the per-entry
  speed, never a wrong fingerprint (the batch would fail and be redone).
- 9.8 needs a non-root user (chmod 000 does not revoke root's read); it prints SKIP as root, and 9.2
  then expects 8 instead of 9.
- Arms depend on helper names `fp_*`/`worktree_fingerprint` via the sed range; renaming them
  without the arms would make fp.sh incomplete and the arms fail loudly (not silently pass).

## HD-2a?
No. Mechanical performance fix of an internal fingerprint; no routing, lane order, quota/ration
threshold or billing guard is touched, and the work/no-work verdict semantics are unchanged. Agree.

## Changelog fragment (changelogs/unreleased/2026-12-18-pi-run-batched-fingerprint.md)
```markdown
### Fixed — pi runner's post-run fingerprint spawned one `git` per untracked file (2026-12-18)

`scripts/mission_pi_run.sh` fingerprints the worktree before and after pi runs, and hashed every
untracked file with its own `git hash-object`. A pi evaluator that left 12 disposable repo copies
under `.judge/` (~97k untracked files) kept the wrapper hashing for 15+ minutes after pi settled,
before it wrote its verdict. Readable, non-symlink regular files are now classified with shell
builtins and hashed in ONE `git hash-object --stdin-paths` call (20,000 files: 124 s → 1.3 s on
the rig). Every other entry keeps the per-entry route and its stand-in (dangling symlink, nested
repo, unreadable file), as do names that batch would misread: a newline, a leading `"` (it
C-unquotes) or a trailing CR (it strips). A batch that exits non-zero or answers short is redone
entry by entry, which prints the same lines, so nothing after a bad entry is hidden. What counts as
work is unchanged; no path is excluded. Ticket `slow:pi-run-untracked-fingerprint:per-file-hash`;
arms TEST 9.1–9.10 in `scripts/test_mission_pi_run.sh`.
```
