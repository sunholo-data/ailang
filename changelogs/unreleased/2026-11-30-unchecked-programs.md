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
qualified `Alias.T` names resolve as before.

Migration: declare the type, import it by name, or fix the spelling the suggestion names.

### Fixed — a top-level expression and module-level/letrec annotations are type-checked (soundness)

A file whose top level is a `let … in …` expression was type-checked only while it had no
imports and no functions (#2372): with either, the declaration path took the `let` for a
module-level binding, bound its name and dropped its body, so
`import std/option (Option)` followed by `let add = \x y. x + y in add(1)(2)` passed `check`
although it is `TC_ARITY_001`. A `let … in …` (and `letrec … in …`) at the top level is now an
expression on every path and is checked like any other. In the same family, two annotations
were dropped unchecked: a module-level `let x: int = "s"` (both with and without imports) and
every `letrec f: T = …` annotation (in a body, a block and at module level). Both now
constrain their binding (`let annotation x …`). The REPL/WASM module registry now also passes
`let` annotations to its type checker, as the CLI does, so `let xs: [string] = [42]` inside a
function is rejected there too.

Migration: a program these now reject was wrong already — fix the expression or the
annotation the error names.
