### Fixed — a `let` type annotation inside a `test` body is kept

`ailang test` prints each named test body back to source and compiles it as its
own function. The printer dropped the annotation on `let` and `letrec`, so
`let p: Point = {x: 1, y: 2}` in a test became an anonymous record literal. In
v1.0 anonymous records have no `==`, so `p == p` failed to type-check in a test
while the same body in a function passed, and in one shape `Some(p) == Some(p)`
reported false. The binder now prints as `name: Type`. Fixes #2666.
