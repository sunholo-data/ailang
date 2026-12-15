# AI-native language landscape (living tracker)

**Owner:** Mark · **Started:** 2026-12-15 · **Last updated:** 2026-12-15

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
| **AILANG** | ✅ `func f() -> T ! {IO, FS}`, effect rows, `pure func` | ✅ `--caps IO,FS` / `--policy`, plus per-call budgets (`@limit`, `@min`) | ⚠️ Only at the host level: `--ai-stub`, `--ai-stub-fixtures`. Code cannot install its own handler | ✅ `requires`/`ensures`, checked by Z3 (`ailang verify`) | Docs: `docs/docs/reference/effects.md`. Of the languages here, it is the only one that enforces E2 at runtime. |

### New since the survey (December 2026)

| Language | By | Seen | Camp | E1 Declare | E2 Grant | E3 Handle | Contracts / proof | Built for agents? | Status |
|---|---|---|---|---|---|---|---|---|---|
| [Truss](https://github.com/finiteloop/truss) | Bret Taylor (`finiteloop`) | 2026-12-15 | Ver | ✅ `effects { read(x), write(y), write_stdout }`, tied to borrowed resources and host channels. The `preserves_stdout` check covers the whole call graph | Not stated. Host calls go through `external function`, checked against the target's audited operations at build time; `truss verify --image` runs after linking | Not stated. Providers are chosen per package with `bind X to provider`, which is dependency injection, not a handler | ✅ `requires`/`ensures`/`old`/`terminates`, checked by its own proof checker with replay files (`package.proof`), not Z3. Claims verified code generation. Lean audits of compiler rules | **Yes**: "designed for agent-written software", "optimize for human verification". Ships `AGENTS.md` | Prototype. First commit 2026-11-30. Self-hosting from a Rust bootstrap. Native code. Apache-2.0 |
| [Silk](https://silklang.org/) | "Julia" (`silk-lang`) | 2026-12-15 | Ver/Syn | ✅ `effect fn f() -> A ! Err ? &mut Random \| &mut Logger`. Errors and requirements are tracked as separate rows. A requirement nobody provides is a compile error. Even the allocator is a requirement | Not for the language's own effects: providers are passed in from `main`. Separately, `silk.system.sandbox` can launch a child process under an OS sandbox | ✅ Swap the provider (e.g. `Always42Random`). "Every effect has a stand-in". Errors handled with `catch`/`retry`/`timeout`. Handlers cannot resume, so these are not algebraic effects | Not stated | **Partly**: "includes agents". One way to write a thing, `silk check`, documented error codes, `/llms.txt` | Alpha 0.1.0-dev.123 (2026-12-09). Earliest build 2026-10-19. Self-hosting. Native and WASI. Influences: Effect-TS, Rust, Zig |
| [Blood](https://blood-lang.org/) | anomaly (`anomalyco`) | 2026-12-15 | Ver | ✅ `save_note needs { Fs, Clock }`. An effect missing from the list is a compile error ("Net not in needs") | Not stated. Effects appear to be checked only at compile time ("real OS · zero overhead") | ✅ `provide` swaps in a handler at compile time (`MemFs`, `FixedClock`, `WalkSpyFs`). Used for fault injection, e.g. failing fsync then replaying the WAL | ✅ Refinement types prove bounds and remove checks the compiler can show are redundant. Solver not stated. Also linear types | **Not explicitly**: it ships `llms.txt` and agent install prompts, but presents itself as a systems language | Compiler and docs not yet public ("next week" as of 2026-12-15). Five tools written in Blood released 2026-12-10/11, benchmarked against ripgrep, fd, jq and others. Native and WASM |

### From the May survey (not re-checked since 2026-05-20)

Details are in the [survey's camp matrix](implemented/v0_22_0/m-three-camps-language-survey.md#camp-matrix-snapshot-2026-05-20).
When you re-check one of these, move it to a full row.

| Language | Camp | Mechanism (May 2026) | URL |
|---|---|---|---|
| X07 | Syn | JSON AST and RFC 6902 patches | x07lang.org |
| NERD | Syn | English keywords for operators | nerd-lang.org |
| Magpie | Syn | SSA form as user syntax | magpie-lang.com |
| Laze | Syn | Indentation only, compiles to C | github.com/kerv/laze |
| Vera | Ver | Z3 verification, De Bruijn slot references | veralang.dev |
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

## Ideas routed

- **2026-12-15.** Two design-doc requests sent to the `design-doc-creator` inbox:
  - Test-time substitutes for FS, Clock and Net, plus FS fault injection. Taken from Blood and Silk (layer E3). Lane: extension first, as runtime flags modelled on `--ai-stub`.
  - A per-function Z3 verify cache, plus proof replay shipped with packages. Taken from Truss and Blood. The first step is to measure whether Z3 is the bottleneck.
