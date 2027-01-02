---
title: Roadmap
sidebar_position: 1
---

# AILANG Roadmap

Browse proposals and issue reports by folder in [design_docs/planned](https://github.com/sunholo-data/ailang/tree/dev/design_docs/planned). Some folders use a version number, others a topic. A version label records where the document was filed and may refer to a release that already shipped.

For completed work, see [Design Documents](/docs/design-docs).

## AILANG 1.0 {#what-gates-v10}

AILANG v1.0.0 shipped on December 9, 2026. See [What 1.0 Means](/docs/why-1-0) for release details and the [Stability Promise](/docs/reference/stability) for compatibility guarantees.


## v1.11.0 {#planned-for-v1110}

- [M-AILANG-APPS: make it easy to start, publish and share something built in AILANG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_11_0/m-ailang-apps.md)
- [M-BLOOD-HILL-CLIMB: close the gaps that matter between AILANG and Blood, one measured step at a time](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_11_0/m-blood-hill-climb.md)
- [M-INTENT-ASSURANCE: show what a proof leaves open, and who decided it](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_11_0/m-intent-assurance.md)

## v1.8.1 {#planned-for-v181}

- [M-KERNEL-MATH-IN-MODULE: sin, cos and exp without leaving the module](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_1/m-kernel-math-in-module.md)

## v1.8.0 {#planned-for-v180}

- [M-CORE3-BYTES-COMPRESSION: `std/bytes` Binary Readers/Writers & `bytes`-Native Compression](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_0/m-core3-bytes-compression.md)
- [M-CORE4: `std/fs` Metadata, Temp Files, Globs & Streaming Folds](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_0/m-core4-fs-metadata-streaming.md)
- [M-CORE5-DATETIME-TZ-JSON-STRICT: `std/datetime` IANA Timezones & strftime/strptime, and `std/json` Strict Decode](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_0/m-core5-datetime-tz-json-strict.md)
- [M-CORE6-CRYPTO-AEAD-SIGN-KDF: `std/crypto` AEAD/Signing/KDF & `std/rand.randomBytes`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_0/m-core6-crypto-aead-sign-kdf.md)
- [M-PKG-NAMESPACE-MIGRATION: Multi-Namespace Package Governance, Deprecation (`moved_to`), and Consumer Migration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_0/m-pkg-namespace-migration.md)
- [M-REGISTRY-LICENCE-PROVENANCE: licences, sources and withdrawal in the package registry](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_0/m-registry-licence-provenance.md)
- [M-REGISTRY-PERF-QUALITY-GATES: Static Bytecode/Kernel Performance Checks (`PUB040`–`PUB042`) & Attested `_bench.ail`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_8_0/m-registry-perf-quality-gates.md)

## v1.7.0 {#planned-for-v170}

- [M-AI-PACKAGE-BACKED-PROVIDERS: Pure AILANG Wire Codecs over a Host-Keyed, Metered `! {AI}` Transport Seam](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-ai-package-backed-providers.md)
- [M-CORE2-ARRAY-OPS-BLAS: `std/array` Bulk Ops, Int Encoders, BLAS-2/3 & WASM Float Kernels](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-core2-array-ops-blas.md)
- [M-ECOSYSTEM-NUMERIC-PACKAGES: Modular Top-100 Python/R Package Ecosystem & Core Enablers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-ecosystem-numeric-packages.md)
- [Sprint Plan: M-FINETUNE-QWEN4-ONDEVICE-GRPO](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-finetune-qwen4-ondevice-grpo-sprint-plan.md)
- [M-FINETUNE-QWEN4-ONDEVICE-GRPO: Zero-Cost On-Device Verifiable RL (`GRPO`) for `Qwen4-35B-A3B` on Apple Silicon MLX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-finetune-qwen4-ondevice-grpo.md)
- [M-KERNEL-CEILING: what each missing feature of compiled code could gain](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-kernel-ceiling.md)
- [M-KERNEL-LIST-MEMORY: lists in lists, `[]` and `::` in compiled code](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-kernel-list-memory.md)
- [M-NUMERIC-WORKLOADS: find out what fast number code would make possible](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-numeric-workloads.md)
- [M-REGISTRY-QUALITY-GATES-V2: `PUB029`–`PUB032` and `[metadata] inspired_by`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-registry-quality-gates-v2.md)
- [M-STARTUP-TIME: from `ailang run` to the program's first instruction](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-startup-time.md)
- [M-VERIFY-RUNTIME-AGREEMENT: check what `ailang verify` proves against what the VM does](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-verify-runtime-agreement.md)
- [M-VM-FAST-MAPS: maps and sets near the speed of Python's dict](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-vm-fast-maps.md)
- [M-VM-SINGLE-ENGINE: one engine for users, the evaluator for tests](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-vm-single-engine.md)

## v1.6.0 {#planned-for-v160}

- [M-SERVEAPI-ENTRY-SURFACE: serve-api exposes what the operator named](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_6_0/m-serveapi-entry-surface.md)
- [M-WASM-NUMERIC-KERNELS: compile numeric functions to WebAssembly](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_6_0/m-wasm-numeric-kernels.md)

## v1.5.1 {#planned-for-v151}

- [IMP010 Typed, Ranked Import Suggestions (Prefix-of-Export First)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_5_1/m-imp010-typed-suggestions.md)
- [M-VER002-PACKAGE-FLOOR-SCOPE: The stdlib-floor diagnostic computes and fixes the floor at package scope](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_5_1/m-ver002-package-floor-scope.md)

## v1.4.1 {#planned-for-v141}

- [M-LIFE-WORKLOAD: Game of Life as a VM performance instrument, package and demo](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_4_1/m-life-workload.md)
- [M-MAP-FROM-LIST-WITH: build a map and combine duplicate keys in one pass](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_4_1/m-map-from-list-with.md)

## v1.4.0 {#planned-for-v140}

- [M-PLATFORM-SPLIT M5: Nested `internal/ops/go.mod` — Deferral Rationale & Execution Runbook](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_4_0/m-platform-split-m5-nested-module.md)
- [Sprint Plan: `M-PLATFORM-SPLIT-S1` (M0 + M1 + M2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_4_0/m-platform-split-s1-sprint-plan.md)
- [M-TERMINAL-PTY-SIGINT-FLAKE — adjudicate the intermittent double-SIGINT PTY reds and pin the native-interrupt contract with a deterministic regression check](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_4_0/m-terminal-pty-sigint-flake.md)

## v1.2.0 {#planned-for-v120}

- [M-AI-PROVIDER-SURFACE-V1-2: Unified additive `std/ai` and `std/embedding` surface for per-call step options, reasoning tokens, multi-provider routing, and Result-returning image/Ollama-embed calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-ai-provider-surface-v1-2.md)
- [M-BINARY-INTEGER-READERS: packed and strided fixed-width integer binary readers in std/bytes and std/array](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-binary-integer-readers.md)
- [Unified `--package-dir` Flag Across `run`, `check`, `test`, and `verify`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-cli-unified-package-flag.md)
- [M-COORDINATOR-CHAINS-V1-2: Chains PR linkage, title & attended-session capture; per-dispatch `allowed_models`; blob task attachments & image-returning `ailang_read`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-coordinator-chains-v1-2.md)
- [Read-Only Filesystem Capability Mode (`FS[mode=read]`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-fs-readonly-mode.md)
- [IFC Phase 2: Opt-In Egress Policy & DX Follow-Ups](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-ifc-phase2-egress-dx.md)
- [M-MAP-SET-KEY-CONSTRAINT: Compile-Time Key Validity for `std/map`, `std/set`, and `std/list.groupBy`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-map-set-key-constraint.md)
- [M-STD-JSONSCHEMA: Pure `std/jsonschema` Validator for JSON Schema Draft 2020-12](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_2_0/m-std-jsonschema.md)

## v1.1.0 {#planned-for-v110}

- [Global Collaboration Hub - Cross-Computer Agent Collaboration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/global-collaboration-hub.md)
- [M-AGENT-LOOP-ARCHITECTURE: Where Should the Multi-Turn Agent Loop Live?](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-agent-loop-architecture.md)
- [M-AGENT: std/agent Module for AI Agent Orchestration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-agent-orchestration.md)
- [M-AGENT-SAFE-RUNNER: Turnkey Sandboxed Execution for AI-Authored AILANG Programs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-agent-safe-runner.md)
- [m agent step cancellation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-agent-step-cancellation.md)
- [M-AI-ANTHROPIC-AGENT-CACHE-BREAKPOINTS: Implement `last_user` and `tool_result` Breakpoints (Phase 2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-ai-anthropic-agent-cache-breakpoints.md)
- [M-AI-BATCH-EMBED-AND-STUB-FIXTURES: `std/ai.embedBatch` (True Batch Wire) & Stub Fixture `finish_reason`/Tokens](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-ai-batch-embed-and-stub-fixtures.md)
- [M-AI-EFFECT-MODES-FOLLOWUPS: Close the Loose Ends from v0.15.0 AI Modes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-ai-effect-modes-followups.md)
- [M-AI-REASONING-EFFORT-LEVELS: `xhigh`/`max` Effort, Ollama Think Levels, CLI/`std/ai` Control & DeepSeek V4.1 Flash](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-ai-reasoning-effort-levels.md)
- [M-CALL-SUGAR: Optional Parenthesized Call Syntax](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-call-sugar-optional.md)
- [M-CHECK-MULTI-FILE: `ailang check` checks every path given (and stops silently dropping inputs)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-check-multi-file.md)
- [M-CLI-ARGS-JSON-AND-CRYPTO-HMAC-BYTES: `Json` Entry Decoding for `--args-json` and Byte-Oriented HMAC-SHA256 in `std/crypto`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-cli-args-json-and-crypto-hmac-bytes.md)
- [M-COHORT-MANIFEST-BUILD-PROVENANCE: Build identity for release evidence, cache identity, and eval banking](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-cohort-manifest-build-provenance.md)
- [M-CONTRACT-VERIFICATION-COVERAGE: Split `verify_skipped` into `skipped` vs `not_applicable`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-contract-verification-coverage.md)
- [M-CONTRACT-WEAKENING-GUARD: mechanically detect contract weakening in agent-authored AILANG changes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-contract-weakening-guard.md)
- [M-COUNTING-HOUSE-DISCIPLINE: one ledger of intents, tiers, write intents and harm costs for the fleet](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-counting-house-discipline.md)
- [M-COUNTING-HOUSE-MODEL-PROMOTION: per-intent model promotion, and the shadow v2 it needs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-counting-house-model-promotion.md)
- [M-CSP-SESSION-TYPES: CSP Concurrency with Session Types](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-csp-session-types.md)
- [M-D4: Design-Doc-Driven Development (D4)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-d4-design-doc-driven-development.md)
- [M-DIALECT-KEYWORD-DIAGNOSTICS: Diagnose the Observed `case` Trap](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-dialect-keyword-diagnostics.md)
- [M-E3-TEST-TIME-EFFECT-SUBSTITUTES: Host-Level FS/Clock/Net Stand-Ins and FS Fault Injection](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-e3-test-time-effect-substitutes.md)
- [M-EFFECT-CLOCK-NET-FS-MODES: Port Clock, Net, FS to Parameterised Modes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-effect-clock-net-fs-modes.md)
- [M-EFFECT-HANDLERS: User-Definable Effect Handlers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-effect-handlers.md)
- [M-EFFECT-REFINEMENT: Parameterised Effects and Unified Replay Contracts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-effect-refinement.md)
- [M-EFFECT-SCOPE-PARAMS: Capability-Scoping Parameters on Effects](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-effect-scope-params.md)
- [M-ENTROPY: Semantic Entropy Budgets](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-entropy-budgets.md)
- [M-ERROR-PROP: Error Propagation Operator (`?`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-error-propagation.md)
- [M-EU-COMPLIANCE-EFFECTS: Regulatory Trigger Effects for Agentic Systems](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-eu-compliance-effects.md)
- [M-EVAL-EXTERNAL-BENCHMARK-TESSERA: Third-Party Benchmark Assessment — scidonia/vericode-benchmark ("Tessera")](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-eval-external-benchmark-tessera.md)
- [M-EVAL-FINETUNING-DATA-PIPELINE: Capture-to-QLoRA on the Local Rig](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-eval-finetuning-data-pipeline.md)
- [M-EVAL-FRONTIER-DISCRIMINATION: Post-v1.0.0 Top-Model Benchmarks & Speed-Aware Scoring](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-eval-frontier-discrimination.md)
- [M-EVAL-LONG-HORIZON-PLE: Our Own AILANG Harness, on AILANG World, Measured on 3 Long-Horizon Engineering Tasks from Physical-Engineering's Last Exam](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-eval-long-horizon-ple.md)
- [M-EVAL-TRUST-SIGNALS: External Trust Signals for AILANG Eval Results](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-eval-trust-signals.md)
- [M-EXPLICIT-STATE: Make implicit state machines visible](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-explicit-state-machines.md)
- [Fine-Tune Round 7: Mode-Consistent Language SFT & Same-Family Context Distillation for AILANG 12B](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-finetune-round7-ailang-12b.md)
- [Sprint Plan: M-FINETUNE-ROUND9-PKG-SWARM (`AILANG 12B v1.2.0` Package Swarm Worker)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-finetune-round9-pkg-swarm-worker-sprint-plan.md)
- [M-FINETUNE-ROUND9-PKG-SWARM: Teaching AILANG 12B In-Place Multi-Package Swarm Work (`v1.2.0`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-finetune-round9-pkg-swarm-worker.md)
- [M-FORALL-PROPERTIES: Direct-Core Evaluation for `properties [forall(...) => ...]` Blocks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-forall-properties-direct-core-eval.md)
- [M-GAME-ENGINE-EFFECTS: the game engine as typed effects — Stapledon's Voyage revived as v1.1's flagship](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-game-engine-effects.md)
- [M-IFC-APPLIED-EGRESS-IMPLICIT-FLOW: the 2026-12-15 IFC rulings as four independent phases](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-ifc-applied-egress-implicit-flow.md)
- [Per-request HTTP timeout (std/net) and SSE response head (std/stream)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-net-request-timeout-sse-response.md)
- [M-ORACLE-ADEQUACY: Convergence Oracles and Evidence Bundles for the Eval Harness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-oracle-adequacy.md)
- [M-PERF4: Bytecode Interpreter (Stretch Goal)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-perf4-bytecode-interpreter.md)
- [Persistent Semantic Store: SharedMem/SharedIndex SQLite Backends + std/ai.embed](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-persistent-semantic-store.md)
- [M-PIPE-OPERATOR: Pipe operator and Option chaining](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-pipe-operator.md)
- [M-PKG-INFLIGHT: Package-in-Flight Tracking for Registry Workflows](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-pkg-inflight.md)
- [M-PLATFORM-SPLIT: put the Internal tier behind a boundary the build can see](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-platform-split.md)
- [M-PLE-AGENT-ADVANTAGE: an agent that wins on the hard gate, not on model strength](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-ple-agent-advantage.md)
- [M-PROCESS-MODES: Replay-Contract Modes for the Process Effect](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-process-modes.md)
- [M-QUASI: Typed Quasiquotes (String Templates)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-quasi-typed-quasiquotes.md)
- [Type-Anchored Defaultable Record Fields](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-record-defaultable-fields.md)
- [M-REFLECT: Structural Reflection & User-Defined Type Classes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-reflect-structural-reflection.md)
- [M-REGISTRY-ASYNC-PUBLISH: Asynchronous Registry Publish & Single-Pass Validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-registry-async-publish.md)
- [M-SERVE-API-LIVE-TOOL-REGISTRY: Live Tool Registry for Agentic Sessions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-serve-api-live-tool-registry.md)
- [SonarCloud New-Code Security Gate Regression — go:S5542 at crypto_rsa.go:238](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-sonar-s5542-new-code-security-gate.md)
- [M-STD-PROCESS-EXEC-WITH: Per-Call `std/process.execWith` and Sandbox-Safe Embedder Config](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-std-process-exec-with.md)
- [M-STD-STREAM-PROCESS-LIFECYCLE: Process Exit Events, Low-Latency Output, and Configurable `selectEvents` Limits](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-std-stream-process-lifecycle.md)
- [M-SYMBIOSIS-AI-CONTRACT-LINTER-COST-AUDIT: Cloud Run GPU vs. Mac Studio Executor Cost & Latency Audit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-symbiosis-ai-contract-linter-cost-audit.md)
- [M-SYMBIOSIS-CLAUSE2-SELFTRAIN: Compiler-Graded On-Policy Self-Training & Zero-Leak Rollout Filter](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-symbiosis-clause2-compiler-graded-self-training.md)
- [M-SYMBIOSIS-CLAUSE2-CONTRACT-FLYWHEEL: Non-Vacuous Z3 Contract-Triple Flywheel, `TST-CORPUS-01` 34-Benchmark Quarantine Seal, and `(12B, 27B)` SFT Pool Builder](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-symbiosis-clause2-contract-flywheel.md)
- [M-SYMBIOSIS-ERROR-RECOVERY-RATE: Per-Error-Code Recovery Measurement (Clause 3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-symbiosis-error-recovery-rate.md)
- [M-SYMBIOSIS-WORLD-EPISODE-DATA-SOURCE: World Episodes as a Governed Labelled Data Source (Clauses 2 & 3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-symbiosis-world-episode-data-source.md)
- [M-SYMBIOSIS-WORLD-SWARM-12B: `AILANG 12B` Package Swarm & Paired Worker Replay on AILANG World `host/swarm`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-symbiosis-world-host-swarm-12b-pilot.md)
- [M-TRACE-FEEDBACK: Execution-Trace Feedback Loop for Harness Diagnostics](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-trace-feedback.md)
- [M-VERIFY-RESULT-CACHE: per-function Z3 verify cache and package proof replay](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-verify-result-cache-proof-replay.md)
- [M-WINDOWS-EXEC-BIT-ASSERTION: Root-Cause Fix for the dev `test-windows` Red](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-windows-exec-bit-assertion.md)
- [M-WINDOWS-FIRST-CHUNK-LATENCY-FLAKE: Deterministic First-Chunk Delivery Test for Process Sources](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-windows-first-chunk-latency-flake.md)
- [M-ZERO-LANGUAGE-LEARNINGS: Borrowed Ideas from Vercel Labs' Zero](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/m-zero-language-learnings.md)
- [std/ai.callMediaResult — Image parts degrade to legacy vision input on vision-capable non-Gemini models (Ollama first)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/ollama-callmediaresult-image-gate.md)
- [Size and boundary gate coverage (#584)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/size-and-boundary-gate-coverage.md)
- [Sprint Plan — Tessera gate methodology](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/sprint-plan-eval-external-benchmark-tessera.md)
- [Sprint Plan: M-FINETUNE-ROUND7 — Mode-Consistent AILANG 12B Training Pipeline](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/sprint-plan-finetune-round7-ailang-12b.md)
- [Sprint Plan: M-COUNTING-HOUSE-DISCIPLINE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/sprint-plan-m-counting-house-discipline.md)
- [Sprint Plan: M-EXPLICIT-STATE — make implicit state machines visible](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/sprint-plan-m-explicit-state-machines.md)
- [Sprint plan for single-shot vision input on Ollama](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/sprint-plan-ollama-callmediaresult-image-gate.md)
- [Sprint plan for M-PERSISTENT-SEMANTIC-STORE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_1_0/sprint-plan-persistent-semantic-store.md)

## v1.0.2 {#planned-for-v102}

- [M-INVARIANT-KEYWORD-UN-ADVERTISE: stop teaching `invariant`, delete its dead contract kinds, say why at the parse site (#2298)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_2/m-invariant-keyword-un-advertise.md)

## v1.0.1 {#planned-for-v101}

- [M-FLEET-MISSION-GOCACHE-BOUND](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md)
- [M-LAW-AUDIT-CHECKER: An Auto Contract-Law Checker over a Parsed Document Corpus (AILANG Z3 + deontic feasibility)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_1/m-law-audit-deontic-checker.md)
- [M-TERMINAL-INTERRUPT-FS-VM-NATIVE — deliver Ctrl-C as an `Interrupted` event, and run `std/fs` natively on the bytecode VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_1/m-terminal-interrupt-fs-vm-native.md)

## v1.0.0 {#planned-for-v100}

- [Bar G5 — Simplification Phase 5 Metrics Diff (v1.0.0 Release Notes Fragment)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/g5-simplicity-metrics-fragment.md)
- [M-BYTECODE-VM-PARITY-BUGS — Three VM soundness bugs surfaced as "output divergences" (Lanes A + B, scope FROZEN)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-bytecode-vm-parity-bugs.md)
- [M-V1-BENCHMARK-BASELINE: Re-curate the Suite and Bank a v1.0.0 Anchor Without Paying for Known Results](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-benchmark-baseline-curation.md)
- [M-V1-DOCS-FOR-1-0: Everything Written That Must Be True on Announcement Day](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-docs-for-1-0.md)
- [M-V1-DOWNSTREAM-COMPAT-GATE: Measure a Release's Blast Radius Before It Ships](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-downstream-compat-gate.md)
- [M-V1-MATCH-EXHAUSTIVENESS: Non-exhaustive `match` is a compile error, with a witness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-match-exhaustiveness.md)
- [M-V1-NOMINAL-TYPE-IDENTITY: a type is its name *and* its module, and a name must resolve to exactly one thing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-nominal-type-identity.md)
- [M-V1-PUBLIC-SURFACE-HYGIENE: what a stranger sees, and what becomes a promise by accident](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-public-surface-hygiene.md)
- [M-V1-RELEASE-GATES: Release gates, release candidates and the v1.0.0 runbook](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-release-gates.md)
- [M-V1-SHOW-TOTAL: make `show` total and unambiguous before it is frozen](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-show-total.md)
- [M-V1-STDLIB-SURFACE-POLISH: the last cheap fixes to the Stable stdlib before it freezes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-stdlib-surface-polish.md)
- [M-V1-TYVAR-HYGIENE — closed export schemes, fresh record rows, canonical names at the module boundary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-tyvar-hygiene-and-digest-determinism.md)
- [M-V1-VERIFICATION-HONESTY-AND-SEMANTIC-DECISIONS: fail loudly, then write the rules down before the freeze](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/m-v1-verification-honesty-and-semantic-decisions.md)
- [v1.0.0 roadmap — from the readiness review to a tag](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_0_0/ROADMAP.md)

## v0.64.2 {#planned-for-v0642}

- [MDX-invalid site content redlined dev — fix the class, not just the line](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_64_2/m-docs-mdx-autolink-fix.md)
- [M-MISSION-WORKTREE-SLOTS — reusable worktree slots for mission loops](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_64_2/m-mission-worktree-slots.md)
- [Sprint Plan: M-MISSION-WORKTREE-SLOTS — reusable mission worktree slots](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_64_2/sprint-plan-m-mission-worktree-slots.md)

## v0.64.0 {#planned-for-v0640}

- [M-VERIFY-COVERAGE-TAIL: callee instances, the builtin tail, and the undecided rows](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_64_0/m-verify-coverage-tail.md)

## v0.63.0 {#planned-for-v0630}

- [M-PKG-PARALLEL-AGENTS: Packages as the unit of parallel agent work](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_63_0/m-pkg-parallel-agents.md)
- [Package swarms: do many cheap agents plus a frontier lead beat one frontier agent?](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_63_0/m-pkg-swarm-escalation-experiment.md)
- [Sprint Plan: M-PKG-PARALLEL-AGENTS Sprint 2 (Phase 2: re-exports)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_63_0/sprint-plan-m-pkg-parallel-agents-s2.md)
- [Sprint Plan: M-PKG-PARALLEL-AGENTS Sprint 3 (Phase 3: checkpoints and leases)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_63_0/sprint-plan-m-pkg-parallel-agents-s3.md)
- [Sprint Plan: M-PKG-PARALLEL-AGENTS Sprint 4 (Phase 4: module moves)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_63_0/sprint-plan-m-pkg-parallel-agents-s4.md)
- [Sprint Plan: M-PKG-PARALLEL-AGENTS, Sprint 1 (Phase 1: measured classes and boundary hygiene)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_63_0/sprint-plan-m-pkg-parallel-agents.md)

## v0.61.0 {#planned-for-v0610}

- [M-VERIFY-SOUNDNESS-COVERAGE: close what VERIFIED does not mean, then widen what it reaches](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_61_0/m-verify-soundness-coverage-program.md)

## v0.60.7 {#planned-for-v0607}

- [M-PKG-PATH-DEP-PRECEDENCE: Direct local dependencies win over transitive registry pins](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_7/m-pkg-path-dep-precedence.md)
- [Security: bump gorilla/websocket past GO-2026-6278 (weak mask-key PRNG)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_7/m-sec-websocket-go-2026-6278.md)
- [Sprint plan for M-PKG-PATH-DEP-PRECEDENCE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_7/sprint-plan-pkg-path-dep-precedence.md)
- [Sprint plan for std/ai Gemini file slicing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_7/sprint-plan-std-ai-gemini-file-slicing.md)
- [Gemini file slicing M0 evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_7/std-ai-gemini-file-slicing-m0.md)
- [std/ai — typed media parts + Gemini server-side file slicing (page_options, resolution, content_layers)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_7/std-ai-gemini-file-slicing.md)

## v0.60.4 {#planned-for-v0604}

- [M-BYTECODE-STRAIGHTLINE-REG-REUSE — strict-VM register exhaustion in long straight-line functions: root-frame bindings (sequential lets and every elaborated `$tmp` of a long string interpolation) are pinned for the function's entire lifetime; there is no release after last use](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_4/m-bytecode-straightline-reg-reuse.md)
- [M-EFFECT-DEAD-ANNOTATION-ARROW-TAILS — Scheme-borne latent tails fire the #616 invariant on pure programs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_4/m-effect-dead-annotation-arrow-tails.md)

## v0.60.3 {#planned-for-v0603}

- [M-BUILTIN-VALUE-CLOSURES — a stdlib builtin named as a value is evaluator-only: compile it to a closure over a synthesized builtin thunk](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_3/m-builtin-value-closures.md)
- [m-lock-skew-header-refresh — `ailang lock` must refresh a toolchain-skewed lock header](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_60_3/m-lock-skew-header-refresh.md)

## v0.57.5 {#planned-for-v0575}

- [IFC export analysis must not reject unit-pattern parameters (m-ifc-unit-param-summary-name)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_5/m-ifc-unit-param-summary-name.md)

## v0.57.4 {#planned-for-v0574}

- [Sprint Plan: M-TRIAGE29-NESTED-STOP-NIL-JOIN](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_4/m-triage29-nested-stop-nil-join-sprint-plan.md)
- [M-TRIAGE29-NESTED-STOP-NIL-JOIN: macOS `TestRuntimeNestedStopUsesRemainingDeadline` nil-Join recurrence — diagnosis and fix design](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_4/m-triage29-nested-stop-nil-join.md)

## v0.57.2 {#planned-for-v0572}

- [M-IFC-DATA-CALLABLE-PRUNE: values of function-free types carry no callable](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_2/m-ifc-data-callable-prune.md)
- [Sprint Plan: M-MCP-OAUTH-CLIENT-MODELS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_2/m-mcp-oauth-client-models-sprint-plan.md)
- [M-MCP-OAUTH-CLIENT-MODELS: the OAuth client models and serve-api identity that open the Google integration paths](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_2/m-mcp-oauth-client-models.md)

## v0.57.1 {#planned-for-v0571}

- [AI Cross-Provider Per-Call Routing + `callImageBase64Result`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-ai-cross-provider-routing.md)
- [Sprint Plan: M-DX-EFFECTFUL-CALLBACK-DIAGNOSTIC](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-dx-effectful-callback-diagnostic-sprint-plan.md)
- [M-DX-EFFECTFUL-CALLBACK-DIAGNOSTIC: effectful lambda passed to `std/list` `map` — diagnostic blames the import, not the effect](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-dx-effectful-callback-diagnostic.md)
- [Deterministic Interface Digests for Exported Type Schemes (#2076)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-iface-digest-alpha-normalization.md)
- [M-IFC-RECURSIVE-LAMBDA-FOLD: finite summaries for lambdas that reach themselves through recursion](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-ifc-recursive-lambda-fold.md)
- [Sprint Plan: M-STD-JSONSCHEMA](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-std-jsonschema-sprint-plan.md)
- [M-STD-JSONSCHEMA: validate a Json against a JSON Schema (Draft 2020-12) in the stdlib](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-std-jsonschema.md)
- [Unbound Type Names in Annotations Must Be Compile Errors (m-unbound-type-names)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_57_1/m-unbound-type-names.md)

## v0.56.1 {#planned-for-v0561}

- [Sprint Plan: M-VALIDATOR-CHECK-BUDGET-PARITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_56_1/m-validator-check-budget-parity-sprint-plan.md)
- [M-VALIDATOR-CHECK-BUDGET-PARITY: check budgets follow the box, and refusals a publisher can reproduce](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_56_1/m-validator-check-budget-parity.md)

## v0.56.0 {#planned-for-v0560}

- [M-PKG-SMOKE-STAGED-LOCK executor validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_56_0/m-pkg-smoke-staged-lock-validation.md)
- [M-SMT-PREFLIGHT-M0-REPAIR implementation evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_56_0/m-smt-preflight-m0-repair-validation.md)
- [Sprint plan: M-SMT-PREFLIGHT-M0-REPAIR](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_56_0/sprint-plan-m-smt-preflight-m0-repair.md)

## v0.55.0 {#planned-for-v0550}

- [Sprint plan: the executor as a Gemini Enterprise A2A agent (M-EXECUTOR-GE-A2A)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-ailang-executor-ge-a2a-sprint-plan.md)
- [M-AILANG-EXECUTOR-GE: the ailang_only executors, reachable from Gemini Enterprise over MCP and A2A](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-ailang-executor-gemini-enterprise.md)
- [Sprint Plan: M-AILANG-LANE-EXECUTOR-SHADOW](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-ailang-lane-executor-shadow-sprint-plan.md)
- [Executor shadowing for AILANG-lane tasks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-ailang-lane-executor-shadow.md)
- [crew-core cold compile: #1811 fix verification, residual time, and workaround retirement](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-crew-core-cold-compile-followup.md)
- [M-EVAL-AILANG-ADVANTAGE: A Long-Running Program to Measure, and Then Earn, Where AILANG Beats Python for AI Authors](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-eval-ailang-advantage-program.md)
- [M-IMPORT-ALIAS-COLLISION: two selective imports of the same type name are a loud coded error, not last-import-wins](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-import-alias-collision.md)
- [M-INT-OVERFLOW-TRAP-AND-BIGINT: integer overflow fails loudly; exact big integers are a library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-int-overflow-trap-and-bigint.md)
- [M-PERSISTENT-COLLECTIONS: Collections That Are Cheap to Update (Set, structured keys, batch accumulate, persistent Map/Array)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-persistent-collections.md)
- [Bounded product tests for the v0.54.18→dev Sonar new-coverage window](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-sonar-new-coverage-window-tests.md)
- [M-VM-COVERAGE: Close the four gaps that keep model-written AILANG off the bytecode VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-vm-coverage-letrec-prelude-bridge.md)
- [M-VM-QUICK-WINS: Cheap bytecode-VM speedups, measured one at a time](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_55_0/m-vm-quick-wins.md)

## v0.54.20 {#planned-for-v05420}

- [M-IMPORT-VS-IMPORT-COLLISION: two imports binding the same bare name resolve silently (last-wins) with no diagnostic](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_20/m-import-vs-import-collision.md)

## v0.54.17 {#planned-for-v05417}

- [M-NAMED-TEST-CONS-ROUNDTRIP: `::` in named-test and property bodies must survive the harness re-parse](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_17/m-named-test-cons-roundtrip.md)
- [Sprint Plan: M-WORKER-PTY-PIDFILE-ACK](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_17/m-worker-pty-pidfile-ack-sprint-plan.md)
- [M-WORKER-PTY-PIDFILE-ACK: complete-PID startup acknowledgement for the worker PTY lifecycle test](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_17/m-worker-pty-pidfile-ack.md)

## v0.54.13 {#planned-for-v05413}

- [M-MAC-AGENT-UID Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_13/m-mac-agent-uid-sprint-plan.md)
- [M-MAC-AGENT-UID: Local Agent CLIs Under a Dedicated macOS Service User](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_13/m-mac-agent-uid.md)

## v0.54.8 {#planned-for-v0548}

- [Sprint Plan: M-CROSS-RUN-CONTENT-LIBRARY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_8/m-cross-run-content-library-sprint-plan.md)
- [Cross-Run Content Library: Persistent SharedMem/SharedIndex + std/ai.embed](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_8/m-cross-run-content-library.md)
- [Sprint Plan: M-OLLAMA-EMBED-RESULT-AI-EFFECT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_8/m-ollama-embed-result-ai-effect-sprint-plan.md)
- [M-OLLAMA-EMBED-RESULT-AI-EFFECT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_54_8/m-ollama-embed-result-ai-effect.md)

## v0.53.1 {#planned-for-v0531}

- [Strict-VM coverage census — M-BYTECODE-STRICT-256-REG-CEILING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_1/m-bytecode-strict-256-reg-ceiling-census.md)
- [Sprint Plan: M-BYTECODE-STRICT-256-REG-CEILING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_1/m-bytecode-strict-256-reg-ceiling-sprint-plan.md)
- [M-BYTECODE-STRICT-256-REG-CEILING — strict-VM register-pressure failures are silent until RUN time: >256-element list literals and if/else-if chains over wide records become `evaluator-only` with no compile-time, `check`-time, or non-strict-run warning](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_1/m-bytecode-strict-256-reg-ceiling.md)
- [Property Domain Parity: requires-filtered forall properties, named failing inputs, attested-run agreement](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_1/m-property-domain-parity.md)

## v0.53.0 {#planned-for-v0530}

- [AILANG Parse positioning as a Claude / ChatGPT connector](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/ailang-parse-positioning.md)
- [#1771 narrow encoded-artifact evidence audit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-ifc-cross-module-labels-artifact-audit.md)
- [#1771 independent M1-M2 evaluation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-ifc-cross-module-labels-evaluation-m1-m2.md)
- [#1771 M1–M2 repair validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-ifc-cross-module-labels-repair-validation.md)
- [Sprint Plan: M-IFC-CROSS-MODULE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-ifc-cross-module-labels-sprint-plan.md)
- [Sprint plan: M-MCP-FILE-HANDOFF](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-mcp-file-handoff-sprint-plan.md)
- [M-MCP-FILE-HANDOFF — a user's uploaded file reaches a remote MCP tool](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-mcp-file-handoff.md)
- [Sprint Plan: M-MCP-FILES-FRICTION (Refs #1618)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-mcp-files-friction-sprint-plan.md)
- [M-MCP-FILES-FRICTION — routing and decisions for the sunholo/mcp_files 0.1.0 friction grab-bag (Refs #1618)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_53_0/m-mcp-files-friction.md)

## v0.52.6 {#planned-for-v0526}

- [M-CODEX-SUBSCRIPTION-LANE Phase 1 report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_52_6/m-codex-subscription-lane-phase1-report.md)
- [Sprint Plan: M-CODEX-SUBSCRIPTION-LANE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_52_6/m-codex-subscription-lane-sprint-plan.md)
- [M-CODEX-SUBSCRIPTION-LANE: `codex*` fails loud now, a bounded `chatgpt/` client, and a `codex exec --json` AI-effect provider to replace the direct backend](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_52_6/m-codex-subscription-lane.md)
- [M-EXECUTOR-CREDENTIAL-REPOS: Read-Only Child Git Credentials for Named Extra Repositories](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_52_6/m-executor-credential-repos.md)

## v0.52.2 {#planned-for-v0522}

- [Large test modules never compile-cache: CoreTI blob dedup + configurable artifact ceilings](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_52_2/m-compile-cache-large-module-blobs.md)

## v0.51.2 {#planned-for-v0512}

- [Sprint Plan: M-AI-CROSS-PROVIDER-PER-CALL-ROUTING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_51_2/m-ai-cross-provider-per-call-routing-sprint-plan.md)
- [M-AI-CROSS-PROVIDER-PER-CALL-ROUTING: per-call cross-provider routing for step()/image calls + Result-returning image base64](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_51_2/m-ai-cross-provider-per-call-routing.md)

## v0.51.0 {#planned-for-v0510}

- [Submission kit: the hosted AILANG executor in the Claude and ChatGPT directories](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_51_0/m-executor-directory-submission-kit.md)
- [M-SERVEAPI-DIRECTORY-READY — file hand-off research (user upload → AILANG Parse MCP tool)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_51_0/m-serveapi-directory-ready-file-handoff-research.md)
- [Sources: m-serveapi-directory-ready](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_51_0/m-serveapi-directory-ready-sources.md)
- [Submission packet: AILANG Parse in the Claude and ChatGPT directories](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_51_0/m-serveapi-directory-ready-submission-kit.md)
- [M-SERVEAPI-DIRECTORY-READY: any `serve-api` service listable in the Anthropic and OpenAI directories](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_51_0/m-serveapi-directory-ready.md)

## v0.50.0 {#planned-for-v0500}

- [M-OTLP-EXPORTER-MIGRATION: Retire the Deprecated Cloud Trace Exporter](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_50_0/m-otlp-exporter-migration.md)

## v0.49.1 {#planned-for-v0491}

- [M-EXECUTOR-UID-SPLIT: Running the Agent CLI Under Its Own UID (Audit H-6)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_49_1/m-executor-uid-split.md)

## v0.48.0 {#planned-for-v0480}

- [M-EFFECT-LATENT-FUNCTION-VALUES — Charge the latent effects of function-valued arguments and record fields](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_48_0/m-effect-latent-function-values.md)

## v0.44.0 {#planned-for-v0440}

- [M-TYPE-NAME-SHADOW: a module's own type must win, and the compile cache must see alias edits](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_44_0/m-type-name-shadow-and-cache.md)

## v0.42.1 {#planned-for-v0421}

- [M-DANEEL-DEEP-RESEARCH — the daneel-executor holds `sunholo/gemini_agents` (Google Deep Research on the ailang_only lane)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_42_1/m-daneel-deep-research.md)
- [M-PUBLISH-PATH-DEP-SMOKE: make the publish gate tell the truth about path dependencies](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_42_1/m-publish-path-dep-smoke.md)

## v0.41.3 {#planned-for-v0413}

- [M-CLI-HELP-FLAG-UNIFORMITY — one contract for `--help` and `-h`: exit 0, usage on stdout, at every dispatch level](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_41_3/m-cli-help-flag-uniformity.md)

## v0.40.0 {#planned-for-v0400}

- [M-PKG-QUALITY-LADDER: Package Quality Gates, an Intent × Measured-Class Approval Ladder, and Staged Effect Tightening](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_40_0/m-pkg-quality-ladder.md)

## v0.39.2 {#planned-for-v0392}

- [M-STD-WEB-SECOND-BACKEND: Gemini Grounding as an Operator-Selected Second Backend Behind std/web](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_39_2/m-std-web-second-backend.md)

## v0.39.1 {#planned-for-v0391}

- [Sprint Plan — M-CHAINS-EXECUTOR-TRANSCRIPTS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_39_1/m-chains-executor-transcripts-sprint-plan.md)
- [M-CHAINS-EXECUTOR-TRANSCRIPTS — Executor transcripts into `ailang chains chat` (pi, codex, opencode — cloud and rig)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_39_1/m-chains-executor-transcripts.md)

## v0.38.6 {#planned-for-v0386}

- [M-CLI-MSG-HANDLER: CLI Runtime Msg Effect Handler](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_38_6/m-cli-msg-handler.md)
- [Sprint Plan: M-SMT-DATETIME — Exact UTC Day Arithmetic in Z3](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_38_6/m-smt-datetime-sprint-plan.md)

## v0.38.0 {#planned-for-v0380}

- [Sprint Plan: M-OPENROUTER-EU-ROUTING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_38_0/m-openrouter-eu-routing-sprint-plan.md)
- [M-OPENROUTER-EU-ROUTING: EU In-Region Routing for All OpenRouter Eval Endpoints](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_38_0/m-openrouter-eu-routing.md)
- [M-SMT-STRING-CASEFOLD-AND-CHARFOLD: Verify `toUpper`/`toLower` and `foldChars` in contracts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_38_0/m-smt-string-casefold-charfold.md)

## v0.36.0 {#planned-for-v0360}

- [Sprint Plan: M-CACHE-MODULE-ID-ENCODING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_36_0/m-cache-module-id-encoding-sprint-plan.md)
- [M-CACHE-MODULE-ID-ENCODING — replace `sanitizeModuleID`'s broken, non-injective mapping](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_36_0/m-cache-module-id-encoding.md)
- [Sprint Plan: M-MISSION-COMMS Phase 1 (Go half only)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_36_0/m-mission-comms-into-the-binary-sprint-plan.md)
- [M-MISSION-COMMS-INTO-THE-BINARY: Decisions Are Issues, Reports Are Links, Telemetry Leaves the Thread](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_36_0/m-mission-comms-into-the-binary.md)
- [M-MISSION-LOOP-WORKBENCH: One Registry, Generated Artifacts, and a Command That Answers "Does This Reach Mission X?"](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_36_0/m-mission-loop-workbench.md)
- [M-STATE-DISK-RETENTION: Bounded On-Disk State and a `ailang disk` Command](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_36_0/m-state-disk-retention.md)
- [M-TRACE-LABEL-AWARE: the tracer is below the type system, so IFC labels do not reach it](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_36_0/m-trace-label-aware.md)

## v0.35.2 {#planned-for-v0352}

- [M-PI-RUNNER-WORKTREE-ASSERTION-VACUOUS-ON-REVISION — replace the post-run dirty-worktree count with a bounded per-invocation content delta](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_2/m-pi-runner-worktree-assertion-vacuous-on-revision.md)
- [M-UNROUTABLE-INBOX-VISIBILITY: Unroutable sends must be surfaced, not stored silently](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_2/m-unroutable-inbox-visibility.md)

## v0.35.0 {#planned-for-v0350}

- [M-COORD-CLI-SHARED-STORE: control-plane commands must operate on the daemon's actual store](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-coord-cli-shared-store.md)
- [M-COORD-DISPATCH-INTEGRITY: accept-then-work, dedup, and no silent handoffs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-coord-dispatch-integrity.md)
- [M-COORDINATOR-CHILD-ENV-OPENCODE-RETRY-STORM-RECOVERY: coherent routes, OpenCode-local pinning, generation-and-attempt-fenced dispatch](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-coordinator-child-env-opencode-retry-storm-recovery-design.md)
- [Recovery Plan: M-COORDINATOR-CHILD-ENV-OPENCODE-RETRY-STORM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-coordinator-child-env-opencode-retry-storm-recovery-plan.md)
- [Iteration 309 — SPRINT-PLANNER disposition plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-coordinator-route-authority-iter309-findings.md)
- [M-COORDINATOR-ROUTE-AUTHORITY-RECOVERY: narrowed recovery — M1 route authority + M2a OpenCode child preflight](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-coordinator-route-authority-recovery.md)
- [M-DX-LONG-SESSION — long-run context resilience: compaction-loop guard, sticky evidence store, late-session tool re-injection](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-dx-long-session.md)
- [Sprint Plan: M-GIT-BINARY-RESOLUTION-SWEEP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-git-binary-resolution-sweep-sprint-plan.md)
- [M-GIT-BINARY-RESOLUTION-SWEEP: One Absolute-Path Git Resolver for All 93 Exec Sites](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-git-binary-resolution-sweep.md)
- [M-PARTIAL-ACCESSOR-SHAPE — total accessors, honest denominators, self-describing docs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-partial-accessor-shape.md)
- [M-PKG-DETERMINISTIC-LOCKFILE: ailang.lock as a Pure Function of Its Inputs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-pkg-deterministic-lockfile.md)
- [Sprint Plan — M-REGISTRY-INTERFACE-HASH-BLIND-TO-SIGNATURES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-registry-interface-hash-blind-to-signatures-sprint-plan.md)
- [M-REGISTRY-INTERFACE-HASH-BLIND-TO-SIGNATURES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-registry-interface-hash-blind-to-signatures.md)
- [M-ZAI-WINDOW-ROUTING: Time-Window-Aware Model Routing (z.ai GLM Coding Plan)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_35_0/m-zai-window-routing.md)

## v0.33.2 {#planned-for-v0332}

- [M-COVERAGE-CROSS-PACKAGE-ATTRIBUTION: Should `make test-coverage` adopt `-coverpkg`?](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_33_2/m-coverage-cross-package-attribution.md)

## v0.33.1 {#planned-for-v0331}

- [m-named-test-body-check-semantics — every expression in a pure named test body is a check (#604)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_33_1/m-named-test-body-check-semantics.md)
- [M-TYPECLASS-INT-FRACTIONAL-DICTIONARY-GAP: catch missing Fractional[Int] at compile time](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_33_1/m-typeclass-int-fractional-dictionary-gap.md)

## v0.31.0 {#planned-for-v0310}

- [M-AI-STRUCTURED-STEP — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-ai-structured-step-sprint-plan.md)
- [M-AI-STRUCTURED-STEP — Structured output as an orthogonal option on `step`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-ai-structured-step.md)
- [M-COMMENTS-FOR-AI-AUTHORS: measured comment semantics for an AI-first language — style guidance, first-class doc-comments, contracts-as-documentation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-comments-for-ai-authors.md)
- [M-DECISION-ENTROPY-MONITOR — Per-Step Decision-Weight Grading for AI Code-Generation Monitoring](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-decision-entropy-monitor.md)
- [M-EVAL-EXPERIMENT-REGISTRY: Preregistration You Can Execute](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-eval-experiment-registry.md)
- [M-EVAL-FMT-WEAKMODEL-AB — M6: `motoko_ext_fmt`, a profile-scoped AILANG extension](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-eval-fmt-weakmodel-ab-M6-motoko-ext.md)
- [M-EVAL-KIMI-K3-AGENTIC: onboard Kimi K3 as an agentic suite model (OpenRouter × motoko/pi harnesses)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-eval-kimi-k3-agentic.md)
- [M-FMT-DETERMINISTIC-FEEDBACK: `motoko_ext_fmt` Teaches, Instead of Tidying in Secret](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-fmt-deterministic-feedback.md)
- [M-MANAGED-AGENTS-MODEL-EVAL — Managed Agents as a Gemini agent-mode eval vessel](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-managed-agents-model-eval.md)
- [M-MCP-2026-07-28: Adopt the stateless MCP spec (go-sdk v1.6.1 → v1.7.0) without breaking our own client](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-mcp-2026-07-28-adoption.md)
- [M-MEM-BUDGET-RUNTIME: Memory as a Budgeted Resource in the AILANG Runtime](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_31_0/m-mem-budget-runtime.md)

## v0.30.0 {#planned-for-v0300}

- [M-ARCH-BOUNDARIES-EVAL-EXCLUSION-TIGHTEN: scope the `eval` bridge exception file-level](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_30_0/m-arch-boundaries-eval-exclusion-tighten.md)
- [M-DIAG-PRIMITIVE-FIELD-SUGGESTIONS: Symbol-Specific Enrichment of the Primitive-Field-Access Diagnostic](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_30_0/m-diag-primitive-field-suggestions.md)
- [M-PARMAP-EFFECTFUL: Concurrent Map over Effectful Functions (`parMap` / `gather`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_30_0/m-parmap-effectful.md)
- [M-PARSER-BLOCK-LET-SEPARATOR: Consistent statement-separator handling after block-RHS `let`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_30_0/m-parser-block-let-separator.md)

## v0.29.0 {#planned-for-v0290}

- [M-AILANG-SEMANTIC-CONTEXT: Typed, Semantic Context Minimization for the Agent Loop](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-ailang-semantic-context.md)
- [M-ANTHROPIC-SANDBOX: Anthropic Self-Hosted Sandbox Executor](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-anthropic-sandbox.md)
- [M-APPLE-CONTAINER-LOCAL-EVAL-SANDBOX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-apple-container-local-eval-sandbox.md)
- [M-CASCADE-OBSERVABILITY: Surface Cascade AI Conversation History](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-cascade-observability.md)
- [M-CONCURRENCY-LEVERAGE: Leverage Fork() Across All Execution Modes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-concurrency-leverage.md)
- [M-CONTRACTS-AS-CODE: The Verified Deontic Engine — AILANG's Flagship Vertical Example](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-contracts-as-code-vertical.md)
- [M-COORD-THINKING: Extended Thinking Levels for Coordinator Skills](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-coord-thinking-levels.md)
- [M-EVAL-OPENROUTER-BASELINE-ROTATION: Cloud Baseline Three Candidate Models](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-eval-openrouter-baseline-rotation.md)
- [M-EVAL-RESULTS-FOLDER-STRUCTURE: Model-First Eval Results Layout](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-eval-results-folder-structure.md)
- [M-EVAL-SLIM-PROMPT-SELF-DISCOVERY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-eval-slim-prompt-self-discovery.md)
- [M-EVAL-STREAM-HEALTH-RETRY: Mid-stream death detection + fast retry for the streaming executor](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-eval-stream-health-retry.md)
- [Sprint Plan: M-MOTOKO-EXT-PER-TASK](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-motoko-ext-per-task-sprint-plan.md)
- [M-MOTOKO-EXT-PER-TASK: Per-Invocation motoko Extension Configuration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-motoko-ext-per-task.md)
- [m pure prng](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-pure-prng.md)
- [m stdlib html streaming](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v0_29_0/m-stdlib-html-streaming.md)

## issue-sweep {#planned-for-issue-sweep}

- [Issue sweep 2026-12-15-sweep-09](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/issue-sweep/2026-12-15-sweep-09.md)
- [Issue sweep 2026-12-15: all 158 open issues verified against origin/dev](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/issue-sweep/2026-12-15.md)

## docparse-billing {#planned-for-docparse-billing}

- [DX Improvements Discovered During Billing Package Creation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/docparse-billing/dx-improvements-from-billing-packages.md)
- [M-BILLING: DocParse Billing and Agent-Assisted Payment](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/docparse-billing/m-billing-docparse-billing-agent-payment.md)
- [M-BILLING: DocParse Responsibility](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/docparse-billing/responsibility-docparse.md)
- [M-BILLING: ailang-multivac Responsibility](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/docparse-billing/responsibility-multivac.md)
- [M-BILLING: ailang-packages Responsibility](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/docparse-billing/responsibility-packages.md)

## ailang-core-triage {#planned-for-ailang-core-triage}

- [Cancellable provider context for the AI effect: one enabler for #231 (abort a step) and #578 (AIHandler v2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-cancellable-provider-context.md)
- [std/ai single-shot calls carry no HTTP deadline; named-test round-trip breaks on integral float literals (and brace-bearing strings, via the stripper)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-deadline-and-named-test-roundtrip.md)
- [Google Search grounding for std/ai Gemini calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-gemini-google-search-grounding.md)
- [Gemini 4 thought_signature stripped on re-sent tool_calls via the OpenAI-compatible path (HTTP 400)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-gemini4-thought-signature-openai-compat.md)
- [std/ai step calls send the `openrouter:` prefix to OpenRouter as part of the model name](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-openrouter-prefix-in-step-model.md)
- [Reasoning-effort capability gate has no operator opt-in for unverified models (DeepSeek V4.1 Flash, Helium via proxy)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-reasoning-effort-unverified-model-opt-in.md)
- [Stream tool-call arguments: `ToolCallDelta` variant in `std/ai` (stream rules need per-fragment visibility)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-stream-toolcall-delta.md)
- [std/ai transport failures lose their cause — every DNS/TLS/proxy error surfaces as `<provider> error: request failed` and classifies CodeInternal](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ai-transport-error-cause-masked.md)
- [AILANG 12B v1.0.0 laptop test: published chat-template thinking default & model-card RAM/quickstart claims wrong on 24 GB Macs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ailang-12b-laptop-model-card-chat-template.md)
- [ailang check on a package file alone fails MOD010; path-dep syntax "undocumented"](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ailang-check-package-context.md)
- [`ailang docs` cannot show a registry package module's exports/signatures (composability gap)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ailang-docs-package-module-signatures.md)
- [`ailang run -ai claude-opus-5` can never use the Claude OAuth credential the factory already knows how to read](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ailang-run-claude-oauth-credential-ignored.md)
- [std/ai: implement Anthropic `last_user` / `tool_result` cache breakpoints (agent loops cache only the system prompt)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/anthropic-last-user-tool-result-cache-breakpoints.md)
- [Anthropic Step paths report cache-EXCLUSIVE input_tokens — breaks cross-provider pricing contract](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/anthropic-step-input-tokens-exclude-cache.md)
- [Bytecode bridge: a record-typed result from an evaluator-only function pulls its whole caller chain off the VM, and the warning is hundreds of characters](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/bytecode-bridge-record-result-fallback.md)
- [E_CAPS_MISSING pre-flight refuses explicit narrow --caps grants (multi-mode entries)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/caps-preflight-explicit-grant.md)
- [Cascade routing: unpopulated cascade directive (task-dc0edc0a)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/cascade-directive-unpopulated.md)
- [Chains: no PR linkage, no PR-driven status, no title; attended sessions never become chains; interspersed --remote silently dropped](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/chains-pr-linkage-status-title-attended-sessions.md)
- [`ailang bundle` — package an AILANG program as one self-contained executable](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/cli-bundle-single-executable.md)
- [CLI: flags after the positional argument are silently dropped, across most `flag.NewFlagSet` subcommands (#534, #1383)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/cli-flags-after-positional-systemic.md)
- [Compile cache not invalidated when a PATH dependency's interface changes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/compile-cache-path-dep-invalidation.md)
- [Coordinator pushes/reports the wrong ref: completion names files on an empty `coordinator/task-*` branch while the work sits on the agent's own `design-doc/*` branch](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/coordinator-completion-wrong-ref.md)
- [Coordinator: enable auto-merge on design-doc PRs (docs-only paths)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/coordinator-design-pr-auto-merge.md)
- [Coordinator HTTP routes: mark message read/unread, read one message, forward](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/coordinator-http-message-ack-read.md)
- [Compile cache rejects motoko `session.ail`: CoreTypeInfo blob grew past the 64 MiB ceiling (~2 min recompile on every motoko start)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/coretypeinfo-gob-inflation-breaks-session-cache.md)
- [Correction: cp_* timeout rows — duration_ms=0 is pi/opencode-only, and the tier question is time-budget, not capability](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/cp-timeout-duration-scope-correction.md)
- [Cross-file property generators never run (world/core World/Evidence) — and the ADT half is already landed](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/cross-file-property-generators-world-core.md)
- [Daemon goes silent after its own binary is rebuilt; dead subscription indistinguishable from idle](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/daemon-liveness-binary-rebuild.md)
- [Daemon re-stalls ~2 min after clean start; dead subscription indistinguishable from idle](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/daemon-restalls-2min-no-liveness.md)
- [std/clock & std/datetime: prompt and one guide say "seconds", implementation is milliseconds](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/datetime-clock-ms-vs-seconds-docs.md)
- [design-doc-creator hard-codes the ailang repo's mission-log path, breaking the daneel repo's proven docs-only gate and auto-merge scope](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/design-quorum-mission-log-path.md)
- [D4: docparse Dockerfile — bump the ailang pin and add `--max-memory cgroup` to the serve-api CMD](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/docparse-dockerfile-bump-pin-max-memory.md)
- [`ailang docs` reads a stale stdlib root silently — no version-mismatch warning like `run`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/docs-stdlib-version-mismatch-warning.md)
- [Correction to dogfood logreg report — std/embedding already has dot/scale/add_vectors; the narrow ask (native ops) is already shipped](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/dogfood-logreg-correction-embedding-native.md)
- [Duplicate top-level func definitions in one module silently overwrite (MOD007 gap)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/duplicate-func-binding-silent.md)
- [Effect checker resolves let-bound lambda to top-level function of same name](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/effect-checker-let-shadowing.md)
- [Effectful callback to std/list `map` silently accepted when the callee is in a mutually recursive group](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/effect-checker-mutual-recursion-callback-leak.md)
- [Effectful callback passed to std/list `map`: error blames the import collision, not the effect](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/effectful-callback-misread-as-name-collision.md)
- [internal/embed: compileModule resolves sibling canonical imports against cwd instead of Engine.basePath](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/embed-compile-module-ignores-basepath.md)
- [Agent-mode evals bank "never wrote the solution file" as runtime_error](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/eval-agent-no-solution-written.md)
- [Six language/stdlib gaps found writing `examples/runnable/stdlib/` (reporter commit f06cb6e84)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/examples-stdlib-gaps-batch.md)
- [cmd/ailang & internal/trace: `ailang export-training` exports crashed and contract-violating traces without compiler/Z3 re-check or Held-Out benchmark sealing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/export-training-admits-errored-and-unverified-traces.md)
- [Feedback gate classifier → sunholo/decisions (shadow first, then switch)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/feedback-gate-sunholo-decisions-shadow.md)
- [fmt round-trip fails on whole-string-hole and refused-hole interpolations (ResolveAsBuiltin lost in call form)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/fmt-roundtrip-interpolation-defect.md)
- [Forall property blocks fail to lower — #624 / M-M3-RESIDUAL T6](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/forall-properties-parse-failure-624.md)
- [Type checker rejects a valid program depending on unrelated code in the file (fresh α-name collision across the imported-scheme boundary)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/fresh-tyvar-collision-imported-scheme-unify.md)
- [GOOGLE_CLOUD_PROJECT alone switches on Cloud Trace export for every ailang command](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/gcp-project-ambient-trace-export.md)
- [Gemini Vertex client cannot enforce region: global host accepts any location segment](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/gemini-vertex-regional-host.md)
- [cmd/ailang: `ailang iface --compact` silently omits exported `requires`/`ensures` contracts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/iface-compact-omits-contracts.md)
- [IFC: labelled field of a declared record type loses its label at field access (#1523, dup #1527)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ifc-declared-record-field-label-loss.md)
- [IFC Label Refinements Lost Across Module Boundaries (Daneel, v0.36.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ifc-labels-lost-across-module-boundary.md)
- [IFC summary-size limit still trips on function values held in record state (ohmyailang ui.ail)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ifc-summary-size-function-value-in-record-state.md)
- [IFC summary-size limit trips on ordinary mutual recursion (eval/callFn), not just runaway chains](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ifc-summary-size-mutual-recursion.md)
- [IMP010 word-overlap hint misleads: module-name echo bias + asymmetric prefix match](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/imp010-word-overlap-module-bias.md)
- [Imported-type property generator skips (std/json Json) misclassified as vacuous](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/imported-type-generator-skips-json.md)
- [`ailang test` recompiles the whole module twice per inline test case — #1328's 24x slowdown is 82 full compiles of session.ail](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/inline-test-per-case-recompile-1328.md)
- [Integer division by zero is a raw Go panic, not a structured error (#1449, dup #1528)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/int-div-zero-go-panic.md)
- [Issue #1137 severity correction — process-allowlist downgrade to improvement](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/issue-1137-severity-correction-subcmd-allowlist.md)
- [`std/json.getInt` silently truncates non-integral JSON numbers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/json-getint-silent-float-truncation.md)
- [std/json.getObject returns Some(JNull) on a JSON null key — inconsistent with the other getters](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/json-getobject-null-some.md)
- [List pattern on `string` produces no "strings are not lists" hint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/list-pattern-on-string-hint.md)
- [Local dependency override (Go-style `replace`) for development vs registry resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/local-dep-replace-override.md)
- [`ailang lock` no-ops on zero-dep packages — stale lock header keeps VER001 firing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/lock-zero-deps-stale-header-ver001.md)
- [Constructor patterns for Option/Result against a plain scrutinee type give a bare "cannot unify" instead of the M-MATCH-ADT-XCHECK-style hint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/match-ctor-pattern-plain-scrutinee-hint.md)
- [Five friction points + serve-api CORS gap from sunholo/mcp_files 0.1.0 (M-MCP-FILE-HANDOFF F2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/mcp-files-0.1.0-friction-batch.md)
- [`messages send` silently stores unknown flags as the message body](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/messages-send-unknown-flags-stored-as-body.md)
- [Named-test bodies fail float comparisons — missing Fractional dictionary in lowered path](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/named-test-float-dict-resolution.md)
- [Native terminal input for pure AILANG TUIs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/native-terminal-tui-input.md)
- [Nightly-eval holds the rig lock all night — widen the yield ask from os-rotation-filler to nightly-eval](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/nightly-eval-rig-lock-yield.md)
- [std/ai.callMediaResult refuses Image parts on Ollama while std/ai.step accepts them](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ollama-callmediaresult-image-gate.md)
- [Ollama per-call deadline ignores the model's declared generation_timeout; standard-mode lane banks the resulting 300s kill as api_error](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ollama-v1-default-timeout-vs-generation-timeout.md)
- [OpenAI Step with tools fails on gpt-6-luna (Chat Completions + default reasoning_effort conflict) — duplicate of std-ai-tool-steps-openai-responses-api, plus two small new asks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/openai-step-tools-gpt6-luna-chat-conflict.md)
- [Misleading PAR017 cascade on postfix subscript `r[0]` inside `{ }` block: add PAR_POSTFIX_INDEX hint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/par017-postfix-index-misleading.md)
- [Parse errors need a source excerpt and a targeted hint for `,`/`=>` after an early `}`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/parser-error-source-excerpt-and-comma-farrow-hints.md)
- [pi eval runs: rejected runs bank no session, no real duration, and no importer](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/pi-eval-session-banking-and-duration-loss.md)
- [pi local (ollama-rig) lanes run with no output cap on the wire](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/pi-local-lane-output-cap-unenforced.md)
- [`ailang install` ignores the package's `ailang = ">=X"` floor — shims install and then every run fails with IMP010](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/pkg-install-ignores-ailang-floor.md)
- [cmd/ailang: `ailang pkg quality --strict` fails to forward `Strict` (`EnforceCallerRequires`) to `verifyPackage`, drops `requires_violation` caveats, and lacks `--offline`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/pkg-quality-drops-strict-caller-requires-and-offline.md)
- [`pkg quality` hides smoke output; smoke staging silently drops non-`assets/` data files](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/pkg-quality-smoke-output-and-staging.md)
- [PLE-Bench 5-vs-5 A/B (deepseek-v4.1-flash, bf9a2f4): three AILANG-side gaps — superlinear `check` latency, missing numerical stdlib, no hybrid Python-compute/AILANG-verify workflow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ple-bench-ab-check-latency-numerical-stdlib-hybrid-verify.md)
- [ple-harness episode report: std/process `execWith` (env/cwd/timeoutMs) + embed config stat on pure IO/FS runs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/ple-harness-execwith-and-embed-config-stat.md)
- [Per-subcommand process allowlist requested (git push --force leak in Daneel's audit trail)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/process-subcmd-allowlist-already-shipped.md)
- [PUB012 reads inline-tested packages as testless — interim: distinguish "not discoverable" from "absent"](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/pub012-inline-tests-false-absence.md)
- [`pure func` is not checked against its declared effect row, and iface purity is a hard-coded `true` (#1443)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/pure-keyword-vs-declared-row-and-iface-purity.md)
- [Registry validator over-matches `name:` fields as advertised tool names (daneel_ext_help publish rejected)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/registry-validator-tool-name-overmatch.md)
- [Rig binary rebuild+reinstall deferred to attended session — not executable from the triage agent](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/rig-binary-rebuild-reinstall.md)
- [Rig: ssa_constant_fold splits harnesses on the same local model (pi 7/7, opencode 1/8)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/rig-ssa-constant-fold-harness-split.md)
- [Rig: ssa_constant_fold opencode rows fail with "exports no functions, no entrypoint 'main'" (2×)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/rig-ssa-constant-fold-no-entrypoint-main.md)
- [@route response headers cannot express hyphenated header names (X-Frame-Options etc.)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/route-headers-hyphenated-names.md)
- [RT_REC_003 hint misleads models into inventing @tail-recursive on infinite non-shrinking recursion](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/rt-rec-003-infinite-recursion-hint.md)
- [`run --policy`: a confined program can forge the supervisor's `policy-result:` line (#1548)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/run-policy-result-line-forgeable.md)
- [Policy-supervised worker survives successful parent cancellation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/run-policy-worker-survives-cancellation.md)
- [serve-api Net reaches localhost + cloud metadata on every call, redirect hops included (#1522)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/serve-api-net-ssrf-surface-1522.md)
- [serve-api silently coexists with coordinator on 127.0.0.1:8765; requests split between listeners](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/serve-api-port-collision.md)
- [serve-api --static sends no security headers — OAuth consent pages are framable (clickjacking)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/serve-api-static-security-headers.md)
- [serve-api: MCP tools/call binds every JSON number as float64 — int params always fail ("expected float arguments")](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/serveapi-mcp-int-args-bind-float64.md)
- [ailang#885 — serveapi/protocol has no SDK-free MCP JSON-RPC dispatch (World 1.0 blocker)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/serveapi-protocol-mcp-dispatch.md)
- [`show` from string interpolation inside requires/ensures clauses is not encoded — ShowNormalizer misses contract exprs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/show-in-ensures-clause-unencodable.md)
- [check-file-sizes and check-boundaries are blind outside internal/ and cmd/](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/size-and-boundary-gates-scope.md)
- [SMT-encode pure _dt_* datetime builtins (addDays/startOfDay/weekday) for verify](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/smt-encode-dt-builtins.md)
- [std/stream ssePost cannot be cancelled before response headers arrive](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/sse-post-cancel-until-response-headers.md)
- [std/ai tool steps fail on OpenAI GPT-6/5.6 Luna models — Step/StreamStep are Chat-only, and provider APIs as AILANG packages](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/std-ai-tool-steps-openai-responses-api.md)
- [std/jsonschema — validate a Json against a JSON Schema (Draft 2020-12)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/std-jsonschema-validator.md)
- [std/regex: RegexMatch.groups[0] is the whole match — already documented](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/std-regex-groups-zero-is-whole-match.md)
- [std/zip: pure in-memory entry read (`listEntriesBytes(data)`, `readEntryBytesFrom(data, entry)`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/std-zip-in-memory-read.md)
- [std/json number-accessor naming, and the unwritten Result-vs-Option rule](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/stdlib-number-naming-and-result-option-convention.md)
- [`ailang storage status` ignores AILANG_MESSAGES_PROJECT and names the wrong project for the messaging store](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/storage-status-ignores-messages-project.md)
- [Effect checker charges a stored (never-called) lambda's effects to the enclosing function](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/stored-lambda-effects-charge-enclosing-fn.md)
- [Stream event loops cannot run under --strict-bytecode](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/stream-event-loop-strict-bytecode.md)
- [std/stream process sources: no exit event/code, chunk-held output, fixed 60s/5min limits with no run flag](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/stream-process-exit-event-late-output-and-timeout-flags.md)
- [std/stream: folding selectEvents variant — handlers cannot carry state between events](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/stream-select-events-fold-stateful-handler.md)
- [Three std/stream gaps for a single-process terminal agent: terminal-as-StreamSource, timeout double-report, process stderr/cwd/env](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/stream-terminal-source-timeout-error-and-process-stderr-options.md)
- [`std/string.substring` by index is quadratic over a scan (v1.6.3 and v1.8.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/substring-quadratic-scan.md)
- [Task input attachments + image-returning read so a plane agent can see images](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/task-input-attachments-and-image-read.md)
- [Terminal decoder wedges session on first unsupported byte/sequence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/terminal-decoder-unsupported-byte-wedge.md)
- [`ailang test` evaluates through a hand-built evaluator env that diverges from `ailang run` — mis-wired closures across module paths](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/test-executor-module-env-miswiring.md)
- [`ailang test` resolves imports differently from `ailang check` — inline rows can't name imported functions, named-test batch can't load sibling modules](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/test-harness-import-resolution-divergence.md)
- [fst/snd on tuples give a bare "undefined variable" with no AILANG idiom hint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/tuple-fst-snd-undefined-variable-hint.md)
- [Type-check step cost: fully-annotated recursive cycles are checked as a group (~40k steps), and string interpolation is expensive per use](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/typecheck-annotated-rec-cycle-and-interpolation-cost.md)
- [An undeclared type name in a signature becomes an opaque `TCon` and checks clean (#1485)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/unknown-type-name-in-signature.md)
- [v0.47.0 follow-ups: `show()` silently truncates into "valid-looking" output; float-vector ingest past the JSON boundary; `ailang docs` skips the stdlib version warning; darwin release binary SIGKILLs after copy](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/v047-numerics-followups-show-ingest-docs-macos.md)
- [ailang verify resolves SMT callees by bare name — std/string.length vs std/bytes.length collision](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/verify-bare-name-callee-collision.md)
- [verify: VERIFIED not refutable when ensures calls a user function (asymmetric SMT gating)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/verify-ensures-verified-without-encodable-refutation.md)
- [verify: Z3 returns an invalid model on `sat` and AILANG reports VIOLATION on a contract that holds](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/verify-invalid-model-false-violation.md)
- [cmd/ailang: `ailang verify --mutants` passes vacuous `ensures { true }` when tests kill mutants (`killed_by_proof == 0`) and lacks per-function target scoping](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/verify-mutants-lacks-proof-kill-and-function-scope.md)
- [`verify` / `ai-check` have a per-function Z3 bound but no total-run budget (#513)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/verify-total-run-budget.md)
- [WASM type-check budget is still wall-clock by default — the deterministic step ceiling (#662 ask 2) has no design doc](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/wasm-typecheck-step-ceiling-662.md)
- [std/yaml decode loses mapping key order; reserved words with/recv; no yaml encode](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/yaml-decode-loses-mapping-key-order.md)
- [std/yaml: integer map keys decode as Err — deliberate, documented behavior, not a defect](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/yaml-non-string-map-keys-err-by-design.md)
- [std/yaml round trip: unquoted dates mutate to RFC3339 strings; encode's always-quote dialect defeats hand-edited files](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/ailang-core-triage/yaml-roundtrip-date-loss-and-plain-scalars.md)

## Long-term Vision

AILANG is designed as a deterministic language for autonomous AI code synthesis. The long-term roadmap includes:

- **Structural Reflection** - Typed quasiquotes and AST manipulation
- **Schema Registry** - Machine-readable type and effect definitions
- **Capability Budgets** - Resource-bounded effects
- **Training Data Export** - Execution traces for AI self-training

For the complete vision, see [Why AILANG](/docs/why-ailang) and [Vision](/docs/vision).

---

*Generated at build time. 431 documents across 59 folders.*
