---
sidebar_position: 4
title: Module System
description: Code organization, imports, and exports in AILANG
reviewed: 2026-11-26
reviewBy: 2027-05-26
---

# Module System

AILANG uses a module system for code organization, with explicit imports and exports for clear dependencies.

## Module Declaration

Every AILANG file should declare its module path:

```ailang
module examples/math

-- Module contents follow...
```

The module path should match the file path relative to the project root:
- File: `examples/math.ail`
- Module: `module examples/math`

### Relaxed Module Matching

For quick prototyping, you can disable strict path matching:

```bash
# Flag
ailang run --relax-modules --caps IO --entry main temp.ail

# Environment variable
AILANG_RELAX_MODULES=1 ailang run --caps IO --entry main temp.ail
```

Files in temp directories (`/tmp/`, `/var/folders/`) auto-relax with a warning.

## Imports

### Import Syntax

AILANG has three import forms — each for a different scope:

```ailang parse
-- Standard library
import std/io (println, print)
import std/fs (readFile, writeFile)

-- External package (from dependencies in ailang.toml)
import pkg/sunholo/firestore/client (getDoc, setDoc)

-- Intra-package sibling (same package, resolved in module namespace)
import ./plan (Plan, lookupPlan)
import ./sub/helpers (validate)
```

**Rule of thumb**: `./` for local siblings, `pkg/` for external deps, `std/` for stdlib.

`./` resolves in module namespace: if current module is `a/b/c`, then `./d` means `a/b/d`. Interfaces and hashes always use canonical paths.

### Basic Imports

Import specific symbols from a module:

```ailang
module examples/basic_imports

import std/io (println, print)
import std/fs (readFile, writeFile)

export func main() -> () ! {IO, FS} {
  println("Reading file...");
  let content = readFile("data.txt");
  println(content)
}
```

### Import Aliasing

Rename modules on import to avoid conflicts:

```ailang
module examples/import_alias

import std/io (println)
import std/list as List

export func main() -> () ! {IO} {
  let xs = [1, 2, 3];
  println(show(List.length(xs)));          -- 3
  println(show(List.map(\x. x * 2, xs)))   -- [2, 4, 6]
}
```

### Symbol Aliasing

Rename individual symbols on import:

```ailang
module examples/symbol_alias

import std/io (println)
import std/list (length as listLength, map as listMap)

export func main() -> () ! {IO} {
  let xs = [1, 2, 3];
  println(show(listLength(xs)));           -- 3
  println(show(listMap(\x. x * 2, xs)))    -- [2, 4, 6]
}
```

Constructors can be aliased too, which resolves a clash between two modules' same-named constructors. The alias works in patterns and expressions and matches the original constructor; the original name stays available unless something else in scope already uses it:

```ailang
import std/option (Option, Some as S, None as Nada)

func describe(x: Option[int]) -> int = match x { S(v) => v, Nada => 0 }
```

A constructor pattern must name a constructor that is declared in the module,
imported, or defined by a loaded module. Anything else (a typo, or an alias that
was never written in an import) is rejected with `TC_MATCH_001` instead of
compiling to an arm that can never match.

### Combined Aliasing

Use both module and symbol aliasing together:

```ailang
module examples/combined_alias

import std/io (println)
import std/list as L (map, filter)

export func main() -> () ! {IO} {
  let xs = [1, 2, 3, 4, 5];

  -- Direct access to map and filter
  let doubled = map(\x. x * 2, xs);
  let evens = filter(\x. x % 2 == 0, doubled);

  -- Qualified access to other functions
  println(show(L.length(evens)))  -- 2
}
```

### Resolving Name Conflicts

When two modules export the same name, qualify them with module aliases:

```ailang parse
-- Both modules have a 'parse' function
import json/parser as JsonParser
import xml/parser as XmlParser

func parseInput(format: string, data: string) -> Result[Data, string] {
  match format {
    "json" => JsonParser.parse(data),
    "xml" => XmlParser.parse(data),
    _ => Err("Unknown format")
  }
}
```

### Imports, Local Definitions and Shadowing

A module may not import a name explicitly **and** define it at module level. Explicit
means a selective import (`import M (tick)`), an aliased symbol (`import M (f as tick)`),
or the selective list of a module alias (`import M as L (tick)`); the module-level
definition can be a `func`, a `let`, or an ADT constructor. A bare `tick` would be
ambiguous, so this is error [MOD015](errors/mod015.md).

```ailang parse
import std/list (map)
func map(f: int -> int, xs: [int]) -> [int] = xs  -- Error MOD015
```

Fix by aliasing the import (or renaming your local function):

```ailang
import std/list (map as listMap)
func map(f: int -> int, xs: [int]) -> [int] = listMap(f, xs)
```

What is allowed:

- **Lexical binders shadow imports.** A function parameter, `let`, or match binder with an
  imported name refers to the binder inside its scope (`\map. map + 1` is fine).
- **A module alias binds no bare names.** `import std/list as List` next to your own `map`
  is fine — the library's is `List.map`. AILANG has no wildcard import that would bring
  unlisted names into bare scope.
- **Local types win over imported types** of the same name (types are a separate namespace).

## Import Transitivity

**Imports are NOT transitive in AILANG.** When module A imports module B, A does **not** automatically get access to B's imports.

```ailang file=myapp/db.ail
module myapp/db
import std/fs (readFile)
export func loadConfig() -> string ! {FS} = readFile("config.json")
```

```ailang file=myapp/main.ail
module myapp/main
import std/io (println)
import std/fs (readFile)        -- Required! Not inherited from myapp/db
import myapp/db (loadConfig)

export func main() -> () ! {IO, FS} {
  let config = loadConfig();
  let extra = readFile("other.txt");
  println("${config}${extra}")
}
```

**Why?** Explicit imports prevent hidden dependencies and ensure each module clearly declares what it uses.

A missing import is a check-time error that names the fix:

```text
undefined variable: fileExists at myapp/main.ail:6:16 — add `import std/fs (fileExists)`
```

### The implicit Option/Result prelude

One exception, and exactly six names: `Option`, `Some`, `None` (from `std/option`) and `Result`,
`Ok`, `Err` (from `std/result`) are in scope in **every** module without an import — library
modules too, as well as entry modules. Nothing else is implicit:

- their helper functions (`map`, `getOrElse`, `mapErr`, …) still need an import
  (`import std/option (map)`);
- `println` is available without import in entry modules only; a library module that calls it
  needs `import std/io (println)`;
- standard-library modules (`std/*`) and a file of top-level expressions do not get the six;
- a library module whose code names none of them (a comment or a string's text does not count)
  does not load `std/option`/`std/result` at all.

They have the lowest precedence:

- an import from `std/option` or `std/result` replaces that implicit import, so
  `import std/option (Option, Some, None)` remains valid and changes nothing (no warning);
- an explicit import of another type's constructor (`import lib/q (Q, Some)`) wins for that name;
- a module that declares a prelude type or constructor itself (`type Option[a] = Some(a) | None`,
  `type Opt = Some(int) | Nil`) does not get that prelude module at all (`None` is then not in
  scope unless it declares it).

A library that matches, without importing its type, a constructor of another module's type that
happens to be called `Ok`, `Err`, `None` or `Some` gets the prelude's constructor instead (an
arity or foreign-constructor error). The error names the fix — import that type with its
constructors, e.g. `import lib/st (Status, Err, Ok, Pending)`.

## Exports

### Exporting Functions

Use `export` to make functions available to other modules:

```ailang
module math/utils

-- Exported: available to importers
export func add(x: int, y: int) -> int {
  x + y
}

-- Not exported: private to this module
func helper(x: int) -> int {
  x * 2
}

-- Can use private functions internally
export func double(x: int) -> int {
  helper(x)
}
```

### Exporting Types

Export type definitions:

```ailang
module data/option

-- Export type and constructors
export type Option[a] = Some(a) | None

-- Export functions that work with the type
export func map[a, b](f: a -> b, opt: Option[a]) -> Option[b] {
  match opt {
    Some(x) => Some(f(x)),
    None => None
  }
}
```

### Re-exporting Imports

Use `export import` to make listed names from another module part of this module's exports.
They keep their original identity, and `as` renames them:

```ailang parse
module shapes/api
export import shapes/core (Shape, Circle, Square as Box, area)
```

See [Re-exports](/docs/reference/language-syntax#re-exports-export-import) for the rules and the
[runnable facade example](https://github.com/sunholo-data/ailang/tree/dev/examples/runnable/reexport_facade).

## Standard Library

The [Stdlib Index](/docs/reference/stdlib) lists every module with its purpose and capability.
Run `ailang docs std/<module>` for signatures, or `ailang docs prelude` for the names that need no import.

## Entry Points

### Main Function

Modules can define entry points:

```ailang
module examples/hello

import std/io (println)

export func main() -> () ! {IO} {
  println("Hello, World!")
}
```

Run with:
```bash
ailang run --caps IO --entry main examples/hello.ail
```

### Custom Entry Points

Any exported function with zero or one parameter can be an entry point:

```ailang
module examples/calc

import std/io (println)

export func factorial(n: int) -> int {
  if n <= 1 then 1 else n * factorial(n - 1)
}

export func main() -> () ! {IO} {
  println(show(factorial(10)))
}
```

```bash
# Run main
ailang run --caps IO --entry main examples/calc.ail

# Run factorial directly with a JSON argument (pure function, no caps needed)
ailang run --entry factorial --args-json 10 examples/calc.ail
```

## Module Organization

### Recommended Structure

```mermaid
flowchart LR
    ROOT["project/"] --> SRC["src/"]
    ROOT --> TESTS["tests/test_math.ail\n(module tests/test_math)"]
    ROOT --> EX["examples/demo.ail\n(module examples/demo)"]
    SRC --> MAIN["main.ail\n(module src/main)"]
    SRC --> UTILS["utils/{math,strings}.ail\n(module src/utils/...)"]
    SRC --> DATA["data/{types,json}.ail\n(module src/data/...)"]
```

### Circular Dependencies

AILANG does not allow circular imports (`module a` importing `b` while `b` imports `a` fails module loading). Extract shared types or helpers into a third module imported by both.

## REPL vs File Modules

### REPL Mode

In the REPL, you can use imports interactively:

```ailang repl
ailang> import std/list (map)
ailang> map(\x. x * 2, [1, 2, 3])
[2, 4, 6]
```

### File Mode

Files require module declarations:

```ailang
module scratch/test

import std/io (println)
import std/list (map)

export func main() -> () ! {IO} {
  println(show(map(\x. x * 2, [1, 2, 3])))
}
```

## Related Resources

- [Language Syntax](/docs/reference/language-syntax) - Complete syntax reference
- [Effect System](/docs/reference/effects) - Capabilities and effects
- [Getting Started](/docs/guides/getting-started) - Installation and first program
- [Module Execution](/docs/guides/module_execution) - Running modules
