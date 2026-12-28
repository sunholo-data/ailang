# M-CORE4: `std/fs` Metadata, Temp Files, Globs & Streaming Folds

- **Status**: Implementing (Core-4 wired into `std/fs`, `internal/effects`, `internal/builtins`, `internal/vm`, and `bytecode.EffectBuiltinNames`)
- **Target**: `v1.8.0` (`@experimental`, `Since: "v1.8.0"`)
- **Capability**: `! {FS}`
- **Owner**: Core-4 (`std/fs`)

## Problem

Ecosystem packages (`csv`, `duckdb`, large log/data processors) need filesystem metadata, file copy, deterministic globbing, temp-file creation, and bounded streaming line/chunk folds without loading entire files into memory or escaping the `AILANG_FS_SANDBOX` boundary.

## Design

All seven operations are registered as `! {FS}` effect builtins (never pure builtins) and route exclusively through `ctx.fsBackendFor()` (`internal/effects/fs_root.go`, backed by `pkg/fileguard.Root` / `os.Root` when sandboxed, `os.*` when unsandboxed) plus `ctx.fsCheckMutation()` for write protection (`FSReadOnly`, `.git`, `fs_deny_write`).

### Exported `std/fs` API

```ailang
export type FileInfo = { size: int, modTimeMs: int, isDir: bool, isRegular: bool, mode: int }

@experimental
export func stat(path: string) -> Result[FileInfo, string] ! {FS}
export func copyFile(src: string, dst: string) -> Result[int, string] ! {FS}
export func matchGlob(pattern: string) -> Result[[string], string] ! {FS}
export func tempDir() -> string ! {FS}
export func createTemp(dir: string, prefix: string) -> Result[string, string] ! {FS}
export func foldLinesStep[a](path: string, init: a, step: (a, string) -> FoldStep[a]) -> Result[a, string] ! {FS}
export func foldChunksStep[a](path: string, chunkSize: int, init: a, step: (a, bytes) -> FoldStep[a]) -> Result[a, string] ! {FS}
```

### Key Semantics

| Function | Builtin / Effect Op | Notes |
| --- | --- | --- |
| `stat` | `_fs_stat` / `FS.stat` | `mode` is Unix permission bits (`info.Mode().Perm()`); `modTimeMs` is `UnixMilli()`. Errors return `Err(msg)`. |
| `copyFile` | `_fs_copyFile` / `FS.copyFile` | Streams via 32 KiB buffer (`io.CopyBuffer`). Refuses directories, identical src/dst (`os.SameFile`), protected destinations, and transfers exceeding `Env.FSMaxBytes`. Returns `Ok(bytesCopied)`. |
| `glob` | `_fs_glob` / `FS.glob` | Supports Go `path.Match` wildcards (`*`, `?`, `[...]`); no `**`. Unsandboxed uses `filepath.Glob`; sandboxed walks `fileguard.Root.ReadDir` segment-by-segment so symlink escapes fail inside the kernel. Results are sorted with `sort.Strings`. |
| `tempDir` | `_fs_tempDir` / `FS.tempDir` | Unit-argument model (`NumArgs: 1`). Returns `r.Dir()` when sandboxed (without mutating disk) and `os.TempDir()` when unsandboxed. |
| `createTemp` | `_fs_createTemp` / `FS.createTemp` | Rejects path separators and `..` in `prefix`. Optional single `*` in `prefix` is replaced with 16 hex chars from `crypto/rand`; otherwise appended. Empty `dir` defaults to sandbox root (sandboxed) or `os.TempDir()` (unsandboxed). Creates file with `O_CREATE|O_EXCL` mode `0600`, checks `fsCheckMutation` on dir and candidate path. |
| `foldLinesStep` | `_fs_foldLinesStep` / `FS.foldLinesStep` | Streams with `bufio.Reader.ReadString('\n')` (no 64 KiB scanner limit), strips `\n`/`\r`, replaces invalid UTF-8 with U+FFFD, stops immediately on `Stop(acc)` closing the file. Not blocked by `FSMaxBytes` since only one line is held in RAM. |
| `foldChunksStep` | `_fs_foldChunksStep` / `FS.foldChunksStep` | Requires `0 < chunkSize <= 64 MiB`. Reads full chunks with `io.ReadFull` (last chunk may be shorter), copies each chunk into an immutable `bytes` value, stops immediately on `Stop(acc)`. Not blocked by `FSMaxBytes`. |

### Bytecode VM Wiring

Because all seven functions are `! {FS}` effectful builtins, they do **not** use `vm.BuiltinTable` or `vm.HOFBuiltinTable`. Appending their IR names (`__fs_stat`, `__fs_copyFile`, `__fs_glob`, `__fs_tempDir`, `__fs_createTemp`, `__fs_foldLinesStep`, `__fs_foldChunksStep`) to `bytecode.EffectBuiltinNames` enables native `OpEffectCall` dispatch via `vm.callEffectBuiltin` — which already enforces capabilities, budgets, tracing, callback routing (`routeCallbacks`), and opaque `FoldStep[a]` state handling (`internal/vm/effects.go`).
