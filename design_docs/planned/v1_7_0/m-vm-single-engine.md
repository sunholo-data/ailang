# M-VM-SINGLE-ENGINE: one engine for users, the evaluator for tests

**Status**: Planned. Phases 0, 1, 2, 3a, 3b, 3c, 4, 5a and 5b are done; **Phase 6 is what is left.** v1.9.0 (2026-12-29) is the release with the notice, so the evaluator may leave the binary in the next feature release, if nobody has reported needing it (D2)
**Target**: v1.7.0 for Phases 1, 2 and 3b, v1.8.0 for the other moves. The evaluator leaves the shipped binary in the feature release after v1.9.0 at the earliest
**Priority**: P1
**Estimated**: 26 to 41 agent-days, plus about 7 for runtime contracts, which has its own document. All estimates here are guesses, not measurements
**Dependencies**: [M-VM-FULL-COVERAGE](../../implemented/v1_6_2/m-vm-full-coverage.md) (its packages have landed; this plan starts where it ends), [M-RUNTIME-CONTRACT-PARITY](../m-runtime-contract-parity.md) (#2616)
**Planner-Lane**: opus-required
**Absorbs**: Phases 4 and 5 of [M-VM-DEFAULT](../../implemented/v1_6_0/m-vm-default.md)

## Problem Statement

`ailang run` has used the bytecode VM by default since v1.6.0. The tree-walking evaluator still does a
lot of work, some of it unseen:

- Every run loaded its modules on the evaluator, also with `--strict-bytecode`. The evaluator computed a
  top-level value such as `let table = fib(24)`, and the VM computed it again when it was read. *Phase 2
  ended this.*
- The REPL and the browser build ran on the evaluator until Phase 5b, `serve-api` and Go embedding until 5a.
- So do runtime contracts, and files without a `module` line.

Users get two speeds, and a program can be tested on one engine and run on another. Every engine feature
is built twice, and both copies must be right.

**Decided by Mark, 2026-12-24:** everything moves to the VM. The evaluator stays for internal tests.

## Goals

**Primary goal:** no shipped binary contains the evaluator, and tests still use it to check the VM.

**Success metrics:**
- `go list -deps` of each shipped root does not list the evaluator package
- the parity gate compares refusals, budgets and traces as well as output, on every push
- no program changes its result, exit code or error text because its engine changed

## What still uses the evaluator

Checked in the code at `443233918`. A **file count** of `internal/eval` imports overstates the work: most
of those files use only the value types.

| User | Where | What it needs from the VM | Risk | Size (est.) |
|---|---|---|---|---|
| **Module loading**, for every run, batch item and server | `internal/runtime/runtime.go:369,394`, called from `internal/runner/entrypoint.go:86` | Compute top-level values once, in dependency order, when the program loads | medium: load errors must stay the same | 3 to 5 days |
| **Functions the compiler refuses** for a reason other than a built-in | `internal/bytecode/compiler/compiler.go:132,199` | See "Compiler refusals" below | medium | 2 to 4 days |
| **`ailang test`**: named tests by default; inline tables, properties and contract checks always | `internal/testing/executor.go`, `property_batch.go`, `bytecode_engine.go:22-24` | Harnesses built as source or typed Core, not as raw Core | medium | 4 to 6 days |
| **`ailang verify`**: replay of counterexamples, and mutants | `cmd/ailang/verify_replay.go:20`, `verify_mutants.go:427`, both through `internal/testing` | Moves with `ailang test` | low | included |
| **Runtime contracts** | `internal/runner/contracts_vm.go`, `CTR004` | Contracts compiled to checker functions | high | other document |
| **Files without a `module` line** | `internal/pipeline/pipeline_single.go:638`, `internal/runner/run.go:347` | One synthesized entry for the expression | low | 1 to 2 days |
| **`pkg/embed`**, and through it `serve-api` and `pkg/policy/intent` | `pkg/embed/embed.go:359,467,489` | One loaded program, many calls at once; hot reload; callbacks | high | 3 to 5 days |
| **REPL** | `internal/repl/repl.go:104`, `repl_eval.go:181` | Compile one entry at a time against earlier bindings | high | 6 to 9 days, with the browser build |
| **Browser build** | `cmd/wasm`, through `internal/repl` | The REPL work, plus functions held by JavaScript | medium | with the REPL |

These need **no work of their own**: `--batch` and `--policy` workers use the same entry code as `run`.
`replay`, `examples show --run`, best-of-N ranking and the package publish check start `ailang run` as a
process. Nothing evaluates constants at compile time: the pipeline evaluates only in `ModeEval`.
`internal/apiserver`, `internal/effects`, `internal/telemetry` and `internal/loader` use value types only.
`internal/link/resolver.go:102` does build an evaluator, but only `ModeEval` can reach it, and `MOD017`
refuses a script that has both an import and an expression. It is probably dead. Prove that before
deleting it.

### Compiler refusals

M-VM-FULL-COVERAGE removes refusals caused by built-ins and ordinary values. These others remain, and
today the bridge to the evaluator hides them:

- more than 256 registers, for example a record literal with 300 fields (runs today, `BC001` in strict mode)
- some register pressure from long call chains, covered by
  [M-BYTECODE-ANF-TEMP-LIVENESS](../m-bytecode-anf-temp-liveness.md)
- a nested lambda with its own budget, `Rand` mode or `Net` scope (`internal/gen/lower/expr.go:194`)
- a local `letrec` that the lowering meets as an expression (`internal/gen/lower/expr.go:587`)
- an operand over 255: constructor fields, call arguments, updated fields

None of them appears in the examples or the standard library: a strict check of 423 files found 154
evaluator-only functions, all caused by built-ins. User programs may still have them. Without the bridge,
each becomes a program that no longer runs. So each is either compiled or becomes an error at `check`
time, with a changelog entry.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| Fate of `--evaluator` (D1) | A public flag | **human** | Phase 6 | medium |
| When the evaluator leaves the binary (D2) | Users lose the way back | **human** | Phase 6 | low |
| The engine moves out of `internal/eval`; the values stay | About 32 files name the engine, 227 import the package | agent | Phase 6 | medium |
| Top-level values stay eager | A failing value that nobody reads stops the program today, on both flags | agent | Phase 2 | medium |
| New Core forms still go into both engines | The evaluator is only useful while it is complete | agent | now | low |

### Design Freeze

- [x] D1, D2 and D3 in "Open decisions" are answered.
- [ ] The design quorum has run. It is required because this section has open items (trigger 1). It was
      not run here, because this document was written without network access.

## Solution Design

### Overview

Widen the parity gate first, because every later step relies on it. Then load programs on the VM. After
that the remaining users can move in parallel. Last, move the evaluator out of the shipped code.

### Architecture

**A loaded program.** Loading gives one immutable object: the bytecode image, the interfaces, and the
computed top-level values. Each call gets a new `vm.VM` with its own effect context.

- The image may be shared. 32 goroutines each ran one image 20 times with `-race`, and no race was
  reported. The program used ADTs, lists, closures and a range. This is one program, not a proof.
- A `VM` may not be shared. It holds the stack, the frame pool and the caches.
- Top-level values are part of the loaded program, and its VMs only read them. A VM without a loaded
  program, as in `ailang test`, still computes them itself (`internal/vm/closure_cache.go`).
- A batch shares the loaded program. Only a program that logs with `Debug` while it loads is loaded for
  each input, so that each input still shows the log.

**The effect context** belongs to the runtime (`ModuleRuntime.SetEffContext`). Callbacks from Go code call
back into the VM that is running.

**Embedding.** `embed.Value` is an alias for `eval.Value`, and the private `ailang-ops` uses it. The value
types do not move, so the signatures do not change. `GetCallValue` returns a function that calls into the
VM. A call that is running keeps its program when hot reload replaces it. `InvalidateModule` drops one
module, but an image covers a module and its imports, so the programs that contain it are dropped too.

**REPL.** Each entry compiles to a small image. Every top-level binding gets a new slot, and names map to
the newest slot. So after `let k = 10`, `let f = \x. k + x`, `let k = 99`, the call `f(1)` still gives `11`.
`LOAD_GLOBAL` and `Image.Globals` exist for such slots, but the compiler does not use them yet. A closure
keeps the image it came from. Two things need care: the REPL does not keep the surface AST, which the
lowering takes as input, and it turns on a run-time operator choice (`SetExperimentalBinopShim`) that
the VM does not have.

**Browser.** JavaScript effect handlers replace operations in the shared effect registry, so they work
from either engine. There is no size budget in CI, only a lower limit. Linking the VM adds 1.96 MB
(6.3%), or 0.43 MB compressed. Removing the evaluator gives back very little.

**Traces.** The compiler keeps the redaction mark of a call, and the VM opens the same scope on the
collector for that call, also when it is a tail call. In the deep tier the VM records function entry and exit through
the same collector.

**Tests.** Inline rows, properties and contract checks become generated functions in the module under
test, as named tests already are. Properties with contracts wait for the checker functions of
M-RUNTIME-CONTRACT-PARITY M6. Seeds do not depend on the engine and must not change.

### Splitting `internal/eval`

The package has 8,528 lines without tests:

| Part | Lines | Goes to |
|---|---|---|
| Value types, `show`, JSON, map keys, shared errors, trace rendering | about 1,800 | stays |
| `CoreEvaluator`, environments, patterns, equality, dictionaries | about 3,900 | new package `internal/refeval` |
| An older table of built-ins | about 1,300 | with the engine, or deleted; `internal/pipeline/core_sanity.go:95` reads its names |
| `SimpleEvaluator` and `TypedEvaluator` | about 1,500 | deleted after a check: only tests call them, and the linker already drops them |

Moving the engine is cheaper than moving the values: 227 files import the package and about 32 of them
name the engine. `FunctionValue` is the knot. It holds an environment and a Core body, and
code outside the engine names it. It moves with the engine, and `internal/eval` keeps the function values
that carry a Go function.

**Enforcement, in three parts:**
1. An import test in `internal/diag/closure_test.go`, which already uses `go list -deps`. It fails if
   `internal/refeval` is in the closure of `./cmd/...`, `./serveapi/...`, `./pkg/...` or the browser build. `scripts/check_boundaries.sh`
   sees only direct imports, so it is not enough. It still needs an entry for the new package.
2. A build tag, `ailang_refeval`. One tagged file in `cmd/ailang` registers the engine. Without the tag
   the file is not compiled. 51 test files in `cmd/ailang` run the binary with `--evaluator`, so they
   build it with the tag.
3. A release check that runs the built archive with `--evaluator` and expects the refusal.

**Size.** The binary does not get noticeably smaller. The evaluator's methods are 60 KB in a 68 MB
unstripped build, and all of `internal/eval` is 164 KB. The gain is one behaviour, not disk space.

### What users were promised

| Promise | Today | Route |
|---|---|---|
| `run --evaluator` | Shipped in v1.6.0. The stability page does not name it, and its rule is that unmarked things are Stable | D1 |
| `run --bytecode` | Experimental | Stays accepted. `--strict-bytecode` then has nothing to refuse, and stays too |
| `run --verify-contracts` | Stable, "evaluator only", refused on the VM with `CTR004` | Works on the VM. `CTR004` is retired, not reused |
| "Both engines produce byte-identical output" (`bytecode-vm.md`), `show` "across evaluator and VM" | A promise about two shipped engines | The promise becomes: same program and inputs, same output. Two engines are how we test it |
| `pkg/embed` | No promise. The page calls Go packages Internal, but its list does not name `pkg/` | Add `pkg/` to the list. Keep the signatures anyway |
| Trace fields `engine` and `engine_reason`, and `engine` on eval rows | `vm` or `evaluator` | Keep both and always write them. Old traces and rows keep their meaning |

These pages call the evaluator the reference or the "spec oracle" and change in Phase 6: `ARCHITECTURE.md`,
`docs/docs/intro.mdx`, `why-ailang.mdx`, `architecture/index.md` and its diagram, and in `guides/`:
`bytecode-vm.md`, `testing.md`, `contracts.mdx`, `serve-api.md`, `upgrading-to-1-0.md`; in `reference/`:
`stability.md`, `limitations.md`, `implementation-status.md`, `env-vars.md`, `errors/bc001.md`. After that,
the language reference is the documentation plus the saved results, and the evaluator is a check on both.

### Keeping the evaluator useful

**The parity harness.** `make vm-parity` compares output, exit code and error text, with almost every
capability granted. A gate like that says nothing about refusals. **Capability, budget and trace checks
must be compared too.** For each program the wider gate also runs:

- with each capability it uses taken away, one at a time
- with each budget set one below what it uses
- with standard, deep and redacted traces, after times and ids are removed
- with a recursion limit at the exact depth, and one below

It covers the examples, the frozen programs, the standard library tests and generated programs. The
generator already exists for one feature (`internal/runner/vm_shadow_gen_test.go`, 360 cases from a fixed
seed). It grows to cover records, ADTs, closures, effects and failing operations. The gate must
also fail on purpose: each comparison has a test that breaks one side.

**Saved results.** Each harness program has its expected output, exit code, error text and trace in the
repository. A change that alters one needs both engines to agree on the new result, and shows in the
diff. Saved results catch what the engines get wrong together. They are also what remains if the
evaluator goes.

**Rule for new language features.** Most need no evaluator work: a built-in is one Go function that both
engines call, and new syntax usually becomes existing Core. A new Core form goes into both engines
in the same change, until the evaluator is deleted. A test lists all Core forms and fails if the evaluator
lacks one. An optimisation goes into the VM only.

**Deleting it for good** is a separate decision. It is reasonable when all of these hold:
- two minor releases in a row in which the evaluator found no VM bug that the saved results or VM-only
  tests missed. Each find is recorded in the issue, so this can be counted
- every harness program has saved results
- some other independent check of new features exists, for example a written semantics for Core

## Phases

Estimates are agent-days. Every phase ships alone, and every phase ends with the parity gate green.

- [x] **Phase 0: the wider gate (2 to 3).** Refusals, budgets, traces, limits, saved results. Done 2026-12-29.
      *Exit:* TST-ONEENG-01 and -02 run in CI.
      *Status 2026-12-25:* `make vm-parity` compares all of it for the examples and `tests/vm_corpus`, with
      deep traces and traces of labelled values since Phase 3b. It found that the evaluator did not record
      `println` without an import; fixed the same day.
      *Status 2026-12-29:* Closed the two remaining Phase 0 gaps plus TST-ONEENG-12:
      `internal/testing/engine_parity_test.go` (`TestEngineParity_StdlibTests`) compares all test-bearing
      `std/**/*.ail` modules on the evaluator vs `--strict-bytecode` with zero fallback;
      `internal/runner/vm_parity_gen_test.go` adds a deterministic fixed-seed generated parity corpus
      covering records (48), ADTs (48), closures (48), effects/capabilities/budgets/traces/recursion
      limits (12 × 5 checks), failing operations (32 across 8 classes), and negative controls on the
      comparator; `internal/eval/core_forms_completeness_test.go` adds TST-ONEENG-12 (AST-verified
      coverage and execution of all 22 `core.CoreExpr` forms plus negative control).
- [x] **Phase 1: compiler refusals (2 to 4).** Every shape compiles; no `check` error was needed. A function
      over a limit of the instruction format gets the wide form (`internal/bytecode/wide.go`).
      *Exit:* no refusal reason is left except those that `check` reports as errors (TST-ONEENG-03).
- [x] **Phase 2: loading on the VM (3 to 5).** The loaded program, shared top-level values, the effect
      context in the runtime. The old loader stays behind `--evaluator`.
      *Exit:* a `--strict-bytecode` run makes no evaluator call at all, counted (TST-ONEENG-04).
      *Status 2026-12-25:* `internal/runtime/program.go`. `CompileProgram` gives a `Code` and `LoadProgram` a
      `Program`; `Program.NewVM` gives a VM for one run. A run on the VM does not even make an evaluator. If a
      program has a function that the compiler could not compile, the evaluator still loads it. The browser
      build links the compiler and the VM from now on, before it uses them: it grew by 4.7% of the 8% in 5b.
- [x] **Phase 3: `run` without the evaluator.** Three parallel parts.
  - [x] **3a contracts (about 7, other document).** Done 2026-12-28. Each clause is compiled as a function of its
        own, only for a run with `--verify-contracts`, and the VM calls it when the checked function starts or
        returns (`internal/gen/lower/contracts.go`, `internal/vm/contracts.go`). The gate runs every program that
        has contracts with the flag too. *Exit:* `CTR004` is no longer raised. `serve-api` followed
        in Phase 5a.
  - [x] **3b traces (2 to 3).** The compiler notes each call's name and labels beside the code
        (`internal/bytecode/trace_sites.go`), and a traced run uses a copy of the program that records them
        (`internal/vm/trace.go`). *Exit:* `vmTraceGuard` is deleted (TST-ONEENG-05).
  - [x] **3c scripts without a module line (1 to 2).** Done 2026-12-28. The first expression of a script is the body
        of a function that no program can name, and runs like any entry function (`internal/runner/script.go`).
        `ModeEval` no longer runs files; `embed.Eval` used it until 5a. *Exit:* `ModeEval` is deleted, and the scripts among
        the examples leave the exceptions list.
- [x] **Phase 4: `ailang test` (4 to 6).** Done 2026-12-28. This is Phase 5 of M-VM-DEFAULT. Named tests, rows,
      properties, contract properties and `verify` replay run on the VM, and `--evaluator` runs them on the
      evaluator. Everything a test runs is a function of the module under test, from one compile per file:
      a row became two generated functions, and a contract clause is compiled as one, beside a function that
      does not check it (`internal/testing/vm_program.go`, `named_batch.go`, `inline_rows.go`). The Core harness
      for rows is gone. The one for contracts serves `--evaluator` only, and goes with it in Phase 6.
      *Exit:* TST-ONEENG-06 (`make vm-parity-tests`: 309 files, 2,739 tests and properties). It leaves out
      three fixtures of the verifier that loop for ever, on both engines. Left for later:
      `core.Program.InlineRowVariants` has no reader any more (`internal/pipeline/numeric_variants_rows.go`).
- [x] **Phase 5: hosts.** Two parallel parts, after Phase 2.
  - [x] **5a `pkg/embed` and `serve-api` (3 to 5).** Done 2026-12-28. A loaded module is one program that all calls
        share, each on a VM of its own (`pkg/embed/module.go`, `internal/runtime/call.go`). Compiled code finds
        record fields by position, so arguments from Go, the fields of constructors and the results of Go callbacks
        are checked against the declared types (`internal/runtime/host_value.go`). Hot reload also replaces the
        modules that import a changed one. `serve-api --evaluator` and `Engine.UseEvaluator` choose the evaluator.
        *Exit:* TST-ONEENG-07 and -08 (`TestEngine_ConcurrentCalls`, `TestEngine_ReloadDuringACall`).
  - [x] **5b REPL and browser (6 to 9).** Done 2026-12-28. A session is one program that grows. Each module and
        each input makes a new version of it, which shares the code and values of the one before, and never changes
        after that (`internal/runtime/session.go`, `internal/bytecode/compiler/session.go`). So a function that runs,
        or that JavaScript keeps, does not see a later load, and a load that fails leaves nothing behind. To load a
        module again also compiles its importers again (`internal/repl/registry_reload.go`), because compiled code
        relies on where a record's fields are. JavaScript values name a constructor but not its type, so the results of
        JavaScript effects get it from the operation's declared type. There is no evaluator fallback here.
        *Exit:* TST-ONEENG-09 (`TestSessions`, and `TestHost`, which runs the browser build in Node). The browser
        build grew by 3.4% in this phase, after 4.7% in Phase 2. That is about 8.2% together, a little over the limit
        of 8%. It still has 184 KB of evaluator code, because the VM refers to it; that goes in Phase 6.
- [ ] **Phase 6: out of the binary (3 to 4).** After everything above. Release N deprecates the flag:
      this is v1.9.0. Before starting, look for issues and messages that say `--evaluator` was needed. One
      release passes with no engine bug that needed `--evaluator` (this replaces Phase 4 of M-VM-DEFAULT).
      Release N+1 moves the engine, deletes the bridge and changes the docs.
      *Exit:* TST-ONEENG-10 and -11.

**Order:** Phases 0 and 1 run at once. Phase 2 needs M-VM-FULL-COVERAGE package B. Phases 3, 4 and 5 can
have five agents. The longest chain is Phase 2, 5b, 6: about 12 to 18 days plus one release of waiting.

### Files to Modify/Create

**New files:** `internal/refeval/` (~3,900 LOC, moved), `internal/runtime/program.go` (~300, the loaded
program), `internal/repl/session_image.go` (~400, REPL entries compiled one at a time).

**Modified files:** `tools/vm-parity/main.go` (~300 LOC, comparisons), `internal/runtime/` (~300, loading),
`internal/testing/` (~500, generated test functions), `pkg/embed/embed.go` (~200), `internal/runner/`
(~300, mostly deleted), `internal/bytecode/compiler/`, `internal/gen/lower/` and `internal/vm/` (~600,
refusals and trace marks), `internal/diag/closure_test.go` (~40, the import test).

## Conflict Surface

1. **What is extended:** which engine loads modules, runs tests, answers the REPL and serves requests.
2. **What else lives there:** hot reload; worker shutdown per request; `exit()` as a panic that hosts
   recover; the per-goroutine evaluator map in `internal/runtime/builtins.go`; the package assets of an
   engine; the seeds of property tests; the step budget of the browser type checker.
3. **How they are told apart:** the entry point chooses. Until Phase 6 the evaluator path stays behind
   `--evaluator`, so each move can be compared with the old path.
4. **Must still work:** `examples/runnable/contracts/quantifier_verify.ail` with `--verify-contracts`;
   `internal/testing/testdata/engine_parity/mixed.ail`; `examples/runnable/adt_option.ail` (no module
   line); `examples/runnable/chess_perft.ail`; a REPL session that defines a name twice.
5. **Deliberate changes:** `--evaluator` goes. Programs with a refusal from Phase 1 that cannot be compiled
   get an error at `check` time. Speed and memory change. Results do not.

## Axiom Compliance

| Axiom | Score | Justification |
|---|---|---|
| A1: Determinism | +1 | A program is tested, served and run by the same engine |
| A2: Replayability | 0 | Traces keep their events and fields, and the gate now compares them |
| A3, A4: Effects, Authority | 0 | No signature changes. Same checks, now compared for refusals |
| A5: Verification | +1 | Contracts can be checked at VM speed |
| A7: Machines First | +1 | One behaviour to learn, and one error text |
| A6: Concurrency | 0 | Requests stay isolated |
| A8, A9, A10: Syntax, Cost, Composability | 0 | None |
| A11, A12: Failure, Boundary | 0 | Error text and embedding signatures stay the same |

**Net score: +3**, no −1. No hidden effects, no ambient access, no new nondeterminism.

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-ONEENG-01 | gate | Given each harness program, when one capability is removed or one budget is one too small, then both engines refuse at the same point with the same text and exit code |
| TST-ONEENG-02 | gate | Given each harness program, when it is traced at each tier, then the events match after times and ids are removed. A changed event on one side must fail the gate |
| TST-ONEENG-03 | unit | Given one program per compiler refusal, when checked, then it compiles or `check` reports an error |
| TST-ONEENG-04 | integration | Given a module with top-level values, when run with `--strict-bytecode`, then the evaluator is entered zero times and each value is computed once |
| TST-ONEENG-05 | integration | Given labelled values passed through calls, tail calls and callbacks, when traced on the VM, then no label value is in the trace |
| TST-ONEENG-06 | integration | Given every test file in the repository, when `ailang test` runs on each engine, then reports, seeds and counterexamples match |
| TST-ONEENG-07 | integration | Given one server, when 100 requests run at once under `-race`, then each sees only its own context and top-level values are not recomputed |
| TST-ONEENG-08 | integration | Given a running request, when hot reload replaces its module, then it finishes on the old program and the next request uses the new one |
| TST-ONEENG-09 | integration | Given recorded REPL and browser sessions, when replayed on the VM, then the output is the same, also for names defined twice |
| TST-ONEENG-10 | gate | Given each shipped root, when its imports are listed, then `internal/refeval` is not there. Adding the import must fail the test |
| TST-ONEENG-11 | e2e | Given the release binary, when run with `--evaluator`, then it exits 2 and says what to do |
| TST-ONEENG-12 | unit | Given every Core form, when the evaluator meets it, then it is implemented |

## Success Criteria

- [x] Refusals, budgets and traces are compared in CI: TST-ONEENG-01, -02
- [x] Runs load and execute on the VM only: TST-ONEENG-03, -04, -05
- [x] Tests run on the engine that programs use: TST-ONEENG-06
- [x] Servers and embedders are isolated and do not repeat work: TST-ONEENG-07, -08
- [x] The REPL and the browser build behave as before: TST-ONEENG-09
- [ ] The evaluator is in no shipped binary and stays complete: TST-ONEENG-10, -11 (Phase 6); TST-ONEENG-12 done (`internal/eval/core_forms_completeness_test.go`)
- [ ] The docs listed above are updated, and `make verify-examples` passes

## Non-Goals

- **Rewriting built-ins to use VM values.** They keep `eval.Value` and convert at the call. Measure the
  cost of conversion on real programs first, then port single built-ins if it matters.
- Deleting the evaluator, renaming `internal/eval`, a faster evaluator, or a saved bytecode file format.

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| The VM records a private value that the evaluator would hide | 3b ships only with TST-ONEENG-05. Until then the guard stays |
| The gate agrees because both sides use the same code | Saved results, and tests that break one side on purpose |
| The REPL takes much longer than planned | It is last on the chain and separate. If it slips, the REPL and the browser build keep the evaluator, and the command-line path still moves. Phase 6 waits |
| Load errors change, because the VM computes values when they are read | Values stay eager, in the same order |
| Concurrent requests share something mutable | One VM per request, `-race`, and a review of what an effect context shares |
| Users meet a VM bug and have no way back | One release with both, and a public issue for each use of `--evaluator` |

## Open decisions

| | Question | Recommendation |
|---|---|---|
| **D1** | What happens to `--evaluator`? | **Decided 2026-12-29 (Mark):** deprecated in the first release after v1.8.0, with a notice on stderr. Removed in the release after that. The flag then stays known and exits 2 with an explanation. It must not silently run the VM |
| **D2** | When may the evaluator leave the binary? | **Decided 2026-12-29 (Mark):** with D1, in the release after the one with the notice, if nobody has reported needing it. AILANG's own tests keep the evaluator |
| **D3** | Must the REPL and the browser build move before anything is removed? | Yes. Done in Phase 5b, v1.8.0 |

## Verification Log

Measured on `443233918`, 2026-12-24, on a shared M4 Max. Timings are the best of three.

| Claim | Check | Result |
|---|---|---|
| Strict runs load on the evaluator | Read `entrypoint.go:86`, `runtime.go:369-394`. Ran `fib(24)` in `main` and as a top-level `let`, with `--strict-bytecode` | 0.02 s and 0.10 s. The evaluator needs 0.10 s for both |
| Top-level values are eager | `let bad = 1 / 0`, not used by `main`: default, `--strict-bytecode`, `--evaluator` | All three fail at load with the same `RT001` text |
| All places that build an evaluator | `git grep` for `NewCoreEvaluator` and `NewModuleRuntime` outside tests and `internal/eval` | `link`, `pipeline` (2), `repl` (4), `runner` (3), `runtime`, `testing`, `pkg/embed` |
| Import counts | `git grep -l` for the import, without tests and tools | 227 files, 32 of which name an engine type or method: `builtins` 104, `effects` 52, `testing` 14, `apiserver` 9, `repl` 9, `vm` 9, `runner` 6, `runtime` 6, `pkg/embed` 4, `pipeline` 4, `link` 3, `cmd/wasm` 2 |
| Named tests use the VM only on request | `ailang test --bytecode` on `mixed.ail` | 9 bodies on the VM, 1 on the evaluator; "inline tests and properties run on the evaluator" |
| Contracts | A false `ensures`, three ways | Plain `run` prints the value; `--verify-contracts` exits 1; with `--bytecode` it exits 2 with `CTR004` |
| Contracts M2 and M3 are not needed for crashes | `--verify-contracts` on `quantifier_verify.ail` and on a derived record equality | Both exit 0 |
| The VM would accept any `forall` | Read `internal/gen/lower/expr.go:123` | `Forall` is lowered to `true`. Part of 3a |
| Scripts | `1 + 41` without a module line | Prints 42; `--strict-bytecode` refuses. An import plus an expression gives `MOD017` |
| Refusals not caused by built-ins | `ailang check --strict-bytecode` on 423 files in `examples/runnable` and `std`; a 300-field record | 154 distinct functions, all because of built-ins. Files that do not type-check alone report nothing. The record prints 299, or `BC001` in strict mode |
| An image can be shared | Temporary test with `-race`, not committed: 32 goroutines, 20 runs each | Pass. No test in `internal/vm` or `internal/bytecode` starts goroutines today |
| `LOAD_GLOBAL` is unused | `git grep` for `OpLoadGlobal` and `.Globals` in the compiler | No match |
| Browser size with the VM, and no budget | Read `release.yml:147-158`. Built `cmd/wasm`, stripped, with and without the lowering, compiler and VM linked | CI only checks that the file is over 1 MB. 31.22 and 33.18 MB; 7.11 and 7.54 MB with `gzip -9` |
| Evaluator size in the binary | `go tool nm -size` on an unstripped `cmd/ailang` build | 95 `*Evaluator` symbols, 60,064 bytes. `SimpleEvaluator` and `TypedEvaluator`: none |
| What the gate compares today | Read `tools/vm-parity/main.go` | Exit code, stdout, stderr lines. One fixed grant of 11 capabilities, no trace flag, no budget change |
| `--evaluator` is new and has no stated tier | `git tag --contains 8dc0e0833`; `grep` in `docs/docs/reference/stability.md` | v1.6.0 and its candidates. The page lists only `run --bytecode`, and flags are "not gated yet" |
| Cost of 5a, 2026-12-28 | Old and new `serve-api` on the document server's 28 modules with an empty compile cache, two runs each; `ab` with 8 connections on `fib(20)` and on `n + 1` | Ready after 5.2 to 5.4 s, now 4.7 s; 599 to 622 MB, now 360 to 381 MB. 213 and 13,859 requests per second for `fib(20)`; about 97,000 for `n + 1` with both |
| Names are free, REPL redefinition | `git grep` for `refeval` and `TST-ONEENG`. Piped the four REPL lines above | No match before this document. Prints 11 |

## Related Documents

- [M-VM-FULL-COVERAGE](../../implemented/v1_6_2/m-vm-full-coverage.md): built-ins, values and functions across the engines. Comes first
- [M-VM-DEFAULT](../../implemented/v1_6_0/m-vm-default.md): made the VM the default. Its Phases 4 and 5 are done here
- [M-BYTECODE-VM-PARITY-BUGS](../v1_0_0/m-bytecode-vm-parity-bugs.md): an earlier list of engine differences
