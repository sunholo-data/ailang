# Sprint Plan — M-PERSISTENT-SEMANTIC-STORE

**Target:** v1.1.0  
**Status:** Re-planned for operator approval  
**Baseline:** Remote `dev` at `69a5e7a57ca5`, `std/VERSION` v1.0.0-rc.1, verified 2026-11-30  
**Design:** [Persistent Semantic Store](m-persistent-semantic-store.md)

Persist SharedMem and SharedIndex across runs, expose the typed `std/ai.embed` operation, and optionally cache embeddings in the SharedMem SQLite file. Preserve capability and budget checks, in-memory defaults, and Strict ordering.

[Closed PR #2097](https://github.com/sunholo-data/ailang/pull/2097) provides historical v0.57 plan and sizing context. Start implementation from current `dev`. Under D-TRIAGE-82 option A, [closed PR #1862](https://github.com/sunholo-data/ailang/pull/1862) is a reference implementation.

## Current dev seam audit

| Seam | v1.0.0-rc.1 finding and planning consequence |
|---|---|
| Embedding interface | `internal/effects/sharedmem_backend.go` still defines `effects.Embedder` with Embed, EmbedBatch, Dimension and ModelName. The messaging interface is structurally identical. Keep injection at the CLI boundary and carry the configured dependency through effect context cloning. |
| Brain cache | `BrainCache` still embeds `SharedCache` and provides Close, GetFrame, PutFrame, PutVector and GC. `PutVector` still has no TTL argument. Use PutFrame with ExpiresAt and check expiry on lookup. Its primary key is global, so enforce a reserved key domain for the cache. |
| SQLite opener | `internal/platform/sharedmem/sqlite.go` is still 702 lines. `cmd/ailang/platform_init.go` registers the platform backend through `sharedmem.Register` → `effects.RegisterSharedCacheOpener`. The SQLite backend uses `internal/sqliteopen` (WAL and 5s busy timeout). Production OpenSharedCache calls still go through NewBrainStore. SharedIndex still needs its own opener and table. |
| Runner/CLI | `internal/runner/run.go` still installs in-memory SharedMem/SharedIndex via `handlers.go`. Batch and serve API have their own setup calls. CLI passes options to the runner in `cmd/ailang/main_run_exec.go`, which already injects AI setup. Place the embedding provider adapter alongside that setup. |
| Provider factory | `internal/messaging/embedder.go` still dispatches ollama/openai/gemini/none. Current consumers include cache, messaging send/search and coordinator execution. The legacy loader defaults to Ollama and discards config/duration errors. OpenAI/Gemini factory model selection uses deprecated-default handling and strict mode. Keep existing consumers' contracts and validate explicit run config. `embedder_openai.go` has a fixed direct endpoint. |
| Policy | `cmd/ailang/main_run.go` captures explicitly visited flags for `resolveRunPolicyFor`. `cmd/ailang/run_policy.go` refuses entries in `refusedWithPolicy` by name. The separate literal cases in `TestRunPolicy_RefusesEveryWideningFlag` require updates too. `workerEnv` allows the full parent environment in trusted_host, so the operator-only choice requires an explicit policy-mode check beyond flag refusal or restricted env filtering. |
| Typed AI path | `internal/effects/ai_step.go` and `internal/builtins/ai_step.go` still show AI operation registration and typed Result conversion. `std/ai.ail` has no embed export. At v1.1.0 this is an intentional post-1.0 interface addition and requires refreshing and verifying the golden. |
| File budget | Compared with #2097, `runner/run.go` grew 738 → 758 lines and `effects/context.go` 759 → 761. SQLite stayed at 702. Current runner handlers 371, batch 179, serve API 386, main_run 316, run_policy 323, help 402, messaging embedder 482, std/ai 463. Extract cohesive helpers to stay under the 800-line CI ceiling. |

## Approval decisions

Record one option for each decision when approving the v1.1.0 plan. The ledger records prior attended A rulings in D-TRIAGE-62 and D-TRIAGE-63. Confirm or revise those choices as part of this approval. Milestones 1–6 use backend or injected dependencies and are independent of either choice.

| Decision | A (recommended) | B |
|---|---|---|
| Policy authority (M7) | Operator-only outside `--policy`. Refuse all six caller flags by name and keep policy runs free of ambient persistence/embedding activation in both worker modes. This keeps policy authority and credentials confined to the existing schema. | Permit policy-owned values through explicit schema fields and validation. Continue refusing caller flag overrides. Define path confinement, allowed provider/model and credential scope, and supervisor/worker propagation tests. Re-estimate this extension at approval. |
| OpenRouter (M8) | Defer. Ship direct Gemini/OpenAI and local Ollama. Document that an OpenRouter key alone cannot configure embeddings. | Add an explicit OpenRouter embedding provider for an eligible non-first-party model after confirming endpoint and model compatibility. Enforce the standing modelreg constraint for Anthropic, OpenAI and Google, including aliases and routed model identifiers. A configurable base URL on the direct OpenAI provider would bypass that boundary. Re-estimate config, validation and wire tests at approval. |

## Milestones

### M1 — Persistent index opener and storage

280 lines, including tests. Dependencies none.

Files include `internal/effects/sharedindex_backend.go`, `internal/platform/sharedmem/sqlite_index.go`, `sqlite_index_test.go`, `cmd/ailang/platform_init.go`.

Register the opener at platform startup; use sqliteopen WAL/busy-timeout recipe and a separate sharedindex_entries table. Implement mutation, count and namespace methods, preserving signed simhash bits and atomic upserts.

- [ ] Reopen preserves entries and namespace isolation; delete/count/namespaces match memory backend
- [ ] Existing brain_frames data remains readable; missing opener and failed open produce explicit errors

### M2 — Persistent similarity queries

290 lines, including tests. Dependencies M1.

Files include `internal/platform/sharedmem/sqlite_index_search.go`, `sqlite_index_search_test.go`.

Implement both query methods with lexicographic maxScan prefix and score DESC/key ASC sorting; reuse simhash.Cosine and existing encoders.

- [ ] Differential fixtures match memory backend for ties, empty data, topK/maxScan boundaries and dimension mismatch
- [ ] Two independently opened connections share committed writes without namespace collisions

### M3 — Runner store options and resource ownership

210 lines, including tests. Dependencies M2.

Files include `internal/runner/handlers_persistent.go`, `handlers_persistent_test.go`, `internal/runner/run.go`.

Add DB options and scoped ownership in the normal runner. Preserve the zero-option batch/API setup through existing in-memory wrappers. Keep platform opener registration at the CLI boundary.

- [ ] No-path options keep existing in-memory behavior
- [ ] Two Run invocations share frames and index entries; same-file and separate-file modes work
- [ ] Batch/API contexts do not leak handles or close caller-owned resources

### M4 — Typed AI embed operation

230 lines, including tests. Dependencies M3.

Files include `internal/effects/ai_embed.go`, `ai_embed_test.go`, `internal/effects/context.go`.

Inject a stub through EffContext and copy it through Clone where effect state is cloned. Register AI/embed through effects.Call, with capability, budget and trace checks. Classify real provider-shaped HTTP and timeout errors.

- [ ] Nil embedder returns ProviderNotFound with retryable=false; stub vector succeeds
- [ ] Authentication, rate limit and timeout errors map correctly; capability and budget denial cannot call provider
- [ ] Trace and budget behavior matches existing AI operation precedent

### M5 — Builtin and stdlib embedding export

190 lines, including tests. Dependencies M4.

Files include `internal/builtins/ai_embed.go`, `ai_embed_test.go`, `std/ai.ail`, `.stdlib-golden/ai.json`, `.stdlib-golden/ai.sha256`.

Register _ai_embed with Result[[float], AIError] and export embed; convert float32 vectors to runtime float values without changing existing call APIs.

- [ ] Import std/ai (embed) type-checks and returns Ok vector or typed Err with stub configuration
- [ ] Evaluator and strict VM produce equal values/errors for stub cases
- [ ] Legacy _ollama_embed and existing AI exports retain their behavior
- [ ] Build the source CLI, run make freeze-stdlib, inspect and commit only the intended std/ai interface changes, then pass make verify-stdlib

### M6 — Content-hash cache and expiry

260 lines, including tests. Dependencies M5.

Files include `internal/effects/ai_embed_cache.go`, `internal/effects/ai_embed_cache_test.go`, `internal/runner/handlers_persistent.go`.

Inject typed cache settings without CLI configuration. Use a provider-qualified content hash and PutFrame with ExpiresAt. Use a reserved key prefix plus namespace validation because brain_frames keys are globally unique. Protect the cache from ordinary SharedMem writes to its reserved keys. Check expiry on lookup and reuse the existing GC path.

- [ ] Repeated text and cross-run reuse call provider once; changed model misses cache
- [ ] Hit returns identical vector and still follows AI cap/budget gate; failures are never cached
- [ ] Expired rows are rejected at lookup and removed by GC; typed options reject cache without persistent SharedMem and invalid TTL
- [ ] Cache entries never overwrite unrelated namespaces; cache errors surface explicitly

### M7 — Persistence CLI and environment surface

180 lines, including tests. Dependencies M6.

Files include `cmd/ailang/main_run.go`, `main_run_persistence_test.go`, `internal/config/shared_store.go`, `cmd/ailang/run_policy.go`, `cmd/ailang/main_run_exec.go`, `cmd/ailang/run_policy_hardening_test.go`.

Add all six flags and the two path env variables. Implement the approved authority option. For A, refuse explicitly visited flags by name (including false/empty values), and prevent host embedding config or path env vars from activating in either restricted or trusted_host policy mode. For B, only policy-owned values may activate the feature.

- [ ] Each path without its corresponding cap fails before execution; bad paths fail loudly
- [ ] Explicit flags override environment; policy flag inventory/hardening tests cover new flags
- [ ] Both policy modes enforce the approved authority choice before opening files or creating providers, including env and config inputs

### M8 — Provider-configured embedder setup

210 lines, including tests. Dependencies M7.

Files include `cmd/ailang/main_run_exec.go`, `cmd/ailang/run_embed_config.go`, `cmd/ailang/run_embed_config_test.go`, `internal/messaging/embedder.go`.

Resolve flag > env > YAML at the CLI boundary and inject the existing messaging factory output through runner options. Leave unconfigured runs provider-free; preserve messaging defaults for existing callers and surface explicit config failures. Implement the approved OpenRouter option.

- [ ] No explicit embedding config leaves nil embedder without network calls or warnings
- [ ] Explicit unsupported provider/missing key fails startup; flag/env/YAML precedence tested
- [ ] Configured Gemini/OpenAI/Ollama select the requested model; reviewed OpenRouter ruling is reflected
- [ ] If B is approved, verify endpoint and eligible model compatibility, enforce the modelreg first-party constraint before HTTP, and test routing and credentials with a fake endpoint

### M9 — Process integration and contention

180 lines, including tests. Dependencies M8.

Files include `internal/runner/persistent_store_integration_test.go`, `internal/platform/sharedmem/sqlite_index_concurrency_test.go`.

Use subprocesses with stub embeddings to prove real restart/process sharing; cover startup cleanup, lock contention, failed provider and TTL.

- [ ] Writer process exits, reader retrieves memory and both index query forms
- [ ] Concurrent connections preserve committed state; WAL/busy-timeout and transaction behavior are exercised
- [ ] No credentials or running Ollama required for automated integration tests

### M10 — Examples, guide and release fragment

130 lines, including tests. Dependencies M9.

Files include `examples/reference/persistent_semantic_store.ail`, `examples/reference/persistent_semantic_query.ail`, `docs/docs/guides/semantic-caching-how-to.mdx`, `cmd/ailang/help.go`, `cmd/ailang/doctor_memory.go`, `changelogs/unreleased/<execution-date>-persistent-semantic-store.md`.

Correct persistence claims and document all six flags, two path env vars, existing embed config, TTL, caps, linear scans and two-run commands. Add changelog fragment opening with ### .

- [ ] Both new examples check and run through the stub integration harness against one DB
- [ ] Help and guide match shipped flag defaults/prerequisites; ANN/read-only brain remain deferred
- [ ] make test-changed, check-file-sizes, check-changelog, verify-stdlib, verify-examples and check-boundaries pass; simplicity audit regression is reviewed


## Schedule and verification

Five focused days, provisionally 15 implementation/test hours plus five contingency hours for A/A. Days 1–3 cover M1–M6. Day 4 covers approval-dependent M7–M8. Day 5 covers M9–M10. Estimate 2,160 lines including tests and docs. The shallow checkout lacks a usable implementation velocity sample. The historical registry audit in #2097 found no host SQLite effect or embedding wiring package. Reuse in-repo interfaces, opener, provider factory and tooling throughout.

Run `make test-changed` per milestone. Final checks include `make lint`, `make check-file-sizes`, `make check-boundaries`, `make check-changelog`, `make verify-examples` and `make verify-stdlib` (alias `make test-stdlib-freeze`). Review the command and env deltas in `make simplicity-audit`. CI owns the full Go suite.

Before editing any example or stdlib source, load the source-matching `ailang prompt` and record its active version. Annotate both example entrypoints with the effects they use. Subprocess integration with an injected deterministic embedder covers their stateful behavior. External provider/store behavior has no pure contract or inline test. Check examples with the source CLI and use existing manifest conventions where applicable. Automated checks require no provider credentials.

Progress is tracked in `.ailang/state/sprints/sprint_M-PERSISTENT-SEMANTIC-STORE.json`. After the choices are recorded at approval, execution follows the milestone order above.
