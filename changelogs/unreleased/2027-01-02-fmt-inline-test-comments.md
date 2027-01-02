### Fixed

- `ailang fmt` now preserves comments before, between, and after cases in a function's `tests [...]` block. Trailing comments stay with their case, including when its closing parenthesis is on a separate line. See the [comment preservation design](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt-phase2.md).
