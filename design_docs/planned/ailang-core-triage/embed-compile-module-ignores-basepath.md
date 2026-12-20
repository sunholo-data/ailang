# internal/embed: compileModule resolves sibling canonical imports against cwd instead of Engine.basePath

- **Date**: 2026-12-18
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `compileModule`, `RelaxModules`, `NewForModule`, `namedTestLoaderDir` across `internal/embed/`, `internal/pipeline/`, `internal/loader/`, and `internal/testing/`
- **Estimate**: ~15–25 lines across `internal/embed/embed.go` + regression test in `internal/embed/root_test.go`

## Why

Found while writing the Symbiosis Clause 1 staleness gate in AILANG (`tools/symbiosis_staleness/{rules,rules_test,main}.ail`, `D-6` porting feedback).

`internal/embed/root.go:19-20` promises that `embed.New(basePath)` / `embed.NewForModule(modulePath)` is *"stable under `cd` into a subdirectory or a worktree"*. That holds for a single self-contained `.ail` file that imports only `std/*`, **but fails with `LDR001` as soon as the loaded module imports a sibling repository module by canonical path** (e.g. `module tools/symbiosis_staleness/main` doing `import tools/symbiosis_staleness/rules (...)`) whenever `os.Getwd() != basePath` (which is the standard `go test ./tools/symbiosis_staleness/...` working directory).

Verified in `internal/embed/embed.go:150-167`:

1. `Engine.compileModule(modulePath)` joins `absPath := filepath.Abs(filepath.Join(e.basePath, modulePath+".ail"))` and calls `pipeline.RunWithContext(ctx, pipeline.Config{Mode: pipeline.ModeCheck, RelaxModules: true}, pipeline.Source{Filename: absPath})`.
2. Because `absPath` is absolute and `pipeline.Config` carries no project/base root (`e.basePath`), two defects trigger whenever `os.Getwd()` is a subdirectory:
   - The entry module emits `WARNING MOD010 (relaxed): module 'tools/symbiosis_staleness/rules' does not match canonical path 'Users/.../tools/symbiosis_staleness/rules'` (stripping only the leading `/` from `absPath`, which is why `RelaxModules: true` was added there in the first place).
   - Any canonical sibling import (`import tools/symbiosis_staleness/rules`) is resolved by the pipeline's module loader relative to `os.Getwd()` (`<repo>/tools/symbiosis_staleness/tools/symbiosis_staleness/rules.ail`) instead of `e.basePath`, failing with `LDR001: module not found: tools/symbiosis_staleness/rules`.
3. Positive control (`tools/symbiosis_staleness/gate_test.go`): calling `os.Chdir(repoRoot)` before `eng.Load(...)` eliminates both the `MOD010` warning and the `LDR001` failure immediately.

**Adjacent prior art:** `internal/testing/named_loader_dir.go` (`moduleRoot(filePath, declaredModulePath)`) already solved the identical root-inference problem for `ailang test` when `tools/stable_surface/` was ported to AILANG (`internal/testing/named_loader_dir_test.go:1-7`).

## Suggested fix

1. Thread an optional `BasePath` (or `LoaderRoot`) field on `pipeline.Config` (defaulting to current behavior when empty) and set `cfg.BasePath = e.basePath` in `Engine.compileModule` (`internal/embed/embed.go:159`).
2. Add a unit test in `internal/embed/root_test.go` that `os.Chdir`s into a nested subdirectory of `t.TempDir()`, instantiates `eng := embed.New(root)`, and calls `eng.Load("pol/caller")` where `pol/caller.ail` imports `pol/callee`.
