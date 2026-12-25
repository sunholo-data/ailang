### Fixed — A function literal's own `@limit` and `@min` always hold (2026-12-25)

`let f = func(n: int) -> () ! {IO @limit=1} { println("a"); println("b") }` was only held to its budget when it was inside a
helper function of the main module. In `main`, and in imported modules, the budget was ignored without a word. Both engines
now enforce it everywhere. **A program that exceeds a budget it declares this way now stops with `budget exhausted`**; raise
the limit or remove it.
