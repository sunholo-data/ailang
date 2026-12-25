### Fixed — a secret kept in a top-level `let` is now treated as a secret

- The information-flow check did not follow a labelled value through a top-level `let`
  (`let hidden = token()`), nor through a pattern `let` (`let (h, n) = (token(), 1)`).
  `ailang check` accepted a program that passed such a value to a `{not secret}`
  parameter, and `--emit-trace` wrote the value into the trace. Both are fixed, also for
  a function that another module imports.
- **A program that broke its own label rule this way was accepted and is now refused.**
  Pass the value through a function that declares `! {Declassify}`, as for any other
  labelled value.
