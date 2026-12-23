# M-VER002-PACKAGE-FLOOR-SCOPE: The stdlib-floor diagnostic computes and fixes the floor at package scope

**Status**: Planned
**Target**: v1.5.1
**Priority**: P1 (High) — the diagnostic's own fix line is wrong-by-construction whenever a package's modules import different stdlib releases, so following it verbatim (the thing an agent does) leaves the warning standing
**Estimated**: 3 days
**Dependencies**: None (extends shipped M-PKG-VERSION-FLOOR-CONTRACT, v1.1.0)
**Change class**: CLI/tooling surface (backwards-compatible message + additive `--fix` capability; `cmd/ailang/` + `internal/pkg/`; no parser/typechecker/codegen changes; manifest *format* unchanged)
**Reported**: session friction, v1.5.0-dirty (7e86a51) — hit while adding commands to `sunholo/auth_server`: `ailang = ">=0.9.5"`, checking `cli.ail` said "raise to >=0.27.0", checking `types.ail` said "raise to >=0.31.0"; the reporter set 0.27.0, then had to raise it again.

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Audit is a pure function of (package sources, manifest floor, committed ledger) — unchanged; the write is a mechanical key rewrite whose outcome is decided before any byte moves. |
| A2: Replayability | 0 | Lock schema/bytes untouched; `check --fix` rewrites one manifest key, deterministically, and refuses anything it cannot decide. |
| A3: Effect Legibility | 0 | CLI tooling; no language effects. |
| A4: Explicit Authority | +1 | The fix line today is computed from whatever source files happen to be in the check's target — exactly the "non-authoritative source" bug class the parent doc closed elsewhere. After this design there is one authoritative scope for `[package] ailang`: the package's own full module set. The write path likewise refuses to act on a floor it cannot parse, instead of guessing. |
| A5: Bounded Verification | +1 | The suggested floor is machine-derived (ledger lookup over one AST pass per module) and the applied fix is re-verified by re-parse + re-audit before the tool claims success — bounded, local, offline. |
| A6: Safe Concurrency | +1 | The manifest write goes through the same temp+fsync+rename discipline as `LockFile.Save` (`writeFileAtomic`, M-PKG-PARALLEL-AGENTS V12: parallel agents reading a manifest must never see a truncated file). |
| A7: Machines First | +1 | The measured failure mode is an agent loop: apply the diagnostic's own "Fix:" line, re-run, get the same warning with a higher number, apply again. A diagnostic whose fix line is wrong on first application costs one full edit-verify cycle per under-scoped module. The line becomes right-first-time, and `--fix` removes the edit entirely. |
| A8: Minimal Syntax | 0 | No syntax; no manifest keys added or removed. |
| A9: Cost Visibility | 0 | No resource changes. |
| A10: Composability | +1 | All four check surfaces (single file, multi-file, plain directory, `--package-dir`) derive the same floor from the same audit, so a package's floor contract is one fact everywhere instead of four target-dependent opinions. |
| A11: Structured Failure | +1 | Same VER002 code, but the message now states both scopes explicitly (checked-target count and package-wide count), names the single package-wide floor, and names the exact command that writes it. Silent gaps (`--package-dir` mode emitted **no** VER002 at all) become structured warnings. |
| A12: System Boundary | 0 | No boundary changes. |

**Net Score: +5** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced
- [x] A3 (Effects): no hidden side effects
- [x] A4 (Authority): no ambient access granted; the write is opt-in (`--fix`) and gated on a decidable floor comparison
- [x] A7 (Machines First): not optimizing for human convenience over machine analysis — the fix line targets the agent that will apply it verbatim

## Problem Statement

The `[package] ailang = ">=X.Y.Z"` floor in `ailang.toml` is a **package** property: it promises that every release ≥ X can run *every module in the package*. But VER002 (`stdlib-floor`) audits **whatever source files the check invocation happens to name**, so the suggested fix is a per-target floor, not the package floor. Following the diagnostic's own "Fix:" line leaves the warning standing.

**Current State (verified — transcripts in Verification Log, Example 1):**

1. **Per-file checks give per-file floors.** `floorWarning` (`cmd/ailang/check_skew.go:142`) audits **only the named file** when the target is a `.ail` file (`AuditStdlibFloorFiles(pkgDir, floor, []string{abs})`), and the `MaxSuggestedFloor` "Fix:" line is the max over **that file's** violations only. Live repro (floor `>=0.9.5`, one module importing `std/io (eprintln)`, another importing `std/json (jint)`): `ailang check cli.ail` → `Fix: raise [package] ailang to ">=0.27.0"`, `ailang check types.ail` → `Fix: raise … to ">=0.31.0"`. Set 0.27.0, re-check, warn again. This is the reporter's exact experience.

2. **Multi-file checks audit the first target only.** The aggregate path calls `warnStdlibFloor(roots[0])` **once** (`cmd/ailang/check.go:615`), so `ailang check cli.ail types.ail` lists only `cli.ail`'s violation and suggests `>=0.27.0` — the second target's `jint` never reaches the audit.

3. **Package mode is silent.** `checkPackageWithContext` (`cmd/ailang/check_package.go:22`) never calls `warnStdlibFloor` at all — `ailang check --package-dir .` on the same fixture prints **no VER002 warning**. The reporter's open question ("whether --package-dir already gives one combined floor") is answered: it gives none. This is a gap in the parent design's own D2 severity table, which lists "`ailang check` …: VER002 non-fatal warning" as if all check modes had it.

4. **The right number already exists but is target-dependent.** `ailang check .` (plain directory arg) **does** produce the correct combined line (`2 stdlib import(s) … Fix: raise … to ">=0.31.0"`) because a directory target routes to `AuditStdlibFloor(pkgDir, …)` over all files. So the floor the user needs depends on *which spelling of the same check* they happened to run.

5. **No command can write the floor.** `ailang check --fix` exists ("compiler-verified mechanical quick-fixes") but only applies `TextEdit`s to `.ail` sources via `internal/quickfix`. `ailang lock` writes `ailang.lock` only; it never audits the root package's stdlib floor at all (its VER002 variant, `warnLockPackageFloors`, checks *locked dependencies'* floors against the binary). Nothing in the codebase writes the user's working `ailang.toml` today — the only in-place manifest rewriter is publish-time path-dep rewriting (`internal/pkg/publish_rewrite.go`), which operates on staged publish copies.

**Impact:**
- Any agent or author following the diagnostic verbatim under-fixes, then pays a second edit-verify cycle per additional under-scoped module. The reporter (an agent session) did exactly this twice in one package.
- Worse for agents than humans: an agent has no prior to tell it the number is target-scoped; the message says "[package] ailang", so the wrong number reads authoritative.
- Package mode (`--package-dir`/`--package`) — the spelling the docs and `m-cli-unified-package-flag` steer agents toward — silently omits the warning entirely.

**Root cause (one, shared by all four surfaces):** the audit scope is the check's *target set* instead of the floor's *own scope* (the package). The fix line therefore answers "what floor covers what I just checked" instead of "what floor covers this package" — and only the second question is the one `[package] ailang` asks.

## Goals

**Primary Goal:** VER002's audit and `Fix:` line are computed at package scope in **every** check surface (single file, multi-file, plain directory, `--package-dir`), and `ailang check --fix` writes that package-wide floor into `ailang.toml` as a verified, raise-only, atomic edit.

**Success Metrics:**
- The reporter's fixture: `ailang check cli.ail` on the two-module package names `">=0.31.0"` on the first application (acceptance test).
- `ailang check --fix cli.ail` writes `ailang = ">=0.31.0"` into `ailang.toml` with every other byte of the file unchanged, and the immediately following `ailang check cli.ail` emits no VER002.
- `ailang check --package-dir .` on the fixture emits the package-wide VER002 advisory (previously silent).
- The write never lowers a floor, never acts on an unparseable/unsupported floor constraint, and never rewrites the manifest when the spelling is unrecognized (each a failing test).
- Existing tests pass unchanged where behavior is not deliberately fixed (single-file packages, VER001, VER003, lock bytes).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: The floor audit and `Fix:` line are always **package-wide**; the violation *listing* stays scoped to the check's target set, and the warning still fires only when a checked target itself violates | Fixes the reported bug at the root (scope of the audit) without turning every file check in a violating package into a warning — the noise/breadth trade is the actual policy content | human (design review) | design | med |
| D2: The auto-write lives in **`ailang check --fix`**; `ailang lock` gains the advisory only and still writes only `ailang.lock` | The reporter offered two homes. `--fix` is the established mechanical-fix lane (compiler-verified, opt-in); keeping `lock` from authoring the manifest preserves its "resolve deps, write lock" contract and the 1.x stability posture that the manifest is user/tool-fix-authored, not resolution-authored | human (design review) | design | med |
| D3: The write is a **surgical key rewrite** — section-anchored regex on the `ailang = "…"` key under `[package]`, re-parse + `Validate` + asserted parsed value, atomic temp+fsync+rename via `writeFileAtomic`; refuse loudly on unrecognized spelling or unsupported current constraint; never re-serialize the whole manifest | Decides between byte-preserving surgical edit and `toml.Encode` re-serialization (which destroys comments/ordering); and between silent skip and loud refusal on the unsupported spellings — a No-Silent-Fallbacks call, not an implementation detail | agent | design | low |
| D4: The write is **raise-only** — if the suggested floor is ≤ the current floor the fix is a no-op (floor already satisfied at package scope), and it is an error to attempt a write that would lower | A tool that "fixes" a manifest by weakening the author's floor would be a silent authority violation; the comparison rule must be stated, not inherited | agent | design | low |
| D5: `--fix` with `--package-dir` stays refused (existing behavior, `cmd/ailang/commands_language.go:495`); `ailang check --fix <dir>` (aggregate mode) is the package-scoped spelling, and the refusal message already points there | Whether to widen `--fix` into package mode is entangled with the flag-family work in [m-cli-unified-package-flag](../v1_2_0/m-cli-unified-package-flag.md); doing it here doubles the touched surface for no measured need | agent | design | low |
| D6: Violations a floor raise cannot fix (removed-in-range renames, unknown symbols) do **not** block the floor write, but are re-reported after it with their replacement/manual-fix text | Whether the floor write is all-or-nothing decides whether a package with one rename needed and five floor gaps gets its floor fixed in one pass or blocked on an unrelated manual edit | agent | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [x] D1 — package-wide audit/listing scope split (confirmed in this doc; flag at design review if rejected)
- [x] D2 — write home is `check --fix`, not `ailang lock` (the one deliberate narrowing of the reporter's ask; ratify at design review)
- [x] D3 — surgical rewrite mechanics (matches `publish_rewrite.go` precedent + `writeFileAtomic`)
- [x] D4 — raise-only semantics
- [x] D5 — `--fix`×`--package-dir` refusal preserved
- [x] D6 — non-blockable residual violations

## Conflict Surface

This change touches `cmd/ailang/` check dispatch and `internal/pkg/` manifest handling — CLI surface, not parser/typechecker positions. The conflict surface is the **check-mode × flag matrix**, enumerated from the dispatch code:

| Surface | Today (verified) | After |
|---|---|---|
| `check f.ail` (single file in a package) | warns on f.ail's violations; Fix = per-file floor | warns on f.ail's violations (gate unchanged); Fix = package floor; `--fix` writes it |
| `check f.ail` (file outside any package) | no warning (no manifest) | unchanged |
| `check a.ail b.ail …` (multi-target) | one warning from `roots[0]` only, first target's violations + floor | one warning **per distinct package** among targets; listing = union over checked targets; Fix = that package's floor |
| `check dir/` (plain directory) | package-wide listing + floor (already correct) | unchanged behavior; wording gains the explicit scope counts |
| `check --package-dir D` / `check --package D` | **no warning at all** | package-wide listing + floor, gated on `!jsonFlag && !quietFlag` like every other VER002 surface |
| `check --fix f.ail` / `check --fix dir/` | per-file source TextEdits only | additionally: one package-scoped floor write per invocation (D2–D6) |
| `check --fix --package-dir D` | refused, exit 2 | refused, exit 2 (D5 — unchanged) |
| `check --json` / `--quiet` / `--format agent` | VER002 suppressed via `AILANG_QUIET_WARNINGS` and `!jsonFlag && !quietFlag` gating | suppression preserved; the `--fix` write still applies (it is an explicit user request) but its result line renders in human mode only — JSON rendering of manifest edits is a Deferred Decision |
| `ailang lock` | writes `ailang.lock`; VER002 only for *locked deps* vs binary | additionally prints the root package's stdlib-floor advisory (package-wide, non-fatal, human output) whose Fix line points at `ailang check --fix`; writes nothing to `ailang.toml` |
| `ailang run` / `ailang test` package modes | no VER002; hard VER003 when binary < floor | unchanged (Non-Goal) |

**What deliberately changes (intentional behavior changes):** the version named in the `Fix:` line of per-file and multi-file VER002 warnings becomes the package-wide floor (higher than before whenever a sibling module imports a newer stdlib name); `--package-dir` mode gains a warning it previously omitted; multi-target checks can emit one warning per package instead of one total.

**What MUST NOT change:** the warning code (`VER002`), its stderr/non-fatal character, the per-violation `FormatViolation` line text, VER001/VER003 behavior, lock file bytes, the refusal `--fix`+`--package-dir`, and the satisfied-floor case (no warning when nothing in scope violates).

**Regression fixtures (existing tests that pin the touched behavior — all verified present):**
- `cmd/ailang/pkg_floor_test.go:139` `TestFloorCheckWarningVER002` — single-file package: per-file floor == package floor, so the asserted `v0.60.3`/`">=0.60.3"` must keep passing **unmodified** (it is the D1 gate: a one-module package's Fix line must not gain noise).
- `cmd/ailang/pkg_floor_test.go` `TestFloorPackageDirRunVER003` — VER003 refusal shape unchanged.
- `cmd/ailang/pkg_floor_test.go` `TestFloorLockPackageWarnings` — lock's dep-floor warnings unchanged.
- `internal/pkg/stdlibfloor_test.go` `TestAuditStdlibFloor` / `TestKnownAnswerFloorChecks` (`internal/stdlibhistory/history_test.go`) — audit and floor arithmetic unchanged.

## Solution Design

### Overview

One rule fixes all four surfaces: **the audit and the Fix line are computed at the floor's own scope (the package); the listing and the fire-gate stay at the check's target scope.** Then `check --fix` gains a package-scoped, raise-only, atomic manifest write derived from that same audit.

### Architecture

**Components:**

1. **Package-scoped warning** (`cmd/ailang/check_skew.go`). Replace `floorWarning(target string)` with a pure, testable helper over a target list:

   ```
   floorWarningsForTargets(targets []string) []string
   ```

   - Resolve the manifest dir per target (`findManifestDir`, walk-up, existing).
   - Group targets by manifest dir; for each distinct package: audit **all** package modules once (`pkg.AuditStdlibFloor(pkgDir, floor)` — the same call the directory path already uses).
   - Split violations: *in-scope* (belong to a checked target — file targets match `Violation.File`, a directory target expands to the files under it) vs *package-wide* (all).
   - Fire one warning per package with `len(in-scope) > 0` (a clean file in a violating package stays silent, as today).
   - Listing: in-scope violations, existing `FormatViolation` lines.
   - Fix line: `stdlibhistory.MaxSuggestedFloor(package-wide violations)` — one line per warning, phrased to state both scopes:
     ```
     WARNING VER002 (stdlib-floor): <pkg> declares ailang = "<floor>", but <k> stdlib import(s) in the checked target(s) exceed that floor (<n> package-wide):
       - <per-violation FormatViolation lines, unchanged>
       Fix: raise [package] ailang to "<package-wide floor>" in ailang.toml — the floor over ALL modules of <pkg> (or run: ailang check --fix <first-target>).
     ```
     When `k == n` (single-file packages, directory checks) the parenthetical is omitted and the message is byte-comparable to today's apart from the new tail — `TestFloorCheckWarningVER002` passes unmodified.

2. **Call-site wiring** (four surfaces):
   - `cmd/ailang/check.go:159` — single-file path: `floorWarningsForTargets([]string{filename})`.
   - `cmd/ailang/check.go:615` — aggregate path: `floorWarningsForTargets(roots)` (replaces the single `roots[0]` call).
   - `cmd/ailang/check_package.go` — package mode: `floorWarningsForTargets([]string{absDir})`, gated on `!jsonFlag && !quietFlag`, printed after the manifest banner so the warning names real state before per-file results.
   - `cmd/ailang/pkg_commands.go` (`pkgLockCommand`, after `warnLockPackageFloors`, line ~565): same call on `cwd`, human output only — the advisory; lock itself never writes.

3. **Manifest floor write** (`internal/pkg/manifest_floor.go`, new — lives beside `stdlibfloor.go` and `publish_rewrite.go` so the audit and the write share a package):
   ```
   // RaisePackageFloor rewrites [package] ailang in pkgDir/ailang.toml to newFloor.
   // Returns oldFloor, newFloor and whether a write happened. Raise-only: a
   // newFloor <= current is a reported no-op; unsupported current spellings,
   // missing keys, or unrecognized formatting are loud errors (no silent skip,
   // no whole-file re-serialization).
   func RaisePackageFloor(pkgDir, newFloor string) (raised bool, oldFloor string, err error)
   ```
   Mechanics (D3/D4), in order:
   - `LoadManifest` → current floor; parse **both** floors with the existing constraint rule set (only `>=X.Y.Z`, plus `dev`/`unknown` skip — mirror `stdlibhistory.parseFloorConstraint`; the ledger's suggested floors are always `>=X.Y.Z`).
   - Compare first: `newFloor ≤ current` → return `raised=false, oldFloor=current, nil`. Never write on equality.
   - Section-anchored surgical edit: within the `[package]` table (from the header to the next table header or EOF), replace the `ailang = "…"` key. Exactly one match required; zero or >1 matches → error naming the file and the expected spelling (a `# ailang =` comment must not count — the anchor is a key at line start, and the re-parse assertion below catches any regex overreach, the same comment-hiding defense `publish_rewrite.go` uses for path deps).
   - Re-parse the candidate text (`toml.Unmarshal`) → `Validate()` → assert `Package.AILANG == newFloor`, else refuse.
   - `writeFileAtomic` (temp file in the same dir, fsync, rename — `internal/pkg/atomic_write.go`, the same discipline `LockFile.Save` uses; M-PKG-PARALLEL-AGENTS V12).

4. **`--fix` wiring** (`cmd/ailang/check_fix.go` + the two fix call sites `check.go:172,655`):
   - Once per invocation when `checkFixMode` (not per file): `findManifestDir` → package audit → `MaxSuggestedFloor` over package-wide violations → `RaisePackageFloor`.
   - No suggested floor (e.g. only unknown-symbol violations carry none) → print the residual violations, write nothing.
   - After the write (D6): re-run the audit and print any violations a floor raise cannot resolve — removed-in-range names (with their replacement text from `FormatViolation`) and unknown symbols — as `⚠ N remaining violation(s) a floor raise cannot fix:` lines. The check's overall pass/fail is untouched (VER002 stays advisory).
   - Output (human mode):
     ```
     ✓ Raised [package] ailang ">=0.9.5" → ">=0.31.0" in ailang.toml (VER002 stdlib floor, package-wide)
     ```
   - Exact placement within the `--fix` flow (before vs after per-file source edits) is implementer latitude — it cannot affect the compile, since the floor is advisory in `check`.

### Implementation Plan

**Phase 1: Package-scoped audit + warning** (~1 day)
- [ ] Refactor `floorWarning` → `floorWarningsForTargets` (pure; keep the old name as a thin wrapper if a call site needs it)
- [ ] Wire the four call sites (`check.go` ×2, `check_package.go`, `pkg_commands.go` lock advisory)
- [ ] Extend `cmd/ailang/pkg_floor_test.go`: two-module fixture (the reporter's shape); per-file Fix line = package floor; multi-target union listing + per-package warnings; `--package-dir` warning; clean-file-in-violating-package stays silent

**Phase 2: Manifest floor write** (~1 day)
- [ ] `internal/pkg/manifest_floor.go` (`RaisePackageFloor`) with raise-only, single-match, re-parse-validate, atomic-write semantics
- [ ] `internal/pkg/manifest_floor_test.go`: happy path (byte-preserving outside the key: comments, ordering, other tables unchanged), no-op on equal floor, error on lowering attempt (call-level), missing key, ambiguous match, unsupported current constraint (`^0.9.5`), comment-only false match, write is atomic (file mode/content assertions mirroring `atomic_write_test`-style checks)

**Phase 3: `--fix` wiring + end-to-end** (~1 day)
- [ ] Once-per-invocation floor fix in `checkFixMode`; residual-violation reporting (D6); refusal matrix unchanged (`--package-dir` × `--fix` still exit 2)
- [ ] CLI-level test: `check --fix` on the two-module fixture writes `>=0.31.0`, next `check` is VER002-clean; `--fix` with satisfied floor writes nothing
- [ ] `make fmt`, `make test`, `make check-boundaries` (additive `cmd/ailang` → `internal/pkg` direction, already legal)

### Files to Modify/Create

**New files:**
- `internal/pkg/manifest_floor.go` — `RaisePackageFloor` surgical rewrite (~110 LOC)
- `internal/pkg/manifest_floor_test.go` (~180 LOC)

**Modified files:**
- `cmd/ailang/check_skew.go` — `floorWarningsForTargets` refactor (~70 LOC delta)
- `cmd/ailang/check.go` — two call sites (~10 LOC)
- `cmd/ailang/check_package.go` — package-mode advisory (~8 LOC)
- `cmd/ailang/pkg_commands.go` — lock advisory (~6 LOC)
- `cmd/ailang/check_fix.go` — floor-fix pass + residual reporting (~60 LOC)
- `cmd/ailang/pkg_floor_test.go` — two-module fixtures + new cases (~120 LOC)
- `changelogs/v0.32-current.md` — VER002 scope fix + `--fix` capability entry (docs elsewhere have no VER002 references — verified)

## Examples

### Example 1: The reporter's package, checked per file (Before/After, live-verified Before)

`sunholo/auth_server`, floor `ailang = ">=0.9.5"`, `cli.ail` imports `std/io (eprintln)` (introduced v0.27.0), `types.ail` imports `std/json (jint)` (introduced v0.31.0).

**Before (live, v1.4.1 binary, verbatim):**
```
$ ailang check cli.ail
WARNING VER002 (stdlib-floor): sunholo/auth_server declares ailang = ">=0.9.5", but 1 stdlib import(s) exceed that floor:
  - std/io.eprintln (cli.ail:2) requires AILANG >=0.27.0 — …
  Fix: raise [package] ailang to ">=0.27.0" in ailang.toml.
$ # …set 0.27.0, re-check types.ail, get told 0.31.0, edit again…
```

**After:**
```
$ ailang check cli.ail
WARNING VER002 (stdlib-floor): sunholo/auth_server declares ailang = ">=0.9.5", but 1 stdlib import(s) in the checked target(s) exceed that floor (2 package-wide):
  - std/io.eprintln (cli.ail:2) requires AILANG >=0.27.0 — …
  Fix: raise [package] ailang to ">=0.31.0" in ailang.toml — the floor over ALL modules of sunholo/auth_server (or run: ailang check --fix cli.ail).
```

### Example 2: `ailang check --fix cli.ail` on the same package

**Before:** `--fix` applies source TextEdits only; the manifest edit is manual.

**After:**
```
$ ailang check --fix cli.ail
✓ Raised [package] ailang ">=0.9.5" → ">=0.31.0" in ailang.toml (VER002 stdlib floor, package-wide)
✓ No errors found!
$ ailang check cli.ail && ailang check --package-dir .
✓ … (no VER002 on any surface)
```

`ailang.toml` afterwards differs from before in exactly one value: `ailang = ">=0.31.0"` — comments, ordering, and every other table byte-identical.

### Example 3: A package that also needs a rename (D6)

`old.ail` imports `std/list (nth_or)` (removed in v1.0.0, replacement `nthOr`), `new.ail` imports `std/json (jint)`:
```
$ ailang check --fix .
✓ Raised [package] ailang ">=0.9.5" → ">=1.0.0" in ailang.toml (VER002 stdlib floor, package-wide)
⚠ 1 remaining violation a floor raise cannot fix: std/list.nth_or (old.ail:2) — removed in v1.0.0; rename to nthOr (see replacement)
```
The floor write still happens; the rename is surfaced, not swallowed.

## Success Criteria

- [ ] Reporter's two-module fixture: `floorWarningsForTargets([]string{cli})` names `">=0.31.0"` (unit test, exact fixture from Example 1)
- [ ] `ailang check --package-dir .` on the fixture emits VER002 (unit test over `floorWarningsForTargets`; CLI-level if infra is cheap)
- [ ] `check --fix` on the fixture: `RaisePackageFloor` called with `">=0.31.0"`, written file re-parses, `Validate` passes, non-key bytes unchanged (unit + integration)
- [ ] Raise-only: equal/lower suggested floor → no write (test); manual lowering call → error (test)
- [ ] Loud refusals: missing `ailang` key, ambiguous match, `^0.9.5`-style current constraint → error, file untouched (tests)
- [ ] D6: mixed fixture (Example 3) → floor written AND residual rename reported (test)
- [ ] `TestFloorCheckWarningVER002` passes **unmodified** (single-file package unchanged)
- [ ] Multi-target check: one warning per distinct package; union listing; package-wide Fix (test)
- [ ] Lock: advisory printed, `ailang.lock` bytes unchanged (existing lock tests + one new assertion)
- [ ] All tests passing (`make test`), `make fmt` clean, `make check-boundaries` clean
- [ ] Changelog entry added

## Testing Strategy

**Unit tests:**
- `floorWarningsForTargets` (pure function, no I/O to stderr): scope split, fire-gate, per-package grouping, Fix-line arithmetic, degenerate cases (no manifest, `dev`/`unknown` floor, non-`.ail` target, vanished file).
- `RaisePackageFloor`: every refusal path; byte-preservation (compare full file before/after outside the key); atomicity is inherited from `writeFileAtomic` and asserted by content, not by racing.

**Integration tests:**
- CLI-level: `check --fix` end-to-end on a temp package (reuse the `writeFloorFixturePkg` helper, extended to multiple modules), then a clean re-check. Follow the existing `pkg_floor_test.go` style of calling the command-layer functions directly; escalate to binary-invocation tests only if a flag-dispatch behavior needs pinning.

**Manual testing:**
- The reporter's package shape in a real checkout: per-file check, dir check, `--package-dir` check, `lock`, `--fix`, re-check — five commands, one expected warning-free end state.

## Deferred Decisions

The following are intentionally left open for the implementer:

- Helper/file naming (`floorWarningsForTargets`, `manifest_floor.go`, `RaisePackageFloor`) — agent may choose, keeping names consistent with `check_skew.go`/`publish_rewrite.go` conventions.
- Exact wording of the new Fix-line tail and the `--fix` result line — agent latitude, provided the VER002 code, first-line contract, and `FormatViolation` per-violation text stay stable, and the line keeps naming both scopes and the `--fix` spelling.
- Placement of the floor pass within the `--fix` flow (before/after per-file source edits) — agent may choose.
- Whether `check --json` gains a structured field for the applied floor fix — agent may defer to a follow-up; human output is the v1.5.1 contract.
- Whether the lock advisory deduplicates against a future `lock --check` JSON mode — agent may choose (currently `--json` exists only for `--refresh-checkpoints --dry-run`).

## Non-Goals

**Not attempted in this feature:**
- **`ailang lock` writing `ailang.toml`** — deliberately rejected (D2). Lock's contract is "read manifest, write lock"; the reporter's "(or `ailang lock`)" alternative is answered with an advisory instead. Revisit only with a stability-promise review.
- **VER002 on `run`/`test` package modes** — they already hard-refuse when the *binary* is below the floor (VER003, `checkPackageDirFloor`); the *stale stdlib floor* advisory is a check/lock concern. Future Work if friction appears there.
- **Removing the `--fix` × `--package-dir` refusal** — owned by the flag-family work in [m-cli-unified-package-flag](../v1_2_0/m-cli-unified-package-flag.md); `check --fix <dir>` is the working spelling today.
- **Changing `MaxSuggestedFloor` arithmetic or `FormatViolation` text** — the floor computation and per-symbol lines are correct as shipped; only their *scope* was wrong.
- **Auto-fixing removed/renamed imports** — that is the IMP010 suggestion lane ([m-imp010-typed-suggestions](m-imp010-typed-suggestions.md)); this doc only surfaces the residual after the floor write.
- **Whole-manifest `toml.Encode` writing** — rejected outright (destroys comments/ordering); surgical edit only.

## Timeline

**Day 1** (~6h): Phase 1 — package-scoped warning, four call sites, warning tests.
**Day 2** (~6h): Phase 2 — `RaisePackageFloor` + refusal-path tests.
**Day 3** (~5h): Phase 3 — `--fix` wiring, end-to-end tests, changelog, `make test`/`fmt`/`check-boundaries`.

**Total: ~17h raw; ~3 days with the 2× buffer on integration testing.** Small enough to run as a single sprint task (no swarm needed).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Section-anchored regex overreaches (matches an `ailang =` key in a comment, a nested table, or a second `[package]`-like header) | High — wrong byte edited in a user-authored file | Single-match requirement + re-parse + `Validate` + asserted parsed value (the `publish_rewrite.go` defense, V34 precedent); any doubt → loud error, file untouched |
| Single-file checks now parse the whole package (audit cost O(package) instead of O(1 file)) | Low | One lexer+parse pass per module, no type check — the same cost `check <dir>` already pays; parent doc measured the audit as cheap by construction. Acceptable; if a package is huge this is still bounded by its own source count |
| Behavior change surprises scripts that scraped the old per-file number from the Fix line | Med | The VER002 code, first line, and per-violation lines are stable; only the version named becomes the correct one. Changelog entry calls it out as a fix, not a break |
| `--fix` writes a manifest the user did not expect | Med | `--fix` is explicit opt-in, raise-only, prints exactly what changed, and never touches the file when the floor is already satisfied — matching the quickfix lane's contract |
| Multi-package target lists emit several warnings | Low | That is the correct behavior (one per package); today's single warning was simply wrong for every package after the first |

## Related Documents

**Implemented (may inform design):**
- [m-pkg-version-floor-contract.md](../v1_1_0/m-pkg-version-floor-contract.md) — the parent design: VER002's creation, severity table (D2), the ledger, `MaxSuggestedFloor`. This doc is its scope-correctness follow-up; the auto-search failed to surface it (keyword noise), found by reading `check_skew.go`'s motivating comments and grepping `design_docs/` for `VER002`.
- [m-pkg-parallel-agents.md](../v0_63_0/m-pkg-parallel-agents.md) — the atomic-write rationale (V12) inherited by the manifest write.

**Planned (check for overlap):**
- [m-cli-unified-package-flag.md](../v1_2_0/m-cli-unified-package-flag.md) — owns the `--package`/`--package-dir` flag family; D5 defers the `--fix`×`--package-dir` question there.
- [m-imp010-typed-suggestions.md](m-imp010-typed-suggestions.md) — the rename-suggestion lane that Example 3's residual reporting hands off to.

*(The create script's auto-populated SimHash/neural matches — `m-process-subcmd-allowlist` (1.00), `m-dx-relative-imports` (0.95), `m-ai-provider-surface-v1-2` (0.95), etc. — are keyword noise for this query; the real topical match above was found manually.)*

## References

- [Design Axioms](/docs/references/axioms) — the 12 non-negotiable principles
- `cmd/ailang/check_skew.go` — VER002 producer (`floorWarning`), VER001 sibling
- `internal/pkg/stdlibfloor.go` — the audit; `internal/stdlibhistory/history.go` — the ledger, `MaxSuggestedFloor`, `FormatViolation`
- `internal/pkg/publish_rewrite.go` — surgical-manifest-rewrite precedent; `internal/pkg/atomic_write.go` — atomic write discipline
- `cmd/ailang/pkg_floor_test.go` — existing floor test fixtures and contracts

## Verification Log

Every load-bearing claim above was checked against the live binary (v1.4.1 prebuilt, `/usr/local/bin/ailang` — the working tree has no Go toolchain in this session environment; `floorWarning`, the audit, and the ledger are unchanged in the tree at v1.5.0-dirty, verified by reading the code paths below) and against this tree's code and data:

| # | Claim | Evidence |
|---|-------|----------|
| 1 | Per-file check gives per-file floor: `check cli.ail` → `Fix: raise … ">=0.27.0"` | Live transcript (fixture: floor `>=0.9.5`, `cli.ail` imports `std/io (eprintln)`) |
| 2 | Sibling file gives a different floor: `check types.ail` → `">=0.31.0"` | Live transcript, same fixture (`types.ail` imports `std/json (jint)`) |
| 3 | `check --package-dir .` emits **no** VER002 | Live transcript (no VER002 in output); `cmd/ailang/check_package.go:22` has no `warnStdlibFloor` call (read); grep: `warnStdlibFloor` call sites are `check.go:159,615` only |
| 4 | `check .` (plain dir) gives the combined floor `">=0.31.0"` | Live transcript (2 imports listed, `Fix: … ">=0.31.0"`) |
| 5 | Multi-target mode audits first target only: `check cli.ail types.ail` → 1 import, `">=0.27.0"` | Live transcript; `check.go:615` calls `warnStdlibFloor(roots[0])` once (read) |
| 6 | Ledger rows: `std/io.eprintln` introduced v0.27.0; `std/json.jint` introduced v0.31.0 | `internal/stdlibhistory/data/stdlib-history.json` (827 rows; both rows read programmatically) |
| 7 | `floorWarning` audits only the named file for `.ail` targets | `cmd/ailang/check_skew.go:167` — `AuditStdlibFloorFiles(pkgDir, floor, []string{abs})` (read) |
| 8 | `Fix:` line = `MaxSuggestedFloor(viols)` over the audited set only | `cmd/ailang/check_skew.go:179-181` (read) |
| 9 | `MaxSuggestedFloor` skips violations without `SuggestedFloor` (unknown-symbol carries none; before-floor and removed-in-range do) | `internal/stdlibhistory/history.go:292-296, 196-235` (read) |
| 10 | `ailang check --fix` exists and applies per-file source TextEdits only; refused with `--package-dir` (exit 2) pointing at `check --fix <dir>` | `cmd/ailang/commands_language.go:435,495-497`; `internal/quickfix/quickfix.go` (read); `check.go:172,655` per-file `runCheckFix` loop (read) |
| 11 | Nothing writes the user's working `ailang.toml` today; the only in-place manifest rewriter is publish-staging path-dep rewriting (`publish_rewrite.go`, surgical regex + re-parse + `os.WriteFile`) | grep `ManifestFile`/`toml.Encode`/`Write` over `internal/pkg` + `cmd/ailang`: only `publish_rewrite.go:25`; callers are `pkg_publish.go:218` and `publish_stage.go:21` (publish/staging copies) (read) |
| 12 | `ailang lock` writes only `ailang.lock` and never audits the root package's stdlib floor (its VER002 checks locked *deps* vs binary) | `cmd/ailang/pkg_commands.go:459-606` read; grep `AuditStdlibFloor` → only `check_skew.go:165,167` and `pkg_quality.go:115` (publish gate) |
| 13 | An atomic-write helper exists in `internal/pkg` (`writeFileAtomic`: temp + fsync + rename) and is already used by `LockFile.Save` | `internal/pkg/atomic_write.go` (read); `lockfile.go:121`, `lease.go:309` |
| 14 | Floor constraints: only `>=X.Y.Z` supported; `dev`/`unknown` skip the check | `internal/stdlibhistory/history.go:456-473` (`parseFloorConstraint`); `stdlibfloor.go:18-20` |
| 15 | `TestFloorCheckWarningVER002` is a single-file-package test asserting `v0.60.3` and `">=0.60.3"` — unaffected by package-wide scoping | `cmd/ailang/pkg_floor_test.go:139-153` (read; fixture = one `core.ail`) |
| 16 | `check --package-dir` mode runs `checkPackageWithContext`, distinct from the aggregate path | `cmd/ailang/commands_language.go:493-500` (read) |
| 17 | No docs page mentions VER002 (changelog entry is the only doc surface to update) | grep `VER002` over `docs/` → empty |
| 18 | Negative-existence: no `check --fix` JSON field for manifest edits exists today (hence Deferred, not extension) | `internal/quickfix/quickfix.go` `TextEdit` has `File` = source file; no manifest edit type (read) |

## Future Work

- **VER002 advisory on `run`/`test` package modes** if agents hit stale-floor IMP010s there (see Non-Goals for why not now).
- **Structured `--json` reporting of applied manifest fixes** (deferred decision above).
- **`ailang init` / `ailang add` suggesting the floor at creation time** — the audit already computes it; only the creation-path wiring is missing.
- Revisit D2 if a future stability-promise review wants lock to own manifest ratcheting.

---

**Document created**: 2026-12-23
**Last updated**: 2026-12-23
