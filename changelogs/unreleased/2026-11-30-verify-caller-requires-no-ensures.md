### Added — `verify` checks call-site `requires` in functions with no `ensures` (2026-11-30)

A function with no `ensures` (an uncontracted export, a `requires`-only function, or `ensures { true }`)
never reached the solver, so `export func f(x: int) -> int { pos(x) }` passed while `pos` requires
`x > 0`. Such a function is now encoded (its own `requires` assumed) and its calls are checked against
each callee's `requires`, helper bodies included. Only a definite break is reported: a model that may
rest on an uninterpreted value or on bounded unrolling is not one.

The exit contract does not change by default (v1.0.0-rc.1 is in soak): a break is an advisory caveat of
kind `requires_violation` on the function's existing row (`skipped`/`missing_postcondition` or
`uncontracted`), shown as a note in `verify`'s human output and named on a stderr `Warning:` line;
`check --verify` lists uncontracted exports with one under the new additive
`verify.uncontracted_requires_violations`. With `--strict` (`verify`, `verify --package`,
`check --verify`, `ai-check`) the break is a `counterexample` with reason `requires_violation`, counted in
the exit tally. A function that calls nothing with a `requires`, or is effectful or otherwise outside the
decidable fragment, is unchanged. `verify --package` does not carry caveats, so there the finding shows
only under `--strict`.

Measured with `make verify-gap-map` (271 contracted files across 8 corpora) plus the 1,369 files with no
contract: no verdict changed; 58 functions with no `ensures` are newly checked and 10 have a finding
(ailang-examples 2, ailang-parse 4, daneel 1, world 2, ailang-packages 1). Under `--strict`, 5 currently
green files would fail.
