### Changed — 9 more built-ins run on the bytecode VM (2026-12-24)

The default engine handed any function that used one of these to the evaluator. They now run on the VM,
so `--strict-bytecode` accepts them too:

- `scanFold` and `scanFoldStep` in `std/zip`
- `cas` in `std/sharedmem`, and `put_if_absent`, which uses it
- all of `std/dom`
- `subscribeMsg` in `std/cognition`

A handler given to `subscribe` or `subscribeMsg` still runs only while the program is in `drain`. Events
that arrive later than the last `drain` are dropped.

### Fixed — the VM named itself in some error messages (2026-12-24)

- A fold handler that ran on the VM for a `parseFold` on the evaluator could put the VM's function name
  and line into the `Err` text. The text is now the same on both engines.
- An error inside a curried function called with all its arguments at once began with `CALL:` or
  `TAIL_CALL:`. That prefix is gone.
