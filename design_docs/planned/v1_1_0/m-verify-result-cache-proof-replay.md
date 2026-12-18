# M-VERIFY-RESULT-CACHE: per-function Z3 verify cache and package proof replay

**Status**: Planned
**Target**: v1.1.0
**Priority**: P1 (serves the agent loop, the pkg swarm, and the publish path; requested by Mark 2026-12-15 under "borrow the best ideas from new AI-native languages", tracker: [ai-language-landscape.md](../../ai-language-landscape.md))
**Estimated**: 3.5–4 days (3 milestones, each independently committable)
**Dependencies**: None
**Author**: design-doc-creator role, unattended session `task-10b3b51b`, at `dev` = `32083c8` (AILANG v1.0.0 binary, repo `std/VERSION` v1.0.1), 2026-12-15

---

## Problem Statement

`ailang verify` re-runs Z3 on **every contracted function, from scratch, on every
invocation**. There is no verify-result or proof cache anywhere in the toolchain
(premise verified — see Verification Log V1–V3). Three callers pay that cost in a
loop:

1. **The eval agent loop.** The harness prompt instructs agents to "re-run ai-check
   after every fix" (`internal/eval_harness/agent_prompt.go:297`), and `ai-check`
   runs the full verifier. Every one-function edit re-pays the whole module's Z3
   bill.
2. **The pkg swarm.** Workers bounce on `verify.sh` ("the package compiles but is
   not checkpointed…") and run verify per edit under hard tier caps
   (`PILOT_PI_SECS` default 300s; `tools/pkgpar_swarm/pilot.sh`). The lead writes
   Z3 `requires`/`ensures` **interface contracts** across an 8–15 package repo
   (`m-finetune-round9-pkg-swarm-worker.md:23`) — a lead revision to one callee's
   contract currently re-burns Z3 across every dependent package.
3. **Publishing.** `ailang publish` runs the whole package through Z3
   (`pkg_publish.go`, `measurePackageQuality`, `Z3Timeout: 5s`), and the registry
   validator **runs it all again** (`cmd/registry-validator/validate.go:126`,
   `verify --package --json`, wall cap 120s). Consumers who verify an installed,
   unmodified package pay a third time for zero new information.

### Measurements (Step 1 — non-skippable, run first-party this session)

Machine: this session's container (linux/amd64), Z3 4.8.12 (`/usr/bin/z3`),
`ailang` v1.0.0 @ `32083c8`. Wall times in ms via `date +%s%3N` around single runs.

| Workload | `ailang check` | `ailang verify` (cold) | verify re-run, no edit | verify re-run, one-clause edit to a 24–34 ms function |
|---|---|---|---|---|
| `examples/runnable/contracts/invoice.ail` (12 funcs) | 407 | **30 592** | **30 432** | **30 467** |
| `examples/runnable/contracts/per_function_depth_verify.ail` (3 funcs, all verified, no timeouts) | 517 | **5 047** | **4 864** | **4 902** |
| `examples/chess/board.ail` (6 contracted funcs) | 484 | 1 150 | — | — |
| chess module set (board/fen/movegen/perft/search/uci, per-file check) | 468–716 ea. | — | — | — |

Anatomy (from `AILANG_DUMP_SMT=1` + per-function timings the report already prints):

- **Z3 is the bottleneck, decisively.** Its share of `verify` wall time: invoice
  ≈ 98% (30.2 s vs 0.4 s check), per_function_depth ≈ 90% (4.5 s vs 0.5 s),
  board.ail ≈ 58% (0.67 s vs 0.48 s). **No rescope needed.**
- invoice.ail spawns **19 separate Z3 processes** per run. Five ~29 KB scripts
  (the `main` caller-requires obligation family) plus `invoiceTotal` each burn
  the 5 s per-function timeout (+ solver kill grace), which is the ~30 s.
- The settled-tail case: `fibonacci` (bounded depth 6) alone takes **1 508 ms**
  of Z3; its module re-pays that on every unrelated edit.
- Scripts are **byte-deterministic across runs** (md5 of all 19 invoice scripts
  identical over two runs — V6). Each script is a self-contained projection of
  the function's body, its contracts, **and its callees' bodies + contracts**
  (V7) — e.g. `invoiceTotal`'s script inlines `applyTierDiscount` as a
  `define-fun` *plus* a synthesized `$ob_%int64@applyTierDiscount` obligation
  wrapper.

**The headline defect:** a one-line edit to a function whose own proof costs
24 ms (`clamp`) makes the caller wait 4.9 s; a one-line edit in invoice.ail makes
the caller wait **30.5 s**. That is the number an agent loop pays per fix
iteration — Silk's "tokens per second" argument, measured on our own harness.

### Prior art (tracker rows 43–45)

- **Truss** (`finiteloop/truss`): "spend tokens at authoring time to improve
  enduring correctness". Ships a `package.proof` file (`truss proof update`);
  consumers replay the proof — "an order of magnitude faster". Crucially, Truss
  has its **own proof checker**, so replay is checking a proof *term* (linear,
  no search). We do not have that luxury (see the replay decision below).
- **Blood** (`blood-lang.org`): caches check and test results per function, so
  an edit rechecks in milliseconds. This is M1 of this doc.
- **Silk**: agent loops are "measured in tokens per second", so check latency
  matters. Measured above on our own loop.

---

## Goals

**Primary goal:** make an edit's verify re-check proportional to what the edit
changed, by memoizing per-function solver results in a content-addressed local
cache (M1), and make published packages carry their verify results so the
registry's replay — not every consumer — is the authority for "verified" (M2).

**Success metrics:**
1. Edit-recheck benchmark (AC-5): re-verify of `per_function_depth_verify.ail`
   after a one-clause edit to one function drops from ~4.9 s to ≤ 1.0 s
   (projection: ~0.55 s = 517 ms check + 24 ms one function + I/O), and the
   invoice.ail case from ~30.5 s to ≤ 2 s (projection ~0.6 s).
2. No-edit re-run of any module reports results with **byte-identical verdicts**
   to the uncached run (AC-3) — the cache is memoization, not a semantic change.
3. A callee-contract change provably invalidates the caller's cached result
   (AC-4) — the must-answer item from the request.
4. The registry shows "verified" for a published package only when the
   validator's own replay agrees with the shipped per-function manifest (AC-7).

## Non-Goals

- **No proof-term checker.** Building (or vendoring) a checker for Z3 proof
  objects is out of scope; the replay decision below explains why it is not the
  right investment for our encoding.
- **No consumer-side "attested verify" lane** (a consumer skipping local Z3
  because the registry attested a result). Deferred with rationale in Future
  Work; the trust model below explains why the first slice stops at the
  validator.
- **No changes to the verifier's encoding, proof obligations, or statuses.**
  The cache is strictly below `Solve`.
- **No cross-package AST-level dependency graph.** Invalidation falls out of
  script hashing (below); no new graph is built or maintained.
- **No SQL/Firestore schema changes.** The cache is files; the shipped manifest
  is a multipart form field and an additive metadata key (precedent:
  `AttestedBlock`).

## High-Impact Decisions

| # | Decision | Why high impact | Chosen by | Deadline | Change cost |
|---|---|---|---|---|---|
| D1 | Cache key = **hash of the SMT script(s)** + solver/option identity, not a hand-assembled AST composite (body hash + contract hashes + callee contract hashes + …) | The script is a measured, byte-stable projection of *all* of those inputs **including callee bodies and synthesized obligation wrappers the AST composite would miss** (V7); keying on it makes invalidation exact by construction | agent (data-backed, this doc) | design | high |
| D2 | Cache at the **`Solve` boundary** (per Z3 invocation), not at the assembled `VerifyResult` boundary | Every code path (postcondition, call obligations, induction, witness-model queries) funnels through `Solve`; result assembly is deterministic given solver outcomes, so one seam covers all 19 invocation kinds with zero change to assembly logic | agent | design | high |
| D3 | Cache **timeout/unknown results too**, keyed with the timeout value that produced them | They are ~all of the invoice tail (25+ s per run); a deterministic solver re-produces them exactly, so caching is sound-pessimistic (can withhold a proof, never fabricate one) | agent | design | med |
| D4 | **"Replay" for shipped results = deterministic re-run by the registry validator**, with the recorded script and pinned `:random-seed`; unsat-core replay is rejected on measurement; cached counterexamples are re-checked by the existing runtime witness replay | This is the trust model: the registry is the replay authority (it already re-runs `verify --package` at publish — `validate.go:126`); nothing cheaper is sound for our quantified encodings | **human (Mark) — ratify** | design | high |
| D5 | Shipped manifest travels as a **multipart form field** (`verify-manifest`), not as a file inside the tarball | A file inside the package directory would change the `ContentHash` it is keyed by — the same self-reference rule that puts the checkpoint store outside every package (`config/paths.go`, `EnvCheckpointRoot`); the `attested` field is the established precedent (`internal/pkg/quality.go:32`) | agent | design | med |
| D6 | New refusal code **PUB027** when the validator's replay contradicts the shipped manifest (validator finds a counterexample where the manifest claims verified) | Hardens the registry badge; verified unallocated (V11) | agent | design | low |

### Design Freeze

Before implementation begins, these must be resolved:

- [ ] **D4 ratified by Mark** — the replay/trust model (registry as replay
  authority; no unsat-core lane; no consumer-side blind trust). Everything else
  is agent-decidable on the evidence in this doc.
- [ ] D1/D2 accepted (they are the load-bearing architecture; rejecting either
  reshapes the sprint).

## Solution Design

### Overview

**M1 — local memoization (Blood's idea, adapted).** Every Z3 invocation in
`internal/smt` already takes a fully self-contained SMT-LIB script that
deterministically encodes everything the outcome depends on. Insert a
content-addressed store under the state dir: hash(script + identity) → the
solver outcome. A cache hit skips the Z3 process; a miss runs today's path and
banks the outcome. Verdicts, statuses, exit codes and reports are unchanged —
hits are marked `(cached)`/`"cached": true` so the cost avoided is visible, not
silent.

**M2 — ship results with packages (Truss's idea, adapted to Z3 honestly).**
`ailang publish` uploads a per-function verify manifest (statuses + script
hashes + the key inputs) alongside the tarball, exactly the way the `attested`
block travels today. The registry validator — which already re-runs the whole
package through Z3 — becomes the **replay authority**: it compares its own fresh
results against the manifest function-by-function, refuses on contradiction
(PUB027), and records agreement in package metadata. The registry's "verified"
badge is shown only when replay agrees. Consumers never trust the manifest
directly; the design explicitly rejects that lane for now (trust model below).

### The cache key (D1) — why the script hash subsumes the requested composite

The request proposed: *"hash of the normalised function body + its contract +
the contracts of the functions it calls + the Z3 and ailang versions + the int
model."* Measurement shows the script is a **strictly stronger** key input:

- The generated script inlines each callee's **body** as a `define-fun` (not
  just its contract) **and** synthesized obligation wrappers derived from the
  caller's options (e.g. `$ob_%int64@applyTierDiscount` exists only under
  certain int-model/obligation configurations) — V7. A contract-only composite
  key would return stale results when a callee **body** changes without a
  contract change: the body participates in the proof. The script hash cannot
  miss this, because the body is physically in the bytes.
- The int model, recursive unrolling depth, per-function `@verify(depth:)`,
  HOF specialisations and stdlib callee content all already shape the script
  bytes. Encoding is byte-deterministic (V6), so equal scripts ⇒ equal proof
  problems, by construction.
- Version identity still belongs in the key **outside** the script bytes: Z3
  can answer differently across builds with identical input, and the result
  *assembly* (caveats, reason codes) is AILANG-version-dependent. The key is:

```
key = sha256( canonical-json({
    schema:            "ailang-verify-cache-v1",
    script_sha256:     <sha256 of the SMT-LIB text>,   // one entry per Solve call
    z3_version:        <smt.Z3Version()>,              // solver.go:416
    ailang_version:    <build Version>,
    timeout_ms:        <per-function timeout>,         // D3: timeouts keyed by their budget
    goos, goarch:      <runtime.GOOS, runtime.GOARCH>,
}) )
```

`enforce_caller_requires`/`replay`/`verbose` are deliberately **not** in the
key: they change result *assembly*, not what the solver was asked, and assembly
re-runs identically on a hit (D2).

### Architecture (M1)

**Components:**

1. **`internal/smt/verifycache`** (new leaf package; imports only
   `internal/statedir`, `internal/config`, stdlib): `Store` with
   `Lookup(key) (*Entry, bool)` and `Save(key, entry)`.
   - Location: `<statedir>/verify-cache/<key[:2]>/<key>.json`
     (`~/.ailang/state/verify-cache/…`; respects `AILANG_STATE_DIR`).
   - `Entry` = the solver outcome only: `{Schema, Key, Status, Error, ReasonCode,
     Model []ModelBinding, Duration, CreatedAt}` — **no** `SMTLib`, **no**
     `RawOutput` (re-derivable / bulky). `ModelBinding` already round-trips JSON
     (`internal/smt/encodable.go`; `verify --json` marshals it today).
   - Atomic writes: temp file + `os.Rename` in the entry directory (the
     checkpoint store's staging+rename pattern, `checkpoint_store.go:256-262`).
     Concurrent `ailang` processes writing the same content-addressed key are
     idempotent — last writer wins with identical bytes.
   - **Fail-loud-adjacent, but a legal fallback:** an unwritable/absent cache
     directory logs one warning to stderr and the run proceeds uncached
     (CLAUDE.md Principle 2 lists caching as a legitimate fallback domain; a
     missing cache must never fail a verify).
   - Disable switch: `AILANG_VERIFY_CACHE=off` (env, registered in
     `internal/config` with a reference-page row). Default on.
2. **The seam in `internal/smt`** (D2): a package-private
   `solve(script string, cfg SolverConfig) (*SolverResult, error)` that all
   internal call sites route through (`verify.go` postcondition solve,
   `checkCallObligations`, `verify_caller_requires.go`, `induction_verify.go`,
   `witness.go`'s model re-query). It computes the key, consults the store, and
   on miss calls the existing `Solve` then saves. The exported `Solve` is
   untouched (tests and external behaviour unchanged). `AILANG_DUMP_SMT` keeps
   its behaviour on misses; on a hit no temp script is written (documented in
   the flag's help).
3. **Observability:** `VerifyResult` gains `Cached bool \`json:"cached,omitempty"\``
   set when the function's postcondition solve was a hit; the human printer
   renders `✓ VERIFIED (cached) popcount` and keeps the **original** `Duration`
   from the entry (a cached 1 508 ms proof must not masquerade as a 0 ms one);
   the JSON summary gains `cached int`. This is an additive JSON key — the eval
   harness parses only the five counters (V10), so no consumer changes.

### What is and is not cached (D3)

| Solver outcome | Cached? | Rationale |
|---|---|---|
| `unsat` (verified) | yes | Stable: deterministic solver + identical script + identical binary |
| `sat` (counterexample / model) | yes | The model is stored; the existing runtime **witness replay** can re-confirm it cheaply without Z3, and does, because assembly re-runs |
| `unknown` (timeout) | yes, keyed with `timeout_ms` | Sound-pessimistic: can only withhold a proof, never fabricate one. A different `--timeout` is a different key. Recovers the invoice tail (25+ s/run) |
| solver `error` (crash, missing binary) | no | Environment faults are not facts about the program; re-raise loudly every run |
| non-solver statuses (`skipped`, `uncontracted`, no-ensures) | no | Computed before any `Solve`; no Z3 to save |

### Trust model and "replay" (D4) — the decision the request asked for

The request offered two candidates: *re-validate an unsat core* or *re-run with
the recorded tactic and seed*. **Measured: the unsat core is a dead end for our
encoding.** Experiment (V8): with `:produce-unsat-cores` and named assertions on
a real script, the core for `taxRate`'s proof is `(a1)` — **all** the assertions
— because our scripts carry the proof-relevant content in `define-fun` /
`define-const` definitions (bodies, contracts, obligation wrappers), and Z3
cores only prune *assertions*. Re-running the core still re-runs the search over
the definitions: no Truss-style order-of-magnitude. (A second sampled script was
`sat`, where no core exists at all.)

So, honestly, there is **no cheap proof certificate for Z3 results in this
toolchain**. What remains sound:

1. **Local cache = same-machine memoization.** The entry was produced by this
   machine's Z3 on a byte-identical problem. It is not trust; it is
   determinism. (This is also why the entry records `z3_version`, `goos/goarch`
   — a Z3 upgrade or platform change misses the cache by construction.)
2. **Shipped results = claims until replayed.** The publisher's manifest is
   *evidence of provenance*, not proof. The **registry validator is the replay
   authority**: it already re-runs `ailang verify --package` on every publish
   (`validate.go:126`, wall cap 120 s) with its own Z3. M2 makes that existing
   re-run the explicit replay: it must **agree** with the manifest
   (function-by-function, by name) or the publish is refused. The replay is a
   deterministic re-run with the recorded script hashes cross-checked against
   the validator's own re-encoding (same AILANG version ⇒ identical scripts,
   V6; a version skew shows up as a script-hash mismatch and is surfaced, not
   silently accepted).
3. **Cached counterexamples get the cheap re-check the request wanted:** the
   existing witness replay (`internal/smt/witness.go`, `verify.go`'s
   `Replay` option) runs the recorded model's inputs through the **real
   evaluator** with runtime contract checking. Replaying a cached `sat` through
   the runtime is cheap (no Z3) and independent of the solver — the one
   genuinely cheap re-validation this codebase already owns.
4. **Consumers trust nothing from the package.** A consumer's own verify runs
   their own Z3 (with their own warm cache). The manifest's consumer-side use
   (skipping local Z3 on an attested, unmodified installed package) is
   deliberately deferred (Future Work): it requires a signed attestation fetch
   lane and its own threat analysis, and the measured consumer pain is small
   next to the loop pain M1 fixes. **No silent fallback:** the manifest never
   influences a consumer's local verdict.

### Shipping and the registry (M2)

- **Manifest shape** (`verify-manifest` form field, built by `publish` from the
  same `measurePackageQuality` run it already performs):
  `{schema: "ailang-verify-manifest-v1", package, version, ailang_version,
  z3_version, goos, goarch, int_model, recursive_depth, timeout_ms, modules:
  [{module, functions: [{function, status, reason_code, script_sha256[]}]}]}`
  — script hashes come from the cached-key inputs already computed in M1, so
  the manifest is a projection of the publisher's own run, at ~zero extra cost.
- **Validator:** decode the field; after its own `verify --package` run,
  compare per (module, function): a validator `counterexample` against a
  manifest `verified` (or vice versa) → **PUB027 refusal** ("shipped verify
  manifest contradicted by replay"). Timeout/skip skew (either side
  inconclusive) is recorded in metadata as `replay_overlap_note`, never a
  silent pass and never a refusal — it is not a trust violation, it is noise.
  Absence of the field (older publishers) changes nothing: the badge keeps its
  current meaning, and metadata records `manifest: absent`.
- **Metadata & badge:** `metadata.json` gains `verify_manifest_agreed: bool`
  (additive key; JSON-persisted, no migration — same class as `EvalAssessment`
  additive keys). The registry index/API surfaces "verified (replayed)" only
  when the validator's own tally is clean **and** `verify_manifest_agreed`.
  Registry UI changes are cosmetic and ride the existing quality fields.

### Interaction with the pkg swarm's Z3 interface contracts (must-answer)

The swarm's lead authors `requires`/`ensures` **as the inter-package
contract**; workers fill bodies and checkpoint. Three concrete interactions:

1. **Worker edit loops get the M1 win directly**: a body edit re-verifies only
   the edited function's scripts; unchanged siblings and unchanged imported
   callees hit the cache. Under 300 s tier caps, this is the difference between
   a checkpoint bouncing once and bouncing out of the tier.
2. **A lead revision to a callee's contract (or body) invalidates dependents
   automatically**: the dependent's script physically embeds the callee's
   contract and body (V7), so the script hash changes and every dependent
   entry misses — no cross-package invalidation graph to build or forget to
   update. This is the answer to "invalidation when a callee's contract
   changes", at package scale as well as module scale.
3. **`pkg checkpoint` stores live outside packages** (`EnvCheckpointRoot`), so
   checkpoint content-hashes are unaffected by the cache (which lives under
   the state dir, not in any workspace) — the pilot's sandbox profiles that
   already permit the checkpoint store also permit the cache. The pilot's
   oracle never reads either.

### Implementation Plan

**Phase 1 (M1): the local cache** (~1.5 days)
- [ ] `internal/smt/verifycache`: store, key, entry, atomic save, disable env
- [ ] `internal/smt`: `solve` seam routing all internal `Solve` call sites;
      `VerifyResult.Cached` + printers; `internal/config` env row
- [ ] Tests: key stability/sensitivity, entry round-trip, disabled env,
      unwritable-dir fallback, Z3-counting shim (AC-1/AC-2/AC-3/AC-4)

**Phase 2 (M2): manifest + validator replay** (~1.5 days)
- [ ] `internal/pkg/quality.go`: manifest struct + `VerifyManifestField`
- [ ] `cmd/ailang/pkg_publish.go`: build + upload the manifest
- [ ] `cmd/registry-validator`: decode, compare, PUB027, metadata key
- [ ] Tests: agreement path, contradiction refusal, absent-field backward
      compat, version-skew surfacing (AC-6/AC-7)

**Phase 3: benchmark + docs** (~0.5 day)
- [ ] `bench/verify_cache_recheck/` (`run.sh` + `README.md`, the
      `bench/vm_chess_perft` pattern): cold verify / no-edit re-run / one-clause
      edit re-run on the two fixtures, printing the three wall times
- [ ] `changelogs/` entry; docs touch (verify reference: `(cached)` marker,
      `AILANG_VERIFY_CACHE`); mission-log measurement-boundary note recording
      the landing date (additive JSON key + changed human output — standing
      practice for prompt-visible text)

### Files to Modify/Create

**New files:**
- `internal/smt/verifycache/store.go` — content-addressed store (~120 LOC)
- `internal/smt/verifycache/key.go` — canonical key JSON + sha256 (~60 LOC)
- `internal/smt/verifycache/store_test.go`, `key_test.go` (~200 LOC)
- `bench/verify_cache_recheck/run.sh`, `README.md` (~80 LOC)
- `cmd/registry-validator/verify_manifest_test.go` (~150 LOC)

**Modified files:**
- `internal/smt/solver.go` — `solve` seam + cache wiring (~40 LOC)
- `internal/smt/verify.go` — `Cached` on results (~10 LOC)
- `cmd/ailang/verify_print.go` — `(cached)` case + JSON summary counter (~15 LOC)
- `internal/config/paths.go` (or `compiler.go`) — `AILANG_VERIFY_CACHE` doc row (~3 LOC)
- `internal/pkg/quality.go` — manifest struct + field const (~50 LOC)
- `cmd/ailang/pkg_publish.go` — build/upload manifest (~40 LOC)
- `cmd/registry-validator/validate.go`, `main.go` — compare + PUB027 + metadata (~80 LOC)

## Examples

### Example 1: the agent edit loop (M1)

**Before** (measured this session):
```
$ ailang verify examples/runnable/contracts/per_function_depth_verify.ail   # 4 864 ms
$ edit clamp's ensures clause
$ ailang verify examples/runnable/contracts/per_function_depth_verify.ail   # 4 902 ms — fibonacci's
                                                                            # 1 508 ms re-proved unchanged
```

**After:**
```
$ ailang verify per_function_depth_verify.ail          # 4 900 ms cold (unchanged)
$ edit clamp's ensures clause
$ ailang verify per_function_depth_verify.ail          # ~550 ms
  ✓ VERIFIED (cached) (bounded: depth 6) fibonacci  1 508 ms
  ✓ VERIFIED (cached) (bounded: depth 5) factorial     43 ms
  ✓ VERIFIED clamp                                     24 ms
```

### Example 2: publish with replay (M2)

```
$ ailang publish
  …
  Verify manifest: 14 functions, 9 verified, 1 counterexample-free, 4 without contracts
$ # validator: re-runs verify --package (its own Z3), compares per function,
$ #             refuses with PUB027 on any verified↔counterexample contradiction,
$ #             banks verify_manifest_agreed=true in metadata.json
```

## Success Criteria

- [ ] **AC-1 — key discipline (unit).** Same script + identity ⇒ same key;
      changed script bytes, `z3_version`, `timeout_ms`, `ailang_version`,
      `goos/goarch` each ⇒ different key (table-driven; each sensitivity row is
      a named subtest so a neutered term fails its own name).
- [ ] **AC-2 — no Z3 on a warm re-run (integration, counting shim).** With
      `AILANG_Z3_PATH` pointed at a wrapper that counts invocations and execs
      the real z3: run 1 spawns N ≥ 1 processes and banks entries; run 2
      (no edit) spawns **0** and reports `cached` on every previously solved
      function. The shim asserts the count, not just exit codes.
- [ ] **AC-3 — verdict identity.** `verify --json` output of a warm run equals
      the cold run's verdicts field-by-field (status, reason_code, tally
      counters, exit code); only the additive `cached` key and durations differ
      (durations are the *original* banked solve times).
- [ ] **AC-4 — callee-contract invalidation (the required test).** Fixture:
      `caller.ail` defines `goodCallee` with `ensures { result >= 0 }` and
      `caller` with an ensures depending on it; `lib.ail` exports `goodCallee`.
      Warm the cache; then change **only** `goodCallee`'s contract to
      `ensures { result >= 1 }` (a contract change, no body change); re-verify.
      Assert (a) the counting shim shows fresh Z3 processes for `caller`'s
      scripts (cache MISS — the dependent's script bytes changed because the
      callee contract is inlined), and (b) the fresh outcome reflects the new
      contract (e.g. a caller that guarantees `result >= 0` now fails its
      `result >= 1`-using obligation). A companion subtest changes only the
      callee **body** and asserts the same miss (the AST-composite key from the
      original request would have missed this case — the script key cannot).
- [ ] **AC-5 — edit-recheck benchmark (the required speed-up).**
      `bench/verify_cache_recheck/run.sh` prints the three wall times for both
      fixtures; the sprint-evaluator gate: warm no-edit re-run ≤ 25% of cold,
      and one-clause-edit re-run ≤ 25% of cold on `per_function_depth_verify`
      and ≤ 10% on `invoice.ail` (projections: ~11% and ~2%; the invoice tail
      is cached timeouts per D3). The script records the machine's Z3 version.
- [ ] **AC-6 — validator backward compatibility.** A publish upload without
      the `verify-manifest` field behaves exactly as today (no refusal, badge
      semantics unchanged, metadata `manifest: absent`); with the field, an
      agreeing replay banks `verify_manifest_agreed: true`.
- [ ] **AC-7 — PUB027 refusal.** A test upload whose manifest claims
      `verified` for a function the validator's replay refutes is refused with
      PUB027 and nothing is published. Timeout-vs-verified skew is recorded,
      not refused (asserted by a second test).
- [ ] **AC-8 — scoped gates.** `go build ./internal/smt/... ./internal/pkg/... ./cmd/ailang ./cmd/registry-validator/...`;
      `go vet` on the same set; `gofmt -l` empty; `make check-boundaries`,
      `make check-changelog`, `make check-home-isolation`,
      `make check-tmpfile-hygiene` all pass (the cache writes only under
      `AILANG_STATE_DIR`, which every hermetic test points at `t.TempDir()`).
- [ ] All tests passing; documentation updated (verify reference + config
      reference row + bench README).

## Testing Strategy

**Unit:** key stability/sensitivity table (AC-1); entry JSON round-trip incl. a
counterexample `Model`; store atomicity (kill-safe rename); disabled env;
unwritable dir → warning + uncached proceed (a cache failure can never fail a
verify).

**Integration (real Z3):** AC-2/AC-3/AC-4 via the counting-shim pattern
(`AILANG_Z3_PATH` is an established override — `internal/smt/solver.go:72`).
Z3-dependent tests follow the existing conventions in `cmd/ailang/
verify_*_e2e_test.go` (skip-loudly when Z3 is absent, never silently pass).

**Validator:** `httptest`-based publish handler tests in
`cmd/registry-validator`, the existing pattern in that package.

**Manual / benchmark:** AC-5's `run.sh` on a dev machine and in CI-bench mode;
results recorded in the mission-log entry with machine + Z3 version.

## Deferred Decisions

- Exact canonical-JSON field order and entry file layout — agent may choose
  (any injective encoding is sound; only the `schema` string is frozen).
- Cache eviction policy — agent may choose; M1 ships without one (entries are
  ~1–2 KB; a 512 MB mtime sweep is a follow-up if the dir ever matters).
- Whether `--verbose` should also print the cached script — agent may choose
  (the entry deliberately stores no script; re-encoding is cheap and exact).
- Registry UI wording for the replayed badge — agent may choose.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| A stale-entry soundness hole we haven't thought of (cache returns a verdict the current run would not produce) | High | The key covers every input `Solve` receives (script = the entire problem; identity = the entire solver environment). AC-3 is the tripwire: warm runs must equal cold runs. `AILANG_VERIFY_CACHE=off` is the emergency lever, and the design adds **no** new assembly logic |
| Z3 non-determinism across builds with the same version string (different distro builds) | Med | `z3_version` + `goos/goarch` in the key narrows it to same-platform same-version; a residual build skew can only mis-serve **pessimistic** or identical-status entries in practice, and AC-3's identity check plus the validator's independent replay bound it. Recorded, not hidden |
| Hermetic-test regressions (cache writes leaking into a real `$HOME`) | Med | Store resolves only via `internal/statedir` (which honours `AILANG_STATE_DIR`); AC-8 runs `make check-home-isolation` and `check-tmpfile-hygiene` explicitly |
| Eval measurement skew from the `(cached)` marker and faster wall times | Med | Standing practice: mission-log entry records the landing date (additive JSON key + human-output change), as every prior verify-output change did |
| Manifest/publisher version skew at the validator | Med | Skew surfaces as script-hash mismatch + `replay_overlap_note`; never a silent pass, never a wrong badge |
| Wall-cap semantics drift (`--wall-cap` no longer bounds a warm run) | Low | Documented: the cap bounds Z3 work; a warm run's cost is encoding + I/O. No code change |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No language/runtime semantics change; the cache is memoization of a measured-deterministic function (V6) |
| A2: Replayability | +1 | Banked entries make a verify outcome re-derivable and auditable (key inputs recorded per entry; manifest ships them) |
| A3: Effect Legibility | 0 | No effects change |
| A4: Explicit Authority | 0 | No capability change; the cache is local state under the state dir |
| A5: Bounded Verification | +1 | Verification cost becomes proportional to the edit, keeping Z3-in-the-loop viable inside agent tier caps |
| A6: Safe Concurrency | 0 | Content-addressed atomic writes; concurrent writers are idempotent |
| A7: Machines First | +1 | The primary beneficiary is the machine loop: measured 4.9 s → ~0.55 s and 30.5 s → ~0.6 s per re-check |
| A8: Minimal Syntax | 0 | No syntax |
| A9: Cost Visibility | +1 | `(cached)`/`"cached"` and banked original durations make avoided cost legible instead of silent |
| A10: Composability | +1 | Additive JSON keys, additive multipart field, additive metadata key; every consumer verified unaffected (V10) |
| A11: Structured Failure | 0 | Statuses unchanged; cache faults degrade loudly to the uncached path |
| A12: System Boundary | 0 | No boundary change |

**Net Score: +5** → **Decision: Move forward.** No hard violations (A1/A3/A4/A7 all ≥ 0).

## Conflict Surface

This touches no parser/typechecker path. It touches `internal/smt` (core,
semantics-sensitive), the verify observability spine, and the registry publish
protocol. What else lives on those surfaces:

1. **Existing Z3-behaviour tests.** `internal/smt/solver_timeout_test.go`,
   `cmd/ailang/verify_*_e2e_test.go`, and the witness-replay e2e tests run the
   real solver. A warm cache changes *wall time*, never outcomes; but any test
   asserting process-level behaviour (e.g. `AILANG_DUMP_SMT` file creation)
   must run with a fresh `AILANG_STATE_DIR`. The plan: hermetic tests get a
   per-test state dir in `TestMain` — one helper, not per-test special cases.
2. **The eval observability spine.** `aiVerifySection` JSON is consumed by the
   harness (`AICheckVerifyResult`, five counters — V10) and by motoko's
   done-gate. Additive `cached` key + unchanged counters = no consumer change;
   the (cached) human text is a **measurement boundary** recorded at landing.
3. **`m-contract-verification-coverage.md` (planned, v1.1.0).** It splits the
   `skipped` status taxonomy; this doc adds a `Cached` field to the same
   `VerifyResult` struct. The two sprints edit adjacent lines in
   `verify_print.go`/`verify.go` — whoever lands second rebases; the changes
   are textually disjoint (status strings vs. a new bool).
4. **`m-finetune-round9-pkg-swarm-worker.md` (planned).** Its Habit P3 teaches
   counterexample-repair loops; M1 makes those loops cheaper but changes no
   prompt-visible contract semantics. No conflict, but the fine-tune data
   pipeline should record the landing date (its episodes embed verify output
   transcripts with durations).
5. **Registry validator protocol.** Older validators receiving a
   `verify-manifest` field ignore it (multipart fields are read by name);
   newer validators receiving older publishes see absence. The `attested`
   field is the on-disk precedent for exactly this shape (V5).
6. **The checkpoint store and pilot sandboxes.** The cache lives under the
   state dir — outside every package — the same class of location as the
   checkpoint store, whose "must lie outside every package directory" rule
   (`config/paths.go`) exists precisely so a store cannot change the hashes
   keyed by package content (V4).
7. **`AILANG_DUMP_SMT` users.** Hits write no temp script (nothing was sent to
   Z3); misses behave exactly as today. Help text updated; no golden depends
   on dumped filenames (V9).
8. **Do-not-touch neighbours:** `internal/test/reporter.go`,
   `eval_suite_finalize.go`, `registry-validator`'s HTTP index cache
   (`registryCache` — an index/metadata cache, unrelated; V2) all carry
   `"cache"`-shaped names that must not be "helpfully" merged with this store.

**Programs/flows that MUST still work unchanged:** every existing
`ailang verify`/`ai-check`/`check --verify` invocation with a cold or disabled
cache is byte-identical to today (the seam is a pure pass-through on miss —
AC-3's cold run is the regression test); `ailang publish` from a binary older
than M2; `ailang pkg checkpoint` hash stability (nothing in any workspace
changes).

## Verification Log

All commands run 2026-12-15 in this session's container at `dev` = `32083c8`
(`ailang --version` → `AILANG v1.0.0, Commit: 32083c8`), Z3 4.8.12 via
`/usr/bin/z3`. Empty/negative results carry a known-positive control in the
same call.

| # | Claim | Command | Observed |
|---|---|---|---|
| V1 | No verify-result cache exists in `internal/smt` | `grep -rni "cache" internal/smt/*.go \| grep -v _test \| wc -l` | `0` (control: same grep without `-v _test` fires on test names) |
| V2 | The request's "only cache hit is prompt caching in ai_step.go" is right; the registry's `cache` is index/metadata only | `grep -rni "cache" cmd/ailang/verify*.go cmd/ailang/ai_check*.go cmd/ailang/pkg_quality*.go cmd/registry-validator/*.go \| grep -v _test` | `ai_step.go`: LLM prompt-cache telemetry; validator: `registryCache` (index/API metadata, TTL 5 min) + `Cache-Control` headers. No verify/proof result cache anywhere |
| V3 | `ailang verify` re-solves on every invocation (the premise) | Timed runs: invoice cold 30 592 ms, no-edit re-run 30 432 ms, one-clause edit 30 467 ms | Re-run and edit runs pay the full cost again; no memoization |
| V4 | A store inside a package directory would corrupt content-keyed hashes; the repo already has this rule | `grep -n "outside every package" internal/config/paths.go` | `EnvCheckpointRoot`: "Must lie outside every package directory, or a checkpoint would change the hash it is keyed by" |
| V5 | The `attested` multipart-field precedent exists verbatim | `grep -n "AttestedFormField" internal/pkg/quality.go` | `quality.go:32`: `const AttestedFormField = "attested"`; uploaded in `pkg_publish.go uploadTarball`, banked by the validator |
| V6 | Generated SMT scripts are byte-deterministic across runs | Two `AILANG_DUMP_SMT=1 ailang verify invoice.ail` runs; md5 + size per script, sorted by function header, diffed | `IDENTICAL ACROSS RUNS` — 19 scripts, e.g. `taxRate 9c312fcb8d92 384`, five `main` scripts at 29 461 B each |
| V7 | A callee's body AND contract are physically inlined into the caller's script (so a contract-only composite key is unsound, and script-hash invalidation covers callee changes) | Read of `; Verification of invoiceTotal` script | Contains `(define-fun applyTierDiscount … (let …))` (full body) **and** a synthesized `(define-fun $ob_%int64@applyTierDiscount …)` obligation wrapper |
| V8 | Unsat-core replay is not a cheap re-check for our encoding | `z3 -smt2` on the real `taxRate` script rewritten with `:produce-unsat-cores` + `:named` assertions; `get-unsat-core` | `unsat`, core = `(a1)` = **all** assertions; the proof content lives in `define-fun`s that cores do not prune. Companion script sampled (`applyTierDiscount` obligation) is `sat` — no core exists |
| V9 | No golden pins verify output (additive output keys are safe) | `grep -rln "VERIFIED\|Solver: Z3" goldens/` | Empty (rc=1; control: `ls goldens/` fires) |
| V10 | The eval harness parses only the five verify counters — no per-result fields — so an additive `cached` key cannot affect it | Read `internal/eval_harness/verify.go:30-55` | `AICheckVerifyResult` = `{Available, Verified, Counterexample, Inconclusive, Skipped, Errors}`; no `Results`, no per-function parse |
| V11 | PUB027 is unallocated | `grep -rho "PUB[0-9]\+" internal/ cmd/ docs/ registry/ \| sort -u` | Highest allocated = `PUB026`; `PUB027` free |
| V12 | The validator already re-runs the whole package through Z3 at publish (the replay authority exists) | `grep -n "verify --package" cmd/registry-validator/validate.go` | `validate.go:126`: `ailang verify --package . --json --wall-cap 120s` (`verifyWallCap = 120 * time.Second`) |
| V13 | `smt.Z3Version()` exists for the key identity | `grep -n "func Z3Version" internal/smt/solver.go` | `solver.go:416` |
| V14 | Z3 share of verify wall time justifies the scope (Step 1 gate) | Timings above | invoice ≈ 98%, per_function_depth ≈ 90%, board ≈ 58% — Z3 is the bottleneck; **no rescope** |
| V15 | `check-boundaries`, `check-home-isolation`, `check-tmpfile-hygiene` targets exist for AC-8 | `grep -n "check-boundaries\|check-home-isolation\|check-tmpfile-hygiene" make/ci.mk` | All three present in `make/ci.mk:11` (`ci` target) |
| V16 | Duplicate gate: no existing/planned doc covers verify caching; the neural search's high-score hits are false positives | Manual read of the top plausible match `m-v1-verification-honesty-and-semantic-decisions.md` (`grep -n -i "cache\|replay\|proof"` → one unrelated Z3-Int wrap line); plus targeted `grep -rli "verify" design_docs/planned/` review | No coverage anywhere; the create-script's 0.90–1.00 neural scores pointed at `m-mcp-file-handoff` / `m-bytecode-strict-256-reg-ceiling` (unrelated domains) — recorded as search-quality false positives, cleared by reading |
| V17 | Solve is exec-per-script with a per-function timeout budget (+grace), so timeout outcomes are budget-keyed facts | Read `internal/smt/solver.go:125-200` | `z3 -smt2 -T:<n> <tmpfile>` per call; `solverKillGrace`; timeout → `StatusUnknown`/"solver timeout" |
| V18 | Per-function Z3 timings are already surfaced (benchmark instrumentation exists) | verify human output | e.g. `✓ VERIFIED (bounded: depth 6) fibonacci 1.508018314s` |

**Language-claim gate (`ailang check`)**: this doc makes **no** "AILANG
does/doesn't support X" claims — it changes Go tooling below the verifier, not
the language. N/A, stated explicitly rather than skipped silently.

**Negative-existence claims in this doc and their evidence:** "no verify-result
cache" (V1–V3), "no golden pins verify output" (V9), "harness parses only
counters" (V10), "PUB027 unallocated" (V11), "no doc covers this" (V16). Each
carries its grep/read row above.

## Related Documents

- [ai-language-landscape.md](../../ai-language-landscape.md) — the living
  tracker; Truss (row 43: `package.proof` replay), Blood (row 45: per-function
  result caching), Silk (row 44: tokens-per-second). This doc is the AILANG
  answer to those three rows' shared insight.
- [m-contract-verification-coverage.md](v1_1_0/m-contract-verification-coverage.md)
  (planned, same version) — splits the `skipped` status on the same
  `VerifyResult`/printer surface; textually disjoint changes, second-lander
  rebases (Conflict Surface item 3).
- [m-finetune-round9-pkg-swarm-worker.md](v1_1_0/m-finetune-round9-pkg-swarm-worker.md)
  — the pkg swarm whose Z3 interface contracts and 300 s tier caps are the
  second measured beneficiary (Conflict Surface item 4).
- [m-verify-soundness-coverage-program.md](../v0_61_0/m-verify-soundness-coverage-program.md)
  — origin of the witness replay (`witness.go`) this design reuses as the
  cheap re-check for cached counterexamples.
- [m-pkg-quality-ladder] lineage (headers in `internal/pkg/quality.go`) — the
  publisher/validator quality split this design extends with the manifest.

## References

- Verification log above (all first-party, this session, `32083c8`)
- CLAUDE.md Principle 2 (caching is a legal fallback domain; no silent
  fallbacks where data integrity is at stake — the manifest trust model)
- Truss README (`github.com/finiteloop/truss`) — `package.proof`,
  `truss proof update`, "order of magnitude faster" replay claim
- Z3 SMT-LIB2 `:produce-unsat-cores` semantics (cores prune assertions, not
  definitions — the V8 measurement)

## Swarm Execution Contract (Optional — single-agent)

Not a swarm target. Single sprint; the three milestones land in order (M1 is
independently valuable; M2 depends on M1's key inputs only for the manifest's
script hashes).

## Future Work

- **Consumer attested-verify lane:** `ailang verify --package <installed>`
  consulting a signed registry attestation (hash-matched) as an explicit,
  surfaced outcome lane — requires a signature scheme for metadata and its own
  threat analysis (deferred; the trust model section explains why the first
  slice stops at the validator).
- **Unsat-core narrowing for the validator's replay:** re-run only the
  assertion-subset scripts when a core is strictly smaller — V8 shows the win
  is marginal for our encoding, so it is parked unless the validator's 120 s
  wall cap becomes a publish bottleneck.
- **Cache eviction sweep** (mtime, size-capped) if the store ever grows past
  a few hundred MB.
- **A Truss-style proof-term checker** would require moving off raw Z3 `unsat`
  (e.g. Dafny-style verification conditions with certificate-producing
  solvers) — a language-level investment, not a tooling one.

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15
