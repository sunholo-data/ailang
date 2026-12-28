# M-VM-DEFAULT: run AILANG programs on the bytecode VM by default

**Status**: Implemented (Phases 1–3 shipped in `v1.6.0`, commits `b184a99ed4` & `8dc0e08331`, 2026-12-23; Phases 4–5 absorbed by [M-VM-SINGLE-ENGINE](../../planned/v1_7_0/m-vm-single-engine.md))
**Target**: v1.6.0
**Priority**: P1
**Estimated**: about 700 lines in five small changes, then one release of soak
**Dependencies**: None blocking. Runtime contracts on the VM ([#2616](https://github.com/sunholo-data/ailang/issues/2616)) stay on the evaluator until that lands
**Planner-Lane**: codex-ok
**Replaces**: Phase 4 of [M-VM-COVERAGE](../../planned/v0_55_0/m-vm-coverage-letrec-prelude-bridge.md), and carries its decisions F1 and F2

## Problem Statement

`ailang run` uses the tree-walking evaluator unless `--bytecode` is given. Almost nobody gives it, so
almost no program gets the faster engine. Game of Life and chess were written to show when the VM is
ready. They now say it is:

| Program | Evaluator | VM |
|---|---|---|
| Life, 60 × 60, 20 steps (`vm_life.ail`) | 0.85 s | 0.07 s |
| Life, large board (`memprobes/life_grid.ail`) | 49.3 s, 883 MB | 2.3 s, 255 MB |
| Chess perft (`chess_perft.ail`) | 0.39 s | 0.06 s |
| Build and sum 100,000-element lists, 20 times | 1.85 s | 0.31 s |
| 200,000 map inserts and a 200,000-part join | 0.44 s | 0.16 s |
| 159 small examples, median | 27 ms | 0.7 ms slower |

## Are the results the same?

Yes, in every program measured on 2026-12-23. One difference turned up by probing limits instead:
the VM stops at 9,999 nested calls and the evaluator at 10,000 (gap 7). Each program ran on both engines and had to give the same
output and exit code.

| Programs | Compared | Different |
|---|---|---|
| `examples/runnable` | 208 | 0 |
| Programs written by models, from banked eval results | 939 | 0 |
| Effect-free package test files | 13 | 0 |

- **Corrected after Phase 1.** This table first said 220. Twelve of those have no `module` line, and
  such scripts always run on the evaluator, so the check had compared the evaluator with itself.
- 190 of the 208 examples ran wholly on the VM. The other 18 use a built-in the VM lacks and cross to
  the evaluator for it.
- The 939 are a sample of up to 14 per benchmark from 15,831 distinct programs that use only `IO`.
  504 more were sampled but no longer compile, and 3 timed out on both engines. The sample has only two
  programs that fail at run time, so it says little about errors.
- Programs that use `Net`, `AI`, `Process`, `FS` or `Stream` are covered only by the examples.

## Goals

**Primary goal:** `ailang run file.ail` uses the VM, and nobody has to know.

**Success metrics:**

- No program in the gate changes its output, exit code, or error code and message.
- No flag loses its effect.
- Startup grows by no more than 2 ms at the median.

## What stands in the way

| # | Gap | Evidence |
|---|---|---|
| 1 | **Deep traces lose every function event** | `--trace-tier deep --emit-trace jsonl` on a small program gives 105 `function_enter` events on the evaluator and none on the VM. No warning |
| 2 | **Error messages are worse** | See the table below |
| 3 | **`--verify-contracts` is refused** | CTR004, by design. As a default it would break a working command |
| 4 | **Fallback warnings would reach everyone** | Any program that uses `httpRequest` would print a warning to stderr |
| 5 | **Nothing in CI checks this** | The parity script is not called from CI or `make` |
| 6 | **Crossing between engines copies its arguments** | 300 calls passing a 20,000-element list: 0.05 s becomes 0.07 to 0.08 s |
| 7 | **The recursion limit is one call lower** | Deepest call that works: 10,000 and 9,999. With `--max-recursion-depth 50`: 50 and 49 |

| Failure | Evaluator | VM |
|---|---|---|
| Recursion limit | `RT_REC_003: max recursion depth 10000 exceeded.` and how to fix it | `vm: stack overflow` |
| `x / 0` | `RT001: integer division by zero at q.ail:3:28` | `vm: RT001: integer division by zero (in q.f at q.ail:3, ip 1, op DIV)` |
| `unreachable` | `RT010: unreachable code reached: only 1` | `vm: BUILTIN_CALL: RT010: …` plus position |

Models repair programs from these messages, so gap 2 can lower eval scores even when results are right.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | 0 | Same results required and gated |
| A2: Replayability | 0 | Traces stay complete, because deep traces keep the evaluator |
| A3, A4: Effects, Authority | 0 | Both engines use the same effect context and capability checks |
| A5: Verification | 0 | Runtime contracts keep working |
| A6: Concurrency | 0 | No change |
| A7: Machines First | +1 | Generated programs get the fast engine without knowing a flag |
| A8: Minimal Syntax | 0 | None |
| A9: Cost Visibility | +1 | `--verbose` and the trace say which engine ran and why |
| A10: Composability | 0 | None |
| A11: Structured Failure | +1 | One error text for both engines |
| A12: System Boundary | 0 | None |

**Net score: +3**, no −1. Proceed.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| **F1: the VM is the default for `ailang run`** | Every user's programs change engine | **human** | before Phase 3 | low to undo: one constant |
| **F2: evals move with it** | The harness calls plain `ailang run`, so F1 moves evals too unless they are pinned | **human** | before Phase 3 | medium |
| The engine is chosen once, before the program starts | A program never restarts on another engine after it has had effects | agent | design | high |
| `--evaluator` is the way back | One flag. No environment variable | agent | design | low |

### Design Freeze

- [x] **F1.** Approved by Mark, 2026-12-23: "if it works well yes it should be default". Recommended: yes, once Phases 1 and 2 are green.
- [x] **F2.** Approved by Mark, 2026-12-23: "yes switch evals". Recommended: let evals move, and record the engine on each row. Pass rates should not
      move: the 939 replayed programs matched. Only time-limited benchmarks can, and only for the
      better. Pinning evals to the evaluator would mean testing an engine users no longer get.

## Solution Design

### Choosing the engine

One function decides after the program is type-checked and compiled to bytecode, and before its entry
function is called. It returns the engine and the reason. Every input is known by then: flags, the
static privacy-label marks and the list of functions that did not compile.

| Situation | Engine |
|---|---|
| `--evaluator` | Evaluator |
| `--strict-bytecode` | VM, or an error (as today) |
| `--bytecode` | VM, with today's warnings and refusals |
| `--verify-contracts` | Evaluator, until #2616 |
| Deep tracing | Evaluator |
| A trace is recorded and the type checker marked calls with privacy labels | Evaluator (today's guard, `vmTraceLabelGuard`, which reads the compiled program, not run-time values) |
| The entry function cannot compile | Evaluator, **with one line on stderr naming the function and the cause** |
| Anything else | VM. Functions it cannot compile cross to the evaluator |

When a whole program loses the VM because of its code, the user is told. When only some functions
cross, or a flag chose the evaluator, `--verbose` shows it. The trace always records `engine` and
`engine_reason`. `--strict-bytecode` stays the way to insist.

**The gate must not compare the evaluator with itself.** For every program it
stores the engine, the reason and the names of the functions that cross to the evaluator, which
`EvalOnlyReachable` already lists. A program or function that was on the VM and is not any more fails
the gate, even if the output is right.

### Errors

The evaluator's text is the reference and does not change. The VM is changed to match it:

- The prefix is `execution failed:`, not `vm:`. The instruction name and index move to `--verbose`.
- The recursion limit returns the evaluator's own `RecursionLimitError`, at the same depth.
- Division and modulo by zero gain a column. They are the only errors tested where the evaluator gives
  one, so only `stmt.BinOp` needs a position. A prototype stores a column beside each line.
- Where the evaluator gives no position (array index, shift, `unreachable`), the VM keeps its function
  and line at the end. The gate compares code and message, and fails if the VM gives less position than
  the evaluator.

### Built-ins

Three groups cause most crossings in real packages. Of the 106 package files that type-check on their
own, 77 are wholly on the VM and 29 are not. The causes are `httpRequest` (18 files), `getEnv` (11)
and a few others. Wire `httpRequest`, `httpRequestBytes`, `getEnv`, `sleep` and `Debug.log` through
`callEffectBuiltin`, the path `println` uses, so capability and budget checks are the shared ones. Stream,
tar, zip and HTML can keep crossing; they are correct today and do little work per call.

### Phases

- [x] **Phase 1: the gate.** `make vm-parity` runs the examples, 117 model-written programs (up to
      four per benchmark, none from the held-out set) and 13 programs that fail at run time. It compares
      output, exit code and error text, and runs in CI. No network and no keys.
- [x] **Phase 2: close the gaps.** Shared error text, engine choice, eight built-ins. The default
      has not changed (`defaultToVM` in `internal/runner/engine.go`).
- [x] **Phase 3: switch.** (2026-12-23) Change the default, add `engine` to eval rows, record the baseline
      boundary, update the docs and the teaching prompt if it names `--bytecode`. (It does not.) The
      boundary is recorded in `docs/docs/guides/benchmarking.md`. Three gaps turned up on the way. The VM
      recomputed a module-level `let` on every read. It now computes it once (`LOAD_VALUE`).
      `make verify-examples` then found two crashes the gate had missed, because the gate never
      granted `AI`: host values without a type, and user types inside `Option` or `Result`. Both are
      fixed, and the gate now runs AI programs against the stub.
- [ ] **Phase 4: soak.** One release. Undo it if any program outside the gate gives a different result.
- [ ] **Phase 5: `ailang test`.** It also runs on the evaluator. Until it moves, tests and runs use
      different engines, so this should follow in the next release.

### Files to Modify/Create

**New files:**
- `internal/runner/engine.go` (~100 LOC) - choose the engine, with the reason
- `internal/runner/engine_test.go` (~150 LOC) - every row of the table
- `tools/vm-parity/` (~400 LOC) - the gate and its tests
- `tests/vm_corpus/` - frozen programs, and `exceptions.json`: what may leave the VM, and why

**Modified files:**
- `cmd/ailang/main_run.go` (~20 LOC) - `--evaluator`, help text
- `internal/runner/entrypoint.go` (~40 LOC) - use the choice
- `internal/vm/diagnostics.go` (~60 LOC) - match the evaluator's error text
- `internal/vm/vm.go` (~10 LOC) - recursion limit
- `internal/gen/stmt/stmt.go` (~40 LOC) - operator positions; the lowering and compiler pass them on
- `internal/bytecode/effect_names.go` (~5 LOC) - the built-ins
- `pkg/evalsuite/eval_harness/runner.go` (~20 LOC) - record the engine

## Conflict Surface

1. **Position extended:** which engine `ailang run` starts.
2. **What else lives there:** `--batch`, `--policy` workers and `ailang replay` all go through `run`,
   so they move too and need a row each in the gate. `ailang examples run` calls the binary, so it
   moves. The REPL, `ailang test`, the browser build and `serve-api` (`pkg/embed`) call the evaluator
   directly and do not move.
3. **Disambiguation:** the table in "Choosing the engine".
4. **Must still work:** `examples/runnable/chess_perft.ail`, `decide_jev.ail`, `html_parser.ail`,
   `debug_effect.ail`, `contracts/quantifier_verify.ail` with `--verify-contracts`.
5. **Deliberate changes:** none in results. Timing changes, and so does peak memory: about the same at
   the median (56 and 57 MB), up to 20% more on list building, much less on large arrays.

## Success Criteria

- [x] CI fails if any gate program differs in output, exit code or error text: TST-VMDEF-01
- [x] Every row of the engine table is chosen as written: TST-VMDEF-02
- [x] A program or a single function that leaves the VM fails the gate: TST-VMDEF-06
- [x] Both engines stop at the same depth: TST-VMDEF-07
- [x] Deep traces, contracts, budgets and recorded traces give what they give today: TST-VMDEF-03
- [x] The median small example starts no more than 2 ms slower: TST-VMDEF-04
- [x] Eval rows name their engine: TST-VMDEF-05

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-VMDEF-01 | gate | Given the examples and frozen programs, when both engines run them, then output, exit code and error text match. A deliberately changed row must fail it |
| TST-VMDEF-02 | unit | Given each row's flags or program, when the engine is chosen, then engine and reason match the table |
| TST-VMDEF-03 | integration | Given each `run` flag that changes behaviour, when used with the default and with `--evaluator`, then the outcome matches |
| TST-VMDEF-04 | benchmark | Given the 159 `IO`-only examples, when alternated between engines, then the median difference is under 2 ms |
| TST-VMDEF-05 | unit | Given an eval run, when its row is written, then `engine` is present |
| TST-VMDEF-06 | gate | Given a VM built-in removed on purpose, when the gate runs, then it fails and names the functions that moved, including ones that are not the entry |
| TST-VMDEF-07 | unit | Given limits of 50 and 10,000, when a function recurses exactly that deep and one deeper, then both engines accept the first and refuse the second |

## Non-Goals

- Removing the evaluator. It still loads modules, runs the REPL and tests, checks contracts and serves
  as the reference
- Contracts on the VM: [M-RUNTIME-CONTRACT-PARITY](../../planned/m-runtime-contract-parity.md)
- Compiling numeric code: [M-WASM-NUMERIC-KERNELS](../../planned/v1_6_0/m-wasm-numeric-kernels.md), better done after this

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A VM-only bug reaches everyone | The gate, one release of soak, and `--evaluator` |
| Programs that use network, files or processes are thinly covered | Phase 1 adds local-server and temporary-directory cases for each effect |
| A program that crosses engines often, with large lists, gets slower | Wire the common built-ins; measure the crossing in the gate |
| Changed error text affects model repair | Shared text, compared by the gate |

## Verification Log

Binary built from `7d0f18e9e`, M4 Max, 2026-12-23.

| Claim | Check | Result |
|---|---|---|
| The evaluator is the default | Read `cmd/ailang/main_run.go:158` | `--bytecode` defaults to false |
| No example differs | `scripts/verify_bytecode_parity.go`, both modes | 220 MATCH (12 of them scripts that never reach the VM), 22 skipped (the evaluator fails them), 3 non-deterministic; strict: 202 MATCH, 17 not compiled, 1 bridge |
| The two earlier "divergences" were not real | Read both programs | `decide_jev` made a live API call, `xml_walk_perf` prints its own timings |
| Startup cost | 159 `IO`-only examples, best of 3, alternated | Median +0.7 ms, 90th percentile +2.2 ms, worst +3.8 ms |
| Budgets, JSON arguments, `--print`, `randSeed`, standard traces | Ran each on both engines | Same output |
| Exit codes on errors | Seven failing programs on both engines | Always 1 on both |
| Package coverage | `ailang check --strict-bytecode` on 163 files | 77 on the VM, 29 not, 57 do not type-check alone and were left out |
| `--evaluator` is free | `git grep '"evaluator"' cmd/ailang` | No flag by that name |
| No engine on eval rows | `git grep 'json:"engine' pkg internal cmd` | No match |
| No CI gate | `git grep` for both parity scripts in `.github`, `Makefile`, `make` | No match |
| Recursion through callbacks | Bisected with `--max-recursion-depth 50` through `foldl` and `map` | Evaluator 50, VM 25. Fixed: callback frames no longer count, and have their own bound of 10,000, which the evaluator lacks |
| Scripts without `module` | `run --strict-bytecode` on `adt_option.ail` | Ran on the evaluator, silently. Now refused; `--bytecode` prints the fallback line |
| `--seed`, `--virtual-time` | Two runs each, both engines | Neither flag does anything beyond printing a line, on either engine. Not fixed here |
| Recursion limits | Bisected the deepest working call on both engines | 10,000 and 9,999; with a limit of 50, 50 and 49 |
| The label guard is static | Read `internal/runner/trace_label_guard.go` | It checks `core.HasTraceRedactions` on each compiled module |
| `--batch` follows the setting | Read `internal/runner/batch.go:155-175` | Each item passes `BytecodeMode` to the same entry code |
| `replay`, policy workers and `examples run` start `ailang run` | Read `replay.go:143`, `run_policy_supervise.go:68`, `examples.go:301` | Each builds a `run` command |
| `ailang test` and `serve-api` stay | Read `cmd/ailang/test.go:390`, `pkg/embed/embed.go:359` | A separate `Bytecode` setting; a direct evaluator call |
| Evals run plain `ailang run` | Read `eval_harness/runner.go:295-334` | No engine flag |
| Effects share their checks | Read `internal/vm/vm.go:759` and ran a missing capability and an exceeded budget | Same refusal text on both, apart from prefix and position |
| Why the 18 examples cross | `ailang check --strict-bytecode` on each | "not yet wired" or "no VM implementation" for a named built-in |
| Which errors have a column | Seven failing programs on the evaluator | Only division and modulo by zero |
| Operators carry no position | Read `stmt.BinOp` | `Op`, `Left`, `Right` only |

**Quorum:** required, because F1 and F2 are human decisions and F2 touches eval data. Blocked twice (2026-12-23).

- Round 1 (gemini-4-neon, gpt-6.3-astra): the gate could compare the evaluator with itself, a whole
  program could leave the VM silently, and routing and limits were not checked. Fixed. Checking the
  limits found gap 7.
- Round 2 (gpt-6.3-astra; the other three were unreachable): the gate would miss a single function
  leaving the VM. Fixed in "Choosing the engine". No reviewer has seen that fix.
