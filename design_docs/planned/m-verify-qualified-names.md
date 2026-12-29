# M-VERIFY-QUALIFIED-NAMES: the prover identifies functions by module and name

**Status**: Planned. Waiting for Mark's decisions (Design Freeze); nothing here is implemented.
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
| still skipped because of a name (Stage 2) | 30 |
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

- [ ] **D1.** Recommended: do Stages 1 and 2, because the result should not depend on unrelated imports, and
      treat generic callee signatures as the next design, since that is where most of the proofs are.
- [ ] **D2.** Recommended: rename before encoding.
- [ ] **D3.** Recommended: both guards, mandatory. Neither is enough alone (see below).
- [ ] **D5.** Recommended: Stage 1 does not ship without Stage 1b. Alone it turns 23 skips into Z3 errors.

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
3. Not renamed: record field names, constructors, types, and `result`.
4. Not renamed: references the encoder recognises by (module, name), which are the ones
   `ResolveStdlibToBuiltin` maps, the `std/list` higher-order functions in `knownHOFStdlib`, and the names in
   `ListBuiltinSpecial`. The other `std/list` and `std/string` checks look at the module only, which never changes.

Node numbers stay the same, so the checked types, which are keyed by node number, still apply. The
pipeline's own programs are not modified: the runtime replay and `--exercise` use them.

### Guards against a false proof

**1. The renaming is checked after it runs** (new). A separate function, sharing no code with the pass,
walks the original and the renamed program side by side and requires that:

- they have the same shape and node numbers, and differ only in names;
- a name that changed is exactly `m.n`, where `n` is the name at the same place in the original, and `m` is
  the module of the definition, or for a global reference the module that the original reference names;
- in module `m`, no occurrence of a colliding `n` was left unrenamed, except by rules 3 and 4;
- a local name became a global library reference only under the Stage 2 condition, which this check works out
  again from the original program.

The surface declarations are checked in the same way. If any condition fails, nothing in that file is proved:
every contract is refused with a reason giving the module and name. Both entry points run it.

**2. `firstMisresolvedCallee` stays as it is** and runs on the renamed programs. It refuses a call when the
lookup would use a different module than the call names.

Guard 2 alone is not enough. It compares modules, so a rename that turned a call to `a/bad.clamp0` into
`a/bad.safe0` would pass it and could prove something false. Guard 1 catches that. Guard 2 still matters,
because it covers the lookup, which guard 1 does not see.

**Module constants** are outside both guards. A top-level `let` counts as a definition here, so a colliding
constant is renamed like a function. But the encoder never declares a module's constants, in the checked
module or an imported one, so a helper that reads one ends in a Z3 error, never in a proof. If they are ever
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
- [ ] The pass, applied in `Verify` and `SatisfyingInputs`, written as explicit cases over Core nodes. An
      unknown node kind is an error, so a new kind cannot be missed silently.
- [ ] The adversarial fixtures below, written first.

**Stage 1b: imported constants** (ships with Stage 1)
The 23 new Z3 errors are three existing encoder bugs that the skip was hiding. All three occur in v1.8.0
without any name collision (V10 to V12), so renaming does not cause them. They end as errors, not proofs.
- [ ] Constants (17): a function that reads a module constant, directly or through a helper, is
      skipped with a reason naming the constant. The check walks the same calls as `firstMisresolvedCallee`
      and looks for a variable that is not bound locally and names a top-level non-function.
- [ ] `compaction` (1): the test for `None` is written `(_ is None)`, which is ambiguous when two `Option`
      types are in scope. Write it with its full signature, as other testers already are.
- [ ] Empty lists (5, in `terminal_ui` and in code using `SqlParam`): an empty list inside a helper's contract
      is given the sort `(Seq Int)` where the helper returns `[string]`. V12 covers `terminal_ui`; the other two show
      the same mismatch and are assumed to have the same cause. Take the element sort from the value compared.

**Stage 2: library functions calling each other**
- [ ] Inside `std/string` or `std/list`, a call to a function the encoder maps natively (`length`, `nth`) is
      treated as that native operation, as it already is from outside. This is the remaining 30. The pass
      turns the local name into the global reference (`std/string`, `length`), which `ResolveStdlibToBuiltin`
      already maps.
- [ ] **Only when no parameter, let or pattern anywhere in that module binds the same name.** Otherwise a local
      variable called `length` would become the library function, which could prove something false. If one does,
      the call stays as it is and the contract is still refused. Neither module binds `length` or `nth` locally
      today (V17). The pass and guard 1 each establish this for themselves from the original program.

### Files to Modify/Create

**New files:**
- `internal/smt/qualify.go` (~200 LOC) - the renaming pass, for Core and surface declarations, and the Stage 2 rewrite
- `internal/smt/qualify_check.go` (~120 LOC) - guard 1, sharing no code with the pass
- `internal/smt/qualify_test.go` (~300 LOC) - its unit tests and the soundness fixtures

**Modified files:**
- `internal/smt/verify.go` (+5 LOC) - apply the pass
- `internal/smt/exercise_inputs.go` (+5 LOC) - apply it before generating inputs
- `internal/smt/callee_gates.go` (+40 LOC) - skip, by name, a function that reads an undeclared constant
- `internal/smt/codegen_option_access.go` (+15 LOC) - full signature for the `Some` and `None` tests (lines 64 and 66)
- `internal/smt/codegen_seq_hint.go` (+20 LOC) - element sort of an empty list in a helper's contract
- `internal/smt/callee_identity.go` (+5 LOC) - comments only; the check does not change
- `internal/smt/callee_identity_test.go` (+10 LOC) - see Conflict Surface

### Pipeline Pass Coverage

- [ ] `prog.Decls`
- [ ] `prog.Meta[*].Contracts[*].Expr`, the `Meta` keys, and `VariantOf`
- [ ] `VerifyModule.File` function declarations and parameter names
- [ ] `TestContractExpressionsFullyLowered` still passes

## Conflict Surface

No parser, type checker or runtime change. Within the verifier:

| Position | What else uses it | Decision |
|---|---|---|
| A function's name as its SMT symbol | `$req_`, `$ob_`, `$facts_`, `$spec_` prefixes and unrolled `name_N` symbols | reuse; `/` and `.` are legal in SMT-LIB simple symbols |
| (module, name) of library functions | `ResolveStdlibToBuiltin`, `matchHOFCall`, the `std/string` and `std/list` checks in `encodable.go` | rule 4 keeps these names |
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

- [ ] No false proof in any adversarial fixture: TST-VQN-01 to TST-VQN-06
- [ ] A broken rename is refused, not proved: TST-VQN-07
- [ ] Zero name-collision skips over the published packages, and no lost proof: TST-VQN-09
- [ ] No new Z3 errors: TST-VQN-08, TST-VQN-09, TST-VQN-12
- [ ] Library functions calling each other: TST-VQN-11, TST-VQN-13
- [ ] Every newly proved contract that can be exercised is, with none contradicted: TST-VQN-10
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
| TST-VQN-11 | integration | Given a function in `std/string` that calls `length`, with another `length` loaded, when a contract reaches it, then it uses the native operation and is not refused (Stage 2) |
| TST-VQN-13 | unit | Given a library module where a parameter, a let or a pattern binds `length`, when a contract reaches a call to it, then the call is not turned into the library function; and given a program where it was, guard 1 refuses it |
| TST-VQN-12 | integration | Given the three minimal cases of V10 to V12, when verified, then none ends in a Z3 error |
| TST-VQN-10 | measurement | Given the newly proved contracts, when run with `--exercise`, then none is contradicted |

The prototype gave the right answer for TST-VQN-01 to 05. For TST-VQN-06 it gives an error and no proof, as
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

Stages 1 and 1b together, then Stage 2, each with its own soundness review before it lands.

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
| V16 | Published module paths contain only letters, digits, `_` and `/` | listed the 145 package names | confirmed; a path with other characters must be refused by the pass |
| V17 | `std/string` and `std/list` do not bind `length` or `nth` locally | searched both files for parameters and lets with those names | confirmed by search; the code must check it on the Core program |
| V18 | Readers of `VerifyModule.File` | searched `internal/smt`: `newVerifyEnv` (functions) and the type extraction in `record_names.go` (types only) | confirmed |
| V19 | The empty-list errors in code using `SqlParam` have the same cause as V12 | not checked | **open**: same message, cause assumed |
| V20 | Fixing the empty-list sort belongs in `codegen_seq_hint.go` | not checked | **open** |

**Quorum:** required, trigger 1 (freeze items). **Blocked in both rounds**, 2026-12-29, by the two reviewers that
could be reached (`gpt-6.3-astra`, `gemini-4-neon`); the GLM and Kimi seats were unavailable. Every objection was
accepted. Round 1: the module check alone would miss a wrong function in the right module, which led to guard
1, and the unexplained Z3 errors had to be traced (V10 to V12). Round 2: both reviewers found that Stage 2 could turn a
local variable into a library function, which led to its condition and TST-VQN-13. The text after round 2 has
not been reviewed again, because the process allows one re-review. V19 and V20 are open. Mark decides
whether to accept it as it stands.

## Related Documents

- [m-smt-well-sorted-preflight](m-smt-well-sorted-preflight.md): checks SMT before Z3 sees it. Related, but it does not cover names.
- [m-verify-result-cache-proof-replay](v1_1_0/m-verify-result-cache-proof-replay.md): a proof cache must include this pass's version in its key.

## Future Work

- Generic callee signatures (126 of the 352 contracts still skipped or in error).
- Unencodable builtins reached through helpers (62).
