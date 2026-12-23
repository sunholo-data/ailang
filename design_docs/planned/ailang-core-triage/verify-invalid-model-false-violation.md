# verify: Z3 returns an invalid model on `sat` and AILANG reports VIOLATION on a contract that holds

- **Date**: 2026-12-23
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `model_validate`, `counterexample`, `solver_unknown | inconclusive`, `z3`, `verify`, `false counterexample`, `witness replay` across `design_docs/`. Closest hits checked in full: `implemented/v0_57_5/m-verify-bounded-unrolling-false-counterexample.md`, `planned/v1_1_0/m-verify-result-cache-proof-replay.md`, `planned/v1_1_0/m-verify-mutation-gate.md`, `planned/m-smt-well-sorted-preflight.md`. **None found that rules on an invalid model from the solver on a non-bounded encoding** — the terms `model_validate` and `invalid model` appear nowhere in `design_docs/` or `internal/smt/`.
- **Estimate**: n/a (design-doc). Far beyond direct-fix scale: touches `internal/smt/solver.go` (Z3 invocation), `internal/smt/verify.go` (`solverVerifyResult`, the ONE place a solver outcome becomes a status), `internal/smt/witness.go` (replay is currently wired only for `inconclusive`), plus the JSON evidence schema, the `tally` counters and every downstream consumer (`isVerifiedSuccess`/D-29, PUB006, repair-loop hints).

## Reproduced first-party (this session)

Confirmed on this machine's **AILANG v1.4.1 (9f6afb7) + Z3 4.8.12**, in addition to the reporter's
v1.5.0/d53e0d05c + Z3 4.16.0 — so it is not a single Z3 version artifact:

- `ailang verify` on the reporter's `p/d` module prints `✗ VIOLATION` with model
  `before=[], new=[], after=[""], result=[""]` — values for which
  `drop(length(before)+length(new), result) == after` is trivially true.
- Extracted SMT via `--verbose --json` and run directly: `z3 d.smt` → `sat` (exit 0), with
  `result = (seq.++ $p_before $p_new $p_after)` defined in terms of the other model values.
- Prepending `(set-option :model_validate true)`: `sat` **plus** `(error "line 12 column 10: an
  invalid model was generated")`, exit 1. Z3 itself disowns the witness it just produced.
- The encoder is exonerated: the emitted SMT is well-sorted and the same query with `(Seq Int)`
  is `unsat` (reporter's measurement; the string-seq solver path is where Z3 goes wrong).

## Why design-doc, not direct-fix

The mechanism is a **solver-trust defect**, not an encoding defect: `solverVerifyResult`
(`internal/smt/verify.go`) maps every bare `sat` on a non-bounded encoding to
`counterexample`/VIOLATION with no independent check, and `model_validate` is never set in
`solver.go`. There are at least three acceptable remedies with different trust contracts, which
is row 3 of the rubric, and any of them changes what a VIOLATION verdict *means* (row 4):

1. **`(set-option :model_validate true)` globally** — cheap, but changes behavior on every
   obligation: a `sat` + invalid-model error must be mapped to a status (this report's
   `inconclusive`/`solver_unknown`), and Z3 is known to differ across versions on what it
   validates, so the verdict can shift with the toolchain. Needs an evidence-schema story.
2. **Witness-replay the counterexample before reporting** — the machinery already exists:
   `internal/smt/witness.go` (`replayInconclusive`, M-VERIFY-SOUNDNESS-COVERAGE M6) runs the
   real function on the model's values with runtime contract checking, but it is only wired
   for `inconclusive` results (`verify.go`: `vr.Status == "inconclusive" && opts.Replay != nil`).
   Extending it to `counterexample` inverts the current "replay can only promote, never
   demote" rule: a runtime PASS on the solver's values would demote VIOLATION to
   `inconclusive`. That is a deliberate semantics decision — it makes the evaluator, not Z3,
   the arbiter when they disagree — and it must be argued (it is the right call: the model is
   concretely checkable, and a false VIOLATION actively steers repair loops to break correct
   code, the exact failure mode D-32/M-VERIFY-MUTATION-GATE were built to stop).
3. **Both** (validate, then replay as second opinion).

The implementer should also note: the mirror error (false `unsat`, i.e. a false VERIFIED) is
**untested** per the reporter, and the prior false-VERIFIED saga (m-smt-well-sorted-preflight
M0) shows this direction is the more expensive one to eat later — the design doc should pin
down whether `model_validate` covers it too. The reporter's workaround
(`drop(length(before), result) == new ++ after`) shows the contract shape survives, so this is
a verifier-robustness fix, not a language-semantics one. Sibling backlog rows
`verify-total-run-budget.md` and `verify-ensures-verified-without-encodable-refutation.md`
are about budget and proof/refutation asymmetry respectively — adjacent, not covering this.

## Practical stakes

Oh My AILANG feeds verify output straight back to the model after every `.ail` save, so this
false VIOLATION lands in an agent's context as "you broke it" with a counterexample that
satisfies the contract — the same repair-loop-poisoning blast radius the bounded-unrolling fix
measured at 27% of the frozen v1.0 cohort.
