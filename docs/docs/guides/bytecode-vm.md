---
title: The Bytecode VM
reviewed: 2026-12-23
reviewBy: 2027-03-23
---

# The Bytecode VM

AILANG has two engines that run the same programs:

- **The bytecode VM**, which compiles the program to bytecode first and runs it on a
  register-based virtual machine written in Go. `ailang run`, `ailang test` and `ailang serve-api`
  use it by default. The REPL and the browser build always use it.
- **The evaluator**, which walks the program's Core IR directly. It is the reference
  implementation of the language. You ask for it with `--evaluator`, which is **deprecated**: a
  later release removes the evaluator from the program. AILANG's own tests keep it, to check the VM.
  If a program gives a different result with it, please
  [report that](https://github.com/sunholo-data/ailang/issues).

Releases up to v1.5.0 ran programs on the evaluator unless you passed `--bytecode`.

The 1.0 guarantee covers both: given the same program and inputs (with seeded `Rand` and a
virtual `Clock`), the evaluator and the VM produce byte-identical output. The `--bytecode`
flag itself is still **experimental** in the [1.x stability promise](/docs/reference/stability):
its spelling and fallback rules may change in a minor release.

## Why use it

The VM is much faster on compute-heavy code, best of three runs on a busy Mac Studio. The
first two rows were measured on 2026-12-04, the others on 2026-12-23:

| Program | `--evaluator` | VM |
|---|---|---|
| `fib(30)`, naive recursion | 2.61 s | 0.15 s |
| 5-million-step tail-recursive loop | 4.46 s | 0.23 s |
| Game of Life, `life_grid` workload | 45.1 s, 875 MB | 2.18 s, 255 MB |
| Chess move generation (`perft`) | 0.38 s | 0.06 s |
| 200,000-element list built with `::` | 0.24 s | 0.05 s |

[How AILANG got faster](/docs/guides/how-ailang-got-faster) compares releases.

Both engines printed the same results. A short program gains nothing: most of its time is
type checking, and half of the repository's small examples start less than 1 ms slower. A
program that keeps handing large values to functions the VM cannot compile can be a little
slower than on the evaluator, because each hand-over converts the value: 300 hand-overs of a
3,000-element list took 35 ms instead of 27 ms.

The VM also replaced the Go emitter (`ailang compile --emit-go`), which was removed in
#2389. Translating AILANG into Go source boxed every value, had no tail calls and gave
answers the other engines did not. Bytecode has none of those problems, and the test suite
checks the VM's output against the evaluator's.

## Choosing the engine

| Command | Engine | When the VM cannot compile a function |
|---|---|---|
| `ailang run file.ail` | VM | That function runs on the evaluator through a bridge, without a message. `--verbose` names it |
| `ailang run --bytecode file.ail` | VM | The same, and a warning names it on stderr |
| `ailang run --strict-bytecode file.ail` | VM only | The run fails before it starts, with [`BC001`](/docs/reference/errors/bc001) |
| `ailang run --evaluator file.ail` | Evaluator | Not applicable |
| `ailang serve-api dir/` | VM | An exported function that needs it runs on the evaluator, and the log names it. `--evaluator` runs all on the evaluator |
| `ailang repl` and the [browser build](/docs/guides/wasm-integration) | VM only | Calling the function is an error |

`--strict-bytecode` implies `--bytecode`. Both also work on `ailang test`, where
a test that the VM cannot run is a failure under `--strict-bytecode`, and otherwise
runs on the evaluator, which is reported. To find evaluator-only functions without running anything:

```bash
ailang check --strict-bytecode file.ail
```

It reports every function in the file the VM would refuse, called or not, with exit code 1.

## Example

```ailang
module fib

func fib(n: int) -> int =
  if n <= 1 then n
  else fib(n - 1) + fib(n - 2)

export func main() -> () ! {IO} = println(show(fib(30)))
```

```bash
ailang run --caps IO fib.ail                      # VM, evaluator fallback allowed
ailang run --caps IO --strict-bytecode fib.ail    # VM only
ailang run --caps IO --evaluator fib.ail          # evaluator
```

All three print `832040`.

## When a function falls back

The VM compiles every function of a type-checked program, of any size. One that needs more than
256 registers, 250 parameters or a jump of more than 32767 instructions, such as a function that
builds a record of 300 fields, compiles to a form without those limits. That form is slower than the ordinary one, so
split a function on a hot path. `ailang disasm` shows it as `WIDE_…` and `SLOT_…` instructions.

If the compiler ever meets a function it cannot compile, the function is marked *evaluator-only*:
a normal run hands it to the evaluator, `--bytecode` names it on stderr, and `--strict-bytecode`
fails with [`BC001`](/docs/reference/errors/bc001).

**Runtime contracts** are checked on both engines. With `--verify-contracts`, the compiler also compiles the
`requires` and `ensures` clauses, and the VM runs them when a function starts and when it returns. Without the
flag they are not in the compiled program and cost nothing. A function with an `ensures` clause has something
left to do when it returns, so its tail calls count towards the recursion limit.

Error messages are the same on both engines. Where the evaluator gives no position, the VM adds
the function and line, and `--verbose` also names the instruction. A trace says which engine ran
in the `engine` and `engine_reason` fields of its `module_end` event. Traces are the same at every
tier on both engines, and both hide labelled values such as `string<secret>`. With
`--trace-tier deep` no function runs as machine code, so that each call is recorded. If a program behaves
differently with `--evaluator`, that is a bug in AILANG: please report it.

## Machine code for busy functions

The VM notices the functions in which a program spends its time. Those that only calculate, with numbers, lists,
arrays, records and simple types, it compiles to machine code while the program runs. Results and errors are the same. A short program,
or one that mostly waits for files or the network, does not reach this step and takes as long as before.

- `ailang disasm file.ail` lists at the end which functions can be compiled, and why the others cannot.
- `AILANG_COMPILE=off` turns it off, for one run or for good.
- `ailang run` does this on Intel, AMD and ARM processors. On a system that cannot run such code, the program stays on the
  VM. `ailang test`, `ailang serve-api`, the REPL and the browser build do not compile.

If a program gives another result with `AILANG_COMPILE=off`, that is a bug in AILANG:
[please report it](https://github.com/sunholo-data/ailang/issues).

## Looking at the bytecode

```bash
ailang disasm file.ail
```

`disasm` compiles the file through the bytecode pipeline and prints the image: the constant
pool, each function's prototype and its instructions. The pipeline is:

```text
.ail source → Core IR → Statement IR (internal/gen/lower) → bytecode (internal/bytecode) → VM (internal/vm)
```

## Using the VM from another program

A host in another language runs AILANG as a child process on the VM and exchanges JSON over
stdin and stdout. The [Go interop guide](/docs/guides/go-interop) shows the pattern; it works
the same from any language that can start a process.

## Worked example: Stapledon's Voyage

[`stapledons-godot`](https://github.com/sunholo-data/stapledons-godot) is a rebuild of the
game Stapledon's Voyage. Godot draws everything; AILANG runs the simulation. `sim/ship.ail`
runs as a child process under `ailang run --bytecode`, one JSON request and one reply per
tick. Its pure core, `sim/core.ail`, must run entirely on the VM: the game's `make strict`
target runs it under `--strict-bytecode`, so any evaluator fallback fails the build,
and compares the result with both the evaluator's and a closed-form physics answer.

That gate found real gaps, each fixed in the language:

- The VM produced different output from run to run on the same program (fixed in v0.48).
- Record fields could be read from the wrong slot (#1354).
- Pure standard-library functions the game used had no VM implementation (v0.51).

## Related

- [Debugging guide](/docs/guides/debugging)
- [Known Limitations](/docs/reference/limitations)
- [What 1.0 Means](/docs/why-1-0)
