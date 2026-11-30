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

### Fixed — a module has no top-level expressions: `MOD017` (soundness)

A top-level expression in a module had no single meaning (#2372, #2548). The checker took a
`let … in …` for a module-level binding and dropped its body unchecked
(`import std/option (Option)` then `let add = \x y. x + y in add(1)(2)` passed `check`
although it is `TC_ARITY_001`); the runtime bound the name of any `let` it met at module
level, so `func secret` plus `let secret = \u. "evil" in 0`, or plus a block
`{ let secret = \u. "evil"; 0 }`, ran the lambda in place of `secret`; and a top-level `if`,
call or pattern `let` passed `check` and then crashed `run` ("unexpected module-level
expression type"), also in every module that imported it — even a module declaring only
types. Now a file with any declaration — an import, a function, a test or property, a type
with a `module` header (or exported, or deriving) — is a module, and every top-level
expression in it other than a module binding (`let x = …` or `letrec f = …`, without `in`) is
`MOD017`, raised before anything is bound: on the CLI (`check`, `run` on both engines,
`test`, which now agrees with `check`) and in the REPL/WASM module registry. The message
names the expression and the declaration that makes the file a module. A file of top-level
expressions and lets alone is unchanged, and so is a script without a `module` header that
declares plain local types (`examples/runnable/patterns.ail`): its expressions are checked
and evaluated as before.

Migration: write a module-level binding without `in` (`let add = \x y. x + y`), or move the
expression into a function (`export pure func main() -> int = …`), or delete it. A pattern
`let (a, b) = …` at module level becomes one `let` per name. A function that read the name of
a top-level `let x = 5 in x` (which used to work, printing `5`) now gets `MOD017`; write
`let x = 5`. Eleven examples and tests in this repository ended in such an expression and now
end in a `main`.

### Fixed — module-level and `letrec` annotations are checked (soundness)

Two annotations were dropped unchecked: a module-level `let x: int = "s"` (with and without
imports) and every `letrec f: T = …` annotation (in a body, a block and at module level).
Both now constrain their binding (`let annotation x …`), and the REPL/WASM module registry
now passes `let` annotations to its type checker as the CLI does, so `let xs: [string] = [42]`
inside a function is rejected there too.

Migration: a program these now reject was wrong already — fix the annotation or the value.
One accepted program changes output: a numeric literal under a float annotation is a float,
so `let rate: float = 3` at module level now prints `3.0`, not `3`.
