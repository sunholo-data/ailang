---
title: Design Documents
sidebar_position: 100
---

# Design Documents

This page is automatically generated from the [design_docs/implemented](https://github.com/sunholo-data/ailang/tree/dev/design_docs/implemented) directory. Each design document describes a feature, bug fix, or architectural decision that has been implemented.


## v1.9.0

- [M-KERNEL-HOT-BUDGET: keep compiling the later stages of a long program](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_9_0/m-kernel-hot-budget.md)

## v1.8.0

- [M-KERNEL-HOT-ONLY: compile only the functions in which the time goes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_8_0/m-kernel-hot-only.md)

## v1.6.4

- [M-AI-REASONING-EFFORT-OPT-IN — Operator Opt-In for Unverified Reasoning Effort](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_4/m-ai-reasoning-effort-opt-in.md)

## v1.6.3

- [M-BYTECODE-BRIDGE-RECORDS-AND-WARN: Bridge safety for nominal records and concise fallback note](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_3/m-bytecode-bridge-records-and-warn.md)
- [M-STDLIB-ZIP-MEMORY-READ: Pure In-Memory ZIP Reading and Streaming XML Fold](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_3/m-stdlib-zip-memory-read.md)

## v1.6.2

- [M-VM-FULL-COVERAGE: every function runs on the bytecode VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_2/m-vm-full-coverage.md)

## v1.6.1

- [M-IFC-SUMMARY-CONVERGENCE: finite, sound IFC summaries for recursive HOFs, shapes, and state callbacks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_1/m-ifc-summary-convergence.md)

## v1.6.0

- [M-PLATFORM-SPLIT Phase 3: Cross-Repository Extraction of `sunholo-data/ailang-ops`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_0/m-platform-split-phase3.md)
- [M-VM-COMPACT-VALUES: 32-byte values on the VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_0/m-vm-compact-values.md)
- [M-VM-DEFAULT: run AILANG programs on the bytecode VM by default](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_0/m-vm-default.md)
- [M-VM-FLOAT-FAST-PATH: decimals as fast as integers on the VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_0/m-vm-float-fast-path.md)
- [M-VM-LIST-PATTERNS: matching `h :: t` without library calls or allocation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_0/m-vm-list-patterns.md)
- [M-VM-MAP-COST: cheaper map inserts and bulk builds](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_6_0/m-vm-map-cost.md)

## v1.5.1

- [M-VM-OPERAND-FORMS: fewer, better bytecode instructions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_5_1/m-vm-operand-forms.md)

## v1.4.1

- [M-VM-GRID-HOTPATH: fewer copies for grid programs and scalar arithmetic on the VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_4_1/m-vm-grid-hotpath.md)
- [M-VM-PACKED-INT-ARRAYS: unboxed Array[int] and unwritten ranges on the VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_4_1/m-vm-packed-int-arrays.md)

## v1.3.0

- [Root-Only Dependency `[overrides]` and Semver-Compatibility Guardrails](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_3_0/m-pkg-semver-overrides.md)

## v1.1.0

- [M-AI-PROVIDER-SIGV4-AND-TOKEN-SOURCE: AWS SigV4 (Bedrock) and Short-Lived Token-Source Auth Shapes for `[[ai_provider]]`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-ai-provider-sigv4-and-token-source.md)
- [M-Clock-Sleep-Timing-Arm-Flaky-On-Runners: A Real-Sleep Test That Separates Runtime Delay Regressions From Runner Scheduling](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-clock-sleep-timing-arm-flaky-on-runners.md)
- [M-CLOUD-RETRY-AND-LANE-LIMITS: the cloud lane's truth is its last completion, and its limits are its own config](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-cloud-retry-and-lane-limits.md)
- [M-DX-PACKAGE-DOGFOODING: DX Issues Found Building AILANG Packages in AILANG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-dx-package-dogfooding.md)
- [M-EFFECT-CALLBACK-TAIL-OWNERSHIP — effect-row tails of callback parameters and returned lambdas travel in the arrow's latent row](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-effect-callback-tail-ownership.md)
- [Sprint Plan: M-FINETUNE-CORPUS-V2 — Unified Reproducible Corpus Pipeline, Hard-Fail Quarantine, and Qwen4-35B-A3B Plumbing Harness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-finetune-corpus-v2-sprint-plan.md)
- [M-FINETUNE-CORPUS-V2: Unified Reproducible Corpus Pipeline, Hard-Fail Quarantine, and Tier-2 (`Qwen4-35B-A3B`) Plumbing Gate](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-finetune-corpus-v2.md)
- [M-FIRST-CLASS-BITWISE-OPS: bitwise operators as VM opcodes and as 64-bit bit-vectors in the verifier](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-first-class-bitwise-ops.md)
- [M-LINUX-AMD64-RELEASE-BASELINE — Restore the Linux x64 CPU baseline](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-linux-amd64-release-baseline.md)
- [M-NET-PUBLIC-PRIVATE-ALLOWLIST: Operator Allowlist for Private CIDRs & Hosts Under `Net[scope=public]`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-net-public-private-allowlist.md)
- [OpenAI-Step Refusal / content_filter Classification (issue #2123)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-openai-step-refusal-content-filter.md)
- [M-PKG-VERSION-FLOOR-CONTRACT: The package version contract is checked against authoritative sources](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-pkg-version-floor-contract.md)
- [M-PROCESS-EXEC-PARENT-LIFETIME: host shutdown reaches the synchronous `Process.exec` child](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-process-exec-parent-lifetime.md)
- [M-PROCESS-RESULT-SEMANTICS: explicit start / completion / truncation semantics for `std/process.exec`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-process-result-semantics.md)
- [M-PROPERTY-OUT-OF-CONTRACT-VACUITY: honest discard counters and a non-green rule for properties that never ran an in-contract case](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-property-out-of-contract-vacuity.md)
- [M-STD-ARGS-CLI-PARSER: Shared Pure CLI Argument Parser (`std/args` vs `sunholo/args`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-std-args-cli-parser.md)
- [Sprint Plan — M-TAKE-FLATMAP-PEAK-MEMORY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-take-flatmap-peak-memory-sprint-plan.md)
- [M-TAKE-FLATMAP-PEAK-MEMORY: `take(n, flatMap(f, xs))` Cannot Bound Peak Memory — Expose the Fused Primitive That Already Exists, Fix Its Latent Type Bug, and Teach the Trap](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-take-flatmap-peak-memory.md)
- [M-TYPECHECK-ANNOTATED-SCC-BUDGET: Annotated Recursive SCC Splitting, Incremental Constraint Solving & String Interpolation Step Cost](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-typecheck-annotated-scc-budget.md)
- [M-VERIFY-LIST-QUANTIFIERS-ALL-ANY: Encode `all` and `any` over Lists with First-Order Lambdas in Contracts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-verify-list-quantifiers-all-any.md)
- [M-VERIFY-MUTANTS-UNREADABLE-TEST-INPUTS: `verify --mutants` must fail loudly on unreadable test inputs — never credit a kill](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-verify-mutants-unreadable-test-inputs.md)
- [M-VERIFY-MUTATION-GATE: Built-in Mutation Gate for Contracts (`ailang verify --mutants <manifest>`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-verify-mutation-gate.md)
- [M-VERIFY-STRING-BUILTINS-INTERPRETED: Sound Axioms & Bounded Encodings for String Builtins and Per-Character Invariants](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/m-verify-string-builtins-interpreted.md)
- [Sprint plan for M-FIRST-CLASS-BITWISE-OPS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_1_0/sprint-plan-m-first-class-bitwise-ops.md)

## v1.0.3

- [Sprint Plan: M-EVAL-AILANG-12B-ROTATION — Onboard AILANG 12B into Version Eval Loops & Leaderboards](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_3/m-eval-ailang-12b-rotation-sprint-plan.md)
- [M-EVAL-AILANG-12B-ROTATION: Onboard AILANG 12B (`v1.1.0`) into Version Eval Loops and Unified Leaderboards](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_3/m-eval-ailang-12b-rotation.md)

## v1.0.1

- [M-AI-MAX-TOKENS-DEFAULTS: Stop Starving Unregistered & Per-Call Reasoning Models with Hardcoded 4096](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_1/m-ai-max-tokens-defaults.md)
- [M-DIAG-12B-ROUND7: Six Diagnostic Fixes from Gemma 4 12B Round 7.2 Evals](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_1/m-diag-12b-round7-fixes.md)
- [Redact sensitive Env.getEnv results at collection](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_1/m-env-getenv-effect-trace-redaction.md)
- [M-FLEET-IDLE-PRECHECK-COST — the fleet idle record survives an absent required context; expiry, dev-red input and re-screen cap park for Mark](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_1/m-fleet-idle-precheck-cost.md)
- [Sprint plan for provider errors in SSE streams](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_1/m-openai-stream-error-envelope-sprint-plan.md)
- [Surface provider errors in Chat Completions streams](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_1/m-openai-stream-error-envelope.md)

## v1.0.0

- [Sprint Plan — M-CHECK-STRICT-FALLBACKS (Static "Ok contains default-valued literal" detection)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-check-strict-fallbacks-sprint-plan.md)
- [M-CHECK-STRICT-FALLBACKS — Static detection of "Ok contains default-valued literal" anti-pattern](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-check-strict-fallbacks.md)
- [M-CHESS-ENGINE: a correct, deterministic chess engine in pure AILANG — perft-proven, replayable, honest about speed](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-chess-engine.md)
- [Sprint Plan: Cost-Per-Verified-Success KPI — M4a (Cohort Freeze Mechanism)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-cost-per-success-kpi-m4a-sprint-plan.md)
- [Sprint Plan: Cost-Per-Verified-Success KPI (M1–M3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-cost-per-success-kpi-sprint-plan.md)
- [Cost-Per-Verified-Success KPI](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-cost-per-success-kpi.md)
- [M-DOCS-VISUAL-NAVIGATION-OVERHAUL: Website Docs Visual & Navigation Overhaul Swarm](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-docs-visual-navigation-overhaul.md)
- [Sprint Plan: M-EFFECT-ROW-VAR-UNIFICATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-effect-row-var-unification-sprint-plan.md)
- [M-EFFECT-ROW-VAR-UNIFICATION validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-effect-row-var-unification-validation.md)
- [M-EFFECT-ROW-VAR-UNIFICATION — Discharge effect-row variables in the effect-checking pass](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-effect-row-var-unification.md)
- [M-LET-CHAIN-EQUATION-BODY: Newline-Separated `let` Chains in `=` Bodies](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-let-chain-equation-body.md)
- [Sprint Plan — M-MCP-EXACT-TOOL-SURFACE-LANE-B](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-mcp-exact-tool-surface-lane-b-sprint-plan.md)
- [M-MCP Exact Tool Surface Lane B: Embeddable Session-Owned Protocol Surface](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-mcp-exact-tool-surface-lane-b.md)
- [Sprint Plan: M-NIGHTLY-FLAKE-GUARD](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-nightly-flake-guard-sprint-plan.md)
- [M-NIGHTLY-FLAKE-GUARD: Variance Guard for the Nightly Eval Regression Detector](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-nightly-flake-guard.md)
- [Sprint Plan: M-PLANNER-CODEX-LANE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-planner-codex-lane-sprint-plan.md)
- [M-PLANNER-CODEX-LANE: Route the Mission Planner Through the Hardened codex Spawn Recipe](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-planner-codex-lane.md)
- [Pure-row / iface-purity M1–M2 execution evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-pure-row-and-iface-purity-m1-m2-validation.md)
- [M3 validation: pure rows and SMT admission](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-pure-row-and-iface-purity-m3-validation.md)
- [Sprint Plan: M-PURE-ROW-AND-IFACE-PURITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-pure-row-and-iface-purity-sprint-plan.md)
- [M-PURE-ROW-AND-IFACE-PURITY — `pure` must mean `! {}`: reject the keyword beside a declared effect row, and derive iface purity from the checked row](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-pure-row-and-iface-purity.md)
- [M-STD-YAML-PLAIN-ENCODE — `std/yaml.encodePlain`: diff-friendly YAML for hand-edited files](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-std-yaml-plain-encode.md)
- [std/yaml: scalar mapping keys decode as the text they were written with](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-std-yaml-scalar-keys.md)
- [M-V1-CAPS-EXPLICIT-GRANT: explicit `--caps` is authoritative; `E_CAPS_MISSING` pre-flight stays for `--caps auto` and `[bin]` shims](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-v1-caps-explicit-grant-authoritative.md)
- [M-V1-CLOSEOUT-SWARM: v1.0.0 Pre-Soak Close-Out Swarm](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-v1-closeout-swarm.md)
- [Sprint Plan: M-V1-MEMORY-FOOTPRINT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-v1-memory-footprint-sprint-plan.md)
- [M-V1-MEMORY-FOOTPRINT: Memory efficiency audit and fixes for v1.0.0](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-v1-memory-footprint.md)
- [M-V1-RC1-READINESS-AND-DX-SWARM: v1.0.0-rc.1 Compiler Soundness, Engine Parity, AI Ergonomics & Public Surface Hygiene](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-v1-rc1-readiness-and-dx-swarm.md)
- [Sprint Plan: M-VM-STACK-LIMIT-PARITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-vm-stack-limit-parity-sprint-plan.md)
- [M-VM-STACK-LIMIT-PARITY implementation verification](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-vm-stack-limit-parity-verification.md)
- [M-VM-STACK-LIMIT-PARITY — the bytecode VM's 1000-frame cap diverges from the evaluator's 10,000 recursion limit: evaluator-legal deep recursion silently truncates service handlers under `--bytecode`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/m-vm-stack-limit-parity.md)
- [Sprint plan for M-CHESS-ENGINE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/sprint-plan-m-chess-engine.md)
- [Sprint Plan: M-DOCS-VISUAL-NAVIGATION-OVERHAUL (Website Docs Visual & Navigation Overhaul Swarm)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/sprint-plan-m-docs-visual-navigation-overhaul.md)
- [Sprint Plan: M-V1-CLOSEOUT-SWARM (`v1.0.0` Pre-Soak Close-Out)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/sprint-plan-m-v1-closeout-swarm.md)
- [Sprint Plan: M-V1-RC1-READINESS-AND-DX-SWARM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v1_0_0/sprint-plan-m-v1-rc1-readiness-and-dx-swarm.md)

## v0.63.0

- [M-AI-GO-TO-LANGUAGE: Making AILANG the Default AI Go-To Language (v0.63.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_63_0/m-ai-go-to-language.md)
- [M-AI-PREFERRED-V2: Closing Measured Stretch Gaps & Self-Healing Tooling (v0.63.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_63_0/m-ai-preferred-v2.md)
- [Sprint Plan: M-AI-GO-TO-LANGUAGE (v0.63.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_63_0/sprint-plan-m-ai-go-to-language.md)
- [Sprint Plan: M-AI-PREFERRED-V2 (v0.63.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_63_0/sprint-plan-m-ai-preferred-v2.md)

## v0.62.0

- [M-AI-PREFERRED-LANGUAGE: Closing the Remaining Gaps for AI-Native Programming](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_62_0/m-ai-preferred-language.md)

## v0.61.0

- [M-AGENT-DIAGNOSTICS-ERGONOMICS: High-Signal Agent Diagnostics & Contextual Record Fields](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/m-agent-diagnostics-ergonomics.md)
- [M-SYNTAX-ERGONOMICS-V1: Everyday Functional Syntax Ergonomics](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/m-syntax-ergonomics-v1.md)
- [M-SYNTAX-ERGONOMICS-V2: Lambda Tuple Destructuring, Record `let` Destructuring, and Top-Level `let` Semicolons](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/m-syntax-ergonomics-v2.md)
- [M-VERIFY-CALL-SITE-REQUIRES — check a callee's `requires` at each call (program M3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/m-verify-call-site-requires.md)
- [M-VERIFY-NUMERIC-MODEL — int64 overflow and float NaN/∞ (program M4)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/m-verify-numeric-model.md)
- [verify: callee `requires` never discharged at call sites (inlined-body verification is unsound)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/verify-call-site-precondition-not-checked.md)
- [Z3 HOF inlining is unreachable behind the callee-sort gate, and still hard-codes `(Seq Int)` underneath (#1375, #215)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/verify-hof-inline-behind-callee-sort-gate.md)
- [verify: proofs reason over Z3 unbounded Int but the runtime int is wrapping int64 — VERIFIED then garbage at runtime](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_61_0/verify-int-width-mismatch-z3-int-vs-int64.md)

## v0.60.6

- [Sprint Plan: M-FLEET-RULINGS-LEDGER — fleet-wide rulings ledger + `mission doctor` ruling notes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_60_6/m-fleet-rulings-ledger-sprint-plan.md)
- [Fleet-Wide Rulings Ledger + `mission doctor` Contradiction Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_60_6/m-fleet-rulings-ledger.md)

## v0.57.5

- [M-CASCADE-ENVELOPE-HYDRATION: close the inbox→task cascade envelope-loss routes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_5/m-cascade-envelope-hydration.md)
- [Sprint Plan — M-NET-EFFECT-PROXY-BOUNDARY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_5/m-net-effect-proxy-boundary-sprint-plan.md)
- [m-net-effect-proxy-boundary — bring AILANG's Net effect inside the egress boundary (D5 Option B)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_5/m-net-effect-proxy-boundary.md)
- [M-VERIFY-BOUNDED-UNROLLING-FALSE-COUNTEREXAMPLE: A bounded-unrolling `sat` is not a violation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_5/m-verify-bounded-unrolling-false-counterexample.md)

## v0.57.3

- [M-SERVE-API-TYPED-ARG-BINDER implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_3/m-serve-api-typed-arg-binder-implementation.md)
- [Sprint Plan: M-SERVE-API-TYPED-ARG-BINDER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_3/m-serve-api-typed-arg-binder-sprint-plan.md)
- [M-SERVE-API-TYPED-ARG-BINDER: One Declared-Type Argument Binder for MCP, A2A, and REST](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_3/m-serve-api-typed-arg-binder.md)

## v0.57.2

- [Sprint Plan: M-SCC-SHADOW-AWARE-CALLGRAPH](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_2/m-scc-shadow-aware-callgraph-sprint-plan.md)
- [M-SCC-SHADOW-AWARE-CALLGRAPH: binder-shadowed names must not create call-graph edges (#2078)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_2/m-scc-shadow-aware-callgraph.md)

## v0.57.1

- [M-SMT-FLOAT-DIV-MOD-SORT-DISPATCH: encode Float `/` and `%` by operand sort in the SMT verifier, not as truncating Int division](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_1/m-smt-float-div-mod-sort-dispatch.md)
- [Sprint plan: resync mission-control mirror after the gate-3-triage edit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_1/sprint-plan-gate3-triage-mirror-sync.md)

## v0.57.0

- [Sprint Plan: M-EFFECT-ROW-OPEN-CLOSED-RELAND (#1958 M2 re-land)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_0/m-effect-row-open-closed-reland-sprint-plan.md)
- [M-TYPECHECK-ENV-SCAN-COST: stop re-walking the whole type environment on every application](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_0/m-typecheck-env-scan-cost.md)
- [Sprint Plan: M-TYPECHECK-ENV-SCAN-COST](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_57_0/sprint-plan-m-typecheck-env-scan-cost.md)

## v0.56.0

- [Sprint Plan: M-DOCS-SEARCH-FALLBACK-CONFINEMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-docs-search-fallback-confinement-sprint-plan.md)
- [M-DOCS-SEARCH-FALLBACK-CONFINEMENT — executor evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-docs-search-fallback-confinement-validation.md)
- [M-DOCS-SEARCH-FALLBACK-CONFINEMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-docs-search-fallback-confinement.md)
- [M-EFFECT-EXPLICIT-EMPTY-CALLBACK-CONTRACT: independent evaluation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-explicit-empty-callback-contract-evaluation-initial.md)
- [M-EFFECT-EXPLICIT-EMPTY-CALLBACK-CONTRACT: independent evaluation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-explicit-empty-callback-contract-evaluation.md)
- [Sprint Plan: M-EFFECT-EXPLICIT-EMPTY-CALLBACK-CONTRACT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-explicit-empty-callback-contract-sprint-plan.md)
- [Explicit-empty callback contract execution evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-explicit-empty-callback-contract-validation.md)
- [M-EFFECT-EXPLICIT-EMPTY-CALLBACK-CONTRACT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-explicit-empty-callback-contract.md)
- [#2008 alias ownership follow-up — independent evaluation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-latent-alias-ownership-evaluation.md)
- [Alias ownership review repair validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-latent-alias-ownership-validation.md)
- [Post-merge #1963 consumer classification — resolved by accepted explicit-empty contracts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-latent-nested-callbacks-consumer-followup.md)
- [PR #1963 independent sprint evaluation — PASS 93/100](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-latent-nested-callbacks-evaluation.md)
- [Sprint Plan — M-EFFECT-LATENT-NESTED-CALLBACKS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-latent-nested-callbacks-sprint-plan.md)
- [M-EFFECT-LATENT-NESTED-CALLBACKS — Charge function values nested in data arguments, and close concrete-annotation tails wherever a function's row is read](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-latent-nested-callbacks.md)
- [M-EFFECT-ROW-OPEN-CLOSED-SOUNDNESS: independent evaluation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-row-open-closed-soundness-evaluation-initial.md)
- [M-EFFECT-ROW-OPEN-CLOSED-SOUNDNESS: independent evaluation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-row-open-closed-soundness-evaluation.md)
- [Sprint Plan: M-EFFECT-ROW-OPEN-CLOSED-SOUNDNESS (#1958)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-row-open-closed-soundness-sprint-plan.md)
- [M-EFFECT-ROW-OPEN-CLOSED-SOUNDNESS validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-row-open-closed-soundness-validation.md)
- [M-EFFECT-ROW-OPEN-CLOSED-SOUNDNESS — An open row must not lose its labels when it meets a closed row](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-effect-row-open-closed-soundness.md)
- [Gate-0 Watermark Crash Safety](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-gate0-watermark-crash-safety.md)
- [#2007 independent evaluation — PASS 90/100](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-ifc-function-value-sinks-evaluation.md)
- [M-IFC-FUNCTION-VALUE-SINKS — completed sprint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-ifc-function-value-sinks-sprint-plan.md)
- [M-IFC-FUNCTION-VALUE-SINKS validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-ifc-function-value-sinks-validation.md)
- [M-IFC-FUNCTION-VALUE-SINKS — Sink requirements travel with the function value](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-ifc-function-value-sinks.md)
- [Independent sprint evaluation — PR #1849, round 2](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-asset-lock-resolution-evaluation-round2.md)
- [PR #1849 — final independent evaluation, round 3](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-asset-lock-resolution-evaluation-round3.md)
- [Sprint Plan: M-PKG-ASSET-LOCK-RESOLUTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-asset-lock-resolution-sprint-plan.md)
- [M-PKG-ASSET-LOCK-RESOLUTION: lockfile-driven, semver-correct asset resolution for std/package.assetPath](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-asset-lock-resolution.md)
- [Sprint Plan: M-PKG-AUTHORITY-CHOKEPOINT (#1720)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-authority-chokepoint-sprint-plan.md)
- [M-PKG-AUTHORITY-CHOKEPOINT: route every package network and `$HOME` write through one confinement gate, and make a bypass fail a test](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-authority-chokepoint.md)
- [Sprint Plan: M-PKG-SMOKE-STAGED-LOCK](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-smoke-staged-lock-sprint-plan.md)
- [M-PKG-SMOKE-STAGED-LOCK: stage the *published* view (manifest + lock) for the temp-dir smoke](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-pkg-smoke-staged-lock.md)
- [Sprint plan: M-PUBLISH-PROTECTED-KEY-FILE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-publish-protected-key-file-sprint-plan.md)
- [M-PUBLISH-PROTECTED-KEY-FILE implementation validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-publish-protected-key-file-validation.md)
- [M-PUBLISH-PROTECTED-KEY-FILE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-publish-protected-key-file.md)
- [M-VM-ENTRY-MODULE-SHADOWING: `ailang run --bytecode --entry main` resolves an imported module's `main`, not the entry module's](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/m-vm-entry-module-shadowing.md)
- [Sprint plan — M-GATE0-WATERMARK-CRASH-SAFETY (#981)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/sprint-plan-gate0-watermark-crash-safety.md)
- [Sprint plan: pi controller session-protocol note](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/sprint-plan-pi-controller-protocol-note.md)
- [Sprint Plan: M-FLEET-PI-PROVIDER-ERROR-RETRY-SEAM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_56_0/sprint-plan-pi-provider-error-retry-seam.md)

## v0.55.0

- [M-EVAL-HIDDEN-TESTS: Held-Out Tests and a Per-Benchmark Exec Timeout](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/m-eval-hidden-tests.md)
- [M-VM-QUICK-WINS Sprint Plan: Phases 0–1 (runtime-only)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/m-vm-quick-wins-sprint-plan.md)
- [Sprint plan: repair sprint-evaluator mirror drift](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/sprint-plan-agents-mirror-sync-red.md)
- [M-CONTROLPLANE-ASSERT-PEEK](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/sprint-plan-controlplane-assert-peek.md)
- [Sprint plan: scope mission-control's prescribed message commands to the prod store](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/sprint-plan-controlplane-store-scope.md)
- [Sprint: planner lane fence parsing — fleet iteration 65](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/sprint-plan-planner-lane-fences.md)
- [Sprint plan: planner placement and human-decision STOP gates](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/sprint-plan-planner-placement-stop-gates.md)
- [M-SWEEP-ACCOUNT-HOME — fleet iteration 67](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_55_0/sprint-plan-sweep-account-home.md)

## v0.54.19

- [M-CLOUD-NATIVE-SESSION-JSONL Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_19/m-cloud-native-session-jsonl-sprint-plan.md)
- [Cloud Executors: Persist Every Provider's Native Session JSONL](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_19/m-cloud-native-session-jsonl.md)
- [M-QUORUM-REVIEWER-CAP-HIT-LOUD — a reviewer that spends its whole output budget is a truncation, not "malformed JSON"](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_19/m-quorum-reviewer-cap-hit-loud.md)
- [Sprint Plan: M-QUORUM-REVIEWER-CAP-HIT-LOUD](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_19/sprint-plan-quorum-reviewer-cap-hit-loud.md)
- [M-FLEET-ZSH-SAFE-MISSION-LIBS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_19/sprint-plan-zsh-safe-mission-libs.md)

## v0.54.18

- [M-AUDIO-RELEASE: audio boundaries and trustworthy reports](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-audio-release-sprint-plan.md)
- [Sprint: M-BENCHMARK-PERFORMANCE-REFRESH](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-benchmark-performance-refresh-sprint-plan.md)
- [Benchmark performance refresh: verification and publication record](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-benchmark-performance-refresh-verification.md)
- [M-BENCHMARK-PERFORMANCE-REFRESH](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-benchmark-performance-refresh.md)
- [M-SMT-PARAMETRIC-ADT: typed error payload verification](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-smt-parametric-adt-declarations-sprint-plan.md)
- [M-SMT-PARAMETRIC-ADT-DECLARATIONS: retain concrete error payload types](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-smt-parametric-adt-declarations.md)
- [M-STD-AUDIO-WAV-READ: validated WAV metadata and packed PCM conversion](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-std-audio-wav-read.md)
- [M-STD-AUDIO-WAV-WRITE-CHECKED: valid RIFF output and ordinary input guards](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-std-audio-wav-write-checked.md)
- [M-STD-STRING-FORMAT-FIXED: bounded fixed-decimal reporting](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/m-std-string-format-fixed.md)
- [Sprint Plan: Routing evidence heading shapes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/sprint-plan-routing-check-heading-shapes.md)
- [Sprint Plan: M-FLEET-STALL-OWN-TRANSCRIPT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_18/sprint-plan-stall-own-session-transcript.md)

## v0.54.17

- [M-GO-TOOLCHAIN-BUMP-1-26-10: Bounded Go toolchain patch bump 1.26.9 → 1.26.10 to clear GO-2026-6809](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_17/m-go-toolchain-bump-1-26-10.md)
- [Sprint: OpenAI mission-role allowlist](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_17/sprint-plan-openai-role-allowlist.md)
- [Sprint plan: quota opencode is not a pool](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_17/sprint-plan-quota-opencode-not-a-pool.md)
- [Sprint plan: rotate-log legacy headings](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_17/sprint-plan-rotate-log-legacy-headings.md)
- [Sprint plan: mission-control skill pi extension discovery](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_17/sprint-plan-skill-pi-probe-no-extensions.md)
- [Sprint plan: sprint-executor cloud push per milestone](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_17/sprint-plan-sprint-executor-cloud-push.md)

## v0.54.16

- [Sprint plan — `rotate-log:status-archive-structural-header` (fleet iteration 46)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_16/sprint-plan-rotate-log-status-archive-structural-header.md)

## v0.54.15

- [Sprint plan: M-FLEET-GATE4-STATUS-STAMP-SHAPE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_15/sprint-plan-gate4-status-stamp-shape.md)
- [Sprint Plan: M-FLEET-INDEX-REGENERATE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_15/sprint-plan-mission-index-regenerate.md)

## v0.54.14

- [Examples Manifest Statistics Sync — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_14/examples-manifest-stat-sync-sprint-plan.md)
- [Examples Manifest Statistics Sync — close the stale-stats and unmanifested-example holes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_14/examples-manifest-stat-sync.md)
- [M-RUN-ENTRY-NO-EXPORTS-FAIL-LOUD: `ailang run` on a module with no exports must fail loudly, not exit 0](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_14/m-run-entry-no-exports-fail-loud.md)
- [M-VM-LIST-TAIL-SHARE — residual sprint plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_14/m-vm-list-tail-share-sprint-plan.md)
- [M-VM-LIST-TAIL-SHARE: O(1) list-tail binding on the bytecode VM (cons-pattern walks are O(n²))](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_14/m-vm-list-tail-share.md)

## v0.54.13

- [Sprint Plan: M-NAMEDTEST-STRIP-STRING-BLIND-BRACES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/m-namedtest-strip-string-blind-braces-sprint-plan.md)
- [Named-test source strip: parse-time block ends replace the string-blind brace scan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/m-namedtest-strip-string-blind-braces.md)
- [M-SHAREDINDEX-MAXSCAN-DETERMINISM: Strict-mode bounded scans must be deterministic](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/m-sharedindex-maxscan-determinism.md)
- [Sprint Plan: M-TEST-PACKAGE-SOURCE-CHECK](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/m-test-package-source-check-sprint-plan.md)
- [m-test-package-source-check — `test --package` type-checks every source module](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/m-test-package-source-check.md)
- [Sprint Plan: M-TEST-STRIP-BRACE-LITERALS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/m-test-strip-brace-literals-sprint-plan.md)
- [m-test-strip-brace-literals — Stop brace-counting raw text to find test-block ends](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/m-test-strip-brace-literals.md)
- [source_strip test skip-range scan miscounts braces inside string literals](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/source-strip-string-brace-skip-ranges.md)
- [Sprint Plan: Gate 3b CI poll background discipline](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_13/sprint-plan-gate3b-ci-poll-background.md)

## v0.54.12

- [M-QUORUM-ARTIFACT-DIR-STABLE: Durable, Repo-Scoped Quorum Evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_12/m-quorum-artifact-dir-stable.md)
- [M-QUORUM-SALVAGE — Never Discard a Reviewer's Reject; Locate the Parse Break](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_12/m-quorum-salvage-retry.md)
- [M-FLEET-WORKTREE-WRITER-DEATH — terminal verdict after a writer dies](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_12/sprint-plan-mission-worktree-writer-death.md)
- [Sprint Plan: M-FLEET-QUORUM-ARTIFACT-DIR](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_12/sprint-plan-quorum-artifact-dir.md)
- [Sprint plan: M-FLEET-QUORUM-SALVAGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_12/sprint-plan-quorum-salvage.md)
- [M-FLEET-SLOT-UNCLASSIFIED — reachable unknown-label verdict](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_12/sprint-plan-slot-verdict-unclassified.md)

## v0.54.10

- [Sprint Plan: spawnProcessResult](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_10/spawn-process-result-sprint-plan.md)
- [spawnProcessResult: a Result-returning process spawn](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_10/spawn-process-result.md)

## v0.54.9

- [M-FLEET-GATE0-LEDGER-PROVENANCE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_9/sprint-plan-gate0-ledger-provenance.md)

## v0.54.7

- [Sprint Plan: M-CORETI-SHARED-ENCODING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_7/m-coreti-shared-encoding-sprint-plan.md)
- [CoreTypeInfo cache blob: subtree-shared encoding (motoko `session.ail` 188 MB → under 1 MB)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_7/m-coreti-shared-encoding.md)
- [Sprint plan: exit-path notices bounded (fleet iteration 33)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_7/sprint-plan-exit-path-notices-bounded.md)
- [Sprint report: exit-path notices bounded (fleet iteration 33)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_7/sprint-report-exit-path-notices-bounded.md)
- [Stapledon's Voyage v0.54.6 Bump: Workaround Register & Retirement Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_7/stapledon-v0-54-6-workarounds.md)
- [Sprint Plan: Stapledon Workaround Retirement](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_7/stapledon-workarounds-sprint-plan.md)

## v0.54.6

- [Quorum External Zero-Signal Guard](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_6/m-quorum-external-zero-signal-guard.md)
- [Restricted worker compile-cache isolation: implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_6/run-policy-worker-cache-dir-implementation.md)
- [Sprint Plan: Restricted worker compile-cache isolation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_6/run-policy-worker-cache-dir-sprint-plan.md)
- [Sprint Plan — M-QUORUM-ZERO-SIGNAL: Quorum external zero-signal guard](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_6/sprint-plan-quorum-zero-signal-guard.md)

## v0.54.5

- [Sprint M-WORKER-FOLLOWUP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_5/m-worker-policy-and-lazy-ai-sprint-plan.md)
- [M-WORKER-FOLLOWUP: Policy Worker Lifetime and Keyless CLI Startup](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_5/m-worker-policy-and-lazy-ai.md)

## v0.54.4

- [Sprint Plan: M-BACKGROUND-WORKER-LIFECYCLE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_4/m-background-worker-lifecycle-sprint-plan.md)
- [M-BACKGROUND-WORKER-LIFECYCLE validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_4/m-background-worker-lifecycle-validation.md)
- [M-BACKGROUND-WORKER-LIFECYCLE: Owned Subprocess Shutdown and Cancellation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_4/m-background-worker-lifecycle.md)

## v0.54.1

- [Claude credit gateway: CLI compatibility evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_1/m-cloud-claude-api-credit-guard-cli-contract.md)
- [Claude API credit deployment review — M0/M6](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_1/m-cloud-claude-api-credit-guard-deployment.md)
- [Claude API credit lane operations](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_1/m-cloud-claude-api-credit-guard-operator-guide.md)
- [M-CLOUD-CLAUDE-API-CREDIT-GUARD: conservative recovery addendum](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_1/m-cloud-claude-api-credit-guard-recovery.md)
- [Sprint Plan: M-CLOUD-CLAUDE-API-CREDIT-GUARD](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_1/m-cloud-claude-api-credit-guard-sprint-plan.md)
- [M-CLOUD-CLAUDE-API-CREDIT-GUARD: Claude cloud execution within confirmed API credits](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_1/m-cloud-claude-api-credit-guard.md)

## v0.54.0

- [Sprint Plan: M-IO-READLINE-EOF-OPTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_0/m-io-readline-eof-option-sprint-plan.md)
- [M-IO-READLINE-EOF-OPTION — `readLineOpt() -> Option[string]`: EOF is `None`, not `""`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_0/m-io-readline-eof-option.md)
- [Sprint Plan: M-SERVEAPI-RESPONSE-HEADERS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_0/m-serveapi-response-headers-sprint-plan.md)
- [serve-api Response Headers: Security Headers on `--static` + Hyphenated Route Headers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_0/m-serveapi-response-headers.md)
- [Sprint Plan: M-TERMINAL-UI-NATIVE-INPUT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_0/m-terminal-ui-native-input-sprint-plan.md)
- [Native terminal sprint validation and delivery](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_0/m-terminal-ui-native-input-validation.md)
- [M-TERMINAL-UI-NATIVE-INPUT — Enable the existing terminal UI package](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_54_0/m-terminal-ui-native-input.md)

## v0.53.1

- [M-ALIAS-BODY-CLOSURE implementation evidence](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-alias-body-closure-implementation-report.md)
- [Sprint Plan: M-ALIAS-BODY-CLOSURE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-alias-body-closure-sprint-plan.md)
- [M-ALIAS-BODY-CLOSURE: interface alias bodies and schemes must be closed over their defining module](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-alias-body-closure.md)
- [M-AUTO-MERGE-CODE-PRS implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-auto-merge-code-prs-implementation.md)
- [Sprint Plan: M-AUTO-MERGE-CODE-PRS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-auto-merge-code-prs-sprint-plan.md)
- [Per-Agent Auto-Merge for Code PRs (check-gated, non-author approver)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-auto-merge-code-prs.md)
- [M-CODEX-OAUTH-PROFILES sprint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-codex-oauth-profiles-sprint-plan.md)
- [M-EFFECT-LATENT-FUNCTION-VALUES sprint plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-effect-latent-function-values-sprint-plan.md)
- [M-EFFECT-LATENT-FUNCTION-VALUES execution validation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-effect-latent-function-values-validation.md)
- [Sprint Plan: M-MCPHTTP-TYPED-HOST-ERRORS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-mcphttp-typed-host-errors-sprint-plan.md)
- [M-MCPHTTP-TYPED-HOST-ERRORS: a host can return a typed JSON-RPC error from Invoke (#1602)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-mcphttp-typed-host-errors.md)
- [Sprint Plan: M-NAMED-TEST-EFFECTFUL-HELPER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-named-test-effectful-helper-sprint-plan.md)
- [Named Test Effectful Helper Honesty (strip policy + truthful diagnostics)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-named-test-effectful-helper.md)
- [Sprint Plan: M-SKILL-FEATURE-DISCOVERABILITY-GATE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-skill-feature-discoverability-gate-sprint-plan.md)
- [M-SKILL-FEATURE-DISCOVERABILITY-GATE: a mandatory prompt-load step before agents write .ail](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/m-skill-feature-discoverability-gate.md)
- [`run --policy`: the restricted worker drops `AILANG_CACHE_DIR` — the compile cache lands inside `fs_sandbox`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/run-policy-worker-cache-dir.md)
- [Sprint Plan: codex controller role-env delivery](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/sprint-plan-codex-controller-role-env.md)
- [Sprint plan — M-FLEET-GATE0-SELF-NOTICES: port World's Gate-0 self-notice read into the shared harness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/sprint-plan-gate0-self-notices.md)
- [Sprint plan: M-MAIN-CHECKOUT-FF-SYNC](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_1/sprint-plan-main-checkout-ff-sync.md)

## v0.53.0

- [Sprint Plan: M-FS-DENY-WRITE-DIR-RENAME](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-fs-deny-write-dir-rename-sprint-plan.md)
- [M-FS-DENY-WRITE-DIR-RENAME: Deny patterns must protect their ancestor directories](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-fs-deny-write-dir-rename.md)
- [Sprint Plan: M-IFC-AUTHORITY-SCOPING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-ifc-authority-scoping-sprint-plan.md)
- [M-IFC-AUTHORITY-SCOPING — Narrowing IFC Authority Primitives (Scoped Declassify + Call-Site Positive-Label Enforcement)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-ifc-authority-scoping.md)
- [Sprint Plan: Inline-test expected values](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-inline-test-expected-values-sprint-plan.md)
- [Inline-Test Expected Values: lists and ADTs evaluate; `check` rejects what `test` cannot run](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-inline-test-expected-values.md)
- [Sprint Plan: M-PKG-REGISTRY-CONFINEMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-pkg-registry-confinement-sprint-plan.md)
- [M-PKG-REGISTRY-CONFINEMENT: a policy-confined agent cannot fetch from the registry, write the registry cache, or have its planted copy trusted — and hosts get a read-only package root](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-pkg-registry-confinement.md)
- [Sprint Plan: M-RUN-POLICY-RESULT-UNFORGEABLE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-run-policy-result-unforgeable-sprint-plan.md)
- [M-RUN-POLICY-RESULT-UNFORGEABLE: the confined program cannot forge the supervisor's `policy-result:` line (#1548)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-run-policy-result-unforgeable.md)
- [Sprint Plan: M-STD-YAML-ENCODE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-std-yaml-encode-sprint-plan.md)
- [M-STD-YAML-ENCODE — `std/yaml` encode: the `Json` ADT → idiomatic block YAML](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-std-yaml-encode.md)
- [Sprint Plan: M-STD-YAML-MAPPING-KEY-ORDER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-std-yaml-mapping-key-order-sprint-plan.md)
- [M-STD-YAML-MAPPING-KEY-ORDER: `std/yaml` preserves YAML mapping key order](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-std-yaml-mapping-key-order.md)
- [Sprint Plan: M-WITH-RECV-RESERVED-WORDS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-with-recv-reserved-words-sprint-plan.md)
- [M-WITH-RECV-RESERVED-WORDS: Keep `with`/`recv` Reserved, Fix the Diagnostic Floor They Stand On](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_53_0/m-with-recv-reserved-words.md)

## v0.52.6

- [Sprint Plan: M-SPRINT-LOC-NULL-SENTINEL](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_6/m-sprint-loc-null-sentinel-sprint-plan.md)
- [Sprint-state `estimated_loc` sentinel migration: `0` → `null`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_6/m-sprint-loc-null-sentinel.md)
- [Sprint Plan: M-TASK-INPUTS — Typed cloud task inputs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_6/m-task-inputs-sprint-plan.md)
- [M-TASK-INPUTS: Typed Task Inputs — Fetch a Named `{repo, ref, path}` Into the Workspace Before the Agent Runs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_6/m-task-inputs.md)

## v0.52.2

- [Sprint Plan: M-MISSION-HEARTBEAT-DRIVER-ROOT (Rev 5.2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_2/m-mission-heartbeat-driver-root-sprint-plan.md)
- [M-MISSION-HEARTBEAT-DRIVER-ROOT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_2/m-mission-heartbeat-driver-root.md)
- [Sprint plan: M-MISSION-ROTATE-LOG-SAFE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_2/m-mission-rotate-log-safe-sprint-plan.md)
- [M-MISSION-ROTATE-LOG-SAFE: Resolve the Registry Once and Name Archive Mutation Explicitly](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_2/m-mission-rotate-log-safe.md)
- [M-TEST-RUNNER-COMPILE-ONCE: `ailang test` compiles a test file once, not once per named test](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_2/m-test-runner-compile-once.md)
- [Sprint plan: pi-runner pre-dirty verdict (fleet iteration 20)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_2/sprint-plan-pi-runner-predirty.md)

## v0.52.1

- [Sprint evaluation — M-CONTROLLER-CAPACITY-ADMISSION (iteration 15)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_1/sprint-eval-controller-capacity-admission.md)
- [Sprint plan: controller classifies HTTP 402 as capacity (M-CONTROLLER-CAPACITY-ADMISSION)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_1/sprint-plan-controller-capacity-admission.md)

## v0.52.0

- [M-BYTECODE-NESTED-PATTERN-LOWERING — pattern lowering is flat-only: nested patterns (`a :: b :: rest`) become evaluator-only, and literal/nested sub-patterns match too permissively on the strict VM (silent wrong results)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-bytecode-nested-pattern-lowering.md)
- [Sprint Plan: M-CLAUDE-CODE-MODS (Phases 0–2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-claude-code-mods-sprint-plan.md)
- [M-CROSS-ARCH-FLOAT-DETERMINISM: std/math transcendental results (exp, log, sin, …) differ by 1 ulp between arm64 and x86_64 — all three backends delegate to host-Go `math`, which is not bit-stable across GOARCH](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-cross-arch-float-determinism.md)
- [M-CTOR-PATTERN-ALIAS-AND-SCOPE: constructor import aliases are never bound (patterns silently never match; expressions fail "undefined variable"), and a constructor pattern naming an unknown constructor compiles clean and never matches](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-ctor-pattern-alias-and-scope.md)
- [M-ELABORATOR-LEXICAL-SCOPE: The elaborator resolves identifiers with no lexical scope — imports, builtins, and ADT constructors pre-empt every local binder](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-elaborator-lexical-scope.md)
- [Sprint Plan: M-EVAL-TAIL-CALLS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-eval-tail-calls-sprint-plan.md)
- [M-EVAL-TAIL-CALLS: tail-call elimination in the tree-walking evaluator](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-eval-tail-calls.md)
- [M-FLOAT-ORD-ONE-SEMANTICS — one answer to ordered float comparisons with NaN, on every path](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-float-ord-one-semantics.md)
- [M-FOLDL-CONS-COST-MODEL: the documented-safe list-building path — `foldl` with a consing step, and "prepend then reverse" — is O(n²); std/list's cost claims must say so, the language needs one linear stateful-accumulate primitive, and the VM runs the shape ~2.4× slower than the interpreter](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-foldl-cons-cost-model.md)
- [M-FULLWIDTH-INT-LITERALS-AND-LOGICAL-SHIFT: Hex/binary/octal int literals above 2^63−1 do not parse (u64 hash constants unwritable), pattern literals silently misparse, and there is no logical right shift](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-fullwidth-int-literals-and-logical-shift.md)
- [Sprint Plan: M-IFC-DECLARED-RECORD-LABELS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-ifc-declared-record-labels-sprint-plan.md)
- [M-IFC-DECLARED-RECORD-LABELS — labels written inside a type are label sources](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-ifc-declared-record-labels.md)
- [Sprint Plan: M-INT-DIV-ZERO-ERROR](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-int-div-zero-error-sprint-plan.md)
- [M-INT-DIV-ZERO-ERROR: integer division and modulo by zero raise RT001, not a Go panic](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-int-div-zero-error.md)
- [M-INTERPRETER-TAIL-CALL-ELIMINATION: The Tree-Walking Interpreter Diverges From the VM on Tail Calls (RT_REC_003 at 10k Where the VM Runs in Constant Stack)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-interpreter-tail-call-elimination.md)
- [M-ITERATIVE-LIST-REMAINING: complete M-ITERATIVE-LIST — `any`/`findIndex` (O(n²) on the VM, RT_REC_003 on the interpreter) and `foldr` + the `maximum`/`minimum` family (O(n²) + frame caps) delegate to iterative builtins; the Go-codegen engine already runs them iteratively](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-iterative-list-remaining.md)
- [M-JSON-NUMBER-ROUNDTRIP: std/json float numbers do not round-trip — −0.0 sign loss, ≥1e21 integer-digit expansion, ≥2^63 decode saturation, silent ±Inf on out-of-range literals](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-json-number-roundtrip.md)
- [Sprint Plan: M-MCP-OAUTH-PACKAGE (`sunholo/mcp_oauth` 0.1.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-mcp-oauth-package-sprint-plan.md)
- [M-MCP-OAUTH-PACKAGE: `sunholo/mcp_oauth`, an OAuth 2.1 authorization server for MCP services, in AILANG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-mcp-oauth-package.md)
- [M-NAMEDTEST-TEMPFILE-LEAK — Interrupted `ailang test` leaves `_namedtest_body_*.ail` in the package; pkg quality/publish/git ship it](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-namedtest-tempfile-leak.md)
- [Sprint plan: M-NET-SCOPE-PUBLIC (#1522)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-net-scope-public-sprint-plan.md)
- [M-NET-SCOPE-PUBLIC: redirect-hop containment + `Net[scope=public]` (#1522, S0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-net-scope-public.md)
- [M-OPENROUTER-IMAGE-OUTPUT: Route AI Image Generation Through OpenRouter (Chat-API Modalities + Per-Call Model Choice)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-openrouter-image-output.md)
- [M-PARSER-NULLARY-SINGLE-CTOR-CURSOR: Leading-Pipe Nullary Constructor Swallows the Next Declaration's First Token](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-parser-nullary-single-ctor-cursor.md)
- [M-TEST-HARNESS-MODULE-SCOPED-ENVS: Module-scoped private names in the test harness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-test-harness-module-scoped-envs.md)
- [M-VM-ADT-TAG-CHECK-LOWERING — mixed-match ADT tag checks lower as record field access (`_record_get` on an ADT): strict VM crash on constructor sub-patterns (e.g. `TText(t) :: r`), broken Go from `--emit-go-v2`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-vm-adt-tag-check-lowering.md)
- [M-VM-IFCHAIN-TAG-GUARD-LOWERING — ADT sub-pattern conds crash the strict VM (`_record_get` on an ADT) and guards evaluate before pattern bindings (unbound variable) — two if-chain lowering gaps outside the nested-pattern and var-pattern sibling scopes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-vm-ifchain-tag-guard-lowering.md)
- [M-VM-MATCH-LOWERING — one recursive match lowering for the bytecode VM (nested patterns, constructor sub-patterns, guards over bindings, catch-all arms)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-vm-match-lowering.md)
- [M-VM-VAR-PATTERN-DEFAULT-ARM — variable patterns in match arms are evaluator-only on the strict VM (unbound variable), and misplaced/guarded variable arms give **silent wrong results** on the VM and in generated Go](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_52_0/m-vm-var-pattern-default-arm.md)

## v0.51.0

- [Sprint Plan: M-SERVEAPI-DIRECTORY-READY, Phase A (Anthropic)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_51_0/m-serveapi-directory-ready-sprint-plan.md)
- [Sprint Plan: M-VM-PURE-BUILTIN-COVERAGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_51_0/m-vm-pure-builtin-coverage-sprint-plan.md)
- [M-VM-PURE-BUILTIN-COVERAGE: pure builtins run on the strict VM, and the gap is measured](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_51_0/m-vm-pure-builtin-coverage.md)

## v0.50.0

- [M-EXECUTOR-ENV-HARDENING: A Typed Environment Boundary for the Agent Executor Fleet](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_50_0/m-executor-env-hardening.md)
- [Sprint plan: mission-base derives the default branch (ticket `mission-base:hardcoded-origin-dev`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_50_0/sprint-plan-mission-base-default-branch.md)
- [Sprint plan: pi runner types a provider quota refusal (ticket `pi-runner:quota-429-reported-as-empty-worktree`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_50_0/sprint-plan-pi-runner-provider-quota.md)

## v0.49.0

- [Sprint plan: stall watchdog descendant progress](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_49_0/sprint-plan-stall-descendant-progress.md)

## v0.48.0

- [M-MOTOKO-DST-MIGRATION: Adopt Arni's phase-core/DST refactor and re-prove our fork's improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_48_0/m-motoko-dst-refactor-migration.md)
- [Motoko fork disposition — iteration 1](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_48_0/m-motoko-fork-disposition.md)
- [M-PACKAGE-AUTHORING: Offline guidance and evidence inventory](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_48_0/m-package-authoring-discovery.md)
- [Sprint Plan: M-PKG-REGISTRY-DISCOVERABILITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_48_0/m-pkg-registry-discoverability-sprint-plan.md)
- [M-PKG-REGISTRY-DISCOVERABILITY — the registry as the first stop](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_48_0/m-pkg-registry-discoverability.md)
- [Sprint Plan: M-VM-DETERMINISM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_48_0/m-vm-determinism-sprint-plan.md)
- [M-VM-DETERMINISM: Bytecode VM nondeterminism — Go map iteration order selects record types/field indices at compile time](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_48_0/m-vm-determinism.md)

## v0.47.2

- [M-BYTECODE-GETFIELD-SLOT-RESOLUTION — GET_FIELD compiles the wrong slot index when two record types share a field name at different positions (silent wrong reads under `--bytecode`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_47_2/m-bytecode-getfield-slot-resolution.md)
- [Sprint plan: M-SERVEAPI-SDK-FREE-MCP (#885)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_47_2/m-serveapi-sdk-free-mcp-dispatch-sprint-plan.md)
- [M-SERVEAPI-SDK-FREE-MCP: a stdlib-only MCP dispatcher inside `serveapi` (#885)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_47_2/m-serveapi-sdk-free-mcp-dispatch.md)
- [M-UI-VITE8-MIGRATION: Modernize the Dashboard UI toolchain to Vite 8](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_47_2/m-ui-vite8-migration.md)
- [Sprint plan: M-FLEET-PI-SANDBOX-WIRING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_47_2/sprint-plan-pi-runner-sandbox-wiring.md)

## v0.47.0

- [Sprint plan: M-NUMERICS-VEC-ARRAY-INGEST](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_47_0/m-numerics-vec-array-ingest-sprint-plan.md)
- [M-NUMERICS-VEC-ARRAY-INGEST: Unboxed float arrays, bulk update, binary numeric ingest](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_47_0/m-numerics-vec-array-ingest.md)

## v0.46.0

- [Sprint Plan: M-EFFECT-CEILING-REACHABLE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_46_0/m-effect-ceiling-reachable-sprint-plan.md)
- [M-EFFECT-CEILING-REACHABLE: compute the package effect ceiling over what the package reaches](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_46_0/m-effect-ceiling-reachable.md)
- [Sprint plan: M-SERVEAPI-OPERATOR-SURFACE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_46_0/m-serveapi-operator-surface-sprint-plan.md)
- [M-SERVEAPI-OPERATOR-SURFACE: what serve-api exposes is the operator's choice](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_46_0/m-serveapi-operator-surface.md)
- [M-SMT-NULLARY-CALLEE — sprint plan (no design doc)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_46_0/m-smt-nullary-callee-sprint-plan.md)

## v0.45.0

- [Sprint plan: reap descendants when a fleet slot is killed](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_45_0/m-fleet-slot-kill-reaps-descendants-sprint-plan.md)
- [M-SERVER-ORIGIN-POLICY: `ailang server` becomes same-origin by default, and its WebSocket checks Origin](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_45_0/m-server-origin-policy.md)
- [Sprint plan: M-STDLIB-ROOT-RESOLUTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_45_0/m-stdlib-root-resolution-sprint-plan.md)
- [M-STDLIB-ROOT-RESOLUTION: one stdlib root for every command (`ailang docs std/<module>` fails outside a project root)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_45_0/m-stdlib-root-resolution.md)

## v0.44.0

- [Sprint Plan: M-SERVEAPI-BIND-HOST-CORS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_44_0/m-serveapi-bind-host-cors-sprint-plan.md)
- [M-SERVEAPI-BIND-HOST-CORS: serve-api binds loopback by default, CORS is opt-in and allowlistable](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_44_0/m-serveapi-bind-host-cors.md)
- [Sprint Plan: M-SERVEAPI-WS-BRIDGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_44_0/m-serveapi-websocket-bridge-sprint-plan.md)
- [M-SERVEAPI-WS-BRIDGE: a serve-api WebSocket route with a per-frame AILANG verdict](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_44_0/m-serveapi-websocket-bridge.md)
- [Sprint Plan: M-STD-AUDIO](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_44_0/m-std-audio-sprint-plan.md)
- [M-STD-AUDIO: `std/audio`, PCM to WAV in pure AILANG plus a pure-Go Ogg Opus encoder](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_44_0/m-std-audio.md)

## v0.43.2

- [M-COMPILE-CACHE-DIRTY-BUILD-KEY — a rebuilt compiler must not be served its predecessor's verdicts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_43_2/m-compile-cache-dirty-build-key.md)
- [M-FLOAT-EQ-ONE-SEMANTICS — one answer to `NaN == NaN`, on every path](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_43_2/m-float-eq-one-semantics.md)

## v0.42.0

- [M-EQ-DERIVE-CONTAINERS — Sprint Plan (re-land)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_42_0/m-eq-derive-containers-sprint-plan.md)
- [M-EQ-DERIVE-CONTAINERS — make `==` work for records, Options and lists when the parts already have Eq](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_42_0/m-eq-derive-containers.md)

## v0.41.0

- [Sprint Plan: M-EXECUTOR-POLICY-HARDENING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_41_0/m-executor-policy-hardening-sprint-plan.md)
- [M-EXECUTOR-POLICY-HARDENING: Make AILANG's Execution Policy an Enforced Boundary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_41_0/m-executor-policy-hardening.md)

## v0.40.1

- [M-AI-DECIDE-SYSTEM-ONE — shadow lane-router report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_40_1/m-ai-decide-system-one-shadow-report.md)
- [Sprint Plan: M-AI-DECIDE-SYSTEM-ONE (Phase 1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_40_1/m-ai-decide-system-one-sprint-plan.md)
- [M-AI-DECIDE-SYSTEM-ONE: Typed Decisions as an AILANG Primitive (TypeSafe Jev via OpenRouter)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_40_1/m-ai-decide-system-one.md)
- [M-PKG-BIN-ENTRYPOINTS: `[bin]` — install a CLI from an AILANG package](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_40_1/m-pkg-bin-entrypoints.md)

## v0.40.0

- [HANDOVER — auto-provisioning an agent inbox when a package appears on the registry](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_40_0/HANDOVER-package-agent-autoprovision.md)
- [Sprint Plan: M-PKG-QUALITY-LADDER — Sprint 1 "measure" (M1–M5)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_40_0/m-pkg-quality-ladder-sprint-plan.md)

## v0.39.3

- [Sprint Plan: M-DANEEL-AILANG-EXECUTOR](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_39_3/m-daneel-ailang-executor-sprint-plan.md)
- [M-DANEEL-AILANG-EXECUTOR — Daneel gets its own executor on the `ailang_only` lane](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_39_3/m-daneel-ailang-executor.md)

## v0.39.0

- [Sprint Plan: M-AGENT-AILANG-ONLY-EXECUTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_39_0/m-agent-ailang-only-execution-sprint-plan.md)
- [M-AGENT-AILANG-ONLY-EXECUTION — AILANG as the agent's only route to acting, fleet-wide](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_39_0/m-agent-ailang-only-execution.md)

## v0.38.7

- [M-PKG-MULTI-NAMESPACE-AUTH — Scoped registry keys (write-restricted, read-all)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_7/m-pkg-multi-namespace-auth.md)
- [Sprint Plan: M-V1-SIMPLIFY-S1 — Measure, fix, delete, and fence the core](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_7/m-v1-simplification-s1-sprint-plan.md)

## v0.38.6

- [Sprint Evaluation — m-debugcacheforms-flaky-on-macos-ci (round 1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-debugcacheforms-flaky-on-macos-ci-evaluation-r1.md)
- [Sprint Evaluation — m-debugcacheforms-flaky-on-macos-ci (round 2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-debugcacheforms-flaky-on-macos-ci-evaluation-r2.md)
- [Mutation-Audit Record — M-DEBUGCACHEFORMS-FLAKY-ON-MACOS-CI](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-debugcacheforms-flaky-on-macos-ci-mutation-audit.md)
- [Sprint Plan: M-DEBUGCACHEFORMS-FLAKY-ON-MACOS-CI — drain the capture pipe before closing its read end](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-debugcacheforms-flaky-on-macos-ci-sprint-plan.md)
- [M-DEBUGCACHEFORMS-FLAKY-ON-MACOS-CI — drain the capture pipe before closing its read end](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-debugcacheforms-flaky-on-macos-ci.md)
- [Sprint evaluation — v1_iter354_pin_age (m-pin-drift-blind-under-sha-pin)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-pin-drift-blind-under-sha-pin-evaluation-r1.md)
- [Sprint evaluation — ROUND 2 (delta review) — v1_iter354_pin_age](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-pin-drift-blind-under-sha-pin-evaluation-r2.md)
- [Mutation audit — M-PIN-DRIFT-BLIND-UNDER-SHA-PIN (sprint `v1_iter354_pin_age`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-pin-drift-blind-under-sha-pin-mutation-audit.md)
- [Sprint Plan: M-PIN-DRIFT-BLIND-UNDER-SHA-PIN — PIN_AGE, a stale deployment pin reports its distance from origin/dev](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-pin-drift-blind-under-sha-pin-sprint-plan.md)
- [M-PIN-DRIFT-BLIND-UNDER-SHA-PIN: PIN_AGE — a stale deployment pin reports its distance from origin/dev](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_6/m-pin-drift-blind-under-sha-pin.md)

## v0.38.0

- [Sprint Plan: M-PROCESS-SUBCMD — Subcommand Allowlists for the Process Effect](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_0/m-process-subcmd-allowlist-sprint-plan.md)
- [M-PROCESS-SUBCMD: Subcommand Allowlists for Process Effect](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_0/m-process-subcmd-allowlist.md)
- [M-RIG-LOCK-YIELD: Cooperative Yield Requests for `rig-lock.sh`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_38_0/m-rig-lock-yield.md)

## v0.37.3

- [Sprint Plan: M-DEBUG-SINK-STRUCTURED-LINES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_37_3/m-debug-sink-structured-lines-sprint-plan.md)
- [M-DEBUG-SINK-STRUCTURED-LINES: Structured Debug.log lines survive every host sink](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_37_3/m-debug-sink-structured-lines.md)

## v0.36.0

- [Sprint Plan — M-SMT-INTERP-SHOW](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_36_0/m-smt-interp-show-sprint-plan.md)
- [M-SMT-INTERP-SHOW: Type-directed `show` normalization — unblock Z3 verification of string-building functions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_36_0/m-smt-interp-show.md)
- [M-TRACE-TIER-NOT-ENFORCED: the tracing tier is resolved, printed, and then ignored](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_36_0/m-trace-tier-not-enforced.md)

## v0.35.4

- [M-STD-BASE64URL-ENCODE: close the base64url encode/decode asymmetry in std/bytes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_4/m-std-base64url-encode.md)

## v0.35.3

- [Sprint Plan — M-COORDINATOR-TEST-PARALLELISM (executor-ready)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-coordinator-test-parallelism-sprint-plan.md)
- [M-COORDINATOR-TEST-PARALLELISM: Attack the Four Timer-Bound Coordinator Tests by Injecting Their Timers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-coordinator-test-parallelism.md)
- [SPRINT PLAN — M-COORDINATOR-WINDOWS-PACKAGE-TIMEOUT-HEADROOM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-coordinator-windows-package-timeout-headroom-sprint-plan.md)
- [M-COORDINATOR-WINDOWS-PACKAGE-TIMEOUT-HEADROOM: A Derived `-timeout` Budget and a Per-Package Headroom Instrument](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-coordinator-windows-package-timeout-headroom.md)
- [Evaluation — M-DAEMON-TASK-EXEC-RUN-UNTESTED (v1 mission iteration 352, round 1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-daemon-task-exec-run-untested-evaluation-r1.md)
- [Mutation audit — M-DAEMON-TASK-EXEC-RUN-UNTESTED (V1 mission iteration 352)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-daemon-task-exec-run-untested-mutation-audit.md)
- [Sprint plan — M-DAEMON-TASK-EXEC-RUN-UNTESTED (V1 mission iteration 352)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-daemon-task-exec-run-untested-sprint-plan.md)
- [M-DAEMON-TASK-EXEC-RUN-UNTESTED — make `executeTask` executable under test](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-daemon-task-exec-run-untested.md)
- [M-DASHBOARD-DELETE-ANALYTICS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-dashboard-delete-analytics-sprint-plan.md)
- [Sprint Plan: M-EFFECT-PURE-ROW-OVERGENERALIZATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-effect-pure-row-overgeneralization-sprint-plan.md)
- [M-EFFECT-PURE-ROW-OVERGENERALIZATION — a `pure func` must not export an effect-polymorphic row](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-effect-pure-row-overgeneralization.md)
- [Sprint M-EVAL-STANDARD-MODE-INPUT-FILES-GAP: gate multi-file grading benchmarks out of standard mode](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-eval-standard-mode-input-files-gap-sprint-plan.md)
- [M-EVAL-STANDARD-MODE-INPUT-FILES-GAP: gate multi-file grading benchmarks out of standard mode](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_3/m-eval-standard-mode-input-files-gap.md)

## v0.35.2

- [Sprint Plan: M-CACHESRC-COGNITIVE-COMPLEXITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-cachesrc-cognitive-complexity-sprint-plan.md)
- [M-CACHESRC-COGNITIVE-COMPLEXITY — extract compile-cache orchestration and preserve its regression oracles](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-cachesrc-cognitive-complexity.md)
- [M-CODEX-QUOTA-OBSERVATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-codex-quota-observation.md)
- [Sprint Plan: M-COMPILE-CACHE-UNVERIFIED-ARTIFACTS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-compile-cache-unverified-artifacts-sprint-plan.md)
- [M-COMPILE-CACHE-UNVERIFIED-ARTIFACTS — bind executable cache artifacts to their authorizing key](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-compile-cache-unverified-artifacts.md)
- [M-DX27: GitHub Repository Search Fallback for `ailang docs search`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-dx27-docs-search-github-fallback.md)
- [M-GATE1-SHARED-CLONE-REF-DRIFT Sprint Plan — post-split recovery](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-gate1-shared-clone-ref-drift-sprint-plan.md)
- [M-GATE1-SHARED-CLONE-REF-DRIFT: A shared `.git` makes `origin/dev` a moving floor, so every gate that reads it must record what it read, when](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-gate1-shared-clone-ref-drift.md)
- [Sprint Plan — M-LAUNCHD-NOTIFY-SUBSHELL-OBSERVATION (V1 mission iteration 347)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-launchd-notify-subshell-observation-sprint-plan.md)
- [M-LAUNCHD-NOTIFY-SUBSHELL-OBSERVATION: Restore Notification Test Observability and Bound Production Notification Calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-launchd-notify-subshell-observation.md)
- [Sprint Plan: M-MISSION-LOOP-WORKBENCH — Phase 1](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-mission-loop-workbench-sprint-plan.md)
- [M-MISSION-ROLE-DISPATCH — First Runtime Slice](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-mission-role-dispatch-sprint-plan.md)
- [Sprint Plan: M-PI-EVALUATOR-SESSION-HANDSHAKE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-pi-evaluator-session-handshake-sprint-plan.md)
- [M-PI-EVALUATOR-SESSION-HANDSHAKE — satisfy the judge's local protocol before review](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_2/m-pi-evaluator-session-handshake.md)

## v0.35.1

- [Sprint Plan: m-autopush-gate-followups](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_1/m-autopush-gate-followups-sprint-plan.md)
- [Sprint plan: M-MOTOKO-SUITE-BOUND-DERIVATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_1/m-motoko-suite-bound-derivation-sprint-plan.md)
- [M-MOTOKO-SUITE-BOUND-DERIVATION: derive the suite's wall-clock and node-ceiling bounds from a stimulus measured in-test](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_1/m-motoko-suite-bound-derivation.md)

## v0.35.0

- [Sprint Plan: docs-2 — docs-sync diagnostic sweep and drift register](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/docs-2-sprint-plan.md)
- [Sprint Plan — M-COORDINATOR-EXECUTION-TRUST (M1a + M2 + M3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-coordinator-execution-trust-sprint-plan.md)
- [M-COORDINATOR-EXECUTION-TRUST: make "a job ran" mean "work was attempted, and we know the outcome"](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-coordinator-execution-trust.md)
- [Sprint Plan: M-DX-MICRORAG-CONTEXT — μRAG as a first-class pi extension](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-microrag-context-sprint-plan.md)
- [M-DX-MICRORAG-CONTEXT — μRAG as a first-class pi extension: retrieval-triggered context injection + search tool](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-microrag-context.md)
- [Sprint Plan: M-DX-PI-HARNESS — pi dev-harness extensions (Streams A+B)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-pi-harness-sprint-plan.md)
- [Sprint Plan: M-DX-PI-HARNESS-P2 — Distribution v2: ailang pi install](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-pi-harness-sprint-plan2.md)
- [M-DX-PI-HARNESS — pi as a first-class development harness for AILANG (two streams)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-pi-harness.md)
- [Sprint Plan: M-DX-QUALITY-MONITOR — empty/looping-output detection + bounded excerpts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-quality-monitor-sprint-plan.md)
- [M-DX-QUALITY-MONITOR — empty/looping-output detection with corrective steering + bounded tool-result excerpts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-quality-monitor.md)
- [Sprint Plan: M-DX-SESSION-GATE — mechanical session-protocol gate for pi](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-session-gate-sprint-plan.md)
- [M-DX-SESSION-PROTOCOL-GATE — mechanical enforcement of the session protocol for pi sessions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-dx-session-protocol-gate.md)
- [Sprint Plan: M-EVAL-ROLLING-ELO](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-eval-rolling-elo-sprint-plan.md)
- [M-EVAL-ROLLING-ELO: one anchored rating series across models and AILANG versions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-eval-rolling-elo.md)
- [M-EVAL-W8: harness errors must not be scored as capability failures](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-eval-w8-harness-errors-as-capability-failures.md)
- [Sprint Plan — M-FMT-PRINTER-LINE-WIDTH-LIMIT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-fmt-printer-line-width-limit-sprint-plan.md)
- [M-FMT-PRINTER-LINE-WIDTH-LIMIT: A Width Predicate for the Printer's Existing Multi-Line Layouts, Then the Second Corpus Reformat](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-fmt-printer-line-width-limit.md)
- [Sprint Plan — `m-fmt-unpinned-hunks` (iteration 288)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-fmt-unpinned-hunks-sprint-plan.md)
- [Sprint Plan: M-FS-RENAME — std/fs rename/move (atomic file publish)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-fs-rename-sprint-plan.md)
- [M-FS-RENAME — std/fs rename/move: atomic file publish for pure AILANG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-fs-rename.md)
- [Sprint Plan: M-LYCEUM-PROVIDER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-lyceum-provider-sprint-plan.md)
- [M-LYCEUM-PROVIDER: Lyceum as an EU-Hosted Third Route for Open-Weight Models](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-lyceum-provider.md)
- [Sprint Plan: M-MESSAGE-PLANE-FAIL-LOUD](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-message-plane-fail-loud-sprint-plan.md)
- [M-MESSAGE-PLANE-FAIL-LOUD: the remaining silent seams](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-message-plane-fail-loud.md)
- [Sprint Plan — M-MISSION-SLOT-HEARTBEAT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-mission-slot-heartbeat-sprint-plan.md)
- [M-MISSION-SLOT-HEARTBEAT: Per-Gate Heartbeat for Mission Slot Death Attribution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-mission-slot-heartbeat.md)
- [Sprint Plan: M-MODEL-REGISTRY-SINGLE-SOURCE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-model-registry-single-source-sprint-plan.md)
- [M-MODEL-REGISTRY-SINGLE-SOURCE: models.yml becomes the one place models are assigned](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-model-registry-single-source.md)
- [Sprint plan — M-MOTOKO-CONNECTION-PROBE-RUN-LANE-HARNESS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-motoko-connection-probe-run-lane-harness-sprint-plan.md)
- [M-MOTOKO-CONNECTION-PROBE-RUN-LANE-HARNESS: behavioral pin for production lane process-group kill](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-motoko-connection-probe-run-lane-harness.md)
- [Sprint Plan: M-MOTOKO-DISCOVERY-ARM-DISCRIMINATING-REFUSAL](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-motoko-discovery-arm-discriminating-refusal-sprint-plan.md)
- [M-MOTOKO-DISCOVERY-ARM-DISCRIMINATING-REFUSAL: make the real wall-clock discovery refusal observable and reachable](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-motoko-discovery-arm-discriminating-refusal.md)
- [Sprint Plan: M-MOTOKO-STUB-REFUSAL-ARM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-motoko-stub-refusal-arm-sprint-plan.md)
- [M-MOTOKO-STUB-REFUSAL-ARM: pin the `(test stub)` refusal message behaviourally, symmetric with the other two branches](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-motoko-stub-refusal-arm.md)
- [Sprint Plan: M-PI-HARNESS-UPGRADE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-pi-harness-upgrade-sprint-plan.md)
- [M-PI-HARNESS-UPGRADE — move the fleet off abandoned pi 0.73.1, and make the boundary visible in the data](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-pi-harness-upgrade.md)
- [Sprint Plan: M-PIPELINE-RECONCILIATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-pipeline-reconciliation-sprint-plan.md)
- [M-PIPELINE-RECONCILIATION: one pipeline definition, two execution lanes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-pipeline-reconciliation.md)
- [Sprint Plan — M-PROMPT-FREEZE-MIRROR-ALL-VERSIONS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-prompt-freeze-mirror-all-versions-sprint-plan.md)
- [M-PROMPT-FREEZE-MIRROR-ALL-VERSIONS: `prompt freeze --check` must refuse divergence, deletion and unenforceable hashes for ALL registry entries, not only frozen ones](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-prompt-freeze-mirror-all-versions.md)
- [Sprint Plan — M-PROMPT-VERSION-FREEZE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-prompt-version-freeze-on-first-bank-sprint-plan.md)
- [M-PROMPT-VERSION-FREEZE-ON-FIRST-BANK: Freeze a prompt version's bytes at first banked use](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-prompt-version-freeze-on-first-bank.md)
- [Sprint Plan — M-SPAWN-PIN-ENFORCEMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-spawn-pin-enforcement-sprint-plan.md)
- [M-SPAWN-PIN-ENFORCEMENT — Deterministic role-spawn path enforcement for mission-control](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-spawn-pin-enforcement.md)
- [m unified release model](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_35_0/m-unified-release-model.md)

## v0.34.0

- [LC-1 `m-list-repr-spike` — M6 report: full matrix, kill-criterion arithmetic, and the programme verdict](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_34_0/m-list-repr-spike-M6-report.md)
- [Sprint plan — M-LIST-REPR-SPIKE (LC-1: list-representation benchmark spike)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_34_0/m-list-repr-spike-sprint-plan.md)
- [M-LIST-REPR-SPIKE: LC-1 — List-Representation Benchmark Spike (Go/No-Go Gate for Cons Cells)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_34_0/m-list-repr-spike.md)
- [M-OLLAMA-CLOUD-PROVIDER: Ollama Cloud as a Second Route for Open-Weight Models](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_34_0/m-ollama-cloud-provider.md)

## v0.33.4

- [Sprint Plan: Persistent Browser Auth Profiles](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_4/m-browser-auth-profiles-sprint-plan.md)
- [M-BROWSER-AUTH-PROFILES — persistent authenticated identity without password exposure](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_4/m-browser-auth-profiles.md)
- [Sprint Plan: M-STDLIB-FREEZE-GATE — Retire the Rotted Freeze Duplicate, Alias the Accepted Name to the Live Gate](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_4/m-stdlib-freeze-gate-path-mismatch-sprint-plan.md)
- [M-STDLIB-FREEZE-GATE-PATH-MISMATCH: Retire the Rotted Freeze Duplicate, Alias the Accepted Name to the Live Gate](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_4/m-stdlib-freeze-gate-path-mismatch.md)

## v0.33.3

- [Sprint Plan: Remote Browser Session Providers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_3/m-remote-browser-session-providers-sprint-plan.md)
- [M-REMOTE-BROWSER-SESSION-PROVIDERS — provider-neutral browser sessions for local and cloud agents](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_3/m-remote-browser-session-providers.md)

## v0.33.2

- [HANDOVER — M-MISSION-LOOP-UNIFIED-TELEMETRY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/HANDOVER-mission-loop-unified-telemetry.md)
- [Sprint Plan — M-ARRAY-SHOW-DIVERGES-RUN-VS-COMPILE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/m-array-show-diverges-run-vs-compile-sprint-plan.md)
- [M-ARRAY-SHOW-DIVERGES-RUN-VS-COMPILE: `show` on arrays prints `#[…]` interpreted, `[…]` compiled](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/m-array-show-diverges-run-vs-compile.md)
- [Sprint Plan: M-MISSION-LOOP-UNIFIED-TELEMETRY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/m-mission-loop-unified-telemetry-sprint-plan.md)
- [M-MISSION-LOOP-UNIFIED-TELEMETRY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/m-mission-loop-unified-telemetry.md)
- [Sprint Plan — M-SERVEAPI-PROTOCOL-ONLY (#764)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/m-serveapi-protocol-only-module-sprint-plan.md)
- [M-SERVEAPI-PROTOCOL-ONLY: a protocol package with a stdlib-only closure (#764)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/m-serveapi-protocol-only-module.md)
- [Sprint Plan: M-TELEMETRY-REMOTE-READ-FASTFOLLOW](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_2/m-telemetry-remote-read-fastfollow-sprint-plan.md)

## v0.33.1

- [Sprint Plan: M-BYTECODE-PATTERN-ARITY-FIX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-bytecode-pattern-arity-fix-sprint-plan.md)
- [M-BYTECODE-PATTERN-ARITY-FIX — fixed-length list patterns match longer lists under `--bytecode` (silent wrong result)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-bytecode-pattern-arity-fix.md)
- [Sprint Plan: M-CI-FLAKE-SYSTEMIC-FIX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-ci-flake-systemic-fix-sprint-plan.md)
- [M-CI-FLAKE-SYSTEMIC-FIX: One Gating Convention, Bounded Waits, a Default-Deny Egress Boundary, and a Known-Offender Lint for the Go Test Suite](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-ci-flake-systemic-fix.md)
- [Sprint Plan — `m-named-test-assert-lowering` (make `test "…" { assert … }` execute)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-named-test-assert-lowering-sprint-plan.md)
- [Sprint Plan — M-OLLAMA-V1-STREAMING-IDLE-TIMEOUT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-ollama-v1-streaming-idle-timeout-sprint-plan.md)
- [M-OLLAMA-V1-STREAMING-IDLE-TIMEOUT: Stream the ollama /v1 tool-calling path with a read-level idle timeout](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-ollama-v1-streaming-idle-timeout.md)
- [Sprint Plan: M-OPENROUTER-BROADCAST-INGEST](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-openrouter-broadcast-ingest-sprint-plan.md)
- [M-OPENROUTER-BROADCAST-INGEST](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-openrouter-broadcast-ingest.md)
- [M-PARSER-RESERVED-KEYWORD-DIAGNOSTICS: catch `as`-as-identifier before it cascades](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_33_1/m-parser-reserved-keyword-diagnostics.md)

## v0.32.0

- [Sprint Plan: M-EVAL-STANDARD-CONFIDENCE-GATING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-eval-standard-confidence-gating-sprint-plan.md)
- [M-EVAL-STANDARD-CONFIDENCE-GATING: ELO Confidence Gating for the Cloud Standard Release Baseline](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-eval-standard-confidence-gating.md)
- [M-FMT-DIALECT-ALIGNMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-fmt-dialect-alignment.md)
- [Sprint Plan: M-NIGHTLY-SUSTAINED-FAILURE-LABEL](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-nightly-sustained-failure-label-sprint-plan.md)
- [Sprint Plan: M-NIGHTLY-UNMEASURED-CATEGORY-GATE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-nightly-unmeasured-category-gate-sprint-plan.md)
- [PRE-READ: m-recorded-stream-api (ailang#546) — attended evaluation of the offered implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-recorded-stream-api-preread.md)
- [Sprint Plan — M-RECORDED-STREAM-API (sprint 1 of 2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-recorded-stream-api-sprint-plan.md)
- [M-RECORDED-STREAM-API — Productionize the offered recorded `std/ai` stream](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-recorded-stream-api.md)
- [Sprint Plan — `m-strip-decl-aware` (declaration-aware source stripping in `internal/testing`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_32_0/m-strip-contract-awareness-sprint-plan.md)

## v0.31.0

- [Sprint Plan — M-AI-REASONING-EFFORT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-ai-reasoning-effort-sprint-plan.md)
- [M-AI-REASONING-EFFORT — Cross-Provider Request-Side Reasoning Control](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-ai-reasoning-effort.md)
- [Sprint Plan: M-ANTHROPIC-CACHE-HIT-RATE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-anthropic-cache-hit-rate-sprint-plan.md)
- [M-ANTHROPIC-CACHE-HIT-RATE: Close the prompt-cache gap on the `Generate` path](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-anthropic-cache-hit-rate.md)
- [Sprint Plan: M-EFFECT-ROW-SHOW-INTERP (#386)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-effect-row-show-interp-sprint-plan.md)
- [M-EFFECT-ROW-SHOW-INTERP: Preserve Effect Rows Across Pure Nested Calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-effect-row-show-interp.md)
- [M-EVAL-FMT-WEAKMODEL-AB — M3 Analysis Results](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-fmt-weakmodel-ab-M3-results.md)
- [M-EVAL-FMT-WEAKMODEL-AB — M4 Verdict (final)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-fmt-weakmodel-ab-M4-verdict.md)
- [M-EVAL-FMT-WEAKMODEL-AB — M5 (hard-set re-run) preregistration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-fmt-weakmodel-ab-M5-hardset-prereg.md)
- [M-EVAL-FMT-WEAKMODEL-AB — M5 (hard-set re-run) results](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-fmt-weakmodel-ab-M5-hardset-results.md)
- [PREREGISTRATION — M-EVAL-FMT-WEAKMODEL-AB](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-fmt-weakmodel-ab-prereg.md)
- [Sprint Plan: M-EVAL-FMT-WEAKMODEL-AB](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-fmt-weakmodel-ab-sprint-plan.md)
- [M-EVAL-FMT-WEAKMODEL-AB: measure whether the fmt hook helps a weak model author correct AILANG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-fmt-weakmodel-ab.md)
- [Sprint Plan: M-EVAL-MEASUREMENT-CONTRACT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-measurement-contract-sprint-plan.md)
- [M-EVAL-MEASUREMENT-CONTRACT: Distinguish "Measured Badly" from "Failed to Measure"](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-measurement-contract.md)
- [M-EVAL-TOKEN-HEADROOM: Equal Headroom, Visible Truncation, Labelled Thinking State](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-eval-token-headroom.md)
- [Sprint Plan: M-MCP-EXACT-TOOL-SURFACE — Lane A](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-mcp-exact-tool-surface-lane-a-sprint-plan.md)
- [Sprint Plan: M-NIGHTLY-RUN-VALIDITY-GATE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-nightly-run-validity-gate-sprint-plan.md)
- [Sprint Plan — M-PROPERTY-GENERATOR-COVERAGE **Lane A only**](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-property-generator-coverage-lane-a-sprint-plan.md)
- [Sprint Plan — M-PROPERTY-GENERATOR-COVERAGE **Lane B1 only**](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-property-generator-coverage-lane-b1-sprint-plan.md)
- [M-PROPERTY-GENERATOR-COVERAGE: Vacuous-Pass Honesty + Structural Generator Derivation for Contract Property Tests](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-property-generator-coverage.md)
- [Sprint Plan: M-PROPERTY-TEST-TRUST (#547 + #535)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-property-seed-determinism-sprint-plan.md)
- [M-PROPERTY-TEST-TRUST: Deterministic and Sound Contract Verdicts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-property-seed-determinism.md)
- [Sprint Plan: M-Z3-ADT-RECORD-SORT — Declaration Closure Through Records + Honest `ai-check` Exit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-z3-adt-record-sort-sprint-plan.md)
- [M-Z3-ADT-RECORD-SORT: Declare Reachable ADTs Through Records and Make `ai-check` Honest](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-z3-adt-record-sort.md)
- [Sprint Plan: M-Z3-HARD-TIMEOUT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_31_0/m-z3-hard-timeout-sprint-plan.md)

## v0.30.0

- [Sprint Plan: M-AILANG-FMT-ADOPTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt-adoption-sprint-plan.md)
- [M-AILANG-FMT-ADOPTION: `ailang fmt` Adoption — Discoverability + Opt-in Harness Hooks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt-adoption.md)
- [Sprint Plan — M-AILANG-FMT-INLINE-INTERIOR](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt-inline-interior-sprint-plan.md)
- [M-AILANG-FMT-INLINE-INTERIOR: Stable Multi-Line Let-Chain Comment Boundaries](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt-inline-interior.md)
- [Sprint Plan: M-AILANG-FMT-PHASE2 — Lossless Comment Preservation for `ailang fmt`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt-phase2-sprint-plan.md)
- [M-AILANG-FMT-PHASE2: Phase 2 — Lossless Comment Preservation for `ailang fmt`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt-phase2.md)
- [M-AILANG-FMT: `ailang fmt` — Canonical AILANG Source Formatter](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-ailang-fmt.md)
- [Sprint Plan: M-ARCH-BOUNDARIES (Phases 1–3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-arch-boundaries-sprint-plan.md)
- [M-ARCH-BOUNDARIES: Formalize Dashboard/Core Separation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-arch-boundaries.md)
- [Arity-Style Diagnostic (m-arity-style-diagnostic)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-arity-style-diagnostic.md)
- [Sprint Plan: M-DOCS-GATE-NOT-REQUIRED](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-docs-gate-not-required-sprint-plan.md)
- [M-DX-AI-DISCOVERY — Sprint Plan (Executor Handoff)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-ai-discovery-sprint-plan.md)
- [M-DX-AI-DISCOVERY: One-Shot Stdlib Discovery for AI Agents (RE-SCOPED)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-ai-discovery.md)
- [M-DX-EXAMPLES-COVERAGE: Close the Examples Gap — Coverage, a Real CI Gate, and a Working `--examples` Flag](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-examples-coverage.md)
- [M-DX-EXPECTED-FAIL-FIXES: Fix Remaining Expected-Fail Examples](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-expected-fail-fixes.md)
- [M-DX-JSON-BOOL: JSON Boolean Coercion and Firestore Encoding Consistency](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-json-bool-coercion.md)
- [M-DX-RECORD-CONS: Record Literal + :: Cons Pattern Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-record-cons-pattern.md)
- [Sprint Plan: M-DX-SPLIT-ARG — Compile-Time Warning for Reversed `split` Arguments](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-split-argument-warning-sprint-plan.md)
- [M-DX-SPLIT-ARG: Compile-Time Warning for Reversed `split` Arguments](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-split-argument-warning.md)
- [M-DX-TAPP-TRECORD: Type Inference Bug with Nested [[RecordType]]](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-dx-tapp-trecord-unification.md)
- [M-EFFECT-MODE-VALIDATION: Enforce the Closed Mode Set for Parameterised Effects](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-effect-mode-validation.md)
- [Sprint Plan: M-EFFECT-REPLAY-CONTRACTS (Rand pilot)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-effect-replay-contracts-sprint-plan.md)
- [M-EFFECT-REPLAY-CONTRACTS: Replay Contract Registry + Mode-Aware Runtime Dispatch (Rand pilot)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-effect-replay-contracts.md)
- [Sprint Plan: M-EFFECT-REPLAY-SUBSUMPTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-effect-replay-subsumption-sprint-plan.md)
- [M-EFFECT-REPLAY-SUBSUMPTION: Validate-Path Effect-Mode Subsumption](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-effect-replay-subsumption.md)
- [M-EVAL-ELO-PRIORITY-ROTATION: ELO-Driven Benchmark Prioritization for the OS Rotation Filler](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-eval-elo-priority-rotation.md)
- [M-EVAL-LOCAL-CLOUD-UNIFY: local models in the same tables + rolling trends as cloud](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-eval-local-cloud-unify.md)
- [Sprint Plan — M-FMT-PROPERTIES-PRINTER-ROUNDTRIP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-fmt-properties-printer-roundtrip-sprint-plan.md)
- [m-fmt-properties-printer-roundtrip — Contract-Clause Printer Round-Trip Fix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-fmt-properties-printer-roundtrip.md)
- [M-GEMINI-EVALUATOR-DIFF-BRIDGE: inject a sprint diff bundle into a sandboxed gemini evaluator](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-gemini-evaluator-diff-bridge.md)
- [M-GEMINI-EXEC-PROJECT-PLUMBING: Thread GCP Project/Location Env into `ailang exec` Task Construction](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-gemini-exec-project-plumbing.md)
- [M-GEMINI-REPO-MOUNT Phase 2 — Sprint Plan (Clone-over-egress capability)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-gemini-repo-mount-sprint-plan.md)
- [M-GEMINI-REPO-MOUNT — Managed Agents repository and inline-source mounts](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-gemini-repo-mount.md)
- [Sprint Plan: M-LAMBDA-OPEN-RECORD-PATTERN](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-lambda-open-record-pattern-sprint-plan.md)
- [M-LAMBDA-OPEN-RECORD-PATTERN — Lambda + `{field, ...}` pattern doesn't propagate row polymorphism](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-lambda-open-record-pattern.md)
- [Sprint Plan — M-MATCH-XCHECK-ERROR-QUALITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-match-xcheck-error-quality-sprint-plan.md)
- [M-MATCH-XCHECK-ERROR-QUALITY — `MatchForeignConstructorError` shows empty constructor list for non-imported ADTs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-match-xcheck-error-quality.md)
- [M-MISSION-ADAPTIVE-MULTIPROVIDER-ROUTING: the heterogeneous model fleet — quota-aware selection, design quorums, cross-provider executors, local-GPU lane](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-adaptive-multiprovider-routing.md)
- [Sprint Plan — M-MISSION-AGENTIC-ROUTING (remaining slice: M1b · M2 · M3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-agentic-provider-routing-sprint-plan.md)
- [M-MISSION-AGENTIC-PROVIDER-ROUTING: enforce per-role AGENTIC cross-provider routing + right-size the roles](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-agentic-provider-routing.md)
- [Sprint Plan — M-MISSION-COST-CHAINS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-cost-chains-sprint-plan.md)
- [M-MISSION-COST-CHAINS: make `ailang chains` the mission's cost tracker — fix $0 attribution + ingest loop activity](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-cost-chains.md)
- [Sprint Plan — M-MISSION-FLEET-AB (Phases A+B of m-mission-adaptive-multiprovider-routing)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-fleet-ab-sprint-plan.md)
- [M-MISSION-PORTABILITY: extract the mission loop into a portable template — bootstrap kit for the Ailang World mission](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-portability.md)
- [M-MISSION-QUORUM-AGENTIC-VERIFY: quorum reviewers that VERIFY and HONE (agentic, repo-armed), not just reason](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-mission-quorum-agentic-verify.md)
- [Sprint Plan — M-MODLESS-FAIL-LOUD (MOD014)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-module-less-run-fail-loud-sprint-plan.md)
- [M-MODULE-LESS-RUN-FAIL-LOUD: `ailang run`/`check` must not silently succeed on a module-less file](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-module-less-run-fail-loud.md)
- [Sprint Plan: M-MODULE-LET-FUNC-RESOLUTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-module-let-func-resolution-sprint-plan.md)
- [M-MODULE-LET-FUNC-RESOLUTION: Module-level lets cannot reference module funcs (false "undefined variable"; hint cites closed #327)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-module-let-func-resolution.md)
- [Sprint Plan — M-PRELUDE-OPTION-RESULT (mission iter 27)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-prelude-option-result-sprint-plan.md)
- [M-PRELUDE-OPTION-RESULT: Add Option/Result to the prelude (structural AI-DX fix)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-prelude-option-result.md)
- [Sprint Plan: M-PROMPT-FOOTGUNS — Prompt-Teaching Footguns → Compiler Diagnostics](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-prompt-footguns-sprint-plan.md)
- [M-PROMPT-FOOTGUNS-TO-DIAGNOSTICS: Route Prompt-Teaching Footguns to Compiler Diagnostics](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-prompt-footguns-to-diagnostics.md)
- [Sprint Plan: M-PUBLIC-FEEDBACK-DELIVERY-AUDIT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-public-feedback-delivery-audit-sprint-plan.md)
- [M-PUBLIC-FEEDBACK-DELIVERY-AUDIT: external feedback isn't reaching Discord (or the inbox)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-public-feedback-delivery-audit.md)
- [M-SERVEAPI-RAW-HANDLER-MCP: `@nomcp` exclusion + opt-in `@raw` handlers over MCP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-serveapi-raw-handler-mcp.md)
- [Sprint Plan: M-SMT-CALLEE-SORT-GATE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-smt-callee-sort-gate-sprint-plan.md)
- [M-SMT-CALLEE-SORT-GATE: Reject Unencodable Callee Signature Sorts (No Z3 Crash)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-smt-callee-sort-gate.md)
- [M-STD-AI-VISION-INPUT — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-std-ai-vision-input-sprint-plan.md)
- [M-STD-AI-VISION-INPUT — Image (vision) input on std/ai Message](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-std-ai-vision-input.md)
- [Sprint Plan: M-STD-YAML — `std/yaml` YAML→JSON Bridge](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-std-yaml-sprint-plan.md)
- [M-STD-YAML: `std/yaml` — YAML Ingestion via JSON Bridge](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-std-yaml.md)
- [Sprint Plan — m-stdlib-regex (Linear-Time RE2 Regex Builtin)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-stdlib-regex-sprint-plan.md)
- [m-stdlib-regex — Linear-Time (RE2) Regex Builtin](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-stdlib-regex.md)
- [m-stdlib-url-parse — RFC-3986 URL Parsing via Go net/url](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-stdlib-url-parse.md)
- [Sprint Plan: M-SYNTAX-AI-FORGIVING — Forgiving statement-separator syntax](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-syntax-ai-forgiving-sprint-plan.md)
- [M-SYNTAX-AI-FORGIVING: Forgiving statement syntax — accept the AI's newline-separator prior](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-syntax-ai-forgiving.md)
- [Sprint Plan: M-XMOD-ALIAS-POLY — Parameterized Type-Alias Substitution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-xmod-alias-poly-sprint-plan.md)
- [m xmod alias poly](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/m-xmod-alias-poly.md)
- [Sprint Plan: M-EFFECT-MODE-VALIDATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_30_0/sprint-m-effect-mode-validation.md)

## v0.29.0

- [Ghost reconciliation — 2026-07-12 (v1.0 backlog triage)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/GHOSTS-RECONCILED-2026-07-12.md)
- [M-BUDGET-SCOPING-BUG — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-budget-scoping-bug-sprint-plan.md)
- [m budget scoping bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-budget-scoping-bug.md)
- [M-CLOUD-OBSERVATORY: Observatory Firestore Backend for Cloud Run](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-cloud-observatory.md)
- [Sprint Plan: M-DEONTIC-PKG — sunholo/deontic extension package](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-contracts-as-code-sprint-plan.md)
- [M-COORDINATOR-INBOX-WILDCARDS: glob-based inbox routing in the agent registry](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-coordinator-inbox-wildcards.md)
- [M-DASHBOARD-PUBSUB-EVENTS: Dashboard Pub/Sub Event Subscriber](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-dashboard-pubsub-events.md)
- [M-DIAGNOSTIC-COVERAGE: The footgun coverage table — error-time teaching with CI-enforced fix-carrying diagnostics (R1.1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-diagnostic-coverage.md)
- [M-EFFECT-ROW-POLY-PARAMS — Effect-row polymorphism on higher-order arguments](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-effect-row-poly-params.md)
- [Sprint Plan: M-EVAL-BOUNDED-PIPELINE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-eval-bounded-pipeline-sprint-plan.md)
- [M-EVAL-BOUNDED-PIPELINE: Fused Bounded Combinators + Memory Ceiling](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-eval-bounded-pipeline.md)
- [M-EVAL-FRONTIER-TIER — Saturation Demotion Audit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-eval-frontier-tier-demotion-audit.md)
- [M-EVAL-FRONTIER-TIER: A harder benchmark tier + curation to de-saturate the suite](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-eval-frontier-tier.md)
- [M-EVAL-LOCAL-OLLAMA — Optimize eval-suite for local Ollama models](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-eval-local-ollama.md)
- [M-EVAL-REGRESSION-DETECTOR-CONTRACT: Specify trial grouping, flaky-vs-persistent classification, and infra-noise policy](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-eval-regression-detector-contract.md)
- [M-EVAL-RIG-RELIABILITY — post-mortem + remediation plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-eval-rig-reliability.md)
- [M-FEEDBACK-GATE-CLOUD-ADAPTER: Firestore stores + classifier wiring for the feedback gate](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-feedback-gate-cloud-adapter.md)
- [M-FEEDBACK-TRIAGE-GATE: Cost & abuse gate for the public feedback → agent pipeline](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-feedback-triage-gate.md)
- [Sprint Plan: M-FILE-HANDLING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-file-handling-improvements-sprint-plan.md)
- [M-FILE-HANDLING: fileData/fileUri Support & serve-api POST Param Fix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-file-handling-improvements.md)
- [Improve Module Loading Error Messages for Standalone/Scratch Files](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-module-error-messages.md)
- [M-NAMED-TEST-BLOCKS: Execute `test "name" { ... }` blocks — and stop reporting skipped suites as passing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-named-test-blocks.md)
- [Sprint Plan: M-PKG-FEEDBACK-LOOP (Test + activate per-package feedback + macOS notifier)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-pkg-feedback-loop-sprint-plan.md)
- [M-PKG-FEEDBACK-LOOP: Validate the per-package feedback loop end-to-end](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-pkg-feedback-loop.md)
- [M-RECORD-UPDATE-LOCAL-RESOLUTION: Local functions in record-update fields resolve as "undefined variable" (#327)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-record-update-local-resolution.md)
- [Sprint Plan: M-RIG-RELIABILITY — make the rig catch breaks + measure docx](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-rig-reliability-sprint-plan.md)
- [M-TYPEENV-SUB: TypeEnv Substitution Gap — ADT Return Types Lost in Cross-Module Exports](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-typeenv-sub-fix.md)
- [Sprint Plan: M-TYPEENV-SUB — TypeEnv Substitution Gap (ADT return types lost in exports)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-typeenv-sub-sprint-plan.md)
- [Sprint Plan: M-V1-STABILITY-PROMISE — The 1.x Stable-Surface Promise](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-v1-stability-promise-sprint-plan.md)
- [M-V1-STABILITY-PROMISE: The 1.x Stable-Surface Promise](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-v1-stability-promise.md)
- [m verify stdlib stale path](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-verify-stdlib-stale-path.md)
- [M-WASM-TYPECHECK-LIMITS — depth-budget guard + clear error for WASM type-checker overflow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/m-wasm-typecheck-limits.md)
- [Sprint Plan: M-FEEDBACK-GATE-CLOUD-ADAPTER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/sprint-m-feedback-gate-cloud-adapter.md)
- [Sprint Plan: M-FEEDBACK-TRIAGE-GATE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_29_0/sprint-m-feedback-triage-gate.md)

## v0.28.1

- [Sprint Plan: M-XMOD-ALIAS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_28_1/m-cross-module-type-alias-sprint-plan.md)
- [m cross module type alias](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_28_1/m-cross-module-type-alias.md)
- [m parser alias targets](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_28_1/m-parser-alias-targets.md)
- [m xmod alias chain](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_28_1/m-xmod-alias-chain.md)

## v0.28.0

- [m deriving eq runtime and exit code](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_28_0/m-deriving-eq-runtime-and-exit-code.md)
- [m length collision dx](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_28_0/m-length-collision-dx.md)

## v0.27.0

- [AILANG v0.26.1 — Programmatic Gap Analysis](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_27_0/ailang-felix-gap-analysis-1.md)
- [m onboarding ergonomics](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_27_0/m-onboarding-ergonomics.md)
- [Sprint Plan: M-SNAKE-FEEDBACK — Terminal I/O + Onboarding fixes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_27_0/m-snake-feedback-sprint-plan.md)
- [m terminal io](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_27_0/m-terminal-io.md)

## v0.26.1

- [M-AGENT-ERGONOMICS: One-Cycle Self-Correction for AILANG Agents](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_1/m-agent-ergonomics.md)
- [M-AGENT-STUCK-FIXES: deterministic fixes for the errors that loop the agent](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_1/m-agent-stuck-fixes.md)
- [M-EVAL-REIMPLEMENT-BENCH: Multi-file Reimplement Tasks as Tracked Benchmarks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_1/m-eval-reimplement-bench.md)
- [M-EVAL-RELIABLE-GRADING: Grade the Model's Actual Workspace, Not an Isolated File](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_1/m-eval-reliable-grading.md)
- [M-EVAL-VERSION-BANKING: per-release eval banking so the loop can see its own progress](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_1/m-eval-version-banking.md)

## v0.26.0

- [Sprint Plan: M-EMBED-TASK-PREFIX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-embed-task-prefix-sprint-plan.md)
- [M-EMBED-TASK-PREFIX: Model- and Role-Aware Embedding Task Prefixes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-embed-task-prefix.md)
- [Sprint Plan — M-EVAL-BENCHMARK-UI-CONSOLIDATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-benchmark-ui-consolidation-sprint-plan.md)
- [M-EVAL-BENCHMARK-UI-CONSOLIDATION: A coherent benchmark/dashboard information architecture](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-benchmark-ui-consolidation.md)
- [M-EVAL-DASHBOARD-REDESIGN: Surface ELO ratings, difficulty bands, and regraded scores on the website](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-dashboard-redesign.md)
- [Sprint Plan — M-EVAL-ELO-PERSIST (M-EVAL-RATING-EFFICIENCY part 2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-elo-persist-sprint-plan.md)
- [M-EVAL-OS-CONTINUOUS-ROTATION: Background, incremental OS cross-language/harness evals between releases](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-os-continuous-rotation.md)
- [M-EVAL-OS-LONGITUDINAL Phases 2–5 — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-os-longitudinal-phases-2-5-sprint-plan.md)
- [M-EVAL-OS-LONGITUDINAL: Per-Release Local-Model Eval Trend](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-os-longitudinal.md)
- [M-EVAL-OUTPUT-NORMALIZE: Boolean-case + numeric-format grading parity (sibling of M-EVAL-JSON-COMPARE)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-output-normalization.md)
- [M-EVAL-RATING-EFFICIENCY: ELO-Style Benchmark Difficulty + Targeted Reruns + Tier Saturation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-eval-rating-efficiency.md)
- [M-MOTOKO-AGENT-SYSTEM-PROMPT — give motoko a lean agentic system prompt](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-motoko-agent-system-prompt.md)
- [M-OLLAMA-PER-MODEL-MAX-TOKENS — flow the registry's declared max_output_tokens to motoko](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-ollama-per-model-max-tokens.md)
- [M-OLLAMA-TEMPERATURE-KNOB: Configurable Temperature on the Agentic Ollama Path](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-ollama-temperature-knob.md)
- [M-SECRET-EFFECT: Gated `Secret` Effect with 1Password-Backed Remote Human Approval](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-secret-effect-remote-approval.md)
- [M-SECRET-EFFECT — Sprint Plan (Phase 1 + 2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-secret-effect-sprint-plan.md)
- [M-SECRET-REMOTE-APPROVAL-WIRING — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-secret-remote-approval-wiring-sprint-plan.md)
- [M-SECRET-REMOTE-APPROVAL-WIRING: Make Push-to-Phone Secret Approval Operational](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-secret-remote-approval-wiring.md)
- [M-THREE-CAMPS Re-run — Fair Cross-Language Benchmark on the Local Rig](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-three-camps-rerun-local-rig.md)
- [M-WEBSITE-ANTIGRAVITY-DOCS-SYNC: Retire Gemini CLI from the Website, Document Managed Agents (Antigravity)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_26_0/m-website-antigravity-docs-sync.md)

## v0.25.1

- [Sprint Plan: M-IFACE-COMPACT-ADT-FIELDS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_1/m-iface-compact-adt-fields-sprint-plan.md)
- [M-IFACE-COMPACT-ADT-FIELDS: Compact Interface Carries ADT Constructor Fields](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_1/m-iface-compact-adt-fields.md)

## v0.25.0

- [M-AILANG-ERROR-QUALITY: Error Messages as the Lever for Small-Model Success](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-ailang-error-quality-for-llm-iteration.md)
- [M-BUG-LETREC-SINGLE-CALL: Letrec with Single Recursive Call Fails](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-bug-letrec-single-call.md)
- [M-MOTOKO-FAILURE-MODE-OBSERVABILITY — segment agent failures by mode (disengage vs grind-wrong)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-motoko-failure-mode-observability.md)
- [M-MOTOKO-OBS-TOOLCALLS: Surface `agent_tool_calls` in Eval Result JSON](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-motoko-obs-toolcalls.md)
- [M-MOTOKO-OBS-TRANSCRIPT: Retain Motoko Tool-Call Transcript](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-motoko-obs-transcript.md)
- [M-MOTOKO-OLLAMA-LOOP-CONVERGENCE: Make the Motoko Agent Loop Terminate Against Local Ollama](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-motoko-ollama-loop-convergence.md)
- [M-OLLAMA-V1-TOOLCALLING: Route Ollama Tool-Calling via OpenAI-Compat /v1](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-ollama-v1-toolcalling.md)
- [M-RIG-LOCK-ENFORCE: Enforce the Rig Lock in `ailang eval-suite`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-rig-lock-enforce.md)
- [Sprint Plan: M-TYPE-LIST-ELEMENT-SOUNDNESS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-type-list-element-soundness-sprint-plan.md)
- [M-TYPE-LIST-ELEMENT-SOUNDNESS: List-Literal Element Types Escape the Type Checker](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_25_0/m-type-list-element-soundness.md)

## v0.24.1

- [m release gate](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_24_1/m-release-gate.md)

## v0.24.0

- [M-EVAL-NETWORK-MOCK-FIXTURE: Deterministic local HTTP mock for network benchmarks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_24_0/m-eval-network-mock-fixture.md)
- [M-EVAL-PROMPT-DELIVERY: How to Deliver the Teaching Prompt to Local-Model Agents](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_24_0/m-eval-prompt-delivery.md)
- [M-LETREC-BLOCK-SCOPE — Block-form `letrec` dropped its binding](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_24_0/m-letrec-block-scope.md)
- [M-MOTOKO-LOCAL-OLLAMA: Motoko Agent Loop Against Local Ollama on the Eval Rig](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_24_0/m-motoko-local-ollama.md)
- [M-STDLIB-XML-LENIENT — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_24_0/m-stdlib-xml-lenient-sprint-plan.md)
- [m stdlib xml lenient](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_24_0/m-stdlib-xml-lenient.md)

## v0.23.x

- [Weekend Iteration Report — Iter 6 N=3 Variance Addendum (2026-05-24)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_x/weekend-iteration-report-2026-05-23-addendum.md)
- [Weekend Autonomous Iteration Report — 2026-05-23 / 24](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_x/weekend-iteration-report-2026-05-23.md)

## v0.23.0

- [M-AI-CALL-JSON-SIMPLE-RESULT: Result-returning variant of callJsonSimple](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-ai-call-json-simple-result.md)
- [Sprint Plan: M-COORD-TAG-ROUTING-LASTMILE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-coord-tag-routing-lastmile-sprint-plan.md)
- [M-COORD-TAG-ROUTING-LASTMILE: Close the last-mile gaps preventing tag-routed dispatch](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-coord-tag-routing-lastmile.md)
- [Sprint Plan: M-DOCPARSE-RESILIENCE-FIXES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-docparse-resilience-fixes-sprint-plan.md)
- [M-MCP-UNIT-PARAM-BINDING: Reject omitted MCP tool params instead of binding Unit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-mcp-unit-param-binding.md)
- [M-MSG-AUTO-TRIAGE-PIPELINE: Autonomous Inbound Triage + Central Notification Bus](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-msg-auto-triage-pipeline.md)
- [Sprint Plan: M-MSG-TRIAGE-ROUTER (Build Order Step 1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-msg-triage-router-sprint-plan.md)
- [M-NOTIFY-CHANNELS-FRAMEWORK: Outbound Notification Channels (Adapter Framework)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-notify-channels-framework.md)
- [Sprint Plan: M-NOTIFY-CHANNELS (Build Order Step 2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_23_0/m-notify-channels-sprint-plan.md)

## v0.22.0

- [M-MANAGED-AGENTS: Retire Gemini CLI, Adopt Vertex Managed Agents API](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-antigravity-cli-migration.md)
- [Sprint Plan: M-COORD-CODEX (Codex Executor for Coordinator + Evals)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-coord-codex-executor-sprint-plan.md)
- [M-COORD-CODEX: Codex Executor for Coordinator + Evals](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-coord-codex-executor.md)
- [Sprint Plan: M-COORD-MULTI-HOST-WORKERS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-coord-multi-host-workers-sprint-plan.md)
- [M-COORD-MULTI-HOST-WORKERS: Bare-metal Host Workers in the Coordinator System](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-coord-multi-host-workers.md)
- [M-EVAL-LOCAL-OBSERVABILITY-FOLLOWUP — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-eval-local-observability-followup-sprint-plan.md)
- [M-EVAL-LOCAL-OBSERVABILITY-FOLLOWUP — Wire chain_id/stage_id into eval-suite OTEL resource attrs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-eval-local-observability-followup.md)
- [M-EVAL-LOCAL-OBSERVABILITY — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-eval-local-observability-sprint-plan.md)
- [M-EVAL-LOCAL-OBSERVABILITY — Reliable local eval observability](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-eval-local-observability.md)
- [M-EVAL-METRICS-TAXONOMY: Beyond Pass/Fail — Metrics for Continuous LLM Eval](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-eval-metrics-taxonomy.md)
- [Sprint Plan: M-MANAGED-AGENTS — Retire Gemini CLI, Adopt Vertex Managed Agents API](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-managed-agents-sprint-plan.md)
- [M-MATCH-ADT-XCHECK-REGRESSION — Foreign-constructor patterns silently accepted again](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-match-adt-xcheck-regression.md)
- [Sprint Plan: M-MOTOKO-AILANG-RECONCILE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-motoko-ailang-reconcile-sprint-plan.md)
- [M-MOTOKO-AILANG-RECONCILE: Restore working motoko_agent build on current AILANG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-motoko-ailang-reconcile.md)
- [Sprint Plan: M-MOTOKO-V021-EFFECT-ROW-MIGRATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-motoko-v021-effect-row-migration-sprint-plan.md)
- [M-MOTOKO-V021-EFFECT-ROW-MIGRATION: Finish motoko_agent's AILANG v0.21+ migration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-motoko-v021-effect-row-migration.md)
- [Sprint Plan — M-PATTERN-AND-INVOCATION-REPAIR](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-pattern-and-invocation-repair-sprint-plan.md)
- [M-PROMPT-STDLIB-COVERAGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-prompt-stdlib-coverage.md)
- [Sprint Plan — M-SCHEME-IMPORT-PRESERVE-ADT-HEAD](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-scheme-import-preserve-adt-head-sprint-plan.md)
- [M-SCHEME-IMPORT-PRESERVE-ADT-HEAD — Imported function schemes lose ADT head constructors](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-scheme-import-preserve-adt-head.md)
- [M-THREE-CAMPS-LANGUAGE-SURVEY: Gap Analysis Across 16 AI-Designed Languages](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-three-camps-language-survey.md)
- [M-THREE-CAMPS Sprint Plan (Gap-Analysis-First)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-three-camps-sprint-plan.md)
- [Sprint Plan: M-TRANSITIVE-ALIAS-ENV-IMPORT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-transitive-alias-env-import-sprint-plan.md)
- [M-TRANSITIVE-ALIAS-ENV-IMPORT — propagate transitively-imported type aliases into the unifier's aliasEnv](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-transitive-alias-env-import.md)
- [Sprint Plan: M-WASM-TYPECHECK-FLOAT-DIVERGENCE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-wasm-typecheck-float-divergence-sprint-plan.md)
- [M-WASM-TYPECHECK-FLOAT-DIVERGENCE — native CLI accepts code that WASM type-checker rejects with "float vs int"](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-wasm-typecheck-float-divergence.md)
- [M-ZERO-ARG-INVOCATION-SURFACES — Unify zero-arg export invocation across all surfaces](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_22_0/m-zero-arg-invocation-surfaces.md)

## v0.21.0

- [M-BYTES-TOINTS-BYTEAT: Add byte-to-int extraction primitives to std/bytes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-bytes-toints-byteAt.md)
- [Sprint Plan: M-COG-RUNTIME-BROWSER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-cog-runtime-browser-sprint-plan.md)
- [M-COG-RUNTIME-BROWSER: Cognitive OS Browser Substrate](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-cog-runtime-browser.md)
- [Sprint Plan: M-COG-RUNTIME](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-cog-runtime-sprint-plan.md)
- [M-COG-RUNTIME: Cognition Runtime — Effects, Fabric, Event Log, Scheduler, DOM Replay](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-cog-runtime.md)
- [M-DX26: Property Test "Empty Program" Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-dx26-property-test-empty-program.md)
- [M-SERVEAPI-GET-QUERY-SHADOW — GET query args silently shadowed by zero-value padding](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-serveapi-get-query-shadow.md)
- [M-VERA-BENCH-INTEGRATION: Add AILANG as a target language in VeraBench](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-vera-bench-integration.md)
- [M-VERA-BENCH-INTEGRATION Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-vera-bench-sprint-plan.md)
- [M-WASM-REFLECTIVE-RUNTIME: Cognitive OS (Umbrella)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_21_0/m-wasm-reflective-runtime.md)

## v0.20.1

- [Sprint Plan: M-EXT-AUTHOR-DX (v0.20.1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_1/m-ext-author-dx-sprint-plan.md)
- [M-EXT-AUTHOR-DX: Close the motoko_ext author-loop gaps](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_1/m-ext-author-dx.md)

## v0.20.0

- [M-AILANG-LSP-FOR-AI Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-ailang-lsp-for-ai-sprint-plan.md)
- [M-AILANG-LSP-FOR-AI — AILANG LSP server targeting AI coding agents (and humans)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-ailang-lsp-for-ai.md)
- [M-DX26 Phase 5: `ensures` Result Binding — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-dx26-ensures-result-binding-sprint-plan.md)
- [M-PARSER-BLOCK-TRAILING-RECORD: Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-parser-block-trailing-record-literal-sprint-plan.md)
- [M-PARSER-BLOCK-TRAILING-RECORD: Block Expression Greedily Consumes Trailing `{` as New Block Instead of Record Literal](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-parser-block-trailing-record-literal.md)
- [M-SERVEAPI-SURFACE-DROPS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-serveapi-surface-drops-sprint-plan.md)
- [M-SERVEAPI-SURFACE-DROPS — Refuse to start when declared `@route` modules are silently dropped](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-serveapi-surface-drops.md)
- [Sprint Plan: M-TYPECHECK-NO-AUTO-UNWRAP-RESULT (v0.20.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-typecheck-no-auto-unwrap-result-sprint-plan.md)
- [M-TYPECHECK-NO-AUTO-UNWRAP-RESULT: Reject `.field` access on tagged unions without `match`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_20_0/m-typecheck-no-auto-unwrap-result.md)

## v0.19.2

- [M-STDLIB-URL-ENCODE: URL form-encoding in std/net](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_2/m-stdlib-url-encode.md)
- [m stdlib xml walk perf sprint plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_2/m-stdlib-xml-walk-perf-sprint-plan.md)
- [m stdlib xml walk perf](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_2/m-stdlib-xml-walk-perf.md)

## v0.19.1

- [Sprint Plan: M-STDLIB-HTML — `std/html` HTML5 Parser Module](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_1/m-stdlib-html-sprint-plan.md)
- [M-STDLIB-HTML: `std/html` — HTML5 Parser Module](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_1/m-stdlib-html.md)

## v0.19.0

- [Sprint Plan: M-EVAL-SWEET-SPOT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-eval-sweet-spot-sprint-plan.md)
- [Sprint Plan: M-EVAL-SWEET-SPOT-WEBSITE-INTEGRATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-eval-sweet-spot-website-integration-sprint-plan.md)
- [M-EVAL-SWEET-SPOT-WEBSITE-INTEGRATION: Surface sweet-spot data on the public benchmark dashboard](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-eval-sweet-spot-website-integration.md)
- [M-EVAL-SWEET-SPOT: Eval Sweet-Spot Reporting & Failure-Category Distinguishability](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-eval-sweet-spot.md)
- [M-FS-SANDBOX-DIAGNOSTICS: Sandbox path rejection diagnostics](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-fs-sandbox-diagnostics.md)
- [M-NET-BINARY-BODIES — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-net-binary-bodies-sprint-plan.md)
- [M-NET-BINARY-BODIES: binary request and response bodies for `std/net`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-net-binary-bodies.md)
- [M-PKG-INTRA-PACKAGE-IMPORTS — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-pkg-intra-package-imports-sprint-plan.md)
- [M-PKG-INTRA-PACKAGE-IMPORTS: intra-package imports for multi-module packages](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-pkg-intra-package-imports.md)
- [Sprint Plan: M-WASM-AI-STEP-BYO-KEY (v0.19.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-wasm-ai-step-byo-key-sprint-plan.md)
- [M-WASM-AI-STEP-BYO-KEY: WASM `ai.step` via direct BYO-key provider fetch](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_19_0/m-wasm-ai-step-byo-key.md)

## v0.18.11

- [M-CI-SETUP-AILANG-ACTION: official setup-ailang GitHub Action + install discoverability](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_11/m-ci-setup-ailang-action.md)
- [Sprint Plan: M-EXT-PORTABILITY-GATE (v0.18.11)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_11/m-ext-portability-gate-sprint-plan.md)
- [M-EXT-PORTABILITY-GATE: pre-publish durability gate + asset bundling for extension packages](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_11/m-ext-portability-gate.md)
- [M-PARSER-ROW-POLY-EFFECTS: row-extension `|` sugar for effect annotations](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_11/m-parser-row-poly-effects.md)

## v0.18.10

- [Sprint Plan: M-MATCH-ADT-XCHECK (v0.18.10)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_10/m-match-adt-xcheck-sprint-plan.md)
- [M-MATCH-ADT-XCHECK: typechecker rejects match arms with constructors from a foreign ADT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_10/m-match-adt-xcheck.md)

## v0.18.9

- [M-AI-OPENROUTER-APP-ATTRIBUTION: per-request app attribution overrides for OpenRouter](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_9/m-ai-openrouter-app-attribution.md)
- [M-AI-OPENROUTER-REASONING-FIELD: surface reasoning from OR-routed thinking models](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_9/m-ai-openrouter-reasoning-field.md)

## v0.18.8

- [M-AI-STEP-STREAMING-THINKING: API-level reasoning as separate stream variant](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_8/m-ai-step-streaming-thinking.md)

## v0.18.7

- [Sprint Plan: M-AI-STEP-STREAMING (v0.18.7)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_7/m-ai-step-streaming-sprint-plan.md)
- [M-AI-STEP-STREAMING: Typed-StepResult streaming via per-chunk callback](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_7/m-ai-step-streaming.md)

## v0.18.6

- [M-BENCHMARK-DATA-INTEGRITY: Benchmark Dashboard Data Integrity Audit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_6/m-benchmark-data-integrity.md)

## v0.18.5

- [Sprint Plan: M-EXT-SCAFFOLD-AI-FIRST (v0.18.5)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_5/m-ext-scaffold-ai-first-sprint-plan.md)
- [[Feature Name]](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_5/m-ext-scaffold-ai-first.md)

## v0.18.4

- [Sprint Plan: M-AI-PROMPT-CACHING (v0.18.4)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_4/m-ai-prompt-caching-sprint-plan.md)
- [M-AI-PROMPT-CACHING: Model-independent prompt-cache hints across all AI providers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_4/m-ai-prompt-caching.md)
- [Sprint Plan: M-MOTOKO-EXECUTOR-ADAPTER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_4/m-motoko-executor-adapter-sprint-plan.md)
- [M-MOTOKO-EXECUTOR-ADAPTER: motoko_agent as a CLI-Subprocess Executor](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_4/m-motoko-executor-adapter.md)
- [Sprint Plan: M-PKG-AUTO-UPDATE-DX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_4/m-pkg-auto-update-dx-sprint-plan.md)

## v0.18.3

- [M-MOTOKO-HYBRID-TOOL-CORRELATION: Fix tool_use_id correlation in motoko's hybrid-bash mode](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_3/m-motoko-hybrid-tool-correlation.md)

## v0.18.2

- [Sprint Plan: M-MOTOKO-PARALLEL-EXECUTION-ISOLATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_2/m-motoko-parallel-execution-isolation-sprint-plan.md)
- [M-MOTOKO-PARALLEL-EXECUTION-ISOLATION: Per-task isolation so `--agent-parallel ≥ 2` works](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_2/m-motoko-parallel-execution-isolation.md)

## v0.18.1

- [Sprint Plan: M-MOTOKO-EVAL-HARNESS-HARDENING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_1/m-motoko-eval-harness-hardening-sprint-plan.md)
- [M-MOTOKO-EVAL-HARNESS-HARDENING: Close all 10 integration gaps surfaced by live smoke](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_1/m-motoko-eval-harness-hardening.md)

## v0.18.0

- [M-PKG-AUTO-UPDATE-DX: Package Auto-Update Bus DX Fixes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_18_0/m-pkg-auto-update-dx.md)

## v0.17.x

- [Sprint Plan: M-AI-TOOL-LOOP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_x/m-ai-tool-loop-sprint-plan.md)
- [M-AI-TOOL-LOOP: Multi-Turn AI Tool Dispatch (`std/ai.step` / `runTools`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_x/m-ai-tool-loop.md)

## v0.17.1

- [Sprint Plan: M-AILANG-EXT-REGISTRY-GEN](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_1/m-ailang-ext-registry-gen-sprint-plan.md)
- [M-AILANG-EXT-REGISTRY-GEN: `ailang generate-extension-registry` command](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_1/m-ailang-ext-registry-gen.md)
- [M-MOTOKO-EXTENSION-INTEGRATION Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_1/m-motoko-extension-integration-sprint-plan.md)

## v0.17.0

- [M-AI-OPENAI-LOCAL-ENDPOINT-RELAX — Allow empty OPENAI_API_KEY when OPENAI_BASE_URL is custom](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_0/m-ai-openai-local-endpoint-relax.md)
- [M-EXTERNAL-CONSUMER-DX Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_0/m-external-consumer-dx-sprint-plan.md)
- [M-EXTERNAL-CONSUMER-DX: Diagnostics & Artifacts for External AILANG Projects](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_17_0/m-external-consumer-dx.md)

## v0.16.4

- [M-TESTING-ADT-IMPORT-RESOLUTION: Fix inline test harness failing to resolve imported ADT constructors](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_4/m-testing-adt-import-resolution.md)

## v0.16.3

- [Sprint Plan: M-MOTOKO-INLINE-TEST-HARNESS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_3/m-motoko-inline-test-harness-sprint-plan.md)
- [M-MOTOKO-INLINE-TEST-HARNESS: Fix inline test harness for import-dependent helpers and aliased import collisions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_3/m-motoko-inline-test-harness.md)

## v0.16.2

- [fix property test string escape](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_2/fix-property-test-string-escape.md)

## v0.16.0

- [M-AI-OPENROUTER: OpenRouter Provider with Routable Model Resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-ai-openrouter-provider.md)
- [Sprint Plan: M-AI-OPENROUTER](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-ai-openrouter-sprint-plan.md)
- [Sprint Plan — M-AILANG-FS-RESULT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-ailang-fs-result-sprint-plan.md)
- [M-AILANG-FS-RESULT — Result-returning std/fs builtins](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-ailang-fs-result.md)
- [Sprint Plan: M-PKG-AUTONOMOUS-CASCADE-SAFE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-pkg-autonomous-cascade-safe-sprint-plan.md)
- [M-PKG-AUTONOMOUS-CASCADE-SAFE: Validate + Harden the Autonomous Package Cascade](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-pkg-autonomous-cascade-safe.md)
- [M-PKG-CASCADE-DETERMINISTIC-FIRST](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-pkg-cascade-deterministic-first.md)
- [Sprint Plan: M-STD-DEFLATE-ZLIB](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-std-deflate-zlib-sprint-plan.md)
- [std/deflate: raw zlib/deflate primitives for PDF FlateDecode and wire protocols](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-std-deflate-zlib.md)
- [M-TAINT-TYPES — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-taint-types-sprint-plan.md)
- [M-TAINT-TYPES: Value-Labelled Information-Flow Types](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_16_0/m-taint-types.md)

## v0.15.x

- [Sprint Plan: M-AI-EFFECT-MODES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-ai-effect-modes-sprint-plan.md)
- [M-AI-EFFECT-MODES: AI Effect Modes (mode=fixed|routeable|replay-only, scope=byok)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-ai-effect-modes.md)
- [Sprint Plan: M-CI-BUILD-SPEED (Cut multivac CI from ~25min to ~5min)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-ci-build-speed-sprint-plan.md)
- [M-CI-BUILD-SPEED: Cut multivac build time from ~25min to ~5min](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-ci-build-speed.md)
- [Sprint Plan: M-EFFECT-REFINEMENT-PHASE1](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-effect-refinement-phase1-sprint-plan.md)
- [M-EFFECT-REFINEMENT Phase 1: Parameterised Effect Syntax + Row Algebra (Rand pilot)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-effect-refinement-phase1.md)
- [M-MAC-NOTIFY-DAEMON — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-mac-notify-daemon-sprint-plan.md)
- [M-MAC-NOTIFY-DAEMON: Mac Notification Daemon for Cloud Events](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-mac-notify-daemon.md)
- [Sprint Plan: M-SMT-CROSS-MODULE-FUNCTIONS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-smt-cross-module-functions-sprint-plan.md)
- [M-SMT-CROSS-MODULE-FUNCTIONS: Z3 verification of imported function calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_x/m-smt-cross-module-functions.md)

## v0.15.1

- [M-AI-CALL-STREAM-HELPER Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_1/m-ai-call-stream-helper-sprint-plan.md)
- [M-AI-CALL-STREAM-HELPER: Synchronous accumulator wrapper for AI token streaming](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_1/m-ai-call-stream-helper.md)
- [M-BRAIN-BOOTSTRAP: `ailang micro-rag bootstrap` for fresh installs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_1/m-brain-bootstrap.md)
- [M-EVAL-COST-AND-SPEED-BUDGETS — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_1/m-eval-cost-and-speed-budgets-sprint-plan.md)
- [M-EVAL-COST-AND-SPEED-BUDGETS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_1/m-eval-cost-and-speed-budgets.md)

## v0.15.0

- [Sprint Plan: M-AGENT-MCP-ONBOARDING (Fix broken indexes + install/onboarding tools)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-agent-mcp-onboarding-sprint-plan.md)
- [M-AGENT-MCP-ONBOARDING: Fix broken indexes + add install/onboarding tools](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-agent-mcp-onboarding.md)
- [Sprint Plan: M-AGENT-MCP (Remote MCP Server for ailang.sunholo.com)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-agent-mcp-sprint-plan.md)
- [M-AGENT-MCP: Remote MCP Server for ailang.sunholo.com](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-agent-mcp-website.md)
- [M-AI-PROVIDER-CONFIG: Config-Driven AI Providers via Package Manifests](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-ai-provider-config.md)
- [M-AI-STREAMING-HELPER Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-ai-streaming-helper-sprint-plan.md)
- [M-AI-STREAMING-HELPER: AI Token Streaming Helper + Cross-Domain Discovery](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-ai-streaming-helper.md)
- [Sprint Plan: M-BRAIN-MICRORAG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-brain-microrag-sprint-plan.md)
- [M-BRAIN-MICRORAG: Micro-RAG — Just-in-Time Knowledge Injection on Tool Calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-brain-microrag.md)
- [M-CRYPTORAND: Cryptographic Randomness as a First-Class Effect](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-cryptorand.md)
- [M-EVAL-CROSS-HARNESS: Cross-Harness Benchmark Comparison](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-eval-cross-harness-comparison.md)
- [M-EVAL-CROSS-HARNESS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-eval-cross-harness-sprint-plan.md)
- [Sprint Plan: M-EVAL-LANG-JSGO](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-eval-lang-jsgo-sprint-plan.md)
- [Sprint Plan: M-EVAL-LANGREG (Language Registry)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-eval-langreg-sprint-plan.md)
- [Sprint Plan: M-EXEC-EXPAND (Codex + opencode Executors)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-exec-expand-codex-opencode-sprint-plan.md)
- [M-EXEC-EXPAND: Codex + opencode Executors (Uniform CLI-Subprocess Shape)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-exec-expand-codex-opencode.md)
- [M-EXECUTOR-VARIANTS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-executor-variants-sprint-plan.md)
- [M-EXECUTOR-VARIANTS: Per-Agent Docker Image Variants](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-executor-variants.md)
- [M-MCP-EDGE-THROTTLE: Per-IP rate limiting for the public MCP endpoint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-mcp-edge-throttle.md)
- [Sprint Plan: M-MICRORAG-EXPAND (μRAG hook coverage expansion)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-microrag-hook-expansion-sprint-plan.md)
- [M-MICRORAG-HOOK-EXPANSION: μRAG hook coverage across harnesses + UserPromptSubmit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-microrag-hook-expansion.md)
- [M-OLLAMA-LOCAL-EVAL Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-ollama-local-eval-sprint-plan.md)
- [M-OLLAMA-LOCAL-EVAL: Local Model Eval Harness Adaptation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-ollama-local-eval.md)
- [CII Best Practices badge — submission scratch](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-supply-chain-hardening-2-cii-answers.md)
- [CII Silver tier — feasibility triage](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-supply-chain-hardening-2-cii-silver.md)
- [M-SUPPLY-CHAIN-HARDENING-2 — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-supply-chain-hardening-2-sprint-plan.md)
- [M-SUPPLY-CHAIN-HARDENING-2 — second pass on Scorecard findings](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_15_0/m-supply-chain-hardening-2.md)

## v0.14.3

- [M-SMT-CROSS-MODULE-TYPES — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_3/m-smt-cross-module-types-sprint-plan.md)
- [M-SMT-CROSS-MODULE-TYPES: Z3 Cross-Module Type Resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_3/m-smt-cross-module-types.md)

## v0.14.2

- [M-BENCHMARK-SECTION: Multi-Page Benchmark Section for AILANG Website](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_2/m-benchmark-section-redesign.md)
- [Sprint Plan: M-CLI-ARGS-WIN (v0.14.2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_2/m-cli-args-file-stdin-sprint-plan.md)
- [M-CLI: `-args-file`, Stdin Input, and Windows Runtime CI](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_2/m-cli-args-file-stdin.md)
- [Sprint Plan: M-EXEC-PI (Pi Coding Harness Executor)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_2/m-exec-pi-harness-sprint-plan.md)
- [M-EXEC-PI: Pi Coding Harness Executor](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_2/m-exec-pi-harness.md)

## v0.14.1

- [M-SONAR-GATE-CLEANUP: Drive SonarCloud Quality Gate to PASS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_1/m-sonar-gate-cleanup.md)
- [M-SUPPLY-CHAIN-HARDENING — OpenSSF Scorecard response](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_1/m-supply-chain-hardening.md)

## v0.14.0

- [M-BENCHMARK-SUITE-TIERS: Restructure the Eval Suite into Smoke / Core / Stretch Tiers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_0/m-benchmark-suite-tiers.md)
- [M-EVAL-CATEGORY-ANALYSIS: Per-Category Benchmark Analysis & Curation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_0/m-eval-category-analysis.md)
- [Sprint Plan: M-EVAL-SUITE-PREP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_14_0/m-eval-suite-prep-sprint-plan.md)

## v0.13.0

- [M-CONCAT-DISAMBIG Sprint Handover](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_13_0/m-concat-disambig-handover.md)
- [Sprint Plan: M-CONCAT-DISAMBIG — Eliminate `++` Ambiguity](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_13_0/m-concat-disambiguation-sprint-plan.md)
- [M-CONCAT-DISAMBIG: Eliminate `++` Operator Ambiguity Once and For All](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_13_0/m-concat-disambiguation.md)

## v0.12.0

- [Sprint Plan — M-OBS-TRACE-TRIAGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_12_0/m-obs-trace-triage-sprint-plan.md)
- [Observatory Trace Triage — Make Function-Level Spans Opt-In](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_12_0/m-obs-trace-triage.md)
- [M-PERF6 Phase 4 Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_12_0/m-perf6-phase4-sprint-plan.md)
- [M-PERF6 Sprint Plan: Runtime Performance Hotspots](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_12_0/m-perf6-runtime-hotspots-sprint-plan.md)
- [M-PERF6: Runtime Performance Hotspots](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_12_0/m-perf6-runtime-hotspots.md)
- [M-STDLIB-TAR-GZIP Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_12_0/m-stdlib-tar-gzip-sprint-plan.md)
- [M-STDLIB-TAR-GZIP: std/tar + std/gzip Native Archive Support](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_12_0/m-stdlib-tar-gzip.md)

## v0.11.4

- [M-POLY-ORD-DEFAULTING: Polymorphic `Ord`/`Eq` lambdas silently default to `Int`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_4/m-poly-ord-defaulting-regression.md)
- [Sprint Plan: M-POLY-ORD (Cache Fix + Ord/Eq Defaulting Regression)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_4/m-poly-ord-sprint-plan.md)
- [Specializer & Cloner Coverage Gaps (DEBUG_STRICT=1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_4/m-specializer-coverage.md)

## v0.11.3

- [M-EVAL-SHORT-CIRCUIT-BOOL: Short-Circuit Evaluation for `&&` and `||`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_3/m-eval-short-circuit-bool.md)
- [M-PARSEFOLD-EARLY-TERMINATION: Short-Circuit Support for `parseFold` / `zipXmlScanFold`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_3/m-parsefold-early-termination.md)
- [Sprint Plan: v0.11.3 Hotfix — Short-Circuit + parseFold Early Termination](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_3/m-v0-11-3-hotfix-sprint-plan.md)

## v0.11.2

- [Sprint Plan: M-INCREMENTAL-TYPECHECK](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_2/m-incremental-typecheck-sprint-plan.md)
- [M-INCREMENTAL-TYPECHECK: Compilation Skip via Artifact Serialization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_2/m-incremental-typecheck.md)
- [Sprint Plan: M-LAT-BUDGET — Latency Budgets & Dividend Ledger (Phase 0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_2/m-latency-budget-sprint-plan.md)
- [M-LAT-BUDGET: Latency Budgets & Dividend Ledger](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_2/m-latency-budget.md)

## v0.11.1

- [Sprint Plan: M-WASM-TRACE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_1/m-wasm-trace-sprint-plan.md)
- [M-WASM-TRACE: WASM Trace Effect Handler](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_1/m-wasm-trace.md)

## v0.11.0

- [M-BYTECODE-2D Benchmarks: Bytecode VM vs Tree-Walking Evaluator](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-2d-bench.md)
- [M-BYTECODE-2D M6 Parity Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-2d-parity.md)
- [M-BYTECODE-HOF-BUILTINS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-hof-builtins-sprint-plan.md)
- [M-BYTECODE-HOF-BUILTINS: VM Callback Mechanism for Higher-Order Builtins](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-hof-builtins.md)
- [M-BYTECODE-LAMBDA-RESOLUTION Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-lambda-resolution-sprint-plan.md)
- [M-BYTECODE-LAMBDA-RESOLUTION: Fix Lambda Body Name Resolution in Bytecode Compiler](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-lambda-resolution.md)
- [M-BYTECODE-MULTIMODULE — Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-multimodule-sprint-plan.md)
- [Sprint Plan: M-BYTECODE-PHASE2E](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-phase2e-sprint-plan.md)
- [M-BYTECODE-PURE-EFFECTS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-pure-effects-sprint-plan.md)
- [M-BYTECODE-PURE-EFFECTS: Wire Pure-in-Practice Builtins to VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-pure-effects.md)
- [M-BYTECODE-REGALLOC-FIX Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-regalloc-fix-sprint-plan.md)
- [M-BYTECODE-REGALLOC-FIX: Fix Register Allocation Bugs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-regalloc-fix.md)
- [Sprint Plan: M-BYTECODE-STDLIB-BUILTINS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-stdlib-builtins-sprint-plan.md)
- [M-BYTECODE-VM: Bytecode Virtual Machine from Statement IR](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-vm.md)
- [M-BYTECODE-XML-BUILTINS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-xml-builtins-sprint-plan.md)
- [M-BYTECODE-XML-BUILTINS: Wire XML Builtins to VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-bytecode-xml-builtins.md)
- [Sprint Plan: M-CODEGEN-STRATEGIC-REVIEW — Statement IR + Clean-Room Go Emitter](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-codegen-strategic-review-sprint-plan.md)
- [M-CODEGEN-STRATEGIC-REVIEW: Honest Assessment of Compile-to-Go and the Path Forward](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-codegen-strategic-review.md)
- [M-DX-MODULE-PREFIX: module_prefix Ignored During Package File Resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-dx-module-prefix-resolution.md)
- [Sprint Plan: M-DX-SERVE-API-COERCION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-dx-serve-api-coercion-sprint-plan.md)
- [M-DX-SERVE-API-COERCION: Fix serve-api type coercion in cross-package function calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-dx-serve-api-coercion.md)
- [Sprint Plan: M-EVAL-XLANG — Cross-Language AI Code Generation Benchmark (Revised)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-eval-cross-language-benchmark-sprint-plan.md)
- [M-EVAL-XLANG: Cross-Language AI Code Generation Benchmark](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-eval-cross-language-benchmark.md)
- [M-LOWER-FIX: Statement IR Lowering Completeness for Bytecode VM](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-lower-fix.md)
- [M-MCP-QUALITY: MCP Server Quality & @route Header Access](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-mcp-quality-and-route-headers.md)
- [Sprint Plan: M-MCP-QUALITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-mcp-quality-sprint-plan.md)
- [Sprint Plan: M-PERF-DOCPARSE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-perf-docparse-sprint-plan.md)
- [M-PERF-DOCPARSE: Close the Python Performance Gap for Document Parsing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-perf-docparse.md)
- [Sprint Plan: M-PERF-GOROUTINE-ID](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-perf-goroutine-id-sprint-plan.md)
- [M-PERF-GOROUTINE-ID: Eliminate runtime.Stack() Bottleneck in Builtin Dispatch](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-perf-goroutine-id.md)
- [Sprint Plan: M-PHASE2A-BENCH — Evaluator Performance Benchmarks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-phase2a-benchmarks-sprint-plan.md)
- [M-SERVEAPI-ROUTE-NOT-FOUND Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-serveapi-route-not-found-sprint-plan.md)
- [M-SERVEAPI-ROUTE-NOT-FOUND: Typed ROUTE_NOT_FOUND error for unmatched serve-api paths](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-serveapi-route-not-found.md)
- [Sprint Plan: M-STD-MAP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-std-map-and-array-gaps-sprint-plan.md)
- [M-STD-MAP: HashMap Type + Array Gaps](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-std-map-and-array-gaps.md)
- [Sprint Plan: M-STD-STRING-PERF](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-std-string-perf-sprint-plan.md)
- [M-STD-STRING-PERF: O(n) String Processing Primitives](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-std-string-perf.md)
- [Sprint Plan: M-STREAMING-ZIP-XML](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-streaming-zip-xml-sprint-plan.md)
- [M-STREAMING-ZIP-XML: Streaming ZIP Entry + XML Fold](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/m-streaming-zip-xml.md)
- [Phase 2A Benchmark Results: Evaluator vs Native Go](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_11_0/phase2a-results.md)

## v0.10.12

- [Sprint Plan: M-SERVEAPI-UNIFY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_12/m-serveapi-unify-sprint-plan.md)
- [M-SERVEAPI-UNIFY: Unified Module Registration for serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_12/m-serveapi-unify.md)

## v0.10.11

- [M-MCP-CASCADE: MCP Tool Names → Module Path Collisions → Startup Perf — Postmortem & Forward Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_11/m-mcp-cascade-postmortem-and-fixes.md)
- [Sprint Plan: M-MCP-CASCADE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_11/m-mcp-cascade-postmortem-sprint-plan.md)

## v0.10.2

- [M-DX-SERVE-API-ERROR-STATUS: Map Result.Err to proper HTTP status codes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_2/m-dx-serve-api-error-status.md)

## v0.10.1

- [M-BITWISE-OPS: Bitwise Operators and Integer Builtins](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_1/m-bitwise-operators.md)
- [Sprint Plan: Cons (`::`) as Expression Operator](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_1/m-cons-expression-sprint-plan.md)
- [Cons (`::`) as Expression Operator](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_1/m-cons-expression.md)
- [Sprint Plan: M-MULTIPART-BYTES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_1/m-multipart-bytes-handling-sprint-plan.md)
- [M-MULTIPART-BYTES: Multipart Upload BytesValue Handling in serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_1/m-multipart-bytes-handling.md)
- [M-SERVE-API-TRANSITIVE-IMPORTS: Fix Transitive Import Resolution in serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_1/m-serve-api-transitive-imports.md)

## v0.10.0

- [Sprint Plan: M-AI-IMAGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-ai-image-generation-sprint-plan.md)
- [M-AI-IMAGE: AI Image Generation via std/ai](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-ai-image-generation.md)
- [Sprint Plan: M-BRAIN-CONTEXT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-brain-context-sprint-plan.md)
- [M-BRAIN-CONTEXT: Contextual Brain Injection During Active Sessions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-brain-context.md)
- [M-DX-XPKG-RESOLVE: Cross-Package Stdlib Function Resolution Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-cross-package-stdlib-resolution.md)
- [M-DX-PKG-CHECK: Package-Level Type Checking](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-package-check.md)
- [M-DX-PKG-TEST: Package-Level Test Runner](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-package-test.md)
- [M-DX-RELIMPORT: Local Import Syntax for Intra-Package Modules](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-relative-imports.md)
- [Sprint Plan: M-DX-ROUTE-CTX — HTTP Request Context for @route Handlers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-route-ctx-sprint-plan.md)
- [M-DX-ROUTE-CTX: HTTP Request Context for @route Handlers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-route-request-context.md)
- [M-DX-UTF8: UTF-8 String Operation Correctness + replace() Builtin](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-utf8-string-ops.md)
- [Sprint Plan: M-DX-XPKG-RESOLVE — Cross-Package Stdlib Function Resolution Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-dx-xpkg-resolve-sprint-plan.md)
- [Sprint Plan: M-EXIT-CODE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-exit-code-sprint-plan.md)
- [M-EXIT-CODE: Process Exit with Explicit Exit Code](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-exit-code.md)
- [Sprint Plan: M-OBS-RETENTION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-obs-retention-sprint-plan.md)
- [M-OBS-RETENTION: Observatory Database Retention & Growth Control](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-obs-retention.md)
- [Sprint Plan: M-PKG-AUTONOMOUS-UPDATES](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-autonomous-updates-sprint-plan.md)
- [M-PKG-AUTONOMOUS-UPDATES: Message-Driven Autonomous Package Updates](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-autonomous-updates.md)
- [M-PKG-CI-PUBLISH: Auto-Publish Packages via Cloud Build](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-ci-publish.md)
- [Package Ecosystem Status — Post-Publication Audit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-ecosystem-status.md)
- [Sprint Plan: M-PKG-EXPLORER — Package Explorer Website](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-explorer-website-sprint-plan.md)
- [M-PKG-EXPLORER: Package Explorer Website](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-explorer-website.md)
- [M-PKG-INSTALL-LATEST: Support @latest in ailang install](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-install-latest.md)
- [Sprint Plan: M-PKG-INTERREF](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-interref-fix-sprint-plan.md)
- [M-PKG-INTERREF: Package Inter-Function References Fail When Loaded as Dependency](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-interref-fix.md)
- [Sprint Plan: M-PKG-LOCK-PORTABILITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-lock-portability-sprint-plan.md)
- [M-PKG-LOCK-PORTABILITY: Make ailang.lock Portable Across Machines and Containers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-lock-portability.md)
- [Sprint Plan: M-PKG-METADATA-URLS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-metadata-urls-sprint-plan.md)
- [M-PKG-METADATA-URLS: Add Repository, Homepage, and License URL to Package Metadata](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-metadata-urls.md)
- [M-PKG-RESOLVER-DIRECT-WINS: Direct Dependencies Override Transitive Versions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-resolver-direct-wins.md)
- [Fix: ailang lock Transitive Registry Dependency Resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-transitive-lock-fix.md)
- [M-PKG-UPGRADE-CHAIN-TOOLING: Package Upgrade Chain Diagnostics and Automation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-pkg-upgrade-chain-tooling.md)
- [M-ROUTE-COLLISION: Route Collision Guard & Optional A2A](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-route-collision-guard.md)
- [M-ROUTE-NOWRAP: @nowrap annotation for unwrapped @route responses](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-route-nowrap.md)
- [Sprint Plan: M-SERVE-API-AGENT-ENHANCEMENTS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-serve-api-agent-enhancements-sprint-plan.md)
- [M-SERVE-API-AGENT-ENHANCEMENTS: Named Parameter Binding & Response Headers for Agent-Friendly APIs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-serve-api-agent-enhancements.md)
- [Sprint Plan: M-SERVE-API-ENDPOINT-FILTERING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-serve-api-endpoint-filtering-sprint-plan.md)
- [M-SERVE-API-ENDPOINT-FILTERING: Endpoint Filtering & JSON Auto-Unwrap for serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-serve-api-endpoint-filtering.md)
- [M-SERVE-API-GET-ARGS: GET Route Function Arguments via Query Parameters](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-serve-api-get-args.md)
- [Sprint Plan: M-STDLIB-CRYPTO-JWT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-stdlib-crypto-jwt-sprint-plan.md)
- [M-STDLIB-CRYPTO-JWT: RSA Signature Verification & JWT Support](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-stdlib-crypto-jwt.md)
- [Sprint Plan: M-STDLIB-CRYPTO](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-stdlib-crypto-sprint-plan.md)
- [M-STDLIB-CRYPTO: Cryptographic Hashing for AILANG](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-stdlib-crypto.md)
- [Sprint Plan: M-TYPE-ALIAS — Cross-Package Record Type Alias Unification](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-type-alias-sprint-plan.md)
- [M-TYPE-ALIAS: Cross-Package Record Type Alias Unification](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-type-cross-package-alias-unification.md)
- [Sprint Plan: M-TYPE-V2-MIGRATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-type-v2-migration-sprint-plan.md)
- [M-TYPE-V2-MIGRATION: Complete TFunc → TFunc2 Type System Migration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-type-v2-migration.md)
- [M-VALIDATOR-PATTERN-BINDINGS: Validator Rejects Pattern Match Bindings](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_10_0/m-validator-pattern-bindings.md)

## v0.9.11

- [M-DX-APP: Application Package Adoption — Module Prefix Mismatch](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_11/m-dx-app-package-adoption.md)
- [Sprint Plan: M-DX-PKG-CHECK + M-DX-PKG-TEST](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_11/m-dx-pkg-tools-sprint-plan.md)
- [M-PKG-RESOLVER-DIRECT-WINS: Version Conflict Detection in Dependency Resolver](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_11/m-pkg-resolver-direct-wins.md)

## v0.9.10

- [M-PKG-COMPAT: AILANG Version Compatibility Gate for Packages](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_10/m-pkg-compat-ailang-version-gate.md)

## v0.9.9

- [M-PKG-MSG: Package Messaging Graph for Multi-Agent Coordination](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_9/m-pkg-msg-package-messaging-graph.md)
- [Sprint Plan: M-PKG-MSG — Package Messaging Graph](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_9/m-pkg-msg-sprint-plan.md)

## v0.9.8

- [Sprint Plan: M-COST2 Dashboard Firestore Read Optimization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_8/m-cost2-dashboard-firestore-optimization-sprint-plan.md)
- [M-COST2: Dashboard Firestore Read Optimization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_8/m-cost2-dashboard-firestore-optimization.md)

## v0.9.7

- [Sprint Plan: M-PKG-REGISTRY — Client-Side Implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_7/m-pkg-registry-sprint-plan.md)
- [M-PKG-REGISTRY: AILANG Package Registry on GCP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_7/m-pkg-registry.md)

## v0.9.6

- [Sprint Plan: M-COST1 Firestore Cost Optimization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_6/m-cost1-firestore-cost-optimization-sprint-plan.md)
- [M-COST1: Firestore Cost Optimization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_6/m-cost1-firestore-cost-optimization.md)

## v0.9.5

- [Sprint Plan: M-PKG Phase 1 — Local Package Management](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_5/m-pkg-package-system-sprint-plan.md)
- [M-PKG: AILANG Package System & Multi-Agent Coordination](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_5/m-pkg-package-system.md)
- [Sprint Plan: M-PKG Phase 1.5 — Tightening](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_5/m-pkg-phase1.5-sprint-plan.md)
- [Sprint Plan: M-SERVE-API-ZERO-VALUE-PADDING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_5/m-serve-api-zero-value-padding-sprint-plan.md)
- [M-SERVE-API-ZERO-VALUE-PADDING: Zero-Value Padding for Missing Named Parameters](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_5/m-serve-api-zero-value-padding.md)

## v0.9.4

- [M-SERVE-API-CONCURRENCY: Per-Request Evaluator for Thread-Safe serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-serve-api-concurrency.md)
- [Sprint Plan: M-SERVE-API-DX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-serve-api-dx-sprint-plan.md)
- [M-SERVE-API-DX: serve-api Developer Experience — Custom Routes, File Upload, Binary Response, Auth](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-serve-api-dx.md)
- [M-SERVE-API-JSON-DECODE: Fix TaggedValue arg decoding in serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-serve-api-json-decode-taggedvalue.md)
- [M-STDLIB-UUID4: Add uuid4() to std/rand](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-stdlib-uuid4.md)
- [Sprint Plan: M-STDLIB-XML — XmlNode Constructors, writeEntryBytes, escapeXml Tests](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-stdlib-xml-improvements-sprint-plan.md)
- [M-STDLIB-XML: XmlNode Constructors, writeEntryBytes, escapeXml](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-stdlib-xml-improvements.md)
- [M-TYPE-EFFECT-ROW: Fix Effect Row Unification Regression](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_4/m-type-effect-row-regression.md)

## v0.9.3

- [M-SQLITE-CONCURRENCY: Fix SQLite Database Lock Contention](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_3/m-sqlite-concurrency.md)

## v0.9.2

- [Sprint Plan: M-BRAIN — AILANG Persistent Semantic Cache](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-brain-sprint-plan.md)
- [Sprint Plan: M-BRAIN-VECTORS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-brain-vectors-sprint-plan.md)
- [M-BRAIN-VECTORS: Vector-Native Brain with Embedding Storage and Cosine Search](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-brain-vectors.md)
- [M-BRAIN: AILANG Persistent Semantic Cache ("The Brain")](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-brain.md)
- [M-BUG-INLINE-TEST-EXTRACTION: Fix ExtractFunctionBinding for Module-less Files and Absolute Paths](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-bug-inline-test-extraction.md)
- [M-CLOUD-DUAL-AUTH: OAuth vs API Key Cloud Run Jobs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-cloud-dual-auth.md)
- [Sprint Plan: M-CLOUD-JOB-RELIABILITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-cloud-job-reliability-sprint-plan.md)
- [M-CLOUD-JOB-RELIABILITY: Silent Failure Detection & Recovery](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-cloud-job-reliability.md)
- [M-CLOUD-PLUGIN-SKILLS: Cross-Project Skill Distribution via Plugin System](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-cloud-plugin-skills.md)
- [Sprint Plan: M-CLOUD-PROGRESS-TRACKING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-cloud-progress-tracking-sprint-plan.md)
- [M-CLOUD-PROGRESS-TRACKING: Cloud Execution Visibility & Cost Controls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-cloud-progress-tracking.md)
- [M-CODEGEN-REGISTRY-ONLY: Delete Legacy Stdlib, Registry-Only Runtime](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-codegen-registry-only.md)
- [M-CONTRACT-OPLOWERING-FIX: Complete OpLowering for Contract Expressions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-contract-oplowering-fix.md)
- [M-CONTRACT-PIPELINE-DX: Contract Pipeline Coverage & Developer Experience](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-contract-pipeline-dx.md)
- [M-DEBUG-ERASURE: Implement Debug Ghost Effect Erasure in Release Mode](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-debug-erasure-release-mode.md)
- [Sprint Plan: M-DEBUG-ERASURE — Debug Ghost Effect Erasure](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-debug-erasure-sprint-plan.md)
- [Sprint Plan: M-DOCPARSE-DX Stdlib & DX Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-docparse-dx-sprint-plan.md)
- [M-DOCPARSE-DX: Stdlib & DX Improvements from DocParse Feedback](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-docparse-dx.md)
- [M-GIT-GUARDRAILS: Per-Agent Git Mode for Cloud Coordinator](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-git-guardrails.md)
- [M-HARNESS-COMMIT-CONTRACT: Website Builder Commit Message & Payload Contract](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-harness-commit-contract.md)
- [Sprint Plan: M-HASH-COLLECTIONS Phase 1](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-hash-collections-phase1-sprint-plan.md)
- [M-HASH-COLLECTIONS: Hash-Based Collections & Deterministic Equality](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-hash-collections.md)
- [Sprint Plan: M-ITERATIVE-LIST — Iterative List Builtins](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-iterative-list-builtins-sprint-plan.md)
- [M-ITERATIVE-LIST: Iterative List Builtins for Large Collections](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-iterative-list-builtins.md)
- [Sprint Plan: M-PERF5 Data-Intensive Workload Performance](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-perf5-data-intensive-workloads-sprint-plan.md)
- [M-PERF5: Data-Intensive Workload Performance](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-perf5-data-intensive-workloads.md)
- [Sprint Plan: M-PERF6 Compilation & Runtime Performance](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-perf6-compilation-performance-sprint-plan.md)
- [M-PERF6: Compilation & Runtime Performance (Phase 1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-perf6-compilation-performance.md)
- [M-PERF7 Sprint Plan: DocParse Production Pipeline](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-perf7-docparse-production-pipeline-sprint-plan.md)
- [M-PERF7: DocParse Production Pipeline Optimization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-perf7-docparse-production-pipeline.md)
- [M-REST-INGESTION: REST API for Client Message Ingestion & Retrieval](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-rest-message-ingestion.md)
- [Sprint Plan: M-WASM-DICTIONARY-DISPATCH](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-wasm-dictionary-dispatch-sprint-plan.md)
- [M-WASM-DICTIONARY-DISPATCH: Fix WASM Dictionary Dispatch Bugs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_2/m-wasm-dictionary-dispatch.md)

## v0.9.1

- [Sprint Plan: M-SMT-FRAGMENT-EXPANSION-V2 — Z3 Verification Phase 2](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_1/m-smt-fragment-expansion-v2-sprint-plan.md)
- [M-SMT-FRAGMENT-EXPANSION-V2: Z3 Verification Phase 2](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_1/m-smt-fragment-expansion-v2.md)

## v0.9.0

- [Sprint Plan: M-ASYNC-IO Phase 2 — asyncExecProcess](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-async-io-process-sprint-plan.md)
- [Sprint Plan: M-ASYNC-IO Phase 3 — Subprocess Stdin Writing (ProcessHandle)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-async-io-process-stdin-sprint-plan.md)
- [M-ASYNC-IO Phase 3: Subprocess Stdin Writing (ProcessHandle)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-async-io-process-stdin.md)
- [M-ASYNC-IO Phase 2: Subprocess Stdout as StreamSource (asyncExecProcess)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-async-io-process.md)
- [Sprint Plan: M-ASYNC-IO Phase 1 — Multi-Source Event Multiplexer](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-async-io-sprint-plan.md)
- [M-ASYNC-IO: Multi-Source Event Multiplexing for std/stream](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-async-io-stream.md)
- [Sprint Plan: M-CLOUD-DISPATCH](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-dispatch-sprint-plan.md)
- [M-CLOUD-DISPATCH: Cloud Run Job Dispatch & Cloud Logging](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-dispatch.md)
- [M-CLOUD-E2E-FIXES: Cloud End-to-End Wiring Fixes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-e2e-fixes.md)
- [M-CLOUD-E2E: Cloud End-to-End Message Flow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-e2e.md)
- [M-CLOUD-ENDPOINT-AUTH: Secure Coordinator Status Endpoints](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-endpoint-auth.md)
- [Sprint Plan: M-CLOUD-HEALTH — Cloud Run HTTP Health & Status Endpoints](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-health-sprint-plan.md)
- [M-CLOUD-HEALTH: Cloud Run HTTP Health & Status Endpoints](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-health.md)
- [M-CLOUD-INFRA: GCP Cloud Infrastructure for AILANG Services](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-cloud-infra.md)
- [Sprint Plan: M-HTTP-HOOKS-CLOUD-TELEMETRY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-http-hooks-cloud-telemetry-sprint-plan.md)
- [M-HTTP-HOOKS-CLOUD-TELEMETRY: Claude Code HTTP Hooks for Cloud-Native Telemetry](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-http-hooks-cloud-telemetry.md)
- [Sprint Plan: M-MODULE-SCOPE — Per-module Environment Isolation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-module-scope-sprint-plan.md)
- [M-MODULE-SCOPE: Non-exported function name collision across modules](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-module-scope.md)
- [M-PERF-OBSERVATORY: Tiered Loading for Chain Performance](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-perf-observatory-tiered-loading.md)
- [M-PROTOCOL-SUPPORT: OpenAPI, MCP, and A2A for `ailang serve-api`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-protocol-support.md)
- [Sprint Plan: M-PUBSUB — Pub/Sub Cloud Messaging Transport](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-pubsub-messaging-sprint-plan.md)
- [M-PUBSUB: Pub/Sub Cloud Messaging Transport](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_9_0/m-pubsub-messaging.md)

## v0.8.1

- [M-CHAIN-TRANSCRIPT: Session Transcript Viewing via ailang chains](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-chain-transcript.md)
- [M-CLOUD-STORAGE: Cloud Database Migration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-cloud-storage.md)
- [Sprint Plan: M-CONTRACT-EVAL — Contract-Guided Evaluation Harness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-contract-guided-eval-sprint-plan.md)
- [M-CONTRACT-EVAL: Contract-Guided Evaluation Harness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-contract-guided-eval.md)
- [M-CONTRACTS-ASSERT: Contract-Based Preconditions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-contracts-assert-original.md)
- [M-DEV-TOOLS-AI-DOC: AI-Consumable Dev Tools Documentation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-dev-tools-ai-documentation.md)
- [M-DX-TEST-HARNESS-NIL: Inline Tests Fail with Stdlib Imports](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-dx-test-harness-stdlib-nil.md)
- [M-EVAL-CHAINS: Chains as Single Source of Truth for Agent Evals](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-eval-chains-source-of-truth.md)
- [M-EXECUTOR-IDLE-TIMEOUT: Activity-Based Idle Timeout for Executors](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-executor-idle-timeout.md)
- [M-PARSER-EXPORT: Single-Constructor ADT Cursor Bug Drops `export` Flag](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-parser-export-multiline-adt.md)
- [M-PERF3: Performance Quick Wins for 1.0.0](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-perf3-performance-quick-wins.md)
- [M-PROCESS: std/process Module for External Command Execution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-process-exec.md)
- [Sprint Plan: M-PROCESS — std/process Module](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-process-sprint-plan.md)
- [M-SEMANTIC-ENVELOPE: Multi-Aspect Semantic Embeddings for Agent Messaging](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-semantic-envelope.md)
- [M-STREAM-BIDI: Generic Bidirectional Streaming Primitives](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-stream-bidi-primitives.md)
- [Sprint Plan: M-STREAM-BIDI Phase 1 — Core WebSocket Streaming](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-stream-bidi-sprint-plan.md)
- [M-STREAM-DX: Streaming Demo DX Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-stream-dx-improvements.md)
- [Sprint Plan: M-STREAM-DX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-stream-dx-sprint-plan.md)
- [Sprint Plan: M-STREAM-PHASE2-DX — Stream Typed ADTs & DX Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-stream-phase2-dx-sprint-plan.md)
- [M-STREAM-PHASE2-DX: Stream Typed ADTs & DX Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-stream-phase2-dx.md)
- [M-VERIFY-FLOAT-CMP: Fix Panic on Float Comparisons in Contract Verification](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-verify-float-comparison-panic.md)
- [M-VERIFY: SMT Verification & Redundant Generation (Phase 1-3)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-verify-smt-verification.md)
- [Sprint Plan: M-WASM-CLOSURE-ENV](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-wasm-closure-env-sprint-plan.md)
- [M-WASM-CLOSURE-ENV: Fix Closure Environment Resolution in WASM Bridge](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-wasm-closure-env.md)
- [Sprint Plan: M-WASM-STREAM-BRIDGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-wasm-stream-bridge-sprint-plan.md)
- [M-WASM-STREAM-BRIDGE: WASM Stream Effect Handler Bridge](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_1/m-wasm-stream-bridge.md)

## v0.8.0

- [M-CONTRACTS-OPLOWERING: Apply OpLowering to Contract Expressions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-contracts-oplowering.md)
- [M-GEMINI-TRACE: Gemini CLI Trace Investigation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-gemini-trace-investigation.md)
- [M-SEM-KERNEL: AILANG as a Symbolic Reasoning Kernel](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-sem-kernel-vision.md)
- [Sprint Plan: M-SMT-BACKEND-MVP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-backend-mvp-sprint-execution.md)
- [M-SMT-BACKEND-MVP: SMT Verification Backend (Phase 1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-backend-mvp-sprint-plan.md)
- [M-SMT-BOUNDED-RECURSION: Bounded Unrolling for Recursive Function Verification](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-bounded-recursion.md)
- [Sprint Plan: M-SMT-FRAGMENT-EXPANSION Phase A — Cross-Function Calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-fragment-expansion-sprint-plan.md)
- [M-SMT-FRAGMENT-EXPANSION: Expanding the SMT Decidable Fragment](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-fragment-expansion.md)
- [Sprint Plan: M-SMT-LISTS — List Verification (Phase D)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-lists-sprint-plan.md)
- [Sprint Plan: M-SMT-RECORD-DISCOVERY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-record-discovery-sprint-plan.md)
- [M-SMT-RECORD-DISCOVERY: SMT Record Type Discovery from Bodies and Return Types](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-record-discovery.md)
- [Sprint Plan: M-SMT-RECORDS — Record Verification via SMT-LIB Datatypes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-records-sprint-plan.md)
- [Sprint Plan: M-SMT-STRINGS — String Verification (Phase B)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-smt-strings-sprint-plan.md)
- [M-TELEMETRY-HOOKS: Worktree Session Enrichment - Handoff Document](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-telemetry-hooks-handoff.md)
- [M-TRACE-EXPORT Phase 2-4: OTEL Integration, Replay, and Training Export](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-trace-export-phase2-otel-replay.md)
- [M-TRACE-EXPORT Phase 5: Instrumentation Gaps & Polish](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-trace-export-phase5-gaps.md)
- [M-TRACE-EXPORT: Execution Trace Export for AI Training](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-trace-export.md)
- [Sprint Plan: M-TRACE-EXPORT Phase 2 — OTEL Span Emission](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-trace-otel-phase2-sprint-plan.md)
- [Sprint Plan: M-TRACE-EXPORT Phase 3 — Trace Replay](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_8_0/m-trace-replay-phase3-sprint-plan.md)

## v0.7.4

- [M-CHAINS-SOURCE-OF-TRUTH Phase 3: Chain Metric Rollup](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-chains-source-of-truth-phase-3.md)
- [M-CHAINS-SOURCE-OF-TRUTH Phase 3: Chain Metric Rollup - Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-chains-source-of-truth-phase3-sprint-plan.md)
- [[Feature Name]](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-chains-source-of-truth-phase3.md)
- [Fix: Inline Tests Fail with Complex Imports](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-dx25-inline-tests-import-resolution.md)
- [Sprint Plan: Fix Inline Tests with Complex Imports](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-dx25-sprint-plan.md)
- [M-EVAL-GAP: AILANG vs Python Parity Analysis](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-eval-gap-analysis.md)
- [M-EVAL-GAP-FIXES: Address Language Gaps from v0.7.0 Eval Analysis](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-eval-gap-fixes.md)
- [M-PIPELINE-STANDALONE-EXPR: Standalone Expression Evaluation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-pipeline-standalone-expr.md)
- [Sprint Plan: M-STDLIB-GAPS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-stdlib-gaps-sprint-plan.md)
- [Design Doc: M-STDLIB-GAPS - Standard Library Gap Analysis](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_4/m-stdlib-gaps.md)

## v0.7.3

- [AILANG Demo: Invoice Processor with WebAssembly](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/ailang-demo-invoice-processor.md)
- [Sprint Plan: M-EFFECTFUL-LIST-COMBINATORS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-effectful-list-combinators-sprint-plan.md)
- [M-EFFECTFUL-LIST-COMBINATORS: Effectful map/filter/fold for std/list](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-effectful-list-combinators.md)
- [Sprint Plan: M-STDLIB-XML — XML Parsing Standard Library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-stdlib-xml-sprint-plan.md)
- [M-STDLIB-XML: XML Parsing Standard Library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-stdlib-xml.md)
- [Sprint Plan: M-STDLIB-ZIP — ZIP Archive Standard Library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-stdlib-zip-sprint-plan.md)
- [M-STDLIB-ZIP: ZIP Archive Standard Library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-stdlib-zip.md)
- [Sprint Plan: M-STRUCTURED-AI-OUTPUT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-structured-ai-output-sprint-plan.md)
- [M-STRUCTURED-AI-OUTPUT: Structured output in std/ai](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_3/m-structured-ai-output.md)

## v0.7.2

- [M-CHAINS-SOURCE-OF-TRUTH: Make `ailang chains` the Canonical Data CLI](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_2/m-chains-source-of-truth.md)
- [M-WASM-STDLIB: Embed Standard Library in WASM Binary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_2/m-wasm-stdlib.md)

## v0.7.1

- [E2E Test: Coordinator Handoff Chains - Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/e2e-handoff-test-sprint.md)
- [Hello World Feature](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/hello-world-feature.md)
- [M-CHAT-HISTORY: Claude Code Conversation History Integration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-chat-history-integration.md)
- [M-CHAT-HISTORY Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-chat-history-sprint-plan.md)
- [M-DETERMINISTIC-CHAT-LINKING: Deterministic Task-to-Chat Message Linking](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-deterministic-chat-linking.md)
- [Inline Tests Documentation & Examples (M-DX23)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-dx23-inline-tests-documentation.md)
- [M-DX24: Developer Experience Improvements - BigQuery Connector Feedback](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-dx24-developer-dx-improvements.md)
- [Sprint Plan: M-DX25 Scoped Budgets with Dual Counters & Budget Reporting](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-dx25-budget-report-sprint-plan.md)
- [M-DX25: Scoped Budgets with Dual Counters & Budget Reporting](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-dx25-budget-report.md)
- [M-HOT-RELOAD: Hot Reload for serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-hot-reload-serve-api.md)
- [Sprint Plan: M-HOT-RELOAD - Hot Reload for serve-api](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-hot-reload-sprint-plan.md)
- [M-POLY-ADT: Polymorphic ADT Type Inference with Option](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-poly-adt-option-inference.md)
- [M-POLY-ADT Sprint Plan: Fix Polymorphic ADT Constructor Types](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-poly-adt-sprint-plan.md)
- [M-SERVE-API: Auto-Serve AILANG Exports as REST API](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-serve-api-react-frontend.md)
- [Sprint Plan: M-TRACE-BRIDGE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-trace-bridge-sprint-plan.md)
- [M-TRACE-BRIDGE: Bridge OTEL Spans to TraceRegistry](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-trace-instrumentation.md)
- [M-VERIFY-CONTRACTS: Runtime Contract Enforcement (Language-Wide)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-verify-contracts.md)
- [M-WASM-REPL: Browser Module Loading for WASM REPL](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-wasm-repl-module-loading.md)
- [M-WASM-REPL Sprint Plan: Browser Module Loading](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-wasm-repl-sprint-plan.md)
- [Sprint Plan: M-WORKSPACE-ACCESS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-workspace-access-control-sprint-plan.md)
- [M-WORKSPACE-ACCESS: Multi-Workspace Access Control with Public/Private Visibility](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/m-workspace-access-control.md)
- [Sprint Plan: Test Chain Environment Propagation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/test-chain-env-propagation-sprint-plan.md)
- [Test Chain Environment Propagation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/test-chain-env-propagation.md)
- [Sprint Plan: M-TRACE-TEST - Trace Testing Framework](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/trace-test-sprint-plan.md)
- [Trace Test](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_1/trace-test.md)

## v0.7.0

- [AILANG Dogfooding: Gaps Discovered](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/GAPS_DISCOVERED.md)
- [M-EVAL-AGENT-QUEUE: Queue-Based Agent Evaluation Architecture](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/M-EVAL-AGENT-QUEUE.md)
- [Retrospective: Observability Dashboard Development](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/RETROSPECTIVE-observability-dashboard.md)
- [Concatenation Operator (`++`) Type Inference Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/concat-operator-type-inference-bug.md)
- [Evaluation Dashboard Reliability](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/eval-dashboard-reliability.md)
- [M-AI-OLLAMA Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-ai-ollama-sprint-plan.md)
- [M-AUTH Sprint Plan: Firebase Authentication & Dashboard Authorization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-auth-dashboard-firebase-sprint-plan.md)
- [M-AUTH: Firebase Authentication & Role-Based Authorization for Dashboard](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-auth-dashboard-firebase.md)
- [M-BUILTIN-SAFETY: Defensive Type Checking in Builtin Implementations](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-builtin-safety-type-checks.md)
- [M-CODEGEN-LIST-TYPE-DEFINITION: Fix Undefined List Type in Generated Code](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-codegen-list-type-definition.md)
- [M-CODEGEN-LIST-TYPE: Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-codegen-list-type-sprint-plan.md)
- [M-COLLAB-PROVIDER-STATS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-collab-provider-stats-sprint-plan.md)
- [M-COLLAB-PROVIDER-STATS: Provider & Workspace Tags and Statistics for Collaboration Hub](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-collab-provider-stats.md)
- [M-CONTROL-PLANE-INTERACTIVE-FILTERING](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-control-plane-interactive-filtering.md)
- [Sprint Plan: M-CONTROL-PLANE-V4-INTEGRATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-control-plane-v4-integration-sprint-plan.md)
- [M-CONTROL-PLANE-V4-INTEGRATION: Unified Telemetry for Agent Monitoring](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-control-plane-v4-integration.md)
- [M-CONTROL-PLANE-V4: AILANG Operations Control Plane](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-control-plane-v4.md)
- [Sprint Plan: M-COORD-ARTIFACT-DISCOVERY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-artifact-discovery-sprint-plan.md)
- [M-COORD-ARTIFACT-DISCOVERY: Fix Coordinator Skill Invocation and Artifact Discovery](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-artifact-discovery.md)
- [M-COORD-AUTO-REVISION: Automatic Agent Revision on GitHub Feedback](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-auto-revision.md)
- [Sprint Plan: M-COORD-GENERIC-WORKFLOWS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-generic-workflows-sprint-plan.md)
- [M-COORD-GENERIC-WORKFLOWS: Configurable Agent Workflows](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-generic-workflows.md)
- [M-COORD-HUMAN-LOOP Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-human-loop-sprint-plan.md)
- [M-COORD-HUMAN-LOOP: Human-in-the-Loop Coordinator Workflow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-human-loop.md)
- [Sprint Plan: M-COORD-TASKCHAIN-TESTS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-taskchain-tests-sprint-plan.md)
- [M-COORD-TASKCHAIN-TESTS: Add TaskChain Test Coverage](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-taskchain-tests.md)
- [M-COORD-UI-APPROVALS: Dashboard Coordinator Approval Workflow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coord-ui-approvals.md)
- [M-COORDINATOR: Always-On Autonomous Development Daemon](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coordinator-always-on-daemon.md)
- [M-COORDINATOR-TEST-WORKFLOW: Simple Coordinator Test File Creation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-coordinator-test-workflow.md)
- [Sprint Plan: M-DASHBOARD-APPROVAL-INTEGRATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-dashboard-approval-integration-sprint-plan.md)
- [M-DASHBOARD-APPROVAL-INTEGRATION: Complete Dashboard Coordinator Approval Workflow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-dashboard-approval-integration.md)
- [M-DASHBOARD-CLI: Dashboard API CLI Commands](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-dashboard-cli.md)
- [M-DASHBOARD-DOGFOODING: AILANG Dashboard Integration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-dashboard-dogfooding.md)
- [M-DB-CLEANUP: Database Schema Cleanup and Consolidation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-db-cleanup.md)
- [Sprint Plan: M-DEPRECATE-AILANG-AGENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-deprecate-ailang-agent-sprint-plan.md)
- [M-DEPRECATE-AILANG-AGENT: Deprecate Standalone Agent Binary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-deprecate-ailang-agent.md)
- [Sprint Plan: M-DX24 - Developer Experience Improvements from BigQuery Connector Feedback](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-dx24-sprint-plan-implementation.md)
- [M-DX24 Sprint Plan: Developer Experience Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-dx24-sprint-plan.md)
- [M-EMBED: Generic AILANG Embedding API](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-embed-go-ailang-bridge.md)
- [M-AI-OLLAMA: Unified Ollama Provider for Local Models](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-eval-ollama-local-models.md)
- [M-EXECUTOR-TEST: Comprehensive Test Coverage for Multi-Executor System](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-executor-test-coverage.md)
- [M-GAP1: Fix Teaching Prompt Lambda Syntax](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap1-teaching-prompt-lambda-syntax.md)
- [M-GAP2: Fix Final Expression Lambda Arity Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap2-lambda-arity-path-dependent-bug.md)
- [Sprint Plan: M-GAP2 Fix Path-Dependent Lambda Arity Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap2-lambda-arity-sprint-plan.md)
- [Sprint Plan: M-GAP2 Final Expression Lambda Arity Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap2-sprint-plan.md)
- [Sprint Plan: M-GAP4 - Record Width Subtyping via Row Polymorphism](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap4-record-width-subtyping-sprint.md)
- [M-GAP4: Record Width Subtyping via Row Polymorphism](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap4-record-width-subtyping.md)
- [Sprint Plan: M-GAP5 - Add `repeat` to std/string](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap5-stdlib-repeat-sprint-plan.md)
- [M-GAP5: Add `repeat` to std/string](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap5-stdlib-repeat.md)
- [Sprint Plan: M-GAP6 - Add maximum/minimum to std/list](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap6-stdlib-maximum-sprint-plan.md)
- [M-GAP6: Add `maximum` and `minimum` to std/list](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-gap6-stdlib-maximum.md)
- [M-GENERIC-PIPELINE: Config-Driven Agent Pipelines](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-generic-pipeline.md)
- [Sprint Plan: M-JSON-HELPERS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-json-helpers-sprint-plan.md)
- [M-JSON-HELPERS: Convenience Functions for JSON Access](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-json-helpers.md)
- [Sprint Plan: M-MSG-ROUTING - Message Routing DX Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-msg-routing-sprint-plan.md)
- [Sprint Plan: M-OPENAI-RESPONSES-API Completion](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-openai-responses-api-completion-sprint.md)
- [Sprint Plan: M-OPENAI-RESPONSES-API](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-openai-responses-api-sprint.md)
- [M-OPENAI-RESPONSES-API: OpenAI Responses API & Agent Module](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-openai-responses-api.md)
- [M-OTEL-CROSS-PROCESS: Cross-Process Trace Linking](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-otel-cross-process-linking.md)
- [Sprint Plan: M-OTEL-CROSS-PROCESS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-otel-cross-process-sprint-plan.md)
- [M-OTEL-DASHBOARD Implementation Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-otel-dashboard.md)
- [Sprint Plan: M-OTEL-ENHANCED-TRACING-DX](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-otel-enhanced-tracing-dx-sprint-plan.md)
- [M-OTEL-ENHANCED-TRACING-DX: Human-Friendly Tracing for Debugging](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-otel-enhanced-tracing-dx.md)
- [M-OTEL-EXTENDED: Extended OpenTelemetry Instrumentation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-otel-extended-instrumentation.md)
- [M-OTEL-EXTENDED Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-otel-extended-sprint-plan.md)
- [Parser Infinite Loop Guard](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-parser-infinite-loop-guard.md)
- [Sprint Plan: M-PARSER-LOOP - Parser Infinite Loop Guard](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-parser-loop-sprint-plan.md)
- [Sprint Plan: M-POLY-ARITH - Fix Polymorphic Arithmetic Operators](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-poly-arithmetic-fix-sprint-plan.md)
- [M-POLY-ARITH: Fix Polymorphic Arithmetic Operators in Lambdas](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-poly-arithmetic-fix.md)
- [M-SCRIPT-INVOKE Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-script-invoke-sprint-plan.md)
- [M-SCRIPT-INVOKE: Deterministic Script Execution for Agent Workflows](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-script-invoke.md)
- [M-SESSION-WORKSPACE: Claude Code Rich Telemetry via Hooks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-session-workspace-hooks.md)
- [Sprint Plan: M-STDLIB-DATETIME](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-stdlib-datetime-sprint-plan.md)
- [M-STDLIB-DATETIME: Date and Time Standard Library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-stdlib-datetime.md)
- [Sprint Plan: String Reverse Builtin (`_string_reverse`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-string-reverse-sprint-plan.md)
- [String Reverse Builtin (`_string_reverse`)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-string-reverse.md)
- [M-TASK-HIERARCHY Follow-ups](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-task-hierarchy-followups.md)
- [M-TASK-HIERARCHY: Task-to-Trace Linking](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-task-hierarchy-linking.md)
- [M-TASK-HIERARCHY Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-task-hierarchy-sprint-plan.md)
- [Sprint Plan: M-TRANSCRIPT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-transcript-sprint-plan.md)
- [M-TRANSCRIPT: Unified Conversation History & Feedback Loop](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/m-transcript-unified-conversation-history.md)
- [Observatory Architecture](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/observatory-architecture.md)
- [AILANG v0.6.3 Bug Fixes](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_7_0/v0_6_3-bug-fixes.md)

## v0.6.2

- [Sprint Plan: DX-17 Phase 2 - Normalize TList to TApp](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/dx-17-phase2-sprint-plan.md)
- [DX-17 Phase 2: Normalize TList to TApp at Parse Time](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/dx-17-phase2-tlist-normalization.md)
- [M-BUG-EFFECT-CHECKER-CONFLATION: Effect Checker Incorrectly Requires IO for Pure Functions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-bug-effect-checker-conflation.md)
- [Sprint Plan: M-BUG-EFFECT-CHECKER-CONFLATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-bug-effect-checker-sprint-plan.md)
- [Sprint Plan: M-CAPABILITY-BUDGETS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-capability-budgets-sprint-plan.md)
- [M-CAPABILITY-BUDGETS: Resource-Bounded Effects](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-capability-budgets.md)
- [M-CODEGEN-BOOL-ASSERTIONS: Type assertions for boolean contexts in Go codegen](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-codegen-bool-assertions.md)
- [M-CODEGEN-DICTIONARIES Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-codegen-dictionaries-sprint-plan.md)
- [M-CODEGEN-DICTIONARIES: Generate Type Class Dictionary Implementations for Go](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-codegen-dictionaries.md)
- [M-CODEGEN-VALUE-TYPES: Size-Based Pointer vs Value Strategy](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-codegen-value-types.md)
- [Sprint Plan: M-COORD-APPROVALWATCHER-OBSERVABILITY](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coord-approvalwatcher-observability-sprint-plan.md)
- [M-COORD-APPROVALWATCHER-OBSERVABILITY: ApprovalWatcher Debug and Observability](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coord-approvalwatcher-observability.md)
- [M-COORD-GITHUB-AUTO-ROUTING Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coord-github-auto-routing-sprint-plan.md)
- [M-COORD-GITHUB-AUTO-ROUTING: GitHub-Driven Autonomous Workflow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coord-github-auto-routing.md)
- [Sprint Plan: M-COORD-GITHUB-AUTO-ROUTING Completion](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coord-github-complete-sprint-plan.md)
- [Sprint Plan: M-COORD-STABLE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coord-stable-sprint-plan.md)
- [M-COORD-STABLE: Coordinator Daemon Stability & Agent Collaboration Foundation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coord-stable.md)
- [M-COORD-FEEDBACK Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coordinator-feedback-loop-sprint-plan.md)
- [M-COORD-FEEDBACK: Coordinator Executor Feedback Loop](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coordinator-feedback-loop.md)
- [M-COORDINATOR-QUESTION-MODE: Read-Only Execution for Questions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-coordinator-question-mode.md)
- [M-DX11 Phase 2: Type Checker Debug Event Emission](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-dx11-phase2-debug-events.md)
- [M-DX11 Phase 2 Sprint Plan: Debug Event Emission](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-dx11-phase2-sprint-plan.md)
- [M-DX17-LIST-NORMALIZATION-BUG: List[T] Not Normalized to Lowercase](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-dx17-list-normalization-bug.md)
- [M-DX19: Auto-Derive Eq for ADT Types](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-dx19-auto-derive-eq.md)
- [M-DX19 Sprint Plan: Auto-Derive Eq for ADT Types](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-dx19-sprint-plan.md)
- [M-DX22 Sprint Plan: ADT Constructor Resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-dx22-adt-constructor-resolution-sprint-plan.md)
- [M-DX22: Go Codegen - ADT Constructor Resolution Ambiguity](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-dx22-adt-constructor-resolution.md)
- [M-GITHUB-USER-OVERRIDE: GitHub Account Override Flag](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-github-user-override.md)
- [M-OTEL: OpenTelemetry OTLP Integration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-otel-integration.md)
- [M-OTEL Sprint Plan: OpenTelemetry OTLP Integration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-otel-sprint-plan.md)
- [Sprint Plan: M-PATTERN-GUARDS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-pattern-guards-sprint-plan.md)
- [M-PATTERN-GUARDS: Pattern Guard Evaluation in Codegen](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-pattern-guards.md)
- [M-RECORD-PATTERNS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-record-patterns-sprint-plan.md)
- [M-RECORD-PATTERNS: Record Pattern Matching](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_2/m-record-patterns.md)

## v0.6.1

- [M-BUG: List Length Returns Sum Instead of Count](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-bug-list-length-returns-wrong-value.md)
- [Sprint Plan: M-BUG-LIST-LENGTH - Resolution Documentation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-bug-list-length-sprint-plan.md)
- [Sprint Plan: M-CODEGEN-ADT-DOUBLE-PAREN](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-codegen-adt-double-paren-sprint-plan.md)
- [M-CODEGEN-ADT-DOUBLE-PAREN: Fix Empty Double-Paren ADT Constructor Calls](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-codegen-adt-double-paren.md)
- [Sprint Plan: M-DX Check Directory Support](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx-check-directory-sprint-plan.md)
- [M-DX: Add Directory Support to `ailang check`](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx-check-directory-support.md)
- [M-DX16: Inline Record Literals in Match Arms](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx16-inline-record-match-arms.md)
- [M-DX16 Sprint Plan: Inline Record Literals in Match Arms](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx16-sprint-plan.md)
- [M-DX17: Go Codegen - ConcatList Undefined + Closure Variable Scoping](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx17-codegen-concatlist-closure-scoping.md)
- [M-DX18: Go Codegen - Non-Exported Function Namespacing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx18-codegen-function-namespacing.md)
- [M-DX20: Wildcard Pattern Type Inference in List Patterns](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx20-wildcard-pattern-inference.md)
- [M-DX21: Show Stdlib Version Warning Once Per Session](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-dx21-stdlib-version-warning-once.md)
- [M-ENV-TYPE Sprint Plan: Fix EnvError Type Parameter Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-env-type-parameter-bug-sprint-plan.md)
- [M-ENV-TYPE: Fix std/env EnvError Type Parameter Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-env-type-parameter-bug.md)
- [M-EXEC-GEMINI Sprint Plan: Gemini CLI Executor Implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-exec-gemini-sprint-plan.md)
- [M-EXEC: Multi-Executor Support for AI Coding Agents](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-exec-multi-executor-support.md)
- [M-LETREC-SCOPING: Fix Letrec Recursive Binding Scope Regression](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-letrec-scoping-regression.md)
- [Sprint Plan: M-LETREC-SCOPING Fix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-letrec-scoping-sprint-plan.md)
- [M-VERIFY: Runtime Contract Checks (Phase 0 + 0.5)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-verify-runtime-contracts.md)
- [Sprint Plan: M-VERIFY Phase 0 + 0.5 - Contract Infrastructure & Runtime Checks](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_1/m-verify-sprint1-plan.md)

## v0.6.0

- [DX-15: Shared Memory + Near-Duplicate Caching MVP](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/DX-15-semantic-caching-MVP.md)
- [DX-16: SharedIndex — Deterministic Semantic Retrieval for SharedMem](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/dx-16-shared-index-deterministic-retrieval.md)
- [Sprint Completion Report: DX-16 SharedIndex — Deterministic Semantic Retrieval](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/dx-16-sprint-completion-report.md)
- [DX-17: TList/TApp Type Unification - Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/dx-17-sprint-plan.md)
- [DX-17: TList/TApp Type Unification Bug (Phase 1)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/dx-17-tlist-tapp-unification.md)
- [M-CODEGEN-UNIFIED-SLICE-CONVERTERS: Complete Typed Slice Conversion](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-codegen-unified-slice-converters.md)
- [M-DOC-SEM: Lazy Embeddings for Neural Doc Search](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-doc-sem-lazy-embeddings.md)
- [Sprint Plan: M-DOC-SEM Lazy Embeddings for Neural Doc Search](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-doc-sem-sprint-plan.md)
- [M-DOCS-ACCURACY: Website Documentation Accuracy Update](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-docs-accuracy-website-update.md)
- [Sprint Plan: M-DX11-DEBUG-TYPES-CLI (Type Inference Debug CLI)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-dx11-debug-types-cli-sprint-plan.md)
- [M-DX11-DEBUG-TYPES-CLI: Type Inference Debug CLI](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-dx11-debug-types-cli.md)
- [Sprint Plan: M-DX11-TYPE-PROVENANCE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-dx11-type-provenance-sprint-plan.md)
- [M-DX11-TYPE-PROVENANCE: Type Origin Tracking](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-dx11-type-provenance.md)
- [M-DX27: Fix Invalid Bool Type Assertion in Nested Match](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-dx27-bool-match-type-assertion.md)
- [M-DX29: Fix Nested ADT Type in Option Pattern Match](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-dx29-option-nested-adt-type.md)
- [M-DX30: Add Missing EqString Runtime Helper](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-dx30-eqstring-runtime.md)
- [M-JSON-ACCESSORS: Enable JSON Accessor Functions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-json-accessors-enabled.md)
- [M-MSG-SEMANTIC: Semantic Search + Safe Deduplication for AILANG Messages](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-msg-semantic-caching.md)
- [M-MSG-SEMANTIC Sprint Plan: Semantic Search for AILANG Messages](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-msg-semantic-sprint-plan.md)
- [M-RT1: List Pattern Match Return Value Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-rt1-list-pattern-return-bug.md)
- [Sprint Plan: M-TYPENAME-NESTED-PROPAGATION](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-typename-nested-propagation-sprint.md)
- [M-TYPENAME-NESTED-PROPAGATION: TypeName Propagation to Nested Record Literals](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/m-typename-nested-propagation.md)
- [Semantic Caching: Implementation Status (v0.5.11)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_6_0/semantic-caching-complete.md)

## v0.5.11

- [Semantic Caching: Future Work (v0.6.0+)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_11/semantic-caching-future.md)

## v0.5.10

- [Codegen Bug Pattern Analysis: v0.5.10](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/codegen-bug-pattern-analysis.md)
- [M-CODEGEN-ADT-TYPE-ASSERT: Fix Invalid Type Assertions on ADT Constructor Results](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-codegen-adt-type-assert.md)
- [M-CODEGEN-CROSS-MODULE: Cross-Module Function Calls Use _impl](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-codegen-cross-module-impl.md)
- [M-CODEGEN-LIST: Flatten List Literals and Bool Matches](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-codegen-list-flatten.md)
- [Sprint Plan: M-CODEGEN-LIST - Flatten List Literals and Bool Matches](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-codegen-list-sprint-plan.md)
- [M-CODEGEN-NESTED-RECORD-TYPE: Fix Nested Record Type Selection](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-codegen-nested-record-type.md)
- [M-CODEGEN-RECORD-TYPENAME-PRESERVATION: Fix TypeName Loss During Substitution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-codegen-record-typename-preservation.md)
- [M-CODEGEN-TUPLE: Tuple Pattern Matching in Go Codegen](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-codegen-tuple-pattern.md)
- [M-CROSS-MODULE-RECORD-UNIFICATION: Fix Type Unification for Cross-Module Nested Record Fields](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-cross-module-record-unification.md)
- [Sprint Plan: M-DX11-CYCLES (Type Graph Cycle Detection)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-dx11-cycles-sprint-plan.md)
- [M-DX11-CYCLES: Type Graph Cycle Detection Command](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-dx11-cycles.md)
- [M-DX11: Type Inference Debugging Tools](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-dx11-type-inference-debugging.md)
- [Sprint Plan: M-DX11-TYPE-REPORT (Type Inference Debug Primitive)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-dx11-type-report-sprint-plan.md)
- [M-FIX-FLOAT-OP: Float Operator Dispatch in Pure Functions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-fix-float-operator-dispatch.md)
- [Fix Type Application in Return Type Annotations (Option[T])](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-fix-option-type-annotation.md)
- [String Conversion Functions (floatToStr, intToStr)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-string-conversion.md)
- [M-UNIFIED-AI-PROVIDERS: Unified AI Provider Architecture](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/m-unified-ai-providers.md)
- [Sprint Plan: M-UNIFIED-AI-PROVIDERS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_10/sprint-unified-ai-providers.md)

## v0.5.9

- [M-CODEGEN-FLAT-IF-ELSE: Flatten Nested Closure Chains in If-Else Codegen](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-codegen-flat-if-else.md)
- [M-CODEGEN: Array Runtime Typed Slice Support](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-codegen-getopt-typed-slices.md)
- [M-CODEGEN-OPTION-RUNTIME-HELPERS: Fix GetOpt to Return *Option Instead of Map](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-codegen-option-runtime-helpers.md)
- [M-CODEGEN-POINTER-RETURN-TYPES: Fix Type Assertion Failures for Record Returns](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-codegen-pointer-return-types.md)
- [M-CODEGEN-STDLIB-MATH: Go Codegen Missing std/math Function Definitions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-codegen-stdlib-math.md)
- [M-CODEGEN-V2: Flat Go Code Generation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-codegen-v2-flat-output.md)
- [Sprint Plan: M-CODEGEN-V2 - Flat Go Code Generation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-codegen-v2-sprint-plan.md)
- [M-DX11: Cyclic Type Diagnostics & Hang Prevention](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-dx11-cyclic-type-diagnostics.md)
- [Sprint Plan: M-DX11 Cyclic Type Diagnostics](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-dx11-sprint-plan.md)
- [Sprint Plan: M-DX11-TRAVERSE - Safe Type Traversal Library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-dx11-traverse-sprint.md)
- [M-DX11-TRAVERSE: Safe Type Traversal Library](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-dx11-traverse.md)
- [M-FIX-FLOAT-OP: Complete Fix Summary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-fix-float-op-summary.md)
- [M-FIX-IF-ELSE-LET: Better Error for Let in If-Else Branches](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-fix-if-else-let-block.md)
- [M-FIX-NESTED-RECORD-LIST: Nested Record List Type Inference Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-fix-nested-record-list.md)
- [M-MSG-GITHUB: GitHub Issues Backend for Messaging System](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-msg-github-issues-backend.md)
- [Sprint Plan: M-MSG-GITHUB - GitHub Issues Backend](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_9/m-msg-github-sprint-plan.md)

## v0.5.8

- [Sprint Plan: M-BUGFIX v0.5.8 Bug Fix Sprint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-bugfix-sprint-plan.md)
- [M-CODEGEN-BLANK: Fix Blank Identifier and Return Type Codegen Bugs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-codegen-blank-identifier.md)
- [M-CODEGEN-BOOL-SLICE: Add Bool Slice Converter](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-codegen-bool-slice.md)
- [M-CODEGEN-LIST-CONCAT: Add List Concatenation Runtime Helper](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-codegen-list-concat.md)
- [M-CODEGEN-TYPE-ASSERTIONS: Fix _impl Functions Calling Typed Exports](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-codegen-type-assertions.md)
- [M-CODEGEN-TYPED-PARAMS: Fix Typed Parameters Becoming interface{}](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-codegen-typed-params.md)
- [M-CODEGEN-ZERO-ARG: Fix Zero-Arg Function Code Generation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-codegen-zero-arg.md)
- [M-PERF1: Effect Checker Performance for Large Array Literals](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-perf1-effect-checker-large-arrays.md)
- [M-PERF2: Cyclic Type Traversal Hang - Post-Mortem Analysis](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-perf2-cyclic-type-hang-postmortem.md)
- [M-PERF2: Operator Lowering Hang on Complex Modules](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-perf2-operator-lowering-hang.md)
- [M-TYPE-ALIAS: Type Alias Expansion in ADT Variant Parameters](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_8/m-type-alias-unification.md)

## v0.5.7

- [M-CODEGEN-TYPED-SLICES: Runtime List Functions for Typed Slices](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_7/m-codegen-typed-slices.md)
- [M-DX11: Better Stdlib Discovery for AI Agents](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_7/m-dx11-stdlib-discovery.md)
- [typesIdentical Performance Bug (Large Records)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_7/types-identical-performance.md)

## v0.5.6

- [M-EVAL-GUARD: Eval Process Guardrails & Orphan Detection](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_6/m-eval-process-guardrails.md)
- [M-MSG: Agent Messaging System Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_6/m-msg-agent-messaging-improvements.md)
- [M-MSG Sprint Plan: Agent Messaging System Rewrite](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_6/m-msg-sprint-plan.md)
- [M-TYPE1: Array/TArray Type Unification Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_6/m-type1-array-tarray-unification.md)
- [M-TYPE1 Sprint Plan: Array/TArray Type Unification Bug Fix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_6/m-type1-sprint-plan.md)

## v0.5.5

- [M-DX23: Typed Function Signatures](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_5/m-dx23-typed-function-signatures.md)
- [M-DX24: Typed Function Bodies](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_5/m-dx24-typed-function-bodies.md)
- [M-DX25: Typed Let Bindings](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_5/m-dx25-typed-let-bindings.md)
- [M-DX26: Typed Wrapper Architecture](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_5/m-dx26-typed-wrapper-architecture.md)

## v0.5.4

- [M-DX17: Integer Literals Generated as int Instead of int64](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_4/m-dx17-int-literals-int64.md)
- [M-DX18: RecordAccess Uses Map Syntax on Typed Structs](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_4/m-dx18-recordaccess-typed-structs.md)
- [M-DX22: Auto-Generate ADT Slice Converters](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_4/m-dx22-adt-slice-converters.md)

## v0.5.3

- [M-DX11: Named ADT Constructor Fields for Go Codegen](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_3/m-dx11-named-adt-fields.md)
- [Sprint Plan: M-DX11 Relaxed Module Matching](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_3/m-dx11-sprint-plan.md)
- [Sprint Plan: M-DX12 Typed World Boundary Marshalling](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_3/m-dx12-sprint-plan.md)
- [M-DX12: Typed World Boundary Marshalling](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_3/m-dx12-typed-adt-slices.md)

## v0.5.2

- [M-DX11: Relaxed Module Matching](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_2/m-dx11-relaxed-module-matching.md)
- [M-GAME-B Phase 2: Complete Go Codegen for Game Modules](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_2/m-game-b-phase2-go-codegen-SUPERSEDED.md)
- [M-GAME-B Phase 2 Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_2/m-game-b-phase2-sprint-plan.md)

## v0.5.0

- [M-AGENT-PROTOCOL: Agent-to-Agent Communication Protocol](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-AGENT-PROTOCOL.md)
- [M-EVAL-AGENT: Multi-Agent Eval Benchmark Suite](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-EVAL-AGENT.md)
- [M-GAME-A: Go Codegen Foundation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-GAME-A-go-codegen-foundation.md)
- [M-GAME-B: Effects for Games](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-GAME-B-effects-for-games.md)
- [M-GAME-C: Compiler UX & Extern Functions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-GAME-C-compiler-ux-extern.md)
- [M-GAME-D: Sim Example & Integration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-GAME-D-sim-example.md)
- [M-GAME-E1: Debug Effect (Foundational Trace Substrate)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-GAME-E1-debug-effect.md)
- [M-GAME-E2: AI Effect (General-Purpose AI Oracle)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-GAME-E2-ai-effect.md)
- [Sprint Plan: M-GAME-ENGINE - Game Support Enablement](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/M-GAME-ENGINE-sprint-plan.md)
- [AILANG Consumer Contract v0.5.x](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/consumer-contract-v0.5.md)
- [Consumer Contract Gap Analysis](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/contract-gap-analysis.md)
- [gameengine](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/gameengine.md)
- [Sprint Plan: M-BUG-FIXES (TVar2 List Pattern + ADT Test Harness)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/m-bug-fixes-sprint-plan.md)
- [M-BUG-NESTED-RECORD-ANF: ANF Completion for Let RHS](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_5_0/m-bug-nested-record-anf.md)

## v0.4.8

- [Sprint Plan: M-BUG-LOCAL-IMPORTS - Fix Local Module Import Resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_8/m-bug-local-imports-sprint-plan.md)
- [M-BUG-LOCAL-IMPORTS: Fix Local Module Import Resolution](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_8/m-bug-local-imports.md)
- [Sprint Plan: M-BUG-RECORD-UPDATE-INFERENCE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_8/m-bug-record-update-inference-sprint-plan.md)
- [M-BUG-RECORD-UPDATE-INFERENCE: Fix Record Update Type Inference](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_8/m-bug-record-update-inference.md)
- [Sprint Plan: M-BUG-RECURSION-DEPTH](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_8/m-bug-recursion-depth-sprint-plan.md)
- [M-BUG-RECURSION-DEPTH: Fix Unexpected Recursion Depth Overflow](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_8/m-bug-recursion-depth.md)
- [M-IMPORT-ALIASING: Module and Symbol Aliasing](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_8/m-import-aliasing.md)

## v0.4.7

- [Core Program Evaluation for Inline Tests](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_7/m-testing-inline-core-evaluation.md)
- [M-TESTING-INLINE: Core Evaluation Fix - Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_7/m-testing-inline-sprint-plan.md)

## v0.4.6

- [String split() Implementation Summary (v0.4.6)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_6/M-DX11-STRING-SPLIT-IMPLEMENTATION-REPORT.md)
- [M-LANG-CLI-ARGS Sprint Completion Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_6/M-LANG-CLI-ARGS-SPRINT-COMPLETION.md)
- [Sprint Plan: M-LANG-CLI-ARGS (v0.4.6)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_6/M-LANG-CLI-ARGS-SPRINT-PLAN.md)
- [M-LANG-CLI-ARGS: Command-Line Arguments Access](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_6/M-LANG-CLI-ARGS.md)
- [M-DX10: Complete S-CALL0 and Unit-Argument Model](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_6/m-dx10-nullary-function-calls.md)
- [M-DX11: String Split Builtin](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_6/m-dx11-string-split-builtin.md)
- [UI Collaboration Hub - Human-AI Orchestration Interface](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_6/ui-collaboration-hub.md)

## v0.4.5

- [Sprint Plan: M-BUG-NULLARY - Nullary Constructor Pattern Matching Fix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_5/M-BUG-NULLARY-sprint-plan.md)
- [Agent Execution Integration](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_5/agent-execution-integration.md)
- [Nullary Constructor Pattern Matching Bug](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_5/nullary-constructor-pattern-matching-bug.md)

## v0.4.3

- [M-SOUNDNESS Effect Checking Implementation - Completion Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_3/M-SOUNDNESS-COMPLETION-REPORT.md)
- [Sprint Plan: M-SOUNDNESS Effect Checking Implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_3/SPRINT_PLAN_M-SOUNDNESS.md)
- [M-SOUNDNESS: Effect Checking for Entry Module Prelude](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_3/m-soundness-effect-checking-prelude.md)

## v0.4.0

- [monomorphization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_4_0/monomorphization.md)

## v0.3.25

- [M-BUG: stdlib uses reserved keyword `exists` as function name](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_25/m-bug-stdlib-reserved-keyword.md)

## v0.3.23

- [M-JSON-ENCODE: Implement Missing JSON Encode Builtin](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_23/M-JSON-ENCODE-BUILTIN.md)
- [M-JSON-ENCODE Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_23/M-JSON-ENCODE-sprint-plan.md)

## v0.3.22

- [Sprint Plan: M-EVAL-HTTP - Fix HTTP/JSON Syntax Errors (75% AILANG Failure Rate)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_22/M-EVAL-HTTP-FIX-sprint-plan.md)

## v0.3.20

- [M-CLAUDE-CODE-HEADLESS Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_20/M-CLAUDE-CODE-HEADLESS-sprint-plan.md)
- [M-CLAUDE-CODE-INTEGRATION: Hooks & Inbox (Phases 1-2)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_20/M-CLAUDE-CODE-INTEGRATION-HOOKS.md)
- [M-CLAUDE-CODE-INTEGRATION: Document Split](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_20/M-CLAUDE-CODE-INTEGRATION.md)

## v0.3.18

- [M-DX4 Sprint Plan: CoreTypeInfo Completeness (REFINED)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_18/M-DX4-SPRINT-PLAN-REFINED.md)
- [Sprint Plan: M-DX4 CoreTypeInfo Population Gaps](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_18/M-DX4-SPRINT-PLAN.md)
- [M-DX4: CoreTypeInfo Completeness & Type-Guided Lowering](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_18/m-dx4-coretypeinfo-completeness.md)

## v0.3.17

- [AILANG: Compilation Failures](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_17/20251022_compile_error_ailang_compilation_failures.md)
- [Sprint Plan: M-COMPILE-ERROR - Enhanced Error Messages for AI Code Generation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_17/M-COMPILE-ERROR-SPRINT.md)

## v0.3.16

- [M-DX2: Operator Development Experience Improvements - COMPLETE ✅](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/M-DX2-COMPLETE.md)
- [M-DX2 Milestone 1: Type-Guided Lowering - COMPLETE ✅](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/M-DX2-M1-COMPLETE.md)
- [M-DX2 Milestone 2: Core IR Helpers - COMPLETE ✅](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/M-DX2-M2-COMPLETE.md)
- [M-DX2 Milestone 3: Debug CLI - COMPLETE ✅](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/M-DX2-M3-COMPLETE.md)
- [M-DX2 Milestone 4: Better Runtime Errors - COMPLETE ✅](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/M-DX2-M4-COMPLETE.md)
- [Lambda Expressions Example Refactor](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/lambda-expressions-example-refactor.md)
- [List Concatenation Operator Fix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/list-concatenation-operator-fix.md)
- [M-EVAL Round-Robin: Better Parallel Distribution Across Model Providers](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_16/m-eval-round-robin.md)

## v0.3.15

- [M-DX9: Parser Developer Experience Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_15/m-dx9-parser-developer-experience.md)

## v0.3.14

- [🛡️ Bulletproof Regression Guard System - COMPLETE](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_14/BULLETPROOF_SUMMARY.md)
- [M-LANG: JSON Decode Implementation (v0.3.14)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_14/M-LANG-JSON-DECODE.md)
- [Agent Inbox - Quick Reference](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_14/QUICK_REFERENCE.md)
- [Agent Inbox Message Acknowledgment System](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_14/agent-inbox-acknowledgment.md)
- [SessionStart Hook for Agent Inbox](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_14/agent-inbox-sessionstart-hook.md)
- [List Pattern Spread Syntax](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_14/list_pattern_spread.md)
- [Tier 0 Completion Summary - v0.3.14](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_14/tier0_completion_summary.md)

## v0.3.10

- [M-DASH: Eval Dashboard Reliability](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_10/M-DASH.md)
- [M-DX1: Developer Experience Improvements](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_10/M-DX1_developer_experience.md)
- [M-EVAL-LOOP: Self-Improving AI Feedback Loop](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_10/M-EVAL-LOOP_self_improving_feedback.md)
- [1. Rebuild (every time)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_10/m-dx1-builtin-migration.md)
- [M-DX1 Day 3: Polish & Migration (v0.3.10+)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_10/m-dx1-day3-polish.md)
- [M-DX1 Future Polish (v0.3.15+)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_10/m-dx1-future-polish.md)
- [M-LANG: Implement `show()` Builtin Function](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_10/m-lang-show-function.md)

## v0.3.9

- [AI Agent Calls: HTTP Headers + JSON Support](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_9/20251015_ai_agent_calls.md)
- [M-JSON: JSON Convenience Builders](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_9/m-json-convenience-builders.md)

## v0.3.6

- [Design Doc Deduplication: Implementation Summary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_6/DEDUP_IMPLEMENTATION.md)
- [Enhancement: Design Doc Deduplication & Merging](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_6/ENHANCEMENT_dedup_design_docs.md)
- [AI Eval → Design Doc Generation: Implementation Summary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_6/IMPLEMENTATION_SUMMARY.md)
- [Prompt suggested:](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_6/ai_usability_improvements_v0_3_6.md)

## v0.3.5

- [AI Usability Assessment: Is AILANG "The Language AIs Prefer"?](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_5/ai_usability_assessment.md)
- [v0.3.5: Functional Completeness Sprint](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_5/v0_3_5_functional_completeness.md)

## v0.3.2

- [3 2 roadmap](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_2/3_2_roadmap.md)
- [design 3 2](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_2/design_3_2.md)
- [AILANG v3.2 Phase 1 Implementation Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_2/implementation_report.md)

## v0.3.0

- [M-R4: Recursion Support](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_0/M-R4_recursion.md)
- [M-R5: Records & Row Polymorphism](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_0/M-R5_records.md)
- [M-R7: Type System Fixes (Integral & Float Comparison)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_0/M-R7_type_fixes.md)
- [M-R8: Block Expressions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_0/M-R8_block_expressions.md)
- [M-EVAL-CAPS: Capability Specification in Benchmark YAML](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_0/m-eval-caps-capability-spec.md)
- [M-EVAL: AI Usability Benchmarking Harness](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_0/m_eval_ai_benchmarking.md)
- [v0.3.0 Implementation Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3_0/v0_3_0_implementation_plan.md)

## v0.3

- [AILANG v0.3.3: Float Equality OpLowering Fix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/20251010_float_equality_oplowering_fix.md)
- [Add `letrec` Syntax for Recursive Lambdas](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/20251013_letrec_surface_syntax.md)
- [AILANG v0.3.4+ Strategic Direction - Implementation Audit](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/20251013_next_steps_audit.md)
- [Audit Report: 20251013_next_steps_audit.md Status](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/20251013_next_steps_audit_COMPLETED.md)
- [Numeric Coercion for Mixed-Type Arithmetic](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/20251013_numeric_coercion.md)
- [v0.3.11 Critical Regression Fix Summary](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/202510_regression_fix.md)
- [Float Equality Bug - Investigation & Resolution Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/FLOAT_EQUALITY_INVESTIGATION_2025-10-10.md)
- [M-R5b: Record Extension & Update Syntax](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/M-R5b_record_extension.md)
- [M-R6: Clock & Net Effects](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/M-R6_clock_net_effects.md)
- [M-REPL0: REPL Basic Stabilization](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/M-REPL0_basic_stabilization.md)
- [Dashboard Workflow Improvements (v0.3.12)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/dashboard-workflow-improvements.md)
- [PYTHON: Runtime Errors [RESOLVED]](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_3/python_runtime_errors_RESOLVED.md)

## v0.2.0

- [M-P1: Parser Baseline - COMPLETED ✅](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-P1.md)
- [M-P2 Implementation Progress Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-P2-progress.md)
- [M-P2: ADT Syntax + Tuples - 5-Day Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-P2.md)
- [M-P3: Pattern Matching Foundation (Phase 3.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-P3.md)
- [M-P4: Effect System (Type-Level Only) - 4 Days](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-P4.md)
- [M-P5: Pattern Matching in Function Bodies - Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-P5_PATTERN_MATCHING_FIX.md)
- [M-S1B: Fix Export System & Builtin Visibility](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-S1-B.md)
- [M-S1 Polish: Ship v0.1.0 in 72 Hours](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-S1-polish.md)
- [M-S1: Stdlib Implementation Sprint Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-S1.md)
- [M-S1 Current Status - Stdlib Implementation](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-S1_CURRENT_STATUS.md)
- [M-S1: Stdlib Implementation Status](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/M-S1_STDLIB_STATUS.md)
- [Parser Next Steps: Pattern Matching in Function Bodies](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/PARSER_NEXT_STEPS.md)
- [AILANG v4.0: The AI-Enhanced Design](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/ai_enhanced_design.md)
- [emits main.airun (signed), main.sbom.json, main.ledger.min.json](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/gpt-5-feedback.md)
- [M-R1: Module Execution Runtime (v0.2.0)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/m_r1_module_execution.md)
- [M-R2: Minimal Effect Runtime](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/m_r2_effect_system.md)
- [M-R3: Pattern Matching Polish](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/m_r3_pattern_matching.md)
- [M-R3: Pattern Matching Polish](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/m_r3_pattern_matching_20251002.md)
- [milestonea2](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/milestonea2.md)
- [self improvement goal](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/self-improvement-goal.md)
- [Sprint Plan: M-R1 Phase 5 - Function Invocation & stdlib Support](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/sprint_2025w40_m_r1_phase5.md)
- [Sprint Plan: M-R1 Phase 5 - Function Invocation & stdlib Support (REFINED)](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/sprint_2025w40_m_r1_phase5_refined.md)
- [AILANG v0.1.0 MVP Roadmap](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/v0_1_0_mvp_roadmap.md)
- [AILANG v0.2.0 Implementation Plan](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/v0_2_0_implementation_plan.md)
- [when to switch from go](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_2_0/when-to-switch-from-go.md)

## v0.0.12

- [Function Body Block Expressions](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_0_12/function_body_blocks.md)

## v0.0.4

- [AILANG v0.0.4 Implementation Report](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_0_4/V0_0_4_IMPLEMENTATION_REPORT.md)

## v0.0.3

- [V0 0 3 IMPLEMENTATION REPORT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_0_3/V0_0_3_IMPLEMENTATION_REPORT.md)
- [gpt 5 appendix](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_0_3/gpt-5-appendix.md)
- [gpt5 reference code](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_0_3/gpt5-reference-code.md)
- [AILANG: The AI-First Programming Language](https://github.com/sunholo-data/ailang/blob/dev/design_docs/implemented/v0_0_3/initial_design.md)

---

*Generated at build time. 1514 design documents across 197 versions.*
