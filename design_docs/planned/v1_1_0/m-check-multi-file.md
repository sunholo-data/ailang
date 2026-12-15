# M-CHECK-MULTI-FILE: `ailang check` checks every path given (and stops silently dropping inputs)

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (High — integrity of the primary quality gate; known workaround exists: `--package` or a shell loop)
**Estimated**: 3 days (1d dispatch + aggregate loop, 1d tests, 0.5d docs/changelog, 0.5d buffer)
**Dependencies**: None. Pure CLI-layer change (`cmd/ailang/`); no compiler, typechecker, parser or runtime files.
**Planner-Lane** (PROGRAM.md): AILANG fix. Not extension-shaped: the bug is in the `check` command's own argument handling in the core binary.
**Source**: coordinator task `task-e02355bd` — external report (v1.0.0, also `v1.0.0-134-g06a47fd44`): `ailang check a.ail b.ail` checks only `a.ail`, prints `✓ No errors found!`, exits 0.

## Problem Statement

`ailang check` silently drops positional arguments it cannot handle. The reporter's team ran
`ailang check sim/loop/*.ail …` as a merge gate; it checked the **first** path only, exited 0, and a
merge went through that `ailang check --package sim` later rejected (duplicate top-level name,
MOD007). A quality gate that silently checks less than it was asked to is worse than no gate: it
prints `✓ No errors found!` either way.

**Repro (confirmed live on the installed v1.0.0 binary, commit `32083c85`):**

```
a.ail:  module a
        export pure func f(x: int) -> int = x + 1
b.ail:  module b
        export pure func g(x: int) -> int = x + "oops"

$ ailang check a.ail b.ail
→ Type checking a.ail...
→ Effect checking...
✓ No errors found!          # exit 0 — b.ail was never read

$ ailang check b.ail
Error: type error ... cannot unify type constructors: int vs string    # exit 1
```

**Mechanism** (verified by reading the code, not inferred from output):
`runCheckCommand` ends with

```go
checkFile(checkFS.Arg(0), *strictSyntaxCheck, ...)   // cmd/ailang/commands_language.go:497
```

`checkFile` takes exactly one filename. Positionals beyond index 0 are never read anywhere in
`runCheckCommand`. Flag parsing is NOT the problem — `parseInterspersed`
(`cmd/ailang/verify_exit.go:26-40`) already collects flags after the file and leaves every positional in
`fs.Args()`; the code comment at `commands_language.go:425-427` even acknowledges the residue:
*"A second file still only checks the first outside --verify (pre-existing; refused under --verify
below)."*

**Systemic audit — the same silent-drop class inside `check`** (all verified live or by reading the
code; see [Verification Log](#verification-log)):

| # | Input silently dropped | Today's behavior | Evidence |
|---|---|---|---|
| 1 | Extra positional paths (`check a.ail b.ail`) | only `Arg(0)` checked, exit 0 | live repro above; `commands_language.go:497` |
| 2 | Extra positionals after `--package` (`check --package . extra.ail`) | `dir = Arg(0)`, rest dropped | `commands_language.go:471-476` |
| 3 | `--fix` outside single-file mode (`check --fix <dir>`, `check --fix --package .`) | flag read at exactly one site (`check.go:159`, inside `checkFile`); directory/package loops never consult it → **silent no-op**. Live: `check --fix g.ail` rewrites `# comment` → `-- comment`; `check --fix <dir>` and `check --fix --package <dir>` leave the file unchanged and fail the check | `checkFixMode` grep: single read site; live transcripts in Verification Log |

**Already-fixed siblings** (the pattern this design follows — the fix is NOT novel):

- `check --verify`/`ai-check`/`verify` with two files: refused with exit 2, message
  `"checks one file at a time; %q would not be checked"` (`verificationFileArg`,
  `cmd/ailang/verify_exit.go:42-55`), pinned by `TestVerifyExit_SecondFileIsAUsageError`
  (`cmd/ailang/verify_exit_contract_test.go:260-272`). Shipped via
  [m-v1-verification-honesty-and-semantic-decisions.md](../v1_0_0/m-v1-verification-honesty-and-semantic-decisions.md).
- `ailang test FILE1 FILE2` used to run only FILE1 (stapledons_godot report, fixed 2026-10-02):
  *"Every path given is now tested, with one aggregate summary, and the run exits non-zero if any
  file fails. Flags may follow the paths … `--package` takes one directory and refuses more."*
  (`changelogs/v0.32-current.md:11190-11194`), pinned by `TestTestCommandRunsEveryFileGiven`
  (`cmd/ailang/test_multi_path_test.go:51`).
- `ailang fmt` processes every file under `--write`/`--check` and refuses >1 file in stdout mode
  (`cmd/ailang/fmt.go:92-108`); `ailang run` rejects flags misplaced after the file
  (`changelogs/v0.32-current.md:11625`).

`check` is the outlier: the one command whose documented job is *gate the code* still has all three
drop sites.

**Impact:** every AI agent loop and human quick-gate that passes multiple files or a glob to
`ailang check` gets a false `✓` today. This project's own doctrine ("No silent fallbacks — fail
loudly", CLAUDE.md §2) is violated by the primary gate.

## Goals

**Primary Goal:** `ailang check p1 p2 …` checks **every** path given (files and directories, mixed),
exits non-zero if any fails, and no flag accepted by `check` is ever silently ignored.

**Success Metrics:**
- `ailang check a.ail b.ail` (b broken) exits 1 and names `b.ail` in its errors (today: exit 0).
- `ailang check sim/loop/*.ail` (glob) checks every expanded file; exit code is truthful.
- Single-target invocations (`check f.ail`, `check <dir>`, `check --package .`,
  `check --verify f.ail`) produce byte-identical output to v1.0.0.
- `check --fix <dir>` applies the same per-file quick-fixes as `check --fix f.ail` (today: silent
  no-op).
- Every remaining "cannot do that" combination is a loud exit-2 usage error, never a silent skip.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Check every path given (aggregate loop), not refuse-extras | Refusal (exit 2, like `--verify`) is the cheaper fix but leaves the reporter's glob workflow broken and diverges from `test`/`fmt`/dir-mode precedent; the aggregate machinery already exists in `checkDirectoryWithContext` | human (this doc) | design | med |
| Multi-path mode reuses the **directory-mode output** (per-file ✓/✗ + summary; one aggregate JSON object), NOT N sequential single-file renderings | Decides the observable contract for every script consuming `check` output; `test` chose the same | human (this doc) | design | med |
| New usage refusals exit **2** (`--package` extra args, `--fix --package`, `--strict-bytecode` + multi-path), matching `verificationFileArg`/`fmt`; existing missing-arg exit 1 is NOT changed | Exit codes on a Stable command are contract surface; mixing conventions silently would be its own bug | human (this doc) | design | low |
| `--fix` becomes active in directory/aggregate mode (per file, same 4-round cap as `checkFile`) | A flag that silently does nothing is the bug class being fixed; leaving it broken in dir mode while fixing it in multi mode would be incoherent | human (this doc) | design | med |
| Multi-path check stays **per-file** — each target is checked standalone, NOT one module graph; cross-file conflicts (MOD007 duplicate top-level names) remain `--package`'s job | Bounds what the fix promises; the reporter's merge incident needs `--package` for the cross-file case and must keep using it there | compiler (semantics) + human (documented) | design | high |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] Every positional path is checked; aggregate output; per-file independence (no cross-file graph)
- [x] New refusals are exit-2 usage errors; no change to existing single-target exit codes
- [x] `--fix` is honored in directory and multi-path mode; refused with `--package`
- [x] Single-target invocations are byte-identical to v1.0.0

## Solution Design

### Overview

`runCheckCommand` dispatches on the positional-argument list it already receives from
`parseInterspersed`:

- **0 positionals** — today's usage error (unchanged, still exit 1).
- **1 positional** — today's path unchanged: a file goes to `checkFile` (rich single-file path with
  progress lines, `--fix`, `--strict-bytecode`, timeout stack dump, single-file JSON/agent output);
  a directory goes to the directory walker. Byte-identical to v1.0.0.
- **2+ positionals** — new `checkPathsWithContext(roots)`: generalize the existing
  `checkDirectoryWithContext` loop from "one dir root" to "a list of file-or-dir roots", then reuse
  its aggregate loop verbatim (per-file timeout, per-file ✓/✗, summary, aggregate JSON, exit 1 on
  any failure).

This is exactly the shape `ailang test` shipped for the same bug
(`parseTestArgs` + `collectTestFiles` + one aggregate summary).

### Architecture

**Components:**

1. **Dispatch** (`cmd/ailang/commands_language.go`, `runCheckCommand`): after the existing
   `NArg() < 1` check, add the multi-target gate:

   ```go
   if *packageCheck {
       if checkFS.NArg() > 1 {  // exit 2: "<arg1> would not be checked (only <arg0> would be)"
       }
       if checkFixMode {         // exit 2: --fix does not support --package yet
       }
       checkPackageWithContext(...)  // unchanged
       return nil
   }
   if checkStrictBytecode && checkFS.NArg() > 1 {  // exit 2, same shape as the --verify refusal
   }
   if checkFS.NArg() == 1 {
       checkFile(checkFS.Arg(0), ...)      // unchanged single-target path
   } else {
       checkFilesWithContext(checkFS.Args(), ...)   // new: every root
   }
   ```

   `--verify` is untouched: it already refuses a second file via `verificationFileArg` (exit 2).

2. **Root collection** (`cmd/ailang/check.go`): new `collectCheckFiles(roots []string) ([]string, error)`
   — walk each root in argument order; a file root yields itself, a directory root is walked
   recursively for `.ail` files (sorted within each directory, as today), leftover
   `#1502`-style named-test body files are skipped-and-reported exactly as
   `checkDirectoryWithContext` does now; deduplicate by `filepath.Clean` key (first occurrence wins),
   mirroring `collectTestFiles` (`cmd/ailang/test.go:45`). A nonexistent root is a loud
   `cannot access '<root>'` exit 1, matching the single-file path (`check.go:96-100`).

3. **Aggregate loop** (`cmd/ailang/check.go`): rename `checkDirectoryWithContext` to
   `checkPathsWithContext(ctx, roots []string, ...)` and change only (a) file collection →
   `collectCheckFiles`, (b) the banner (`Checking N .ail files in <dir>` → `… across M targets` when
   there is more than one root), (c) one addition inside the per-file loop:

   ```go
   if checkFixMode {   // same block as checkFile's (check.go:159-166)
       if applied, fixErr := runCheckFix(file, cfg); fixErr == nil && applied > 0 { re-read file }
   }
   ```

   Everything else — per-file timeout handling, `causes` map, ✓/✗ lines, quiet mode, aggregate JSON
   (`checkJSONOutput{File: <joined roots>, …}`, errors carry per-file paths), exit 1 iff any file
   failed — is the existing, tested directory-mode code.

4. **Docs** (`cmd/ailang/cli_reference.go` + regenerated page): the `check` row and the in-command
   usage line say "files and directories (every path given)".

### Implementation Plan

**Phase 1: Dispatch + refusals** (~4 hours)
- [ ] Add `--package` extra-arg refusal (exit 2, message mirrors `verificationFileArg`)
- [ ] Add `--fix --package` refusal (exit 2)
- [ ] Add `--strict-bytecode` + multi-path refusal (exit 2)
- [ ] Multi-path dispatch to the aggregate path; single-target path untouched

**Phase 2: Aggregate over roots** (~6 hours)
- [ ] `collectCheckFiles` (walk + dedupe + debris skip + loud missing-root)
- [ ] `checkDirectoryWithContext` → `checkPathsWithContext(roots)`; keep one-root behavior
      byte-identical (single dir root keeps today's banner and JSON `file` value)
- [ ] Thread `checkFixMode` into the per-file loop (fixes drop site #3 for directories)
- [ ] Multi-root banner + JSON `file` field rendering

**Phase 3: Tests, docs, changelog** (~8 hours)
- [ ] `cmd/ailang/check_multi_path_test.go` (see Testing Strategy)
- [ ] `cli_reference.go` row + `make check-cli-docs` regeneration
- [ ] `docs/docs/reference/stability.md` `check` row prose ("every file or directory given")
- [ ] CHANGELOG entry under Unreleased with the migration note (new exit codes for misuse)

### Files to Modify/Create

**New files:**
- `cmd/ailang/check_multi_path_test.go` (~180 LOC) — e2e tests mirroring
  `test_multi_path_test.go` (`buildAilang`/`runAilangBin` pattern)

**Modified files:**
- `cmd/ailang/commands_language.go` (+~35/-8) — dispatch, three refusals, usage text
- `cmd/ailang/check.go` (+~45/-20) — `checkPathsWithContext`, `collectCheckFiles`, `--fix` in loop
- `cmd/ailang/cli_reference.go` (+2/-2) — `check` command row summary
- `docs/docs/reference/cli.md` (regenerated via `make check-cli-docs`)
- `docs/docs/reference/stability.md` (+1/-1) — `check` row prose
- `changelogs/v0.32-current.md` (Unreleased section, at ship time)

No `internal/` files change.

## Examples

### Example 1: The reporter's repro (type error in the second file)

**Before (v1.0.0):**
```
$ ailang check a.ail b.ail
✓ No errors found!            # exit 0 — b.ail never read
```

**After:**
```
$ ailang check a.ail b.ail
→ Checking 2 .ail files across 2 targets...

  ✓ a.ail
  ✗ b.ail

✗ 2 files checked: 1 passed, 1 failed

Errors:
  • b.ail: type error ... cannot unify type constructors: int vs string
                                # exit 1
```

### Example 2: The glob quick-gate (the actual incident)

```
$ ailang check sim/loop/*.ail std/*.ail --json     # flags may follow paths (already true)
{ "file": "sim/loop/a.ail sim/loop/b.ail …", "passed": false, "error_count": 1,
  "errors": [ { "file": "sim/loop/b.ail", "code": "TC001", … } ] }   # exit 1
```

Honest limit (unchanged by design): if two *different* files each declare the same top-level name,
per-file checks still pass — that conflict lives in the merged module graph, and the merge gate for
it remains `ailang check --package sim` (MOD007, `internal/errors/codes.go:89-93`). The doc says so;
the command's summary line for multi-root runs should not imply package-level checking.

### Example 3: `--fix` stops being a silent no-op on directories

**Before:** `ailang check --fix pkg/` prints `✗ pkg/g.ail` and exits 1 — the `#` comment that
`check --fix g.ail` would have rewritten is left in place, with no warning that `--fix` did nothing.

**After:** the same per-file quick-fixes run (`#` → `--`, `let rec` → `letrec`, up to 4 rounds per
file, exactly as `checkFile` does), then the fixed file is re-checked. `ailang check --fix --package
pkg/` is refused with exit 2 (package mode uses the `internal/check.CheckPackageFiles` engine;
in-place fixing there is out of scope — see Non-Goals).

## Success Criteria

- [ ] `ailang check a.ail b.ail` with b broken → exit 1, error names `b.ail`; both orders fail
- [ ] `ailang check a.ail good.ail` → exit 0, "2 files checked, all passed"
- [ ] Glob invocation (`check dir1/*.ail dir2`) checks every expanded path, flags after paths work
- [ ] `check f.ail`, `check <dir>`, `check --package .`, `check --verify f.ail` outputs are
      byte-identical to v1.0.0 (pin with golden-style assertions where tests exist today)
- [ ] `check --fix <dir>` applies fixes (mutation test: revert → test red)
- [ ] `check --package . extra`, `check --fix --package .`, `check --strict-bytecode a.ail b.ail`
      → exit 2 with a message naming the ignored input
- [ ] All tests passing (`make test-core`, `cmd/ailang` suite, `make check-cli-docs`,
      `make check-stable-surface`)
- [ ] Documentation updated (cli.md regenerated, stability.md row, CHANGELOG migration note)

## Verification Log

Every load-bearing claim above was verified against the live v1.0.0 binary
(`ailang version` → `AILANG v1.0.0, commit 32083c85`) or by reading the cited code/test bodies.
Transcripts from the session scratchpad (`/tmp/repro`, `/tmp/fixdir2`).

| # | Claim | How verified | Result |
|---|---|---|---|
| 1 | `check a.ail b.ail` checks only a.ail, exit 0 | live run | Confirmed: `✓ No errors found!`, exit 0 |
| 2 | `check b.ail` alone fails with the type error | live run | Confirmed: exit 1, `int vs string` |
| 3 | Extra positionals never read in `runCheckCommand` | read `cmd/ailang/commands_language.go:428-497` — single `checkFS.Arg(0)` at :497, `NArg()` guards only | Confirmed (mechanism, not just output) |
| 4 | Flags after the file ARE parsed; the file-list residue is the only gap | read `parseInterspersed` (`verify_exit.go:26-40`), live `check a.ail --json b.ail` → JSON output, exit 0 | Confirmed |
| 5 | `--verify` family already refuses a second file (exit 2) | live `check --verify a.ail b.ail` → exit 2; read `verify_exit.go:42-55`; read test body `TestVerifyExit_SecondFileIsAUsageError` (`verify_exit_contract_test.go:260-272`) | Confirmed |
| 6 | `ailang test` multi-path is shipped precedent | read `changelogs/v0.32-current.md:11190-11194`; `test_multi_path_test.go:51` exists with `TestTestCommandRunsEveryFileGiven` | Confirmed |
| 7 | `--fix` is a silent no-op in dir/package mode | grep `checkFixMode`: read at exactly one site (`check.go:159`, inside `checkFile`); live: `--fix g.ail` rewrites `#`→`--`, `--fix <dir>` and `--fix --package <dir>` leave file unchanged, exit 1 | Confirmed |
| 8 | `--package` drops extra positionals | read `commands_language.go:471-476` (`dir = checkFS.Arg(0)` if `NArg() >= 1`) | Confirmed |
| 9 | `--strict-bytecode` already refuses `--verify`/`--package`/directories | read `commands_language.go:445-450`, `check.go:103-106` | Confirmed |
| 10 | `check` is Stable; additive changes may land in any minor | read `cmd/ailang/command_tiers.go:15`, `docs/docs/reference/stability.md` (Tiers, CLI surface) | Confirmed |
| 11 | MOD007 = duplicate module-scope binding within one module graph | read `internal/errors/codes.go:89-93` | Confirmed (bounds what per-file checking can catch) |
| 12 | No existing test pins multi-file `check` behavior | `grep -rn "NArg() > 1\|Arg(1)\|multi" cmd/ailang/check*_test.go` → empty | Confirmed (no test churn risk) |
| 13 | No multi-root helper exists to reuse for `check` | read `check.go` (`checkFile` :33, `checkDirectoryWithContext` :504 take exactly one path), `check_package.go:19` (one dir); `collectTestFiles` (`test.go:45`) is `test`-only | Confirmed (negative-existence: the helper must be written; `collectTestFiles` is the pattern, not shared code) |
| 14 | Aggregate JSON shape exists (`checkJSONOutput`, dir mode sets `File: dir`) | read `check_output.go:21-29`, dir-mode JSON block in `check.go` | Confirmed |
| 15 | No new error code is needed | refusals here are CLI usage errors in the established prose + exit-2 style (`verificationFileArg` carries no code); no `MOD/PAR/TC/EFF` code is proposed | N/A — none allocated |
| 16 | Reporter's workaround (`--package`) catches cross-file duplicate names | read `check_package.go` (single module graph via `check.CheckPackageFiles`); reporter's own report confirms | Confirmed |

## Conflict Surface

This change touches no `internal/parser|lexer|ast|types|elaborate|iface|codegen|eval|vm|effects`
directory — the mandatory-parser-version of this section does not apply. But `check` is a Stable
CLI command, so the equivalent enumeration is given for its argument slot:

### Positions touched

- The positional-argument slot of `ailang check` (after `parseInterspersed`): today exactly one
  file-or-directory is consumed; the change consumes all of them.

### What else lives in that position

| Position / combination | Existing valid form | Disambiguation |
|---|---|---|
| Single file | `check f.ail` (rich single-file path incl. `--fix`, `--strict-bytecode`, timeout stack dump) | `NArg() == 1` → unchanged path |
| Single directory | `check <dir>` (recursive aggregate) | `NArg() == 1` → unchanged path |
| `--package` | 0-or-1 dir positional | `*packageCheck` gate, unchanged; extra args now refused |
| `--verify` | exactly one file | `verificationFileArg`, unchanged (already refuses extras) |
| Flags after the path | `check f.ail --json` | `parseInterspersed`, unchanged |
| `--` separator | `check -- f.ail` | `parseInterspersed`, unchanged |
| Non-flag program-ish extras | none — `check` has no program-argument concept (unlike `run`) | n/a |

### Programs / invocations that MUST still work (regression fixtures)

1. `ailang check examples/<any>.ail` — single-file path; pinned today by
   `check_json_*_test.go`, `check_agent_test.go`, `check_fix_test.go`,
   `check_strict_bytecode_test.go` (all in `cmd/ailang/`).
2. `ailang check <dir>` — directory aggregate; pinned by `check_bodies_cli_test.go` and the
   cache/skew tests that pass directories.
3. `ailang check --package .` — pinned by `check_package_strict_fallbacks_test.go`.
4. `ailang check --verify f.ail` — pinned by `verify_exit_contract_test.go`.
5. `ailang check f.ail --json` (flag after path) — pinned by the `parseInterspersed` contract the
   M-V1-VERIFICATION-HONESTY sprint added.

### What deliberately changes

1. `check a.ail b.ail …` now checks **all** paths; exit 1 if any fails (was: first only, exit 0).
2. `check --fix <dir>` now applies fixes (was: silent no-op, exit 1 on fixable files).
3. `check --package . extra.ail` → exit 2 (was: extra silently dropped).
4. `check --fix --package .` → exit 2 (was: fix silently dropped).
5. `check --strict-bytecode a.ail b.ail` → exit 2 (was: `b.ail` silently dropped).

Anything else that changes output or exit codes is a regression, not an intentional change.
Deliberate-change items 1, 3, 5 turn silent exits **0** into exits **1/2**: a script that passed
multiple files was depending on unchecked files passing, which is the defect being fixed (same
reasoning the stability promise uses for soundness fixes: the documented contract — "Type-check a
file or directory" — never promised that extras are skipped).

## Testing Strategy

**Unit/integration tests** (new `cmd/ailang/check_multi_path_test.go`, following the
`buildAilang`/`runAilangBin` e2e pattern of `test_multi_path_test.go`):
- `TestCheckCommandChecksEveryFileGiven`: good+bad in both orders → exit 1, stderr names the bad
  file; good+good → exit 0, "2 files checked, all passed"
- `TestCheck_MultiPathFlagsAfterPaths`: `check a.ail b.ail --json` → JSON parsed, both files
  reflected in `error_count`
- `TestCheck_MultiPathMixedFileAndDir`: file root + dir root, dedupe when the file is inside the
  dir (checked once), argument order preserved
- `TestCheck_MultiPathMissingRoot`: `check a.ail nosuch.ail` → loud `cannot access`, non-zero
- `TestCheck_MultiPathStrictBytecodeRefused`: exit 2 (mutation: remove refusal → red)
- `TestCheck_PackageExtraArgRefused` / `TestCheck_FixPackageRefused`: exit 2 (mutations → red)
- `TestCheck_FixDirectoryAppliesFixes`: `#`-comment fixture in a dir; `--fix` rewrites it and the
  check passes (red mutation: drop the `checkFixMode` block from the aggregate loop)

**Existing contracts must pass unmodified:** `check_json_*`, `check_agent_test`,
`check_bodies_cli_test`, `check_package_strict_fallbacks_test`, `check_strict_bytecode_test`,
`check_fix_test`, `TestVerifyExit_SecondFileIsAUsageError`, the cli-docs gate
(`make check-cli-docs`) and the stable-surface gate (`make check-stable-surface`).

**Manual testing:** the reporter's exact repro and the glob form
(`ailang check sim/loop/*.ail`), on a checkout with a real package.

## Deferred Decisions

The following are intentionally left open for the implementer:

- Exact multi-root banner wording and the aggregate JSON `file` field rendering (one candidate:
  space-joined roots) — agent may choose; errors[] already carries per-file paths
- Whether the per-file timeout in multi-root mode logs the `TIMEOUT` line only (dir-mode behavior)
  or also dumps stacks — agent may choose; default: dir-mode behavior (no dump)
- Internal helper split (`collectCheckFiles` in `check.go` vs reusing the walk closure shape) —
  agent may choose
- Whether the `--package` extra-arg refusal message reuses `verificationFileArg` verbatim (it takes
  a `*flag.FlagSet` already — it may literally be callable) or gets a sibling — agent may choose

## Non-Goals

**Not attempted in this feature:**
- Cross-file module-graph checking for multi-path invocations — MOD007-class conflicts across files
  stay with `check --package`; per-file checking is the documented semantics of this fix
- `--fix` support under `--package` — the package path runs `internal/check.CheckPackageFiles`
  (different engine, batch JSON schema); refused exit 2 now, in-place fixing there is future work
- Changing the missing-argument exit code (today 1) to the usage-error convention (2) — real
  inconsistency, out of scope, noted for a CLI-hygiene follow-up
- Any change to `run`/`test`/`fmt`/`verify` argument handling — their bugs of this class are already
  fixed; this doc only brings `check` level with them
- New language error codes — CLI usage refusals are prose + exit 2 in the established style

## Timeline

**Week 1** (~24 hours over 3 days):
- Day 1: Phase 1 + Phase 2 (dispatch, refusals, `checkPathsWithContext`, `--fix` threading)
- Day 2: Phase 3 tests incl. red mutations; full `cmd/ailang` suite + `make test-core`
- Day 3: docs regeneration, stability.md row, CHANGELOG entry, `make check-cli-docs` /
  `make check-stable-surface` / `make downstream-check` green, buffer

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Stable-command behavior change: scripts passing multiple files now get exit 1/2 where they saw 0 | Med | The old exit 0 certified files that were never read — that is the defect. CHANGELOG migration note (same vehicle the `--verify` refusal and `run` footgun fixes used); `make downstream-check` before ship |
| Output-contract churn for consumers parsing `check` output | Med | Multi-root output is the existing, already-shipped directory-mode format; single-target invocations byte-identical |
| `--fix` writing in dir mode surprises someone | Low | It is the flag's documented meaning; previously it silently did nothing. CHANGELOG note; per-file quick-fixes are compiler-verified and round-trip-safe (`check_fix.go`) |
| Aggregate-loop refactor breaks dir-mode edge cases (debris skip, skew warnings, causes map) | Med | The loop body is moved, not rewritten; existing dir-mode tests plus new e2e tests pin it; mutation tests guard the new refusals |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Target order = argument order, sorted within each directory, dedupe by first occurrence — output and exit code are a pure function of the argument list (no map-iteration order leaks) |
| A2: Replayability | 0 | No trace/runtime changes |
| A3: Effect Legibility | 0 | No effect-surface changes |
| A4: Explicit Authority | 0 | No capability changes |
| A5: Bounded Verification | +1 | The bounded verification `check` promises becomes true: every file handed to the gate is actually checked, instead of a silently narrower set |
| A6: Safe Concurrency | 0 | Sequential per-file loop, as today |
| A7: Machines First | +1 | Machine gates (`check *.ail --json`, `--format agent`) stop receiving a false `passed: true`; exit codes become truthful for the exact consumers (agent loops) the language is built for |
| A8: Minimal Syntax | 0 | No syntax changes |
| A9: Cost Visibility | 0 | No resource-semantic changes |
| A10: Composability | +1 | Multi-path composes with the existing per-file flags (`--json`, `--timeout`, `--fix`, `--relax-modules`) exactly as `test`'s multi-path does |
| A11: Structured Failure | +1 | Silent success on unchecked input → explicit per-file errors, aggregate error list, truthful exit codes; remaining impossible combinations become named exit-2 usage errors |
| A12: System Boundary | 0 | No boundary changes |

**Net Score: +5** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced (deterministic ordering throughout)
- [x] A3 (Effects): no hidden side effects (`--fix` writes are explicit, opt-in, and pre-existing)
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): the fix serves machine gates first (agent loops), not human convenience

## Related Documents

The auto-search (SimHash fallback; no Ollama embeddings in this environment) returned no match
above the 0.45 noise floor for this topic — no duplicate/coverage conflict. The genuinely related
docs, found by reading the fix history of this bug class:

- [m-v1-verification-honesty-and-semantic-decisions.md](../v1_0_0/m-v1-verification-honesty-and-semantic-decisions.md) —
  shipped `verificationFileArg` (exit-2 refusal of a second file) for `check --verify`/`ai-check`/
  `verify`, and `parseInterspersed`; the direct precedent that left plain `check` as the residue
- [m-test-package-source-check.md](../../implemented/v0_54_13/m-test-package-source-check.md) —
  the `ailang test` multi-path contract table (`--package` takes exactly one path, exit 2)
- `changelogs/v0.32-current.md` — "Fixed — `ailang test FILE1 FILE2` ran only FILE1"
  (:11190) and "Fixed — `ailang run` argument footguns" (:11625): same bug class, shipped fixes
  this design mirrors
- [docs/docs/reference/stability.md](../../../docs/docs/reference/stability.md) — Stable CLI
  promise; additive changes and soundness-fix carve-outs that cover the deliberate changes here
- [docs/docs/reference/cli.md](../../../docs/docs/reference/cli.md) — generated CLI reference
  (`make check-cli-docs`), to be regenerated

## References

- Reporter's message: coordinator task `task-e02355bd` (external report, AILANG v1.0.0,
  `v1.0.0-134-g06a47fd44`, binary md5 `53e8d3bb7c8797f58a3e54772f72e043`)
- [Design Axioms](/docs/references/axioms) — the 12 principles
- CLAUDE.md §2 "No silent fallbacks — fail loudly" — the doctrine this bug violates
- Quorum: attempted 2026-12-15 (`ailang design-quorum`, author `oc-glm-5-3`) — **every
  off-Anthropic seat was absent** (quota/unreachable in this environment), so the quorum
  produced no independent signal and degraded fail-closed (artifact:
  `.ailang/state/mission-quorum/m-check-multi-file-2026-12-15T04-35-43Z.json`). The controller's
  in-session verdict stands on the live verification above; the human PR review is the remaining
  gate. Re-running the quorum from a connected machine before sprint planning is recommended but
  not required.

## Future Work

- `--fix` support under `check --package` (in-place quick-fixes through the package check engine)
- CLI-hygiene follow-up: align `check`'s missing-argument exit code (1) with the usage-error
  convention (2) used by the new refusals
- If agent loops start relying on multi-path aggregate JSON, consider an explicit
  `"targets": [...]` field in `checkJSONOutput`

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15
