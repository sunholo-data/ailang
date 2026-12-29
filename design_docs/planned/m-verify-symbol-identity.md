# M-VERIFY-SYMBOL-IDENTITY: every name the prover sends to Z3 means one thing

**Status**: Planned. Waiting for Mark's approval; no prover code changes before that.
**Target**: Stages 0 and 1 in a v1.8.2 patch release, Stage 2 in the next minor release
**Priority**: P0 for Stages 0 and 1 (false `VERIFIED` in released versions), P1 for Stage 2
**Estimated**: Stage 0 about 500 lines of test code; Stage 1 about 250 lines plus tests (prototype measured); Stage 2 about 800 lines changed, the least certain figure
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
- The generated test finds all nine on today's `dev`, and nothing after Stage 1.
- Every contract in the published packages whose result changes is explained. The prototype loses 1 proof of 995.
- After Stage 2, no contract is skipped because two modules share a function name (449 today).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: ship Stages 0 and 1 as v1.8.2, before Stage 2 | v1.8.1 users can get false proofs now. The alternative is one larger, later release | human | design | med |
| D2: until Stage 2, refuse a contract that uses a type name with two different definitions | Loses 1 published proof (`sunholo/crew_core` `policy.ruleSource`). The alternative keeps cases 4, 5 and 9 open | human | design | low |
| D3: a function named like a Z3 operator is *skipped* with a reason; any other clash the script check finds is an *error* | An error fails `ailang verify`. The first is a known limit the author can avoid by renaming; the second is a bug in the prover | human | design | low |
| D4: marks use `$` | `$` cannot occur in an AILANG identifier, so no user name can equal a marked one | compiler | design | high |

### Design Freeze

- [ ] D1: Stages 0 and 1 first, as v1.8.2 (recommended: yes; the release itself still needs its own go-ahead)
- [ ] D2: refuse differing type definitions until Stage 2 (recommended: yes)
- [ ] D3: skip for operator names, error for the rest (recommended: yes)

## Solution Design

### Overview

Three stages. The test comes first, so that it is seen to find the known mistakes before anything is fixed.

### Stage 0: a generated test

A Go test builds small random AILANG programs of one to three modules. They are made to clash: names come from a small pool that
includes Z3 operators, `result`, `_hof_h`, `Mk_0`, `Tuple2_0`, field names and names already used elsewhere in the
program. Programs contain functions, lets, lambdas, `forall`, records, constructors, aliases and imports.

For each program it compares three things:
1. the verdicts for the program as generated;
2. the verdicts for the same program with every name made unique;
3. for every proved contract, the runtime's answer on generated inputs.

A proof that disappears when names are made unique is a false proof, or a proof that depended on a name. A proof the
runtime contradicts is false whatever the cause. A difference from "proved" to "skipped" in the other direction is
allowed: refusing is safe. The renaming in 2 is done by the generator, which knows what each name refers to. It
does not use the prover's own lookup, so the two cannot share a mistake.

The test has a fixed seed in CI and a longer run by hand. **Acceptance: on today's `dev` it reports all nine causes.**
Cause 3 needs a tree with #3017 in it (`cc0ebdd39`). If a cause is not found, the generator is extended until it is.

### Stage 1: close the known causes and add a check

| Change | Closes | Where |
|---|---|---|
| Record and constructor field accessors always get `$fld_` | 8, and a field named `result` | `types.go` `smtRecordAccessor`, `from_ast.go:78` |
| The `forall` variable gets its own mark | 6 | `codegen_quantifier.go` |
| `_hof_h`, `_hof_t`, `_hof_acc`, `_hof_r`, `_hof_xs_N` become `$hof_…` | 7 | `hof_specialize.go`, `hof_inline.go`, `hof_find_index.go` |
| A call looks at local names before functions; calling a local function value is refused | 2 | `codegen_apps.go` |
| An alias or record name with two different definitions is refused | 4, 5, 9 | `type_aliases.go`, `record_names.go` |
| Z3 runs with `smtlib2_compliant=true`, so mixing Int and Real is an error | 4, 5, and mistakes of this sort not yet known | `solver.go` |
| **Script check** before Z3 runs, with a closed list of the operators the prover writes (below) | 1, 3, and later mistakes of this kind | new `script_guard.go` |

**The script check** reads the finished script and refuses it unless all of these hold:
1. Every symbol used is declared in the script, bound as a variable, or on the closed list.
2. No declared name is on the closed list.
3. No name is declared twice, and no variable hides a declaration. One pair is allowed: two record types may share a
   field name, because Z3 selects the accessor by the record's type.

The list holds the operators the prover itself writes, not all of Z3's. It does not have to be known to be complete: an operator
missing from it breaks rule 1, so the script is refused and nothing is proved. The prototype showed this. Its first
list lacked the bit operators, and the contracts that use them were refused until they were added.

One case is left: a user's function named like a Z3 operator that the prover never writes. That is safe if Z3 always uses
the script's own definition. It was tested on 4.16.0 with the 5,226 identifier-shaped names found in the Z3 binary and library, in 8 signatures
(41,808 runs). Z3 silently kept its own meaning for one name, `not`, which is on the list. TST-VSI-09 repeats this in
CI, so a new Z3 version cannot change it unnoticed.

The check knows nothing about how names were chosen. That is its value: the check in #3017 used the same rule as the
renaming, so it agreed with the renaming's mistake.

**The check does not replace the other rows.** It cannot see 2, 9 or half of 7: there the script is well formed and is about the
wrong thing.

**Measured with a prototype** of all seven rows, outside the repository, on 120 packages at 3 s per contract:

| | `dev` | Prototype |
|---|---:|---:|
| verified | 995 | 996 |
| skipped | 1,066 | 1,068 |
| inconclusive | 197 | 192 |
| error | 10 | 12 |
| counterexample / unknown | 4 / 3 | 4 / 3 |

None of the nine cases is proved. One proof is lost, by D2: `Strain` has two definitions in `sunholo/crew_core`.
Two are gained. Two skipped contracts (`sunholo/social_dynamics`) are now errors: their scripts use a record type that is never declared, an
existing mistake that rule 1 makes visible. The other moves are between skipped and inconclusive, close to the time limit.

The prototype also showed where this goes wrong. It first lost 40 proofs, for two reasons: facts about JSON values contain
`JBool_0` and `JArray_0` as fixed text (`codegen_opaque_builtins.go:184`, `:190`), and `codegen_record_sorts.go:170` reads
field names back out of a declaration's text. Both failed as visible errors or lost proofs, not as false ones.
20 of 486 prover tests fail with it:
- 16 compare script text and may be updated.
- 3 fail because the check refuses the accessor *functions* written for newtype records (`codegen_newtype_access.go`),
  which share a field's name on purpose. That pair needs its own mark, and these tests must pass unchanged.
- 1 has a hand-written script that uses `n` as a constant and as a parameter. The test's constant gets another name.

### Stage 2: one place that makes names

1. **A Go type for Z3 names.** `type Symbol struct{ text string }`, made only by functions such as
   `funcSymbol(module, name)`, `fieldSymbol(type, name)` and `ctorSymbol(type, name)`. Declaring and applying code takes a
   `Symbol`, so passing a raw string does not compile. Go cannot stop code from formatting text by hand; for that,
   the script check changes from "no clash" to "every declared name carries a mark".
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
- `internal/smt/name_clash_random_test.go` — generator and comparison (~500 LOC, new)
- `internal/smt/testdata/symbol_identity/` — the nine cases as fixtures (new)

**Stage 1**
- `internal/smt/script_guard.go` — the script check and its list (~200 LOC, new)
- `internal/smt/solver.go` — strict typing, call to the check
- `internal/smt/types.go` — accessor mark
- `internal/smt/from_ast.go` — accessor mark for constructor fields
- `internal/smt/codegen_quantifier.go` — `forall` variable
- `internal/smt/codegen_apps.go` — locals before functions
- `internal/smt/hof_specialize.go` — internal names
- `internal/smt/hof_inline.go` — internal names
- `internal/smt/hof_find_index.go` — internal names
- `internal/smt/type_aliases.go` — refuse differing aliases
- `internal/smt/record_names.go` — refuse differing records
- `internal/smt/codegen_opaque_builtins.go` — fixed accessor text
- `internal/smt/codegen_record_sorts.go` — reading fields back
- `internal/smt/codegen_newtype_access.go` — mark for accessor functions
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
| Function | bare name, `name_N` levels, `$spec_`, `$req_`, `$ob_`, `$facts_` | the same; operator names refused |
| Accessor | bare field name, `Ctor_N`, `Tuple2_0`, `$fld_` for reserved words | `$fld_…`; tuples as now, covered by the check |
| Constructor | bare name, `mk_<record>` | the same, covered by the check |
| Type | bare name, `Record_<fields>`, `TupleN` | the same; differing definitions refused |
| Variable | `$p_`, `$l_`, `$a_`, `$c_`, `$lq_`; bare in `forall` | all marked |
| Internal | `$ail.*`, `$math_*`, `$str_*`, `_hof_*`, `_list_*_N`, `result` | `_hof_*` marked; the rest covered by the check |

**Disambiguation:** a name with `$` comes from the prover. A name without it comes from the program and may not be on the
closed list, may not be declared twice, and may not be hidden by a variable.

**Programs that must still work:** `internal/smt/testdata/records/same_fields.ail`, `internal/smt/testdata/tuples/tuples.ail`,
`internal/smt/testdata/tuples/unit.ail`, `examples/runnable/contracts/shapes_verify.ail`, everything in
`internal/smt/testdata/same_names/`, and the 995 published proofs except the one named under D2.

**What deliberately changes:** the nine cases are no longer proved. A function named `div`, `abs`, `store` or `distinct` is
skipped with a reason until Stage 2, wherever it reaches the script. Five published packages define such a function (`duration`, `questions`,
`sql_builder`, `table_verbs`, and `social_dynamics` with `rem`). None of their proofs changed in the measurement. The text shown by `--verbose` changes.

## Examples

Today, for a program with its own `div`:

```
  ✓ VERIFIED f
```

After Stage 1:

```
  ⚠ SKIPPED f
    Reason: the function "div" has the name of a Z3 operator; rename it to verify this contract
```

After Stage 2 the contract is checked like any other, and refuted.

## Success Criteria

- [ ] The generated test reports all nine causes on code without the fixes — TST-VSI-01
- [ ] The nine cases are never proved — TST-VSI-02
- [ ] The generated test finds nothing after Stage 1 — TST-VSI-03
- [ ] The script check refuses each kind of clash and accepts two records with a shared field name — TST-VSI-04
- [ ] An operator missing from the closed list is refused, and Z3 prefers the script's definition for every other name — TST-VSI-09
- [ ] Mixing Int and Real is an error, never a verdict — TST-VSI-05
- [ ] Every changed result in the published packages is explained; at most the D2 proof is lost — TST-VSI-06
- [ ] Stage 2: no contract is skipped for a shared function name, and no proof uses another module's function — TST-VSI-07
- [ ] Stage 2: a declared name without a mark is refused — TST-VSI-08
- [ ] All tests passing, `docs/docs/guides/contracts.mdx` updated, changelog fragment added

## Testing Strategy

| ID | Level | Given | When | Then |
|---|---|---|---|---|
| TST-VSI-01 | generated | `dev` at `18aa4a08e` (and `cc0ebdd39` for cause 3) | the generated test runs | it reports each of the nine causes at least once |
| TST-VSI-02 | end to end | the nine fixtures | `ailang verify` runs | none is `verified`; the control beside each keeps its verdict |
| TST-VSI-03 | generated | Stage 1 applied | fixed seed in CI, 10,000 programs by hand | no proof depends on names, and the runtime contradicts none |
| TST-VSI-04 | unit | one script per kind of clash, and one with a shared field name | the check runs | each clash is refused by name; the shared field is accepted |
| TST-VSI-05 | unit | a script that passes a Real to an Int parameter, uses `=` across the two, and has both branches of `ite` | `Solve` runs | status is error in each case |
| TST-VSI-06 | measurement | the 120 packages | verified before and after | every change is listed with its reason, rerun alone if near the time limit |
| TST-VSI-07 | end to end | #3017's fixtures, from `cc0ebdd39` | `ailang verify` runs | verdicts match the same programs with unique names |
| TST-VSI-08 | unit | a script with an unmarked declaration | the check runs | it is refused |
| TST-VSI-09 | unit and solver | a script using an operator removed from the list; and the names taken from the installed Z3, in 8 signatures | the check runs; Z3 runs | the script is refused; no name outside the list keeps Z3's own meaning |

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
| V9 | Strict mode refuses Int with Real in `+`, `*`, `ite`, `=` and calls | five scripts | error in each; without it, `f(2.5)` for an Int parameter gives `sat` |
| V10 | After an error Z3 can still print `sat` or `unsat` | output of V9 | confirmed. `Solve` accepts `unsat` only at the start of the output, so an earlier error is not a proof; TST-VSI-05 pins this |
| V17 | For names outside the list, the script's definition wins over Z3's | 5,226 names × 8 signatures on 4.16.0. Names are whole strings of up to 24 characters in the binary and library. Control: of 81 operator names written down separately, 78 are among them; missing are `card`, `as_array` and `array_ext` (Z3 spells the last two with a dash) | only `not` keeps Z3's meaning, and it is on the list |
| V18 | An operator missing from the list is refused | prototype before the bit operators were added | the scripts that used them were refused |
| V11 | Strict mode alone loses no proof | 120 packages | 995 before, 996 after |
| V12 | The script check alone cannot see causes 2 and 9 | scan of their scripts; prototype on 9 before the refusal | confirmed |
| V13 | The type checker already has a module-aware type key | `internal/types/nominal.go:34` | confirmed |
| V14 | No existing generated-program test covers the prover | search for `testing/quick`, `rapid` and `func Fuzz` in tests | only `internal/parser/fuzz_test.go` |
| V15 | No other package reads the prover's names | search for `smt.` name helpers and script text outside `internal/smt` | only `cmd/ailang/verify_print.go`, which prints the script, and tests |
| V16 | Strict mode, the seven Stage 1 rows and the nine cases | prototype, table above | confirmed |

## Related Documents

- [m-verify-qualified-names](m-verify-qualified-names.md): the design this replaces, with the five review rounds
- [m-verify-coverage-tail](v0_64_0/m-verify-coverage-tail.md): T1 wants callees keyed by module and name; Stage 2 does that half
- [m-smt-well-sorted-preflight](m-smt-well-sorted-preflight.md): M2 and M3 plan a resolver and a checker for Z3 scripts so that Z3 errors become skips. This
  design needs less and has another purpose, false proofs. Its script check can grow into M3
- [m-v1-nominal-type-identity](v1_0_0/m-v1-nominal-type-identity.md): gave types their module in the type checker; the prover was left out
- [m-verify-runtime-agreement](v1_7_0/m-verify-runtime-agreement.md): `--exercise`, which Stage 0 reuses

## Review

**Round 1, 2026-12-29: blocked.** Only `gpt-6.3-astra` could be reached; Kimi, Gemini and GLM could not. Its objection: Stage 1
made soundness depend on recognising every Z3 operator, and nothing showed the list was complete. **It was right.** The
check then refused declared names from a hand-written list, so a forgotten operator would have been a silent false proof.

Changed: the closed list with rule 1, the measurement in V17, and TST-VSI-09. The prototype was changed and measured again.

---

**Document created**: 2026-12-29
