# M-VM-FULL-COVERAGE: every function runs on the bytecode VM

**Status**: Implemented (packages A–F shipped in `v1.6.2`, commits `405cfb0044`–`fc33bbb2a2`; `vm_gaps.txt` is empty; kept at this path while `v1.7.0`/`v1.8.0` docs and changelog reference it)
**Target**: v1.7.0
**Priority**: P1
**Estimated**: 5 to 8 agent-days, most of it in parallel
**Dependencies**: [M-VM-DEFAULT](../../implemented/v1_6_0/m-vm-default.md) (the switch, shipped in v1.6.0)
**Planner-Lane**: opus-required for package B, codex-ok for the others

## Result (2026-12-24)

All six packages are on `dev`: `vm_gaps.txt` is empty. `make vm-parity` runs 375 programs: 357 wholly on
the VM, 18 with a listed exception, none of them because of a built-in, and 0 failed. ohmyailang's `main.ail`
passes `check --strict-bytecode`. ple-harness's `main.ail` does not: `decodeConfig` needs more than 256
registers, which no package here covers. The counts below are from before the work.

## Problem Statement

The VM is the default engine, but 109 of 449 registered built-ins do not run on it. A function that
uses one runs on the evaluator. That alone would be cheap. The cost comes from the next step: the two
engines cannot exchange user ADTs, functions, or (by rule) named records. So a caller that passes one to
such a function moves to the evaluator too, and so does its caller, often up to `main`.

Two projects reported this within a day of v1.6.0:

- **ohmyailang** misses only `_stream_select_events_with`, and five functions including `main` move.
- **ple-harness** loads a record through an evaluator-only function, and `main` moves
  ([triage](../ailang-core-triage/bytecode-bridge-record-result-fallback.md)).

## Goals

**Primary goal:** no function moves to the evaluator because of a missing built-in or an ordinary value.

**Success metrics:**
- `internal/bytecode/compiler/testdata/vm_gaps.txt` goes from 109 names to none, or each name left has a
  stated reason in this document
- `ailang check --strict-bytecode` passes for ohmyailang's `main.ail`
- `make vm-parity` lists fewer than its 45 exceptions, and none because of a missing built-in

## Verification Log

Measured on `1cbd916ed`, 2026-12-24.

| Claim | Evidence |
|---|---|
| 109 of 449 built-ins are missing | `TestVMGapsAreListed`, less `::`, which is the `CONS` instruction |
| 56 of the 97 effectful ones already have convertible types | `bytecode.AdaptReason` over `builtins.AllSpecs()` |
| Records already convert by value in both directions | `internal/vm/convert.go`, `TagRecord` and `*eval.RecordValue`. Only the static rule at `bridge_safety.go:154` refuses them |
| A VM ADT has no type name | `bytecode.ADTObj` holds `Tag`, `Ctor`, `Fields` |
| The compiler knows the type at construction | `compileADTConstructor` gets `TypeModule` and `TypeName`, and `eval.TaggedValue` needs exactly those plus the constructor |
| The evaluator can call a host function | `CoreEvaluator.CallValueN` accepts `*eval.BuiltinFunction` |
| Callbacks from an effect already work for one built-in | `_terminal_withTerminal` in `internal/vm/effects.go` |
| Effect built-in indices have room | They are a `uint8`; 64 are used, 161 would be |

## Solution Design

### Overview

Two tracks that do not wait for each other: switch on what already converts, and make the remaining
values convertible. Then the built-ins that needed the second track become list entries too.

### Architecture

**One dispatch path.** An effectful built-in runs through `vm.callEffectBuiltin`, which calls the same
`spec.Impl` as the evaluator with the same effect context. So capabilities, budgets, policy and traces
stay one implementation. Do not write a second implementation of an effect.

**ADT identity.** An ADT value on the VM gets a pointer to a shared, immutable description of its type:
module, name, and constructors in order. `MAKE_ADT` takes it from the image, so building a value costs
no more than today. Conversion then works both ways by looking the type up, and replaces the special
cases for `ProcessHandle`, `StreamSource`, `TerminalSession` and `StdADTTag` where it can.

**Functions.** A VM closure given to the evaluator becomes an `eval.BuiltinFunction` that calls back
into the same VM. An evaluator function given to the VM becomes a closure value holding a host function.
A function that crosses and returns home is unwrapped, not wrapped twice.

**Static rule.** `bridge_safety.go` refuses only what still cannot be converted. It must stay exact in
one direction: a wrong "safe" is a run-time error after effects have run.

### Work packages

| | Package | Needs | Owns |
|---|---|---|---|
| A | The 56 effect built-ins that convert today | - | `effect_names.go`, `internal/vm/effect_*_test.go` |
| B | ADT identity, functions across engines, the static rule | - | `internal/vm/convert*.go`, `effects.go`, `bridge_safety.go`, `value.go`, `MAKE_ADT` |
| C | Native `takeMap`, `takeFlatMap` and the XML/HTML functions, `_get_header`, `_has_header` | - | `builtins_hof*.go`, `builtins_xml*.go` |
| D | Streams | B | tests, list entries |
| E | AI steps and streaming, `httpRequestWith`, web, secrets | B | tests, list entries |
| F | DOM, message subscriptions, `_sharedmem_cas`, zip scan folds | B | tests, list entries |

Rules for every package:

- Remove a name from `vm_gaps.txt` in the change that makes it run.
- `EffectBuiltinNames` is append-only. Whoever lands second rebases and keeps both blocks.
- Each built-in gets a test that runs one program on both engines (`--strict-bytecode` and
  `--evaluator`) and compares output, errors, exit code, trace and budget use, with local stubs. No test
  may use a real key or the network.
- If the engines differ, the evaluator is right unless the documentation says otherwise.

**Kept functions (package D).** `onEvent` keeps the handler, and a later `runEventLoop` calls it. This
needs no new mechanism. The rule for a call into the VM is about the moment of the call, not about which
built-in makes it: the VM must be waiting for a built-in, and only one goroutine may call at a time. The
stream loops call the handler on the goroutine of the built-in that runs the loop, so both hold. The
function carries its VM and its captured values. Its effects are charged to the budget around the loop,
not to the one around `onEvent`, as on the evaluator. After the program ended every call fails.

### Phases

- [x] **Phase 1:** packages A, B and C at the same time.
- [x] **Phase 2:** packages D, E and F at the same time.
- [ ] **Phase 3:** rerun `make vm-parity -write`, ohmyailang and `bench/lang_compare`; update the docs.

### Files to Modify/Create

**New files:**
- `internal/bytecode/compiler/vm_gaps_test.go` (~50 LOC) - the list only shrinks on purpose
- `internal/bytecode/compiler/testdata/vm_gaps.txt` - what is left

**Modified files:**
- `internal/bytecode/effect_names.go` (~100 LOC) - new entries
- `internal/bytecode/value.go` (~30 LOC) - the ADT's type
- `internal/bytecode/compiler/collections.go` (~20 LOC) - type at construction
- `internal/bytecode/compiler/bridge_safety.go` (~80 LOC) - the smaller static rule
- `internal/vm/convert.go` (~120 LOC) - ADTs and functions both ways
- `internal/vm/effects.go` (~60 LOC) - one callback path

## Conflict Surface

1. **What is extended:** ADT values, the engine bridge, and the set of effects the VM may call.
2. **What else lives there:** ADT equality and `show`, which must not start to depend on type identity;
   generated standard ADTs built in Go code; `EffectCalls`, which stops a rerun after an effect.
3. **How they are told apart:** dispatch stays by constructor number. The type is read only when a value
   crosses. Two types with one name in different modules differ by module.
4. **Must still work:** two same-named ADTs from different modules; `_terminal_withTerminal`; `Result`
   from a `std/fs` call; a callback that fails, exits, or exceeds the recursion limit; seeded random
   numbers, which must give the same sequence on both engines, also when both run in one program.
5. **Deliberate changes:** programs that used to run on the evaluator now run on the VM. Order of
   effects and output must stay the same.

## Axiom Compliance

A1 determinism +1 (one engine per program, same seeded numbers), A3 explicit effects 0 (same dispatch),
A4 explicit authority 0 (same capability checks), A7 machine-checkable +1 (the gap list). No axiom is
violated. Net +2.

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-VMCOV-01 | unit | Given all registered built-ins, when compared with the VM's tables, then exactly those in `vm_gaps.txt` are missing |
| TST-VMCOV-02 | integration | Given one program per wired built-in, when run on both engines, then output, errors, trace and budget match |
| TST-VMCOV-03 | property | Given nested ADTs, records, lists, maps and same-named types, when a value crosses and returns, then it is equal and shows the same |
| TST-VMCOV-04 | integration | Given a function crossing in each direction, when it returns, fails, exits or recurses too deep, then both engines report the same |
| TST-VMCOV-05 | gate | Given the example programs, when `make vm-parity` runs, then no result differs and the exceptions shrink |
| TST-VMCOV-06 | benchmark | Given `bench/lang_compare`, then no program is over 3% slower |

## Success Criteria

- [x] The gap list is empty, or each remaining name has a reason here: TST-VMCOV-01, -02
- [x] User types and functions cross in both directions: TST-VMCOV-03, -04
- [x] No example changes its result, and fewer need an exception: TST-VMCOV-05
- [ ] No slowdown: TST-VMCOV-06

## Non-Goals

- Removing the evaluator. It stays the reference that tests compare against, and the engine for
  `--verify-contracts` ([#2616](https://github.com/sunholo-data/ailang/issues/2616)) and deep traces.
- Making calls between the engines fast. The aim is that they are rare.

## Related Documents

- [M-VM-DEFAULT](../../implemented/v1_6_0/m-vm-default.md): made the VM the default; its Phase 4 watches for reports
- [Triage: record results](../ailang-core-triage/bytecode-bridge-record-result-fallback.md): covered by package B
