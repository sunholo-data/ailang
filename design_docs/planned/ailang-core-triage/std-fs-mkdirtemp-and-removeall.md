# std/fs: add `mkdirTempResult` and `removeAllResult` for isolated `! {FS}` scratch workspaces

- **Date**: 2026-12-24
- **Class**: stdlib-gap (`D-6` Symbiosis porting evidence)
- **Recommend**: design-doc
- **Searched**: `mkdirTemp`, `tempDir`, `removeAll`, `removeDirResult`, `MkdirTemp` across `std/fs.ail` and `internal/effects/`
- **Estimate**: ~60–90 lines across `internal/effects/fs*.go`, `std/fs.ail`, and sandbox/deny-pattern tests

## Why

Found while porting `tools/finetune/ai_contract_linter.py` to AILANG (`tools/symbiosis_contract_linter/engine.ail`, Symbiosis Queue Item 9a, `D-6`).

In Python (`ai_contract_linter.py:209`), each candidate Z3/mutation verification runs inside `with tempfile.TemporaryDirectory() as td:`, which atomically creates an OS-unique scratch directory (`os.MkdirTemp`) and recursively removes the entire scratch tree on exit.

In AILANG today, a program narrowed strictly to `! {FS, Process}` or `! {FS, Process, Net}` (without `Env.getPid`, `Clock`, or `Rand`) lacks both primitives in `std/fs.ail`:

1. **No unique scratch directory constructor (`mkdirTempResult`)**: `mkdirResult` fails if the exact path exists and `mkdirAllResult` succeeds silently on an existing path. `tools/symbiosis_contract_linter/engine.ail` had to derive content-addressed paths (`cand_${substring(sha256Hex(...), 0, 16)}`), which works sequentially under a per-invocation `--scratch-dir` but can collide if two concurrent linter invocations check the identical candidate under a shared scratch root.
2. **No recursive tree teardown (`removeAllResult`)**: `removeDirResult` is explicitly single-empty-directory only (for lock release). `engine.ail` (`removeTreeBestEffort`, lines 211–227) had to hand-roll a post-order recursive `listDir` + `removeFileResult` + `removeDirResult` walker (and `copyPkgTree`, lines 179–196).

## Suggested fix

1. Add `export func mkdirTempResult(parentDir: string, prefix: string) -> Result[string, string] ! {FS}` backed by `os.MkdirTemp(resolvedParent, prefix)`, enforcing `AILANG_FS_SANDBOX` and policy write-deny rules on `parentDir` (requiring an explicit `parentDir` rather than implicit `/tmp` when `AILANG_FS_SANDBOX` is set).
2. Add `export func removeAllResult(path: string) -> Result[(), string] ! {FS}` backed by a sandbox- and deny-pattern-checked recursive removal (refusing `""`, `"."`, `"/"`, the sandbox root itself, and any path matching or ancestor-protecting a policy deny pattern, preserving `removeDirResult`'s single-empty-dir semantics for lock release).
