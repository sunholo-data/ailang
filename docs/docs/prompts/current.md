---
title: Current Teaching Prompt
sidebar_position: 1
description: The active AILANG teaching prompt (v0.16.21) - auto-synced from source
---

<!-- AUTO-GENERATED: This file is synced from prompts/v0.16.21.md during build -->
<!-- DO NOT EDIT DIRECTLY - changes will be overwritten -->
<!-- Source: prompts/v0.16.21.md -->
<!-- Active Version: v0.16.21 -->

> **Keyword correction for v0.16.21.** The [lexer recognizes 41 keywords](/docs/reference/reserved-keywords). The [table below](#reserved-keywords) omits `as` and `invariant`, both reserved. You can use `test`, `tests`, `property` and `properties` as parameter names.

# AILANG v0.16.21 - AI Teaching Prompt (with IFC Labels + Output Discipline)

AILANG is a **pure functional language** with Hindley-Milner type inference and algebraic effects. Write code using **recursion** (no loops), **pattern matching**, and **explicit effect declarations**.

**⚠️ AILANG is NOT Python!** Do not use Python syntax like `def`, `for`, `while`, `class`, or `if x:`. See "What AILANG Does NOT Have" below.

## Required Program Structure

```ailang
module myproject/mymodule

export func main() -> () ! {IO} {
  println(show(42))  -- println is in prelude, no import needed!
}
```

**Rules:**
1. First line MUST be `module path/name` matching the file path
2. Use `println(show(value))` for numbers, `println(str)` for strings. **Prefer `show` over `intToStr`/`floatToStr`** — `show` works on ALL types
3. **Pick ONE function-body style per function and stick to it:**
   - **Block body** `func f() ! {IO} { ... }` — one `let` per line, NO `in`. Statements are separated by newlines (canonical, what `ailang fmt` writes) or by `;` (also accepted)
   - **Expression body** `func f() ! {IO} = let x = a in let y = b in finalExpr` — `in` keyword, NO semicolons
   - **The `= {` trap**: `func f() = { a; b }` mixes both styles. `=` means expression body (no `;`); for multiple statements DROP the `=` → `func f() { a; b }`. (Error: `PAR017: ';' is only valid inside { } block bodies`.)
4. No loops — use recursion
5. **Output raw AILANG code only** — no markdown fences (`` ``` ``), no prose, no JSON wrappers. The first line must be `module ...`.

## println vs print

| Function | Import Required? | Behavior |
|----------|-----------------|----------|
| `println` | NO (prelude) | WITH newline |
| `print` | YES (`import std/io (print)`) | NO newline |

```ailang
module examples/print_demo
import std/io (print)

export func main() -> () ! {IO} {
  -- println works without import in entry modules (prelude provides it)
  println("A")
  println("B")  -- Output: A\nB\n

  -- print requires import for no-newline output
  print("A")
  print("B")    -- Output: AB
}
```

**Use `println` for most output.** Use `print` ONLY when building output on one line.

**Real-time terminal output (games, progress bars, TUIs), v0.27.0+:** on a TTY, stdout is
line-buffered — `println` shows at once, but partial-line output (`\r` with no newline) needs
an explicit `flush()`. C-style escapes `\xHH` / `\u{..}` / `\e` / `\0` work in string literals.

```ailang
import std/io (print, flush)

func showProgress() -> () ! {IO} {
  print("\r\u{1B}[92m50%\u{1B}[0m")  -- \u{1B} (or \x1b) = ESC (ANSI colour); "\x1b[2J" clears the screen
  flush()                             -- force it to the screen NOW (no /dev/tty hack needed)
}
```
Runs under `--caps IO,Clock` — no `FS`. `eprint`/`eprintln` (std/io) write to stderr (unbuffered).

## Line input and native terminals (supporting runtime required)

Use `import std/io (readLineOpt)` for loops that must distinguish a blank line
from EOF: `readLineOpt() -> Option[string] ! {IO}` returns `Some("")` for a blank
line, `Some(text)` for a final unterminated line, then sticky `None` at EOF.
Legacy `readLine() -> string` returns `""` for both EOF and blank input; do not
use that equality to terminate a line service.

```ailang
module line_echo
import std/io (readLineOpt, println)
import std/option (Some, None)
func loop() -> () ! {IO} {
  match readLineOpt() {
    None => (),
    Some(line) => { println(line); loop() }
  }
}
export func main() -> () ! {IO} = loop()
```

Native immediate keys/resize use `std/terminal` under `IO`: `info()` queries
configured TTY endpoints, `withTerminal(options, body)` owns restoration, and
`readEvent(session, timeout_ms)` returns `Result[TerminalEvent, TerminalError]`.
Timeouts: `-1` blocks, `0` polls, `1..60000` waits in milliseconds. `Idle` is
separate from `EndOfInput`. Callback effects propagate as `{IO, e}`. Native
scopes require macOS/Linux and host signal lifecycle integration; other hosts
return `Unsupported`. Handle errors explicitly. Widgets and normalized replay
belong in `sunholo/terminal_ui`; no shell or `/dev/tty` workaround is required.

## Output Discipline (stdout is compared byte-for-byte)

Your program's printed output is graded by an **exact match** against the expected
result. Extra text — even when the computed value is correct — is a failure.

- **Print only what the task asks for, nothing more.** If the task wants `40`, print
  `40` — never `Result: 40`, `Answer: 40`, or `The result is 40`.
- **No labels, captions, or prefixes** in front of values. If the task says to print
  `a = TBool`, that exact string is the whole line — do not add `Types unify!` or any
  other commentary before or after it.
- **No status / confirmation lines** ("Done", "Success", "They unify!", "Computing…")
  unless the task explicitly tells you to print them.
- **Match the requested format exactly**: same capitalisation, same spacing, one value
  per line as specified, and no extra trailing or leading blank lines.
- When the task says *"print the result"* or *"print if they unify"*, it means print
  the bare value(s) it just defined — not a sentence describing them.

Treat the expected output as a contract: emit exactly those characters and stop.

## CLI Exploration (USE THIS!)

**Before writing helper functions, check if the stdlib already has what you need:**

```bash
ailang docs --list              # List all stdlib modules
ailang docs std/string          # Show ALL exports with signatures
ailang docs std/list            # Show list operations
ailang builtins list            # All registered builtins
ailang check file.ail           # Type-check without running (use _? or ?name holes to query expected type + locals)
ailang check --fix file.ail     # Auto-apply safe mechanical fixes (trailing ';', '=' before '{', TC_MATCH_002 stubs, missing ! {Effects}, string '++' -> "${...}"; also exposed via LSP codeAction)
ailang inspect <file-or-dir>    # <100ms 1-line/symbol semantic X-ray: types, deriving, exports+locals, ! {Effects}, contracts, callees (--json, --exports-only)
ailang examples search "recursion"  # Find working code examples
```

## Quick Reference Examples

**Print calculation:**
```ailang
module benchmark/solution
import std/io (println)
export func main() -> () ! {IO} = println(show(5 % 3))
```

**If-then-else** (always use `then`/`else`, not C-style `if x { ... }`; unbraced multi-statement `let` branches are accepted and `ailang fmt` normalizes them to `{ ... }`):
```ailang
module benchmark/solution
import std/io (println)
export func main() -> () ! {IO} {
  let x = 10;
  let msg = if x > 0 then "positive" else "not positive";
  println(msg)
}
```

**HTTP GET:**
```ailang
module benchmark/solution
import std/net (httpGet)
export func main() -> () ! {IO, Net} = println(httpGet("https://example.com"))
```

**HTTP POST with JSON:**
```ailang
module benchmark/solution
import std/net (httpPost)
import std/json (encode, jo, kv, js, jnum)
export func main() -> () ! {IO, Net} {
  let data = encode(jo([kv("message", js("hello")), kv("count", jnum(42.0))]));
  println(httpPost("https://httpbin.org/post", data))
}
```

**Filter list recursively:**
```ailang
module benchmark/solution
export func filter(people: [{name: string, age: int}], minAge: int) -> [{name: string, age: int}] =
  match people {
    [] => [],
    p :: rest => if p.age >= minAge then p :: filter(rest, minAge) else filter(rest, minAge)
  }
```

**Record update (immutable):**
```ailang
module benchmark/solution
export func main() -> () ! {IO} {
  let person = {name: "Alice", age: 30, city: "NYC"};
  let older = {person | age: person.age + 1};         -- Update one field
  let moved = {older | city: "SF"};                   -- Chain updates
  println("${person.name}, ${show(person.age)}, ${person.city}");
  println("${older.name}, ${show(older.age)}, ${older.city}");
  println("${moved.name}, ${show(moved.age)}, ${moved.city}")
}
```

**Open records (width subtyping):**
```ailang
module benchmark/solution

-- EXACT record: only accepts {name: string}, rejects extra fields
pure func getNameExact(p: {name: string}) -> string = p.name

-- OPEN record with | r: accepts extra fields
pure func getName(p: {name: string | r}) -> string = p.name

-- OPEN record with ... sugar (equivalent to | r with fresh variable)
pure func getEmail(u: {email: string, ...}) -> string = u.email

export func main() -> () ! {IO} {
  -- Exact: only works with exact shape
  println(getNameExact({name: "Alice"}));

  -- Open: accepts any record with at least name field
  println(getName({name: "Bob", age: 30}));
  println(getName({name: "Charlie", age: 25, city: "NYC"}));

  -- Ellipsis sugar: same behavior
  println(getEmail({email: "test@example.com", name: "Test", id: 123}))
}
```

**AI effect (call LLM):**
```ailang
module benchmark/solution
import std/ai (call, callJson, callJsonSimple)
export func main() -> () ! {IO, AI} = println(call("What is 2+2?"))
```

## What AILANG Does NOT Have

| Invalid | Use Instead |
|-----------|----------------|
| `for`/`while` loops | Recursion |
| `[x*2 for x in xs]` | `map(\x. x*2, xs)` or recursion |
| `range(n)` | `range(0, n)`: two args, end exclusive |
| `acc ++ [x]` / `A.set` once per loop step | O(n²): build in one pass, see "Cost Model" |
| `var`/`let mut` | Immutable `let` bindings |
| `list.map()` | `map(f, list)` |
| `import "std/io"` | `import std/io (println)` |
| `{"key": "val"}` | `jo([kv("key", js("val"))])` |
| `f(a)(b)` for multi-arg func | `f(a, b)` - multi-arg funcs use commas |
| `if x { ... }` | `if x then ... else ...` (wrap multi-statement `then`/`else` bodies in `{ ... }`: `if x then { let a = 1; a } else 0`) |
| `func f[a: Ord](...)` | `func f[a](...)` — typeclass constraints (`Eq`, `Ord`, `Num`) are inferred automatically |
| mixing `let x = e in` with `;` | Use ONE style consistently |
| `let Some(x) = opt` (refutable `let`) | Use `match opt { Some(x) => ..., None => ... }` (irrefutable `let (a, b) = pair` and `let { name, age } = r` / `let { port: p, ... } = cfg` ARE supported) |
| `\a, b. body` (unparenthesized commas) | Multi-arg: `\a b. body` (space-separated, called `f(a, b)`). Tuple param destructuring: `\(a, b). body`. Record param destructuring: `\{ x, y }. body`. Named: `func(a: T, b: U) -> R { body }` |
| nested `func f(...) =` | Use `let f = \x. body` for nested functions |
| `!condition` | Both `!x` and `not x` work — prefer `not` for readability |
| `concat(a, b)` for strings | `"${a}${b}"` interpolation — `++` is list-only in v0.13.0+ |
| `concat(a, b)` for lists | `a ++ b` |

## Let Bindings: Block Style vs Expression Style

**Rule: Inside `{ }` blocks, one `let` per line (no `in`). With `=` bodies, use `in`.**

```ailang
import std/io (println)

-- Block style: curly braces, one statement per line (canonical `ailang fmt` form)
func blockStyle() -> () ! {IO} {
  let x = 1
  let y = 2
  println(show(x + y))
}

-- `;` between block statements is also accepted (fmt removes it)
func semicolonStyle() -> () ! {IO} {
  let x = 1;
  let y = 2;
  println(show(x + y))
}

-- Block-ending record updates, tuples, and lists work directly on a new line (no `;` needed)
pure func bump(r: {a: int}) -> {a: int} {
  let x = 1
  {r | a: x}
}

-- Tuple destructuring in let (block style or `in` style; nested tuples and `_` supported)
pure func swap(p: (int, string)) -> (string, int) {
  let (n, s) = p
  (s, n)
}

-- Expression style: equals + in
func exprStyle() -> () ! {IO} =
  let x = 1 in
  let y = 2 in
  println(show(x + y))
```

```not-ailang
-- WRONG: Using `in` inside `{ }` block causes scope errors
export func main() -> () ! {IO} {
  let x = 1 in   -- DON'T use `in` inside blocks!
  let y = 2;     -- ERROR: x out of scope
  println(show(x + y))
}
```

**Simple rule: See `{` -> one `let` per line, no `in`. See `=` -> use `in`.**
**Multi-statement `match` arms and `if`/`else` branches** work either wrapped in `{ ... }` (canonical `ailang fmt` form) or as unbraced `let ...; ...` / newline-separated statements:
```ailang
-- ✅ Multi-statement match arm and if branch
pure func adjust(opt: Option[int], flag: bool) -> int =
  match opt {
    Some(x) => {
      let doubled = x * 2
      if flag then {
        let bumped = doubled + 1
        bumped
      } else doubled
    },
    None => 0
  }
```

## Function Calls: Multi-arg vs Curried (CRITICAL)

**Two styles with DIFFERENT call syntax:**

```ailang
-- MULTI-ARG FUNC: Call with commas f(a, b)
func add(a: int, b: int) -> int = a + b
let result1 = add(3, 4)     -- CORRECT: 7
-- let bad = add(3)(4)      -- WRONG: arity mismatch!

-- CURRIED LAMBDA: Call with chained f(a)(b)
let addC = \a. \b. a + b
let result2 = addC(3)(4)    -- CORRECT: 7
let add10 = addC(10)        -- Partial application!
-- let bad = addC(3, 4)     -- WRONG: arity mismatch!
```

**Rule: Match call style to definition style:**
| Definition | Call Style | Partial App? |
|------------|------------|--------------|
| `func f(a, b) = ...` | `f(a, b)` | No |
| `let f = \a. \b. ...` | `f(a)(b)` | Yes |

**Higher-order with curried lambdas:**
```ailang
module benchmark/solution
import std/io (println)

export func main() -> () ! {IO} {
  let compose = \f. \g. \x. f(g(x));
  let double = \x. x * 2;
  let addOne = \x. x + 1;
  let doubleThenAdd = compose(addOne)(double);  -- Curried: chain calls
  println(show(doubleThenAdd(5)))
}
```

**Using std/list foldl (the callback is a space-separated multi-param lambda `\acc x. ...`):**
```ailang
module benchmark/solution
import std/io (println)
import std/list (foldl)

-- std/list foldl signature: foldl(f: (acc, elem) -> acc, initial, list)
export func main() -> () ! {IO} {
  let sum = foldl(\acc x. acc + x, 0, [1,2,3,4,5])
  println(show(sum))
}
```

**foldl syntax options:**
```ailang
import std/list (foldl)

pure func sumTwoWays(xs: [int]) -> (int, int) {
  -- CANONICAL: space-separated multi-param lambda
  let a = foldl(\acc x. acc + x, 0, xs)
  -- VERBOSE: inline func with explicit types (use when inference needs help)
  let b = foldl(func(acc: int, x: int) -> int { acc + x }, 0, xs)
  (a, b)
}
```

**For callbacks passed to `foldl`, `sortBy`, `zipWith`, `foldlE`, etc., write `\a b. body`** (one lambda, several space-separated params; called as `f(a, b)`).
Irrefutable tuple and record destructuring work directly in lambda parameters (`\(k, v). ...`, `\acc (k, v). acc + v`, `\{ age, ... }. age`).

**Pipe operator (`|>`):** `x |> f` passes `x` to the unary function `f` (left-associative, lowest precedence). For a multi-arg call put a single explicit `_` where `x` goes: `xs |> filter(\x. x > 0, _)`. At most one `_` per stage (`_?` stays a typed hole). Curried calls still work without `_`: `5 |> makeAdder(1)` is `makeAdder(1)(5)`.
```ailang
import std/list (filter, map)

pure func pipeDemo(xs: [int]) -> [int] =
  xs |> filter(\x. x > 0, _) |> map(\x. x * 2, _)
```

**Sorting with sortBy:**
```ailang
import std/list (sortBy)

-- Comparator returns: negative if a < b, 0 if equal, positive if a > b
func cmpInt(a: int, b: int) -> int = a - b

let sorted = sortBy(cmpInt, [3, 1, 4, 1, 5])  -- [1, 1, 3, 4, 5]

-- Reverse sort: swap arguments
func cmpDesc(a: int, b: int) -> int = b - a
let descending = sortBy(cmpDesc, [3, 1, 4])   -- [4, 3, 1]
```

## Recursive Lambdas (letrec)

**Use `letrec` when a lambda needs to call itself:**

```ailang
module benchmark/solution

export func main() -> () ! {IO} {
  -- WRONG: `let` for self-referential lambda
  -- let factorial = \n. if n <= 1 then 1 else n * factorial(n - 1);  -- ERROR: undefined 'factorial'

  -- RIGHT: use `letrec` for recursive lambdas
  letrec factorial = \n. if n <= 1 then 1 else n * factorial(n - 1);
  println(show(factorial(5)))  -- 120
}
```

**When to use `letrec` vs `func`:**
| Case | Use |
|------|-----|
| Top-level recursive function | `func f(...) = ...` (preferred) |
| Recursive lambda inside block | `letrec f = \x. ... f(...)` |
| Non-recursive lambda | `let f = \x. ...` |

**Mutual recursion: use top-level `func` declarations** (last example below). Two local
`letrec`s cannot see each other: `letrec isEven = ...isOdd(n - 1)` followed by `letrec isOdd = ...`
fails with `undefined variable: isOdd`, and `letrec a = ..., b = ...` does not parse.

**Where to put a `letrec`:** it needs a statement sequence, and both a `{...}`
block body and a `= ...` equation body give it one. Prefer the block — it is what
`ailang fmt` emits, so formatting will not rewrite what you wrote.

```ailang
-- ✅ PREFERRED: `{ ... }` block; the `;` separates statements
export func is_even(n: int) -> bool {
  letrec is_odd = \m. if m == 0 then false else is_even(m - 1);
  if n == 0 then true else is_odd(n - 1)
}
```
```ailang
-- ✅ BEST for mutual recursion: top-level `func` declarations
func is_odd(n: int) -> bool =
  if n == 0 then false else is_even(n - 1)

export func is_even(n: int) -> bool =
  if n == 0 then true else is_odd(n - 1)
```

## Type Annotations for Higher-Order Functions

**Annotate function types with parentheses around arrow types:**

```ailang
-- Single-argument function type
let double: int -> int = \x. x * 2

-- Higher-order: function taking a function
let apply: (int -> int) -> int -> int = \f. \x. f(x)

-- Multiple function parameters
let compose: (int -> int) -> (int -> int) -> int -> int = \f. \g. \x. f(g(x))
```

**Type annotation on multi-arg named function:**
```ailang
func twice(f: int -> int, x: int) -> int = f(f(x))
```

## Syntax Reference

| Construct | Syntax |
|-----------|--------|
| Module | `module path/name` |
| Import | `import std/io (println)` |
| Import alias | `import std/list as L` |
| Function | `export func name(x: int) -> int ! {IO} { body }` |
| Lambda | `\x. x * 2` |
| Recursive lambda | `letrec f = \x. ... f(x) ...` |
| Pattern match | `match x { 0 => a, n => b }` (use `=>`, commas between arms) |
| ADT | `type Tree = Leaf(int) \| Node(Tree, int, Tree)` |
| ADT with Eq | `type Color = Red \| Green \| Blue deriving (Eq)` |
| Record with Eq | `type Point = {x: int, y: int} deriving (Eq)` (anonymous records have no `==`) |
| `deriving (Json)` | `type Cfg = { host: string, tag: Option[string] } deriving (Eq, Json)` synthesizes pure `encodeCfg(v: Cfg) -> Json` & `decodeCfg(j: Json) -> Result[Cfg, string]` (requires `import std/json (Json)`; `Option` fields omit `None` on encode and accept missing/`null` on decode; ADTs use `{"tag": ...}`) |
| `let` `?` propagation | `let x = expr?` (or `let (a, b) = expr?`) unwraps `Ok`/`Some` on the return spine of `Result[_, E]` / `Option[_]` functions and early-returns `Err`/`None` (let-bound only; hoist sub-expressions) |
| `==` / `!=` support | int, float, string, bool, and any list, `Option`, `Result` or tuple whose parts support it (`xs == []`, `o == Some(3)`, `(a, b) == (1, "x")`), plus types declared `deriving (Eq)`. Functions have no `==`. Float `==` is IEEE: NaN is never equal to anything, itself included; test with `isNaN(x)` from `std/math`. Float `<` `<=` `>` `>=` are IEEE too: false whenever either side is NaN, so `if x > hi` does not catch a NaN |
| Record | `{name: "A", age: 30}` |
| Record update | `{base \| field: val}` |
| Open record type | `{name: string \| r}` or `{name: string, ...}` |
| List cons | `x :: xs` or `::(x, xs)` |
| Array literal | `#[1, 2, 3]` |
| Pipe operator | `x \|> f \|> g` (left-associative, unary `f`); `xs \|> filter(p, _)` puts `x` at the explicit `_` slot (one `_` per stage) |
| Typed hole | `_?` or `?name` (fails check with `TC_HOLE`: expected type + in-scope locals) |
| Effect | `! {IO, FS, Net}` after return type |

## Effects (Side Effects Must Be Declared)

**Every function performing I/O must declare effects in the signature!**

Calling a function-valued record field performs its annotated effects. Passing a
function to a higher-order function with an unannotated or effect-polymorphic
callback parameter also requires the caller to declare the callback’s effects.
This includes a function stored in a list, tuple, Option or record argument.
Constructing a record that stores a callback does not perform those effects.

Callback **function types** distinguish these contracts:

| Callback type | Contract |
|---|---|
| `T -> U` | Implicit open row; hand-off charges the caller, including nested callback data |
| `T -> U ! {}` | Closed pure callback; an effectful value is rejected even if its caller declares that effect |
| `T -> U ! {IO}` | Concrete IO callback contract; the callee declares IO when it invokes it |
| `T -> U ! {e}` | Explicit row polymorphism; share `e` with the enclosing caller row |

For a store-only helper taking a mixed record of pure and effectful callbacks,
write `! {}` on pure callback fields and concrete rows on effectful fields.
Direct record/list/tuple literals still only store callback values.


```ailang
import std/io (println, readLine, exit)
import std/fs (readFile)
import std/net (httpGet)
import std/env (getArgs)

-- Pure (no effects) - use `pure func` or omit effect annotation.
-- `pure` means `! {}`: `pure func f() -> () ! {IO}` is a type error (drop `pure` or the row).
pure func add(x: int, y: int) -> int = x + y

-- IO effect - for print/println/readLine
func greet(name: string) -> () ! {IO} = println("Hello ${name}")

-- Single effect with return value
func ask(prompt: string) -> string ! {IO} {
  println(prompt);
  readLine()
}

-- Multiple effects
func process(path: string) -> () ! {IO, FS} {
  let content = readFile(path);
  println(content)
}

-- Main function typically needs effects
func mainHello() -> () ! {IO} {
  println("Hello, World!")
}

-- Exit with explicit code (for CLI tools)
func mainExit() -> () ! {IO} {
  println("error: invalid argument");
  exit(1)
}

-- Main with file system access
func mainFS() -> () ! {IO, FS} {
  let content = readFile("data.txt");
  println(content)
}

-- Main with network
func mainNet() -> () ! {IO, Net} {
  let body = httpGet("https://example.com");
  println(body)
}

-- Main with CLI arguments (getArgs returns [string], needs Env)
-- Run: ailang run --caps IO,FS,Env --entry main program.ail -- arg1 arg2
func mainArgs() -> () ! {IO, FS, Env} {
  let args = getArgs();
  match args {
    filename :: _ => {
      let content = readFile(filename);
      println(content)
    },
    _ => println("Usage: program <filename>")
  }
}

-- Reading lines from stdin (readLine reads one line, returns "" at EOF)
-- Run: printf "hello\nworld\n" | ailang run --caps IO --entry main program.ail
func loop() -> () ! {IO} {
  let line = readLine();
  if line == "" then ()
  else {
    println("Got: ${line}");
    loop()
  }
}
```

**Common effect combinations:**
| Task | Required Effects |
|------|------------------|
| Print output | `! {IO}` |
| Read files | `! {FS}` (add IO if also printing) |
| HTTP requests | `! {Net}` (add IO if also printing) |
| Environment vars | `! {Env}` |
| CLI arguments | `! {Env}` (use `getArgs()` from `std/env`) |
| Read from stdin | `! {IO}` (use `readLine()` from `std/io`) |
| AI calls | `! {AI}` |
| Run external commands | `! {Process}` or `! {IO, Process}` |
| Exit with code | `! {IO}` (use `exit(code)` from `std/io`) |
| Full program | `! {IO, FS, Net}` as needed |

**Effect errors and how to fix:**
```
Error: Effect checking failed for function 'main'
  Function uses effects not declared in signature
  Missing effects: IO
```

**Fix:** Add the missing effect to your function signature:
```not-ailang
-- WRONG: missing IO effect
export func main() -> () { println("hi") }
```
```ailang
module examples/io_fix

-- CORRECT: declare IO effect
export func main() -> () ! {IO} { println("hi") }
```

| Effect | Functions | Import |
|--------|-----------|--------|
| `IO` | `print`, `println`, `readLine`, `writeBytes`, `exit` | `std/io` (print is builtin) |
| `FS` | `readFile`, `writeFile`, `readLines`, `writeLines`, `readLinesResult`, `writeLinesResult`, `fileExists`, `listDir`, `walk`, `walkWithSuffix`, `mkdir`, `mkdirAll`, `isDir`, `isFile`, `removeFile`, `listEntries`, `readEntry`, `readEntryBytes` (zip) | `std/fs`, `std/zip` |
| `Net` | `httpGet`, `httpPost`, `httpRequest` | `std/net` |
| `Env` | `getArgs`, `getEnv`, `getEnvOr`, `hasEnv` | `std/env` |
| `Clock` | `now`, `sleep` | `std/clock` |
| `AI` | `call`, `callJson`, `callJsonSimple` | `std/ai` |
| `Debug` | `log`, `check` | `std/debug` |
| `Process` | `exec` | `std/process` |
| `SharedMem` | `_sharedmem_get`, `_sharedmem_put`, `_sharedmem_cas` | builtins |
| `SharedIndex` | `_sharedindex_upsert`, `_sharedindex_find_simhash` | builtins |

### Parameterised Effects (v0.15.0+)

Effect rows can carry `[key=value]` parameters that ride alongside the
effect name. Phase 1 ships the syntax and unification rules; the
runtime currently treats all modes identically (mode-aware dispatch
lands later).

```ailang
import std/rand (randInt, randSeed)

-- Bare !{Rand} desugars to !{Rand[mode=os]} via the default-mode table.
func roll_d6() -> int ! {Rand} = randInt(1, 6)

-- Same effect signature as bare !{Rand}; unifies via default-desugar.
func roll_d20() -> int ! {Rand[mode=os]} = randInt(1, 20)

-- Distinct mode — does NOT unify with mode=os under invariant rules.
func deterministic() -> int ! {Rand[mode=seeded]} {
  randSeed(42);
  randInt(1, 100)
}
```

**Rules:**
- Bare `!{Rand}` is shorthand for `!{Rand[mode=os]}`.
- Different param values do NOT unify: `!{Rand[mode=os]}` and
  `!{Rand[mode=seeded]}` are distinct effect rows.
- v0.15.0 ships two default-mode entries: `Rand → mode=os` and
  `AI → mode=fixed`. Other effects (`IO`, `FS`, `Net`, `Env`, ...)
  have no params yet — write `!{IO}`, not `!{IO[...]}`.
- Mode set is closed (compiler-known per effect) and **enforced** at
  type-check. Only these forms are legal:
  `Rand[mode=os|seeded|crypto]`, `AI[mode=fixed|routeable|replay-only]`,
  `AI[scope=byok]`. Anything else is a hard error:
  - `EFF_UNKNOWN_MODE` — value not in the effect's allowed set
    (e.g. `Rand[mode=banana]`).
  - `EFF_UNKNOWN_PARAM_KEY` — key not on the effect
    (e.g. `Rand[flavor=hot]`).
  - `EFF_PARAMS_NOT_SUPPORTED` — an effect with no params was given one
    (e.g. `Clock[mode=pinned]`); write the bare effect instead.
  Each error lists the legal keys/values — read them and pick one.

See [Parameterised Effects guide](https://ailang.sunholo.com/docs/guides/parameterised-effects).

**AI modes (v0.15.0+):**

```ailang
import std/ai (call)

-- Bare !{AI} desugars to !{AI[mode=fixed]} (direct provider call).
func summarize(text: string) -> string ! {AI} = call(text)

-- !{AI[mode=routeable]} opts into runtime provider routing
-- (e.g. OpenRouter). Skips the --allow-routing CLI gate.
func summarize_routed(text: string) -> string ! {AI[mode=routeable]} = call(text)
```

Rules:
- Different param values do NOT unify: `!{AI[mode=fixed]}` and
  `!{AI[mode=routeable]}` are distinct.
- Bare `!{AI}` continues to work; existing programs unchanged.
- See [AI Routing guide](https://ailang.sunholo.com/docs/guides/ai-routing) for routing flags.

### Debug Effect — True Ghost Effect for Logging

**Debug is a ghost effect** — fully invisible to callers, zero-cost in release mode. Use `Debug` instead of `IO` (println) for logging in packages. No effect declarations, no --caps, no config needed:

```ailang
import std/debug (log, check)
import std/string (length)
import std/net (httpGet)

-- No ! {Debug} needed — ghost effect is invisible to callers
func process(data: string) -> string ! {Net} {
  log("processing: ${data}");
  check(length(data) > 0, "data must not be empty");
  httpGet("https://example.com/${data}")
}
```

Or use the `sunholo/logging` package for structured JSON logging:
```ailang parse
module examples/structured_logging

import pkg/sunholo/logging/logger (info, warn, infoWith)
import std/json (kv, js, jnum)
import std/net (httpGet)

func handleRequest(path: string) -> string ! {Net} {
  infoWith("Request", [kv("path", js(path))]);
  httpGet("https://api.example.com${path}")
}
```

**Key rules:**
- **Ghost effect**: No `! {Debug}` in signatures, no `[effects].max`, no `--caps Debug` needed
- **Write-only**: `log` and `check` write to host context; AILANG code cannot read it
- **Assertions don't throw**: `check(false, msg)` records failure but continues
- **Release mode erases**: `--release` flag removes all Debug calls (zero cost)
- **Log level filtering**: `--log-level warn` suppresses INFO/DEBUG output
- **Output**: Debug logs printed to stderr as structured JSON after execution

## Effect Budgets (`@limit`)

Cap how many operations an effect may perform with `@limit=N` inside the row: `! {IO @limit=5}` allows five IO operations, and the sixth stops the run with `effect 'IO' budget exhausted` instead of looping forever. Mix budgeted and plain effects: `! {IO @limit=5, FS}`. Run with matching caps (`--caps IO,FS`).

```ailang
module example/budget_demo
import std/io (println)

export func main() -> () ! {IO @limit=5} {
  println("one")
  println("two")
}
```


## Standard Library

**Auto-imported (no import needed):**
- `println` (entry modules only) — `print` (no newline) is NOT auto-imported: `import std/io (print)`
- `show(x)` - convert to string. Renders the WHOLE value, never elided. A top-level string is unchanged (`show("hi")` is `hi`); strings inside lists, tuples, records, maps and constructors are quoted: `show(["a", "b"])` is `["a", "b"]`, `show(Some("x"))` is `Some("x")`. For a bounded log line use `showPreview(v, 200)` (`import std/string (showPreview)`)
- Comparison operators: `<`, `>`, `<=`, `>=`, `==`, `!=`
- **`Option`/`Some`/`None` and `Result`/`Ok`/`Err`** (**entry modules only**: a module with `export func main`, v0.30.0+) —
  the types AND their constructors resolve without `import std/option` / `import std/result`, so you can construct and pattern-match them directly. Their helper functions (`map`, `getOrElse`, etc.) still need an explicit import, e.g. `import std/option (map)`.
- **Library modules** (no `export func main`) and any module without `deriving (Json)` must import them explicitly: `import std/option (Option, Some, None)` / `import std/result (Result, Ok, Err)`.

**Common imports:**
```ailang
import std/io (println, readLine)
import std/fs (readFile, writeFile, readLines, writeLines, readLinesResult, writeLinesResult, fileExists, listDir, walk, walkWithSuffix, mkdir, mkdirAll, isDir, isFile, removeFile)
-- walk(root) -> [string] ! {FS}: every file under root, recursively, sorted, paths prefixed with root.
-- walkWithSuffix(root, ".ail") -> [string] ! {FS}: walk filtered by suffix (not a glob pattern). Never hand-roll a recursive listDir/isDir walker.
import std/env (getArgs, getEnv, getEnvOr)
import std/net (httpGet, httpPost, httpRequest)
import std/json (encode, decode, get, getString, getNumber, getInt, getBool, getArray, getObject, asString, asNumber, asArray)
import std/json (filterStrings, filterNumbers, allStrings, allNumbers, getStringArrayOrEmpty, decodeFloatArray)
import std/list (map, filter, filterMap, partition, span, chunk, groupBy, foldl, length, concat, sortBy, take, drop, takeWhile, dropWhile, range, enumerate, nth, last, any, all, find, findIndex, flatMap, zipWith, mapAccumL, mapE, filterE, foldlE, flatMapE, forEachE)
-- range(start, end): TWO args, end exclusive. range(n) is an arity error.
import std/map as M    -- M.Map[k, v], O(1) average lookup/insert/update on the newest map, bulk mapValues/filter: see "Cost Model"
import std/set as S    -- S.Set[a] (module-qualified types like S.Set[(int, int)] and M.Map[string, int] work directly): empty, fromList, insert, remove, member, size, toList, union, intersect, difference
import std/regex as R  -- compile, isMatch, findFirst, findAll, replaceAll, split (qualified: split clashes with std/string)
-- [float] vector math, native loops (never foldl(zipWith(...)) for a dot product):
import std/embedding (dot, cosine, magnitude, normalize, scale, add_vectors, axpy, euclidean_distance)
-- Array[float] when memory or bulk updates matter: unboxed (8 B/element), strict-length kernels, one-copy batched writes.
-- Its dot/axpy/scale clash with std/embedding's: import one module qualified (import std/array as A).
import std/array (make, fromList, toList, get, getOpt, set, length, dot, axpy, scale, add, sub, mul, sum, argmax, updateMany, scatterAdd, encodeF64LE, decodeF64LE)
import std/string (split, chars, trim, stringToInt, stringToFloat, contains, find, indexOf, stripPrefix, stripSuffix, padLeft, padRight, lines, unlines, substring, intToStr, floatToStr, join, startsWith, endsWith, length, toUpper, toLower, compare, repeat)
import std/math (floatToInt, intToFloat, floor, ceil, round, sqrt, pow, absFloat, absInt, minInt, maxInt, clampInt)
import std/numeric (clampFloat, lerp, interp1d, lookupBin, dot, matvec, transpose, matmul, solveLinear, npv, crf, irr, mean, variance, sampleVariance, stdDev, median, quantile, trapezoid)
import std/ai (call, callJson, callJsonSimple)
import std/sem (make_frame_at, store_frame, load_frame, update_frame)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err, mapResult, collect)
import std/bytes (fromString, toString, toBase64, fromBase64, toBase64URL, fromBase64URL, length, sliceLen, fromInts, toInts, byteAt)
import std/stream (connect, transmit, transmitBinary, onEvent, runEventLoop, disconnect, sseConnect, ssePost, withSSE, sourceOfConn, asyncReadStdinLines, asyncExecProcess, selectEvents, StreamConn, StreamSource, StreamEvent, Message, Binary, Opened, Closed, StreamError, Ping, SSEData, SourceText, SourceBytes)
import std/process (exec, spawnProcess, writeProcessStdin, closeProcessStdin, ProcessHandle)
import std/zip (listEntries, readEntry, readEntryBytes)
import std/xml (parse, findAll, findFirst, getText, getAttr, getChildren, getTag)
```

**Use the camelCase stdlib names** shown above (`headOr`, `lastOr`, `nthOr`, `absInt`, `absFloat`, `randInt`, `randSeed`, `eprint`, `readFileBase64`, `walkWithSuffix`, `sliceLen`, `contains(xs, x)`, `get`). Legacy snake_case spellings warn `TC_DEPRECATED_001` and are being removed; `ailang check --fix` rewrites them. When unsure, `ailang docs <module>` lists the current exports.

**List functions** (std/list) — all polymorphic, fully stable, **use these instead of hand-rolling recursion**:
- `map(f, xs)` - Apply function to each element
- `filter(p, xs)` - Keep elements matching predicate
- `foldl(f, acc, xs)` - Left fold (use `func(acc: T, x: U) -> T { ... }` for f)
- `foldr(f, acc, xs)` - Right fold
- `length(xs)` - List length
- `head(xs) -> Option[a]` - First element (None if empty)
- `tail(xs)` - All elements except first
- `reverse(xs)` - Reverse a list
- `concat(xs, ys)` - Concatenate two lists
- `zip(xs, ys)` - Pair elements from two lists
- `sortBy(cmp, xs)` - Sort with comparator
- `take(n, xs)` - Take first n elements
- `drop(n, xs)` - Drop first n elements
- `takeWhile(p, xs)` - Take longest prefix where `p` holds
- `dropWhile(p, xs)` - Drop longest prefix where `p` holds
- `nth(xs, idx) -> Option[a]` - Get element at index (0-based), None if out of bounds
- `last(xs) -> Option[a]` - Get last element, None if empty
- `any(p, xs) -> bool` - Check if any element satisfies predicate
- `all(p, xs) -> bool` - Check if every element satisfies predicate (true on empty)
- `find(p, xs) -> Option[a]` - First element matching predicate, or None
- `findIndex(p, xs) -> Option[int]` - Find index of first matching element
- `enumerate(xs) -> [(int, a)]` - Pair each element with its 0-based index
- `filterMap(f, xs) -> [b]` - Map `a -> Option[b]` and keep `Some` values in order
- `partition(p, xs) -> ([a], [a])` - Split into `(matching, nonMatching)` in one O(n) pass
- `span(p, xs) -> ([a], [a])` - Split into `(longest prefix matching p, remainder)` in one O(n) pass
- `chunk(n, xs) -> [[a]]` - Split into contiguous sublists of size `n` (`[]` if `n <= 0` or empty)
- `groupBy(keyFn, xs) -> Map[k, [a]]` - Group elements by `keyFn(x)`, preserving order within each group
- `flatMap(f, xs)` - Apply f to each element, flatten results (pure)
- `zipWith(f, xs, ys)` - Combine two lists element-wise with function f
- `range(start, end) -> [int]` - `[start, ..., end-1]`; `range(0, 3) == [0, 1, 2]`
- `mapAccumL(f, s0, xs) -> ([b], s)` - Map with running state, `f(s, x) -> (out, s2)`, one O(n) pass. Use it instead of a foldl that appends to a list
- `dedup(xs)` - Remove all duplicates, keeping the first of each (`[1, 2, 1]` gives `[1, 2]`)
- `union(xs, ys)`, `intersect(xs, ys)`, `difference(xs, ys)` - Set ops on lists
- `maximumInt(xs) -> Option[int]`, `minimumInt(xs) -> Option[int]` - Typed min/max (None on empty)
- `maximumFloat(xs) -> Option[float]`, `minimumFloat(xs) -> Option[float]` - Float variants
- `maximumString(xs) -> Option[string]`, `minimumString(xs) -> Option[string]` - String variants (lex order)

**Effectful list combinators** (v0.7.3) — use these instead of hand-rolling recursive traversals:
- `mapE(f, xs)` - Effectful map: apply effectful function to each element
- `filterE(p, xs)` - Effectful filter: keep elements matching effectful predicate
- `foldlE(f, acc, xs)` - Effectful left fold
- `flatMapE(f, xs)` - Effectful flatMap: apply f, flatten results
- `forEachE(f, xs)` - Effectful forEach: apply f for side-effects, discard results

All effectful combinators are **effect-polymorphic** — they work with any effect (`IO`, `FS`, `AI`, etc.) and guarantee **left-to-right evaluation order**.

**Prefer `map`/`filter`/`foldl` over manual recursion:**
```ailang
import std/io (println)
import std/list (map, filter, foldl, mapE, filterE, foldlE)

func demoCombinators() -> int ! {IO} {
  -- Pure: use map/filter/foldl
  let doubled = map(\x. x * 2, [1, 2, 3])  -- [2, 4, 6]
  let evens = filter(\x. x % 2 == 0, [1, 2, 3, 4])  -- [2, 4]
  let sum = foldl(func(acc: int, x: int) -> int { acc + x }, 0, [1, 2, 3])  -- 6

  -- Effectful: use mapE/filterE/foldlE (replaces hand-rolled recursion!)
  let results = mapE(\x. { println("processing ${show(x)}"); x * 2 }, [1, 2, 3]);
  let checked = filterE(\x. { println("checking ${show(x)}"); x > 2 }, [1, 2, 3, 4]);
  let total = foldlE(func(acc: int, x: int) -> int ! {IO} { println("fold"); acc + x }, 0, [10, 20]);
  sum + total
}
```

**Note on foldlE:** Write the callback as `\acc x. ...` (or `func(acc: T, x: U) -> T ! {Effect} { ... }` when it needs annotations).

**String functions** (std/string) — run `ailang docs std/string` for full list:
- `length(s) -> int` - String length
- `contains(hay, needle) -> bool` - Check if string contains substring
- `startsWith(s, prefix) -> bool` - Check if string starts with prefix
- `endsWith(s, suffix) -> bool` - Check if string ends with suffix
- `find(hay, needle) -> int` - Index of substring, or -1 if not found
- `indexOf(hay, needle) -> Option[int]` - Safe `Option`-returning substring index (`None` if not found)
- `stripPrefix(s, prefix) -> string` / `stripSuffix(s, suffix) -> string` - Strip prefix/suffix if present, else unchanged
- `padLeft(s, width, pad) -> string` / `padRight(s, width, pad) -> string` - Pad string to at least `width` characters
- `lines(s) -> [string]` / `unlines(xs) -> string` - Split lines (strips `\r\n` and `\n`, drops trailing newline) / join lines with `\n`
- `substring(s, start, end) -> string` - Extract substring
- `split(s, delim) -> [string]` - Split string by delimiter
- `chars(s) -> [string]` - Convert string to list of single-character strings (Unicode-aware)
- `trim(s) -> string` - Trim whitespace
- `toUpper(s) -> string` / `toLower(s) -> string` - Case conversion
- `stringToInt(s) -> Option[int]` - Parse integer
- `stringToFloat(s) -> Option[float]` - Parse float
- `intToStr(n) -> string` - Convert int to string (prefer `show` for simple cases)
- `floatToStr(f) -> string` - Convert float to string (prefer `show` for simple cases)
- `join(delim, xs) -> string` - Join list of strings with delimiter
- `repeat(s, n) -> string` - Repeat string n times
- `words(s) -> [string]` - Split by any whitespace run (handles tabs/newlines)
- `splitAny(s, delims: [string]) -> [string]` - Split by any of multiple delimiter strings
- `charCode(c: string) -> int` - Unicode codepoint of a single-char string (use with `chars(s)`)
- `foldChars(f, acc, s) -> a` - Fold over each character of a string

**Math functions** (std/math):
- `floatToInt(x) -> int` - Convert float to int (truncates toward zero)
- `intToFloat(x) -> float` - Convert int to float
- `floor(x) -> float`, `ceil(x) -> float`, `round(x) -> float` - Rounding
- `sqrt(x)`, `pow(x, y)`, `absFloat(x)`, `absInt(x)` - Math operations
- `sin(x)`, `cos(x)`, `tan(x)` - Trigonometric (radians)
- `asin(x)`, `acos(x)`, `atan(x)`, `atan2(y, x)` - Inverse trig
- `exp(x)`, `log(x)`, `log10(x)` - Exponential and logarithm (natural + base-10)
- `PI() -> float`, `E() -> float` - Constants (note: CALL them with `()` — they're nullary functions, not bindings)

**Numerical & engineering functions** (std/numeric) — pure-AILANG (works on Eval, `--strict-bytecode`, and Z3; import qualified if also importing `std/array`/`std/embedding` `dot`):
- *Interpolation & bins*: `clampFloat(x, lo, hi) -> float`, `lerp(a, b, t) -> float`, `interp1d(xs, ys, x) -> Option[float]` (clamped at endpoints), `lookupBin(edges, values, x) -> Option[float]` (`N+1` boundaries `[e_i, e_{i+1})` or `N` ascending thresholds)
- *Small dense linear algebra* (`[float]` / `[[float]]`): `dot(a, b) -> Option[float]`, `matvec(m, v) -> Option[[float]]`, `transpose(m) -> [[float]]`, `matmul(a, b) -> Option[[[float]]]`, `solveLinear(a, b) -> Option[[float]]` (Gaussian elimination with partial pivoting)
- *Financial engineering*: `npv(rate, cashflows) -> float`, `crf(rate, n) -> Option[float]` (capital recovery factor; handles `rate == 0.0`), `irr(cashflows) -> Option[float]`
- *Summary stats & integration*: `mean(xs)`, `variance(xs)`, `sampleVariance(xs)`, `stdDev(xs)`, `median(xs)`, `quantile(xs, q)` (`q` in `[0, 1]`), `trapezoid(xs, ys)` — all return `Option[float]`

**Bytes functions** (std/bytes) — pure binary data operations:
- `fromString(s) -> bytes` - UTF-8 encode string to bytes
- `toString(b) -> string` - Bytes to string, NOT checked: invalid UTF-8 stays in the string
- `toStringChecked(b) -> Result[string, string]` - Err when `b` is not valid UTF-8; use it for bytes from outside
- `toBase64(b) -> string` - Base64 encode (standard alphabet, padded)
- `fromBase64(s) -> Option[bytes]` - Base64 decode (None if invalid; REQUIRES padding)
- `toBase64URL(b) -> string` - base64url encode (RFC 4648 §5: URL-safe alphabet, NO padding). Required by the Gmail API's `raw` field and by JWT segments. Do NOT hand-roll it from `toBase64` + `replaceMany` — a missed substitution still looks like valid base64 and is rejected at the far end: `toBase64(fromString("a+b/c?"))` is `"YStiL2M/"`, `toBase64URL` of the same bytes is `"YStiL2M_"`
- `fromBase64URL(s) -> Option[bytes]` - base64url decode (None if invalid; REJECTS padding). Exact inverse of `toBase64URL`
- `length(b) -> int` - Byte length
- `sliceLen(b, start, len) -> Option[bytes]` - Extract `len` bytes from `start` (a LENGTH, not an end index; None if out of bounds)
- `fromInts(xs: [int]) -> bytes` - Construct bytes from list of integers (0-255)
- `byteAt(b, i) -> Option[int]` - Get byte value (0-255) at index, or None if out of bounds. Use for ASCII char codes: `byteAt(fromString("A"), 0) == Some(65)`
- `toInts(b) -> [int]` - All byte values as a list, the inverse of `fromInts`. Use this (not `byteAt` in a loop) to walk bytes with `map`/`filter`/`foldl`. NOTE: to inspect the raw bytes behind a string, go through `fromString` — `toInts(fromString(s))`. `charCode`/string indexing give codepoints and return U+FFFD for bytes that are not valid UTF-8 on their own; `toInts` is the only way to reach those bytes (needed for charset transcoding, e.g. Latin-1 -> UTF-8)
- `concat(a, b) -> bytes` - Concatenate two byte slices
- `concatList(xs: [bytes]) -> bytes` - Concatenate a list of byte slices (single allocation)

**Streaming functions** (std/stream) — requires `--caps Stream`:

*WebSocket & SSE:*
- `connect(url, config) -> Result[StreamConn, StreamErrorKind] ! {Stream}` - Open WebSocket
- `transmit(conn, msg) -> Result[unit, StreamErrorKind] ! {Stream}` - Send text message
- `transmitBinary(conn, data) -> Result[unit, StreamErrorKind] ! {Stream}` - Send binary bytes
- `onEvent(conn, handler) -> unit ! {Stream}` - Register event handler (handler: `StreamEvent -> bool`)
- `runEventLoop(conn) -> unit ! {Stream}` - Block until handler returns false
- `disconnect(conn) -> unit ! {Stream}` - Close connection
- `sseConnect(url, config) -> Result[StreamConn, StreamErrorKind] ! {Stream}` - Open SSE (GET)
- `ssePost(url, body, config) -> Result[StreamConn, StreamErrorKind] ! {Stream}` - POST then stream SSE
- `withStream(url, handler) -> Result[StreamConn, StreamErrorKind] ! {Stream}` - Full WebSocket lifecycle
- `withSSE(url, handler) -> Result[StreamConn, StreamErrorKind] ! {Stream}` - Full SSE lifecycle
- Config: `{headers: [{name: string, value: string}]}` — use `{headers: []}` for no custom headers

*Multi-source multiplexing (v0.9.0):*
- `sourceOfConn(conn, name, priority) -> StreamSource ! {Stream}` - Wrap connection as named source
- `asyncReadStdinLines(name, priority) -> StreamSource ! {Stream}` - Stdin line reader source
- `asyncExecProcess(cmd, args, name, priority, chunkSize) -> StreamSource ! {Stream}` - Subprocess stdout as byte chunks (requires `--caps Stream,Process`)
- `selectEvents(sources, handler) -> unit ! {Stream}` - Priority-ordered multi-source event loop

*Subprocess stdin writing (v0.9.0 Phase 3):*
- `spawnProcess(cmd, args) -> ProcessHandle ! {Process}` - Spawn subprocess with writable stdin pipe
- `writeProcessStdin(handle, data) -> Result[(), string] ! {Process}` - Write bytes to subprocess stdin
- `closeProcessStdin(handle) -> () ! {Process}` - Close stdin pipe (signals EOF, subprocess exits)

*Event types (StreamEvent ADT):*
`Message(string)`, `Binary(string)`, `Opened(string)`, `Closed(int, string)`, `StreamError(StreamErrorKind)`, `Ping(string)`, `SSEData(string, string)`, `SourceText(string, string)`, `SourceBytes(string, bytes)`

*Multi-source example:*
```ailang
module examples/multi_source_stream

import std/stream (asyncReadStdinLines, asyncExecProcess, selectEvents,
                   StreamEvent, SourceText, SourceBytes)
import std/bytes (toString)

export func main() -> unit ! {Stream, Process, IO} {
  let proc = asyncExecProcess("echo", ["hello"], "echo", 5, 4096);
  let stdin = asyncReadStdinLines("stdin", 10);
  selectEvents([proc, stdin], \event. match event {
    SourceBytes(src, data) => { println("[${src}] ${toString(data)}"); true },
    SourceText(src, text)  => { println("[${src}] ${text}"); false },
    _ => true
  })
}
```

*Subprocess stdin writing example (v0.9.0 Phase 3):*
```ailang
module examples/process_stdin

import std/process (spawnProcess, writeProcessStdin, closeProcessStdin, ProcessHandle)
import std/bytes (fromString)
import std/result (Result, Ok, Err)

export func main() -> () ! {Process, IO} {
  let handle = spawnProcess("cat", []);
  match writeProcessStdin(handle, fromString("hello\n")) {
    Ok(_) => println("wrote line"),
    Err(e) => println("write error: ${e}")
  };
  closeProcessStdin(handle)
}
```

- `spawnProcess` spawns subprocess with writable stdin; stdout/stderr discarded
- `writeProcessStdin` writes bytes (non-blocking, 256-slot buffer with backpressure)
- `closeProcessStdin` signals EOF — subprocess sees end-of-input and exits
- Requires `--caps Process` (NOT Stream — stdin writing uses Process effect only)

## String Parsing (Returns Option)

`stringToInt` returns `Option[int]`, NOT an int. You MUST pattern match:

```ailang
module benchmark/solution
import std/string (stringToInt)

export func main() -> () ! {IO} {
  match stringToInt("42") {
    Some(n) => println("Parsed: ${show(n)}"),
    None => println("Invalid number")
  }
}
```

**With file reading (effect composition):**
```ailang
module benchmark/solution
import std/fs (readFile)
import std/string (stringToInt)

-- Pure function (no effects)
pure func formatMessage(name: string, count: int) -> string =
  "User ${name} has ${show(count)} items"

-- FS effect only
func readCount(filename: string) -> int ! {FS} {
  let content = readFile(filename);
  match stringToInt(content) {
    Some(n) => n,
    None => 0
  }
}

-- Combined effects: IO + FS
export func main() -> () ! {IO, FS} {
  let count = readCount("data.txt");
  let msg = formatMessage("Alice", count);
  println(msg)
}
```

## Constructing Option Values

To RETURN an Option from a function, use `Some(value)` or `None`:

```ailang
module benchmark/solution
import std/option (Option, Some, None)  -- explicit import (this is a LIBRARY module — no `main`)
-- NOTE (v0.30.0+): in an ENTRY module (one with an exported `main`) this import is
-- OPTIONAL — Option/Some/None resolve as prelude. Library modules like this one
-- still import explicitly so the dependency is self-documenting.

-- Return Some(value) for success, None for failure
pure func safeDivide(a: int, b: int) -> Option[int] =
  if b == 0 then None else Some(a / b)

-- Return Option from validation
pure func validateAge(age: int) -> Option[int] =
  if age >= 0 && age <= 150 then Some(age) else None
```

**Option helper functions** (std/option) — prefer these over re-pattern-matching:
- `isSome(opt) -> bool`, `isNone(opt) -> bool` - Discriminators
- `getOrElse(opt, default) -> a` - Unwrap with fallback (most common idiom!)
- `map(f, opt) -> Option[b]` - Apply function inside Some, pass through None
- `flatMap(f, opt) -> Option[b]` - Chain Option-returning functions
- `filter(pred, opt) -> Option[a]` - Drop to None if predicate fails

```ailang
import std/option (Option, Some, None, getOrElse, isSome, map)
import std/string (stringToInt)

pure func optionHelpers() -> (int, int, Option[int], Option[int]) {
  -- Idiomatic: getOrElse instead of pattern match
  let n = getOrElse(stringToInt("42"), 0)              -- 42
  let bad = getOrElse(stringToInt("oops"), -1)          -- -1

  -- map: transform the value inside Some
  let doubled = map(\x. x * 2, Some(21))                -- Some(42)
  let stillNone = map(\x. x * 2, None);                  -- None
  (n, bad, doubled, stillNone)
}
```

## Error Handling with Result Type

Use the polymorphic `Result[a]` type for error handling:

```ailang
module benchmark/solution
import std/string (stringToInt)

-- Polymorphic Result type - works with any success type!
-- Ok(a) takes the polymorphic type, Err(string) is always a string
type Result[a] = Ok(a) | Err(string)

-- Parse integer, returning Result
pure func parseIntResult(s: string) -> Result[int] =
  match stringToInt(s) {
    Some(n) => Ok(n),
    None => Err("Invalid integer")
  }

-- Safe division
pure func divSafe(a: int, b: int) -> Result[int] =
  if b == 0 then Err("Division by zero") else Ok(a / b)

-- Chain results: parse then divide
pure func parseAndDivide(s: string, divisor: int) -> Result[int] =
  match parseIntResult(s) {
    Ok(n) => divSafe(n, divisor),
    Err(msg) => Err(msg)
  }

-- Format Result for output
pure func showResult(r: Result[int]) -> string =
  match r {
    Ok(v) => "Result: ${show(v)}",
    Err(msg) => "Error: ${msg}"
  }

export func main() -> () ! {IO} {
  println(showResult(parseAndDivide("10", 2)));   -- Result: 5
  println(showResult(parseAndDivide("10", 0)));   -- Error: Division by zero
  println(showResult(parseAndDivide("abc", 2)))   -- Error: Invalid integer
}
```

**Result helper functions** (std/result) — note: `std/result.Result` has TWO type parameters (`Result[a, e]`). The simplified `Result[a] = Ok(a) | Err(string)` examples above use a locally-defined ADT. For the stdlib version, import `Result, Ok, Err` from `std/result` and use:
- `isOk(r) -> bool`, `isErr(r) -> bool` - Discriminators
- `getOrElse(r, default) -> a` - Extract Ok value or return default on Err
- `toOption(r) -> Option[a]`, `fromOption(opt, err) -> Result[a, e]` - Convert between Result and Option
- `unwrap(r) -> a` - Extract Ok value (panics on Err — prefer `getOrElse` or `match`)
- `map(f, r) -> Result[b, e]` - Apply function to Ok value
- `mapErr(f, r) -> Result[a, e2]` - Apply function to Err value
- `flatMap(f, r) -> Result[b, e]` - Chain Result-returning functions

**Flat `Result`/`Option` pipelines with `let x = expr?`:** inside a function returning `Result[T, E]` or `Option[T]`, `let x = expr?` unwraps `Ok`/`Some` and early-returns `Err`/`None` (works in `{ ... }` blocks and `let ... in ...`; `let`-bound only — hoist sub-expression calls to their own `let`).
```ailang
import std/string (stringToInt)

pure func addParsed(a: string, b: string) -> Option[int] {
  let x = stringToInt(a)?
  let y = stringToInt(b)?
  Some(x + y)
}
```

**Polymorphic ADTs with mixed field types:**
```ailang
-- Ok(a) uses the type parameter, Err(string) uses a concrete type
type Result[a] = Ok(a) | Err(string)

-- This works correctly:
-- Ok  : forall a. a -> Result[a]      (polymorphic field)
-- Err : forall a. string -> Result[a] (concrete field)

-- Both constructors can be used with any Result[a] type:
let r1: Result[int] = Ok(42)
let r2: Result[int] = Err("failed")
let r3: Result[string] = Ok("hello")
let r4: Result[string] = Err("also failed")
```

## Result Combinators (std/result) and Int Helpers (std/math)

`mapResult(f, xs)` applies a fallible `f` to each element and stops at the first `Err`; `collect(rs)` flips `[Result[a, e]]` into `Result[[a], e]`. `std/math` has `minInt`, `maxInt` and `clampInt(x, lo, hi)`, so never hand-roll them.

```ailang
import std/option (Option, Some, None)
import std/result (Result, Ok, Err, mapResult, collect)
import std/string (stringToInt)
import std/math (clampInt)

pure func parseInt(s: string) -> Result[int, string] =
  match stringToInt(s) { Some(n) => Ok(n), None => Err("bad int: ${s}") }

pure func parseAll(xs: [string]) -> Result[[int], string] = mapResult(parseInt, xs)

pure func firstErrOrAll(rs: [Result[int, string]]) -> Result[[int], string] = collect(rs)

pure func limit(x: int) -> int = clampInt(x, 0, 100)
```


## Number Conversions (std/math)

```ailang
module benchmark/solution
import std/math (floatToInt, intToFloat, round)
import std/io (println)

export func main() -> () ! {IO} {
  let f = 3.7;
  let i = floatToInt(f);      -- 3 (truncates toward zero)
  let r = floatToInt(round(f)); -- 4 (round first, then convert)
  let back = intToFloat(i);   -- 3.0
  println(show(i));
  println(show(r))
}
```

## Time and Dates (std/clock, std/datetime)

**std/clock** — current time + sleep, requires `--caps Clock`:
- `now() -> int ! {Clock}` - Current Unix timestamp (milliseconds since epoch)
- `sleep(ms: int) -> () ! {Clock}` - Sleep for N milliseconds

```ailang
module examples/clock_demo

import std/clock (now, sleep)
import std/io (println)

export func main() -> () ! {Clock, IO} {
  let t = now();
  println("timestamp: ${show(t)}");
  sleep(500)  -- pause 0.5s
}
```

**std/datetime** — pure date arithmetic on Unix timestamps (int milliseconds). Pure (no effect needed):
- Accessors: `year(ts)`, `month(ts)`, `day(ts)`, `weekday(ts)`, `hour(ts)`, `minute(ts)`, `second(ts)` — all return `int`
- Arithmetic: `addDays(ts, n)`, `addMonths(ts, n)`, `addYears(ts, n)`, `diffDays(a, b)` — all return `int`
- Boundaries: `startOfDay(ts)`, `startOfWeek(ts)`, `startOfMonth(ts)` — return `int`
- Construction: `makeDate(y, m, d) -> int`, `makeDateTime(y, m, d, h, mi, s) -> int`
- Formatting: `formatISODate(ts) -> string`, `formatRFC3339(ts) -> string`, `formatMonthShort(ts)`, `formatWeekdayFull(ts)`
- Parsing: `parseISODate(s) -> Option[int]`, `parseRFC3339(s) -> Option[int]`

```ailang
module examples/datetime_demo

import std/clock (now)
import std/datetime (formatRFC3339, year, addDays, makeDate)
import std/io (println)

export func main() -> () ! {Clock, IO} {
  let t = now();
  println(formatRFC3339(t));                       -- e.g. "2026-05-21T12:00:00Z"
  println("year: ${show(year(t))}");
  println(formatRFC3339(addDays(t, 7)))             -- one week from now
}
```

## Hashing & Crypto (std/crypto)

Pure hashing primitives (no capability needed):
- `sha256Hex(s: string) -> string` - SHA-256 hash, hex-encoded
- `sha256Bytes(b: bytes) -> string` - SHA-256 of raw bytes, hex-encoded
- `hmacSha256(message, key) -> string` - HMAC-SHA-256, hex-encoded
- `constantTimeEqual(a, b) -> bool` - Timing-safe string comparison

```ailang
import std/crypto (sha256Hex, hmacSha256)

pure func hashDemo() -> (string, string) {
  let h = sha256Hex("hello")                          -- 64-char hex digest
  let mac = hmacSha256("payload", "secret-key");      -- HMAC hex
  (h, mac)
}
```

## Arrays — Construction Primitives (std/array)

Costs are in "Cost Model" below. `import std/array as A`; `#[10, 20, 30]` is an array literal.
- `empty() -> Array[a]` - Empty array
- `make(size: int, default: a) -> Array[a]` - Fixed-size array initialized to `default`
- `append(arr, val) -> Array[a]` - Return new array with `val` appended
- `get(arr, idx) -> a` - Get; out of bounds is a runtime error — use `getOpt` for safety
- `get`/`set` out of bounds are errors naming the index and length (`set` never returns the array unchanged)

**Float arrays.** An `Array[float]` is stored unboxed (8 bytes per element; a 10M-element array is ~130 MB,
the same data as `[float]` is ~2.5 GB). Native kernels: `dot`, `axpy`, `scale`, `add`, `sub`, `mul`, `sum`,
`argmax`; two-array kernels require equal lengths. Never update weights one `set` at a time (see Cost
Model): `axpy` updates a whole vector, `scatterAdd(arr, idx, xs)` adds many values with one copy.
Ingest without a `Json` tree: `std/json.decodeFloatArray(s)` for a flat JSON number array, and
`decodeF64LE(bytes)` (exact) / `decodeF32LE(bytes)` (**lossy**: float32 precision) from `std/array`,
all returning `Result[Array[float], string]`.

## Character Processing

Use `chars(s)` to convert a string to a list of single-character strings:

```ailang
module benchmark/solution
import std/string (chars)
import std/list (filter, length)

-- Count vowels in a string
pure func countVowels(s: string) -> int {
  let cs = chars(s);
  let vowels = filter(func(c: string) -> bool {
    c == "a" || c == "e" || c == "i" || c == "o" || c == "u"
  }, cs);
  length(vowels)
}

export func main() -> () ! {IO} {
  println(show(countVowels("hello")))  -- 2
}
```

**Note:** `chars` is Unicode-aware - emoji and accented characters are handled correctly.

## High-Performance String Builtins (v0.10.4)

For email/HTML/CSV-style processing where naive accumulation is O(n²),
prefer these single-pass O(n) builtins from `std/string`:

| Function | Use case |
|----------|----------|
| `decodeQuotedPrintable(s)` | RFC 2045 §6.7 decode (`=20` → space, soft-line-breaks) |
| `replaceMany(s, pairs)` | Multi-pattern replace, e.g. HTML entity decode in one pass |
| `foldSlices(s, delim, acc, f)` | Fold over `split(s, delim)` without allocating the list |
| `mapSlicesJoin(s, delim, f)` | `split → map → join` in O(n), no intermediate list |
| `startsWithIgnoreCase(s, p)` | Case-insensitive prefix check (header parsing) |

```ailang
import std/string (replaceMany, foldSlices, mapSlicesJoin, length, toUpper)

pure func fastStringOps(raw: string, text: string, csv: string) -> (string, int, string) {
  -- Decode 23 HTML entities in one pass
  let html = replaceMany(raw, [("&amp;", "&"), ("&lt;", "<"), ("&gt;", ">")])

  -- Sum line lengths without materializing the list of lines
  let total = foldSlices(text, "\n", 0, \acc line. acc + length(line))

  -- Uppercase each CSV field. The pieces are joined with NO separator:
  -- mapSlicesJoin("a,b,c", ",", toUpper) == "ABC". Re-add the delimiter yourself if needed.
  let upper = mapSlicesJoin(csv, ",", \field. "${toUpper(field)},");
  (html, total, upper)
}
```

`substring`/`find` have an ASCII fast-path: 24× faster on pure-ASCII input
(common for headers, JSON, XML).

## Regular Expressions (std/regex)

Use a regex instead of hand-rolled `split`/`find`/`chars` parsing for tokens, validation and
extraction. RE2 engine: linear time, no backreferences or lookaround. `compile` is the only
fallible call; matching is total. A `RegexMatch` is `{start, end, text, groups}` (rune indices;
`groups` includes the whole match first). Escape backslashes in string literals: `"\\d+"`
(`"\d"` is a parse error). In `replaceAll`, refer to groups as `$1`.

```ailang
module benchmark/solution
import std/regex as R
import std/list (map)

export func main() -> () ! {IO} {
  match R.compile("([a-z]+)=(\\d+)") {
    Err(e) => println("bad pattern: ${e}"),
    Ok(re) => {
      println(show(R.isMatch(re, "x=1")));  -- true
      println(show(map(\m. m.text, R.findAll(re, "a=1, bb=22"))));  -- ["a=1", "bb=22"]
      match R.findFirst(re, "key=42") {
        Some(m) => println(show(map(\g. g.text, m.groups))),  -- ["key=42", "key", "42"]
        None => println("no match")
      };
      println(R.replaceAll(re, "a=1 b=2", "$2:$1"));  -- 1:a 2:b
      println(show(R.split(re, "x a=1 y")))  -- ["x ", " y"]
    }
  }
}
```

## Polymorphic Comparison Lambdas (v0.11.4)

Let-bound lambdas using only `<`/`>`/`<=`/`>=`/`==`/`!=` are now properly
polymorphic — they no longer monomorphize to `Int`. This works:

```ailang
pure func polyMaxDemo() -> (float, int, string) =
  let max = \x. \y. if x > y then x else y in {
    let a = max(3.14)(2.71);   -- Float
    let b = max(10)(20);        -- Int
    let c = max("foo")("bar");  -- String
    (a, b, c)
  }
```

Before v0.11.4, calling `max(3.14)(2.71)` crashed with `gt_Int: expected
IntValue, got *eval.FloatValue` because the lambda was prematurely defaulted
to `Int`. The constraint is now preserved through generalization, so the
correct dictionary (`gt_Int` / `gt_Float` / `gt_String`) is selected at
each call site.

`Num`/`Fractional` defaulting is unchanged — only `Ord`-only / `Eq`-only /
`Show`-only constraints stay polymorphic.

## Operators

| Type | Operators |
|------|-----------|
| Arithmetic | `+`, `-`, `*`, `/`, `%` (no `**`: use `pow(x, y)` from `std/math`) |
| Comparison | `<`, `>`, `<=`, `>=`, `==`, `!=` |
| Logical | `&&`, `\|\|`, `not` |
| Bitwise | `&` (AND), `^` (XOR), `~` (NOT), `<<` (shift left), `>>` (shift right) |
| List | `++` (concatenation, list-only); `::` (cons/prepend) |
| String | `"${expr}"` interpolation; `concat([parts])`; `join(sep, parts)` |

**Bitwise operators** (int only, C-standard precedence bands):
```ailang
import std/io (println)

func bitwiseDemo() -> int ! {IO} {
  -- AND, XOR, shifts, complement
  println(show(12 & 10))   -- 8
  println(show(12 ^ 10))   -- 6
  println(show(1 << 4))    -- 16
  println(show(16 >> 2))   -- 4
  println(show(~0))         -- -1

  -- XOR is self-inverse (encryption pattern)
  let encrypted = 42 ^ 137
  let decrypted = encrypted ^ 137  -- 42
  decrypted
}
-- Note: bitwise OR (|) is not an operator (conflicts with ADT syntax).
-- Use bitwiseOr(a, b) from std/math instead.
```

**Bitwise precedence** (loosest → tightest): `|| && ^ & == < << + *`
- `&` and `^` bind LOOSER than `==` (C convention: use parens in `(x & mask) == 0`)
- `<<`/`>>` bind LOOSER than `+` (C convention: use parens in `1 << (n + 1)`)
- `~` is prefix (same level as unary `-`)

**Signed hash semantics**: AILANG integers are signed 64-bit values. Bitwise and shift operations act on the 64-bit bit pattern. Hash functions may print negative int results even when the underlying bit pattern matches unsigned reference implementations.
- Hex/binary/octal literals are 64-bit patterns: write reference constants verbatim (`0x9e3779b97f4a7c15`, `0xcbf29ce484222325`). One with the top bit set reads as its two's-complement value (`0xffffffffffffffff == -1`). Decimal literals above `9223372036854775807` are an error.
- `>>` is ARITHMETIC (sign-extending: `-1 >> 1 == -1`). The logical/unsigned `>>>` of reference hash code is `shiftRightLogical(x, n)` from std/math (`shiftRightLogical(-1, 1) == 9223372036854775807`). Never emulate it with a mask.

## Boolean Operations

**Boolean operators:**
```ailang
pure func boolDemo(x: int, y: int, done: bool) -> (string, string, string) {
  -- AND: &&
  let a = if x > 0 && y > 0 then "both positive" else "no"

  -- OR: ||
  let b = if x == 0 || y == 0 then "has zero" else "no"

  -- NOT: both `not` and `!` work (prefer `not`)
  let c = if not done && !false then "retry" else "finish";
  (a, b, c)
}
```

**Short-circuit evaluation (v0.11.3):** `&&` and `||` are lazy — the RHS is NOT
evaluated when the LHS determines the result. This makes guarded expressions safe:

```ailang
import std/string (charAt)
import std/map (member, lookup)
import std/option (Some)

-- SAFE: charAt(s, i-1) is only called when i > 0
pure func escaped(s: string, i: int) -> string =
  if i > 0 && charAt(s, i - 1) == "\\" then "escaped" else "normal"

-- SAFE: lookup never runs when key is missing (std/map: map first, then key)
pure func matches(m: Map[string, int], key: string, target: int) -> string =
  if member(m, key) && lookup(m, key) == Some(target) then "match" else "no"

-- || short-circuits: the RHS effect runs only if LHS is false
func fetchOk(cached: bool, expensiveFetch: () -> bool ! {IO}) -> string ! {IO} =
  if cached || expensiveFetch() then "ok" else "fail"
```

`&&` and `||` desugar to `if`: `a && b` → `if a then b else false`,
`a || b` → `if a then true else b`. Both are equivalent to nested `if` but
much more readable.

## String Interpolation (v0.12.1+, PREFERRED)

**Use `"${expr}"` for building strings with embedded values. This is the preferred, idiomatic form.**

```ailang
import std/io (println)
import std/string (substring)

func interpolationDemo() -> () ! {IO} {
  -- Basic substitution: any expression inside ${...}
  let name = "Alice"
  let age = 30
  println("Hello, ${name}! You are ${age} years old.")
  -- → Hello, Alice! You are 30 years old.

  -- Arithmetic and function calls inside ${...}
  println("Next year: ${age + 1}, square: ${age * age}")
  println("First letter: ${substring(name, 0, 1)}")

  -- Nested braces work (record literals, field access, let-blocks)
  println("Point: ${show({x: 1, y: 2}.x)}")
  println("Squared: ${let sq = age * age in sq}")

  -- Escape with backslash to get a literal ${
  println("Use \${var} to interpolate.")
  -- → Use ${var} to interpolate.
}
```

**How it works:** `"Hello, ${x}!"` desugars to `concat_String(concat_String("Hello, ", show(x)), "!")`.
`show_String` is identity, so string-typed values are spliced without quoting. Any `Show`-able type
works automatically (int, float, bool, records, ADTs); strings inside them are quoted, as `show`
quotes them: `"${["a", "b"]}"` is `["a", "b"]`.

## String and List Concatenation

**`++` is for lists only (v0.13.0+). For strings, use `"${...}"` interpolation,
`concat([parts])` from `std/string`, or `join(sep, parts)`.**

```ailang
import std/list (length)
import std/string (concat)

pure func concatDemo(items: [int], name: string) -> (string, string, string, [int]) {
  -- Strings: use interpolation
  let msg = "Count: ${length(items)}"
  let greeting = "Hello ${name}"

  -- Strings: concat a list of parts
  let s = concat(["Hello", " ", "World"])

  -- Lists: ++ concatenates
  let combined = [1, 2] ++ [3, 4];           -- [1, 2, 3, 4]
  (msg, greeting, s, combined)
}
```

## Pattern Matching

**CRITICAL: When a match arm needs multiple let bindings, wrap in `{ }`:**

```not-ailang
-- WRONG: multiple lets without braces causes parse error
match queue {
  [] => result,
  node :: rest =>
    let x = process(node);
    let y = update(x);        -- ERROR: expected => got let
    recurse(rest, y)
}
```
```ailang
-- CORRECT: wrap multiple lets in { }
pure func drain(queue: [int], result: int) -> int =
  match queue {
    [] => result,
    node :: rest => {
      let x = node * 2;
      let y = result + x;
      drain(rest, y)
    }
  }
```

**On lists:**
```ailang
pure func sum(xs: [int]) -> int =
  match xs {
    [] => 0,
    x :: rest => x + sum(rest)
  }
```

**On ADTs:**
```ailang
type Tree = Leaf(int) | Node(Tree, int, Tree)

pure func countNodes(tree: Tree) -> int =
  match tree {
    Leaf(n) => n,
    Node(l, v, r) => countNodes(l) + 1 + countNodes(r)
  }
```

**On Option:**
```ailang
import std/option (Option, Some, None)

pure func unwrap(result: Option[int], defaultValue: int) -> int =
  match result {
    Some(x) => x,
    None => defaultValue
  }
```

**On Records (destructuring):**
```ailang
pure func describePerson(person: {name: string, age: int}) -> string =
  match person {
    {name, age} => "${name} is ${show(age)}"
  }

-- Record with renaming
pure func formatHost(config: {host: string, port: int}) -> string =
  match config {
    {host, port: p} => "${host}:${show(p)}"
  }

-- Nested record patterns (`...` ignores the other fields at each level)
pure func getEmail(data: {user: {email: string, id: int}, active: bool}) -> string =
  match data {
    {user: {email: e, ...}, ...} => e
  }
```

**Record pattern syntax:**
- `{name}` - shorthand, binds field "name" to variable "name"
- `{name: n}` - renaming, binds field "name" to variable "n"
- `{name, age}` - multiple fields
- `{user: {name}}` - nested records
- `{name, ...}` - rest pattern (matches some fields, ignores others)
- **A record pattern must name EVERY field of the record or end with `...`.** `{name}` on a
  record that also has `age` is a type error ("record field mismatch: expected 2 fields, got 1").

**Every `match` must cover every case.** `ailang check` rejects one that misses a case
(`TC_MATCH_002: non-exhaustive match on Light — no arm matches: Amber`):
- cover every constructor of the type, or end with `_ =>`
- a match on `int`, `string` or `float` always needs a final `_ =>` (or variable) arm
- an arm with an `if` guard does not count: put an unguarded arm after it
- a case that cannot happen: `unreachable("why")` fits any type and stops the program (RT010) if reached
- `ailang check --fix` and LSP `textDocument/codeAction` can stub missing `TC_MATCH_002` arms with `<pattern> => _?`

```ailang
type Light = Red | Amber | Green

pure func next(l: Light) -> Light = match l {
  Red => Green,
  Green => Amber,
  Amber => Red
}

pure func sign(n: int) -> string = match n {
  k if k < 0 => "negative",
  0 => "zero",
  _ => "positive"
}

pure func head(xs: [int]) -> int = match xs {
  [] => unreachable("callers pass a non-empty list"),
  [h, ..._] => h
}
```

## Deriving Eq for ADT Types

Use `deriving (Eq)` to auto-generate `==` and `!=` for ADT types:

```ailang
module benchmark/solution

-- Enum-style ADT with derived equality
type Color = Red | Green | Blue deriving (Eq)

-- ADT with fields also works
type Shape = Circle(int) | Rectangle(int, int) deriving (Eq)

export func main() -> () ! {IO} {
  let sameColor = Red == Red           -- true
  let diffColor = Red != Blue          -- true
  let sameShape = Circle(5) == Circle(5)     -- true
  let diffShape = Circle(5) != Rectangle(5, 10)  -- true
  println("Color test: ${show(sameColor)}")
  println("Shape test: ${show(sameShape)}")
}
```

**Note:** Derived equality compares by constructor and field values (structural equality).

## Newtype Record Access (v0.8.2)

Single-constructor ADTs wrapping a record support direct field access:

```ailang
import std/list (map)

type Item = Item({name: string, value: int})

pure func newtypeDemo() -> (string, [string]) {
  let item = Item({name: "hello", value: 42})
  let n = item.name    -- "hello" (auto-unwraps the ADT wrapper)

  -- Works with map too:
  let items = [Item({name: "a", value: 1}), Item({name: "b", value: 2})]
  let names = map(\t. t.name, items);  -- ["a", "b"]
  (n, names)
}
```

**Note:** This only works for single-constructor ADTs with exactly one record field. For multi-constructor ADTs, use pattern matching to access fields.

## Polymorphic ADTs with Mixed Field Types

ADT constructors can mix polymorphic and concrete field types:

```ailang
module benchmark/solution
import std/string (stringToInt)

-- Result type: Ok uses type parameter, Err always takes string
type Result[a] = Ok(a) | Err(string)

-- Either type: both sides polymorphic
type Either[a, b] = Left(a) | Right(b)

-- Validation: success is polymorphic, errors are string list
type Validation[a] = Valid(a) | Invalid([string])

-- Usage examples
pure func safeDivide(a: int, b: int) -> Result[int] =
  if b == 0 then Err("division by zero") else Ok(a / b)

pure func parsePositive(s: string) -> Result[int] =
  match stringToInt(s) {
    Some(n) => if n > 0 then Ok(n) else Err("must be positive"),
    None => Err("not a number")
  }

export func main() -> () ! {IO} {
  let r1 = safeDivide(10, 2);  -- Ok(5)
  let r2 = safeDivide(10, 0);  -- Err("division by zero")

  match r1 {
    Ok(v) => println("Got: ${show(v)}"),
    Err(msg) => println("Error: ${msg}")
  };

  match r2 {
    Ok(v) => println("Got: ${show(v)}"),
    Err(msg) => println("Error: ${msg}")
  }
}
```

**Key pattern:** When a constructor has a concrete type like `Err(string)`, that type is preserved regardless of the ADT's type parameter. This enables idiomatic error handling where errors are always strings but success values can be any type.

**Option type with findFirst and mapOption:**
```ailang
module benchmark/solution

-- Define your own Option if needed (or import std/option)
type Option[a] = Some(a) | None

-- Find first element matching predicate
func findFirst(pred: int -> bool, xs: [int]) -> Option[int] =
  match xs {
    [] => None,
    x :: rest => if pred(x) then Some(x) else findFirst(pred, rest)
  }

-- Map over Option
func mapOption(f: int -> int, opt: Option[int]) -> Option[int] =
  match opt {
    Some(v) => Some(f(v)),
    None => None
  }

export func main() -> () ! {IO} {
  -- Inside { } block: one let per line, NOT "in"
  -- WRONG: let isEven = \n. n % 2 == 0 in
  -- RIGHT: let isEven = \n. n % 2 == 0
  let isEven = \n. n % 2 == 0
  let double = \x. x * 2
  let nums = [1, 3, 4, 7, 8]
  let found = findFirst(isEven, nums)
  let doubled = mapOption(double, found)
  println(match doubled { Some(v) => "Found: ${show(v)}", None => "Not found" })
}
```

**ADT state machine (traffic light):**
```ailang
module benchmark/solution

type State = Green(int) | Yellow(int) | Red(int)
type Event = Tick | Reset

func transition(state: State, event: Event) -> State =
  match event {
    Reset => Green(20),
    Tick => match state {
      Green(t) => if t > 1 then Green(t - 1) else Yellow(3),
      Yellow(t) => if t > 1 then Yellow(t - 1) else Red(10),
      Red(t) => if t > 1 then Red(t - 1) else Green(20)
    }
  }

func showState(s: State) -> string =
  match s {
    Green(t) => "GREEN(${show(t)})",
    Yellow(t) => "YELLOW(${show(t)})",
    Red(t) => "RED(${show(t)})"
  }

export func main() -> () ! {IO} {
  -- WRONG: let s0 = Green(2) in   (don't use "in" in blocks!)
  -- RIGHT: let s0 = Green(2)
  let s0 = Green(2)
  let s1 = transition(s0, Tick)
  let s2 = transition(s1, Tick)
  println(showState(s2))
}
```

## JSON

**Common JSON imports (use all you need):**
```ailang
-- For building JSON
import std/json (encode, jo, ja, kv, js, jnum, jint, jb, jn)

-- For parsing JSON
import std/json (decode, get, getString, getInt, getArray, asString, asNumber, asArray)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err)
```

**Build and encode JSON:**
```ailang
import std/json (encode, jo, ja, kv, js, jnum, jb, jn)

-- JSON constructors: js(string), jnum(float), jint(int), jb(bool), jn() for null
-- jint(n) builds JInt(n), exact for every int; jnum(x) builds JNumber(x)
-- jo([kv(k,v)...]) for objects, ja([...]) for arrays

-- Build JSON object with all types
let json = encode(jo([
  kv("name", js("Alice")),
  kv("age", jnum(30.0)),
  kv("active", jb(true))
]))
-- Result: "{\"name\":\"Alice\",\"age\":30,\"active\":true}"

-- Build JSON array
let arr = encode(ja([jnum(1.0), jnum(2.0), jnum(3.0)]))
-- Result: "[1,2,3]"
```

**Decode JSON (returns Result):**
```ailang
import std/io (print)
import std/json (decode, Json, JObject, JString)
import std/result (Ok, Err)

func decodeDemo() -> () ! {IO} {
  let result = decode("{\"name\":\"Alice\"}");
  match result {
    Ok(json) => print(show(json)),
    Err(msg) => print("Parse error: ${msg}")
  }
}
```
`decode` takes exactly ONE JSON value (whitespace around it is fine); text after it is `Err`.

**JSON numbers: `JInt(n)` for integers (`42`), `JNumber(x)` for others (`1.5`, `1e3`).**
A match on `Json` needs BOTH arms, or integers fall to `_`:
```ailang
import std/json (Json, JInt, JNumber)
import std/math (intToFloat)

func toFloat(j: Json) -> float =
  match j {
    JInt(n) => intToFloat(n),
    JNumber(x) => x,
    _ => 0.0
  }
```
Or use the accessors, which accept both: `getInt`, `getNumber`, `asNumber`.

**Parse JSON array directly (IMPORTANT - use asArray!):**
```ailang
module benchmark/solution
import std/json (decode, asArray, getString)
import std/option (Some, None)
import std/result (Ok, Err)

-- When decode returns an array, use asArray to convert it
export func main() -> () ! {IO} {
  let json = "[{\"name\":\"Alice\"},{\"name\":\"Bob\"}]";
  match decode(json) {
    Ok(parsed) => match asArray(parsed) {
      Some(items) => {
        -- items is now [Json], iterate with recursion
        printNames(items)
      },
      None => println("Not an array")
    },
    Err(e) => println("Parse error: ${e}")
  }
}

func printNames(items: [Json]) -> () ! {IO} =
  match items {
    [] => (),
    item :: rest => {
      match getString(item, "name") {
        Some(name) => println(name),
        None => ()
      };
      printNames(rest)
    }
  }
```

**Access JSON values (IMPORTANT for parsing tasks):**
```ailang
import std/io (print)
import std/json (decode, get, has, getOr, asString, asNumber, asBool, asArray)
import std/option (Option, Some, None)
import std/result (Ok, Err)

-- Decode and extract values
func accessJsonDemo() -> () ! {IO} =
  match decode("{\"name\":\"Alice\",\"age\":30}") {
    Ok(obj) => {
      -- get(obj, key) -> Option[Json]
      match get(obj, "name") {
        Some(j) => match asString(j) {
          Some(name) => print("Name: ${name}"),
          None => print("name is not a string")
        },
        None => print("no name field")
      };
      -- asNumber returns Option[float]
      match get(obj, "age") {
        Some(j) => match asNumber(j) {
          Some(age) => print("Age: ${show(age)}"),
          None => print("age is not a number")
        },
        None => print("no age field")
      }
    },
    Err(msg) => print("Parse error: ${msg}")
  }
```

**JSON convenience functions (RECOMMENDED for parsing):**

Use these to reduce nested Option matching from 4 levels to 2:

```ailang
module benchmark/solution
import std/json (Json, decode, getString, getNumber, getInt, getBool, getArray, getObject)
import std/string (intToStr)
import std/option (Option, Some, None)
import std/result (Result, Ok, Err)
import std/io (print)

-- Extract string field with single match
func getName(obj: Json) -> string =
  match getString(obj, "name") {
    Some(name) => name,
    None => "unknown"
  }

-- Extract int field (getInt: 30 -> Some(30), 30.0 -> Some(30), 1.5 -> None; never truncates)
func getAge(obj: Json) -> int =
  match getInt(obj, "age") {
    Some(age) => age,
    None => 0
  }

-- Full example
export func main() -> () ! {IO} =
  match decode("{\"name\":\"Alice\",\"age\":30}") {
    Ok(obj) => print("${getName(obj)} is ${intToStr(getAge(obj))}"),
    Err(e) => print("Error: ${e}")
  }
```

**JSON accessor functions:**
- `getString(obj, key)` -> `Option[string]` - Get string value directly
- `getNumber(obj, key)` -> `Option[float]` - Get float value directly
- `getInt(obj, key)` -> `Option[int]` - Get int value (`None` for a fractional number)
- `getBool(obj, key)` -> `Option[bool]` - Get boolean value directly
- `getArray(obj, key)` -> `Option[[Json]]` - Get array value by key
- `getObject(obj, key)` -> `Option[Json]` - Get nested object directly
- `asString(j)` -> `Option[string]` - Convert Json to string
- `asNumber(j)` -> `Option[float]` - Convert Json to number
- `asBool(j)` -> `Option[bool]` - Convert Json to bool
- `asArray(j)` -> `Option[[Json]]` - Convert Json to array (USE THIS for top-level arrays!)

**JSON array type extraction:**

Extract typed arrays from JSON with two variants: permissive (skip non-matching) and strict (fail on mismatch).

```ailang
import std/io (println)
import std/json (decode, getArray, filterStrings, allStrings, getStringArrayOrEmpty, JString, JNumber)
import std/list (length)
import std/option (Some, None)
import std/result (Ok, Err)

func arrayExtractionDemo() -> () ! {IO} {
  -- Permissive: filterStrings skips non-strings
  let mixed = [JString("a"), JNumber(1.0), JString("b")]
  let _filtered = filterStrings(mixed)  -- ["a", "b"]

  -- Strict: allStrings fails if ANY element is not a string
  let _none = allStrings(mixed)               -- None (has JNumber)
  let _some = allStrings([JString("a"), JString("b")])  -- Some(["a", "b"])

  -- Convenience wrappers for common patterns:
  match decode("{\"tags\": [\"a\", \"b\"]}") {
    Ok(obj) => {
      -- getStringArrayOrEmpty: returns [] if missing or invalid
      let tags = getStringArrayOrEmpty(obj, "tags")  -- ["a", "b"]
      let missing = getStringArrayOrEmpty(obj, "nope")  -- []
      println("Got ${show(length(tags))} tags (missing: ${show(length(missing))})")
    },
    Err(e) => println("Error: ${e}")
  }
}
```

## HTTP Requests

**Simple GET/POST** (return body string directly):
```ailang
import std/net (httpGet, httpPost)

func simpleHttp(jsonData: string) -> (string, string) ! {Net} {
  let body = httpGet("https://example.com")                 -- returns string
  let resp = httpPost("https://api.example.com", jsonData); -- returns string
  (body, resp)
}
```

**Advanced with headers** (returns `Result[HttpResponse, NetError]`):
```ailang
import std/net (httpRequest, Transport)
import std/json (Json, decode)
import std/result (Result, Ok, Err)

-- httpRequest returns Result[HttpResponse, NetError]
-- HttpResponse = {status: int, headers: [...], body: string, ok: bool}
-- IMPORTANT: Ok(resp) captures the FULL HttpResponse record
-- Use resp.body to get the body string, NOT resp directly
func postWithAuth(url: string, body: string) -> Result[Json, string] ! {Net} {
  let headers = [{name: "Authorization", value: "Bearer token"}];
  match httpRequest("POST", url, headers, body) {
    Ok(resp) => decode(resp.body),          -- resp.body is the string
    Err(Transport(msg)) => Err("Error: ${msg}"),
    Err(_) => Err("Other error")
  }
}
```

## AI Effect

Call external LLMs with string->string or structured JSON interfaces:

```ailang
import std/ai (call, callJson, callJsonSimple)
import std/json (decode)
import std/result (Result, Ok, Err)

-- Unstructured: string -> string
func ask_ai(question: string) -> string ! {AI} = call(question)

-- Structured JSON (no schema): provider returns valid JSON
func ask_json(prompt: string) -> string ! {AI} = callJsonSimple(prompt)

-- Structured JSON (schema-enforced): provider validates against schema
func ask_person(prompt: string) -> string ! {AI} =
  callJson(prompt, "{\"type\":\"object\",\"properties\":{\"name\":{\"type\":\"string\"}}}")
```

**Parse JSON responses** with `std/json.decode`:
```ailang
import std/ai (callJsonSimple)
import std/io (println)
import std/json (decode)
import std/result (Ok, Err)

func parseAiJson() -> () ! {AI, IO} {
  let raw = callJsonSimple("Return a JSON array");
  match decode(raw) {
    Ok(_json) => println("Valid JSON!"),
    Err(msg) => println("Parse error: ${msg}")
  }
}
```

**Run with providers:**
```bash
ailang run --caps IO,AI --ai claude-haiku-4-5 --entry main file.ail  # Anthropic
ailang run --caps IO,AI --ai gpt5-mini --entry main file.ail         # OpenAI
ailang run --caps IO,AI --ai gemini-2-5-flash --entry main file.ail  # Google
ailang run --caps IO,AI --ai ollama:llama3 --entry main file.ail     # Ollama (local)
ailang run --caps IO,AI --ai openrouter/auto --entry main file.ail   # OpenRouter (~100 models)
ailang run --caps IO,AI --ai-stub --entry main file.ail              # Testing stub
```

**Model strings**: plain provider names (`claude-sonnet-4-5`, `gemini-2-5-flash`)
hit that vendor directly. `vendor/model` strings (`anthropic/claude-sonnet-4.5`,
`openai/gpt-5-mini`, `openrouter/auto`) route through OpenRouter — needs
`OPENROUTER_API_KEY`.

**Authentication setup (required before using `--ai`):**

| Provider | Env Variable | How to get it |
|----------|-------------|---------------|
| Anthropic (`claude-*`) | `ANTHROPIC_API_KEY` | https://console.anthropic.com/ |
| OpenAI (`gpt-*`) | `OPENAI_API_KEY` | https://platform.openai.com/api-keys |
| Ollama (`ollama:*`) | None needed | Local server at http://localhost:11434 |

**Google Gemini (`gemini-*`) has two auth options:**

Option 1 — API Key (AI Studio, simplest for getting started):
```bash
export GOOGLE_API_KEY=AIza...
# Get one at: https://aistudio.google.com/apikey
ailang run --caps IO,AI --ai gemini-2-5-flash --entry main file.ail
```

Option 2 — Application Default Credentials (Vertex AI, for GCP projects):
```bash
# One-time setup:
gcloud auth application-default login

# IMPORTANT: GOOGLE_API_KEY must be UNSET for Vertex AI to be used.
# AILANG checks GOOGLE_API_KEY first — if set, it always uses AI Studio.
unset GOOGLE_API_KEY
ailang run --caps IO,AI --ai gemini-2-5-flash --entry main file.ail
```

**Gemini auth selection logic:**
```
GOOGLE_API_KEY is set (non-empty)  →  AI Studio (API key auth)
GOOGLE_API_KEY is unset or empty   →  Vertex AI (ADC via gcloud)
```

**Common gotcha:** If `GOOGLE_API_KEY` is in your shell profile for other tools,
AILANG will always use AI Studio even if you want Vertex AI. Fix:
```bash
# Unset just for this command:
GOOGLE_API_KEY= ailang run --caps IO,AI --ai gemini-2-5-flash --entry main file.ail
```

**Quick test that auth works:**
```bash
# Test with stub (no auth needed):
ailang run --caps IO,AI --ai-stub --entry main file.ail

# Then swap --ai-stub for --ai <model> once env vars are set.
```

## ZIP Archives (std/zip)

Read ZIP archives (including .docx, .xlsx, .pptx files). Requires `FS` effect:

```ailang
module benchmark/solution
import std/zip (listEntries, readEntry, readEntryBytes)
import std/list (length)

-- listEntries(path)            -> Result[[string], string] ! {FS}
-- readEntry(path, entry)       -> Result[string, string] ! {FS}   (UTF-8 text)
-- readEntryBytes(path, entry)  -> Result[string, string] ! {FS}   (base64)
export func main() -> () ! {IO, FS} {
  match listEntries("document.docx") {
    Ok(entries) => println("Found ${show(length(entries))} entries"),
    Err(msg) => println("Error: ${msg}")
  }
}
```

Run: `ailang run --entry main --caps IO,FS file.ail`

## Tar + Gzip (std/tar, std/gzip) — v0.12.0+

Native `.tar` / `.tar.gz` / gzip reading, no shell-out or temp files; binary data crosses as base64 (like `std/zip`). `std/gzip`: `decompress(b64)`, `compress(b64, level)` (**pure**), `decompressFile(path) ! {FS}`. `std/tar` (all `! {FS}`): `listEntries`, `readEntry`, `readEntryBytes`, `extractAll` (rejects `../`, symlinks, absolute paths), `readFromGzip(path, entry)`, `readFromGzipBytes`. Caps: 10K entries, 100MB decompressed per entry; respects `AILANG_FS_SANDBOX`. Details: `ailang docs std/tar`.

## Raw Deflate / Zlib (std/deflate) — v0.16.0+

`std/deflate` has four **pure** functions (base64 strings in and out): `inflate`/`deflate` (raw RFC 1951) and `inflateZlib`/`deflateZlib` (RFC 1950, zlib header). For PDF FlateDecode, HTTP `Content-Encoding: deflate` and PNG use the **Zlib** variants. Signatures and examples: `ailang docs std/deflate`.

## XML Parsing (std/xml)

Parse and query XML documents with the exported `std/xml` functions. **Pure** (no effect needed):

```ailang
module benchmark/solution
import std/list (length)
import std/xml (parse, findAll, findFirst, getText, getAttr, getTag)

export func main() -> () ! {IO} {
  let xml = "<root><item id=\"1\">Hello</item><item id=\"2\">World</item></root>";
  match parse(xml) {
    Ok(doc) => {
      let items = findAll(doc, "item");
      println("items: ${show(length(items))}");
      match findFirst(doc, "item") {
        Some(item) => {
          println("Tag: ${getTag(item)}");
          println("Text: ${getText(item)}");
          match getAttr(item, "id") {
            Some(id) => println("ID: ${id}"),
            None => ()
          }
        },
        None => println("No items found")
      }
    },
    Err(msg) => println("Parse error: ${msg}")
  }
}
```

**`std/xml` exports (all pure):**
| Function | Type | Description |
|----------|------|-------------|
| `parse` | `string -> Result[XmlNode, string]` | Parse XML string |
| `findAll` | `(XmlNode, string) -> [XmlNode]` | Find all elements by tag |
| `findFirst` | `(XmlNode, string) -> Option[XmlNode]` | Find first element by tag |
| `getText` | `XmlNode -> string` | Extract text content |
| `getAttr` | `(XmlNode, string) -> Option[string]` | Get attribute value |
| `getChildren` | `XmlNode -> [XmlNode]` | Get child nodes |
| `getTag` | `XmlNode -> string` | Get tag name (empty for non-Element) |

Combine `std/zip` `readEntry(path, entry) ! {FS}` with `std/xml` `parse` to read `.docx`/`.xlsx` internals (`word/document.xml`, `xl/sharedStrings.xml`). Format recipes and the full export list: `ailang docs std/xml`, `ailang docs std/zip`.

## Streaming XML / Bounded Folds (v0.10.1, v0.11.3)

For large XML (multi-MB) inside ZIP archives, `parseFold` and `scanFold`
fold over `<tag>` elements **without materializing the whole document**:

```ailang
import std/xml (parseFold, getText, getAttr)
import std/zip (scanFold)
import std/iter (FoldStep, Continue, Stop)
import std/option (Some, None)
import std/result (Result)

-- Pure: fold over rows in an XML string
pure func countRows(xml: string) -> Result[int, string] =
  parseFold(xml, "row", 0, \acc _node. acc + 1)

-- Effectful: fold over rows directly from a ZIP entry (never materializes XML)
func countSharedStrings() -> Result[int, string] ! {FS} =
  scanFold("data.xlsx", "xl/sharedStrings.xml", "si", 0, \acc _node. acc + 1)
```

**Bounded prefix scans (v0.11.3):** When you only need the first N rows of a
50K-row sheet, return `Stop(acc)` to halt the scan immediately:

```ailang
import std/xml (parseFoldStep, getText)
import std/iter (FoldStep, Continue, Stop)
import std/list (length)
import std/result (Result)

-- Take first 5000 rows then stop — the rest of the document isn't scanned
pure func first5kRows(xml: string) -> Result[[string], string] =
  parseFoldStep(xml, "row", [], \acc node.
    if length(acc) >= 5000
      then Stop(acc)
      else Continue(acc ++ [getText(node)])
  )
```

`parseFoldStep` and `scanFoldStep` mirror `parseFold`/`scanFold` but the
handler returns `FoldStep[a] = Continue(a) | Stop(a)`. Use them whenever
the document is much larger than what you need.

## Maps (std/map, v0.10.1)

`Map[k, v]` — immutable ordered map: `lookup`, `member`, `insert` and `remove` are O(1) on average on the newest version. Older versions stay valid.
Build with `M.fromList` (O(n); a duplicate key keeps the LAST value). Keys: int, string, bool, float,
unit, and tuples, records and ADT constructors of those, so `M.lookup(m, (r, c))` works (a function or
list key is a runtime error). Example: `ailang examples show map_tuple_record_keys`.

```ailang
import std/io (println)
import std/map as M
import std/option (Some, None)

func mapDemo() -> () ! {IO} {
  let m0 = M.empty()
  let m1 = M.insert(m0, "alice", 30)
  let m2 = M.insert(m1, "bob", 25)

  match M.lookup(m2, "alice") {
    Some(age) => println(show(age)),  -- 30
    None      => println("missing")
  };

  println(show(M.size(m2)))          -- 2
  println(show(M.member(m2, "bob"))) -- true

  -- Iteration is sorted (deterministic)
  let xs = M.toList(m2)              -- [("alice", 30), ("bob", 25)]
  let m3 = M.fromList([("c", 1), ("d", 2)])
  println("${xs} ${M.size(m3)}")
}
```

Builtins & combinators: `empty`, `insert`, `lookup`, `member`, `remove`, `size`,
`keys`, `values`, `fromList`, `toList`, `update(m, k, default, f)`, `mapValues(f, m)`, `filter(p, m)`. Iteration order is by encoded key, so int keys
come out lexically: `M.keys(M.fromList([(9, "a"), (10, "b"), (2, "c")]))` is `[10, 2, 9]`.

## JWT Verification (std/jwt, v0.10.0)

Pure JWT parsing and RS256 signature verification (e.g., Firebase ID tokens):

```ailang
import std/io (println)
import std/jwt (decodeJWT, verifyRS256, verifyWithKid, isExpired, checkIssuer)
import std/json (Json, encode, jo, kv, js)
import std/result (Result, Ok, Err)

func jwtDemo(token: string, pemPublicKey: string, nowUnix: int) -> Result[Json, string] ! {IO} {
  -- Decode without verification (for inspection). The Ok value is a record
  -- {header: Json, payload: Json, signature: bytes, signed: string}; use field access
  -- (or a pattern that names all four fields / ends with `...`).
  match decodeJWT(token) {
    Ok(jwt) => println(encode(jwt.payload)),
    Err(msg) => println("decode failed: ${msg}")
  };

  -- Verify RS256 signature against a PEM public key
  let status = match verifyRS256(token, pemPublicKey) {
    Ok(claims) => if isExpired(claims, nowUnix) then "expired" else "valid",
    Err(msg)   => "invalid: ${msg}"
  }
  println(status)

  -- Firebase/OAuth pattern: select the key by the token's 'kid' header.
  -- The second argument is a Json OBJECT mapping kid -> PEM string (not a function).
  let keys = jo([kv("key-2026", js(pemPublicKey))])
  verifyWithKid(token, keys)   -- Result[Json, string]; an unknown kid is Err
}
```

Backed by `rsaVerifyPKCS1v15(message, signature, publicKeyPEM)` in
`std/crypto`, plus `fromBase64URL`/`toBase64URL` in `std/bytes` (RFC 4648 §5,
no padding — the pair round-trips exactly).
JWT functions are pure — fetch keys yourself via `std/net`.

## Custom Tracing (std/trace, v0.11.1)

Emit OTEL-compatible spans and events from AILANG code. Requires `Trace` effect:

```ailang
import std/list (length)
import std/trace (spanStart, spanEnd, event)

type Item = { id: string }

pure func doWork(items: [Item]) -> int = length(items)

export func processBatch(items: [Item]) -> int ! {Trace, IO} {
  spanStart("batch.process");
  event("batch.size", show(length(items)));
  let n = doWork(items);
  spanEnd("batch.process");
  n
}
```

Run: `ailang run --caps IO,Trace --emit-trace jsonl --entry main file.ail`

In WASM, register a JS callback via `ailangSetTraceHandler` to receive
events live (function_enter/exit, effect, contract_check, budget_delta).

## Process Exit (v0.10.1)

`exit(code: int) -> ()` in `std/io` terminates the process with a specific
exit code. Required for CLI tools that need to signal failure:

```ailang
module examples/cli_exit

import std/env (getArgs)
import std/io (println, exit)
import std/result (Result, Ok, Err)

pure func validate(args: [string]) -> Result[bool, string] =
  match args {
    [] => Err("missing argument"),
    _ => Ok(true)
  }

export func main() -> () ! {Env, IO} {
  match validate(getArgs()) {
    Ok(_)    => println("ok"),
    Err(msg) => {
      println("error: ${msg}");
      exit(1)
    }
  }
}
```

Telemetry/traces are flushed before the process exits.

## Cost Model: Lists, Arrays (std/array), Maps (std/map), Sets (std/set)

Values are immutable: an "update" returns a copy. Reads are cheap; appending to a list or array one element at a time is not.

| Operation | Cost |
|---|---|
| `nth(xs, i)`, `length(xs)`, matching `x :: rest` (`rest` shares storage) | O(1) |
| `x :: xs` | O(1) amortized: shares `xs` |
| `xs ++ ys` | O(n): copies the lists |
| `map`, `filter`, `flatMap`, `zip`, `range`, `mapAccumL` / `sortBy` | O(n) / O(n log n) |
| `A.get`, `A.getOpt` (None out of bounds), `A.length` | O(1) |
| `A.set`, `A.append` | O(n): copies the array |
| `A.make`, `A.fromList`, `A.updateMany(arr, [(i, v), ...])`, `A.accumulate(arr, [(i, x), ...], combine)` | O(n + k), one copy |
| `M.size`, `S.size` | O(1) |
| `M.lookup`, `M.member`, `M.insert`, `M.remove`, `S.member`, `S.insert`, `S.remove` | O(1) on average on the newest version |
| `M.keys`, `M.toList`, `S.toList` | O(n log n) on first traversal, then O(n) |
| `M.fromList`, `S.fromList` / `S.union`, `S.intersect`, `S.difference` | O(n) / O(n log n) |

**One `acc ++ [x]` or `A.set` per loop step is O(n²) overall** (×4 per doubling): fine for a few
thousand steps, too slow for 10^5. One `x :: acc`, `M.insert` or `S.insert` per step is fine. Instead:
- Build the whole list in one pass (`map`/`flatMap`/`range`; `mapAccumL` for running state), or
  `x :: acc` and one `reverse`; then convert ONCE: `A.fromList` for indexed access.
- A 2D grid is one flat Array: cell `(r, c)` at `r * w + c`.
- Many writes: collect `(index, value)` pairs, apply ONE `A.updateMany` (a later write wins) or ONE
  `A.accumulate(arr, writes, \a b. a + b)` to combine (difference array, histogram, counts).
- Visited set: `S.member(seen, (r, c))` and one `S.insert` per state average O(1) each on the newest set. A
  deterministic walk (state → next state) that may loop needs no set: Floyd's tortoise and hare
  (one cursor steps once, the other twice, until they meet) uses O(1) memory.
- Worked examples: `ailang examples show visited_set_bfs` (also `cycle_detection_visited_set`,
  `map_tuple_record_keys`, `difference_array_accumulate`).

```ailang
module benchmark/solution
import std/list (map, flatMap, range, mapAccumL)
import std/array as A
import std/map as M

export func main() -> () ! {IO} {
  let h = 3;
  let w = 4;
  let grid = A.fromList(flatMap(\r. map(\c. r * 10 + c, range(0, w)), range(0, h)));
  println(show(A.get(grid, 2 * w + 1)));  -- 21: cell (2, 1)
  let g2 = A.updateMany(grid, [(0, 99), (5, 7), (0, 1)]);
  println(show(A.get(g2, 0)));  -- 1: the later write to index 0 wins
  let byName = M.fromList(map(\i. ("k${show(i)}", i), range(0, 100)));
  println(show(M.lookup(byName, "k42")));  -- Some(42)
  -- f(state, x) returns (output, newState)
  match mapAccumL(\s x. (s, s + x), 0, [1, 2, 3]) {
    (priorSums, total) => println("${show(priorSums)} ${show(total)}")  -- [0, 1, 3] 6
  }
}
```

## List Operations

```ailang
-- Recursive sum: matching x :: rest does not copy, so this is O(n)
func sum(xs: [int]) -> int =
  match xs {
    [] => 0,
    x :: rest => x + sum(rest)
  }
```

**List index access:**
```ailang
import std/io (print)
import std/list (nth, last, any, findIndex)
import std/option (Some, None)

func listIndexDemo() -> () ! {IO} {
  let xs = [10, 20, 30];

  -- nth: get element by index (0-based)
  match nth(xs, 1) {
    Some(x) => print("Element at 1: ${show(x)}"),  -- 20
    None => print("Index out of bounds")
  };

  -- last: get last element
  match last(xs) {
    Some(x) => print("Last: ${show(x)}"),  -- 30
    None => print("Empty list")
  };

  -- any: check if any element matches predicate
  let _hasEven = any(\x. x % 2 == 0, xs);  -- true (20 is even)

  -- findIndex: find index of first matching element
  match findIndex(\x. x > 15, xs) {
    Some(i) => print("First > 15 at index: ${show(i)}"),  -- 1
    None => print("Not found")
  }
}
```

## Contracts & Verification (USE THIS — your biggest advantage!)

**Contracts let you PROVE your code is correct for ALL inputs, not just test cases.** This is the single most powerful feature for AI agents: write a function with contracts, run `ailang verify`, and Z3 mathematically proves it correct or gives you the exact counterexample to fix.

**Agent workflow:** Write contracts FIRST as your specification, implement the function, then verify:
1. `requires { ... }` — what the caller must guarantee (precondition)
2. `ensures { ... }` — what the function guarantees back (postcondition, `result` = return value)
3. `ailang verify file.ail` — Z3 proves it or shows the exact failing input

```ailang
module myapp/billing

import std/string (length as strLength, startsWith)
import std/list (length as listLength)

-- Enum ADT + contract: Z3 checks ALL tax brackets automatically
export type TaxBracket = STANDARD | REDUCED | EXEMPT

export func calculateTax(income: int, bracket: TaxBracket) -> int ! {}
requires { income >= 0 }
ensures { result >= 0 }
{
  match bracket {
    EXEMPT => 0,
    REDUCED => income / 10,
    STANDARD => income / 5
  }
}

-- Cross-function verification: Z3 inlines calculateTax to prove this
export func netIncome(gross: int, bracket: TaxBracket) -> int ! {}
requires { gross >= 0 }
ensures { result >= 0 }
{
  gross - calculateTax(gross, bracket)
}

-- String verification using stdlib imports
export func isValidPromo(code: string) -> bool ! {}
ensures { result == (startsWith(code, "PROMO-") && strLength(code) >= 8) }
{
  startsWith(code, "PROMO-") && strLength(code) >= 8
}

-- Record verification: field-level contracts
export func netFromSummary(inv: {subtotal: int, tax: int, discount: int}) -> int ! {}
requires { inv.subtotal >= 0, inv.tax >= 0, inv.discount >= 0, inv.discount <= inv.subtotal }
ensures { result >= 0 }
{
  inv.subtotal - inv.discount + inv.tax
}

-- List verification using stdlib
export func addItem(price: int, items: [int]) -> int ! {}
ensures { result == listLength(items) + 1 }
{
  listLength(price :: items)
}
```

**Verify with Z3** (proves contracts correct for ALL inputs at compile time):
```bash
ailang verify file.ail              # Prove contracts for all functions
ailang verify --verbose file.ail    # Show generated SMT-LIB
ailang verify --json file.ail       # Machine-readable output
ailang verify --strict file.ail     # Also exit 1 on skipped or inconclusive contracts
```

**Example output** — Z3 proves 5 functions and catches a bug in the 6th:
```
  ✓ VERIFIED calculateTax    6ms
  ✓ VERIFIED netIncome        8ms     # cross-function: inlines calculateTax
  ✓ VERIFIED isValidPromo     5ms     # string theory
  ✓ VERIFIED netFromSummary   7ms     # record fields
  ✓ VERIFIED addItem          5ms     # list/sequence theory
  ✗ VIOLATION brokenDiscount
    Counterexample:
      price: Int = 0
      discount: Int = 1
```

When Z3 finds a violation, it gives you the EXACT inputs that break the contract. Fix the function, re-verify — no guessing.

**Runtime contract checking** (alternative to static verification):
```bash
ailang run --verify-contracts --caps IO --entry main file.ail
```

**What can be verified** (decidable fragment):
- Types: `int`, `float`, `bool`, `string`, enum ADT, record, lists
- Arithmetic (`+`, `-`, `*`, `/`, `%`), comparison (`>=`, `<=`, `==`, `!=`), logical (`&&`, `||`)
- `if`/`else`, `let` bindings, `match` on enums/ADTs/records (nested patterns OK)
- String ops (use `std/string`): `length`, `startsWith`, `endsWith`, `find`, `substring`, `contains`; `concat` (list of strings); `"${expr}"` interpolation
- List ops: `length` (from `std/list`), `_list_head`, `_list_nth`, cons (`::`), concat (`++`), literals
- Records: field access (`r.field`), construction (`{x: 1, y: 2}`), ensures with `result.x`
- Cross-function calls: Z3 inlines callees to reason about full call chains
- `map`/`filter`/`foldl`/`any`/`flatMap` with a lambda or a named top-level function: unrolled to depth 3. `length(result) == length(xs)` after `map` and `length(result) <= length(xs)` after `filter` are proved for any list; other properties VERIFY when `requires` bounds the list length (`requires { length(xs) <= 3 }`); otherwise `verify` runs the function on the solver's inputs and reports a VIOLATION if the contract fails there, else INCONCLUSIVE
- `std/list` `nthOr`/`headOr`/`lastOr`, `head`/`nth`/`last` (Option), `take`/`drop` and `std/option` `getOrElse`/`isSome`/`isNone` are encoded directly — full proofs
- `std/math`: `floor`/`ceil`/`round`/`absInt`/`absFloat`/`PI()` exact; `sqrt`/`exp`/`pow`/`log`/`sin`/`cos` known only by sign and range facts (`sqrt` of a non-negative is non-negative), never by value
- Recursion: proved for EVERY input by induction when each self-call passes a list tail (`_ :: rest` → `count(rest)`) or `n - 1` with `requires { n >= 0 }` (`VERIFIED (inductive: ...)`); other recursion is unrolled to depth 2 — VERIFIED only when `requires` bounds the depth (`@verify(depth: N)` raises it), otherwise INCONCLUSIVE, which fails the run
- Must be pure (`pure func`, `! {}`, or no `!` and no function-typed parameter) or declare only `! {Declassify}`

A self-recursive helper you call is unrolled (depth 3): a contract that needs only its first steps verifies, deeper ones are inconclusive.

A scalar bitwise operation in a function body or contract can select the 64-bit bitvector model for that verification goal. Keep integers in scalar parameters, results, and locals. Goals that need integer fields or elements in records, ADTs, or lists are skipped in this mode. Bound shift counts to be nonnegative in `requires`. Inspect `numeric_model.int_sort` in `ailang verify --json`.

**What gets skipped:** effectful functions, mutually recursive helpers, HOFs given a function-typed parameter (`map(f, xs)` where `f` is an argument), `words`/`foldChars`/`replaceMany`. `trim`/`toLower`/`split`/`join`/`replace`/`repeat`/`chars` verify by facts only (trim never lengthens, case keeps length, split has ≥ 1 part), never exact values. Annotate every parameter type (`x: int`) — an unannotated generic parameter is a solver error.

**What VERIFIED does not cover:** a callee's `requires` is checked at every call the verified function reaches, in its body, helpers, lambdas and recursion (a possible break is a VIOLATION). A pure function with NO `ensures` is checked too, but a break there is an advisory `CALL MAY BREAK REQUIRES` note (`--strict` makes it a VIOLATION); effectful callers are not checked. Lambdas and recursive helpers are checked only to the unrolling depth, and the result says so in a note. An int `+ - *` that can wrap at 64 bits gets an overflow note (bound inputs in `requires`). Float `/` by a possible zero, `sqrt` of a possible negative and `log` of a possible non-positive are VIOLATIONS; float inputs are assumed non-NaN.

**Rules:**
- `requires { expr }` — precondition; `ensures { expr }` — postcondition
- `result` refers to the return value (only in `ensures`)
- Contracts go BETWEEN the effect annotation `! {}` and the function body `{ ... }`
- Use stdlib imports in contracts (`std/string`, `std/list`) — Z3 resolves them natively
- For list `head`/`nth` in contracts, use builtins `_list_head`/`_list_nth` (stdlib versions return `Option`)
- Install Z3: `brew install z3` (macOS) or `apt install z3` (Linux)

### Structure Code for Z3 Verification

**Whenever possible, structure your code so Z3 can verify it.** This means preferring the decidable fragment (pure, non-recursive, non-higher-order) for core logic, even when the outer program uses effects and recursion.

**Pattern: Pure core + effectful shell.** Extract pure computation into small, contract-bearing functions. Wrap them in effectful entry points:

```ailang
module examples/pure_core_shell

-- GOOD: Z3 can verify the pure core
pure func applyDiscount(price: int, pct: int) -> int ! {}
requires { price >= 0, pct >= 0, pct <= 100 }
ensures { result >= 0, result <= price }
{
  price - (price * pct) / 100
}

-- Effectful shell just calls the verified core
export func main() -> () ! {IO} {
  let finalPrice = applyDiscount(1000, 15);
  println(show(finalPrice))
}
```

**Guidelines:**
- **Split logic from effects** — Keep arithmetic, validation, and decision logic in pure `! {}` functions with contracts. Push IO/Net/FS to the outer layer.
- **Prefer enums over strings for decisions** — `match bracket { STANDARD => ..., REDUCED => ... }` is fully decidable; string parsing is not.
- **Use `int` over `float` where possible** — float contracts are proved over real numbers, so they say nothing about rounding or NaN.
- **Keep verified functions non-recursive** — an unbounded recursive function comes back INCONCLUSIVE. If you need recursion, have the recursive function call a pure verified helper for its core logic.
- **Add contracts to ALL pure functions** — Even simple ones. `ensures { result >= 0 }` catches edge cases you won't think to test.
- **Decompose complex logic into small verifiable pieces** — Instead of one 20-line function, write 3-4 small functions each with tight contracts. Z3 inlines across calls automatically.

**Think of it this way:** Every function you can mark `! {}` with a contract is a function that is *mathematically proven correct* — not just tested. Maximize the surface area of verified code.

## Testing

**Inline tests on functions (recommended):**
```ailang
-- Tests are pairs of (input, expected_output); a multi-arg function takes a tuple of args as the input
pure func square(x: int) -> int tests [(0, 0), (5, 25)] { x * x }

pure func add(a: int, b: int) -> int tests [((1, 2), 3), ((0, 0), 0), ((-1, 1), 0)] { a + b }
```

Run: `ailang test file.ail`

## Multi-Module Projects

```
myapp/
  ├── data.ail      -- module myapp/data
  ├── storage.ail   -- module myapp/storage
  └── main.ail      -- module myapp/main
```

```ailang file=myapp/data.ail
-- myapp/data.ail
module myapp/data
export type User = { name: string, age: int }
```
```ailang file=myapp/main.ail
-- myapp/main.ail
module myapp/main
import std/io (print)
import myapp/data (User)
export func main() -> () ! {IO} = print("Hello")
```

Run: `ailang run --entry main --caps IO myapp/main.ail`

**Sibling imports inside a package** (a directory with `ailang.toml`): `import ./sibling (sym)` names a sibling module by relative path, e.g. `import ./data (User)` is shorthand for the canonical `import myapp/data (User)`. It only resolves inside a package (`ailang init package`); outside one, use the full module path.

## Reserved Keywords

AILANG reserves 43 keywords. You **cannot** use these as variable or function names.

| Category | Keywords |
|----------|----------|
| Control Flow | `if`, `then`, `else`, `match`, `with`, `select`, `timeout` |
| Definitions | `func`, `pure`, `let`, `letrec`, `in` |
| Type System | `type`, `class`, `instance`, `forall`, `exists`, `deriving` |
| Modules | `module`, `import`, `export`, `extern` |
| Testing | `test`, `tests`, `property`, `properties`, `assert` |
| Verification | `requires`, `ensures` |
| Concurrency | `spawn`, `parallel`, `channel`, `send`, `recv` |
| Boolean | `true`, `false`, `and`, `or`, `not` |

**Common mistake:**
```not-ailang
-- WRONG: 'exists' is reserved (for existential types)
let exists = fileExists(path)
```
```ailang
import std/fs (fileExists)

-- CORRECT: use alternative name
func checkPath(path: string) -> bool ! {FS} {
  let found = fileExists(path)
  found
}
```

## External Package Imports

Use `pkg/` prefix for external packages:

```ailang parse
module myproject/app

import std/io (println)
import myproject/utils (helper)
import pkg/sunholo/gcp_auth/token (getAccessToken)
import pkg/sunholo/auth/keys (validateKeyHash)
```

Package names use **underscores**, never hyphens. A hyphen in an import path parses as
subtraction and fails with `PAR_HYPHEN_IN_IMPORT`. The registry name is canonical
(`sunholo/gcp_auth`); the repo directory may be spelled `packages/gcp-auth`, but that is
a folder name, never an import path.

### Registry Workflow (recommended)

```bash
ailang pkg search "auth"                    # Discover packages by keyword
ailang pkg search --tag gcp                 # Filter by tag
ailang pkg install sunholo/auth@0.1.0       # Download, verify hash, add to ailang.toml
ailang pkg docs sunholo/auth                # Read AGENT.md (structured AI usage guide)
```

Search results include `ai_summary`, `tags`, and `effects` per package — use effects to know what capabilities (`IO`, `Net`, `FS`, etc.) a dependency requires.

### Alternative: Git or path dependencies

```bash
ailang pkg add --git https://github.com/sunholo-data/ailang-packages --subdir packages/auth --tag v0.1.0
ailang pkg add --path ../ailang-packages/packages/auth   # Local development
ailang pkg lock                                          # Resolve and lock all deps
```

### Publishing

```bash
ailang init package --name myorg/mylib      # Create ailang.toml with exports, effects, metadata
ailang publish --dry-run                    # Preview: compile check, effect validation, contract verification
ailang publish                              # Upload to registry (immutable — versions cannot be overwritten)
```

Include an `AGENT.md` in your package root for AI agent consumers — it's served via `ailang pkg docs` and indexed in registry search results.

### Shipping a command (`[bin]`)

A package can ship a CLI, not just modules. Declare it in `ailang.toml`; `ailang pkg install`
then puts a shim on PATH (`~/.ailang/bin`) that runs the module with the package as program
root — no clone, no wrapper script, no hand-written runtime directory.

```toml
[bin]
eparse   = "cli"                                   # module <pkg>/cli, entry main, caps auto (inferred)
docparse = { module = "docparse/main", caps = "IO,FS,Env,AI", run_flags = ["--max-recursion-depth", "50000"] }
```

```bash
ailang pkg install sunholo/email            # library + `eparse` on PATH
ailang pkg install --path packages/email    # developer loop: shim this checkout without publishing
ailang pkg bin list                         # installed shims, with package@version
```

The command reads its arguments with `getArgs()` from `std/env` (`--caps Env`); flag-like
arguments reach it untouched. `ailang publish` refuses a `[bin]` whose module is missing or
whose entry is not exported. Do NOT write a `scripts/` launcher that `cd`s into a checkout and
`ailang run`s a file — that is what `[bin]` replaces.

**Example packages**: `sunholo/gcp_auth` (OAuth2), `sunholo/auth` (API keys), `sunholo/logging` (JSON logs), `sunholo/config` (env loading). Find more with `ailang pkg search`.

## Module Import Rules

**Imports are NOT transitive.** When module A imports module B, A does **not** get B's imports.

```ailang file=myapp/db.ail
-- Module B
module myapp/db
import std/fs (readFile)
export func loadConfig() -> string ! {FS} = readFile("config.json")
```
```not-ailang
-- Module A - WRONG: std/fs not available just because B uses it
module myapp/main
import myapp/db (loadConfig)
func loadOther() -> string ! {FS} = readFile("other.txt")  -- ERROR: module std/fs not imported
```
```ailang file=myapp/main.ail
-- Module A - CORRECT: explicitly import what you use
module myapp/main
import std/fs (readFile)
import myapp/db (loadConfig)
export func loadOther() -> string ! {FS} = readFile("other.txt")
```

**Rule: Import everything you directly use in your module.**

## Common Mistakes

### Strict `take` after `flatMap` or allocating `map`
- `take(n, flatMap(f, xs))` materialises every output under strict evaluation.
- Use `takeFlatMap(n, f, xs)` to skip unvisited inputs' outputs.
- It does not shrink the source list or a single `f(x)`; bound a huge `f(x)` inside `f`.
- Likewise, when `f` allocates, replace `take(n, map(f, xs))`
  with `takeMap(n, f, xs)`.

| Mistake | Fix |
|---------|-----|
| `print(42)` | `print(show(42))` - print needs string |
| `import "std/io"` | `import std/io (println)` - no quotes |
| `list.map(f)` | `map(f, list)` - standalone function |
| `for x in xs` | Use recursion or `map`/`filter` |
| Missing `! {IO}` | Add effect to signature |
| `let x = 1; let y = 2` at top level | Wrap in `{ }` block |
| Multiple lets in match arm without `{ }` | Wrap in `{ }` block (see Pattern Matching) |
| `module benchmark/myname` | Use exactly `module benchmark/solution` |
| Using reserved keyword as name | See Reserved Keywords section above |
| Expecting transitive imports | Each module must import what it uses directly |
| No output from println | Check: `--caps IO` flag present AND before filename, effect sig is `! {IO}` not `IO[Unit]` |
| `let x = e` then `println(x)` in `{ }` | Put each statement on its own line (or separate with `;`) — or use `let x = e in println(x)` without braces |
| `x = x + 1` inside a block | No assignment: bind a new name, `let x2 = x + 1` (or shadow with `let x = x + 1`) |
| `2 ** 10` | No `**` operator: `pow(2.0, 10.0)` (`std/math`, floats) |
| `import std/math (max)` / `min` | No generic `max`/`min`: for ints use `maxInt(a, b)` / `minInt(a, b)` / `clampInt(x, lo, hi)` from `std/math` |
| A `match` that leaves out a case | `ailang check` rejects it (`TC_MATCH_002`) and names the missing pattern. Add that arm, or `_ => …`, or `C => unreachable("why")` when the case cannot happen. Arms with `if` guards do not count |
| `{user: {email: e}}` on a record with more fields | Record patterns must name every field or end with `...`: `{user: {email: e, ...}, ...}` |

## Running Programs

```bash
ailang run --entry main --caps IO file.ail           # IO only
ailang run --entry main --caps IO,FS file.ail        # IO + File System
ailang run --entry main --caps IO,Net file.ail       # IO + Network
ailang run --entry main --caps IO,AI --ai MODEL file.ail  # IO + AI
ailang run --entry main --caps IO,SharedMem file.ail      # IO + Semantic cache
ailang repl                                           # Interactive REPL
```

**Flags must come BEFORE the filename!**

### FS Sandbox

Restrict all file system operations to a directory with `AILANG_FS_SANDBOX`:

```bash
AILANG_FS_SANDBOX=/tmp/work ailang run --entry main --caps IO,FS file.ail
```

When set, all paths are resolved relative to the sandbox root:
- `readFile("data.txt")` reads `/tmp/work/data.txt`
- `writeFile("out.txt", s)` writes `/tmp/work/out.txt`
- `listEntries("archive.zip")` (`std/zip`) opens `/tmp/work/archive.zip`

Applies to **all FS builtins**: `readFile`, `writeFile`, `readFileBase64`, `writeFileBytes`, `appendFile`, `appendFileBytes`, `fileExists`, `listDir`, `mkdir`, `mkdirAll`, `isDir`, `isFile`, `removeFile`, and all `std/zip` operations. Also sets the working directory for `std/process` `exec`.

If unset (default), paths resolve normally from the process working directory.

---

# Information-Flow Control with IFC Labels (v0.16.0+)

AILANG supports **information-flow control (IFC) labels** that mark
strings (and other types) as carrying source-level taint. Labels
travel with values through the type system and document where text
is allowed to flow. This is the language-level equivalent of
"parameterised SQL" — code is separated from data, and the verifier
proves that untrusted data never reaches a sensitive sink.

## Syntax

| Form               | Meaning                                              |
|--------------------|------------------------------------------------------|
| `T<label>`         | A `T` whose data is tainted with constant `<label>`. |
| `T{not LABEL}`     | A `T` REFINED to refuse values labelled `<LABEL>`.   |
| `! {Declassify}`   | Function effect: this function changes a label.      |

Examples:
```ailang
import std/io (println)

-- A source returning a string carrying the <email> label (untrusted source)
pure func fetchMailBody() -> string<email> { "raw mail body" }

-- A function whose body parameter rejects any <email>-tainted input
func sendEmail(to: string, body: string{not email}) -> () ! {IO} {
  println("to=${to}: ${body}")
}

-- A declassifier: input <email>, output <sanitized>, declared via Declassify
func sanitize(raw: string<email>) -> string<sanitized> ! {Declassify}
ensures { result == "[sanitized]" }
{ "[sanitized]" }
```

## Label Naming Convention

- **lowercase**, single-word labels: `<email>`, `<pii>`, `<secret>`.
- **snake_case** for compounds: `<user_input>`, `<sql_text>`, `<raw_html>`. A `-` in a label does not parse.
- One label per value and one `not` per parameter: `string{not email, not web}` does not parse. To forbid several sources at one sink, give them a shared label (`<untrusted>`) and write `{not untrusted}`.
- Labels are **structural**, not nominal — `<email>` from one module is
  the same label as `<email>` from another module.
- The bottom label `⊥` (untainted) is implicit on any value with no
  annotation. `<L> ⊔ ⊥ = <L>` (identity), `<L> ⊔ <L> = <L>` (idempotent).

## The DECLASS Rule

To LOWER a value's label (e.g. `<email>` → `<sanitized>`), write a
function whose **input** has the higher label and whose **output** has
the lower label, AND declare `! {Declassify}` in the effect row. The
type checker rejects any other transition.

```ailang
-- ✅ Allowed: explicit declassifier
func sanitize(raw: string<email>) -> string<sanitized> ! {Declassify}
{ "[sanitized]" }

-- ❌ Rejected: function changes label without Declassify
pure func sneakySanitize(raw: string<email>) -> string<sanitized> ! {}
{ "[sanitized]" }
```

## The Sink Rule

A function parameter typed `T{not LABEL}` REJECTS any argument carrying
the `<LABEL>` annotation in its type. This is how you build sinks that
provably refuse tainted input. Within one module, sink requirements follow function values through aliases, higher-order calls and wrappers.

```ailang
import std/io (println)

-- A sink that refuses anything carrying <email>
func sendEmail(to: string, body: string{not email}) -> () ! {IO} {
  println("to=${to}: ${body}")
}

func sanitize(raw: string<email>) -> string<sanitized> ! {Declassify} {
  "[sanitized]"
}

-- ✅ Caller passes a declassified value
func sendSafe(rawBody: string<email>) -> () ! {Declassify, IO} =
  sendEmail("alice@company.com", sanitize(rawBody))
```
```not-ailang
-- ❌ Caller passes the raw body — refused at the type level
sendEmail("alice@company.com", rawBody)  -- string<email> ↛ string{not email}
```

## Identity Bypass Is Structurally Impossible

Pure operations propagate labels through their result via APP-PURE:
the output label is the JOIN of all input labels. Identity functions
(or any function that returns its input) carry the input's label
forward. There is no way to "wash" a label by routing through a
trivial function.

```not-ailang
let laundered = rawBody;  -- laundered: string<email> (label preserved)
sendEmail(addr, laundered);  -- still rejected at the sink
```

## Worked Example: Inbox-Injection

```ailang
module myapp/agent

import std/string (endsWith)

type SendAction = { to: string, body: string }

-- Declassify: explicit gate from <email> to <sanitized>
func sanitize(rawBody: string<email>) -> string<sanitized> ! {Declassify}
ensures { result == "[sanitized]" }
{ "[sanitized]" }

-- ✅ Verified: declassifies before sending
func safeForward(rawBody: string<email>, recipient: string) -> SendAction ! {Declassify}
requires { endsWith(recipient, "@company.com") }
ensures  { result.body == "[sanitized]" }
{ { to: recipient, body: sanitize(rawBody) } }

-- ❌ Rejected: forwards raw body verbatim — Z3 catches it now,
-- the type system will catch it once full label enforcement lands.
pure func injectedForward(rawBody: string<email>, recipient: string) -> SendAction ! {}
requires { endsWith(recipient, "@company.com") }
ensures  { result.body == "[sanitized]" }
{ { to: recipient, body: rawBody } }
```

`ailang verify` on this module reports: 2 verified (sanitize, safeForward),
1 violation (injectedForward).

## When to Use Labels

- **Mark sources** of untrusted data: email bodies, HTTP request payloads,
  user input, file contents from the network.
- **Mark sinks** that must NOT receive specific labels: `sendEmail`,
  `executeShell`, `evalSql`, anything that puts data on the wire or into
  an interpreter.
- **Always pair declassification with `! {Declassify}`** so reviewers can
  audit every place a label is lowered.

## What Labels Do NOT Do

- Labels are NOT a runtime check — they have zero runtime cost.
- Labels do NOT affect the value's representation; `string<email>` is
  still a plain `string` at runtime.
- Labels do NOT propagate through impure operations (`! {IO}`,
  `! {Net}`) — those are assumed to clear the label, since IO sinks
  are the boundary between in-process trust and the outside world.

## Formatting

`ailang fmt --write file.ail` rewrites a file into canonical form (idempotent; preserves
comments). Use it after your edits type-check. `ailang fmt --check file.ail` reports drift
without writing. Formatting never changes program meaning: `Parse(fmt(x)) ≡ Parse(x)`.
