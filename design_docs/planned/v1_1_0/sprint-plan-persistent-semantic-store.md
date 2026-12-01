# Sprint plan for M-PERSISTENT-SEMANTIC-STORE

**Target** v1.1.0  
**Status** Approved in the attended session on 2026-11-30
**Duration** Six working days at four focused hours per day, with six hours of contingency  
**Risk** Medium, concentrated in SQLite parity, handle ownership, cache integrity and policy authority  
**Design** [Persistent Semantic Store](m-persistent-semantic-store.md)

Deliver cross-run SharedMem and SharedIndex, typed `std/ai.embed`, and an opt-in TTL cache. Preserve in-memory defaults and existing language and builtin behavior. Start from fresh dev at execution. D-TRIAGE-82 option A applies to this re-plan. Closed [PR #2097](https://github.com/sunholo-data/ailang/pull/2097) (task-d57f6f2f) supplies historical planning evidence. Closed [PR #1862](https://github.com/sunholo-data/ailang/pull/1862) (task-7f6a2223) is an implementation reference. Approval of this plan records the decisions below. Executor dispatch remains separately authorized.

## Decisions for plan approval

| Decision | A (recommended) | B | Attended approval |
|---|---|---|---|
| Policy authority, D-TRIAGE-62 | Operator-only outside policy runs. Refuse all six new caller flags with `--policy` by name, including explicit false/empty values. Policy runs keep default in-memory stores and an unconfigured embedder. Prove inherited path and embedding env/config cannot enable them. | Add dedicated operator-authored policy fields. Policy values control source, paths, provider and budget, with restricted-mode path confinement covering SQLite sidecars and explicit endpoint/credential authorization. Continue rejecting caller overrides and test both supervisor and worker. Re-estimate the policy slice before approving B. | **A, confirmed** by Mark at plan approval, 2026-11-30 (ledger ruling 2026-11-09). |
| OpenRouter, D-TRIAGE-63 | Defer. Ship direct Gemini/OpenAI and local Ollama. Document that an OpenRouter-only key cannot configure embeddings for this release. | Add a dedicated provider case for explicitly allowed non-first-party embedding models, pin the endpoint, validate model IDs including aliases before any call, and test first-party rejection, auth, response shape and error mapping. Re-estimate the provider slice before approving B. | **A, confirmed** by Mark at plan approval, 2026-11-30 (ledger ruling 2026-11-09). |

The policy implementation is an explicit argv check in `refusedWithPolicy` via `resolveRunPolicyFor`, shared by parent and worker. `TestRunPolicy_RefusesEveryWideningFlag` is a handwritten case table and asserts exit 1, the flag name, and absence of execution. The table is narrower than production, for example it omits `routing-fallback`, so add explicit cases for all six new flags and a separate inherited-config test. Current first-party routing is covered by `TestModels_FirstPartyVendorsNeverViaOpenRouter` in `internal/modelreg/resolve_test.go`. The standing constraint applies to Anthropic, OpenAI and Google model IDs regardless of endpoint compatibility. OpenRouter documents `POST /api/v1/embeddings`. The repo OpenAI embedder still hardcodes the direct vendor URL. A generic base-URL redirect would bypass the provider boundary the dedicated case would enforce. Endpoint documentation was checked without a live credentialed call. [OpenRouter embeddings API](https://openrouter.ai/docs/api/api-reference/embeddings/create-embeddings)

Both selections belong in the approval record and progress JSON before dispatch. M1–M7 are independent of both selections. M8–M12 apply the approved selections and integrate the public routes.

## Dev verification and changes since v0.57.0

Verified on 2026-11-30 against remote dev and checkout `79621d093dea2231a15c45a3c949903d6ef28dfc`, std `v1.0.0-rc.1`. Compared with the fetched `v0.57.0` tag at `b23cadced75c7bbf1328eebcc5ab011453fba672`, the historical design baseline.

| Seam | Current code and change |
|---|---|
| `effects.Embedder` and `BrainCache` | `internal/effects/sharedmem_backend.go` is byte-identical. `Embed`, `EmbedBatch`, `Dimension` and `ModelName` match the messaging interface structurally. Embed has no context parameter. `BrainCache` still embeds `SharedCache`, owns `Close`, and provides `PutFrame`, `GetFrame`, `PutVector` and GC. `PutVector` lacks TTL. `GetFrame` neither filters expired rows nor distinguishes read errors from misses. Extend the cache-specific path only as required to expose these cases. |
| SQLite opener | Platform startup still calls `sharedmem.Register`, installing `Open` via `effects.RegisterSharedCacheOpener`. `internal/platform/sharedmem/sqlite.go` is byte-identical and still delegates to `sqliteopen.Open` (WAL and busy timeout). `NewBrainStore` is the sole production `OpenSharedCache` caller. SharedMem and SharedIndex constructors still receive nil in Run, batch and serve API. The SQLite byte interface collapses operation errors and `brain_frames` keys are global across namespaces. Use explicit startup errors and cover contention. |
| Index parity | `sharedindex.go` and `sharedindex_inmemory.go` are byte-identical. Strict search scans the binary lexicographic namespace prefix before scoring, counts rows without embeddings in the prefix, and sorts ties by key. Existing vectors are float64 and scores use `simhash.CosineUnit`. Preserve precision in index storage. Keep BrainCache's float32 codec for its existing frame format. |
| Messaging factory | Dispatch is still `ollama/openai/gemini/none`. `LoadEmbedConfigFromEnv` still defaults to Ollama and can suppress config errors. The added runtime route needs explicit-config detection and error propagation. Ollama moved from the upstream SDK to `internal/ai/ollama/wire` and gained a wire test. Direct OpenAI/Gemini implementations are byte-identical. Existing consumers include brain CLI, messaging send/search, and coordinator semantic feedback. Keep their defaults and constructor behavior. |
| Run policy | `cmd/ailang/run_policy.go` is byte-identical. The hardening flag enumeration is also unchanged. Two unrelated fixtures switched `printErr` to `eprint`. Runner now expands auto caps and performs preflight entry checks. Validate resolved caps before opening resources. Check explicit CLI flag presence before loading ambient config. |
| AI dispatch and stdlib | `AIHandler` still has no embedding method. `effects.Call` still provides AI capability, budget and trace dispatch. Use the existing typed error classifier and preserve legacy `_ollama_embed`. `std/ai.ail` grew 427 → 463 lines and gained other interface work, including `callMediaResult`. The new public `embed` export is still absent. Snapshot the current v1.1.0 interface when adding it. |

| File | v0.57.0 → dev | Placement |
|---|---:|---|
| `internal/runner/run.go` | 738 → 758 | Only options and calls here. Put setup/lifetime in `handlers_persistent.go` and `handlers_embed.go`. |
| `internal/effects/context.go` | 759 → 761 | Keep context fields and clone propagation small. Put implementation in `ai_embed.go` and `ai_embed_cache.go`. |
| `internal/platform/sharedmem/sqlite.go` | 702 → 702 | Use `sqlite_index.go`, `sqlite_index_search.go` and `sqlite_embed_cache.go` for new behavior. |
| `internal/effects/sharedmem_backend.go`, `internal/messaging/embedder.go` | 162 → 162, 482 → 482 | Add focused companions if needed. |
| `internal/runner/handlers.go`, `internal/runner/batch.go` | 366 → 371, 179 → 179 | Keep existing handler defaults and touch call sites only as needed. |
| `cmd/ailang/main_run.go`, `cmd/ailang/serve_api.go` | 303 → 316, 360 → 386 | Use a CLI flag companion and preserve API defaults. |
| `cmd/ailang/run_policy.go`, `cmd/ailang/run_policy_hardening_test.go` | 323 → 323, 599 → 599 | Extend the named refusals and add dedicated env/config coverage if needed. |
| `cmd/ailang/help.go`, `cmd/ailang/doctor_memory.go` | 403 → 402, 50 → 50 | Update operator-facing help. |

The seven-day velocity script saw only the checkout tip in the shallow dev history and produced no meaningful rate. The schedule uses engineering estimates for twelve 90-minute slices and 25% contingency. LOC includes tests and docs. Coverage badge could not run because `make` and Go are unavailable in this workspace. The installed CLI could type-check `examples/runnable/stdlib_sharedindex.ail` with a source-version mismatch warning. The two historical reference examples `sharedmem_cache.ail` and `neural_semantic_search.ail` fail strict module-path checking and fail on legacy string `++` with relaxed modules. Recheck with a source build and use new, clean fixtures for the feature regression. Existing historical-example repair is outside this sprint.

## Registry and AILANG syntax

Registry results for `semantic store`, `sharedmem`, `sharedindex` and `sqlite` were empty. `embedding` found `sunholo/email@0.13.0`. Package metadata and docs show an email-specific DuckDB query layer with Ollama. Each of M1–M12 records reuse action `none` for external packages. The implementation reuses the repository's Go contracts, SQLite opener and provider factory.

AILANG prompt version loaded: v0.16.20. Full `ailang prompt` was loaded. The installed CLI warns of version drift. Execution loaded the source-built AILANG teaching prompt v0.16.21 before editing AILANG files.

| Showcase | Contracts | Effects | Inline tests |
|---|---|---|---|
| `examples/reference/persistent_semantic_store.ail` | skip: main performs provider and persistent writes | include `main() -> () ! {AI, IO, SharedMem, SharedIndex}` | skip: subprocess fixture asserts effects across restart |
| `examples/reference/persistent_semantic_query.ail` | skip: main reads state produced by another process | include `main() -> () ! {AI, IO, SharedMem, SharedIndex}` | skip: subprocess fixture asserts output against persisted state |

## Milestones

Every milestone budgets 90 minutes, includes targeted regression coverage, and runs `make test-changed` for touched Go packages plus the core suite. Test IDs below identify the design acceptance cases.

### M1 · SQLite index storage

**Estimate** 290 LOC. **Dependencies** None.

Add the registered SharedIndex opener, schema, atomic mutation, count and namespace operations. Use the existing SQLite opener and an independent sharedindex_entries table. Keep signed simhash bits and preserve in-memory upsert metadata semantics.

Files include `internal/effects/sharedindex_backend.go`, `internal/platform/sharedmem/sqlite_index.go`, `sqlite_index_test.go`, `cmd/ailang/platform_init.go`.

- [x] TST-PSS-01 — Reopen preserves both upsert forms, delete/count and namespace isolation. Missing registration and invalid DB raise startup errors. Existing brain frames survive a same-file open.

### M2 · SQLite similarity parity

**Estimate** 290 LOC. **Dependencies** M1.

Apply ORDER BY key with binary collation before maxScan in Strict mode. Count every examined row. Preserve float64 vectors and use existing SimHash and CosineUnit scoring. BestEffort may use database order.

Files include `internal/platform/sharedmem/sqlite_index_search.go`, `sqlite_index_search_test.go`.

- [x] TST-PSS-02 — Differential fixtures match both memory queries across ties, topK/maxScan limits, absent embeddings, precision, dimension mismatch and empty namespaces. Independent handles observe committed writes.

### M3 · Runner store ownership

**Estimate** 220 LOC. **Dependencies** M2.

Accept explicit DB options at the runner boundary, validate capabilities after preflight, open handles before use, and close owned handles on success, partial setup failure and execution failure. Thread stores through runSingle and batch with one owner per run. Preserve serve API defaults.

Files include `internal/runner/handlers_persistent.go`, `handlers_persistent_test.go`, `run.go`, `batch.go`.

- [x] TST-PSS-03 — Direct Run fixtures share frames and index entries in same-file and separate-file layouts. Invalid capabilities and paths fail. Batch preserves handles across inputs and default API contexts stay process-local.

### M4 · Typed AI embed operation

**Estimate** 220 LOC. **Dependencies** None.

Add an injected effects.Embedder and retain it through clone and budget-derived contexts. Register AI/embed through effects.Call with typed provider errors and the existing trace and budget machinery.

Files include `internal/effects/context.go`, `ai_embed.go`, `ai_embed_test.go`.

- [x] TST-PSS-04 — Injected success returns the expected vector. Nil embedder returns non-retryable ProviderNotFound. Auth, rate limit and timeout classify correctly. Capability and budget denials make zero provider calls.

### M5 · Embedding cache and expiry

**Estimate** 280 LOC. **Dependencies** M3, M4.

Use the existing frame schema and an error-aware, cache-specific access path. Hash the resolved provider-qualified model and text with an unambiguous delimiter. Guard the global brain_frames key space with a reserved cache key prefix and collision checks on reads and writes. Ensure SharedMem cannot mutate reserved cache keys while caching is enabled. Stamp expires_at and check expiry on lookup as well as GC on open.

Files include `internal/effects/ai_embed_cache.go`, `ai_embed_cache_test.go`, `internal/platform/sharedmem/sqlite_embed_cache.go`.

- [x] TST-PSS-05 — A sequential repeat and a reopen use one provider call. Switching model or provider misses. Expiry works while a process remains open. Storage errors surface, failed provider calls are never cached, and unrelated frame keys survive collisions.

### M6 · Public typed export and stdlib freeze

**Estimate** 210 LOC. **Dependencies** M4.

Register _ai_embed with the existing AIError type builder and export embed from std/ai. Keep the legacy IO builtin as-is. Use an injected stub to test the public wrapper on the evaluator and strict VM. Confirm the baseline verify-stdlib gate passes, build with the new export, and show it fails on the stale golden. Run make freeze-stdlib with the source-built CLI, review the expected additive .stdlib-golden/ai.json diff and matching ai.sha256 checksum, and run make verify-stdlib and make verify-stdlib-selftest. State the intentional v1.1.0 interface change in the commit.

Files include `internal/builtins/ai_embed.go`, `ai_embed_test.go`, `std/ai.ail`, `.stdlib-golden/ai.json`, `.stdlib-golden/ai.sha256`.

- [x] TST-PSS-06 — Both engines agree on Ok and typed Err. Existing exports remain compatible. The refreshed freeze gate and its self-test pass with no unrelated golden drift.

### M7 · Provider-independent process fixtures

**Estimate** 200 LOC. **Dependencies** M3, M5, M6.

Use subprocesses around injected runner configuration and a stub embedder. Cover write/exit/read, SQLite contention and resource cleanup before enabling public configuration.

Files include `internal/runner/persistent_store_integration_test.go`, `internal/platform/sharedmem/sqlite_index_concurrency_test.go`.

- [x] TST-PSS-07 — Independent processes observe SharedMem data and both index query types after restart. Committed state survives concurrent opens, and automated tests require no live service.

### M8 · CLI flags and policy authority

**Estimate** 250 LOC. **Dependencies** M7.

Add --sharedmem-db, --sharedindex-db, --embed-provider, --embed-model, --embed-cache and --embed-cache-ttl. Define path flag-over-env precedence with explicit presence. Under recommended A, reject all six by name under policy and skip ambient feature resolution under policy, including trusted_host. Validate capabilities, cache dependencies and positive Go-duration TTL before opening. Apply the approved policy scope.

Files include `cmd/ailang/main_run.go`, `main_run_semantic_store.go`, `run_policy.go`, `run_policy_hardening_test.go`, `internal/config/shared_store.go`.

- [x] TST-PSS-08 — Test each refusal including explicit false or empty values. Policy remains unaffected by inherited embed env, YAML and path env. Test precedence, invalid paths, missing caps and missing TTL prerequisites.

### M9 · Embedding provider configuration

**Estimate** 230 LOC. **Dependencies** M8.

Resolve explicit flag > env > YAML through existing embedding config and the messaging factory outside effects. Keep an unconfigured run quiet and nil, explicit none compatible, and invalid requested config fatal. Preserve model pins and apply the approved OpenRouter scope.

Files include `internal/runner/handlers_embed.go`, `handlers_embed_test.go`, and a focused CLI/config companion. Reuse `internal/messaging/embedder.go`.

- [x] TST-PSS-09 — Test direct providers and Ollama through fixture config, with no network calls on absent config. Explicit unsupported provider, missing credentials and malformed requested config fail loudly. Under A, reject openrouter and document the key limitation.

### M10 · Public entry-point integration

**Estimate** 180 LOC. **Dependencies** M9.

Use the normal ailang run entry point with a fake Ollama HTTP service or approved equivalent. Exercise cache wiring and process restart using actual CLI argument parsing.

Files include `cmd/ailang/run_semantic_store_integration_test.go` and focused fixture modules.

- [x] TST-PSS-10 — Startup fails before user code for bad configuration. CLI writer and reader share state, and the HTTP fixture records one provider call for repeated text. Verify policy refuses the feature through the normal entry point.

### M11 · Showcase, CLI help and guide

**Estimate** 155 LOC. **Dependencies** M10.

Create two canonical-path examples and include them in the subprocess fixture. Explain defaults, authority, both DB layouts, provider/model pins, TTL and cross-run commands. Correct the guide's default-persistence claim.

Files include `examples/reference/persistent_semantic_store.ail`, `examples/reference/persistent_semantic_query.ail`, `docs/docs/guides/semantic-caching-how-to.mdx`, `cmd/ailang/help.go`, `cmd/ailang/doctor_memory.go`.

- [x] TST-PSS-11 — Both examples pass a source-built ailang check and the documented two-run flow using test infrastructure. Help and guide cover all six flags and both path env vars.

### M12 · Release validation

**Estimate** 85 LOC. **Dependencies** M11.

Add a dated changelog fragment opening with ### and verify the approved scope and interface snapshot. Review simplicity audit and CLI route changes.

Files include `changelogs/unreleased/<execution-date>-persistent-semantic-store.md`.

- [x] TST-PSS-12 — Pass make test-changed, check-file-sizes, check-changelog, verify-stdlib, verify-stdlib-selftest, verify-examples and check-boundaries. Record any independently verified baseline failures separately.

## Schedule

| Day | Milestones | Focused effort |
|---|---|---|
| 1 | M1–M2. Index storage and search | 3h + 1h contingency |
| 2 | M3–M4. Runner ownership and typed operation | 3h + 1h contingency |
| 3 | M5–M6. Cache and interface freeze | 3h + 1h contingency |
| 4 | M7–M8. Process fixtures and policy integration | 3h + 1h contingency |
| 5 | M9–M10. Provider setup and public CLI tests | 3h + 1h contingency |
| 6 | M11–M12. Showcase, help, guide and release gates | 3h + 1h contingency |

Total estimate is 2610 LOC including tests and docs. Scope assumes both recommended A options. Behavioral coverage is the sprint target. Full-suite execution belongs to CI. Live Gemini smoke is optional and separate from automated acceptance. Keep each touched Go file within 800 lines and run the file-size gate after adding runner/context wiring.
