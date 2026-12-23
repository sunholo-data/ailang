---
title: The Bytecode VM
reviewed: 2026-12-04
reviewBy: 2027-03-04
---

# The Bytecode VM

AILANG has two engines that run the same programs:

- **The evaluator**, which walks the program's Core IR directly. It is the reference
  implementation of the language and what `ailang run` uses by default.
- **The bytecode VM**, which compiles the program to bytecode first and runs it on a
  register-based virtual machine written in Go. You ask for it with `--bytecode`.

The 1.0 guarantee covers both: given the same program and inputs (with seeded `Rand` and a
virtual `Clock`), the evaluator and the VM produce byte-identical output. The `--bytecode`
flag itself is still **experimental** in the [1.x stability promise](/docs/reference/stability):
its spelling and fallback rules may change in a minor release.

## Why use it

The VM is much faster on compute-heavy code. Measured on 2026-12-04 with
`v1.0.0-rc.4`, best of three runs on a busy Mac Studio:

| Program | Evaluator | `--strict-bytecode` |
|---|---|---|
| `fib(30)`, naive recursion | 2.61 s | 0.15 s |
| 5-million-step tail-recursive loop | 4.46 s | 0.23 s |

Both engines printed the same results. Two known exceptions, from
[Known Limitations](/docs/reference/limitations): building lists with `::` is about 1.8×
slower on the VM, and `Map.insert`, `Set.insert` and `Array.set` copy the whole structure
(`O(n)`). Build large maps and arrays in bulk with `fromList`, `updateMany` or `accumulate`.

The VM also replaced the Go emitter (`ailang compile --emit-go`), which was removed in
#2389. Translating AILANG into Go source boxed every value, had no tail calls and gave
answers the other engines did not. Bytecode has none of those problems, and the test suite
checks the VM's output against the evaluator's.

## The three modes

| Command | Engine | When the VM cannot compile a function |
|---|---|---|
| `ailang run file.ail` | Evaluator | Not applicable. `--evaluator` asks for it by name |
| `ailang run --bytecode file.ail` | VM | That function runs on the evaluator through a bridge, and a warning names it on stderr |
| `ailang run --strict-bytecode file.ail` | VM only | The run fails before it starts, with [`BC001`](/docs/reference/errors/bc001) |

`--strict-bytecode` implies `--bytecode`. The same two flags work on `ailang test`, where
they apply to each test body. To find evaluator-only functions without running anything:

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
ailang run --caps IO fib.ail                      # evaluator
ailang run --caps IO --bytecode fib.ail           # VM, evaluator fallback allowed
ailang run --caps IO --strict-bytecode fib.ail    # VM only
```

All three print `832040`.

## When a function falls back

The VM compiles almost everything: 200 of the 227 runnable examples in the repository that
have a module line and a repeatable output run entirely on it. A function it cannot compile is marked *evaluator-only*. For example, a record
literal with 300 fields needs more than the 256 registers one instruction can address:

```text
$ ailang run --caps IO --bytecode wide.ail
⚠ bytecode: 1 evaluator-only function(s) reachable from main run on the evaluator via the bridge (--strict-bytecode rejects them as BC001):
    wide.wideRec at wide.ail:3: register allocator: contiguous block of 300 would exceed 256
300
```

Stdout is unchanged; only the warning on stderr tells you part of the program ran on the
evaluator. Under `--strict-bytecode` the same program fails with `BC001`. The
[`BC001` page](/docs/reference/errors/bc001) lists the reasons and their fixes.

Three things run only on the evaluator:

- **Runtime contracts.** `--verify-contracts` with `--bytecode` is refused with `CTR004`
  (exit 2). Drop one of the two flags. Static verification with `ailang check --verify` is
  not affected.
- **Tracing labelled values.** A traced program that uses labelled values such as
  `string<secret>` falls back to the evaluator. So does `--trace-tier deep`, because only
  the evaluator records every function call.
- **Files without a `module` line.** `--bytecode` runs them on the evaluator and says so;
  `--strict-bytecode` refuses them.

Error messages are the same on both engines. Where the evaluator gives no position, the VM adds
the function and line, and `--verbose` also names the instruction. A trace says which engine ran
in the `engine` and `engine_reason` fields of its `module_end` event.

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
