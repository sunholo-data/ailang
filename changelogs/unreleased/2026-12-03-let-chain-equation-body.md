### Added — `=` function bodies accept a chain of `let`s, one per line

A function body after `=` may now be written as `let`s on separate lines ending in an expression:

```
pure func area(w: int, h: int) -> int =
  let inner = w - 2
  let depth = h - 2
  inner * depth
```

It means exactly what the `;` form (`= let a = …; let b = …; e`) and the `{ }` block form already
meant. Before, the lines after the first `let` were read as module-level code and failed with
`MOD017` and advice that did not fit; this caused 3 of the 16 AILANG compile errors in the v1.0.0
baseline (rc.4). A dangling `let` followed by a line that cannot continue the body now reports
`PAR_LET_NEEDS_IN`, naming the fix. One intentional change: a module-level `let` placed directly after
a function whose `=` body ends in a bare `let` now joins that function's body, as it would with `;`.
Design: `design_docs/implemented/v1_0_0/m-let-chain-equation-body.md` (option A). Example:
`examples/let_chain_equation_body.ail`.
