# AI-native language landscape (living tracker)

**Owner:** Mark · **Started:** 2026-12-15 · **Last updated:** 2026-12-20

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
| [Rattle](https://github.com/anthropics/rattle) | Anthropic (`anthropics`) | 2026-12-18 | Ver | ⚠️ Not in the type. Function marks (`#[total]`, `#[never_panics]`, `#[unconfined]` for any IO), IO contracts over the system-call log (`requires io`/`ensures io`/`always io`), and per-function or per-module limits (`limited_to`, `specs/Allows.antt` with `no_more`, `allocations`, `calls_named [ "openat", "close" ]`). All are discharged by proof. The README itself says "each statement has its own mechanism" and lists unifying them as an open question | Not at run time. The limits are **proved**, and `main`'s limit on system calls, panics and heap abort is part of the program's theorem, down to the x86 bytes. Nothing enforces it when the binary runs, and the theorem assumes a well-behaved Linux and processor (no debugger, no `/proc` self-writes) | Not stated. There is no effect system with handlers. Foreign functions take their contract as an axiom | ✅ `requires`/`ensures`/ghost fields/loop invariants in AnTT, its own cubical dependent type theory (not Z3, not Lean). Proofs are handwritten with tactics (`grind_qf`, a default tactic). The MIR has formal semantics, and a verified O3 backend proves each lowering preserves it, against a formal x86 and Linux model. Source-to-MIR lowering is trusted | **Yes**: "when LLMs write most code". AnTT is "designed for large-scale verification projects consisting primarily of agent-authored code". Ships `AGENTS.md` and two Agent Skills (`rattle`, `antt`). The threat model assumes a proof author who is "careless or looking for a shortcut". No evaluation of models writing Rattle was found in its READMEs or threat model | Research preview: "Not maintained and not accepting contributions". Released 2026-12-17 as one commit. Rust-like syntax, borrow checker and linear types. x86-64 Linux only, built with Bazel; building the compiler takes hours. Bootstrapped from AnTT. Demos: a verified zlib (about 1.5x libdeflate), an expression compiler, a ray tracer. Apache-2.0 |
| [SEMAPRAX](https://github.com/wavect/semaprax) | Wavect GmbH (`wavect`) | 2026-12-20 | Ver/Syn | ✅ Module-level `permit { clock.read }` plus function-level `uses { clock.read }`. Compiler checks permit containment (`SPX-E101`) and call-edge propagation (`SPX-E102`). `semaprax capability-manifest` emits a read-only, digest-bound JSON inventory over a closed ambient-authority vocabulary (`filesystem`, `home`, `network`, `process`, `secrets`) | ⚠️ Opt-in Rust host APIs only. Default CLI and `capability-manifest` are explicitly declarative ("not enforcement", no OS sandbox). Opt-in `HostedCommandBudget` enforces per-invocation and per-call `@min`/`@max` operation limits (`arguments_read`, `stdin_read`, `stdout_write`, `stderr_write`) and clears staged transcripts on failure; `Direct Agent Runtime v2` binds typed effect registries, ceilings, and explicit human grants (`OperatorLiveSmokeGrant`) before host dispatch | ⚠️ Host-side only: in hosted command APIs and `Direct Agent Runtime v2`, the Rust host supplies inputs, `ProposalSource`, and typed effect registries explicitly. No in-language effect handlers | ✅ `requires`/`ensures` on functions, always runtime-guarded (`runtime_fallback: true`; proofs never remove guards). Bounded Z3 `QF_LIA` discharge (`SMT-DISCHARGE-V1`) covers a closed pure scalar subset (`i64`, `i32`, `u8`, `usize`, `bool`, linear arithmetic only — no calls, `/`, `%`, loops, records, or variants) with replay-validated counterexamples; separate scripts add narrow periodic-remainder and order-fragment contract-diff checkers | **Yes**: "A systems programming language built for AI agents. Still readable by humans." Persistent `@id("...")` identities, bounded semantic-graph queries (`semaprax context --max-bytes --max-nodes`), revision-bound patches, MCP adapter, `AGENTS.md`, `semaprax help language`/`diagnostic`. One paid LLM run recorded (`2026-10-05`, `claude-haiku-4-5`, 12 non-`.spx` app tasks × 10 reps, USD 3.10 — inconclusive, ~1% cost saving); its 13-task cross-language `.spx` suite has no committed LLM generation results yet | Beta 0.11.0 (dev; v0.10.1 published archives). Repo created 2026-08-07. Rust compiler; interpreter, native C11/Clang, and Core Wasm backends; VS Code extension. Completion matrix marks all 55 long-term product requirements `Partial`. Apache-2.0 |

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
- **2026-12-18. Rattle comes at effects from the other side.**
  - It has no effect rows. Effects are stated in proved contracts: function marks, an IO log, and allowances of named system calls. The README lists unifying these into a surface effect system as an open question. So the convergence on effects noted on 2026-12-15 now includes a language that does not have them yet but wants them.
  - Rattle's allowance on `main` is the strongest effect guarantee in this table, but it is static: a theorem about which system calls the binary can make. AILANG's `--caps` is weaker as a claim but holds at run time whether or not anything was proved. The two answer different threats: a wrong program (Rattle) and an untrusted program (AILANG). Our E2 positioning still stands. Positioning on contracts alone does not: Rattle's contracts reach machine code.
  - The two sit at opposite ends of cost against assurance. AILANG's Z3 check is automatic. Rattle's skill tells the agent to "expect twenty runs or more" of handwritten proof per crate, and building its compiler takes hours.
  - Two agent-facing ideas carry over without the proof machinery:
    - **Contract-weakening guard.** Rattle's skill forbids getting a pass by "weakening a contract, strengthening a `requires`", or opting out of proof. That is the reward-hacking path for any language with checked contracts, AILANG included. A diff check that flags a weakened `requires`/`ensures` is a candidate extension. Routed 2026-12-18 (see below).
    - **Misleading contracts as a known class.** Rattle lists cases where a contract silently says less than it reads, such as `Some LIMIT` binding a fresh variable in a pattern. Whether AILANG's contract language has the same trap has not been checked.
  - The observation that no language here publishes evaluations of models writing it still holds for Rattle. Rattle does publish agent-run audits of its own toolchain: about 40 front-end bugs found, and AI agents wrote the AnTT kernel.
- **2026-12-20. SEMAPRAX is the closest peer on E2 + agent-tooling discipline, and runs a systematic cross-language review loop.**
  - They published three comparative reviews of AILANG (`docs/AILANG-REVIEW.md`, `AILANG-SECOND-REVIEW.md`, `AILANG-THIRD-REVIEW.md`, alongside 21 Rattle, 8 Kodo, and 10 Vera reviews) in `wavect/semaprax#1022`. Their Review II/III paired budget test caught a real AILANG bug: `@min`-only frames in `internal/effects/budget_frame.go` were not incrementing `f.used[effect]`, so a `@min=1` function without `@limit` printed and then failed reporting `actual=0` (fixed 2026-12-20).
  - Unlike Truss/Silk/Blood/Rattle, SEMAPRAX does treat runtime authority and per-call effect budgets as first-class concerns — but only in opt-in Rust host APIs (`HostedCommandBudget`, `Direct Agent Runtime v2`). Their CLI and `capability-manifest` are strictly read-only declarations. AILANG's `--caps`, `--policy`, and `@limit`/`@min` frames remain the only ones enforced out of the box on CLI execution (evaluator and bytecode VM).
  - On contracts, AILANG's Z3 `ailang verify` covers a substantially broader fragment today (calls, recursion, `/` and `%`, ADTs) than SEMAPRAX's `SMT-DISCHARGE-V1` (call-free, loop-free linear scalar arithmetic without `/` or `%`), though SEMAPRAX's strict "proofs never remove runtime guards" and "never emit partial manifests" discipline is notable.
  - On LLM benchmarks, SEMAPRAX has built rigorous harness/provenance machinery (`HARNESS-BENCHMARK-V1`, `CROSS-LANGUAGE-BENCHMARK-V1`), but its only recorded paid LLM run was 12 non-`.spx` app tasks on Haiku (inconclusive) and its `.spx` cross-language suite has no committed LLM results yet. AILANG's multi-model banked eval suite remains a differentiator.
  - Three concrete SEMAPRAX ideas worth considering for AILANG:
    - **Privilege-safe `--fix` preview (`ailang check --fix --preview`):** SEMAPRAX's `editor-buffer suggest` checks the whole candidate before emitting byte spans and refuses guessed effects, privilege lifts, or contract changes. AILANG's `check_fix.go` writes in-place across a 4-pass loop and `effect_stamp.go` can widen declared effects; separating "discover missing effect" from "auto-apply non-privilege-widening fixes with atomic preview" avoids silently widening authority.
    - **Grouped diagnostic triage + bounded paging:** SEMAPRAX separates a fixed-cost error-count/category overview (`triage`) from on-demand rich per-diagnostic detail (`explain`), saving ~92–95% of response tokens on repeated/cascading errors while keeping total error counts visible.
    - **Pre-execution capability manifest (`ailang caps-manifest`):** SEMAPRAX's `capability-manifest` emits a deterministic JSON inventory of declared effects with explicit `"declared"` / `"none"` status per ambient domain — a cheap bridge from AILANG's E1 effect rows to an operator's E2 `--caps` grant.
    - *(For the contract-weakening guard already routed on 2026-12-18, SEMAPRAX's `scripts/graph_review/CONTRACT_ORDER.md` positional implication checker and `paired` mutation witness reducer are good reference designs.)*

## Ideas routed

- **2026-12-15.** Two design-doc requests sent to the `design-doc-creator` inbox:
  - Test-time substitutes for FS, Clock and Net, plus FS fault injection. Taken from Blood and Silk (layer E3). Lane: extension first, as runtime flags modelled on `--ai-stub`.
  - A per-function Z3 verify cache, plus proof replay shipped with packages. Taken from Truss and Blood. The first step is to measure whether Z3 is the bottleneck.
- **2026-12-18.** One design-doc request sent to the `design-doc-creator` inbox (`inbox_1797621871469_c0216561`):
  - A guard against contract weakening: compare each changed function's `requires`/`ensures` with the base revision, and report removed clauses, a weaker `ensures` or a stronger `requires` (using Z3 where it can decide the implication), as JSON an evaluator can score. Taken from Rattle's agent skill. Lane: extension first. The first step is to measure whether banked eval transcripts show agents doing this.
- **2026-12-20.** Three design-doc requests sent to the `design-doc-creator` inbox (taken from SEMAPRAX):
  - Privilege-safe `ailang check --fix --preview` (`inbox_1797802149461_08641b9f`): validate the full candidate before returning spans/hashes and exclude silent effect-widening or contract edits from default `--fix`.
  - Grouped diagnostic triage + bounded paging (`inbox_1797802150540_c07165df`): fixed-cost grouped error counts plus on-demand detail pages, surfacing total error counts instead of stopping at the first error. First step: measure token reduction on cascading errors from banked eval transcripts.
  - Static pre-execution capability manifest `ailang caps-manifest` (`inbox_1797802151710_b87f2825`): deterministic, fail-closed JSON inventory of declared effects (`declared` vs. explicit `none`) bridging E1 effect rows to pre-execution E2 `--caps` grants.
