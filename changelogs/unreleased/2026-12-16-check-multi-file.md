### Fixed — `ailang check` checks every path given instead of silently dropping extras (M-CHECK-MULTI-FILE)

`ailang check a.ail b.ail` (and shell globs like `ailang check sim/loop/*.ail`) previously checked only the first positional argument, printed `✓ No errors found!`, and exited 0 even when later files had errors.

- **Multi-path aggregate checking**: `ailang check` now checks every file and directory passed on the command line (mixed files and directories supported, deduplicated in argument order, flags allowed after paths), reports per-file pass/fail and aggregate summary (or one aggregate JSON object under `--json`), and exits 1 if any file fails. Single-target invocations (`check f.ail`, `check <dir>`, `check --package .`, `check --verify f.ail`) remain unchanged.
- **`--fix` in directory and multi-path mode**: `ailang check --fix <dir>` and `ailang check --fix a.ail b.ail` now apply the same compiler-verified mechanical quick-fixes per file instead of silently doing nothing.
- **Loud exit-2 usage errors (migration note)**:
  - `ailang check --package <dir> <extra>` now exits 2 instead of silently ignoring `<extra>`.
  - `ailang check --fix --package <dir>` now exits 2 instead of silently ignoring `--fix` (use `ailang check --fix <dir>` for per-file fixes).
  - `ailang check --strict-bytecode a.ail b.ail` now exits 2 instead of silently dropping `b.ail` (run once per file).
  - Per-file multi-path checking remains independent per file; cross-file duplicate top-level names (MOD007) still require `ailang check --package <dir>`.

