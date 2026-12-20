---
sidebar_position: 4
title: Third-Party Mentions & Related Languages
description: Independent talks, benchmarks, directories, writeups, and peer AI-native programming languages referencing or working alongside AILANG.
reviewed: 2026-12-21
reviewBy: 2027-03-21
---

# Third-Party Mentions & Related Languages

AILANG sits inside a fast-growing ecosystem of programming languages, benchmarks, and research projects exploring how compilers and type systems should adapt when coding agents write most code. This page collects independent talks, benchmarks, writeups, and peer languages from around the community.

For AILANG's own runs on external benchmarks (EsoLang-Bench, PyLang, Tessera, PLE-Bench), see [Third-Party Benchmarks](../benchmarks/third-party.md). For academic foundations, see [Citations & Bibliography](./index.md).

---

## Independent Talks & Benchmarks

### FP Matsuri 2026 — 10-Language LLM Benchmark

- **Source:** [Nymphium/slides (`fp_matsuri_2026/src/benchmark.tex`)](https://github.com/Nymphium/slides/blob/main/fp_matsuri_2026/src/benchmark.tex)
- **What it measured:** Claude Code (`opus-4.8`) implementing arithmetic and a red-black tree (5 runs per cell) across six human-oriented languages (Ruby, JavaScript, TypeScript, Haskell, Rust, OCaml) and four LLM-oriented languages (MoonBit, AILANG, Nexus, Zerolang).
- **Published highlights for AILANG (red-black tree):**
  - Solved **5/5** (`pass@1`: **3/5**), average **1.4** attempts, **132 LOC** (shortest among the four LLM-oriented languages; zero wrong answers across all trials).
  - Median **55.1k** tokens (vs. 96.0k for Nexus and 157.8k for Zerolang; MoonBit took 11.6k by riding Rust pretraining with 0 doc reads).
  - The speaker's headline engineering takeaway: reading AILANG's 89 KB teaching prompt accounted for **20–40% of total tokens** — prompt-caching it brings AILANG into ~3× MoonBit, leaving only the net verification-loop retries.

### VeraBench

- **Source:** [aallan/vera-bench](https://github.com/aallan/vera-bench) ([PR #70: Add AILANG as a baseline target language](https://github.com/aallan/vera-bench/pull/70))
- **What it is:** The benchmark suite for LLM code generation in [Vera](https://veralang.dev/), which added AILANG as a baseline target language alongside Vera.

---

## Directories, Writeups & Model Tracking

| Source | What it covers |
| --- | --- |
| [Ted Neward — Research Digital Garden](https://github.com/tedneward/Research/blob/main/content/languages/ailang.md) | Independent profile of AILANG's Hindley–Milner + capability-effect design, verification-camp positioning, and no-loops thesis. |
| [Agent Languages Directory (`agentlanguages.dev`)](https://github.com/aallan/agentlanguages/blob/main/src/content/languages/ailang.md) | Community catalog of programming languages designed for AI agents, maintained by Alasdair Allan (`aallan`). |
| [Awesome AI Programming Languages](https://github.com/robertdevore/awesome-ai-programming-languages) | Curated index of programming languages, DSLs, and programming models for AI-native software development. |
| [Three Camps, Alike in Dignity](https://negroniventurestudios.com/2026/05/20/three-camps-alike-in-dignity/) | Negroni Venture Studios taxonomy grouping AI-native languages into syntactic, verification, and orchestration camps (May 2026). |
| [Radar HuggingFace Dataset](https://github.com/686f6c61/radar-huggingface-dataset/blob/main/data/sunholo/ailang-gemma-4-12b.md) | Automated Spanish-language HuggingFace model cards indexing [`sunholo/ailang-gemma-4-12b`](https://huggingface.co/sunholo/ailang-gemma-4-12b) and its MLX 4-bit variant. |

---

## Peer AI-Native Languages

Several independent projects are tackling adjacent parts of the same design space — typed effects, SMT verification, canonical syntax, and agent-first toolchains. Descriptions below summarize each project's own public documentation:

| Language | Maintainer / Link | Focus |
| --- | --- | --- |
| **Vera** | [aallan/vera](https://github.com/aallan/vera) · [veralang.dev](https://veralang.dev/) | Mandatory `requires`/`ensures`/`effects` on every function, row-polymorphic algebraic effects (`handle[State<T>]`/`handle[Exn<E>]`), Z3 verification with compiled WASM runtime-check parity, and type-namespaced De Bruijn indices (`@Int.0`). Targets WebAssembly and WASI Preview 2. |
| **Sakura Lang** | [icantcodefyi/sakuralang](https://github.com/icantcodefyi/sakuralang) · [sakuralang.com](https://www.sakuralang.com) | Effect rows (`! {Ledger, Fail<...>}`), runtime `[permissions]` in `sakura.toml` (`fs.read`, `fs.write`, `net`, `env`), algebraic effect handlers for deterministic testing, and Z3/`cvc5` contract proofs. Targets JS, WebAssembly, and experimental Cranelift native. |
| **Truss** | [finiteloop/truss](https://github.com/finiteloop/truss) | Borrowed-resource effects, `requires`/`ensures`/`terminates` checked by its own proof checker with replay files (`package.proof`), and Lean audits of compiler rules. Self-hosting native compiler. |
| **Silk** | [silklang.org](https://silklang.org/) | Separate error and requirement rows (`! Err ? &mut Random`), swappable effect providers ("every effect has a stand-in"), and native/WASI compilation. |
| **Blood** | [blood-lang.org](https://blood-lang.org/) | `needs { Fs, Clock }` effect declarations, compile-time `provide` handlers (including fault injection), refinement types, and linear types. Native and WebAssembly. |
| **Rattle** | [anthropics/rattle](https://github.com/anthropics/rattle) | Research preview proving system-call allowances and verified O3 machine-code lowering in AnTT (cubical dependent type theory) against a formal x86-64/Linux model. |
| **Kōdo** | [rfunix/kodo](https://github.com/rfunix/kodo) | Z3-verified contracts, linear ownership, intent blocks, and compiler-enforced authorship/confidence policies (`@authored_by`, transitive `@confidence`, `@reviewed_by`). Compiles to native via Cranelift/LLVM. |
| **LotML** | [protonspy/lotml](https://github.com/protonspy/lotml) | Python-aligned syntax with static types checkable on partial prefixes (`lotml check --prefix`), errors as values, value semantics, LSP/MCP tooling, and CPython + LLVM targets. |
| **Metal** | [ParkerrDev/metal-lang](https://github.com/ParkerrDev/metal-lang) | Near-assembly pure functions with separately maintained SMT specs/laws, JSON counterexamples, bounded program synthesis, and x86-64/aarch64/WASM targets. |
| **MoonBit** | [moonbitlang.com](https://www.moonbitlang.com/) | Rust-influenced language and toolchain with semantics-aware agent tooling and fast WebAssembly/native compilation. |
| **Aver** | [averlang.dev](https://averlang.dev/) | Lean 4 proofs, `verify` blocks, and structured `decision` blocks for agent-authored code. |
| **Zero** | [vercel-labs/zerolang](https://github.com/vercel-labs/zerolang) | Single canonical form and structured machine-readable diagnostics for coding agents. |

---

## Corrections, Additions & Removal

Every listing here links to public upstream repositories and summarizes each project's own documentation. If you would like to add an independent talk, benchmark, or project — or correct, update, or remove a listing — please [open an issue](https://github.com/sunholo-data/ailang/issues) and we will update it promptly.
