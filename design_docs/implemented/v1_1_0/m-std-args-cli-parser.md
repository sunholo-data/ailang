# M-STD-ARGS-CLI-PARSER: Shared Pure CLI Argument Parser (`std/args` vs `sunholo/args`)

**Status**: Planned
**Target**: v1.1.0
**Priority**: P2 (Medium — eliminates duplicated hand-rolled CLI flag parsing across packages and gives agents a single verified idiom)
**Estimated**: ~4–6 hours (1 milestone, pure AILANG + contracts + tests)
**Source**: `inbox_1796474887937_48956f77` (2026-12-05, `sunholo/filecrm` — "No shared CLI argument parser (`std/args`?)")

## Problem

Every CLI package in AILANG hand-rolls argument parsing over `std/env.getArgs() -> [string] ! {Env}`:
- `sunholo/filecrm` (`cli.ail`) carries ~20 lines of `flag`/`flags`/`hasFlag`/`positional`.
- Decision Budget tools and other CLI packages carry separate copies with subtly diverging edge-case semantics (e.g., whether a bare `--apply` consumes the next token, how `--` stops flag parsing, how unknown flags or missing values are reported, and which positional token is the target path).
- `ailang search cli` and `ailang search args` return nothing, and `ailang docs --all-functions args` surfaces only `std/env.getArgs() -> [string] ! {Env}`.

## Current Code & Placement Decision

Verified against `origin/feat/v1.1.0-wave2-ai-stdlib` (`12cc56f29`):
- **`std/env.ail`** (`stable` in `std/STABILITY.toml`): exports `getArgs() -> [string] ! {Env}` (line 43), returning the argument list excluding the program name.
- **`std/map.ail`** (`stable`): exports `Map[k, v]`, `empty`, `insert`, `lookup`, `keys`, `fromList`.
- **`std/result.ail`** (`stable`): exports `Result[a, e]`, `Ok`, `Err`.
- **`std/option.ail`** (`stable`): exports `Option[a]`, `Some`, `None`.
- **`std/list.ail`** and **`std/string.ail`** (`stable`): pure list and string operations (`startsWith`, `split`, `join`, `concat`, `length`, `reverse`, `elem`).
- **No Go builtins required**: an argument parser over `[string]` is 100% pure AILANG. It needs zero runtime changes, zero VM builtin adapters, and zero effect capabilities.

### Placement Recommendation: `std/args` (`experimental`) vs Registry Package (`sunholo/args`)

| Criterion | `std/args` (`experimental` in `std/STABILITY.toml`) | Registry package `sunholo/args` |
|---|---|---|
| Zero-dependency availability (scripts, single-file CLIs, evals) | Works immediately with `import std/args` (no `ailang.toml` / `ailang lock` needed) | Requires package manifest + lockfile + registry access |
| Discoverability for agents | Visible in `ailang docs --list` and `ailang docs --all-functions` | Requires `ailang search args` |
| Maintenance / core surface | Adds 1 pure `.ail` file (~150–200 LOC), 0 Go code, 0 builtins | Keeps stdlib surface smaller; ships independently of AILANG releases |
| Stability commitment | Starts `experimental` in `std/STABILITY.toml` (free to refine before promoting to `stable`) | Semver-versioned in registry |

**Recommendation**: Ship as **`std/args`** marked **`experimental`** in `std/STABILITY.toml`. Because `std/env.getArgs()` is already `stable` in stdlib, single-file AILANG CLI scripts (`ailang run --caps Env tool.ail -- --dir ./out --verbose`) cannot import registry packages without creating a full package project. A ~180-line pure `.ail` module in `std/args.ail` adds zero Go complexity, zero bytecode VM surface, and makes CLI flag parsing immediately discoverable via `ailang docs std/args` and `ailang docs --all-functions`. (If the team prefers a minimal stdlib surface, the exact same `.ail` module and API below can be published verbatim as `sunholo/args` with zero design changes.)

## Exact Pure API Design (`std/args.ail`)

Pure module (`! {}` on every function) so callers can test and SMT-verify CLI parsing without `Env` capability:

```ailang
module std/args

import std/result (Result, Ok, Err)
import std/option (Option, Some, None)
import std/map (Map, empty, insert, lookup)

-- Flag specification:
--   BoolFlag(name, short, help)      -- presence flag: --verbose / -v (never consumes next token)
--   ValueFlag(name, short, help)     -- single value: --out file / --out=file / -o file (last wins)
--   MultiFlag(name, short, help)     -- repeatable value: --tag a --tag b (preserves order)
export type FlagSpec =
  | BoolFlag(string, string, string)
  | ValueFlag(string, string, string)
  | MultiFlag(string, string, string)
  deriving (Eq)

export type ArgError =
  | UnknownFlag(string)
  | MissingValue(string)
  | UnexpectedValue(string)   -- e.g. --verbose=foo on a BoolFlag
  deriving (Eq)

export type ParsedArgs = {
  positional: [string],
  values: Map[string, string],
  multi: Map[string, [string]],
  bools: [string]
}

-- Core parser: pure, deterministic, single left-to-right pass.
export pure func parse(argv: [string], specs: [FlagSpec]) -> Result[ParsedArgs, ArgError]

-- Convenience accessors (avoid repetitive Map/list boilerplate at call sites).
export pure func hasFlag(parsed: ParsedArgs, name: string) -> bool
export pure func getValue(parsed: ParsedArgs, name: string) -> Option[string]
export pure func getValueOr(parsed: ParsedArgs, name: string, fallback: string) -> string
export pure func getValues(parsed: ParsedArgs, name: string) -> [string]

-- Render deterministic usage/help text from the spec list.
export pure func usage(progName: string, specs: [FlagSpec]) -> string

-- Format an ArgError as a human-readable message.
export pure func formatError(err: ArgError) -> string
```

### Parsing Rules (Deterministic, Unambiguous)

1. **`--` terminator**: The first bare `"--"` token ends flag parsing; every subsequent token (even if it starts with `"-"`) is appended verbatim to `positional`.
2. **Long flags (`--name` and `--name=val`)**:
   - Split on first `"="`.
   - `BoolFlag`: `--name` records `name` in `bools` (deduplicated) and does **not** consume the next token; `--name=val` returns `Err(UnexpectedValue("--name=val"))`.
   - `ValueFlag`: `--name=val` sets `values[name] = val`; bare `--name` consumes the next token (even if it starts with `"-"`, unless no next token exists → `Err(MissingValue("--name"))`). Repeated `ValueFlag` overwrites (last wins).
   - `MultiFlag`: same value rules as `ValueFlag`, appending to `multi[name]` in argv order.
   - Any unrecognized `--foo` returns `Err(UnknownFlag("--foo"))`.
3. **Short flags (`-x`)**:
   - Single-character short names when `short != ""` (matched against `short` field of `FlagSpec`).
   - Same bool/value/multi semantics as long flags, storing results under the canonical long `name`.
   - Bare `"-"` is treated as a positional argument (standard stdin/stdout convention).
   - Negative numbers like `"-1"` or `"-3.5"` are treated as positional when no matching short flag is declared (or after `"--"`).
4. **Positional arguments**: Any token not starting with `"-"` (or bare `"-"`, or any token after `"--"`) is appended to `positional` in order.
5. **Typed `ArgError` + `formatError`**: Returning `Result[ParsedArgs, ArgError]` lets callers match programmatically on error kinds while `formatError` produces ready-to-print stderr messages.

### Contract & Property Invariants

Because `std/args` is 100% pure, we can attach meaningful contracts and property tests:
- `parse([], specs)` always returns `Ok({ positional: [], values: empty(), multi: empty(), bools: [] })`.
- Token accounting invariant (property test / contract on helper): when `parse(argv, specs)` succeeds without `"--"` or `"--k=v"` splitting, `len(positional) + count(bool tokens) + 2 * count(value/multi tokens) == len(argv)`.
- Idempotent flag lookup: `hasFlag(p, name)` agrees with `elem(name, p.bools)`.
- `usage(prog, specs)` contains every declared `--name` and `-short` (when non-empty).

## Implementation Plan

1. **Create `std/args.ail`**: Implement `FlagSpec`, `ArgError`, `ParsedArgs`, `parse`, `hasFlag`, `getValue`, `getValueOr`, `getValues`, `usage`, `formatError` with inline doc comments and contracts.
2. **Register tier & goldens**:
   - Add `"std/args" = "experimental"` to `std/STABILITY.toml`.
   - Update `docs/docs/reference/stability.md` to match (`TestStabilityDocMatchesManifest`).
   - Run stdlib golden update (`make freeze-stdlib` / `.stdlib-golden/args.json`).
3. **Tests**:
   - Add `std/args_test.ail` (or `examples/runnable/args_demo.ail` + Go test in `internal/stdlib/` / `cmd/ailang/`) covering:
     - Empty argv, positional-only, interleaved flags and positionals.
     - `BoolFlag` never consuming the next token (explicitly covering the `sunholo/filecrm` `--apply dir` case).
     - `ValueFlag` (`--k v`, `--k=v`, `-k v`, last-wins overwrite, missing value error).
     - `MultiFlag` (order preservation across repeated flags).
     - `--` terminator and bare `"-"` positional.
     - `UnknownFlag`, `MissingValue`, `UnexpectedValue`.
     - `usage` formatting and `formatError`.
   - Verify identical results under both tree-walking evaluator and `--bytecode --strict-bytecode`.

## Open Questions

1. **Stdlib vs registry**: Confirm `std/args` (`experimental`) is preferred over publishing `sunholo/args` to the registry.
2. **Short flag clusters (`-abc`)**: Not included in v1 to keep parsing unambiguous and simple; confirm whether single-flag `-a -b` is sufficient for v1.1.0.
