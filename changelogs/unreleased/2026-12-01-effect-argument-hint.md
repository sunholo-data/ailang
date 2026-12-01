### Fixed — an effectful function passed to `map` now points at `mapE`, not at an import alias

Since #1958, an IO lambda passed to a pure higher-order function is rejected: std/list's `map`
takes `a -> b`, so `map(\x. { println(show(x)); x }, xs)` fails. The error was right, but it
carried the name-collision note "`map` is also exported by std/option, std/result — if you meant
one of those, import it with an alias", which sends a model after the wrong fix. No other `map`
accepts an IO function either. In the CP climb, a banked Haiku solution that passed on v0.56 failed
this way (noted in #2074).

When an application fails only because a function argument performs effects that the parameter's
closed (pure) function type does not permit, the note now names the effect and the fix. This covers
both a lambda (`map(\x. { println(x); x }, xs)`) and a named function (`map(println, xs)`):

```
note: argument 1 of `map` performs {IO}, but `map` takes a pure function there — use `mapE` from
std/list, which accepts an effectful function (`import std/list (mapE)`)
```

- **Variant named only when it exists.** The `<name>E` variant is suggested only when the callee's
  module exports it (std/list: `mapE`, `filterE`, `foldlE`, `flatMapE`, `forEachE`). Another stdlib
  callee gets "perform the effect outside the call". A function of your own (a parameter declared
  pure with `! {}`) also gets "or give that parameter an effect row".
- **Only the argument's own effects.** In a parameter's unification the declared type is the left
  operand and the argument the right one. Only labels on the argument's side trigger the note, so a
  pure function passed to an `{IO}` parameter is not blamed for performing IO.
- **Other errors unchanged.** Any other failure keeps its path, including the collision note. The
  error text after the path is unchanged.
- **Implementation.** `internal/types/effect_argument_hint.go`. The parameter and closed-row
  unification errors are now typed (`paramUnifyError`, `closedRowLabelsError`,
  `closedRowsMismatchError`) with the same text. This is a narrower form of
  [M-DX-EFFECTFUL-CALLBACK-DIAGNOSTIC](../../design_docs/planned/v0_57_1/m-dx-effectful-callback-diagnostic.md):
  the note goes in the path, where the collision note was, rather than a new leading sentence.
- **Test.** `internal/pipeline/effect_argument_hint_test.go`. Mutation-checked: with the hint
  disabled the effect cases fail, and with the direction check removed the reverse case fails.
