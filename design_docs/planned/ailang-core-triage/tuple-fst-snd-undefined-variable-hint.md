# fst/snd on tuples give a bare "undefined variable" with no AILANG idiom hint

- **Date**: 2026-12-03
- **Class**: bug (diagnostics gap, not a semantics bug)
- **Recommend**: design-doc
- **Searched**: `fst`, `snd`, `tuple` across `design_docs/`; listed `design_docs/planned/ailang-core-triage/` and `design_docs/planned/ailang-core-backlog.md` — none found (no doc or backlog row rules on tuple-accessor error hints; `grep -ril fst design_docs/` hits only unrelated state-machine/bytecode docs).
- **Estimate**: ~10–15 lines in `internal/types/import_hint.go` (+ a hint-format test)

## Verification (this run, local binary v1.0.0-rc.4 / a3572ea; report verified on rc.5-31-g8d1b21319 — both reproduce)

- Repro confirmed: `export func f(p: (int, int)) -> int = fst(p)` fails with a bare
  `Error: type error ... undefined variable: fst` — no hint clause attached.
- Workarounds confirmed compiling cleanly: `let (a, b) = p in a` and `match p { (a, b) => a }`.
- `std/` has no tuple module (no `std/tuple.ail`), so `ImportSuggester` returns nothing and
  `importHint` falls through to `""`.
- Hook sites confirmed as reported: `internal/types/import_hint.go` (`importHint`, func at :16),
  called at `internal/types/typechecker_literals.go:162` and `internal/types/inference.go:197`.
- Eval impact corroborated: `benchmarks/merge_sort.yml` exists and the Round 7.2 finetune doc
  (`design_docs/planned/v1_1_0/m-finetune-round7-ailang-12b.md`) is the trace source.

## Why design-doc, not direct-fix

The mechanism is real and the reporter has located the line, but the fix is not a 2-line
change: `preludeImports`'s message format ("add `import std/M (name)`") is wrong for
fst/snd — there is nothing to import — so a foreign-idiom hint needs its own map and its
own message shape ("AILANG has no fst/snd; unpack with `let (a, b) = pair in ...` or
`match pair { (a, b) => ... }`"), which is ~10–15 lines plus a test. That exceeds
DIRECT_FIX_MAX_LINES (2), so per the rubric (row 6) this is a design-doc.

There is also a genuine decision to record (row 3 territory): hint-only (diagnostics, no
surface change) vs. shipping `fst`/`snd` in a `std/tuple` module (public surface change,
row 4) vs. both. The hint-only option preserves the "tuples unpack via let/match, not
accessor functions" teaching in `ailang prompt`; a design doc should rule on that before
anyone implements, so the error text doesn't get written one way and then contradicted by
a later stdlib addition.
