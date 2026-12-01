# Sprint plan for M-FIRST-CLASS-BITWISE-OPS

[Approved design](m-first-class-bitwise-ops.md) · v1.1.0 · origin/dev at `17ff1d521`

Ship seven strict-VM bitwise opcodes and per-goal BV64 verification, then use chess perft, replay and contracts to validate both paths. Phase 0 precedes independent Phase 1 and Phase 2 tracks. Phase 3 joins them.

**Ruling**. Mark approved F1 on 2026-11-30 in an attended session. The body pre-check and contract encoder are the two triggers covered by the ruling. Quorum ran twice, V18–V24 and TST-BITOP-13 through TST-BITOP-17 record the answers, and the re-quorum guardrail is spent. There are no open human-decision gates in the approved design. H1 measurements and W5 status are execution checks. Coordinator sprint-plan approval precedes execution.

## Schedule and estimate

Plan for **5 working days**, about **1,085 changed lines** including tests, benchmark and docs, and medium-high risk concentrated in goal/callee sort consistency and solver evidence. Budget is about 217 LOC/day for sizing. Keep implementation slices within a roughly 60–90-minute executor run where practical, with additional time reserved for corpus runs, base-vs-head timing reruns and integration. The estimate includes roughly 25% contingency over the frozen design's itemized 840-line estimate. The seven-day velocity script saw only the design approval in this shallow checkout. Recent changelog work on strict-VM traps and verifier coverage confirms the relevant surfaces. Archived VM Quick Wins and chess plans completed their recorded work (5/5 and 6/6), with planned rates of 270 and 193 LOC/day. The SMT preflight sprint recorded 1,628 changed lines against 1,540 estimated, without actual days. These support sizing comparisons. The checkout provides no measured recent LOC/day or completion-time average. The planning host has no `make` or Go on PATH, so coverage and source-pin execution baselines are Phase 0 work on an executor host.

| Day | Work and exit evidence |
| --- | --- |
| 1 | Bank both Phase 0 baselines. Start VM lowering and verifier trigger work once both are available. |
| 2 | Complete VM dispatch/OR and parity, and encode scalar BV64 terms and callee sorts in parallel. |
| 3 | Complete H1 measurements on the VM track and BV64 obligations/evidence on the verifier track. Start the same-settings gap-map comparison. |
| 4 | Close gap-map and callee-boundary checks. Integrate chess KPI and contracts. Run correctness checks before base-vs-head timings. |
| 5 | Finish perf evidence, limitations/probe/prompt/changelog, and focused validation. Reserve time for solver or timing reruns. |

## Registry reuse

Every milestone records a `none` dependency decision in sprint JSON. This sprint changes in-tree infrastructure and measures an existing in-tree example. There are no package-like capabilities that require a registry search.

## Milestones

### P0_PERF · Phase 0 — Capture VM performance baselines ✅

Estimated changed lines including tests **0**. Dependencies **none**.

Build the pinned source with `make build` and keep that binary as the **base** (`bin/ailang-base`) for every later timing. No particular host is needed: every timing gate is an interleaved base-vs-head A/B on the executor's own host in one run (≥ 5 repeats each, medians), so absolute seconds are recorded, never gated. On that host, reproduce V8/V9 with strict bytecode: paired 5M-iteration arithmetic/bitwise loops, start-position perft at depths 4 and 5, Position 3 at depth 4, and start-position search at depths 3 and 4. Save timings, CPU profile top 30 for perft(4) and depth-4 search, and host/build metadata under `.ailang/state/perf/`. Preserve the exact probe inputs and measurement method for follow-up runs.

- [x] Bank baseline timings, the opcost ratio and both top-30 profiles with source SHA, binary version, host and repeat settings.

### P0_VERIFY · Phase 0 — Capture the default verification map and callee count ✅

Estimated changed lines including tests **50**. Dependencies **none**.

Run `go run ./tools/verify-gap-map --ailang ./bin/ailang --only ailang-examples,stdlib --add stdlib=std --state <sprint-state-dir>` from the repo root with the default integer model. Bank per-function verdicts and reasons from the gap map. Also retain raw verification evidence for sort checks, since the gap-map snapshot does not carry the numeric model. Capture a TST-BITOP-13 control and a pre-change int64 verdict record for chess board contracts. Use existing callee resolution data or a temporary diagnostic at `CalleeDef.Opaque`/`IsContract` to count unique decided goals with at least one opaque or contract-only helper rejected for a bitwise builtin; retain caller/helper pairs and separate subtotals. Record solver version, corpus denominator and collection errors.

- [x] TST-BITOP-08 and TST-BITOP-13 baseline inputs are recorded, with a reproducible unique-goal count for opaque or contract-only bitwise callees.

### P1_LOWER · Phase 1 — Lower builtin references and wire bytecode ✅

Estimated changed lines including tests **145**. Dependencies **P0_PERF, P0_VERIFY**.

Add the seven stmt kinds in `internal/gen/stmt/stmt.go`. Route saturated unary/binary applications at `internal/gen/lower/expr.go:255` by builtin identity before the generic fallback. Put the routing table in `internal/gen/lower/bitwise.go`. Append bytecode opcodes with stable existing IDs, wire compiler emission, names, disassembly operands and image validation. W5 is open on the source pin: include `mod_Int → stmt.OpMod → bytecode.OpMod` in this route, rechecking at execution head to avoid duplicating a landed W5. Preserve generic handling of other call shapes.

- [x] TST-BITOP-01 and TST-BITOP-03 inspect compiler output for opcode routing from syntax and explicit builtin references.
- [x] If W5 is open, disassembly shows MOD for integer % and evaluator/VM results and modulo-by-zero error metadata agree.

### P1_RUNTIME · Phase 1 — Implement VM execution and std/math OR ✅

Estimated changed lines including tests **160**. Dependencies **P1_LOWER**.

Implement inline integer execution, with supporting logic in `internal/vm/vm_bitwise.go` and compact dispatch in `vm.go`. Reuse the runtime shift error shape and preserve Go semantics for wide counts. Call the existing OR builtin from `std/math.ail` and freeze-check its interface. Add parity cases in `vm_bitwise_test.go` and use existing examples and stdlib doc-tests.

- [x] TST-BITOP-02 matches results or the RT_SHIFT message, reason and amount across evaluator and strict VM for all seven operators, MIN/MAX/-1 and counts 0/1/63/64/65/-1.
- [x] TST-BITOP-04 disassembles std/math.bitwiseOr to one BOR and passes its doc-tests; make freeze-stdlib reports no interface drift.

### P1_PARITY · Phase 1 — Measure opcode cost and bank parity results ✅

Estimated changed lines including tests **70**. Dependencies **P1_RUNTIME**.

Run `tools/vm_parity_diff.sh` and the chess replay checks. Compare opcode and temporary native BuiltinTable routes against the same Phase 0 opcost driver with matching host, repeats and inputs. Record both numbers and the H1 measurement in the implementation report. Deliver the requested opcode route; flag any measurement that contradicts H1's faster-route premise. Keep the native experiment isolated from the deliverable.

- [x] TST-BITOP-09 runs all four chess replays twice per engine with byte-identical committed outputs.
- [x] TST-BITOP-11 preserves integer_literals and SplitMix64 seed 0/42 outputs on both engines.
- [x] Strict-VM bitwise/arithmetic opcost ratio is ≤ 1.5×, with both H1 alternatives recorded and no new parity-diff failures.

### P2_TRIGGER · Phase 2 — Route the two existing skip causes ✅

Estimated changed lines including tests **145**. Dependencies **P0_PERF, P0_VERIFY**.

Use the typed builtin identity from the body pre-check (including lambda bodies) and from application errors wrapped by requires/ensures encoding. Retry the entire goal once with per-encode BV64 mode only when the existing blocker is one of the seven bitwise names. Put retry/mode helpers in `internal/smt/bv64_mode.go`; keep the edits to `encodable.go` and `codegen.go` small. Thread the mode through callee resolution and encodability, including opaque/contract-only declarations, inlines and unrolls.

- [x] TST-BITOP-13 keeps the control caller Int-encoded with the same verdict and reasons as Phase 0.
- [x] TST-BITOP-17 covers the typed contract-encoder trigger with an arithmetic body, plus requires/ensures and unrelated unsupported-application routing checks.

### P2_TERMS · Phase 2 — Encode scalar BV64 terms and callees ✅

Estimated changed lines including tests **195**. Dependencies **P2_TRIGGER**.

Put sort/literal/operator dispatch in `internal/smt/bv64_terms.go`. Use one sort throughout the goal and its resolved callees. Encode signed comparisons, truncating signed division/remainder, wrapping arithmetic, all seven bitwise operations and large shifts. Match runtime MIN/-1 and MIN%-1, and keep division by zero under the existing partial-correctness rule for runtime traps. Remove or mode-gate ill-sorted pre-lowering operator entries. Fail with the scalar-only detail for int-carrying ADTs, records or lists. Check signed decoding of model values for replay.

- [x] TST-BITOP-05 finds sq = 63, with signed MIN result; TST-BITOP-06 proves the b > 0 variant in both models.
- [x] TST-BITOP-12 returns a scalar-only unsupported_encoding skip; TST-BITOP-14 proves the masked inc caller with a BV64-sorted helper.
- [x] TST-BITOP-15 checks positive-divisor proof and zero-divisor verdict parity, with MIN/-1, MIN%-1 and counts ≥ 64 covered as V19/V20 controls.

### P2_OBLIGATIONS · Phase 2 — Preserve D2 obligations and report evidence ✅

Estimated changed lines including tests **140**. Dependencies **P2_TERMS**.

Add BV signed overflow predicates for body add/sub/mul/neg and signed nonnegative shift obligations, reusing the numeric obligation channel in `codegen_numeric_obligations.go` (extract companion `bv64_obligations.go` if needed). Encode overflow portably, independent of the solver version: add/sub/neg by 65-bit sign extension (`(not (= (bvadd (sext1 a) (sext1 b)) (sext1 (bvadd a b))))`), and mul by 128-bit sign extension. The executor's Z3 may predate `bvsaddo`/`bvssubo`/`bvsmulo`/`bvnego` (the planning host has 4.8.12). On Z3 4.16.0 the 65-bit forms were proven equivalent to `bvsaddo`/`bvssubo`/`bvnego` (unsat in 0.01 s), and the 128-bit form equals `bvsmulo` for a constant multiplier (5 s). For variable × variable the general equivalence proof times out at 120 s, so a mul overflow obligation may hit the per-goal timeout. It must then be reported as `solver_timeout`, never as a pass. Add a unit test that runs both encodings where the solver has the built-ins and requires agreement. Emit `numeric_model.int_sort` per goal and add `shift_negative` to `internal/verification/evidence.go`. Run the same gap-map corpus and settings against the Phase 0 snapshot and record bitwise skip-to-decision and residual scalar-only counts in the Implementation Report. Complete the TST-BITOP-17 end-to-end check with the arithmetic-body control.

- [x] TST-BITOP-07 reports shift_negative as a violation under both integer models.
- [x] TST-BITOP-16 reports an int_overflow caveat by default and int64 violation at b = MIN; TST-BITOP-06 still verifies under b > 0.
- [x] TST-BITOP-17 verifies the contract-only bitwise goal as BitVec64; TST-BITOP-08 and TST-BITOP-13 preserve verdicts and Int sort for unaffected goals.

### P3_CHESS · Phase 3 — Add the chess KPI and bitboard contracts ✅

Estimated changed lines including tests **115**. Dependencies **P1_PARITY, P2_OBLIGATIONS**.

Add `bench/vm_chess_perft/` as a strict-VM workload in `tools/bench_workloads.sh` and `tools/perf_sweep.sh`, reusing `examples/chess/perft.ail` and the Position 3 fixture. Add the single-bit contract to `examples/chess/board.ail`; retain the existing popcount bound and edge cases, recording the bounded verifier outcome for recursive popcount. Add the file-a knight mask contract if its goal encodes as scalar. Compare `ailang verify --int-model=int64 examples/chess/board.ail` against existing verdicts and record expected changes from added contracts and resolved bitwise skips. Check exact perft counts, then byte-identical replays, then board verdicts before timing.

- [x] TST-BITOP-10 asserts strict-VM perft(4) counts 197,281 and 43,238 before timing.
- [x] TST-BITOP-09 passes on the integrated build; TST-BITOP-08 retains Int verdicts for coordToSq, fileOf and rankOf.
- [x] Interleaved base-vs-head A/B on the same host (≥ 5 repeats each): start-position strict-VM perft(4) median speedup ≥ 1.4× over `bin/ailang-base` (the design's 1.41 s → 1.0 s target, expressed host-independently), and `adaptBuiltin` is absent from the head's chess profile top 30. Bank both binaries' numbers in the perf snapshot.

### P3_DOCS · Phase 3 — Update limitation coverage and release notes ✅

Estimated changed lines including tests **65**. Dependencies **P3_CHESS**.

Revise the bounded-Z3 entries in `docs/LIMITATIONS.md` and `docs/docs/reference/limitations.md` for per-goal scalar BV64 and residual limits. Delete `docs/limitation_probes/bounded_z3_bitwise.ail`, which asserts the lifted blanket skip. Preserve probe-gate coverage for any documented residual limitation as required by the gate. Update the teaching prompt through the prompt workflow because v0.16.20 lists bitwise among skips. Add a `### ` changelog fragment under `changelogs/unreleased/` noting that previously skipped contracts can now fail.

- [x] Both limitations pages and the probe agree with TST-BITOP-12, TST-BITOP-13 and TST-BITOP-17.
- [x] Focused integration gates pass and the report links executable checks for all TST-BITOP-01 through TST-BITOP-17.

## AILANG example checklist

AILANG prompt version loaded: v0.16.20. The executor loads the active prompt from its own source build before editing `.ail` files.

| Module | Contracts | Effects | Inline tests |
| --- | --- | --- | --- |
| `std/math.ail` | skip: the OR body is a drop-in replacement with existing API and parity coverage. | include existing pure `! {}` signature. | include existing OR doc-tests and logical shift by 64. |
| Scalar BV64 verifier fixtures | include `requires` and `ensures` for signed bit, clear-lowest, arithmetic callee and contract-only cases. | include `! {}`. | skip: verifier-specific outcomes and runtime parity are asserted by named Go/integration cases. |
| `examples/chess/board.ail` | include `bit(sq: int) -> int` with square range and nonzero single-bit result, preserve `popcount`'s 0..64 bound, and include a file-a knight mask guarantee where scalar encodable. | include existing `! {}` signatures. | include bit tests for squares 0 and 63, existing popcount cases and a file-edge knight case if the scalar contract lands. |
| `bench/vm_chess_perft/` driver | skip: the harness checks both exact perft counts. | include pure `! {}` computation and `! {IO}` only at a printing entry. | skip: TST-BITOP-10 checks both benchmark positions end to end. |

## Integration validation

- Run `make test-changed` against the implementation base, plus targeted Go tests for lowering, bytecode, VM, SMT and evidence. Run `make check-file-sizes check-changelog verify-stdlib verify-examples check-limitation-probes freeze-stdlib`. Use `ailang check` and `ailang test` on touched AILANG modules and the appropriate prompt checks for the prompt revision.
- Use the named tests as the coverage target for every changed opcode, both retry paths, both numeric models and scalar-only skips. Publish test-ID-to-command mappings and the before/after evidence in the design's Implementation Report. Distinguish tested recursive bounds and observed solver verdicts for popcount.
- Keep timing separate from correctness runs. Record Z3 version (the design validated 4.16.0; the planning host has 4.8.12), profiler settings, hardware and repetitions. Compare base and head binaries on the same host in one interleaved run. If a benchmark or corpus run fails, retain its diagnostics and rerun after fixing the cause before claiming the gate.

All ten milestones are complete. The [Implementation Report](m-first-class-bitwise-ops.md#implementation-report) records the focused gates and the broader executor limitations.
