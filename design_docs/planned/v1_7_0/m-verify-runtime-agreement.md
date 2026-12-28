# M-VERIFY-RUNTIME-AGREEMENT: check what `ailang verify` proves against what the VM does

**Status**: Implemented (M1, M2, M3, and M4 done 2026-12-28; CI workflow wiring for `--exercise` remains a follow-up)
**Target**: v1.7.0 for M1 and M2, v1.8.0 for M3. M4 landed after the v1.7.0 release commit
**Priority**: P0 for M1 (a false VERIFIED), P1 for the rest
**Estimated**: M1 half a day, M2 2 days, M3 2 days, M4 2 days. These are guesses, not measurements
**Dependencies**: None for M1, M2 and M4. M3 uses the evaluator until properties move to the VM ([M-VM-SINGLE-ENGINE](m-vm-single-engine.md) Phase 3)
**Planner-Lane**: opus-required. It touches the soundness of `internal/smt`
**Lane** (PROGRAM.md): AILANG fix
**Quorum**: no trigger fires. There are no open design-freeze items, no overridden machinery, no cost or banked-data change, and every premise was checked in this repository

## Problem Statement

`ailang verify` translates a function to SMT-LIB and asks Z3 to prove its contract. VERIFIED is only as
good as that translation. If the translation and the runtime disagree, AILANG proves something false.

**This was live until M1.** Found on 2026-12-27 at `v1.6.4-33-ga7476dbd79`:

```ailang
export pure func size() -> int
  ensures { result == 3 }
{
  length("éa")
}
```

`ailang verify` prints `✓ VERIFIED size`. `ailang run` returns 2. There are two causes, both in
`encodeStringLiteral` (`internal/smt/codegen_expr.go`):

| Input | Sent to Z3 | Z3 sees | Runtime |
|---|---|---|---|
| `"éa"` | the raw UTF-8 bytes | 3 characters | 2 characters |
| `"a\\b"` (one backslash) | two backslashes | 4 characters | 3 characters |

SMT-LIB 2.6 has no `\\` escape. A character outside printable ASCII, and a backslash, must be written
`\u{...}`. The reverse direction, `unescapeZ3String` in `witness.go`, already reads that form.

**The pattern.** Earlier wrong or possibly wrong proofs had the same shape:

| Fixed in | What disagreed |
|---|---|
| `a7470ce4d` | a guarded `match` arm was encoded as unconditional |
| `9c3d98ba0` | the body of a different function with the same imported name was proved |
| changelog, "a record with a field of no SMT sort" | the field was dropped |
| `9ed54dcaa` (#2741) | `substring` with a negative start |
| `9ed54dcaa` (#2745) | `substring` with a negative end panicked at runtime but had a proved result |

None was a mistake by Z3. A proof kernel such as Lean, or a second solver, would check the same wrong
translation and agree with it. What is missing is a comparison with the runtime.

**What exists today.** Each piece covers part of this, and nothing joins them:

- `ailang test` runs every `ensures` on generated inputs, on the evaluator. It does fail on the example
  above. Nothing compares its result with `verify`.
- Witness replay (`internal/smt/witness.go`) runs a solver model through the real function, but only to
  decide an **inconclusive** result. Its comment says it "can only promote". It never looks at VERIFIED.
- [M-RUNTIME-CONTRACT-PARITY](../m-runtime-contract-parity.md) M5 compares which contract *constructs* each
  side accepts. This document compares the *values* they compute.

## Measurements

**1. Contracts we ship.** All 56 example and stdlib files with an `ensures`, `verify --json` joined with
`test --json`:

| VERIFIED functions | Count |
|---|---|
| Every property passed on generated inputs | 115 |
| Contradicted | 0 |
| Not exercised (`requires` too narrow for random inputs, an effect, or no generator) | 24 |
| Total | 139 |

So the join is cheap and quiet. It also found none of the bugs above, because no shipped contract uses
those inputs. A join alone is not enough.

**2. Ground values.** For one operation and one concrete input, run it on the VM, then ask `verify` to
prove that the result equals that value. A first run covered 42 operations and 946 inputs in 47 seconds:

| Verdict on the runtime's own answer | Cases |
|---|---|
| Proved | 808 |
| **Counterexample: the model disagrees** | **17** |
| Inconclusive (the operation is modelled by a few facts, not exactly) | 72 |
| Skipped (not encodable) | 49 |

All 17 were `length`, `substring` or `find` on non-ASCII text. A second run on shifts, `charCode` and
floats added 121 proved, 28 inconclusive and 4 counterexamples. Those four are `0.1 + 0.2` and `1.5 * 2.4`,
each in both orders: floats are modelled as real numbers, which `verify` already discloses.

This method needs no interesting contract. The runtime's own answer is the contract.

## Goals

**Primary goal:** a disagreement between the verifier and the VM fails CI before it can become a false
VERIFIED.

**Success metrics:**
- Known false VERIFIED: 2 causes before M1, 0 known after it
- Encoded builtins with a ground-value row: 0 today, all after M2, or a written reason
- Reintroducing the start-clamp bug from #2741 fails the gate
- VERIFIED functions in our corpus that were never run: 24 of 139 today, at most 8 after M3

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| The VM is the ground truth, not the evaluator | It is the default engine, and the evaluator leaves the shipped binary | agent (follows Mark's 2026-12-24 decision) | design | med |
| Ground values come first, generated programs last | Ground values found the live bug, and need no program generator | agent | design | low |
| A disagreement is always a failure; a known one is listed with a reason | A tolerated mismatch hides the next one | agent | design | low |
| The join is an opt-in flag, not part of plain `verify` | `verify` must stay fast and must not run user code unasked | agent | compile | med |

### Design Freeze

Nothing is open. The first decision follows from one already made.

## Solution Design

### Why this belongs with the VM move

The verifier makes a claim about what a program does when it runs. Since v1.6.0 that means the VM. So
the comparison should be with the VM, and built once.

It does **not** have to wait for contracts on the VM (#2616). A ground-value check only calls an ordinary
function on the VM and gives the answer to `verify`. `--verify-contracts` is not involved.

It also helps the move: an operation that the VM changes by accident disagrees with the model.

### M1: fix string literals (P0, done 2026-12-27)

- `encodeStringLiteral` writes a backslash and every character outside printable ASCII as `\u{hex}`.
  `""` for a quote stays.
- Z3 characters stop at U+2FFFF. A literal above that is skipped with a reason, never encoded.
- Check the other direction: a counterexample containing `é` or a backslash must print as the source text.

Tried directly in Z3 4.15.4: `(str.len "\u{e9}a")` and `(str.len "\u{1f600}x")` are both 2.

### M2: ground-value gate (done 2026-12-28)

**As built:** `internal/smt/ground_values_test.go` (the check) and `ground_values_rows_test.go` (163
operations, 2135 inputs, about 35 seconds). It found three more false proofs, now fixed:

| Proved | At runtime | Fix |
|---|---|---|
| `absInt(a) >= 0`, also under `--int-model=int64` | `absInt` of the smallest int is negative | overflow warning, a violation under `int64` |
| `a / -1 > 0` for `a < 0`, also under `--int-model=int64` | the smallest int stays negative | same |
| `_list_extract(xs, -1, 2) == []` | starts at 0 and returns elements | offset clamped, as #2741 |

It differs from the plan below in four ways:

- It runs in one process in `internal/smt`, not through the CLI.
- The encoder has 14 tables, not four, and all are covered. Coverage is shown by removing an entry and
  requiring the row's result to change. Operators reach the encoder as type-class methods, so `a + b` does
  not cover `add_Int`; those entries have rows that call them by name.
- For int64 overflow, the model's differing answer must carry the overflow warning and must not be provable
  under `--int-model=int64`.
- `a % 0` and an out-of-range `charAt` stop with an error at runtime, and the encoder gives them a value.
  Proofs are partial-correctness (as the contracts guide says), so this is sound. Those rows are marked, and any other operation
  that does it fails.

The plan was:


A table-driven Go test. Each row is an operation, its parameter types and edge-case inputs:

```go
{Op: "substring(a, b, c)", Covers: "_str_slice", Params: ..., Inputs: ...}
```

For each row:

1. Compile a module that calls the operation on every input, and run it on the VM.
2. Generate one function per input, with `requires` fixing the inputs and `ensures` stating the VM's
   answer, and verify it.
3. Compare. Proved is agreement. A counterexample is a failure. Inconclusive and skipped are counted
   against a banked number, so losing precision is visible.

A runtime error is an answer too: for that input, `verify` must not prove any result value.

**Coverage is enforced.** The test walks `StringBuiltinSpecial`, `ListBuiltinSpecial`,
`NumericBuiltinSpecial` and `opaqueBuiltins`, and fails for an entry with neither a row nor a reason. A
new encoding cannot land unchecked.

**Inputs** always include: zero, negative, out of range, int64 limits, empty, one element, repeated
elements, `é`, an emoji, a quote, a backslash and a newline.

**Listed differences:** int64 overflow under `--int-model=unbounded`, and float rounding. Overflow rows
also run with `--int-model=int64`, where there must be no difference.

### M3: `ailang verify --exercise` (about 2 days)

For each VERIFIED function, run its contract on generated inputs and join the results:

| Row | Meaning | Exit |
|---|---|---|
| `VERIFIED (exercised: 100 inputs)` | proved, and it held when run | 0 |
| `VERIFIED (not exercised: <reason>)` | proved, never run | 0 |
| `CONTRADICTED` | proved, but false when run. **A bug in AILANG**, with the input and a request to report it | 1 |

- It reuses the generators and seeds of `ailang test`. When `requires` rejects most random inputs, it asks
  Z3 for inputs that satisfy it. Of the 24 functions not exercised today, narrow `requires` clauses are
  the most common reason.
- CI runs it over the examples and the standard library.
- It uses the evaluator until properties move to the VM. The output names the engine.

### M4: generated programs (done 2026-12-28)

M2 checks one operation at a time. The guarded `match` and same-name import bugs were in how constructs
*combine*. M4 generates small typed programs from literal, variable and wildcard arms with guards, shadowed names, records and
record updates, ADTs, tuples, options, helpers and imports. It runs each on the VM on four inputs and asks
`verify` to prove the answers. One input per program is also claimed to give something else; if that is
proved too, the encoding contradicts itself.

**As built:** `internal/smt/generated_programs_test.go`. 240 programs from a fixed seed run on every push (about
12 seconds), and 2000 from a new seed every night (`.github/workflows/race.yml`). A search of 4000 more
programs on four other seeds found no disagreement. About 96% of runs are decided; the test requires 90%.

- One program in eight also uses what the verifier refuses today: a function that shares its name with one
  in another module, and a guard on a constructor with fields. Refusing passes; a wrong answer fails.
- The two old bugs were put back by hand. Dropping `match` guards fails 106 checks, and resolving calls by bare name
  fails 25. The dropped-field bug (a record field with no SMT sort) is **not** covered: no
  generated record has such a field.
- It does not extend `internal/runner/vm_shadow_gen_test.go` as first planned. That generator is built on
  closures and recursion, which the encoder refuses.

### Files to Modify/Create

**New files:**
- `internal/smt/string_literal_test.go` (~80 LOC) - literals round-trip through Z3
- `internal/smt/ground_values_test.go` (~350 LOC) - the M2 gate
- `cmd/ailang/verify_exercise.go` (~250 LOC) - the M3 join

**Modified files:**
- `internal/smt/codegen_expr.go` (+20/-5 LOC) - `encodeStringLiteral`
- `internal/smt/witness.go` (+10 LOC) - satisfying inputs for M3, if the current converter is not enough
- `cmd/ailang/verify.go` (+15 LOC) - the `--exercise` flag
- `internal/smt/generated_programs_test.go` (~390 LOC) - M4
- `.github/workflows/race.yml` (+30 LOC) - the nightly search
- `docs/docs/guides/contracts.mdx` (+20 LOC) - `--exercise`, and what VERIFIED rests on
- `docs/docs/reference/limitations.md` (+5 LOC) - characters above U+2FFFF

No pipeline pass is added or changed.

## Examples

### M1

```
before:  ✓ VERIFIED size             (the program returns 2)
after:   ✗ VIOLATION size
             result: Int = 2
```

### M2

If the clamp from #2741 were removed again:

```
substring("abc", -1, 1): the VM returns "a", the verifier disagrees (counterexample)
```

## Alternatives Considered

- **Lean or another proof kernel.** It would remove trust in Z3, which has caused none of these bugs, and
  would keep trusting the translation, which has caused all but one. It adds a toolchain and narrows what
  can be proved.
- **A second solver (cvc5).** Cheaper, but it reads the same SMT-LIB. Worth reconsidering if a Z3 bug
  ever causes a false VERIFIED.
- **Proving the translation correct.** The strongest answer, and what Prattle does for a small scalar
  language. The cost is out of proportion to AILANG's surface today.
- **Only the join (M3).** Measured above: it would have found none of the known bugs.

## Success Criteria

- [x] `length("éa")` and `length("a\\b")` have one meaning in `verify` and `run`: TST-VRA-01, TST-VRA-02
- [x] Every encoded builtin has a row or a reason: TST-VRA-03
- [x] The gate can fail: TST-VRA-04. The original #2741 and M1 bugs were also put back by hand, and it caught both
- [x] A runtime error is never a proved value, except in the rows marked for it (`a % 0`, `charAt`): TST-VRA-05
- [x] `--exercise` reports all three rows and exits 1 on a contradiction: TST-VRA-06, TST-VRA-07
- [x] Generated programs agree on a fixed seed: TST-VRA-08
- [x] Verdicts on the contracts corpus do not change: TST-VRA-09 (58 example and stdlib files compared before and after M1, no difference)
- [x] M2 adds at most 60 seconds to CI: none to the test step (609 s, 623 s before). Its package takes 74 s longer, but runs beside slower ones

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-VRA-01 | integration | Given functions returning the length of `"éa"`, `"😀x"` and `"a\\b"`, when verified against the runtime's answer, then all are proved, and against the old wrong answer, then all are violations |
| TST-VRA-02 | unit | Given a string with a quote, backslash, newline, `é` and emoji, when encoded and read back from a Z3 model, then it is unchanged |
| TST-VRA-03 | unit | Given the four builtin tables, when the gate starts, then an entry with neither row nor reason fails by name |
| TST-VRA-04 | integration | Given an encoder with a wrong `startsWith`, `floatToInt` or `<=`, when the gate runs, then it fails naming the operation and the input |
| TST-VRA-05 | integration | Given a division by zero or a negative shift, when the gate runs, then no result value is proved for it unless its row is marked |
| TST-VRA-06 | e2e | Given a verified function, one with an unreachable generator and a planted contradiction, when `verify --exercise` runs, then each gets its own row |
| TST-VRA-07 | e2e | Given the planted contradiction, when `verify --exercise --json` runs, then it exits 1 and the input is in the report |
| TST-VRA-08 | integration | Given a fixed seed, when generated programs are checked, then no verdict contradicts the VM |
| TST-VRA-09 | e2e | *(regression surface)* Given `examples/runnable/contracts/*.ail`, when verified before and after M1, then every verdict is the same |

## Conflict Surface

M1 changes how a literal is written in SMT-LIB. No parser, type, evaluator or VM file changes.

1. **Position extended:** string literals in SMT-LIB output.
2. **What else goes through it:** match patterns on strings (`codegen_control.go`), and the JSON and XML
   escaping facts (`codegen_opaque_builtins.go`), which encode a quote, brackets and escaped text.
   The facts about backslash escapes were written against the doubled form and must be checked again.
3. **Disambiguation:** a backslash is always written `\u{5c}`, so text that looks like an escape, such as
   `\u{41}`, cannot be read as one.
4. **Must still work:** `string_verify.ail`, `inbox_injection.ail`, `invoice.ail` and `quantifier_verify.ail`
   in `examples/runnable/contracts/`.
5. **Deliberate change:** a contract that verified only because of the wrong length is now a violation.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | +1 | Fixed seeds. The same program has one meaning in proof and at runtime |
| A2: Replayability | +1 | Every failure is a small program and an input |
| A3, A4: Effects, Authority | 0 | Only pure functions are run |
| A5: Verification | +1 | Verdicts are tested against the engine they describe |
| A6, A8, A9, A10: Concurrency, Syntax, Cost, Composability | 0 | No change |
| A7: Machines First | +1 | Agents act on VERIFIED without reading the code, so a false one is costly |
| A11, A12: Failure, Boundary | +1 | `CONTRADICTED` names a bug in AILANG, not in the user's code |

**Net score: +5**, no −1.

## Risks

| Risk | Mitigation |
|---|---|
| Solver timeouts make the gate flaky | Inputs are concrete, so queries are small. A timeout counts as inconclusive, never as agreement |
| The gate is read as a proof of correctness | The guide says it is testing: it finds disagreements, and cannot show there are none |
| M1 changes verdicts for users | Only for contracts that were wrong. The release notes say so |
| `--exercise` is slow | Opt-in, and limited to VERIFIED functions |

## Deferred Decisions

- The flag's name: agent may choose
- Whether `ailang publish` runs `--exercise`: human at review, after the cost is known

## Non-Goals

- Contracts checked by the VM during a run (#2616)
- Modelling IEEE floats
- Making inconclusive operations exact. The banked count shows which are worth it

## Verification Log

All checked on 2026-12-27 with `v1.6.4-33-ga7476dbd79` and Z3 4.15.4.

| # | Claim | How | Result |
|---|---|---|---|
| V1 | `length("éa") == 3` verifies, the run gives 2 | `ailang verify`, `ailang run` | VERIFIED; 2 |
| V2 | `length("a\\b") == 4` verifies, the run gives 3 | same | VERIFIED; 3 |
| V3 | A function returning `"payé"` or `"bill!"` "always has length 5" | same | VERIFIED; the run gives 4 |
| V4 | `ailang test` and `--verify-contracts` do catch V1 | ran both | both fail the contract |
| V5 | Raw bytes reach Z3 | `verify --verbose` | `(str.len "éa")` |
| V6 | `\u{...}` fixes it | Z3 directly | 2 and 2 |
| V7 | `ailang test` checks `ensures` on the evaluator | `internal/testing/contract_domain.go`, `bytecode_engine.go` | confirmed |
| V8 | Replay never looks at VERIFIED | read `witness.go` | only inconclusive results are replayed |
| V9 | No existing document covers this | `ailang docs search` (keyword fallback, no embeddings) and grep of `design_docs/planned` | nearest is M-RUNTIME-CONTRACT-PARITY M5 |
| V10 | The builtin tables named in M2 exist | `internal/smt/types.go`, `codegen_opaque_builtins.go` | confirmed |
| V11 | The spike's VM and evaluator answers were equal | compared on every row that ran | no difference |

`a << b` rows gave no verdict in the second run because the smallest int64 has no decimal literal. M2 writes
it as `0x8000000000000000`.

## Related Documents

- [M-RUNTIME-CONTRACT-PARITY](../m-runtime-contract-parity.md): which constructs both sides accept
- [M-VM-SINGLE-ENGINE](m-vm-single-engine.md): the move to the VM
- [M-VERIFY-MUTATION-GATE](../../implemented/v1_1_0/m-verify-mutation-gate.md): whether a contract is strong enough. This document asks whether the proof is true
- [M-VERIFY-RESULT-CACHE](../v1_1_0/m-verify-result-cache-proof-replay.md): a cached false VERIFIED would last longer
