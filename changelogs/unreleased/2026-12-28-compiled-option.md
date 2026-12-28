### Added — compiled code handles `Option` and other types with parameters

With `AILANG_COMPILE=on`, functions that take, return or match an `Option[int]`, or a type of your own such as
`type Pair[a, b] = Both(a, b) | Neither`, can now run as machine code. So can calls of `getOrElse`, `isSome`, `isNone`, and
`head`, `last`, `nth` and `getOpt`. A route planner that a new author wrote goes from no gain to 16 times the speed of the VM.
What the type holds must be numbers, booleans, or records and tuples of them: an `Option[string]` or `Option[[int]]` still
runs on the VM.
