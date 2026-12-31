---
title: How AILANG Got Faster
description: The same programs on AILANG v1.0.0 to v1.10.0, why the bytecode VM replaced the first engine, and how other languages took the same step
reviewed: 2026-12-31
reviewBy: 2027-03-31
---

# How AILANG Got Faster

Up to v1.5.0, AILANG ran a program by walking its syntax tree. Since v1.6.0 it compiles the program to bytecode
first and runs that on a [virtual machine](/docs/guides/bytecode-vm). Since v1.9.0 it also turns the busiest functions
that only calculate into machine code. Small programs that calculate now run 36 to 56 times as fast as on v1.0.0.

## The same programs on each release

These are the released macOS programs, run on one Apple M4 Max on 31 December 2026. Each number is the fastest
of 16 runs, in milliseconds, and includes start-up and type checking. The releases took turns, and the machine was also
doing other work. Differences of a few milliseconds mean nothing.

| | Function calls | Number loop | Lists | Prints one word |
|---|---|---|---|---|
| v1.0.0 (9 December) | 619 | 1,072 | 954 | 18 |
| v1.5.0 (23 December), the last on the first engine | 355 | 655 | 263 | 21 |
| v1.6.1 (24 December), the VM is the default | 34 | 42 | 43 | 21 |
| v1.8.0 (28 December) | 28 | 38 | 38 | 14 |
| v1.9.0 (29 December), machine code for busy functions | 17 | 18 | 22 | 13 |
| **v1.10.0 (29 December)** | **17** | **19** | **21** | **14** |
| Python 3.14, the same programs | 31 | 36 | 32 | 17 |

- **Function calls:** `fib(27)`, naive recursion.
- **Number loop:** one million steps of `acc * 0.999 + 1.5`.
- **Lists:** `map`, `filter` and `foldl` over 5,000 numbers, 40 times.
- **Prints one word:** almost only start-up.

On these small programs AILANG v1.10.0 is 1.5 to 1.9 times as fast as Python. The Python versions are written as plain Python: loops
instead of recursion where AILANG loops by recursion. Python with NumPy is much faster on large arrays of numbers.

**Larger programs vary more.** We also keep [23 programs that calculate](https://github.com/sunholo-data/ailang/tree/dev/benchmarks/numeric),
each with a Python version. Compiling to machine code makes them about 4 times as fast on average, and v1.10.0 is then about 1.8 times
as fast as Python. The average hides a wide range: 8 of the 23 are still slower than Python.

These programs do nothing but calculate, so they show the largest gains. A program that mostly waits for files,
the network or an AI model takes about as long as before.

<details>
<summary>The three programs</summary>

```ailang
module calls
import std/io (println)

func fib(n: int) -> int { if n < 2 then n else fib(n - 1) + fib(n - 2) }

export func main() -> () ! {IO} { println(show(fib(27))) }
```

```ailang
module loop
import std/io (println)

func go(i: int, acc: float) -> float { if i == 0 then acc else go(i - 1, acc * 0.999 + 1.5) }

export func main() -> () ! {IO} { println(show(go(1000000, 0.0))) }
```

```ailang
module lists
import std/io (println)
import std/list (map, filter, foldl)

func up(i: int, acc: [int]) -> [int] { if i == 0 then acc else up(i - 1, i :: acc) }

func round(k: int, acc: int) -> int {
  if k == 0 then acc
  else round(k - 1, acc + foldl(\a x. a + x, 0, filter(\x. x % 3 == 0, map(\x. x * 2 + k, up(5000, [])))))
}

export func main() -> () ! {IO} { println(show(round(40, 0))) }
```

The same in Python:

```python
def fib(n): return n if n < 2 else fib(n - 1) + fib(n - 2)
print(fib(27))
```

```python
def go(i, acc):
    while i: i -= 1; acc = acc * 0.999 + 1.5
    return acc
print(go(1000000, 0.0))
```

```python
t = 0
for k in range(40, 0, -1):
    t += sum(filter(lambda x: x % 3 == 0, map(lambda x: x * 2 + k, list(range(1, 5001)))))
print(t)
```

</details>

## Why the first engine is going away

The first engine, the evaluator, still runs with `--evaluator`. That flag is deprecated, and a later release removes
the engine from the program. Speed is one reason. The other is that every feature and every safety rule had to be
right in two places. For a short time the VM let `std/zip` read files without the `FS` capability, which
the evaluator refused.

AILANG's own tests keep the evaluator. They run hundreds of programs on both engines and compare the output, the errors
and the effects. A second, simple implementation is a good way to find mistakes in the fast one.

## Other languages took the same step

| Language | What happened |
|---|---|
| Ruby | A bytecode VM, YARV, [replaced the first interpreter in Ruby 1.9](https://en.wikipedia.org/wiki/YARV). [Ruby 3.1 added YJIT](https://www.ruby-lang.org/en/news/2021/12/25/ruby-3-1-0-released/), which turns bytecode into machine code |
| Java | HotSpot interprets bytecode and [compiles only the methods that run often](https://developers.redhat.com/articles/2021/06/23/how-jit-compiler-boosts-java-performance-openjdk) |
| PHP | PHP 8 added a JIT. It sped up calculations a lot, but [WordPress only from 315 to 326 requests a second](https://wiki.php.net/rfc/jit) |
| JavaScript | V8 went the other way. It compiled straight to machine code, and [added a bytecode interpreter later](https://v8.dev/blog/launching-ignition-and-turbofan) to use less memory |
| WebAssembly | The standard has a [simple reference interpreter](https://github.com/WebAssembly/spec/tree/main/interpreter), made for clarity and not for speed |

## What comes next

Compiling the busiest functions to machine code is the step that Ruby, Java and PHP took too. AILANG does
[the same for functions that only calculate](/docs/guides/bytecode-vm#machine-code-for-busy-functions), by default since v1.9.0.
Functions that work with text, maps or files still run on the virtual machine.

For most programs start-up time matters more. A small program starts about as fast as a Python one, but a large package does not:
[AILANG Parse](https://www.sunholo.com/ailang-parse/), with about 145 modules, needs about half a second to read a small Word file. That is the other thing we work on.
