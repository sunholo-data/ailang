---
reviewed: 2026-12-29
reviewBy: 2027-06-29
---

# AILANG Implementation Status

[GitHub Releases](https://github.com/sunholo-data/ailang/releases/latest) has the current version and the [CHANGELOG](https://github.com/sunholo-data/ailang/blob/main/CHANGELOG.md) says what changed in each one. This page lists what is shipped. For what may change in a `1.x` release, see the [Stability Promise](/docs/reference/stability).

## Core Language

| Component | Status | Notes |
|-----------|--------|-------|
| **Syntax & modules** | Complete | [Language syntax](/docs/reference/language-syntax), imports, exports, re-exports |
| **Type system** | Complete | Hindley-Milner, row polymorphism, built-in type classes, nominal ADTs, exhaustive `match` |
| **Effects** | Complete | Checked effect rows, runtime capabilities and budgets: [Effects reference](/docs/reference/effects) |
| **[Bytecode VM](/docs/guides/bytecode-vm)** | Complete | The default engine for `run`, `test`, `serve-api`, the REPL and the browser build. `ailang run` also compiles busy functions that only calculate to machine code |
| **Reference evaluator** | Deprecated | `--evaluator` still works, with a notice. A later release removes it |
| **REPL** | Complete | History, completion, type and effect inspection: [commands](/docs/reference/repl-commands) |
| **Go emitter** | Removed | Use `ailang run`; see [Go interop](/docs/guides/go-interop) |

## Tooling for AI

| Feature | Status | Notes |
|---------|--------|-------|
| **Tests** | Complete | Inline `tests [...]`, `test` blocks and properties: [Testing](/docs/guides/testing) |
| **Structured errors** | Complete | `--json`, error codes, `check --fix` and LSP code actions |
| **Semantic inspection** | Complete | `ailang inspect` (`--format=agent`, `--json`) |
| **JSON deriving** | Complete | `deriving (Json)` for monomorphic records and sum ADTs |
| **Error propagation** | Complete | `let x = expr?` for `Result` and `Option` |
| **Teaching prompt** | Complete | `ailang prompt`, also [on this site](/docs/prompts/current) |
| **Semantic caching** | Complete | SimHash and neural embeddings: [how-to](/docs/guides/semantic-caching-how-to) |

## Verification

| Feature | Status | Notes |
|---------|--------|-------|
| **Contracts** | Complete | `requires`, `ensures` and bounded `forall`, proved by `ailang verify` with Z3 or checked at run time with `--verify-contracts` |
| **Recursion** | Bounded | Induction covers list tails and countdowns. Other recursion is unrolled and can end `inconclusive` |
| **Integer overflow** | Opt-in | `--int-model=int64` |

The [Contracts guide](/docs/guides/contracts) has the encodable fragment and the exit codes.

## Not Implemented

[Known Limitations](/docs/reference/limitations) lists the known gaps with their workarounds. The [Roadmap](/docs/roadmap) lists what is planned.
