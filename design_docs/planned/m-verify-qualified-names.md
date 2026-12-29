# M-VERIFY-QUALIFIED-NAMES: the prover identifies functions by module and name

**Status**: **Not going ahead.** Stage 1 (the renaming) was taken out of `dev` on 2026-12-29 with Mark's approval, before any release, because review round 5 found a false proof it introduced and seven older ones. Stage 1b and the soundness fixes stay on `dev`. Replaced by [m-verify-symbol-identity](m-verify-symbol-identity.md).
**Target**: the next minor release after v1.8.0
**Priority**: P1
**Estimated**: about 420 lines of code and 450 of tests, one agent session per stage, most of it test runs (`go test ./internal/smt` takes 2 to 3 minutes)
**Dependencies**: None
**Planner-Lane**: opus-required (proof soundness)
**Issue**: [#3017](https://github.com/sunholo-data/ailang/issues/3017), backlog row 33

## Problem Statement

`ailang verify` finds the functions a contracted function calls by their bare name. When two loaded
modules define the same name and the lookup would pick the other one, the contract is skipped:

> Function "parse" calls std/option.map, but another loaded module (std/list) also defines "map" and
> the verifier resolves callees by bare name

The refusal is right. Before it existed the lookup proved a contract about the wrong function
(M-VERIFY-SOUNDNESS-COVERAGE, S7). But it means that combining packages switches proofs off, and the
author can only fix it by renaming a function in somebody else's module.

**Measured 2026-12-29**, official v1.8.0 (checksum verified), Z3 4.16.0, 3 s per contract, on the newest
cached version of all 145 `sunholo/*` and `world/*` packages, 119 of which have results to compare:

| | Count |
|---|---:|
| Functions with a contract to prove | 2,279 |
| verified / skipped / inconclusive / error / unknown / counterexample | 987 / 1,062 / 190 / 34 / 3 / 3 |
| **Skipped with a name collision among the reasons** | **449**, in 63 packages |
| … where it is the only reason reported | 216 |
| Collisions: standard library with itself | 168 |
| Collisions: package with package | 139 |
| Collisions: package with standard library, either way round | 142 |

The most frequent names are `concat` 54, `empty` 46, `length` 36, `sortBy` 35, `get` 34, `pi` 29.
Not covered: 62 modules that did not compile in the scratch copy, and part of `ailang_parse`, which hit
the time cap. The `package_health` demo has 28 contracts: 8 proved, 20 skipped.

### What fixing the names would recover

A throwaway prototype of the design below (not in the repository) was run on the same files:

| The 449 contracts | Count |
|---|---:|
| proved | 36 (14 of them to a bounded depth) |
| inconclusive, that is, now attempted | 51 |
| counterexample | 1 |
| still skipped, for a different reason | 299 |
| still skipped because of a name (rule 4) | 30 |
| Z3 error, where they were skipped (Stage 1b) | 23 |
| no result (time cap) | 9 |

**So the name lookup is the first obstacle for these contracts, seldom the only one.** In the demo the
prototype proves nothing more: still 8 of 28. The next obstacles, for the 352 contracts still skipped or in
error:

| Next obstacle | Count |
|---|---:|
| a callee signature with a type variable or function type (`Option[v]`, `Deque[a]`, `filterMap`) | 126 |
| an unencodable builtin | 62 |
| a type that cannot be declared (`Map` fields, generic aliases) | about 35 |
| a name, still | 30 |
| solver timeout | 28 |
| effects | 26 |
| an imported module's constant is not declared (Z3 error) | 17 |
| an empty list given the wrong element type (Z3 error) | 5 |
| `bytes` in a signature | 15 |

The one counterexample is real: the runtime confirms that `sunholo/observe` `microlens.passagesAt` breaks
its own `ensures`. The collision was hiding it.

## Goals

**Primary goal:** a name used in two modules never stops a proof, and never lets the prover use the
wrong function.

**Success metrics:**
- Contracts skipped for a name collision in the packages above: 449 to 0.
- No contract proved whose callee came from a different module than the call names.
- No contract proved today is lost, other than solver timeouts that also vary between runs of one build.
- Contracts that end in a Z3 error: no more than today.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | Lookups are already in a fixed order |
| A2: Replayability | 0 | No effect on traces |
| A3: Effect Legibility | 0 | No effect rows change |
| A4: Explicit Authority | 0 | No capabilities involved |
| A5: Bounded Verification | +1 | A proof no longer depends on which other modules happen to be loaded |
| A6: Safe Concurrency | 0 | The verifier's package-level state is unchanged |
| A7: Machines First | +1 | Messages and SMT name the module as well as the function |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | 0 | More contracts reach the solver, under the same time limits |
| A10: Composability | +1 | Combining packages no longer turns contracts off |
| A11: Structured Failure | 0 | Reason codes unchanged |
| A12: System Boundary | 0 | None crossed |

**Net +3**, no hard violation.

## High-Impact Decisions

| Decision | Why high impact | Chosen by | Deadline | Change cost |
|---|---|---|---|---|
| D1. Do this now, or first remove the larger obstacle (generic callee signatures) | This alone proves 36 more contracts of 2,279, and none in the demo | human | design | low |
| D2. Rename before encoding, or key every table by (module, name) | Decides whether about 16 files of proof code change | human | design | high |
| D3. Two independent guards: a new check of the renaming itself, and today's identity check | Together they turn a renaming mistake into a refusal, not a false proof | human | design | low |
| D5. Ship Stage 1 only together with Stage 1b | Alone it turns 23 skips into Z3 errors | human | design | low |
| D4. Rename only names that collide, or every imported name | Decides how much SMT output and how many messages change | agent | implementation | low |

### Design Freeze

- [x] **D1.** Do it, because the result should not depend on unrelated imports, and
      treat generic callee signatures as the next design, since that is where most of the proofs are.
- [x] **D2.** Rename before encoding.
- [x] **D3.** Both guards, mandatory. Neither is enough alone (see below).
- [x] **D5.** Stage 1 does not ship without Stage 1b. Alone it turns 23 skips into Z3 errors.

## Solution Design

### Overview

Make the names unique before the encoder sees them. The encoder can then keep looking up by name,
because a name means one function.

One pass runs at the start of `Verify` and `SatisfyingInputs`. It copies the imported programs and, for every
function name that more than one loaded module defines, replaces `name` in module `m` with `m.name`, for
example `std/option.map`. Names in the module being checked never change, so results still carry the
author's own names.

### The renaming rule

For an imported module `m` and a name `n` that `m` and another loaded module both define:

1. In `m`, **every** identifier `n` becomes `m.n`: the definition, uses, parameters, let and pattern
   variables, contracts, the metadata key, and the parameter names in the surface declaration.
   Renaming all of them, not only the references to the function, needs no scope analysis. The rename is
   one-to-one, since source identifiers cannot contain `/` or `.`, so it cannot capture a variable or
   change what the program means.
2. In every module, a global reference to (`m`, `n`) becomes (`m`, `m.n`).
3. Never renamed: record field names, constructors, types, and `result`.
4. Not renamed: a global **reference** the encoder recognises by (module, name), which are the ones
   `ResolveStdlibToBuiltin` maps, the `std/list` higher-order functions in `knownHOFStdlib`, and the names in
   `ListBuiltinSpecial`. These are never looked up as a body. The **definition** of such a function is renamed
   like any other. So `length` called inside `std/string` becomes `std/string.length` and finds the right body.
5. A module whose path cannot begin an SMT symbol keeps its names. Its collisions stay refused by guard 2.

Node numbers stay the same, so the checked types, which are keyed by node number, still apply. The
pipeline's own programs are not modified: the runtime replay and `--exercise` use them.

### Guards against a false proof

**1. The renaming is checked after it runs** (new). A separate function, sharing only the tables of rule 4 with the pass,
walks the original and the renamed program side by side and requires that:

- they have the same shape and node numbers, and differ only in names;
- a name that changed is exactly `m.n`, where `n` is the name at the same place in the original, and `m` is
  the module of the definition, or for a global reference the module that the original reference names;
- in module `m`, no occurrence of a colliding `n` was left unrenamed, except by rules 3 to 5.

It compares by reflection, so a field or node kind that the pass forgot is still compared.

The surface declarations are checked in the same way. If any condition fails, nothing in that file is proved:
every contract is refused with a reason giving the module and name. Both entry points run it.

**2. `firstMisresolvedCallee` stays as it is** and runs on the renamed programs. It refuses a call when the
lookup would use a different module than the call names.

Guard 2 alone is not enough. It compares modules, so a rename that turned a call to `a/bad.clamp0` into
`a/bad.safe0` would pass it and could prove something false. Guard 1 catches that. Guard 2 still matters,
because it covers the lookup, which guard 1 does not see.

**Self-references** are a third lookup by name, and guard 2 does not cover library operations. Recursion
detection (`containsRef`), unrolling (`ReplaceSelfCalls`) and induction (`isSelf`) compared only the name. So a
function `absInt` that calls `std/math.absInt` was unrolled as if it called itself, and v1.8.0 proves
`ensures { result == 7 }` for one that returns 0. No collision is needed; round 3 found it. All three now ask
`refersToFunction`, which excludes builtins, constructors and natively encoded library functions. For any other
module, guard 2 already refuses a reference that has the function's name but is not the function.

**The caller's scope** must not reach a helper. A helper's body and contract used to be encoded with the caller's
local names still in scope. A constant `limit` read in the helper's contract then meant the caller's parameter
`limit`. v1.8.0 proves false contracts this way for recursive helpers, and Stage 1b had widened it to every
helper that reads a constant; round 4 found it. A helper's body now sees only its own parameters, and its
contract clauses see only the helper's parameters and `result` (`inModuleScope`).

**Names that nothing binds** must not reach Z3. The substitution of a contract's parameters does not enter a
lambda, so in `any(\x. x > nine, xs)` a parameter `nine` was left as a bare name. If a function without
arguments `nine()` was declared, Z3 took its value, and v1.8.1 proves a false contract this way. It was found by
the author's own search before round 5. The parameter is now in scope there, and a local name that is neither
bound nor a constructor is refused by name (`unboundNameError`), so a binder an encoder forgets becomes a skip.

**Module constants** are outside both guards. A top-level `let` counts as a definition here, so a colliding
constant is renamed like a function. But the encoder never declares a module's constants, in the checked
module or an imported one, so a function that reads one is skipped, or used through its contract (Stage 1b). If they are ever
declared, it must be under the qualified name: with `let limit = 10` in the helper's module and `let limit = 1`
in the caller's, a bare name would prove the false contract `ensures { result == limit }`.

### Surface declarations and numeric variants

`newVerifyEnv` builds its parameter, return type and signature tables from `VerifyModule.File`, keyed by
function name. The pass therefore returns new `VerifyModule` values whose `File` is a shallow copy with
renamed copies of the function declarations and their parameters. The pipeline's own `ast.File` is not
changed.

A numeric variant (`f$numF`) is a separate top-level definition that calls refer to directly, so it follows
the same rule under its own name, whether or not the other module has a variant. `Meta.VariantOf` is
renamed when its target is.

### Alternative considered

Key every table by (module, name). About 16 non-test files of `internal/smt` read the name-keyed tables: the
callee tables, the surface parameter and return tables, contract symbols, the condition, requires and
obligation helpers, unrolling, induction and opaque helpers. One missed table is a false proof risk with
nothing behind it. Renaming first reaches the same result with one new pass and the existing check intact.

### Implementation Plan

**Stage 1: unique names**
- [x] The pass, applied in `Verify` and `SatisfyingInputs`, written as explicit cases over Core nodes. An
      unknown node kind is an error, so a new kind cannot be missed silently.
- [x] The adversarial fixtures below.

**Stage 1b: the Z3 errors** (done, 2026-12-29)
The new Z3 errors were existing encoder bugs that the skip was hiding (V10 to V12, V19).
- [x] A helper's `requires` and `ensures` were encoded with the **caller's** node types. Node numbers are only
      unique within a module, so `xs != []` over `[string]` was given the element type `Int`. Contracts are now
      encoded with the types of the module that declares them.
- [x] A function that reads a module constant is skipped with the constant named. The check is where the encoder
      meets an unbound name, not a walk over calls, so a helper that reads one is still used through its contract.
- [x] `(_ is None)` is ambiguous when two `Option` types are in scope. The test is now a `match`, which takes the
      type from the value.

**Stage 2: library functions calling each other** (no longer needed)
Earlier drafts turned such a call into the native operation. Both reviewers showed that this could turn a local
variable into a library function. Rule 4 now gives the same result with the ordinary renaming.

### Files to Modify/Create

**New files:**
- `internal/smt/qualify.go` (~200 LOC) - the renaming pass, for Core and surface declarations
- `internal/smt/qualify_check.go` (~120 LOC) - guard 1
- `internal/smt/qualify_test.go` (~300 LOC) - its unit tests and the soundness fixtures

**Modified files:**
- `internal/smt/verify.go` (+5 LOC) - apply the pass
- `internal/smt/exercise_inputs.go` (+5 LOC) - apply it before generating inputs
- `internal/smt/parametric_context.go` (+60 LOC) - types per contract, module constants (Stage 1b, done)
- `internal/smt/codegen_option_access.go`, `codegen_control.go` (+10 LOC) - `Some` and `None` tests (Stage 1b, done)
- `internal/smt/callee_identity.go` (+5 LOC) - comments only; the check does not change
- `internal/smt/callee_identity_test.go` (+10 LOC) - see Conflict Surface

### Pipeline Pass Coverage

- [x] `prog.Decls`
- [x] `prog.Meta[*].Contracts[*].Expr`, the `Meta` keys, and `VariantOf`
- [x] `VerifyModule.File` function declarations and parameter names
- [x] `TestContractExpressionsFullyLowered` still passes

## Conflict Surface

No parser, type checker or runtime change. Within the verifier:

| Position | What else uses it | Decision |
|---|---|---|
| A function's name as its SMT symbol | `$req_`, `$ob_`, `$facts_`, `$spec_` prefixes and unrolled `name_N` symbols | reuse; `/` and `.` are legal in SMT-LIB simple symbols |
| (module, name) of library functions | `ResolveStdlibToBuiltin`, `matchHOFCall`, the `std/string` and `std/list` checks in `encodable.go` | rule 4 keeps these names |
| A reference with the contracted function's own name | recursion detection, unrolling, induction | only a reference that can mean the function counts (`refersToFunction`) |
| `result` | contract encoding compares names with `"result"` | never renamed |
| Numeric variants (`f$numF`, `Meta.VariantOf`) | point at another name in the same module | rename `VariantOf` with its target |
| Verification result cache | planned in `v1_1_0/m-verify-result-cache-proof-replay.md`, not shipped (V13) | nothing to change; its key must cover this pass when it is built |
| Names in messages and JSON (`requires_callees`, opaque helpers) | readers of `verify --json` | a colliding helper is now shown with its module |

**Must still work:** every fixture under `internal/smt/testdata/`, in particular `callee_identity`
(`param_shadow/pick`, `local_shadow/usesLocal`), `hof` and `parametric_callees`.

**Deliberate change:** `TestCalleeIdentityNeverBindsAnotherModulesFunction` expects `skipped` for
`two_imports/usesGood` and `local_shadow/usesImported`. The first becomes `verified`. The second calls
`a/bad.clamp0`, which breaks the contract, and becomes `counterexample`. It is the only test in
`internal/smt` that fails with the prototype.

## Examples

```ailang
module a/main
import a/good (clamp0 as g)   -- if x < 0 then 0 else x
import a/bad (clamp0)         -- x

export pure func viaGood(x: int) -> int
  ensures { result >= 0 }
{ g(x) }

export pure func viaBad(x: int) -> int
  ensures { result >= 0 }
{ clamp0(x) }
```

| | v1.8.0 | This design (prototype output) |
|---|---|---|
| `viaGood` | skipped, name collision | VERIFIED |
| `viaBad` | VIOLATION | VIOLATION |

## Success Criteria

- [ ] No false proof (the fixtures pass, but round 5 found more)
- [x] No false proof in any adversarial fixture: TST-VQN-01 to TST-VQN-06, TST-VQN-14 to TST-VQN-16
- [x] A broken rename is refused, not proved: TST-VQN-07
- [x] Zero name-collision skips over the published packages, and no lost proof: TST-VQN-09
- [x] No new Z3 errors: TST-VQN-08, TST-VQN-09, TST-VQN-12
- [x] Names shared with natively encoded library functions: TST-VQN-11
- [x] Every newly proved contract that can be exercised is, with none contradicted: TST-VQN-10
- [ ] All tests passing, `docs/LIMITATIONS.md` and the verify guide updated, #3017 closed

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-VQN-01 | integration | Given two imports defining `clamp0`, one correct and one not, when each is called under the same contract, then only the correct one is proved |
| TST-VQN-02 | integration | Given a collision one module further down (`viaGood`, `viaBad`), when verified, then as TST-VQN-01 |
| TST-VQN-03 | integration | Given the contracted function shares its name with its callee, when verified, then it is not taken for recursion |
| TST-VQN-04 | integration | Given a colliding name used in the contract and not the body, when the contract is false, then it is not proved |
| TST-VQN-05 | integration | Given two recursive helpers with one name and different base cases, when verified, then each contract gets its own answer |
| TST-VQN-06 | integration | Given equal constant names in the helper's and caller's modules, when the contract holds only for the wrong constant, then it is not proved |
| TST-VQN-07 | unit | Given a renamed program with one reference changed to (a) another module, (b) another function of the same module, or (c) left bare, or one binder left bare, when verified, then every contract is refused with the module and name |
| TST-VQN-08 | unit | Given each kind of Core binder holding a colliding name, when renamed, then the program still means the same |
| TST-VQN-09 | measurement | Given the published packages, when verified before and after on identical copies, then no proof is lost and no Z3 error is new |
| TST-VQN-11 | integration | Given a user's `length` or `trim` next to the library's, when both are called under contracts, then each contract gets its own function's answer |
| TST-VQN-14 | integration | Given a function that calls a library operation of its own name, when its contract is false, then it is refuted, without relying on `--exercise` |
| TST-VQN-15 | integration | Given a helper's contract that reads a constant, and a caller whose parameter or `let` has that name, when verified, then the verdicts are the same as with the parameter renamed, and no false contract is proved |
| TST-VQN-16 | integration | Given a helper's parameter used inside a lambda in its contract, and a function without arguments or a caller's variable of that name, when verified, then the parameter's own value is used |
| TST-VQN-12 | integration | Given the three minimal cases of V10 to V12, when verified, then none ends in a Z3 error |
| TST-VQN-10 | measurement | Given the newly proved contracts, when run with `--exercise`, then none is contradicted |

The prototype gave the right answer for TST-VQN-01 to 05. For TST-VQN-06 it gives no proof, as
v1.8.0 does. For TST-VQN-10, 28 of the 36 newly proved contracts ran on 13 to 100 real inputs each with none
contradicted; the other 8 take a type with no input generator.

## Deferred Decisions

- D4, rename only colliding names or all imported ones: agent. The prototype renames only colliding names,
  which leaves most SMT output and messages as they are.
- Whether to declare imported constants or only skip cleanly: agent, within the Stage 1b rule.

## Non-Goals

- Generic callee signatures, the largest remaining obstacle. They need their own design.
- Types and constructors with one name in two modules. They have separate checks, which already refuse them.
- More encodable builtins.

## Timeline

Stage 1b first, because it fixes bugs that exist without this design. Then Stage 1.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| A wrong rename proves something false | high | Two guards independent of the pass (TST-VQN-07); adversarial fixtures; newly proved contracts are run |
| A new Core node kind is not renamed | high | Unknown kinds are an error, not passed through |
| Skips become Z3 errors | medium | Stage 1b ships with Stage 1 |
| The result disappoints: few new proofs | medium | Stated above, and is decision D1 |

## Verification Log

| # | Claim | How checked | Result |
|---|---|---|---|
| V1 | Lookups are by bare name, and the check refuses ambiguous calls | read `callee_identity.go`, `callee_resolver.go`, `callee_gates.go` | confirmed |
| V2 | The check covers calls only, not constants | read `identityWalker.walk`; ran a helper that reads a constant of its module | confirmed: Z3 `unknown constant`, status error |
| V3 | A one-to-one rename keeps node types valid | `CoreTypeInfo` is `map[uint64]Type` keyed by node number (`internal/types/typeinfo.go:46`) | confirmed |
| V4 | Same-named types and constructors are already refused | read the `ambiguous` and `neededSortConflict` paths in `verify_encode.go` | confirmed by reading, not by a new test |
| V5 | Counts and prototype results | v1.8.0 and prototype on identical package copies, 3 s limit | tables above |
| V6 | Proofs lost with the prototype | full comparison | two, `content_library.decodeBundle` and `path.join`, both solver timeouts under load; run again alone, both builds agree |
| V7 | Only one existing prover test changes | `go test ./internal/smt` on the prototype | confirmed |
| V8 | All callers go through two entry points | searched `cmd`, `internal` and `pkg` for `smt.Verify(` and `SatisfyingInputs(` | confirmed: `verify`, `verify_package`, `verify_mutants`, `ai_check`, `verify_exercise` |
| V9 | Source identifiers cannot contain `/` or `.` | `internal/lexer/lexer.go:361` accepts letters, digits, `_` and `'` only | confirmed |
| V10 | The constant error is not caused by renaming | v1.8.0: `let limit = 10` read by an imported helper, one `limit` in the program | confirmed: `unknown constant limit` |
| V11 | The ambiguous `None` is not caused by renaming | v1.8.0: a function returning `Option[Entry]` with `ensures { isNone(result) \|\| s != "" }` that uses `std/json.getString`; no collision | confirmed: same Z3 message |
| V12 | The `(Seq Int)` mismatch is not caused by renaming | v1.8.0 on a copy of `terminal_ui` with the clashing functions renamed by hand in the source | confirmed: same error, same line and column of the generated SMT |
| V13 | No verification result cache exists yet | searched `cmd` and `internal` for the cache; its design is marked Planned | confirmed |
| V14 | `VariantOf` is read only to skip counting a variant twice | `verify.go:231,253`, `verify_caller_requires.go:59` | confirmed |
| V15 | SMT symbols keep `/`, `.` and `-` | read every string replacement in `internal/smt`: they rewrite sort names, never function names; ran Z3 on a function named `pkg/a-b/c.d` | confirmed: accepted |
| V16 | Published module paths contain only letters, digits, `_` and `/` | listed the 145 package names | confirmed; a module with any other path keeps its names, and guard 2 refuses its collisions (rule 5, tested) |
| V17 | A natively encoded name is never looked up as a body | `checkCallHead`, `matchHOFCall` and the `std/list` and `std/string` cases of `encodable.go` all handle or refuse the (module, name) reference first | confirmed |
| V17a | Every comparison of `Ref.Name` with a function's name | searched `internal/smt` for `Ref.Name`: `containsRef`, `ReplaceSelfCalls` and `isSelf` were wrong and are fixed; `collectCalleeCalls` and the callee resolver test the native table as well; contract substitution replaced a library reference that had a parameter's name and is fixed | confirmed; v1.8.0 false proof reproduced, now a counterexample |
| V17b | What is in scope while a helper is encoded | read every use of `activeParamRenames`; `withArgRenames` and `encodeContractExprWithSubs` kept the caller's names and are fixed; induction refuses when its parameter is not in scope | confirmed; reproduced on v1.8.0 and on Stage 1b, now counterexamples |
| V18 | Readers of `VerifyModule.File` | searched `internal/smt`: `newVerifyEnv` (functions) and the type extraction in `record_names.go` (types only) | confirmed |
| V19 | The empty-list errors in code using `SqlParam` have the same cause as V12 | fixed the contract types, then verified `sqlite_worker` | confirmed: `buildInsertScript` and `buildUpdateScript` no longer end in an error |
| V20 | Implementation on the same packages | `dev` with Stage 1b against `dev` with Stage 1b and Stage 1; 120 result files | name collisions 449 to 0; 44 more proved, 8 of 42 results lost to the time cap were skips before and are inconclusive now; no proof lost, no new Z3 error |
| V21 | The new proofs agree with the runtime | `--exercise` on all 44 | 34 ran on 13 to 100 inputs each, none contradicted; 10 have no input generator |
| V22 | Scripts do not change where names are unique | `verify --verbose` on the 38 files of `examples/runnable/contracts`, before and after | identical |
| V23 | Guard 1 refuses corrupted renames | 16 corruptions in `TestCheckQualifiedRefusesAWrongRename` | all refused; the correct renaming is accepted |
| V24 | Every verification entry point runs the pass | searched `cmd`, `internal` and `pkg` for exported `smt` functions taking a program: `Verify`, `SatisfyingInputs`, `CountObligations`, `IsUserDefinedCall`, `CollectCalleeNames`, `FindFunctionBody` | only the first two reach the solver, and both run it |
| V25 | No other false proof of this kind | wrote false contracts for every place two things can share a name: 33 programs with one helper module, 28 pairs of a true and a false claim over two modules that define the same functions, constants, helpers and types differently, and 8 with a function without arguments | one more false proof (Names that nothing binds), fixed; no other false claim proved and no true claim refuted |
| V26 | Refusing unbound names costs no proof | the packages before and after | no proof lost, 2 more proved, 3 skips now inconclusive, Z3 errors unchanged at 10 |

**Quorum:** required, trigger 1 (freeze items). Blocked in rounds 1 and 2, 2026-12-29, by the two reviewers that
could be reached (`gpt-6.3-astra`, `gemini-4-neon`); the GLM and Kimi seats were unavailable. Every objection was
accepted. Round 1: the module check alone would miss a wrong function in the right module, which led to guard
1. Round 2: the Stage 2 rewrite could turn a local variable into a library function, so it was removed, and the
open root causes were traced and fixed. After that redesign, round 3: `gpt-6.3-astra` rejected it with a reproduced
false proof (Self-references, above), which v1.8.0 also has; its fix was adopted and extended. `gemini-4-neon` failed
to connect. Round 4: `gpt-6.3-astra` rejected it with a second reproduced false proof (The caller's scope, above), also in
v1.8.0; its fix was adopted. `gemini-4-neon` timed out. The process allows no further round, and Mark approved merging Stage 1 on 2026-12-29 without another. Both false
proofs were older than this design. After the fixes, all 1,037 contracts proved in the packages were run with
`--exercise`: 822 ran on real inputs and none was contradicted; 215 have no input generator.

## Outcome of round 5

Two reviewers answered: `gpt-6.3-astra`, and an agent that could run the code and was asked only to get a false
contract proved. The Gemini, GLM and Kimi seats could not be reached. Each case below was run again by the author:
`verify` proves it and the runtime contradicts it.

| # | Cause | v1.8.0, v1.8.1 | `dev` |
|---|---|---|---|
| 1 | A function named like a Z3 operator (`div`, `abs`, `to_real`, `ite`) replaces that operator in the whole script. An imported module's private helper `div` is enough | false proof | false proof |
| 2 | A local variable that holds a function, `let inc = five`, is ignored in the call `inc()`; the global `inc` is used | false proof | false proof |
| 3 | A qualified name can be a Z3 symbol: function `len` in a one-part module `str` becomes `str.len` | skipped | **false proof, new with Stage 1** |
| 4 | Two modules define a type alias of one name differently; the first is used for both, and Z3 converts between Int and Real silently | false proof | false proof |
| 5 | The same for named record types | false proof | false proof |
| 6 | A `forall` variable named like a function without arguments hides it | false proof | false proof |
| 7 | The internal names `_hof_h` and similar are legal AILANG names | false proof | false proof |
| 8 | A constructor's field accessor `Mk_0` can be another constructor's name | false proof | false proof |

V4 and V25 are therefore wrong as written: same-named record types and aliases are **not** refused, and there were
more false proofs of this kind.

**What this means.** The mistake is not in the renaming. AILANG names, Z3's own names and the encoder's internal names
share one namespace, and every fix so far closed one pair. Five rounds found a new pair each time. A sixth fix of
the same sort would not show that none is left. Guard 1 cannot help, because it checks the renaming against the
same rule.

**Proposed instead**, as its own design:
1. Every AILANG name reaches Z3 with a mark that says what it is: function, type, constructor, field, accessor or
   binder. No AILANG identifier can contain `$`, so nothing can clash with Z3 or with the encoder. This closes 1, 3, 6, 7 and 8.
2. A separate Go type for Z3 symbols, which only one constructor can make, so that a raw name does not compile.
3. A call looks at local variables before functions. This closes 2.
4. Types are identified by module and name, or refused when two definitions differ. This closes 4 and 5.
5. A generated test: random programs, each verified with its own names and with all names made unique. The verdicts
   must agree, and proofs are run against the runtime. This tests the class, not the cases people thought of.

With 1 in place, the module can be part of the mark and this design's renaming pass becomes unnecessary. Its fixtures stay useful.

## Related Documents

- [m-verify-coverage-tail](v0_64_0/m-verify-coverage-tail.md), T1: the earlier plan for the same lookup, combined with
  instances of generic callees. It was found after rounds 1 and 2. This design does the identity half of T1; the
  generic half stays open there. T1's rules are kept: a script does not change where every name is unique, and
  symbol format (D-T2) and the old gate (D-T3) are agent decisions. T1 would delete the gate; here it stays as
  guard 2. T1's `module::name` notation is not used, because `:` is not legal in an SMT-LIB simple symbol.
- [m-smt-well-sorted-preflight](m-smt-well-sorted-preflight.md): checks SMT before Z3 sees it. Related, but it does not cover names.
- [m-verify-result-cache-proof-replay](v1_1_0/m-verify-result-cache-proof-replay.md): a proof cache must include this pass's version in its key.

## Future Work

- Generic callee signatures (126 of the 352 contracts still skipped or in error).
- Unencodable builtins reached through helpers (62).
