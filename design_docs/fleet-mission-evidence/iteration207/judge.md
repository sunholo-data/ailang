VERDICT: PASS — SCORE 88/100

# Fleet i207 independent judge report

- **Ticket:** `slow:pi-run-untracked-fingerprint:per-file-hash` (World iter 558)
- **Reviewed commit:** `a25c7fc99f39cd7ea939a45b797e7ec27447693a` (branch `fleet/i207-pi-run-batched-fingerprint`)
- **Base:** `898853dc94477a657b6712d80dd0add049f5ac16`
- **Judge worktree:** `/Users/voightkampff/.ailang-slots/ailang/fleet/judge-1` (detached at the reviewed commit; tracked tree verified byte-identical to HEAD after the review)
- **Judge protocol:** CLAUDE.md read in full; session protocol acknowledged (`acked=true`); unattended mission stage, no `ailang messages` run.

---

## 1. Suite summary line

Under a clean env (`env -i HOME=... PATH=... USER=... TMPDIR=... /bin/bash scripts/test_mission_pi_run.sh`), run twice:

```
passed=55 failed=0
```

Both runs identical. The suite is already wired into `make/test.mk:80` (`LAUNCHD_SUITES`), so no new suite target was needed.

## 2. Base-vs-new arm table (are the new arms non-vacuous?)

Method: the NEW suite (`scripts/test_mission_pi_run.sh` @ HEAD) was run against the BASE runner (`git show 898853dc9:scripts/mission_pi_run.sh`) placed as a scratch copy at `.judge-scratch/base-shot/scripts/mission_pi_run.sh`, with `tools/launchd/lib` and `tools/pi-extensions` symlinked next to it so the runner's own preflight (`RUNNER_ROOT/tools/pi-extensions/sandbox/index.ts`, `package.json`, `worktree-fence.ts`, and `RUNNER_COMMON`'s node_modules probe) resolved. The suite locates the runner as `$HERE/mission_pi_run.sh`, so the scratch tree had to mirror `scripts/` + `tools/`.

| Arm | base (new suite on old SUT) | patched (new suite on new SUT) |
|---|---|---|
| TEST 1–8.11 (36 existing assertions) | PASS (36/36) | PASS (36/36) |
| 9.1 200 files → ≤3 hash-object procs | **FAIL (201)** | PASS (2) |
| 9.2 mixed tree exact process count | **FAIL (58, want 9)** | PASS (9) |
| 9.3 ×2 later/middle file edit moves | PASS | PASS |
| 9.3 retargeted dangling symlink moves | PASS | PASS |
| 9.3 nested-repo commit moves | PASS | PASS |
| 9.4 newline in the name | PASS | PASS |
| 9.4 leading double quote | PASS | PASS |
| 9.4 trailing carriage return | PASS | PASS |
| 9.5 unchanged tree → same fingerprint twice | PASS | PASS |
| 9.6 5-file batch, rc 0, one answer missing | PASS | PASS |
| 9.6 1-file batch, rc 0, no answer | PASS | PASS |
| 9.7 lying batch rc 1, right count | PASS | PASS |
| 9.8 revoked file hides no later edit | PASS | PASS |
| 9.9 subdir workdir ≤3 procs | **FAIL (51)** | PASS (2) |
| 9.9 subdir edit moves | PASS | PASS |
| 9.9 subdir, batch answers short | PASS | PASS |
| 9.10 E2E no-op pi → empty_worktree | PASS | PASS |
| 9.10 E2E whole run ≤6 procs | **FAIL (402)** | PASS (4) |
| **Totals** | **passed=51 failed=4** | **passed=55 failed=0** |

**Non-vacuity: CONFIRMED.** Four new arms (9.1 count, 9.2 count, 9.9 count, 9.10 count) fail against the base runner and pass against the patched one. The four existing arms (8.8–8.11) stay green on both, confirming the patch does not regress the pre-existing unhashable/nested-repo semantics.

**Important nuance the planner's own table glosses over:** arms 9.3, 9.4, 9.5, 9.6, 9.7, 9.8 all PASS on the base runner too. They are *semantic* arms, not *batching* arms — the base runner has no batch, so the "batch answers short / lies / revokes" shims are no-ops there and the arm degenerates to "the fingerprint equals itself". They are therefore **not** discriminating between base and patched by themselves; they are discriminating **against mutants** (see §4), which is the property that matters. Only the four count arms discriminate base-vs-patched.

## 3. Semantics — what I verified myself (not taken on the planner's word)

### 3.1 The `--stdin-paths` misread behaviours, measured directly

I ran the batch against a real repo with adversarial names:

| Input line to `--stdin-paths` | git's actual behaviour | Plan's claim | Accurate? |
|---|---|---|---|
| `"q` (unbalanced leading quote) | `fatal: line is badly quoted`, **rc=128** | "C-unquotes a leading `"`" | **Partly** — it rejects rather than unquotes in this form |
| `"q"` (balanced leading quote) | **silently hashes `q`** instead of `"q"`, rc=0, no error | "C-unquotes a leading `"`" | **YES — exactly** |
| `c\r` (trailing CR) | strips the CR → `fatal: could not open 'c'`, **rc=128** | "drops a trailing CR" | **YES** |
| `x\ny` (embedded newline) | splits → hashes `x`, **rc=128** | "splits on newline" | **YES** |
| `a` + `nope.txt` (one bad, one good) | prints the good hash, `fatal:` on the bad, **rc=128** | (not claimed) | — |

So the batch can **silently** hash the wrong file for the balanced-quote form (the worst case), and hard-fails (rc=128) for the other three. Both are covered by the `fp_classify` guard, and the rc check in the batch block is a second, independent net.

**The critical measurement**: with the guard removed (mutant m6), the batch silently hashed the *decoy* `q` (`bca70f35…`) instead of the real `"q` (`4309b277…`) — wrong file, rc=0, no error at all. The `fp_classify` guard is therefore load-bearing, and TEST 9.4's decoy sibling pins it. This is the single most valuable thing the new arms do, and it is real.

### 3.2 `--stdin-paths` path filters match `-- <path>`

Measured: `git hash-object -- crlf.txt` and `git hash-object --stdin-paths` produce the **same** hash, including under `core.autocrlf=true` (`422c2b7a…` both ways) and with a `.gitattributes` filter. The planner's "same path-based filters" claim holds.

### 3.3 `--show-prefix` handling for a subdirectory workdir — CORRECT

`git hash-object --stdin-paths` reads paths relative to the **repo top level**, confirmed: from `sub/`, `printf 's1.txt\n' | git hash-object --stdin-paths` → `fatal: could not open 's1.txt'`. `--show-prefix` from `sub/` returns `sub/`. The patch prefixes the batch paths with it and the fallback strips it back with `${_f#"$_pfx"}`.

Verified end-to-end: NEW and OLD produce **identical** fingerprints for a subdirectory workdir, and both move on an edit inside it. With the batch forced short (shim), the fallback still yields the **identical** fingerprint. The prefix round-trip is exact.

### 3.4 Batch acceptance test and the fallback — CORRECT

The acceptance test is `rc == 0` **and** `output non-empty` **and** `line count == input count`. I confirmed all three are needed and all three work:

- git exits **128** on any unopenable path (measured), so `rc` alone catches the common failure.
- git prints the hashes it computed *before* the failing entry, so a partial output exists; the **line-count** check is what rejects it (rc already rejects it, but the count check is the belt to rc's braces).
- The **non-empty** check catches the degenerate "batch produced zero answers but exited 0" case (the `short` shim with one input).

The fallback re-runs every batch entry through `fp_hash_entry`, which prints **exactly** the same line the batch prints for a hashable entry (`<sha1>\n`). Measured: the fallback's fingerprint is byte-identical to the batch's for the same tree, and identical to the OLD code's. The fallback alone therefore never moves the fingerprint — it is a *route change*, not a *value change*.

### 3.5 Determinism and NEW-vs-OLD equivalence

- Unchanged tree → identical fingerprint twice (arm 9.5; also measured directly).
- All-regular tree → NEW fingerprint is **byte-identical** to OLD's (`ebd39c75…` for a 20 000-file tree; `5356adc7…` for 2 000).
- Mixed tree where the stand-in sorts *before* the regular files → NEW == OLD byte-for-byte.
- Mixed tree where the stand-in sorts *after* the regular files (`aaa.txt` + dangling `zzz`) → NEW != OLD **byte-for-byte** (the stand-in now precedes the batch hashes). **This is harmless and correctly disclosed in the plan's Risks section**: `PRE_FP` and `POST_FP` are produced by the same function in the same run and compared only to each other (`scripts/mission_pi_run.sh:499`, `[ "$POST_FP" != "$PRE_FP" ]`); the fingerprint is never persisted or compared across runs. I grepped every consumer: `PRE_FP` (358), `POST_FP` (499), `WORKTREE_CHANGED` (498/553/572) — no other reader.

### 3.6 The safety property "no missed change, no false work" — measured across a 14-case battery

I built a NEW-vs-OLD differential battery (14 tree shapes: plain, leading-quote name, trailing-CR name, newline name, dangling symlink, live symlink, nested repo, unreadable file, symlink-to-dir, name with space/backslash/tab, dotfile, gitignored file, mixed regular+symlink). In **every** case `NEW_MOVES == OLD_MOVES` and the NEW fingerprint was deterministic across repeats. No case where the new code invents "work" or loses it.

### 3.7 The read-revocation race

Reproduced with a `git` shim that `chmod 000`s a classified file before `exec`ing real git: the batch fails, the fallback runs, the fingerprint is still produced, and **a later edit to a file sorting after the revoked one still moves the fingerprint** (`0031efb9…` → `db6c6b34…`). Nothing after a bad entry is hidden. The revoked-file fingerprint is also byte-identical to the OLD code's (`6c3e2c03…`) — the patch preserves the old semantics exactly in this case too.

## 4. Mutant table (13 mutants, my own, anchored to the diff)

Mechanism: each mutant is an exact-string replacement applied by `mutate.py` to a **scratch copy** of `scripts/mission_pi_run.sh` (the committed file was never edited; `git status` confirms the tracked tree is untouched, and `git diff HEAD` is empty). The mutant runner was placed in a scratch tree beside the **unmutated** test suite, and the suite was run there. Control (unmutated runner, same harness): `passed=49 failed=0` — the harness is green before any mutation.

Control note: the harness runs the suite minus the four slow stall arms (TEST 3/4/4b/5), because those four take ~60 s of wall clock and are unrelated to the fingerprint helpers. The full suite was run separately and is 55/0.

| # | Mutant (what it breaks) | Arms that failed | Killed? |
|---|---|---|---|
| m1 | drop the **line-count** check (`[ wc -l -eq _want ]`) | 9.6 (5-file short), 9.9 short | **YES** |
| m2 | drop the **non-empty** check (`[ -n "$_sums" ]`) | 9.6 (1-file empty answer) | **YES** |
| m3 | drop the **rc** check (keep count + non-empty) | 9.7 (batch rc 1) | **YES** |
| m4 | drop the **fallback** entirely | 9.6 ×2, 9.7, 9.8, 9.9 short | **YES** |
| m5 | drop the **newline** guard in `fp_classify` | 9.4 newline, 9.2 | **YES** |
| m6 | drop the **leading-quote** guard | 9.4 quote, 9.2 | **YES** |
| m7 | drop the **trailing-CR** guard | 9.4 CR, 9.2 | **YES** |
| m8 | send **symlinks to the batch** (drop `[ ! -L ]`) | 9.2 | **YES** |
| m9 | drop the **readable** guard (drop `[ -r ]`) | 9.2 | **YES** |
| m10 | drop the **stand-in** in `fp_hash_entry` | 9.3 retargeted symlink, 9.3 nested-repo commit | **YES** |
| m11 | drop the **top-level prefix** (batch paths relative to cwd) | 9.9 subdir count | **YES** |
| m12 | drop the **`5>&1`** fd plumbing (per-entry output lost) | 23 arms (8.x, 9.2–9.10) | **YES** |
| m13 | fallback **keeps** the prefix (does not strip it) | 9.9 short | **YES** |

**13/13 killed.** The four safety-critical guards (m1–m4: fallback on a failed/short batch) and the three routing guards the batch misreads (m5–m7) are all caught by a specific arm, and the arms that catch them are the ones that fail on the base runner (9.1/9.2/9.9/9.10) plus the semantic arms.

## 5. Contract

- **bash 3.2.57** (`/bin/bash` on this rig). The diff introduces no associative arrays, no `${v,,}`/`${v^^}`, no `mapfile`/`readarray`, no `[[ … =~ ]]`. `local f` + `read -r -d ''` + `case` are all 3.2-safe. `/bin/bash -n` passes on both scripts.
- **BSD userland.** `wc -l` on macOS pads with spaces (`"       3"`). The patch uses `_want=$(printf … | wc -l)` and `[ "$(… | wc -l)" -eq "$_want" ]`. I verified bash's `[ -eq ]` performs arithmetic evaluation and tolerates the leading whitespace (both `3` and `200` compare correctly against the padded string). The patch does **not** use `tr -d ' '` here — it does not need to, and I confirmed the arithmetic comparison is safe. (The surrounding code at lines 359/486/495 does use `tr -d ' '`, so the two styles coexist; that is a style inconsistency, not a bug.)
- The test suite's own `fpcount()` uses `wc -l < file | tr -d ' '`, which is correct for BSD.

## 6. Scope / policy

- `git diff --stat` = 3 files: the runner (+48/−14), the test suite (+123), one changelog fragment. **Nothing else.**
- All four diff hunks in `scripts/mission_pi_run.sh` are inside `fp_hash_entry` (new), `fp_classify` (new), and the untracked-files block of `worktree_fingerprint`. `git diff -U0` shows hunk headers only at lines 276/313/323/337.
- **`git ls-files -o --exclude-standard -z` flags are unchanged** → the same set of files is fingerprinted. No path is excluded, no `.judge/` skip, no `--ignored`, no mtime, no stat. The ticket's suggested "exclude the evaluator's own `.judge/` scratch" option was correctly rejected.
- **No routing, lane order, quota/ration threshold or billing guard is touched.** The only verdict-affecting expression, `WORKTREE_CHANGED`, is computed from `PRE_FP != POST_FP` where both come from the same function in the same run.

## 7. Changelog fragment accuracy

`changelogs/unreleased/2026-12-18-pi-run-batched-fingerprint.md` — every claim checked against the code:

| Claim | Verdict |
|---|---|
| "hashed every untracked file with its own `git hash-object`" | TRUE (base code) |
| "Readable, non-symlink regular files … hashed in ONE `git hash-object --stdin-paths` call" | TRUE (line 331) |
| "20,000 files: 124 s → 1.3 s on the rig" | **NEW figure reproduced exactly** (1.28 s). My OLD measurement was 136 s, not 124 s — within measurement noise for a machine-state-dependent number, and in the correct direction. Nit only. |
| "Every other entry keeps the per-entry route and its stand-in (dangling symlink, nested repo, unreadable file)" | TRUE (lines 299–303, `fp_hash_entry` 277–288) |
| "as do names that batch would misread: a newline, a leading `"` (it C-unquotes) or a trailing CR (it strips)" | TRUE, and I measured the C-unquote silent-mis-hash directly for the balanced-quote form |
| "A batch that exits non-zero or answers short is redone entry by entry, which prints the same lines, so nothing after a bad entry is hidden" | TRUE (measured: fallback fingerprint byte-identical to batch's) |
| "What counts as work is unchanged; no path is excluded" | TRUE for every reachable case (14-case differential battery; see Finding 1 for the one exception) |
| "arms TEST 9.1–9.10 in `scripts/test_mission_pi_run.sh`" | TRUE (10 `TEST 9.x` echo statements) |

The fragment is **accurate to the code**, with one overstated sentence (see Finding 1).

## 8. Shellcheck: base vs new

```
git show 898853dc9:scripts/mission_pi_run.sh | shellcheck -s bash -f gcc -
shellcheck -s bash -f gcc scripts/mission_pi_run.sh
```

| File | base | new | New finding codes? |
|---|---|---|---|
| `scripts/mission_pi_run.sh` | 3× SC1091, 1× SC2015 | 3× SC1091, 1× SC2015 | **NONE — identical histogram** |
| `scripts/test_mission_pi_run.sh` | 1× SC1091, 1× SC2015, 4× SC2016 | 1× SC1091, 1× SC2015, 4× SC2016 | **NONE — identical histogram** |

The one new `SC2016` candidate in the test file (the child-bash `-c` string at line 264) is suppressed by the inline `# shellcheck disable=SC2016` at line 255, so the histogram is unchanged. `/bin/bash -n` passes on both scripts.

---

## 9. BLOCKING FINDINGS

**None.**

## 10. NON-BLOCKING FINDINGS

### NB-1 (highest-value finding) — a workdir whose *relative* path contains a NEWLINE silently loses the fingerprint of every file inside it

**Where:** `scripts/mission_pi_run.sh:298-303` (`fp_classify`) and `:333-334` (the fallback).

`fp_classify` guards the **relative** path `$f`, but what it emits is the **combined** batch path `"$1$f"` (prefix + relative path), and the batch is newline-separated. When `--show-prefix` (i.e. `_pfx`) contains a newline, the combined path is split into two lines per real path.

**Mechanism, measured end-to-end:**

```
workdir = <repo>/sub\ndir/        (a directory whose name contains a newline)
_pfx    = "sub\ndir/"              (git rev-parse --show-prefix, verified byte-exact)
fp_classify stdout = "sub\ndir/x.txt\n"     → TWO lines: "sub" and "dir/x.txt"
git hash-object --stdin-paths  → fatal: could not open 'sub' …   rc=128
```

The acceptance test correctly rejects the batch, so the **fallback** runs — but the fallback re-reads the *same corrupted* `_batch`, so it hashes the two bogus lines (`sub`, `dir/x.txt`) instead of `x.txt`. Both fail to open, so both produce an `unhashable <bogus>` stand-in. The fingerprint then depends only on the constant bogus path text, and **the real file's bytes never enter the fingerprint**.

**Observable effect (measured):**

```
workdir = repo top level          NEW_MOVES=YES  OLD_MOVES=YES   NEW_vs_OLD=SAME
workdir = normal subdir           NEW_MOVES=YES  OLD_MOVES=YES   NEW_vs_OLD=SAME
workdir = subdir with quote       NEW_MOVES=YES  OLD_MOVES=YES   NEW_vs_OLD=SAME
workdir = subdir with CR          NEW_MOVES=YES  OLD_MOVES=YES   NEW_vs_OLD=SAME
workdir = subdir with newline     NEW_MOVES=NO   OLD_MOVES=YES   NEW_vs_OLD=DIFFER   ← the bug
workdir = subdir with space       NEW_MOVES=YES  OLD_MOVES=YES   NEW_vs_OLD=SAME
workdir = subdir with tab         NEW_MOVES=YES  OLD_MOVES=YES   NEW_vs_OLD=SAME
workdir = subdir with backslash   NEW_MOVES=YES  OLD_MOVES=YES   NEW_vs_OLD=SAME
```

Editing a file inside the newline-named workdir does **not** move the NEW fingerprint, while it **does** move the OLD one. This is a genuine **missed change** — the direction that matters, because a pi role that edited a file would be judged `empty_worktree` (rc 10) instead of `ok` (rc 0). Adding a *new* file and deleting a file still move the fingerprint (the path listing changes), so the failure is specifically "in-place edit of an existing file is invisible".

**Reachability:** low but not zero. It needs BOTH (a) the workdir to be a **subdirectory** of the repo top level, and (b) that relative path to contain a **newline**. In the current fleet the pi lane's `--workdir` is always a repo/pin worktree **top level** (`mission-lane-check.sh:82` → `wt="$t/wt"`; the World/fleet lanes use the mission repo root), where `--show-prefix` is empty and the bug cannot trigger. A newline in a directory name is legal on macOS and would be produced by e.g. `mktemp -d` with an unlucky template, a test fixture, or a user's checkout under such a name.

**Why it is non-blocking:** the only caller in this repo passes a top-level workdir, so the bug is not reachable today; the change is a strict performance improvement on every reachable path; and the failure mode degrades to a *missed* change rather than a *false* "work happened" (i.e. it under-reports work, it does not invent it).

**Suggested fix (one line, not applied — out of my scope as judge):** apply the routing guards to the **combined** batch path rather than the relative path, i.e. test `"$1$f"` instead of `"$f"` in `fp_classify`'s `case`, so a newline/quote/CR in the prefix routes the entry to `fp_hash_entry` (which hashes the correct *relative* path). A belt-and-braces alternative is to make the fallback re-derive its entries from `git ls-files` rather than from the already-corrupted `_batch`.

### NB-2 — the plan's and the code's parenthetical about the leading-quote misread is only half right

`scripts/mission_pi_run.sh:296-297` and the changelog say the batch "C-unquotes a leading `"`". Measured precisely: a **balanced** leading-quote path (`"q"`) *is* silently C-unquoted and the batch hashes the **wrong file** with rc=0 and no error (this is the dangerous form, and the guard is what stops it); an **unbalanced** one (`"q`) is rejected outright with `fatal: line is badly quoted` and rc=128. The guard covers both, so the code is right; only the prose understates one form and overstates the other. Documentation nit.

### NB-3 — the fingerprint's byte format changes for mixed trees

Already disclosed in the plan's Risks section and I confirmed it: when a stand-in entry sorts *after* a regular file, the NEW stream orders stand-ins first and batch hashes last, so the fingerprint bytes differ from the OLD code's. Harmless (PRE/POST are compared only to each other, same function, same run — verified by grepping every consumer) but it means an OLD fingerprint and a NEW fingerprint of the same tree are **not** interchangeable. Nothing banks or compares them across versions.

### NB-4 — style inconsistency on `wc -l`

The new code uses bare `wc -l` (relying on `[ -eq ]`'s arithmetic parsing to absorb BSD's space padding) while the surrounding code at lines 359/486/495 uses `wc -l | tr -d ' '`. Both are correct; `tr -d ' '` would be more obviously portable to a future reader.

### NB-5 — the test suite's `sed -E -n '/^(fp_[a-z_]+|worktree_fingerprint)\(\) \{/,/^\}/p'` extraction is name-coupled

The arms lift the helpers out of the SUT by function name. Renaming `fp_*`/`worktree_fingerprint` without updating the arms would make the extracted file incomplete and the arms would fail loudly (not silently pass) — the plan notes this and I agree it is the right failure direction.

### NB-6 — the "20,000 files: 124 s → 1.3 s" figure

I reproduced the NEW side exactly (1.28 s) and the OLD side at 136 s rather than 124 s. The OLD figure is machine-state dependent; the NEW figure is the one that matters and it is exact. Changelog wording is defensible.

---

## 11. My single STRONGEST OBJECTION to landing this change

**The patch's safety argument rests entirely on the claim that "nothing after a bad entry is hidden" — but the fallback, which is the *only* mechanism that enforces that claim, reads from the same corrupted buffer that the batch read from, and the corruption it repairs is a corruption *it itself introduced*.**

Concretely: `fp_classify` is the one component that knows how to turn a NUL-separated `ls-files` stream into hashable batch paths. It does that job once and hands the result to the batch as a newline-joined blob. When that blob is malformed — because the prefix contained a newline — the batch correctly refuses it and the fallback correctly declines to trust it, but the fallback then re-reads *the same blob* rather than re-deriving the entries, so it faithfully re-processes the corruption. The design puts the repair responsibility on the one layer that has already lost the information, and puts the *detection* responsibility on a layer (`wc -l` vs `_want`) that can only notice the damage, not undo it. In the one case I could construct where this matters (NB-1), the outcome is not a crash or a loud failure — it is a fingerprint that is **quietly wrong in the dangerous direction**: a pi role that edited a file in place would be scored `empty_worktree`, and nothing in the output would indicate that the fingerprint had stopped seeing the file at all. The `9.x` arms cannot catch this class of bug, because every one of them exercises `fp_classify` with `_pfx=""` or with a benign prefix — the arms pin the *guards* but never the *end-to-end invariant* "the fingerprint sees every untracked file's bytes" under a hostile prefix.

The honest counterweight, which is why I still vote PASS: the bug requires a workdir path that is both a nested subdirectory **and** contains a newline, and every current caller passes a top-level workdir; the change is a 70–100× speedup on the exact failure the ticket describes; every reachable path I could construct (14-case differential battery, 8-shape prefix matrix, read-revocation race, filter-equivalence checks) is byte-identical to the old code; and 13/13 of my mutants are killed.

But if I could add exactly one thing to this change before it lands, it would be this: **make `fp_classify` the single source of truth for the batch path list, and have the fallback re-derive the entries from `git ls-files` instead of from `_batch`** — or, more cheaply, apply the `case` guards to `"$1$f"` (the path actually handed to git) rather than to `"$f"`. One line, and it closes the only place where the patch's central safety claim is false.

---

## 12. Score breakdown (rubric out of 100)

| Criterion | Weight | Score | Note |
|---|---|---|---|
| Correctness of the fingerprint semantics | 40 | 36 | All reachable cases byte-identical to base; one latent missed-change for a newline-in-relative-workdir-path (NB-1, unreachable today) |
| Contract (bash 3.2, BSD userland) | 15 | 15 | No bash-4 constructs; BSD `wc -l` padding verified safe in `[ -eq ]` |
| Scope / policy | 15 | 15 | 3 files, no routing/lane/quota/billing touched, `ls-files` flags unchanged, no path excluded |
| Tests (suite green, arms non-vacuous, mutants killed) | 20 | 17 | 55/0 clean env; 4 arms fail on base; 13/13 mutants killed; but no arm covers the prefix-shape matrix (NB-1) |
| Changelog + shellcheck hygiene | 10 | 5→8 | shellcheck identical (no new codes); changelog accurate but one overstated sentence (NB-2) and a non-reproducible timing figure (NB-6) |

**Total: 88/100 — PASS (threshold 70).**

---

## 13. Scratch discipline attestation

All scratch lived under a single directory, `/Users/voightkampff/.ailang-slots/ailang/fleet/judge-1/.judge-scratch/` (1.4 MB, 118 files: the base-runner scratch tree with two symlinked dirs, the suite outputs, the mutant trees, and the differential-battery scripts). No `git archive`, no `cp -R` of the repo root. **The directory was deleted in full before this report was written**; the only untracked files left in the worktree are the two the controller supplied (`.iter207-plan.md`, `.iter207-ticket.json`) and this report. The committed tree was never edited, checked out, stashed or reset — `git diff HEAD` is empty and `git log -1` is still `a25c7fc99`.
