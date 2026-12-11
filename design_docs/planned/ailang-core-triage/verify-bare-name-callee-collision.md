# ailang verify resolves SMT callees by bare name — std/string.length vs std/bytes.length collision

- **Date**: 2026-12-10
- **Class**: already-covered
- **Recommend**: duplicate-of design_docs/planned/v0_64_0/m-verify-coverage-tail.md
- **Searched**: `bare name`, `S7`, `qualified`, `module, name` in `design_docs/planned/v0_61_0/m-verify-soundness-coverage-program.md` and `design_docs/planned/v0_64_0/m-verify-coverage-tail.md`

**Why**: This is exactly the already-planned T1 of M-VERIFY-COVERAGE-TAIL (written 2026-11-26, target v0.64.x, P1): "Callees are keyed by bare name (V4) … keyed by `(module, name, type arguments)`", which "retires the S7 bare-name gate". The program doc (item 5, handoff) names the same lever, and its gap map already counts 9 rows blocked by the bare-name gate (e.g. `std/option.map` vs `std/list.map`). The report's `std/string.length` vs `std/bytes.length` is the same collision shape at a different symbol; the proposed fix — qualify SMT callee lookup by `(module, name)` — is T1's design, including the constraint that monomorphic unique-name instances stay byte-identical (doc §T1, D-T2/D-T3 rulings). The reporter's error message wording ("the verifier resolves callees by bare name") even echoes the doc. No new doc warranted; the finding is a fresh real-world instance to add to T1's corpus/repro set when it is picked up, not a new decision.
