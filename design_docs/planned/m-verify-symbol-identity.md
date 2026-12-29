# M-VERIFY-SYMBOL-IDENTITY: every name the prover sends to Z3 means one thing

**Status**: Planned. Approved by Mark on 2026-12-29 (D1 and D2 as recommended). Stages 0 and 1 built on 2026-12-29; Stage 2 not started; the v1.8.2 release needs its own go-ahead.
**Target**: Stages 0 and 1 in a v1.8.2 patch release, Stage 2 in the next minor release
**Priority**: P0 for Stages 0 and 1 (false `VERIFIED` in released versions), P1 for Stage 2
**Estimated**: Stage 0 about 500 lines of test code; Stage 1 about 270 lines plus tests (prototype measured); Stage 2 about 800 lines changed, the least certain figure
**Dependencies**: None
**Planner-Lane**: opus-required (proof soundness)
**Lane** (PROGRAM.md): AILANG fix
**Replaces**: [m-verify-qualified-names](m-verify-qualified-names.md) Stage 1 (issue [#3017](https://github.com/sunholo-data/ailang/issues/3017))
**Quorum**: triggers 1 (freeze items) and 2 (changes shared machinery) fire. Result: see [Review](#review)

## Problem Statement

`ailang verify` can print `VERIFIED` for a contract that is false. Nine separate causes are known, and they are one
mistake: the prover writes AILANG names into a Z3 script as they are. Functions, fields, constructors, types, Z3's own
operators and the prover's internal names then share one namespace, and two different things can have the same name.

Each case below was run on 2026-12-29 with Z3 4.16.0. `verify` proves the contract and the runtime contradicts it.
v1.8.0 and v1.8.1 are the official, checksum-verified downloads.

| # | Cause | Smallest example | v1.8.0 and v1.8.1 |
|---|---|---|---|
| 1 | A function named like a Z3 operator (`div`, `abs`, `to_real`, `ite`) replaces that operator in the whole script, even when it is an imported module's private helper | `func div(..)` and a contract that uses `/` | false proof |
| 2 | A call to a local variable that holds a function uses the global function of that name | `let inc = five; inc()` | false proof |
| 3 | A module name and function name joined with a dot can be a Z3 operator: `str` and `len` | `str.len` | skipped; false proof only with #3017, which is now out of `dev` |
| 4 | Two modules define a type alias of one name differently. The first is used for both, and Z3 converts between Int and Real without saying so | `type Amt = int`, `type Amt = float` | false proof |
| 5 | The same with named record types | `type R = { x: int }`, `type R = { x: float }` | false proof |
| 6 | A `forall` variable hides a function without arguments of the same name | `forall six: 0..3 => …` with `func six()` | false proof |
| 7 | Internal names such as `_hof_h` are legal AILANG names | a parameter `_hof_h` used in a `map` lambda | false proof |
| 8 | The generated accessor for a constructor's first field is also a legal constructor name | `Mk(int, int)` and a constructor `Mk_0` | false proof |
| 9 | As 4, but the wrong type is used consistently, so nothing in the script disagrees | below | false proof |

Case 9 was found while this design was written:

```ailang
module s/top
import s/a1 (one)          -- s/a1 has: export type Amt = int
import s/a2 (Amt, same)    -- s/a2 has: export type Amt = float
export pure func f(x: Amt) -> bool
  ensures { result == true }
{ x * x >= x }
```

`verify` reports `✓ VERIFIED f`. `f(0.5)` returns `false`. The same function with `x: float` is refuted correctly.

**Five review rounds on #3017 each found another pair of names.** A tenth fix for a tenth pair would not show that
none is left. The fix has to make a clash impossible to write, and a test has to look for cases nobody thought of.

**How much this has mattered so far.** No published package is known to have a false proof. All 1,383 scripts generated
for the published packages were scanned. 33 (in 10 packages) declare one name twice or use a Z3 operator's name. In
most, a function has the name of a record field, and Z3 can tell those apart by type. Of 1,037 published proofs, 822 were
also run against the runtime and none was contradicted. The other 215 could not be run.

## Goals

**Primary goal:** no choice of AILANG names can change what a contract means to Z3.

**Success metrics:**
- None of the nine cases is proved.
- The generated test finds each cause that `dev` has when its fix is taken out, and nothing after Stage 1.
- Every contract in the published packages whose result changes is explained. The prototype loses 1 proof of 995.
- After Stage 2, no contract is skipped because two modules share a function name (449 today).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: ship Stages 0 and 1 as v1.8.2, before Stage 2 | v1.8.1 users can get false proofs now. The alternative is one larger, later release | human | design | med |
| D2: until Stage 2, refuse a contract that uses a type name with two different definitions | Loses 1 published proof (`sunholo/crew_core` `policy.ruleSource`). The alternative keeps cases 4, 5 and 9 open | human | design | low |
| D3: marks use `$` | `$` cannot occur in an AILANG identifier, so no user name can equal a marked one | compiler | design | high |

### Design Freeze

- [x] D1: Stages 0 and 1 first, as v1.8.2 (approved 2026-12-29; the release itself still needs its own go-ahead)
- [x] D2: refuse differing type definitions until Stage 2 (approved 2026-12-29)

## Solution Design

### Overview

Three stages. The test comes first, so that it is seen to find the known mistakes before anything is fixed.

### Stage 0: a generated test

A Go test builds small random AILANG programs: a main module and two libraries. They are made to clash. Names come from a small pool that
includes Z3 operators, `result`, `_hof_h`, `Mk_0`, `Tuple2_0`, field names and names already used elsewhere in the
program. Each program also has one theme, a kind of clash that is too rare to come up by chance.

**The bytecode VM is the judge**, as in the existing `TestGeneratedProgramsAgreeWithVM`
([m-verify-runtime-agreement](v1_7_0/m-verify-runtime-agreement.md) M4), whose names never clash. Each expression runs on the VM first. Then the test
claims that the result equals the VM's answer, which must not be refuted, and that it differs, which must not be proved. For contracts
over all inputs, the VM looks for an input that contradicts a proof. Skipping is always allowed.

An earlier version of this design compared each program with a copy that had unique names. The VM needs no second copy
and also finds mistakes that have nothing to do with names.

The test has a fixed seed in CI (60 programs, about 15 s) and searches with a new seed every night (`race.yml`). **Acceptance: with the fix for a cause taken
out, the test reports that cause** (table below). Cause 3 is the exception. It existed only with #3017, which is no longer in `dev`,
and its form (a function name with a dot) cannot be generated; the mark and the script check cover it.

| Fix taken out, script check off | Programs of 60 with a wrong verdict |
|---|---|
| nothing | 0 |
| function mark (1, 3) | 3 |
| local call (2) | 0; 4 with the function mark out as well, so two layers hold it |
| refused type names (4, 5, 9) | 5 |
| the same and strict mode | 8 |
| `forall` mark (6) | 3 |
| `$hof_` mark (7) | 3 |
| field mark (8) | 3 |

### Stage 1: close the known causes and add a check

| Change | Closes | Where |
|---|---|---|
| Every user function is written as `$f_<name>` | 1, 3 | one helper, used in `callee_resolver.go`, `codegen_apps.go`, `unroll.go`, `codegen.go`, `codegen_seq_hint.go` |
| Record and constructor field accessors always get `$fld_` | 8, and a field named `result` | `types.go` `smtRecordAccessor`, `from_ast.go:78` |
| The `forall` variable gets its own mark | 6 | `codegen_quantifier.go` |
| `_hof_h`, `_hof_t`, `_hof_acc`, `_hof_r`, `_hof_xs_N` become `$hof_…` | 7 | `hof_specialize.go`, `hof_inline.go`, `hof_find_index.go` |
| A call looks at local names before functions; calling a local function value is refused | 2 | `codegen_apps.go` |
| An alias or record name with two different definitions is refused | 4, 5, 9 | new `type_refusals.go`, which also refuses lower-case constructors, types with the name of a Z3 type, and two needed types that share a constructor |
| Z3 runs with `smtlib2_compliant=true`, so mixing Int and Real is an error, except in the arguments of a `define-fun` (V9) | mistakes of this sort not yet known | `solver.go` |
| **Script check** before Z3 runs (below) | nothing on its own; it reports a name that one of the rows above missed | new `script_guard.go` |

**The script check** reads the finished script and refuses it unless all of these hold:
1. Every declared name has a form that no Z3 operator the prover uses has: it starts with `$` or a capital letter, or is one of the
   prover's own `mk_…`, `_list_…` and `result`.
2. Every symbol used is declared, bound as a variable, or on a list of the operators the prover writes.
3. No name is declared twice, and no variable hides a declaration. One pair is allowed: two record types may share a
   field name, because Z3 selects the accessor by the record's type. The accessor functions the prover writes for a newtype
   (`codegen_newtype_access.go`) share the mark and the reason.

Rule 1 does not depend on the list in rule 2 being complete. An operator missing from the list only means that a script is
refused. In the prototype the bit operators were missing at first, and the contracts that use them were refused. Rule 2 also found the
one place where the prototype had forgotten a mark (`findPlan_2`).

AILANG accepts constructors in lower case (`type T = mk(int)`). Until Stage 2 marks constructors, a contract that uses one is
refused before its script is built. The script check alone is not enough, because a constructor called `mk_R` or `result` has a form
rule 1 allows. The prototype has only the script check; with it, none of the published contracts is affected.

The check knows nothing about how names were chosen. That is its value: the check in #3017 used the same rule as the
renaming, so it agreed with the renaming's mistake. It runs where the prover builds a script, not inside `Solve`, because tests pass
hand-written scripts to `Solve`.

**The check does not replace the other rows.** It cannot see 2, 9 or half of 7: there the script is well formed and is about the
wrong thing.

**Measured with a prototype** of all eight rows, outside the repository, on 120 packages at 3 s per contract:

| | `dev` | Prototype |
|---|---:|---:|
| verified | 995 | 996 |
| skipped | 1,066 | 1,067 |
| inconclusive | 197 | 193 |
| error | 10 | 12 |
| counterexample / unknown | 4 / 3 | 4 / 3 |

None of the nine cases is proved, and 1 is now refuted with the right counterexample. One proof is lost, by D2: `Strain` has two definitions in `sunholo/crew_core`.
Two are gained. Two skipped contracts (`sunholo/social_dynamics`) are now errors: their scripts use a record type that is never declared, an
existing mistake that rule 2 makes visible. The other moves are between skipped and inconclusive, close to the time limit.

The prototype also showed where this goes wrong. It first lost 40 proofs, for two reasons: facts about JSON values contain
`JBool_0` and `JArray_0` as fixed text (`codegen_opaque_builtins.go:184`, `:190`), and `codegen_record_sorts.go:170` reads
field names back out of a declaration's text. Both failed as visible errors or lost proofs, not as false ones.
41 of 486 prover tests fail with it. Three of them show a real gap: the check refuses the accessor *functions* written for newtype
records (`codegen_newtype_access.go`), which share a field's name on purpose. That pair needs its own mark, and
those tests must pass unchanged. The others compare script text, or pass hand-written scripts to `Solve`. This was
judged from the failure messages, not one test at a time. **A test that checks a verdict may not be changed to pass.**

### Stage 2: one place that makes names

1. **A Go type for Z3 names.** `type Symbol struct{ text string }`, made only by functions such as
   `funcSymbol(module, name)`, `fieldSymbol(type, name)` and `ctorSymbol(type, name)`. Declaring and applying code takes a
   `Symbol`, so passing a raw string does not compile. Go cannot stop code from formatting text by hand; for that,
   rule 1 of the script check changes to "every declared name starts with `$`", constructors and types included.
2. **Functions carry their module**, as `$f_std/list.map` (`:` is not allowed in an unquoted Z3 name). Two modules' `map` are then two names, and the refusal that skips 449
   contracts can go. The lookup takes `(module, name)` from the call instead of the bare name.
3. **Types carry their module**, using `types.NominalKey`, which the type checker already uses. Aliases are resolved in the scope of
   the module that wrote them. This replaces the refusal in D2.
4. **Every variable gets a number** when it is introduced, such as `$l12_x`, so that no variable can hide another.
5. **Names outside ASCII are quoted.** AILANG allows `hé` as a name; Z3 rejects it unquoted, so such a contract is an error today.

Tables keyed by bare name (15 package-level maps in `internal/smt`, and more in structs) are keyed by `Symbol`, and code that reads declarations back out of
text uses the structure it came from. Messages, counterexamples and `--json` keep showing the AILANG name.

**What to expect from removing the refusal:** #3017's prototype turned the 449 skipped contracts into 36 to 44 proofs. Most of the rest meet another
limit next.

### Files to Modify/Create

**Stage 0**
- `internal/smt/name_clash_generated_test.go` — generator and comparison (~650 LOC, new)
- `.github/workflows/race.yml` — nightly search with a new seed
- `internal/smt/testdata/symbol_identity/` — the nine cases as fixtures (new)

**Stage 1**
- `internal/smt/script_guard.go` — the script check, its list and the function mark (~300 LOC, new)
- `internal/smt/solver.go` — strict typing
- `internal/smt/callee_resolver.go` — function mark
- `internal/smt/unroll.go` — function mark
- `internal/smt/codegen.go` — function mark
- `internal/smt/codegen_seq_hint.go` — function mark
- `internal/smt/types.go` — accessor mark
- `internal/smt/from_ast.go` — accessor mark for constructor fields
- `internal/smt/codegen_quantifier.go` — `forall` variable
- `internal/smt/codegen_apps.go` — locals before functions
- `internal/smt/hof_specialize.go` — internal names
- `internal/smt/hof_inline.go` — internal names
- `internal/smt/hof_find_index.go` — internal names
- `internal/smt/type_refusals.go` — the refused type names and their reasons (~100 LOC, new)
- `internal/smt/record_names.go` — uses them
- `internal/smt/verify_encode.go` — skips a function that needs one
- `internal/smt/verify.go` — a script with an undeclared symbol is a skip
- `internal/smt/model_format.go` — field names without the mark
- `internal/smt/witness.go` — field names without the mark
- `internal/smt/tuple_sorts.go` — accessor mark
- `internal/smt/codegen_opaque_builtins.go` — fixed accessor text
- `internal/smt/codegen_record_sorts.go` — reading fields back
- `docs/docs/guides/contracts.mdx` — names and types that are refused

**Stage 2**
- `internal/smt/symbol.go` — the `Symbol` type and its constructors (new)
- `internal/smt/callee_resolver.go` — lookup by module and name
- `internal/smt/callee_identity.go` — the bare-name refusal, removed
- the other files of `internal/smt` that write or read Z3 text; 37 match a search for formatted declarations and prefix checks

## Conflict Surface

No syntax, type checking or runtime behaviour changes. The shared position is the Z3 script.

| Position in the script | What lives there today | After Stage 1 |
|---|---|---|
| Function | bare name, `name_N` levels, `$spec_`, `$req_`, `$ob_`, `$facts_` | `$f_name`, `$f_name_N`; the rest the same |
| Accessor | bare field name, `Ctor_N`, `Tuple2_0`, `$fld_` for reserved words | `$fld_…`; tuples as now, covered by the check |
| Constructor | bare name, `mk_<record>` | the same; lower-case names refused |
| Type | bare name, `Record_<fields>`, `TupleN` | the same; differing definitions refused |
| Variable | `$p_`, `$l_`, `$a_`, `$c_`, `$lq_`; bare in `forall` | all marked |
| Internal | `$ail.*`, `$math_*`, `$str_*`, `_hof_*`, `_list_*_N`, `result` | `_hof_*` marked; the rest covered by the check |

**Disambiguation:** a name with `$` comes from the prover, or is a program's name with its mark. The unmarked names left are constructors and types, which
start with a capital, and the prover's `mk_…`, `_list_…` and `result`. A program can no longer produce any of the last three.

**Programs that must still work:** `internal/smt/testdata/records/same_fields.ail`, `internal/smt/testdata/tuples/tuples.ail`,
`internal/smt/testdata/tuples/unit.ail`, `examples/runnable/contracts/shapes_verify.ail`, everything in
`internal/smt/testdata/same_names/`, and the 995 published proofs except the one named under D2.

**What deliberately changes:** the nine cases are no longer proved. A contract that uses a type name with two definitions, or a
constructor in lower case, is skipped with a reason until Stage 2. The text shown by `--verbose` changes.

## Examples

Today, for a program with its own `div`:

```
  ✓ VERIFIED f
```

After Stage 1 (measured with the prototype):

```
  ✗ VIOLATION f
    Counterexample:
      n: Int = 9
```

## Success Criteria

- [x] The generated test reports each cause when its fix is taken out (cause 3: see Stage 0) — TST-VSI-01
- [x] The nine cases are never proved — TST-VSI-02
- [x] The generated test finds nothing after Stage 1 — TST-VSI-03
- [x] The script check refuses each kind of clash and accepts two records with a shared field name — TST-VSI-04
- [x] A script that uses a symbol the check does not know is refused — TST-VSI-09
- [x] Mixing Int and Real in an expression is an error, never a verdict — TST-VSI-05
- [x] Refusals name the clash, and counterexamples show AILANG names — TST-VSI-10
- [x] Every changed result in the published packages is explained; at most the D2 proof is lost — TST-VSI-06
- [ ] Stage 2: no contract is skipped for a shared function name, and no proof uses another module's function — TST-VSI-07
- [ ] Stage 2: a declared name without a mark is refused — TST-VSI-08
- [ ] All tests passing, `docs/docs/guides/contracts.mdx` updated, changelog fragment added

## Testing Strategy

| ID | Level | Given | When | Then |
|---|---|---|---|---|
| TST-VSI-01 | generated | Stage 1 with one fix taken out and the script check off | the generated test runs | it reports a wrong verdict |
| TST-VSI-02 | end to end | the nine fixtures | `ailang verify` runs | none is `verified`; the control beside each keeps its verdict |
| TST-VSI-03 | generated | Stage 1 applied | fixed seed in CI, 10,000 programs by hand | the VM contradicts no verdict |
| TST-VSI-04 | unit | one script per kind of clash, one with an unmarked function, and one with a shared field name | the check runs | each clash is refused by name; the shared field is accepted |
| TST-VSI-05 | unit | a script that adds a Real to an Int | `Solve` runs | status is error |
| TST-VSI-06 | measurement | the 120 packages | verified before and after | every change is listed with its reason, rerun alone if near the time limit |
| TST-VSI-07 | end to end | #3017's fixtures, from `cc0ebdd39` | `ailang verify` runs | verdicts match the same programs with unique names |
| TST-VSI-08 | unit | a script with an unmarked declaration | the check runs | it is refused |
| TST-VSI-09 | unit | a script using an operator that was taken off the list | the check runs | the script is refused, and the contract is skipped |
| TST-VSI-10 | end to end | the fixtures | `ailang verify` runs | the reason names the clash; a model has no `$` in it |

Each fix is also removed once to see its test fail.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Names are made in a fixed order; the generated test uses a fixed seed |
| A2: Replayability | 0 | Traces unchanged |
| A3: Effect Legibility | 0 | No effect rows change |
| A4: Explicit Authority | 0 | No capabilities involved |
| A5: Bounded Verification | +1 | `VERIFIED` no longer depends on the choice of names |
| A6: Safe Concurrency | 0 | The verifier's package-level state stays as it is |
| A7: Machines First | +1 | An agent can trust a proof without knowing Z3's operator names |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | 0 | Time limits unchanged |
| A10: Composability | +1 | Adding a module cannot change the meaning of a proof |
| A11: Structured Failure | 0 | Existing reason codes |
| A12: System Boundary | +1 | What crosses to Z3 is checked at the boundary |

Net +4, no hard violation.

## Alternatives considered

- **Fix the nine cases only.** This is Stage 1 without the check and the generated test. It is what the last five rounds did.
- **Stage 2 only.** It closes the same cases, but touches about 37 files, and v1.8.1 stays wrong meanwhile.
- **Rely on `--exercise`.** It contradicts causes 1 to 8, but not 9: it has no generator for a parameter whose type is an alias. It also could not run 215 of the
  1,037 published proofs. It is a second opinion, not a guard.
- **Separate Z3 processes or scopes for each kind of name.** Z3 has one namespace per script, so this is not possible.

## Deferred Decisions

- The exact spelling of marks other than `$` — agent may choose
- Size and shape of the generated programs — agent may choose, subject to TST-VSI-01
- Whether Stage 2 lands as one change or by kind of name — agent may choose; `dev` must pass after each step
- Whether `--exercise` runs by default — human, in a separate decision

## Non-Goals

- Generic functions called at several types (T1's second half in [m-verify-coverage-tail](v0_64_0/m-verify-coverage-tail.md))
- A full type checker for Z3 scripts (M3 of [m-smt-well-sorted-preflight](m-smt-well-sorted-preflight.md)); strict mode covers the part that caused false proofs
- Overflow, NaN and unrolling depth, which have their own caveats in the output

## What this does not show

The generated test samples programs; it proves nothing about those it did not generate. The false proofs known so far come from names and types. A wrong
translation of an operator would pass the script check, and only the runtime comparison could find it. Strict mode was tested on Z3 4.16.0 only.

Z3 still converts an Int or Real argument of a `define-fun`, even in strict mode. For those calls the refused type names are the only protection. Stage 2 should compare the
argument types itself.

Until Stage 2, a place that *uses* a function and forgets the mark is caught only if the bare name is not an operator. For a function called `div`
it would silently mean division. The generated test draws its names from exactly those operators for this reason. Stage 2 makes it a compile error.

## Verification Log

| # | Claim | Check | Result |
|---|---|---|---|
| V1 | Causes 1, 2, 4 to 8 are proved by v1.8.0, v1.8.1 and `dev`, and contradicted at runtime | each run on the three builds, and with `--exercise` | confirmed |
| V2 | Cause 3 needs #3017 | same program on v1.8.0, v1.8.1, `dev` with and without #3017 | skipped, skipped, verified with it, skipped without |
| V3 | Cause 9 is in both official releases | program above; `ailang run` with 0.5 | proved by both; runtime prints `false` |
| V4 | `--exercise` does not run cause 9 | output of `--exercise` | "no generator for parameter x: Amt" |
| V5 | `$` cannot be in an identifier | `readIdentifier` in `internal/lexer/lexer.go:359` takes letters, digits, `_` and `'`; a parameter `$x` run through `ailang check` | confirmed (`parameter must be a name, got $`); a letter is `unicode.IsLetter`, so names outside ASCII are allowed |
| V6 | A name outside ASCII is a Z3 error today | `func hé` called in a verified function | `unexpected character`; accepted as `\|…\|` |
| V7 | Aliases are taken from the first module that defines them | read `type_aliases.go`, `collectASTTypeAliases` | confirmed |
| V8 | Record aliases likewise, with no conflict recorded; for types with constructors it is recorded | read `record_names.go:110-148` | confirmed |
| V9 | Strict mode refuses Int with Real | 17 scripts | **corrected on 2026-12-29:** an error in `+ / = > ite div`, constructors, sequences and calls of a `declare-fun`. An argument of a `define-fun` is still converted: `(f 2.5)` with an Int parameter gives `sat` |
| V10 | After an error Z3 can still print `sat` or `unsat` | output of V9 | confirmed. `Solve` accepts `unsat` only at the start of the output, so an earlier error is not a proof; TST-VSI-05 pins this |
| V17 | Marking functions does not depend on a complete operator list | cause 1 on the prototype | refuted with the right counterexample, not merely refused |
| V18 | An operator missing from the list is refused | prototype before the bit operators were added | the scripts that used them were refused |
| V19 | Constructors may be in lower case | `type T = mk(int) \| Nu` through `ailang check` | accepted |
| V11 | Strict mode alone loses no proof | 120 packages | 995 before, 996 after |
| V12 | The script check alone cannot see causes 2 and 9 | scan of their scripts; prototype on 9 before the refusal | confirmed |
| V13 | The type checker already has a module-aware type key | `internal/types/nominal.go:34` | confirmed |
| V14 | A generated-program test for the prover exists already | read `internal/smt/generated_programs_test.go` and `race.yml` | **corrected on 2026-12-29:** the first search missed it. `TestGeneratedProgramsAgreeWithVM` compares proofs with the VM, but its names never clash |
| V20 | Marking the unrolled function's name everywhere is safe | existing `TestObligationsInsideDefinitions` | **false, found while building:** the name is also a lookup key, and marking it there dropped the check of a recursive call's `requires`. The prototype had this mistake |
| V22 | Strict mode changes only type checking | command test `TestVerify_UnitWitnessReplays` | **false, found while building:** `get-model` then leaves out inputs the solver did not need. `Solve` turns strict mode off just before it |
| V23 | 10,000 generated programs | four seeds, by hand | 62,499 proofs, none contradicted by the VM |
| V21 | Stage 1 on 120 packages | same limits, slow ones rerun alone | one proof lost, `ruleSource` (D2) |
| V15 | No other package reads the prover's names | search for `smt.` name helpers and script text outside `internal/smt` | only `cmd/ailang/verify_print.go`, which prints the script, and tests |
| V16 | Strict mode, the other Stage 1 rows and the nine cases | prototype, table above | confirmed |

## Related Documents

- [m-verify-qualified-names](m-verify-qualified-names.md): the design this replaces, with the five review rounds
- [m-verify-coverage-tail](v0_64_0/m-verify-coverage-tail.md): T1 wants callees keyed by module and name; Stage 2 does that half
- [m-smt-well-sorted-preflight](m-smt-well-sorted-preflight.md): M2 and M3 plan a resolver and a checker for Z3 scripts so that Z3 errors become skips. This
  design needs less and has another purpose, false proofs. Its script check can grow into M3
- [m-v1-nominal-type-identity](v1_0_0/m-v1-nominal-type-identity.md): gave types their module in the type checker; the prover was left out
- [m-verify-runtime-agreement](v1_7_0/m-verify-runtime-agreement.md): its M4 test compares generated programs with the VM; Stage 0 adds clashing names

## Review

**Round 1, 2026-12-29: blocked.** Only `gpt-6.3-astra` could be reached; Kimi, Gemini and GLM could not. Its objection: Stage 1
made soundness depend on recognising every Z3 operator, and nothing showed the list was complete. **It was right.** The
check then refused declared names from a hand-written list, so a forgotten operator would have been a silent false proof.

**Round 2, same day: blocked,** again by `gpt-6.3-astra` alone. The check had been changed to refuse any symbol it does not know. The
objection: if an operator is missing from the list and a function has its name, the use counts as declared, and the false
proof is back. **Right again.** Checking names against a list cannot be made safe.

Changed after round 2: functions are marked in Stage 1 instead of Stage 2, so a function's name cannot equal an operator's.
The prototype was changed and measured again; the figures above are from that version. **No reviewer has seen this
version.** The process allows one repeat, and it is used.

---

**Document created**: 2026-12-29
