# AI-native language landscape (living tracker)

**Owner:** Mark · **Started:** 2026-12-15 · **Last updated:** 2027-01-02

This tracks the languages built for agent-written code that appear alongside AILANG. The
[May 2026 survey](implemented/v0_22_0/m-three-camps-language-survey.md) is a frozen snapshot from
20 May. This page is the one we keep up to date. Add a row whenever a new language appears.
Re-check a row whenever its language ships something that changes a column.

**How to add a language.** Read the language's own site or repo, not commentary about it. Fill
every column, and write *not stated* where the source says nothing; never fill a column by
guessing. Put the date you read it in **Seen**. Comparisons with AILANG belong in the notes.
Before claiming anything about AILANG, check it against the AILANG docs.

## Why we track effects in three layers

Typed effects are now the most common feature across these languages (Mark, 2026-12-15:
"we do seem to converge to similar ideas"). Two languages can show the same `effects { ... }`
syntax and still differ underneath, so each row records three separate layers:

| Layer | Question | Why it matters |
|---|---|---|
| **E1 Declare** | Are effects in the type, and does the compiler check them? | Lets a reader, human or model, see what code may do without reading its body. |
| **E2 Grant** | Must the runtime grant a capability before the effect can happen? | E1 alone is cheap: code can declare whatever it needs. Only E2 actually limits authority. |
| **E3 Handle** | Can code swap or intercept an effect's implementation (mocks, fault injection)? | Tests, sandboxing and determinism without separate host tooling. |

## Tracker

Camp follows the [three-camps post](https://negroniventurestudios.com/2026/05/20/three-camps-alike-in-dignity/):
Syn = syntactic, Ver = verification, Orch = orchestration. Languages that arrived after the
post are assigned a camp by us.

### Reference row

| Language | E1 Declare | E2 Grant | E3 Handle | Contracts / proof | Notes |
|---|---|---|---|---|---|
| **AILANG** | ✅ `func f() -> T ! {IO, FS}`, effect rows, `pure func` | ✅ `--caps IO,FS` / `--policy`, plus per-call budgets (`@limit`, `@min`) | ⚠️ Only at the host level: `--ai-stub`, `--ai-stub-fixtures`. Code cannot install its own handler | ✅ `requires`/`ensures`, checked by Z3 (`ailang verify`) | Docs: `docs/docs/reference/effects.md`. Alongside Sakura Lang (added 2026-12-21), enforces E2 at runtime; AILANG uniquely adds per-call `@limit`/`@min` budgets. |

### New since the survey (December 2026)

| Language | By | Seen | Camp | E1 Declare | E2 Grant | E3 Handle | Contracts / proof | Built for agents? | Status |
|---|---|---|---|---|---|---|---|---|---|
| [Truss](https://github.com/finiteloop/truss) | Bret Taylor (`finiteloop`) | 2026-12-15 | Ver | ✅ `effects { read(x), write(y), write_stdout }`, tied to borrowed resources and host channels. The `preserves_stdout` check covers the whole call graph | Not stated. Host calls go through `external function`, checked against the target's audited operations at build time; `truss verify --image` runs after linking | Not stated. Providers are chosen per package with `bind X to provider`, which is dependency injection, not a handler | ✅ `requires`/`ensures`/`old`/`terminates`, checked by its own proof checker with replay files (`package.proof`), not Z3. Claims verified code generation. Lean audits of compiler rules | **Yes**: "designed for agent-written software", "optimize for human verification". Ships `AGENTS.md` | Prototype. First commit 2026-11-30. Self-hosting from a Rust bootstrap. Native code. Apache-2.0 |
| [Silk](https://silklang.org/) | "Julia" (`silk-lang`) | 2026-12-15 | Ver/Syn | ✅ `effect fn f() -> A ! Err ? &mut Random \| &mut Logger`. Errors and requirements are tracked as separate rows. A requirement nobody provides is a compile error. Even the allocator is a requirement | Not for the language's own effects: providers are passed in from `main`. Separately, `silk.system.sandbox` can launch a child process under an OS sandbox | ✅ Swap the provider (e.g. `Always42Random`). "Every effect has a stand-in". Errors handled with `catch`/`retry`/`timeout`. Handlers cannot resume, so these are not algebraic effects | Not stated | **Partly**: "includes agents". One way to write a thing, `silk check`, documented error codes, `/llms.txt` | Alpha 0.1.0-dev.123 (2026-12-09). Earliest build 2026-10-19. Self-hosting. Native and WASI. Influences: Effect-TS, Rust, Zig |
| [Blood](https://blood-lang.org/) | anomaly (`anomalyco`) | 2027-01-02 | Ver | ✅ `fn page_size() -> u64 needs { std.sys.Fs }`, with errors in a separate `fails { E }` list. An effect missing from the list is a compile error | ⚠️ At compile time, per package. Fetched packages get no host access by default, and `blood check` refuses what you have not listed in `caps` and `grants`. No run-time enforcement is described in its packages guide or security policy. `allow_ffi` "is not a sandbox" (`SECURITY.md`) | ✅ `provide` swaps in a handler at compile time (`MemFs`, `Clock.Fixed`, `Tasks.Deterministic`). `std.sim` replays power loss at each file operation | ⚠️ Refinement types. `requires`/`ensures` "are checked while the program runs. They are not proofs" (`SECURITY.md`). Separately, the `verify` library checks every reachable state of a finite model and can return `Proved` for that model. Property tests with shrinking. No solver stated | **Partly**: the README never says so, but it ships `skills/blood/SKILL.md` and `llms.txt`, and the homepage's first install option is a prompt for an agent | Public since 2026-12-22. v0.0.30 (2027-01-01), "early pre-alpha", no backward compatibility before 1.0, no outside pull requests. MIT. 38,475 stars. Self-hosting. Native and WASM. 100 top-level first-party package folders, no central registry |
| [Rattle](https://github.com/anthropics/rattle) | Anthropic (`anthropics`) | 2026-12-18 | Ver | ⚠️ Not in the type. Function marks (`#[total]`, `#[never_panics]`, `#[unconfined]` for any IO), IO contracts over the system-call log (`requires io`/`ensures io`/`always io`), and per-function or per-module limits (`limited_to`, `specs/Allows.antt` with `no_more`, `allocations`, `calls_named [ "openat", "close" ]`). All are discharged by proof. The README itself says "each statement has its own mechanism" and lists unifying them as an open question | Not at run time. The limits are **proved**, and `main`'s limit on system calls, panics and heap abort is part of the program's theorem, down to the x86 bytes. Nothing enforces it when the binary runs, and the theorem assumes a well-behaved Linux and processor (no debugger, no `/proc` self-writes) | Not stated. There is no effect system with handlers. Foreign functions take their contract as an axiom | ✅ `requires`/`ensures`/ghost fields/loop invariants in AnTT, its own cubical dependent type theory (not Z3, not Lean). Proofs are handwritten with tactics (`grind_qf`, a default tactic). The MIR has formal semantics, and a verified O3 backend proves each lowering preserves it, against a formal x86 and Linux model. Source-to-MIR lowering is trusted | **Yes**: "when LLMs write most code". AnTT is "designed for large-scale verification projects consisting primarily of agent-authored code". Ships `AGENTS.md` and two Agent Skills (`rattle`, `antt`). The threat model assumes a proof author who is "careless or looking for a shortcut". No evaluation of models writing Rattle was found in its READMEs or threat model | Research preview: "Not maintained and not accepting contributions". Released 2026-12-17 as one commit. Rust-like syntax, borrow checker and linear types. x86-64 Linux only, built with Bazel; building the compiler takes hours. Bootstrapped from AnTT. Demos: a verified zlib (about 1.5x libdeflate), an expression compiler, a ray tracer. Apache-2.0 |
| [Vera](https://github.com/aallan/vera) | Alasdair Allan (`aallan`) | 2026-12-20 | Ver | ✅ Mandatory `effects(pure)` or `effects(<IO, Http, Inference, DB, State<T>, Exn<T>, Async, HttpServer, Random, Diverge>)` on every function (row-polymorphic algebraic effects, `vera effects --json`). Recursive functions require a `decreases` termination measure or `Diverge` (`E137`) | ⚠️ WebAssembly host-import boundary ("no ambient capabilities"): `vera run` runs on Wasmtime with `VERA_*` env vars for DB/LLM providers; `--target wasi-p2` delegates capability grants to the WASI Preview 2 host. No CLI `--caps` or per-call effect budgets stated | ✅ In-language `handle[State<T>]` and `handle[Exn<E>]` blocks discharge local state and exception effects so callers stay pure; host effects (`IO`, `Http`, `Inference`, `DB`, `Random`) dispatch via WASM host imports (no user-defined handlers for host IO effects stated) | ✅ Mandatory `requires`/`ensures` on every function, refinement types `{ @T \| predicate }`, and `decreases`. Three-tier Z3 verification (static, `assert`/lemma-guided, runtime fallback); compiled WASM retains runtime checks (`E541` verifies every claimed check is present in the binary; `E543` discloses unlowerable contracts). Synthesises zero-divisor (`E526`), array-bounds (`E527`), and `INT_MIN / -1` (`E528`) obligations, plus literal-provenance SQL (`E207`) | **Yes**: "a programming language designed for LLMs to write". Type-namespaced De Bruijn indices (`@Int.0`, `@Int.1`) eliminate variable names; one canonical form; natural-language fix errors; warm incremental verification (`obligations/`); LSP + VS Code extension. No published LLM-writing-Vera benchmark results found in `README.md`/`DESIGN.md` | v0.2.11 (2026-12-10; repo created 2026-02-22, active 2026-12-20, 430 stars). Python reference compiler (Lark + Z3 + Wasmtime) targeting WebAssembly (CLI, browser JS bundle, WASI Preview 2 components). MIT |
| [Kōdo](https://github.com/rfunix/kodo) | Rafael (`rfunix`) | 2026-12-20 | Ver | Not stated (no typed effect rows; file I/O, HTTP, actors, and concurrency are ordinary stdlib/runtime calls) | Not stated (no runtime capability grants or effect budgets). Instead enforces compile-time trust policies: `@authored_by`, `@confidence` (propagated transitively as minimum across call graph; `< 0.8` fails without `@reviewed_by(human: ...)`), `@security_sensitive` (requires contracts), and `.ko.cert.json` build certificates | Not stated (no effect system or handlers) | ✅ `requires`/`ensures` as grammar, verified by Z3 at compile time with runtime fallback; `kodoc audit` and `.ko.cert.json` record per-function contract status (`static_verified` / `runtime_only` / `no_contracts`). Ships a 20-task AlgoVeri-derived vericoding benchmark (20/20 passing) | **Yes**: "A compiled programming language designed for AI agents to write, reason about, and maintain software". LL(1) grammar, linear ownership (`own`/`ref`), mandatory `meta` blocks, `intent` blocks expanded by compiler resolvers, `kodoc fix` auto-patching, LSP + `kodo-mcp` server (`kodo.annotate`), `kodoc annotate --ai`. No published multi-model LLM-writing-Kōdo eval results found in `README.md` | Alpha v1.14.1 (2026-04-08; repo created 2026-03-09, last pushed 2026-04-09, 9 stars). 13-crate Rust workspace compiling to native binaries via Cranelift / LLVM (Inkwell); self-hosted lexer + parser; REPL, LSP, VS Code/Neovim, MCP. MIT |
| [Sakura Lang](https://github.com/icantcodefyi/sakuralang) | `icantcodefyi` | 2026-12-21 | Ver | ✅ `! {Ledger, Fail<Overdrawn \| Frozen>}` — effect rows, typed errors (`fail`), and user-defined `effect` declarations (`effect Ledger { ... }`). Callers must handle or declare every effect and error | ✅ `[permissions]` in `sakura.toml` (`fs.read`, `fs.write`, `net`, `env`, `process`) plus `SAKURA_PERMISSIONS` env var. `sakura run` refuses to start (exit 75) if `main` declares an ungranted effect; host handlers enforce grants on every op (including symlink-escape refusal on `fs.write` and redirect-hop checks on `net`). No per-call `@limit`/`@min` budgets stated | ✅ Algebraic effect handlers ("An effect is something a function may do... and a handler is the code that carries it out"). `sakura test` runs with zero host permissions using deterministic fixed-clock, seeded-random, and scripted handlers | ✅ `requires`/`ensures` contracts + refinement types (`type Cents = Int where it >= 0`). Checked at runtime in every build; `sakura verify` proves with Z3 (cross-checked by `cvc5` when installed), dropping only proved checks from the next build and returning counterexamples on failure | **Yes**: "The programming language built for agents." `sakura setup --setup claude/codex/cursor`, `sakura mcp serve` (`check`, `apply_patch`, `hole_context`, `test`), `sakura lsp`, typed holes (`?receipt`), versioned `--json` fixes stating impact. Benchmarks measure native CPU instruction counts vs C/Rust/Go/OCaml/Koka; no published LLM-writing-Sakura evals found in `README.md`/`benchmarks.mdx` | v1.0.0 (shipped 2026-10-23; repo created 2026-10-17, 5 stars). Rust compiler targeting JS & WebAssembly (stable) + experimental Cranelift native backend with Perceus reuse. MIT OR Apache-2.0 |
| [LotML](https://github.com/protonspy/lotml) | `protonspy` | 2026-12-21 | Syn/Ver | Not stated (no typed effect rows; errors are explicit values `T?` / `Result`, no global mutable state, explicit `var` for local mutability) | Not stated (runs on CPython 3.14 via pinned `uv` or compiles to native via LLVM; no runtime capability grants) | Not stated (no effect system or handlers) | Not stated (static types, checked overflow, value semantics, inline `test` blocks; no SMT/contract system stated in `reference/lotml.md`) | **Yes**: "designed to be written by LLMs and reviewed by people". Uses Python syntax where semantics match to leverage training priors; `lotml check --prefix` checks half-written files; `explain`, `digest`, `show`, `lsp`, `mcp`, `init`; includes `harness/` and `research/` experiments on token cost and Python leakage (no headline LLM leaderboard in `README.md`) | Research preview (repo created 2026-10-05, last pushed 2026-10-09, 0 stars). Rust compiler targeting CPython and LLVM native binaries/shared libraries; VS Code extension + tree-sitter grammar. MIT |
| [Metal](https://github.com/ParkerrDev/metal-lang) | `ParkerrDev` | 2026-12-21 | Ver | ⚠️ Pure by default (`--io`, `--workers`, `--net` flags select task builds vs pure functions; separate task-helper namespace). No algebraic effect rows stated in `docs/language.md` | ⚠️ Build-time `--policy FILE` and `metal audit EXECUTABLE` / KPM1 module CRC/stack-bound checks; no CLI runtime `--caps` grant system stated in `docs/language.md` | Not stated (no effect handlers) | ✅ Separate `--spec FILE` and `--laws FILE` checked via SMT solver (`metal smt` emits SMT-LIB), returning JSON counterexamples; `--no-solver` refuses builds with outstanding obligations; bounded graph/token synthesis (`metal synth`) | **Yes**: "One layer above assembly. Built for agents." Ships 5 Codex agent skills, incremental compiler sessions (`metal session --incremental`), JSON counterexamples, and `evaluation/` directory. No published LLM pass-rate table in `README.md` | Active prototype (repo created 2026-12-12, pushed 2026-12-20, 15 stars). Python/Make toolchain compiling to x86-64/aarch64 native binaries and `wasm32`. **No LICENSE file in repo** |

### From the May survey (not re-checked since 2026-05-20)

Details are in the [survey's camp matrix](implemented/v0_22_0/m-three-camps-language-survey.md#camp-matrix-snapshot-2026-05-20).
When you re-check one of these, move it to a full row.

| Language | Camp | Mechanism (May 2026) | URL |
|---|---|---|---|
| X07 | Syn | JSON AST and RFC 6902 patches | x07lang.org |
| NERD | Syn | English keywords for operators | nerd-lang.org |
| Magpie | Syn | SSA form as user syntax | magpie-lang.com |
| Laze | Syn | Indentation only, compiles to C | github.com/kerv/laze |
| Aver | Ver | Lean 4 proofs, verify blocks, decision blocks | averlang.dev |
| Raskell | Ver | Haskell with new tooling | raskell.io |
| Prove | Ver | License forbids AI use (excluded) | prove.botwork.se |
| Pact | Ver | Intent annotations, MCP server | github.com/KikotVit/pact-lang |
| MoonBit | Ver | Semantics-aware token sampler | moonbitlang.com |
| Zero | Ver | One canonical form, structured diagnostics | github.com/vercel-labs/zerolang |
| Pel | Orch | Agent coordination as a language primitive | arxiv.org/abs/2505.13453 |
| Marsha | Orch | Agent coordination | github.com/alantech/marsha |
| Plumbing | Orch | Typed streaming pipelines | johncarlosbaez.wordpress.com |
| Quasar | Orch | Python subset, auto-parallel, uncertainty quantification | arxiv.org/abs/2506.12202 |
| Boruna | Orch | Capability-gated effects, hash-chained audit | github.com/escapeboy/boruna |

## Observations

Dated, so later entries can disagree with earlier ones.

- **2026-12-15. Everyone has E1. E2 and E3 split the field.**
  - All three December languages declare effects in signatures and reject undeclared ones at
    compile time.
  - None of them describes runtime capability grants for its own effects. Silk's sandbox is a
    library for child processes, not for the language's own effects.
  - Blood and Silk both make it easy for code to swap an effect's handler. AILANG only offers
    that through host flags.
  - **Implication for AILANG:** our positioning should rest on E2 (grant plus budgets) and
    contracts, not on having typed effects. The E3 gap is worth a look: Blood's in-language
    fault injection, failing an fsync and replaying the WAL, is a capability we have no
    equivalent for.
- **2026-12-15. Common shape: self-hosted systems languages built for verification.**
  - Truss, Silk and Blood all compile to native code (Blood and Silk also to WASM); Truss and Silk are self-hosting.
  - All three lean on proof or static checking rather than on runtime safety.
  - None of the three publishes an evaluation of LLMs writing in it. Benchmarks of models writing
    code in the language are still something AILANG has and they lack.
- **2026-12-18. Rattle comes at effects from the other side.**
  - It has no effect rows. Effects are stated in proved contracts: function marks, an IO log, and allowances of named system calls. The README lists unifying these into a surface effect system as an open question. So the convergence on effects noted on 2026-12-15 now includes a language that does not have them yet but wants them.
  - Rattle's allowance on `main` is the strongest effect guarantee in this table, but it is static: a theorem about which system calls the binary can make. AILANG's `--caps` is weaker as a claim but holds at run time whether or not anything was proved. The two answer different threats: a wrong program (Rattle) and an untrusted program (AILANG). Our E2 positioning still stands. Positioning on contracts alone does not: Rattle's contracts reach machine code.
  - The two sit at opposite ends of cost against assurance. AILANG's Z3 check is automatic. Rattle's skill tells the agent to "expect twenty runs or more" of handwritten proof per crate, and building its compiler takes hours.
  - Two agent-facing ideas carry over without the proof machinery:
    - **Contract-weakening guard.** Rattle's skill forbids getting a pass by "weakening a contract, strengthening a `requires`", or opting out of proof. That is the reward-hacking path for any language with checked contracts, AILANG included. A diff check that flags a weakened `requires`/`ensures` is a candidate extension. Routed 2026-12-18 (see below).
    - **Misleading contracts as a known class.** Rattle lists cases where a contract silently says less than it reads, such as `Some LIMIT` binding a fresh variable in a pattern. Whether AILANG's contract language has the same trap has not been checked.
  - The observation that no language here publishes evaluations of models writing it still holds for Rattle. Rattle does publish agent-run audits of its own toolchain: about 40 front-end bugs found, and AI agents wrote the AnTT kernel.
- **2026-12-20. Re-checked Vera and added Kōdo.**
  - **Vera** (`aallan/vera`, v0.2.11, 430 stars) has grown substantially since May: mandatory `requires`/`ensures`/`effects` on every function, row-polymorphic algebraic effects including `Inference` and `DB` (with literal-provenance SQL `E207` preventing SQL injection), in-language `handle[State<T>]`/`handle[Exn<E>]`, warm incremental verification (`obligations/`), and `E541`/`E543` runtime-check parity checks verifying that every contract claimed as runtime-checked actually exists in the compiled WASM module. Like the other peers, it still delegates runtime authority to WASM/WASI host imports rather than CLI `--caps`/budgets, and publishes no LLM-writing-Vera benchmark results.
  - **Kōdo** (`rfunix/kodo`, v1.14.1) skips an effect system altogether and focuses on compiler-enforced provenance/trust policies (`@authored_by`, transitive `@confidence` propagation, `@reviewed_by`, `.ko.cert.json` certificates) plus Z3 contracts and Cranelift/LLVM native compilation. No multi-model LLM generation evals published.
- **2026-12-21. Sakura Lang lands all three effect layers (E1 + E2 + E3); independent FP Matsuri 2026 benchmark measures prompt cost.**
  - **Sakura Lang** (`icantcodefyi/sakuralang`, v1.0.0) is the first peer in this table alongside AILANG to enforce **E2 runtime grants** out of the box (`[permissions]` in `sakura.toml` with separate `fs.read` / `fs.write` + symlink-escape checks and per-redirect `net` checks, plus `SAKURA_PERMISSIONS`), *and* combines it with **E3 algebraic handlers** (so `sakura test` runs with zero host permissions using deterministic/scripted handlers) and Z3+`cvc5` cross-checked contracts. Our `FS[mode=read]` (`#2590`) and E3 test-substitute design docs directly close those two gaps; AILANG's per-call `@limit`/`@min` budgets and multi-model LLM eval suite remain distinct.
  - **LotML** (`protonspy/lotml`) tests the "don't fight Python pretraining priors" hypothesis (`lotml check --prefix` for partial-file checking, `digest`/`show`, CPython + LLVM targets) without effects or SMT contracts. **Metal** (`ParkerrDev/metal-lang`, no license file) sits at the opposite end: near-assembly pure functions + separate law/spec SMT files + program synthesis.
  - **Independent benchmark signal (`Nymphium/slides`, FP Matsuri 2026):** Claude Code (`opus-4.8`) implemented arithmetic + red-black tree across 10 languages ($n=5$). On red-black tree, AILANG scored **5/5 solved, 3/5 pass@1, 132 LOC** (shortest of the 4 LLM languages), beating Nexus (5/5, 96k tok, 678 commands) and Zerolang (2/5 solved, 0/5 pass@1, 158k tok) — while MoonBit took only 11.6k tok because its Rust-like syntax rode pretraining with 0 doc reads. Crucially, reading AILANG's 89 KB `ailang prompt` was **20–40% of AILANG's 55.1k total tokens** (its #1 cost driver); prompt-caching it drops AILANG to ~3× MoonBit, validating our focus on prompt size (`PROGRAM.md` §5c) and fine-tuned prompt compression.

- **2027-01-02. Blood went public and went viral. Where it is ahead of us, and where it is not.**
  - **Blood is ahead on:**
    - **Reach.** 38,475 stars against our 40, and the OpenCode audience behind it.
    - **Speed.** It compiles to native code. We run on a bytecode VM, roughly in Python's range. Against Rust the picture is mixed: [Blood Evals](https://bloodevals.org/) measures straight ports at 0.74 times Rust's speed (3 ports) and redesigned ones at 1.46 times (6 ports).
    - **Shipping a program.** It builds a standalone binary. An AILANG command needs `ailang` installed.
    - **Systems libraries.** Native windows, PostgreSQL, Redis, gRPC and GPU. We found no PostgreSQL, Redis or native-window package in our registry, and `std/net` has no raw sockets to build a database client on.
    - **Parallel work.** Structured tasks, channels and cancellation. Our concurrency syntax is still reserved words.
    - **Testing code with side effects.** Tests swap in a fake disk or clock inside the language. We have a virtual clock (`--virtual-time`). A fake disk and recorded network answers are planned: [M-E3](planned/v1_1_0/m-e3-test-time-effect-substitutes.md).
    - **Fast re-checks.** It skips checks and tests whose results cannot have changed. We cache proof results since 2027-01-01 (#3280), but `ailang test` runs everything again.
    - **Getting started.** One sentence to paste into an agent.
  - **AILANG is ahead on:**
    - **Proof.** `ailang verify` proves contracts for every allowed input. Blood's contracts are runtime checks.
    - **Limits at run time.** `--caps`, `--policy` and per-call budgets hold while the program runs.
    - **Stability.** 1.0 with a compatibility promise, against pre-alpha.
    - **A central registry** that records each package's effects and verified contracts.
    - **Evidence about agents.** We publish how well models write AILANG. We found no such numbers for Blood.
  - **The proof gap is checkable.** Blood's README finds a pagination bug with random tests. `ailang verify` returns the one-row counterexample without running the code, and proves the fix.
  - **This corrects the 2026-12-15 entry**, which grouped Blood with languages that "lean on proof or static checking rather than on runtime safety". For contracts, it checks at run time.

## Ideas routed

- **2026-12-15.** Two design-doc requests sent to the `design-doc-creator` inbox:
  - Test-time substitutes for FS, Clock and Net, plus FS fault injection. Taken from Blood and Silk (layer E3). Lane: extension first, as runtime flags modelled on `--ai-stub`.
  - A per-function Z3 verify cache, plus proof replay shipped with packages. Taken from Truss and Blood. The first step is to measure whether Z3 is the bottleneck.
- **2026-12-18.** One design-doc request sent to the `design-doc-creator` inbox (`inbox_1797621871469_c0216561`):
  - A guard against contract weakening: compare each changed function's `requires`/`ensures` with the base revision, and report removed clauses, a weaker `ensures` or a stronger `requires` (using Z3 where it can decide the implication), as JSON an evaluator can score. Taken from Rattle's agent skill. Lane: extension first. The first step is to measure whether banked eval transcripts show agents doing this.
- **2026-12-20.** Three design-doc requests sent to the `design-doc-creator` inbox (from our open-issue and LSP gap audit):
  - LSP v2 (`inbox_1797803323051_c07e83de`): unsaved in-memory buffer handling across `internal/lsp/definition.go` and `internal/pipeline/pipeline_module_phases.go:198`, incremental `didChange` diagnostics (`M-AILANG-LSP-INCREMENTAL`), and prioritized IDE methods (`rename`, `formatting`, `completion`, `signatureHelp`, `inlayHint`, `documentHighlight`, `callHierarchy`).
  - Read-only filesystem effect mode `FS[mode=read]` (`inbox_1797803323991_f0ad8c16`, `#2590`): split read vs. write/append in `std/fs` so `--caps` grants can permit reads without authorizing writes.
  - Packed and strided integer binary readers in `std/bytes` and `std/array` (`inbox_1797803324866_3069b24a`, `#2592`): signed/unsigned fixed-width LE/BE strided decoders with bounds checking and evaluator+VM parity.
- **2027-01-02.** From Blood's launch: a one-sentence agent setup, publishing without asking us, and a gallery of runnable apps on the existing registry. Plan: [M-AILANG-APPS](planned/v1_11_0/m-ailang-apps.md). The gaps are tracked in [M-BLOOD-HILL-CLIMB](planned/v1_11_0/m-blood-hill-climb.md).
