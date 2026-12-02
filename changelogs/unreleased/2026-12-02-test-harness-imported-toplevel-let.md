### Fixed — `ailang test`: imported modules' top-level `let`s evaluate in their own scope

A top-level value binding in an imported module that referred to another one by bare name
(`let base = …` then `let table = map(\i. get(base, i), …)`, or simply `let alias = plain`) was
left unbound under `ailang test`, so a test failed with `undefined variable: table` while
`ailang run` printed the right answer. The harness evaluated these bindings outside their module's
scope and dropped the error. They now evaluate as `ailang run` evaluates them: in declaration
order, inside the module's own scope, each imported module before its importers. A binding that
genuinely fails now fails the test with its own error, the message `ailang run` prints
(`failed to evaluate let bad in module broken: RT001: integer division by zero …`).

The harness's compiles now run the pipeline in check mode, as `ailang run` does for a module file.
Before, they ran in REPL evaluation mode, which also evaluated the test module's first declaration on a
second evaluator and threw the value away. When that declaration was a value `let` built from an
imported one, the compile never finished.
