---
reviewed: 2027-01-02
reviewBy: 2027-04-02
---

# Go Interop Guide

Call AILANG from a Go application by starting `ailang run` as a child process, or by importing `pkg/embed`. Both run programs on the [bytecode VM](./bytecode-vm.md).

| Approach | Use it for | Effects |
|---|---|---|
| **Child process (`ailang run`)** | Simulations, game logic, hosts in any language | Granted with `--caps` |
| **Embedding (`pkg/embed`)** | Transforms, config DSLs and scripting inside a Go process | None from outside the `ailang` module |

> **The Go emitter (`ailang compile --emit-go`) has been removed.** Use one of these instead.

## Child process (`ailang run`)

Start the AILANG program as a child process and exchange newline-delimited JSON over stdin/stdout:

```bash
ailang run --quiet --package-dir sim --caps IO --entry main sim/ship.ail
```

Pass `--strict-bytecode` in CI so any construct unsupported by the VM fails rather than falling back to the evaluator.

Because this command passes `--package-dir`, `--caps` must cover the entry's whole declared effect row (`--caps IO` works for a `main` that declares only `! {IO}`). Otherwise the run is refused before it starts with `E_CAPS_MISSING`. Without `--package-dir`, an explicit `--caps` may be narrower than the row (see [Security Model](/docs/reference/security-model)).

## Embedding (`pkg/embed`)

Use v1.7.0 or later and pin an exact version: AILANG's Go packages are [not covered by the 1.x promise](/docs/reference/stability#go-packages).

```ailang
-- transforms/event_formatter.ail
module transforms/event_formatter

import std/list (length)
import std/string (length as strlen, substring, split)

export pure func truncate(text: string, maxLen: int) -> string =
  if maxLen == 0 || strlen(text) <= maxLen
  then text
  else "${substring(text, 0, maxLen)}..."

export pure func countWords(text: string) -> int =
  length(split(text, " "))
```

```go
package main

import (
    "fmt"
    "log"

    "github.com/sunholo-data/ailang/pkg/embed"
)

func main() {
    engine := embed.New(".") // the directory that contains transforms/
    defer engine.Close()

    result, err := engine.Call("transforms/event_formatter", "truncate",
        "The quick brown fox jumps over the lazy dog", 20)
    if err != nil {
        log.Fatal(err)
    }
    text, err := embed.ToString(result)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(text) // The quick brown fox ...
}
```

### Engine API

`embed.Value` is the type of an AILANG value.

| Function | Purpose |
|---|---|
| `embed.New(basePath)` | Create an engine that finds modules under `basePath` |
| `embed.NewForModule(modulePath)` | Find the base directory (`AILANG_PROJECT_ROOT`, or the working directory and its parents) and load the module |
| `engine.Call(module, func, args...)` | Load the module if needed, convert the arguments and return an `embed.Value` |
| `engine.CallJSON(module, func, input)` | Pass one JSON value as the only argument and return the result as JSON |
| `engine.Eval(code)` | Evaluate an expression such as `1 + 2` |
| `engine.Load(module)` | Compile a module before its first call |
| `engine.ListExports(module)` / `engine.HasExport(module, name)` | Inspect a loaded module |
| `engine.InvalidateModule(module)` | Recompile a changed module, and those that import it, on the next call |
| `engine.Close()` | Release the engine |

### Value conversion

`Call` converts Go arguments. Use an extractor for a result of a known type, or `embed.ToGo(v)` for any other.

| Go type | AILANG type | Extractor |
|---|---|---|
| `nil` | `()` | `embed.IsUnit(v)` |
| `bool` | `bool` | `embed.ToBool(v)` |
| `int*` / `uint*` | `int` | `embed.ToInt(v)` |
| `float32` / `float64` | `float` | `embed.ToFloat(v)` |
| `string` | `string` | `embed.ToString(v)` |
| `[]byte` | `bytes` | `embed.ToBytes(v)` |
| `[]T` | `[T]` | `embed.ToList(v)` |
| `[N]T` | `Array[T]` | `embed.ToGo(v)` |
| `map[string]T` / `struct` | `{...}` (record) | `embed.ToRecord(v)` |

A struct field's whole `json` tag becomes the AILANG field name, so leave out options such as `,omitempty`. Arguments are checked against the function's declared types, so a mismatch is an error such as `argument 1: expected int, got string`.

### Behaviour to know about

- **Effects:** granting a capability needs a type that only the `ailang` module can import. From another module, call functions that need no capability, and use `ailang run` or [`serve-api`](./serve-api.md) for the rest.
- **Concurrency:** one engine serves calls from many goroutines at once.
- **`exit(code)`:** the host keeps running. `Call` returns an `*embed.ExitError` with the code, also for `exit(0)`.
