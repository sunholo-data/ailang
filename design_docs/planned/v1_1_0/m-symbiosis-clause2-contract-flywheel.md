# M-SYMBIOSIS-CLAUSE2-CONTRACT-FLYWHEEL: Non-Vacuous Z3 Contract-Triple Flywheel, `TST-CORPUS-01` 34-Benchmark Quarantine Seal, and `(12B, 27B)` SFT Pool Builder

**Status**: Planned (Zero-GPU `D-6` AILANG Z3 non-vacuity referee, 34-benchmark `TST-CORPUS-01` quarantine seal, and module-disjoint `(12B, 27B)` pool builder landed `2027-01-02`; live rig `:nvfp4` harvesting and `motoko-ext-ailang-lint` paired eval `[GPU-NEEDED]`)
**Target**: `v1.1.0+` (Symbiosis Mission — Queue Item 9(e) & 9(b), Clauses 2 & 4)
**Priority**: P1 (Medium)
**Traces to**: [symbiosis-mission.md](../../symbiosis-mission.md) (Clauses 2 & 4, Queue Items 9e, 9b, 6), [m-symbiosis-clause2-compiler-graded-self-training.md](m-symbiosis-clause2-compiler-graded-self-training.md), [m-symbiosis-ai-contract-linter-cost-audit.md](m-symbiosis-ai-contract-linter-cost-audit.md), [m-finetune-corpus-v2.md](../../implemented/v1_1_0/m-finetune-corpus-v2.md) (`Bucket C` / `TST-CORPUS-01` / `TST-CORPUS-05`)

---

## 1. Problem Statement & Cross-Layer Reality Check (`2027-01-02`)

Symbiosis **Queue Item 9(e)** (*Clause 2 self-training flywheel*) asks to bank every non-vacuous Z3-proved `(function, contract, tests)` triple proposed by `ai_contract_linter` (`marked/ailang-gemma-4-12b:nvfp4`, `Best-of-2`) into the compiler-graded self-training pool for future `12B` and `27B` rounds, while **Queue Item 9(b)** asks to measure paired eval uplift (`ailang eval-paired`) on `logic_error` and cross-package caller-`requires` benchmarks via an opt-in `motoko` `SolverJudge` pass (`motoko-ext-ailang-lint`).

Auditing the live `sunholo-data/ailang` tree (`v1.10.3`, World daemon `AILANG v1.8.0` `0779af9`, `TestNoOpsTreesInPublicRepo` passing) across `cmd/ailang/verify_mutants.go`, `tools/pkgpar_swarm/clause2_selftrain_rules.ail`, `design_docs/implemented/v1_1_0/m-finetune-corpus-v2.md`, and `design_docs/motoko-mission.md` exposed **four concrete cross-layer join gaps**:

### Join Finding 1 — `ailang verify --mutants` passes vacuous `ensures { true }` when tests kill mutants, and false-fails per-function proposals in partially-contracted modules (`Language ↔ Non-Vacuity Referee`)

Inspecting `cmd/ailang/verify_mutants.go:215-266, 354-384` and `cmd/ailang/verify_mutants_test.go:90-131` (`TestVerifyMutants_KilledByTest`) proved two hazards when using `ailang verify --mutants` (`ailang.verify.mutants/v1`) as an automated contract non-vacuity referee:
1. **Test kills mask vacuous postconditions (`killed_by_proof == 0`)**: If `AILANG 12B :nvfp4` proposes `ensures { true }` (or `ensures { result == result }`) alongside passing inline `tests [...]`, `ailang verify` reports `verified: 1` and `ailang verify --mutants` kills the body mutant via `runMutantTests` (`KilledBy: "test"`, `Summary.KilledByProof == 0, Summary.KilledByTest >= 1`), setting `mr.RawPassed = true` and exiting `0` (`"passed": true`). Banking triples on `verify --mutants` exit `0` admits tautological `ensures { true }` contracts into SFT pools.
2. **Whole-module `uncovered_verified_functions` rejects single-function proposals (`verify_mutants.go:215-221, 257-266`)**: `runOneMutantManifest` requires `Mutants` to cover *every* verified function in the `.ail` file (`len(mr.UncoveredVerifiedFunctions) == 0`). Proposing a contract on one uncontracted function `f_new` inside a module where sibling `f_existing` already has a verified contract exits `1` (`"passed": false`, `uncovered_verified_functions: ["f_existing"]`) even when `f_new`'s contract killed `100%` of `f_new`'s body mutants by Z3 proof.
- **Action**: Routed [verify-mutants-lacks-proof-kill-and-function-scope.md](../ailang-core-triage/verify-mutants-lacks-proof-kill-and-function-scope.md) to `ailang-core-triage` per the Boundaries table, and implemented per-target-function `ailang.verify.mutants/v1` parsing (`parseMutantsReportForFunction`) + Z3-proved `killedByProof >= 1` enforcement (`passesNonVacuousContractReferee`) directly in `tools/pkgpar_swarm/`.

### Join Finding 2 — Queue Item 6's trajectory filter (`clause2_selftrain_rules.ail`) rejected all Item 9(e) `:nvfp4` / `27B` triples and lacked a non-vacuity check (`Item 9e ↔ Item 6`)

- `clause2_selftrain_rules.ail::isOnPolicy12BAttempt` rightly forbids 4-bit `:nvfp4` for *multi-turn agent trajectory rollouts* (`75.0% → 41.7%` Core collapse) and restricts family to `gemma-4-12b` `G >= 2` rollout variance groups, while `passesCompilerReferee` had zero `killed_by_proof` non-vacuity input.
- In Item 9(e), co-resident `:nvfp4` (`8.5 GB`, `Best-of-2`, `7/12 = 58.3%` non-vacuous PoC yield on `06cbf753`) acts strictly as a **specification proposer** on clean pure functions: raw 4-bit thinking scratchpads are stripped (`Field Note 11`), `Generator != judge` is enforced by 4-stage compiler + Z3 `--strict` + `ailang test` + Z3 proof-kill (`killedByProof >= 1`), and verified canonical specification rows (`TST-CORPUS-05`) feed both `12B` (`<= 12,288` tokens inside `16,384`) and `27B`/Tier-2 (`<= 32,768` tokens) rounds.

### Join Finding 3 — `TST-CORPUS-01` Quarantine Superset (`34` benchmarks + `_vN` stems + `task-chess`/`task-inventory`/PLE paths)

- `m-finetune-corpus-v2.md:111-133` (`quarantine.json` v2 / `verify_quarantine.py` in `ailang-ops`) hard-fails (`exit 1`) not only on the `25` `heldout.json` IDs, but also on **9 Frontier / Long-Frontier / Reimplement benchmark IDs** (`docx_reimplement`, `markdown_reimplement`, `ssa_constant_fold`, `contract_rle_roundtrip`, `contract_sorted_merge`, `commonmark_emphasis`, `gauntlet_10`, `legal_obligation_engine`, `quine`), `_v\d+` successor stems (`merge_sort_v3`), and `benchmarks/**`, `task-chess/**`, `task-inventory/**`, `examples/chess/**`, `chess_perft.ail`, `docx_parser.ail`, `markdown_parser.ail`, `thirdparty-bench/**`, `ple-*`, `testdata/**`, `pkg/chess/*`, and `pkg/inventory/*`.
- Encoded all **34** benchmark YAMLs + `_vN` stem stripping + `TST-CORPUS-01` path/module/PLE bans in `clause2_contract_flywheel_rules.ail` and `clause2_contract_flywheel.ail` (sealing all 34 live `benchmarks/{,retired/}*.yml` prompts at `sha256:7fd01005c0e7f668674cc4a07f1f8addc2a1e14491e29ab113a2b4b8a04dca70`), and updated Queue Item 6's attended rig note so rollout sampling never feeds quarantined `task-inventory` / `task-chess` paths into `verify_quarantine.py`.

### Join Finding 4 — Item 9(b) `motoko-ext-ailang-lint` Harness Boundary Routing (`Symbiosis ↔ Motoko`)

- `workspace-search` across `5,473` `design_docs/` files confirmed `motoko-ext-ailang-lint` was never queued in `design_docs/motoko-mission.md`. Routed **Row 29** (`[PARKED — routed from symbiosis-mission.md item 9b; after row 24]`) to [motoko-mission.md](../../motoko-mission.md) per the Symbiosis Boundaries table, and specified the exact `[GPU-NEEDED]` paired `logic_error` & downstream `uncontracted_requires_violations` (`cmd/ailang/ai_check.go:53`) evaluation protocol in `symbiosis-mission.md`.

---

## 2. `D-6` AILANG Flywheel Architecture (`tools/pkgpar_swarm/`)

1. **`tools/pkgpar_swarm/clause2_contract_flywheel_rules.ail`** (`! {}`, **`6/6` exported pure functions Z3-proved via `ailang verify` in `5.2–6.0 ms` each, `0` caveats, `0` uncontracted, `0` skipped**):
   - `isQuarantinedEvalBenchmarkId(taskId)` — exact blocklist of all **34** sealed Held-Out, Retired, and Frontier/Reimplement benchmark IDs.
   - `isAllowedContractProposer(modelFamily, quantTag, isForeignApiModel)` — enforces `D-4` (rejects all OpenRouter/OpenAI/GPT/Codex proposers; admits local `gemma-4-12b` `nvfp4`/`mxfp8`/`q8_0`/`bf16` and local `qwen3.8-27b` / `qwen4-35b-a3b`).
   - `passesNonVacuousContractReferee(...)` — Z3-proves `(killedByProof >= 1) || (!result)`, `(nonEquivMutantsTotal >= 1 && survivedMutants == 0 && invalidMutants == 0) || (!result)`, `(testsFailed == 0 && testsPassed >= 1) || (!result)`, and `(!isSelfGradedOnly && isPureExport && hasEnsuresClause && !hasTodoStub && checkPassed && funcVerifyVerified && verifyCounterexamples == 0 && verifyErrors == 0 && uncontractedRequiresViolations == 0) || (!result)` (`0` `int64` overflow caveats).
   - `admitContractTripleToFlywheel(...)` — strict priority classification into `reject_quarantined_or_neardup`, `reject_disallowed_proposer`, `reject_vacuous_or_unverified`, `admit_counterexample_repair_triple`, or `admit_verified_contract_triple`.
   - `selectBestContractProposal(...)` — deterministic `Best-of-N` selector upgrading only on strictly higher Z3 proof-kill count (`candidateProofKills > currentWinnerProofKills`).
   - `fitsTargetRoundTokenBudget(estimatedTokens, targetPool)` — enforces `12B` (`1..12,288` tokens) and `27B`/Tier-2 (`1..32,768` tokens) ceilings.

2. **`tools/pkgpar_swarm/clause2_contract_flywheel.ail`** (`! {IO, FS}`, zero `Env` cap):
   - Loads all **34** `benchmarks/{,retired/}*.yml` specs (`O(N)` YAML `task_prompt` extraction + 64-bit `std/simhash` fingerprinting at `quarantine_seal_sha256: "sha256:7fd01005c0e7f668674cc4a07f1f8addc2a1e14491e29ab113a2b4b8a04dca70"`), enforces `TST-CORPUS-01` path/module/PLE/`_vN` bans, parses `ailang.verify.mutants/v1` scoped to `targetFunction`, strips raw 4-bit thinking scratchpads, deduplicates by `(module_path, function_name)`, and emits per-pool module-disjoint 80/20 `train_12b.jsonl`, `valid_12b.jsonl`, `train_27b.jsonl`, `valid_27b.jsonl` (`symbiosis/clause2-contract-triple/v1`, single-turn & 2-turn `weight=0 -> weight=1` counterexample-repair rows) + `flywheel_pool_manifest.json`.

---

## 3. Measurement Status

- **Offline invariants, Z3 proofs & 34-benchmark quarantine seal (`MEASURED` in confined World `sched-20270102t132300z-1e18d778`)**:
  - `ailang-verify tools/pkgpar_swarm/clause2_contract_flywheel_rules.ail`: **`6/6` verified**, `0` counterexamples, `0` caveats, `0` uncontracted.
  - `ailang test tools/pkgpar_swarm/clause2_contract_flywheel_test.ail`: **`6/6` passed** in `5.06 ms` (`0` failed, `0` skipped).
  - Live confined `ailang-run` (`caps: ["IO", "FS"]`) on `testdata/clause2_contract_flywheel_fixture.json`: **`34/34` benchmarks sealed** (`sha256:7fd01005c0e7f668674cc4a07f1f8addc2a1e14491e29ab113a2b4b8a04dca70`), `zero_quarantine_leaks: true`, `zero_vacuous_admitted: true`, `scratchpads_stripped: true`, `module_disjoint: true` (`2`-bit SimHash catch on disguised `merge_sort` clone; vacuous `killed_by_test`-only proposal rejected; partially-contracted module proposal with `2` Z3 proof kills admitted).
  - `go test -count=1 ./tools/pkgpar_swarm/... ./internal/diag/...`: **PASS** (`1.104s` + `1.348s`, including 34-benchmark doc sync & `TestNoOpsTreesInPublicRepo`), `go vet` & `gofmt -l` clean, `py-test-file` `7/7` OK.
- **Live `:nvfp4` ecosystem flywheel yield & `9(b)` paired `logic_error` eval uplift (`UNMEASURED` — `[GPU-NEEDED]`, attended)**:
  - Exact `D-4`-compliant attended rig commands and expected outputs are recorded under Queue Items `9(b)` and `9(e)` in [symbiosis-mission.md](../../symbiosis-mission.md).
