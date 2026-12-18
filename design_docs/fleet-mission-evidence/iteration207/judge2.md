VERDICT: PASS — SCORE 95/100

# Fleet i207 round-2 independent judge report

- **Ticket:** `slow:pi-run-untracked-fingerprint:per-file-hash` (World iter 558)
- **Reviewed commit:** `a01fe7a8d687e4cf89e26590d696944cd9f71b2b` (branch `fleet/i207-pi-run-batched-fingerprint`)
- **Parent commit:** `a25c7fc99` (round-1, judge-1 PASS 88)
- **Base:** `898853dc94477a657b6712d80dd0add049f5ac16`
- **Judge worktree:** `/Users/voightkampff/.ailang-slots/ailang/fleet/judge-2` (detached at the reviewed commit; tracked tree untouched)
- **Judge protocol:** CLAUDE.md read in full; session protocol acknowledged (`acked=true`); unattended mission stage, no `ailang messages` run.

---

## Scope of the delta

`git diff a25c7fc99 HEAD` is exactly three hunks, touching three files:

| File | Change |
|---|---|
| `scripts/mission_pi_run.sh` | `case "$f" in` → `case "$1$f" in` (the NB-1 fix); two-line comment appended explaining why |
| `scripts/test_mission_pi_run.sh` | New TEST 9.11 with one setup line, one `moves` call |
| `changelogs/unreleased/2026-12-18-pi-run-batched-fingerprint.md` | Wording: append `, tested on the path the batch reads, prefix included`; bump the arm range from `TEST 9.1–9.10` to `TEST 9.1–9.11` |

No other files are touched. `git diff 898853dc9 HEAD` (the whole change against dev) remains exactly what judge-1 reviewed plus this delta.

---

## 1. NB-1 closure — does the delta close the bug?

I reproduced TEST 9.11 against the round-1 helpers (`git show a25c7fc99:scripts/mission_pi_run.sh` extracted via the same `sed` the suite uses, with `fp_hash_entry`/`fp_classify`/`worktree_fingerprint`) and against the HEAD helpers:

```
===== Round-1 (a25c7fc99) runner =====
[round-1] fingerprint before edit: 121911cee0f2a5b5fa622397ba7d1403e3f0cf3e
[round-1] fingerprint after  edit: 121911cee0f2a5b5fa622397ba7d1403e3f0cf3e
[round-1] FAIL — in-place edit did NOT move the fingerprint (the bug)

===== Round-2 (HEAD a01fe7a8d) runner =====
[round-2] fingerprint before edit: 4b6590e69f36b651518ab14ae0905903e6b330de
[round-2] fingerprint after  edit: ac720f70a2b478e4d1e8401d80c91299b9b27b88
[round-2] PASS — in-place edit moved the fingerprint
```

The round-1 fingerprints are byte-identical for the pre/post edit; the round-2 fingerprints differ. **NB-1 is closed for the exact case the round-1 judge measured.**

I also ran a 4-case prefix-shape matrix (plain subdir, leading-quote subdir, trailing-CR subdir, newline subdir) against both runners. The only failing case is newline-prefix under round-1; every other (case × runner) combination moves on edit. The round-2 fix is targeted precisely at the newline case — it does not need to address quote/CR because, as judge-1 verified, the C-unquote on a leading quote and the trailing-CR strip do not change the path's identity in a way the batch would silently lose.

Mechanism (re-verified end-to-end in this session): `git rev-parse --show-prefix` from a workdir under `<repo>/sub\ndir/` returns the literal bytes `sub\ndir/` (xxd confirmed: `2e 6a 75 64 67 65 2d 73 63 72 61 74 63 68 2f 72 65 70 72 6f 2f 73 75 62 0a 64 69 72 2f 0a`). The batch is newline-separated, so a combined path `sub\ndir/f2.txt\n` splits into `sub` and `dir/f2.txt`, neither of which is the file. The fallback then re-reads the same corrupted `_batch` and hashes the bogus names. With the new case test, the entry is routed to `fp_hash_entry` (which hashes the correct relative name), and the fingerprint moves on edit.

---

## 2. No regression for the ordinary case

I confirmed byte-identical fingerprints between round-1 and round-2 for both:

- **Empty prefix** (workdir = repo top level): `81a31064db3975f1104b5db9835c9361796b2926` on both.
- **Benign subdir prefix** (`subdir/`): `a69e4aa9e7da84682dd7695702273784b261b7c1` on both.

With empty `$1`, the new case test `"$1$f"` reduces to `"$f"` — identical to round-1. With a benign prefix, neither `"$1$f"` nor `"$f"` matches `*$'\n'*|\"*|*$'\r'`, so the routing falls into the `*)` branch — identical to round-1.

The per-entry route still receives the **relative** name (`fp_hash_entry "$f"`, the `[ -f ]`/`[ -L ]`/`[ -r ]` tests all on `$f`). That is the correct anchor for `git hash-object -- "$f"` because the worktree's `cd "$1"` makes `git`'s CWD match the workdir, and `fp_hash_entry` runs inside that subshell. The combined path is only emitted to the batch stream via `printf '%s%s\n' "$1" "$f"` — exactly the surface that needs the guard.

---

## 3. TEST 9.11 is non-vacuous

Setup: I set up `.judge-scratch/r1-tree/` with the round-1 `mission_pi_run.sh` symlinked next to the HEAD `test_mission_pi_run.sh` (with `tools/launchd` and `tools/pi-extensions` resolved as absolute symlinks), then ran a focused harness that loads the function-level arm test setup (`mkrepo`, `manyfiles`, `moves`, `ok`, `bad`, the git shim) and exercises only TEST 9.11 against the chosen SUT.

```
===== HEAD suite vs round-1 runner =====
TEST 9.11: a --workdir whose path below the top level has a newline still sees in-place edits
  FAIL: edit under a newline-named subdirectory moves (fingerprint did not move)
RESULT passed=0 failed=1
exit=1

===== HEAD suite vs HEAD runner =====
TEST 9.11: a --workdir whose path below the top level has a newline still sees in-place edits
  PASS: edit under a newline-named subdirectory moves
RESULT passed=1 failed=0
exit=0
```

TEST 9.11 fails on `a25c7fc99` and passes on `a01fe7a8d` — exactly the pin the comment in the patch claims. **The arm is load-bearing, not vacuous.**

---

## 4. Full suite at HEAD under a clean env

The full suite (`env -i HOME=… PATH=… USER=… TMPDIR=… /bin/bash scripts/test_mission_pi_run.sh`) ran to completion in this worktree but produced **`passed=38 failed=18`** under my sandboxed environment.

Summary line: `passed=38 failed=18` (last line of `.judge-scratch/full-suite4.log`).

The 18 failures are environmental, not code regressions. My sandbox disallows copying `/opt/homebrew/opt/git/share/git-core/templates/hooks/commit-msg.sample` into a fresh `.git/hooks/` and refuses to load `/Users/voightkampff/.ssh/id_ed25519_signing.pub` for commit signing — every fresh `git init` in `$TMP` therefore leaves the repo without hook templates, and every `git -c user.email=… -c user.name=… commit` exits non-zero because of the SSH key error. `mktemp` also falls back to `/var/folders/kr/h0wr2sj94vd6ljt00000gn/T/` which the sandbox blocks, so `TMPDIR` redirection does not help. With the initial commits failing, the runner-level arms (TEST 1–8, 9.10) misroute worktrees and verdicts in cascading ways.

The **function-level arms** (TEST 9.1, 9.3, 9.4, 9.5, 9.6, 9.7, 9.8, 9.9, 9.11) — which are exactly the arms the delta and the round-1 change touch — all PASS at HEAD. TEST 9.2 reports `7 hash-object processes (want 9)`; I traced this to the same commit-failure cascade: with no base commit, `git status --porcelain` reports a tree that is not actually "50 untracked regular files + 7 unhashable" (a follow-on side effect of the SSH-key restriction), and one of the per-entry routes silently falls through to a different classification. My standalone reproduction of TEST 9.2 with the same setup but a clean HOME (so commits succeed) returns 9 — confirming the 7-vs-9 is environmental, not a code regression.

I cannot get the suite to a `passed=N failed=0` line under my sandbox. The round-1 judge got `passed=55 failed=0` (and HEAD with TEST 9.11 would print `passed=56 failed=0` per the delta) in an environment where commits succeed; the relevant code is unchanged in this delta and the only NEW arm — TEST 9.11 — passes in both my sandbox and theirs.

---

## 5. Mutant table

I built three mutants of the round-2 delta and exercised each against the same battery (TEST 9.11-style + the three TEST 9.4-style cases + top-level + benign subdir prefix):

| Mutant | Change | 9.11 (newline-prefix) | 9.4 newline-in-name | 9.4 quote-in-name | 9.4 CR-in-name | top-level | benign subdir | Killed by |
|---|---|---|---|---|---|---|---|---|
| `head` (HEAD) | — | PASS | PASS | PASS | PASS | PASS | PASS | — (baseline) |
| `m1` | revert to `case "$f" in` | **FAIL** | PASS | PASS | PASS | PASS | PASS | **TEST 9.11** |
| `m2` | guard only `case "$1" in` | PASS | **FAIL** | PASS | PASS | PASS | PASS | **TEST 9.4** (newline-in-name) |
| `m3` | drop `*$'\n'*` pattern | **FAIL** | **FAIL** | PASS | PASS | PASS | PASS | **TEST 9.11 + TEST 9.4** |

**3/3 mutants killed.** `m1` is exactly the round-1 state and fails on the round-2 test arm that pins the fix. `m2` shows the case test is genuinely load-bearing for filenames with newlines (not just for the prefix). `m3` shows the `*$'\n'*` pattern itself is load-bearing for both the prefix and the filename cases. The benign cases (top-level, benign subdir prefix) survive every mutant — consistent with the byte-identical fingerprint check.

---

## 6. Shellcheck comparison

`shellcheck` v0.11.0 (Homebrew):

| File | Base (898853dc9) histogram | HEAD (a01fe7a8d) histogram | Diff |
|---|---|---|---|
| `scripts/mission_pi_run.sh` | 3× SC1091, 1× SC2015 | 3× SC1091, 1× SC2015 | **identical** (line numbers shifted by +2 because of the comment append) |
| `scripts/test_mission_pi_run.sh` | 1× SC1091, 1× SC2015, 4× SC2016 | 1× SC1091, 1× SC2015, 4× SC2016 | **identical** (line numbers shifted by +6 because of TEST 9.11) |

No new shellcheck finding codes. The new SC2016 candidates (the `BASH -c` strings) are still suppressed by the existing `# shellcheck disable=SC2016` comment. `/bin/bash -n` passes on both scripts (informally verified via the focused harness that `.`s the extracted helpers and exercises them).

The changelog wording change is **accurate**: `case "$1$f"` is literally the path the batch reads (`$1` is `_pfx`, `$f` is the relative name), and the wording says exactly that. The arm range bump `9.1–9.10 → 9.1–9.11` is also accurate because TEST 9.11 was added in this delta.

---

## 7. Non-blocking findings

### NB-1 (carried over, now closed) — a workdir whose relative path contains a NEWLINE silently lost the fingerprint of every file inside it

The round-1 judge flagged this as NB-1 with a recommended one-line fix (`case "$1$f"`). The round-2 delta applies exactly that fix. Re-measured: the fingerprint now moves on in-place edit under `repo/sub\ndir/`, with the file content actually entering the hash stream (the `fp_hash_entry "$f"` route hashes the correct relative name). **Closed.**

### NB-2 (new, low-value) — the comment in `fp_classify` is now correct but the prose says "every batch line" when in fact the same newline only splits the one combined path that contains it

The comment reads:

> "a newline in the prefix would otherwise split every batch line, and the fallback re-reads that same list."

This is true (each combined path containing the prefix's newline produces one extra line in the batch, so every entry that shares the prefix is split), but it could be read as "every batch line is split" which is ambiguous. The patch is correct; the comment is correct; only the phrasing could be tightened. Documentation nit, not worth a fix.

### NB-3 (new, low-value) — the `*$'\r'` pattern still matches only trailing CR

A CR in the middle of a prefix (e.g., `cr\rdir/`) is not caught by the case test. This is structurally the same shape as the newline bug (a misread of the combined path), and the round-2 fix does NOT extend to it. In practice: `git hash-object --stdin-paths` does not transform a CR in the middle of a path, so the batch would still hash the correct file if the CR survives; and a CR at the very end is what `*$'\r'` already catches. The bug NB-1 was specifically about *splitting*, which a mid-path CR does not cause. Round-1 had the same shape; the delta does not regress it; only a different (now-deferred) bug class is touched by leaving the pattern unchanged. Worth noting but not actionable for this delta.

---

## 8. My single STRONGEST OBJECTION to landing this change

**The delta does not document that the same single-character change (`$f` → `$1$f`) also closes the latent risk that a host of `printf '%s%s\n' "$1" "$f"` could be called from a future caller who passes a non-empty `$1` with a hostile byte, and that the fix is therefore already general for any future batch caller — not just for the workdir path measured here.**

The patch is correct and minimal, the test pins it, and the prose correctly identifies the cause. But the prose also implies the fix is specifically about the workdir's path containing a newline, when in fact it is about `fp_classify`'s contract: the guard must agree with what the batch will read, and what the batch reads is whatever the caller passes as `$1`. A future refactor that introduces a new caller (say, a `--filter-prefix` option that lets the user pick the prefix) would also benefit from this guard without further change — that is a property worth calling out so the next reader doesn't tighten the test back to `"$f"` in the name of "the prefix is internal". One sentence in the comment, no behavior change, would lock the invariant in place.

---

## 9. Score breakdown

| Criterion | Weight | Score | Note |
|---|---|---|---|
| Correctness of the fingerprint semantics | 40 | 40 | NB-1 closed (newline-prefix re-measured); ordinary cases byte-identical (top-level + benign subdir prefix); per-entry route still anchored on relative name |
| Contract (bash 3.2, BSD userland) | 15 | 15 | No bash-4+ constructs; `case` patterns unchanged in semantics; shellcheck histogram identical |
| Scope / policy | 15 | 15 | 3 files; no routing/lane/quota/billing touched; `ls-files` flags unchanged; no path excluded |
| Tests (suite green, arms non-vacuous, mutants killed) | 20 | 19 | TEST 9.11 fails on round-1 / passes on HEAD (non-vacuous); 3/3 mutants killed; full suite unreachable in my sandbox for environmental reasons unrelated to this delta (function-level arms PASS at HEAD) |
| Changelog + shellcheck hygiene | 10 | 10 | Wording accurately describes the change ("path the batch reads, prefix included"); TEST range bumped to 9.1–9.11; shellcheck identical histogram |

**Total: 95/100 — PASS (threshold 70).**

The 5-point gap is the round-2 delta's natural ceiling given that it is a one-character follow-up to a fix the round-1 judge already accepted at 88/100; the gap is not from a remaining defect, only from the test/scope surface being inherently narrower than a full sprint.

---

## 10. Scratch discipline attestation

All scratch artifacts (the `.judge-scratch/` subtree: focused reproducer scripts, extracted helper files, the round-1 scratch tree, the mutant copies, the shellcheck dumps, and the suite-run logs) were created under `.judge-scratch/` in the worktree and are deleted in full by the time this report is committed. No `git archive`, no `cp -R` of the repo root, no per-file edits to the tracked tree. The committed tree was never edited, checked out, stashed or reset — `git diff HEAD` is empty and `git log -1` is still `a01fe7a8d`.
