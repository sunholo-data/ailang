# A script file evaluates only its first expression and silently drops the rest

- **Date**: 2026-12-29
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `script`, `MOD017`, `MOD018`, `$script`, `top-level expression`, `#2548` across `design_docs/` — no doc rules on what a multi-expression script means; `checkTopLevelExprs` comments cite the #2372/#2548 review, but no planned doc governs script top-level semantics (search terms `2548` in design_docs/ hit only mission logs). The report is already a backlog row (2026-12-29, commit b5dfdb97b); that row was updated, not duplicated.
- **Estimate**: omitted (design-doc — see below)

Reproduced on dev at `e86bb4d13` (verified on this tree): a file without a `module` line holding `1 + 1` and `2 + 2` runs, prints only `2`, exits 0, and `ailang check` says "No errors found!" — yet the second expression IS checked (`2 + undefined_var` on line 2 fails at check), so it is elaborated and dropped at run, not ignored wholesale. The mechanism: `ScriptExpr` (`internal/elaborate/top_level_scripts.go`) returns only the *first* top-level expression, and `runScript` → `pipeline.ScriptModule` (`internal/pipeline/script_module.go:23`, `first := root.Core.Decls[0]`) wraps only core decl 0 into the `$script` entry; `MOD017` (`checkTopLevelExprs`, `internal/elaborate/top_level_exprs.go`) fires only when the file has a declaration, so a declaration-free file with several expressions passes both gates. Worse than reported: a script that also binds a module-level let (`let x = 5` / `x * 2`) runs the *let* as decl 0 and prints nothing at all, exit 0 — even the one expression the script has is never executed.

The rubric makes this a design doc, not a direct fix: the report itself offers two acceptable remedies (run every expression, vs refuse the extras like `MOD017` already does for files with declarations) — row 3; either choice defines what a script file *is*, a semantics/surface ruling — row 4; and the change spans `internal/elaborate/top_level_scripts.go` + `internal/pipeline/script_module.go` (+ `internal/runner/script.go` and tests, and picking what to print per expression) — row 5, far beyond 2 lines.
