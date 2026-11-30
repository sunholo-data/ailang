### Fixed — an unknown type name is `TC_UNBOUND_TYPE_001` (soundness)

`ailang check` accepted a type name declared nowhere (`export pure func f(r: Nope) -> float`):
an undeclared uppercase name became an opaque type that unified with nothing, so the program
checked clean and the failure surfaced later and far from the typo, at a call site or in
`--args-json` decoding (#1485). It is now `TC_UNBOUND_TYPE_001` (the code that already meant
"names no type" for a lowercase name applied to arguments) at the annotation, in signatures,
type-alias bodies, constructor and record fields, and `let`, `letrec` and function-literal
annotations, on the CLI and the REPL/WASM module registry alike. The message names the type
and suggests a close match in scope (`Rows` → `Row`, `Optoin` → `Option`), else the import of
a std module that exports it (`AIError` → `import std/ai (AIError)`), else to declare or
import it. Type variables, built-ins, types declared later in the file, types imported by
name or renamed (`import M (Row as R)` then `R`), types exported by an imported module and
qualified `Alias.T` names resolve as before. A type a facade re-exports under another name
(`export import lib/color (Color as Hue)`) now resolves as `Hue` in a module that imports
other names from the facade, like any type an imported module exports; it used to be an
opaque `Hue` that failed to unify with `lib/color`'s `Color`.

Migration: declare the type, import it by name, or fix the spelling the suggestion names.

### Fixed — a top-level `let … in …` beside functions or imports is `MOD017` (soundness)

In a module with functions or imports, a top-level `let … in …` (#2372) had no single
meaning: the checker took it for a module-level binding and dropped its body unchecked
(`import std/option (Option)` then `let add = \x y. x + y in add(1)(2)` passed `check`
although it is `TC_ARITY_001`), and the runtime bound its name at module level, where it
could silently replace a function of the same name — `func secret` plus
`let secret = \u. "evil" in 0` ran the lambda in place of `secret`. Its body was never
evaluated. It is now `MOD017`, raised before anything is bound, on the CLI (`check`, `run`,
both engines) and in the REPL/WASM module registry. The same holds for `letrec … in …` and
`let (a, b) = … in …`. A file of top-level expressions alone (no functions, no imports) is
unchanged: its expression is checked and evaluated as before.

Migration: write a module-level binding without `in` (`let add = \x y. x + y`), or move the
expression into a function. A function that read the name of a top-level `let x = 5 in x`
(which used to work, printing `5`) now gets `MOD017`; write `let x = 5`.

### Fixed — module-level and `letrec` annotations are checked (soundness)

Two annotations were dropped unchecked: a module-level `let x: int = "s"` (with and without
imports) and every `letrec f: T = …` annotation (in a body, a block and at module level).
Both now constrain their binding (`let annotation x …`), and the REPL/WASM module registry
now passes `let` annotations to its type checker as the CLI does, so `let xs: [string] = [42]`
inside a function is rejected there too.

Migration: a program these now reject was wrong already — fix the annotation or the value.
One accepted program changes output: a numeric literal under a float annotation is a float,
so `let rate: float = 3` at module level now prints `3.0`, not `3`.
