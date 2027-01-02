# cmd/ailang: `ailang docs std/<module>` and `ailang docs --all-functions` silently drop exported `requires`/`ensures` contracts

- **Date**: 2027-01-02
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `renderFuncSignature`, `parseExportSignatures`, `allFunctionsCommand`, `buildAllFunctionsLines`, `renderPkgModulePage`, `renderPkgSignatures` across `cmd/ailang/`
- **Estimate**: ~25–35 lines across `cmd/ailang/docs_signatures.go`, `cmd/ailang/docs.go`, and `cmd/ailang/docs_all_functions.go` + unit tests in `cmd/ailang/docs_all_functions_test.go` (carefully preserving `TestAllFunctions_SignatureFidelity`)

## Why

Found while auditing Symbiosis Queue Item 9(b) (`design_docs/symbiosis-mission.md`: measuring downstream bigger-model eval uplift when imported modules expose Z3-proved `requires`/`ensures` contracts in `ailang iface` / `ailang docs` / `ailang pkg docs`, activating `uncontracted_requires_violations` in `cmd/ailang/ai_check.go:56`).

Today, package module docs (`cmd/ailang/pkg_docs_module.go:422-424` in `renderPkgModulePage` for `ailang pkg docs <vendor/name>/<module>` and `cmd/ailang/pkg_docs_module.go:478-480` in `renderPkgSignatures` for `ailang pkg docs <vendor/name> --signatures`) already print `f.Contracts` (`requires`/`ensures`) on exported functions. **However, standard-library documentation (`ailang docs std/<module>` and `ailang docs --all-functions`) silently omits every `requires` and `ensures` clause:**

1. `cmd/ailang/docs_signatures.go:69-94` (`renderFuncSignature`) parses the full `ast.FuncDecl` (`prog.File.Funcs`) and renders `fn.Name`, `fn.TypeParams`, `fn.Params`, `fn.ReturnType`, and `fn.Effects` (`ast.FormatEffects`), **ignoring `fn.Contracts` (`fn.Properties`) completely**.
2. `cmd/ailang/docs.go:426-492` prints `astSigs[exp.Name]` and `exp.DocLine` with zero contract lines underneath.
3. `cmd/ailang/docs_all_functions.go:51-95` (`buildAllFunctionsLines`) emits `module.func: sig -- doc` for agents that do not receive the full teaching prompt, omitting `requires`/`ensures` from both `sig` and `doc`.
4. Note also an asymmetry on bare `ailang pkg docs <vendor/name>` (`cmd/ailang/pkg_docs.go:56-62`): without `/<module>` or `--signatures`, it prints only static `AGENT.md` prose, so contracts synthesized post-publish (e.g., by `ai_contract_linter`) are invisible unless the caller passes `--signatures` or `<vendor/name>/<module>`.

### Grounded code verification (`v1.10.2`, `2027-01-02`)

Across `std/*.ail` (`59` files), three exported pure functions currently carry runtime/Z3 contracts (`5` contract blocks total):

- `std/audio.ail:183-185` (`durationMs`):
  `requires { pcmLen >= 0 && rate > 0 && channels > 0 && bitsPerSample > 0 && bitsPerSample % 8 == 0 }`
  `ensures { result >= 0 }`
- `std/math.ail:270-272` (`clampInt`):
  `requires { lo <= hi }`
  `ensures { result >= lo, result <= hi }`
- `std/string.ail:101-102` (`formatFixed`):
  `requires { decimals >= 0 && decimals <= 1000 }`

For all three functions, `ailang docs std/audio`, `ailang docs std/math`, `ailang docs std/string`, and `ailang docs --all-functions` display only the type and effect signature (e.g. `clampInt(int, int, int) -> int` and `formatFixed(float, int) -> string`). Notice `std/string.ail:97-98` explicitly notes that `formatFixed`'s `requires { decimals >= 0 && decimals <= 1000 }` fails at call time, and under `ailang check --verify --strict` / `ailang ai-check` (`internal/smt/verify_caller_requires.go`), calling `clampInt(x, 10, 0)` or `durationMs(n, 0, 1, 16)` triggers a `requires_violation` (`uncontracted_requires_violations`) that the agent had no way to see from `ailang docs`! As more `std/` functions gain Z3-proved contracts (Queue Item 9), hiding `std/` contracts in `ailang docs` creates avoidable call-site violations for both `AILANG 12B` and frontier models.

## Suggested fix

1. In `cmd/ailang/docs_signatures.go`, extract normalized contract strings per `ast.FuncDecl` (mirroring `internal/iface`'s `requires (...)` / `ensures (...)` formatting) alongside `exportSignatures` without altering the signature string itself (so `TestAllFunctions_SignatureFidelity` continues to re-parse the pure type signature cleanly).
2. In `cmd/ailang/docs.go` (`## Exports`), render indented `requires` / `ensures` lines beneath `sig` + `exp.DocLine`, matching `renderPkgModulePage` (`cmd/ailang/pkg_docs_module.go:422-424`).
3. In `cmd/ailang/docs_all_functions.go`, append `requires ...; ensures ...` inside the trailing `-- doc` comment column (matching `renderPkgSignatures` in `cmd/ailang/pkg_docs_module.go:478-480`: `line += "  -- " + strings.Join(f.Contracts, "; ")`), keeping the pre-`--` signature column 100% parse-compatible.
4. Add unit tests in `cmd/ailang/docs_all_functions_test.go` pinning `std/math.clampInt` and `std/audio.durationMs` contract rendering in both `ailang docs std/math` and `ailang docs --all-functions clampInt`, and re-verify on both `AILANG 12B` and frontier models per the Symbiosis Guardrail (*"No language change for one model's sake"*).
