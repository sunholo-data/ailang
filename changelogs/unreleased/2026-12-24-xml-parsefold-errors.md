### Fixed — `std/xml.parseFold` lost errors on the default engine (2026-12-24)

Affects v1.6.0, where the bytecode VM became the default, and `--bytecode` in earlier releases since
v0.11.0. v1.5.0 and earlier without `--bytecode`, and v1.6.0 with `--evaluator`, were right.

- **Malformed XML was hidden.** If a matching element was damaged, `parseFold` returned `Ok` with
  the elements read so far. It now returns `Err("fold handler error: XML syntax error ...")`. If you
  read XML with `parseFold` on v1.6.0, results from damaged input may be incomplete.
- **A failing handler stopped the program.** It now gives `Err("fold handler error: ...")`.
- The handler runs as each element is read, so a large file no longer needs every match in memory.
