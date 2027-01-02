### Fixed

- `ailang fmt` now accepts comments between a function’s `=` and its single expression. It also keeps a separate comment group above the comment immediately introducing a braced function body’s expression. Both forms preserve the order of the comments and the blank line separating the groups. See the [formatter comment attachment rules](../../design_docs/implemented/v0_30_0/m-ailang-fmt-phase2.md).
