# `ailang fmt --check .` exits 2 with `read .: is a directory` while sibling commands accept a package directory

- **Date**: 2026-12-29
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `is a directory` (internal/, cmd/), `fmt --check`, `package-dir`, `m-cli-unified-package-flag`, `ailang fmt` in `docs/docs/reference/cli.md`
- **Verified at**: v1.8.0 (`62b6b16`), first-party: `ailang fmt --check .` → `Error: .: read .: is a directory`, exit 2; `ailang fmt --check <dir>` fails identically for any directory; `ailang fmt --package-dir .` → `flag provided but not defined: -package-dir`.

**The mechanism.** `cmd/ailang/fmt.go` never handles directories: `runFmtCommand` passes raw `fs.Args()` straight to `fmtStdout` (exactly one file, enforced) / `fmtCheck` / `fmtWrite`, and every path lands in `formatOne` → `os.ReadFile`, which fails on a directory with `read .: is a directory` (exit 2, operational). There is no walk, no glob, no package mode, and `ailang fmt` does not read `ailang.toml` at all — so the "or `--package .`" half of the ask is a different mechanism than the one `check`/`test` use.

**Prior art found, and why this is not a duplicate.** `design_docs/planned/v1_2_0/m-cli-unified-package-flag.md` (unify `--package-dir` across `run`/`check`/`test`/`verify`, source issue #2612 — `--package-dir` is live on `check` at v1.8.0) is adjacent prior art, but `ailang fmt` appears in it **zero times**; its scope is manifest-governed package invocations, and fmt is a per-file tool with no manifest concept. Accepting a directory here means a **file walk** (gofmt-style), not a package context. The gap is real and unclaimed.

**Why design-doc, not direct-fix.** The rubric is enough (rows 5/6: well past 2 lines, and `fmt.go` + help text + tests), but the real reason is row 3 — at least three acceptable shapes, materially different for CI users:

1. **Positional directory walk** (gofmt-style): expand each directory arg to its `.ail` files (sorted, deterministic — required because `--check` exit 1 and `--write` output must not depend on fs order). Open questions: recursive or top-level only? symlink/hidden-dir policy? a directory containing zero `.ail` files — error (fail-closed, fits this CLI's philosophy) or silent no-op? how does the walk interact with `--write`'s validate-ALL-then-write atomicity guarantee (`fmtWrite` preflights every input before touching any)?
2. **`--package-dir <dir>` alias** for symmetry with the four commands that now have it — but fmt would need to define what "package" means when it never consults the manifest.
3. **Both**: accept a positional directory AND add the flag, matching where the CLI surface is converging.

Each choice is one a reviewer could disagree with, so it is not a 2-line fix.

**Cost note for whoever picks it up:** this is the friction that makes `ailang fmt --check .` unusable in CI at repo root — today every wrapper must build its own file list (`docs/docs/reference/formatter.md` already documents wrappers around `fmt --write`), so fixing it removes a hand-rolled step from every external harness.
