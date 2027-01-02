# Symbiosis Mission — the model, the harness and the language make each other better

> **Fleet-wide rulings:** [fleet-rulings.md](fleet-rulings.md). Every RESOLVED, unsuperseded ruling there binds this mission, and nothing in this charter overrides one. If this charter disagrees with it, the ledger wins and the disagreement is a bug to report.

**Type**: Long-running mission (peer of [v1-mission.md](v1-mission.md)). **Ratified 2026-12-15 (D-1)**.
Runs on the **AILANG World scheduler** (D-2), not on launchd.
**North star**: changes to the three layers are measured against each other.
- The three layers are the AILANG 12B model, the motoko harness, and the AILANG language and compiler.
- A language change is measured against the model. A model release is measured through the harness.
  A harness change is measured on the language.
- Each layer's failures turn into improvements in another layer. The compiler is the referee they share.
**Traces to**: [PROGRAM.md](PROGRAM.md). The program describes the self-specializing harness.
This mission adds the model as a third layer: AILANG 12B → motoko → AILANG. Every piece of friction
it finds still routes to one PROGRAM lane, which is an AILANG fix, a motoko extension or a
core-floor fix. This mission adds a fourth target, **training data**.
**Origin**: Mark, 2026-12-15, after the AILANG 12B post. The post's "Symbiosis of language, harness
and model" section is the thesis this mission tests.
**Skill**: [.claude/skills/mission-control/SKILL.md](../.claude/skills/mission-control/SKILL.md),
the same unforked skill every mission uses.
**Scheduling**: World schedule `symbiosis-mission` (`ailang-worldd schedule list`):
- preset `ailang-symbiosis-agy` (agy / Gemini 4 Neon on the Google AI Ultra subscription; D-4, D-5), run every 12 hours, at most 2 runs a day and 10 a week;
- delivery `auto_draft_pr`, so each iteration arrives as a draft PR for Mark to review;
- pause with `ailang-worldd schedule pause symbiosis-mission`.

The loop does **no GPU work**. Items that need the rig (clauses 2, 4 and 5) are flagged `[GPU-NEEDED]` and run attended under the rig lock.
**Log**: `symbiosis-mission-log.md`, created by iteration 0.
**Human-facing reporting**: the draft PR of each iteration, and the World episode summary.

## Boundaries with existing work (read first)

This mission owns the **joins between the layers**. It does not own any single layer.

| Layer | Owned by | This mission's relationship to it |
|---|---|---|
| Harness | [motoko-mission.md](motoko-mission.md) | Uses motoko as it is. Harness friction found here goes to the motoko mission's queue. This mission does not fix it. |
| Fine-tune rounds | [m-finetune-round9-pkg-swarm-worker.md](planned/v1_1_0/m-finetune-round9-pkg-swarm-worker.md) and earlier rounds | Consumes each round as it lands. It adds the measurements *between* rounds, such as staleness, recovery and the self-training loop. |
| Language | v1 mission and `ailang-core-triage` | Sends AILANG fixes into the normal backlog, with the model-side evidence attached. |
| Package swarm | [m-pkg-swarm-escalation-experiment.md](planned/v0_63_0/m-pkg-swarm-escalation-experiment.md) | Clause 4 is the next swarm experiment. Run 9 is its baseline. |
| Governance and swarm runtime | AILANG World (`sunholo-data/ailang-world`, its own [world-mission](https://github.com/sunholo-data/ailang-world/blob/dev/design_docs/world-mission.md)) | This mission runs on World's scheduler (D-2) and uses World's swarm runner and episode records (see "World integration"). It never edits World: World needs go to the `mission-world` inbox. |

## World integration (added 2026-12-16, Mark attended)

AILANG World sits above the other three layers. They produce work; World decides what is accepted,
and it records how. State checked 2026-12-16 against `ailang-world` origin/dev `011f0973`:

- **World's 1.0 bar is met** (clauses 1–7; release `v1.0.0-rc.1`; v1.0.0 waits on World rows 150/151).
  Its non-inferiority floor (World clause 4) was MET on 2026-10-15: no task lost against the plain
  shell for either reference agent, and World was faster (Claude −17.9 %, Codex −5.7 %), 414/414
  cells passing.
- **Swarms are built.** `host/swarm` (PR #949, 2026-12-10) takes a declarative spec: each worker has
  a disjoint `package:<dir>` write scope (D-WORLD-145 = A) in one shared worktree, a narrowed child
  session, and a World-brokered append-only message board. Workers are any ACP harness. Default
  commands exist for `agy` and `claude`; any other needs an explicit command.
- **Transcripts are uniform.** ACP workers stream `session/update` events that World writes as one
  JSONL format for every harness (`<sessions>/<episode>.transcript.jsonl`).
- **Episodes can be checkpointed, restored, diffed and summarised** over MCP (PR #1024, 2026-12-16).
- **Every log entry pins the interpreter**, and every effect result is recorded as replay input.

What each join gains:

| Join | Gain | Clause |
|---|---|---|
| World → model | Episode records are labelled training data: proposal, checker verdict, error code, receipts. They come from a confined store under a World grant, not from Mark's host transcripts, so the loop can read them without breaking D-5. Volume is still small next to the transcripts. | 2, 3 |
| World → harness | One transcript format for every ACP harness replaces a parser per harness in the clause 3 analyzer. | 3 |
| World → swarm | Disjoint write scopes plus verify-before-commit make weak, cheap workers safe: a bad 12B attempt costs time, never the tree. Not yet shown: chess run 9 was 0/4. | 4 |
| World → experiments | A recorded swarm plan (task split, scopes, merge order) can be replayed with a different worker model, giving a paired A/B test without re-planning. | 4, 5 |
| World → staleness | World already pins the interpreter per entry. Adding model, prompt and harness versions gives clause 1 its record. | 1 |
| Language → World | Cached proof replay (#2772) cuts Z3 cost at swarm scale. Test-time effect substitutes (#2771) let replays run without real effects. | — |
| World → language | Rejections counted per error code measure the same thing as clause 3's recovery rate, from governed data. | 3 |

Constraints found while checking:

- **The 12B has no ACP harness yet.** motoko has no ACP (an upstream motoko_agent integration is
  planned, not built) and pi has none. `opencode acp` exists and can serve an ollama model, so it is
  the route available today. Whether motoko should get ACP is a motoko-mission question.
- **The running World daemon is behind.** It is at `1f4868b3` (PR #1018). The credentials-lock wait
  that fixes this mission's 2026-12-16 overnight failure (PR #1023) and the PR #1024 tools are merged
  but not installed. Reinstalling the daemon is attended.
- D-4 governs who does 12B work (agy or Claude). The 12B as a worker under test is the subject of an
  experiment, not a worker of this mission, so a 12B swarm worker does not breach D-4.

## Repo Profile

- **Repo slug**: `sunholo-data/ailang` (driver: `MISSION_REPO`)
- **Mission doc**: `design_docs/symbiosis-mission.md`
- **Mission name / state namespace**: `symbiosis`
- **Bookkeeping issue**: none; reports go through draft PRs (World delivery)
- **CI workflows**: those of the AILANG repo (same as v1)
- **Verify profile**: `go-compiler`

---

## STATUS 2027-01-02 — Iteration 12: Completed zero-GPU Clause 2/4 cross-layer referee audit, `D-6` Z3-verified non-vacuity contract-triple flywheel rules & `(12B, 27B)` SFT pool builder, and harness/verifier boundary routing for Queue Items `9(e)` & `9(b)` in public `tools/pkgpar_swarm/` (ADR-003 Bucket 2, `D-8`-independent; `D-8` remains `OPEN`). Auditing Queue Items `9(e)` and `9(b)` against `cmd/ailang/verify_mutants.go:215-266,354-384`, `tools/pkgpar_swarm/clause2_selftrain_rules.ail`, `m-finetune-corpus-v2.md:111-133` (`TST-CORPUS-01`/`TST-CORPUS-05`), and `motoko-mission.md` on `v1.10.3` (World daemon `AILANG v1.8.0` `0779af9`) uncovered four cross-layer gaps: (1) `ailang verify --mutants` exits `0` (`passed: true`) on vacuous `ensures { true }` whenever inline `tests [...]` kill the mutant (`summary.killed_by_proof == 0, killed_by_test >= 1`) and false-fails (`uncovered_verified_functions`) single-function proposals inside partially-contracted multi-function modules — filed [verify-mutants-lacks-proof-kill-and-function-scope.md](planned/ailang-core-triage/verify-mutants-lacks-proof-kill-and-function-scope.md) to `ailang-core-triage` per the Boundaries table; (2) Item 6's trajectory filter (`clause2_selftrain_rules.ail`) rejected all `:nvfp4` / `27B` contract triples and lacked a `killed_by_proof >= 1` non-vacuity invariant; (3) `TST-CORPUS-01` bans 34 benchmarks (`25` Held-Out/Retired + `9` Frontier/Reimplement), `_vN` stems, and `task-chess`/`task-inventory`/PLE paths (also requiring a non-quarantined synthesis task dir for Item 6 Step 1a before `verify_quarantine.py`); and (4) `9(b)`'s `motoko-ext-ailang-lint` `SolverJudge` extension was never routed to `motoko-mission.md` — routed Row 29 (`[PARKED — after row 24]`) to [motoko-mission.md](motoko-mission.md) per the Boundaries table. Landed [m-symbiosis-clause2-contract-flywheel.md](planned/v1_1_0/m-symbiosis-clause2-contract-flywheel.md), Z3-verified `tools/pkgpar_swarm/clause2_contract_flywheel_rules.ail` (`6/6` Z3-proved via `ailang-verify`, `0` caveats, `0` uncontracted), narrow-cap `! {IO, FS}` `tools/pkgpar_swarm/clause2_contract_flywheel.ail` + `clause2_contract_flywheel_test.ail` (`6/6` passing in `5.06 ms`) + `clause2_contract_flywheel_test.go` + committed 8-target fixture (`go test ./tools/pkgpar_swarm/... ./internal/diag/...` PASS, `go vet` & `gofmt -l` clean, live `ailang-run` sealing all `34` `benchmarks/{,retired/}*.yml` specs at `sha256:7fd01005c0e7f668674cc4a07f1f8addc2a1e14491e29ab113a2b4b8a04dca70` with `zero_quarantine_leaks: true`, `zero_vacuous_admitted: true`, `scratchpads_stripped: true`, and `module_disjoint: true`), and exact `[GPU-NEEDED]` attended rig commands under Queue Items `9(b)` and `9(e)`. Live `:nvfp4` ecosystem flywheel yields and `motoko-ext-ailang-lint` paired `logic_error` uplift remain UNMEASURED in World (`[GPU-NEEDED]`).

## STATUS 2026-12-31 — Iteration 11: Closed four end-to-end `Harness → Referee → SFT Dataset` join defects in Queue Item 6 (Clause 2 compiler-graded self-training) in public `tools/pkgpar_swarm/` (ADR-003 Bucket 2, `D-8`-independent; `D-8` remains `OPEN`). Auditing Iteration 10's 4-step `[GPU-NEEDED]` Clause 2 pipeline against `tools/pkgpar_swarm/pilot.sh:576`, `cmd/ailang/{pkg_quality.go:65,155,verify_package.go:121}`, and `clause2_selftrain_filter.ail` uncovered: (1) `pilot.sh`'s `PILOT_BEST_OF_N=4` early-returned on Candidate 1 passing (`totalRollouts = 1`, which `clause2_selftrain_filter.ail` hard-rejects and which makes `4/4` zero-variance easy tasks unobservable); (2) `ailang pkg quality --strict` fails to forward `Strict` (`EnforceCallerRequires`) to `verifyPackage`, drops `CaveatRequiresViolation`, and unconditionally fetches the remote registry (`30 s` HTTP timeout, no `--offline`) — filed [pkg-quality-drops-strict-caller-requires-and-offline.md](planned/ailang-core-triage/pkg-quality-drops-strict-caller-requires-and-offline.md) to `ailang-core-triage` per the Boundaries table; and (3) nothing harvested `pilot.sh` run outputs into `rollouts_raw.json` or populated `$OUT_DIR/dataset/{train,valid}.jsonl`. Landed Z3-verified `fullGroupShouldContinue`, `selectGroupWinnerCandidate`, and task-disjoint `isTaskInValidSplit5` in `tools/pkgpar_swarm/clause2_selftrain_rules.ail` (`10/10` Z3-proved, `0` caveats, `0` uncontracted, `100%` QuickCheck properties passing with `0` skipped), opt-in `PILOT_SAMPLE_ALL_G=1` + `ailang verify --package . --strict --json` / `ailang test --allow-skips --json --package .` per-candidate archival in `tools/pkgpar_swarm/{pilot.sh,pilotlib.py}` (`7/7` passing via `py-test-file`), narrow-cap `! {IO, FS}` `tools/pkgpar_swarm/clause2_rollout_harvest.ail` (pure AILANG Motoko v2 / `pi` session scanner + strict verify/test harvester, verified against `pkg/executor/motoko/testdata/session_*.jsonl`), and task-disjoint `dataset_dir` (`{train,valid}.jsonl` + `clause2_dataset_manifest.json`) emission in `clause2_selftrain_filter.ail` (`10/10` `clause2_selftrain_test.ail`, `go test ./tools/pkgpar_swarm/... ./internal/diag/...` PASS, live end-to-end `ailang-run` verified). Live `G = 4` `12B` rollout yields, LoRA training loss, and paired Held-Out 24 delta remain UNMEASURED in World (`[GPU-NEEDED]`).

## STATUS 2026-12-30 — Iteration 10: Completed zero-GPU Clause 2 design, cross-layer referee audit, and `D-6` Z3-verified AILANG on-policy rollout filter & 25-benchmark `std/simhash` Held-Out seal for Queue Item 6 in public `tools/pkgpar_swarm/` (ADR-003 Bucket 2, `D-8`-independent; `D-8` remains `OPEN`). Auditing Queue Item 6 against `cmd/ailang/export_training.go:15`, `internal/trace/{exporter.go:46-66,scorer.go:36-64}`, and post-`2026-12-15` fine-tune findings (`D-FT-27` Round 9 `g2e`, `D-FT-29` / Field Notes 34–41 `Qwen4-35B-A3B v1–v3`) uncovered two silent failure modes: (1) `ailang export-training` defaults to `--min-score 0.0` with no hard filter on `HasErrors` or failed runtime contracts (`1`-event crash trace scores `0.175 > 0.0`; `0/3` contract-violating trace scores up to `0.800 > 0.7`) and neither re-checks `.ail` sources nor seals Held-Out benchmarks — filed [export-training-admits-errored-and-unverified-traces.md](planned/ailang-core-triage/export-training-admits-errored-and-unverified-traces.md) to `ailang-core-triage` per the Boundaries table; and (2) unguarded Clause 2 sampling on 4-bit `:nvfp4` (`75.0% → 41.7%` Core collapse vs 8-bit `mxfp8`) or training on `G/G` zero-variance easy tasks overwrites working recovery habits. Landed [m-symbiosis-clause2-compiler-graded-self-training.md](planned/v1_1_0/m-symbiosis-clause2-compiler-graded-self-training.md), Z3-verified `tools/pkgpar_swarm/clause2_selftrain_rules.ail` (`7/7` Z3-proved, `0` caveats, `0` uncontracted, `100%` QuickCheck properties passing with `0` skipped), narrow-cap `! {IO, FS}` `tools/pkgpar_swarm/clause2_selftrain_filter.ail` + `clause2_selftrain_test.ail` (`7/7` passing) + `clause2_selftrain_test.go` + committed 24-rollout fixture (`go test ./tools/pkgpar_swarm/...` and `TestNoOpsTreesInPublicRepo` passing; live `ailang-run` sealing all `25` `benchmarks/{,retired/}*.yml` specs at `seal_manifest_sha256` `sha256:eaf6542aab5a2866acab152c16c108044922e503cc60b62a977a609040b05b7f` with `zero_heldout_leaks: true`), and exact `[GPU-NEEDED]` attended rig command under Queue Item 6. Live `G = 4` `12B` rollout yields, LoRA training loss, and paired Held-Out 24 delta remain UNMEASURED in World (`[GPU-NEEDED]`).

## Background: what has been measured (2026-12-15)

**Model.** AILANG 12B v1.1.0 (11 December) passes 18 of 24 held-out Core tasks through motoko (75%).
That is +25 percentage points paired against v1.0.0, with no regressions. Through pi it passes
14 of 24. It is reliable up to about 1,350 ELO: 13 of 15 tasks below 1,350 pass, against 29 of 54 at
1,350–1,450.

**The joins between layers have failed in ways we can see.**
- *Harness fit.* In chess run 9 the 12B reached 0 green checkpoints out of 4 as the tier-0 package
  worker. Haiku reached 21 of 21 packages. Every path in the training mix is under `benchmark/`, and
  the motoko profile names `benchmark/solution.ail`. The model's training fits the benchmark harness,
  not the package harness.
- *Language drift.* No check notices when a language or stdlib change makes the trained model stale.
  `freeze-stdlib` protects stdlib interfaces from humans, not from the model.

**External signals (2026-12-15).**
- *Looped models.*
  - Thinking Machines released **Inkling 2 Mini** on 2026-11-20, a looped transformer.
    - It runs its middle layers three times per token.
    - Size: 26.4B total parameters, 3.4B active.
    - Memory: about 20 GB.
    - Licence: Apache-2.0.
    - The lab reports 48.2% on DeepSWE v1.1 (not independently checked).
  - Looping gives the model more thinking per token without writing more tokens. In the check loop
    that could mean fewer tokens for each repair.
  - Two published caveats:
    - Test-time looping can collapse when the depth increases (STARS, arXiv 2605.26733).
    - Reasoning that stays in hidden states can't be monitored through chain of thought
      (arXiv 2610.02741).
  - The second caveat **strengthens** this mission's oversight thread. If we can't read how a model
    reasons, we have to check its output, and the language's effects, `--caps` and contracts are the
    checks we have.
- *Gemma.* There is no new general-purpose Gemma. The December releases are specialised Gemma 4
  models (CellGemma, MedGemma 2). Gemma 5 has not been announced.
- Base-model choice is therefore clause 5: a watch with a measured entry test, not a switch.

## The bar (RATIFY with Mark at iteration 0)

- **Clause 1: the three versions are tracked together, and staleness is caught.**
  - Every AILANG 12B release records three versions: the language version, the teaching-prompt
    version and the harness profile it was trained for.
  - A gate runs the 12B held-out eval whenever a change touches the language surface (syntax, stdlib
    exports or the prompt).
  - The gate reports the paired delta against the last release. It reports only; it does not block.
  - *Done when:* the gate runs on at least one real language PR and its report is banked.
- **Clause 2: compiler-graded self-training.**
  - One fine-tune round is built entirely from on-policy data.
  - Tasks are generated, the 12B attempts them, and `ailang check`, `ailang verify` and
    `ailang test` keep only the attempts that pass. The model is then retrained on those attempts.
  - The model never grades its own work. The compiler and tests grade it.
  - *Done when:* the round shows a paired gain on the held-out set (`ailang eval-paired`), with no
    held-out task in its training data.
- **Clause 3: error messages are designed for the model.**
  - From eval transcripts, measure a **recovery rate for each error code**: how often the model's
    next attempt fixes the error it was shown.
  - The 5 codes with the lowest recovery go to the AILANG-fix lane: rewrite the message or remove the
    trap. Then re-measure.
  - *Done when:* at least 3 codes have before and after rates, and their recovery has improved.
    Opus must not get worse; a language change has to help every model.
- **Clause 4: contracts let the 12B do package work.**
  - Re-run chess with the lead writing interfaces that carry `requires`/`ensures` contracts.
  - The 12B fills in the bodies at tier 0, and Z3 plus the tests check them.
  - *Done when:* the run is banked against the run 9 baseline. It must report the 12B's tier-0
    fill rate, the escalation rate, wall-clock time and lead cost.
  - Either result counts as done. The point is to measure, not to win.
- **Clause 5: base models are watched with a measured entry test.**
  - Before any candidate base becomes a fine-tune target, it is placed **untrained** on the anchored
    ELO scale through motoko.
  - Candidates are looped models (Inkling 2 Mini first) and Gemma 5 when it is released.
  - The current base is not replaced without a measured reason.
  - *Done when:* Inkling 2 Mini is placed, or there is a written reason it can't be. Examples:
    ollama or MLX don't support it, or it doesn't fit in memory.

## Guardrails

- **Generator ≠ judge.** The model being trained never scores its own attempts. Only the compiler,
  tests, Z3 and the held-out eval score them.
- **The held-out set is sealed.** No held-out task, nor any near-duplicate, may enter a training mix.
  Every round's data build must show it checked for this.
- **No language change for one model's sake.** An AILANG fix proposed from 12B evidence must not
  make Opus or the untrained base worse. Re-measure both.
- **No host transcript access in the loop (D-5).** The loop builds and tests tools on in-repo fixtures
  only. Running them over host transcripts (`~/.claude/projects`, pi/motoko session logs, the
  observatory DB) is attended: write the exact command into the charter and flag `[ATTENDED-RUN]`.
- **Tools are written in AILANG (D-6).** New data and analysis tools for this mission (transcript
  parsing, filtering, deduplication, mix building, statistics) are AILANG programs run with the
  narrowest caps (`--caps FS`, `AILANG_FS_SANDBOX`). Python only where AILANG cannot reach: MLX
  training and inference, Hugging Face tokenizers, chat templates. Each friction found while porting
  is filed to the AILANG-fix lane with the porting evidence. That feedback is part of the job, not a
  side effect.
- **GPU work holds the rig lock.** Check holder = this mission before the run and again during it.
  Never run alongside another mission's eval.
- **Agent evals use subscription or flat-rate access only.** No API credits.
- **AILANG 12B work runs on agy or Claude only (D-4).** The loop's own agent, and any agent it
  dispatches, uses agy or Claude: no Codex/GPT, no OpenRouter. A World schedule takes one preset, so
  the fallback is manual: if agy breaks the circuit, switch the schedule to the `ailang-docs` (Claude)
  preset.
- **Naming rule D-FT-23.** Never put "Gemma" in a model's display name. Include the trademark notice.
- **Naming for a new base (D-7, draft until the first base switch).** Applies only once a candidate
  wins under D-3. (1) Display name keeps the "AILANG <size>" form: dense models by total size
  ("AILANG 12B", "AILANG 24B"), MoE or looped models in total-A-active form (an Inkling 2 Mini base
  would be "AILANG 26B-A3B"). (2) The base appears only in the repo/ollama slug and the model card's
  `base_model` (e.g. `ailang-inkling-2-mini-26b-a3b`). The base's own brand stays out of the display
  name, exactly as D-FT-23 does for Gemma, and the card carries that vendor's trademark notice.
  (3) Versions run per line: the first release on a new base is v1.0.0 of that line, not the next
  AILANG 12B version. Precedent: Nous Hermes and Dolphin kept their brand across Llama, Mistral and
  Qwen bases with the base in the repo name; Qwen's `30B-A3B` form for MoE sizes. Mark re-confirms
  the concrete name when the switch happens.
- **Never conclude "the model can't".** Zero-pass results have so far been harness or data fit (run 9
  included). Prove a capability limit with chains before saying so.

## Routing policy

Inherits the shared mission-control routing. Overrides, if any, are decided at arming (D-2).

## Decision ledger

<!-- decision-ledger:start -->
| ID | Status | Decision / recorded answer | Evidence |
|---|---|---|---|
| D-1 | RESOLVED | Ratify the drafted bar (clauses 1–5), guardrails and queue. Recommendation: ratify, with clause 3 first because it uses data we already have.  **ANSWERED — RATIFIED by Mark (attended 2026-12-15): bar clauses 1-5, guardrails and queue as drafted; clause 3 (per-error-code recovery) first.** (Mark Edmondson, attended 2026-12-15, recorded directly in this ledger.)| Charter drafted 2026-12-15.  **Attended ruling 2026-12-15** — recorded in-session under the ATTENDED LEDGER EDITS contract, not via the bookkeeping issue. Provenance is the ATTENDED SESSION, not the commit author: this script stamps a fixed attended identity for EVERY caller (ATT_NAME/ATT_EMAIL are defaults, not derived from the invoker), and nothing in scripts/mission_decisions.sh or the mission-control skill reads the commit author of a ledger resolution (verified 2026-09-04, positive-controlled). The control is the charter rule that the UNATTENDED loop may not resolve a row on its own behalf.|
| D-2 | RESOLVED | Arm as a scheduled launchd loop, or run attended for the first 2–3 items? Recommendation: attended first. Clauses 2, 4 and 5 need GPU time on a rig shared with about 9 mission jobs. Arm once the gate (clause 1) and the recovery metric (clause 3) exist to measure the loop's own progress.  **ANSWERED — RESOLVED by Mark (attended 2026-12-15): run as a scheduled loop on the AILANG World scheduler (ailang-worldd schedule id symbiosis-mission, preset ailang-docs-codex, every 12h, delivery auto_draft_pr). GPU items are NOT run by the loop: it flags them [GPU-NEEDED] for an attended rig slot.** (Mark Edmondson, attended 2026-12-15, recorded directly in this ledger.)| `~/Library/LaunchAgents` lists 9 `mission-*` plists.  **Attended ruling 2026-12-15** — recorded in-session under the ATTENDED LEDGER EDITS contract, not via the bookkeeping issue. Provenance is the ATTENDED SESSION, not the commit author: this script stamps a fixed attended identity for EVERY caller (ATT_NAME/ATT_EMAIL are defaults, not derived from the invoker), and nothing in scripts/mission_decisions.sh or the mission-control skill reads the commit author of a ledger resolution (verified 2026-09-04, positive-controlled). The control is the charter rule that the UNATTENDED loop may not resolve a row on its own behalf.|
| D-3 | RESOLVED | Is the fine-tune base open to change (clause 5), or is Gemma 4 12B fixed through v1.x?  **ANSWERED — RESOLVED by Mark (attended 2026-12-16): the fine-tune base is OPEN to change during v1.x. A switch needs a measured reason: the candidate, placed untrained on the anchored ELO scale through motoko, beats untrained Gemma 4 12B clearly, and runs under ollama or MLX on our hardware. A base switch may bring a naming change (precedent and options under discussion, 2026-12-16).** (Mark Edmondson, attended 2026-12-16, recorded directly in this ledger.)| Inkling 2 Mini released 2026-11-20. Gemma 5 not announced.  **Attended ruling 2026-12-16** — recorded in-session under the ATTENDED LEDGER EDITS contract, not via the bookkeeping issue. Provenance is the ATTENDED SESSION, not the commit author: this script stamps a fixed attended identity for EVERY caller (ATT_NAME/ATT_EMAIL are defaults, not derived from the invoker), and nothing in scripts/mission_decisions.sh or the mission-control skill reads the commit author of a ledger resolution (verified 2026-09-04, positive-controlled). The control is the charter rule that the UNATTENDED loop may not resolve a row on its own behalf.|
| D-4 | RESOLVED | Which agents may do AILANG 12B work in this mission?  **ANSWERED — RESOLVED by Mark (attended 2026-12-15): AILANG 12B work is agy / Claude only — no Codex/GPT, no OpenRouter. World schedule symbiosis-mission switched to preset ailang-docs-agy; manual fallback = ailang-docs (Claude) preset.** (Mark Edmondson, attended 2026-12-15, recorded directly in this ledger.)| Mark, attended 2026-12-15.  **Attended ruling 2026-12-15** — recorded in-session under the ATTENDED LEDGER EDITS contract, not via the bookkeeping issue. Provenance is the ATTENDED SESSION, not the commit author: this script stamps a fixed attended identity for EVERY caller (ATT_NAME/ATT_EMAIL are defaults, not derived from the invoker), and nothing in scripts/mission_decisions.sh or the mission-control skill reads the commit author of a ledger resolution (verified 2026-09-04, positive-controlled). The control is the charter rule that the UNATTENDED loop may not resolve a row on its own behalf.|
| D-5 | RESOLVED | How should `symbiosis-mission` run non-GPU measurement and tooling steps (clauses 1 and 3)? Preset `ailang-docs-agy` has `read_fence: true`, `network: none`, and only 6 docs exec commands (`docs-sync`, `docs-test-benchmarks`, `docusaurus-build`, `grep`, `ls`, `verify-examples`), so it cannot run `python3`/`go test` or read existing host eval transcripts (`eval_results/finetune-pilot5/`, `~/.claude/projects/`, `~/.pi/agent/sessions/`, `~/dev/mk-*/.motoko/logfile/`, `~/.ailang/state/observatory.db`). Recommendation: **(A)** add a `symbiosis-agy` World preset (based on `go-compiler` + `python3 -m unittest` + a read-only profiled transcript-stats command or host-exported summary); alternative **(B)** keep `ailang-docs-agy` for charter/spec iterations and run transcript/code steps attended on the host.  **ANSWERED — RESOLVED by Mark (attended 2026-12-15): narrower variant of (A). New World exec profile ailang-symbiosis (go-test/go-vet/gofmt-l, py-test-file, py-test-finetune, ls, grep; pinned ailang v1.0.0) and presets ailang-symbiosis-agy (primary) / ailang-symbiosis (Claude fallback). The loop writes and unit-tests tools against in-repo fixtures; it gets NO read access to host transcripts (~/.claude/projects holds every Claude Code session, not just evals). Running a tool over host transcripts is an attended step: the loop writes the exact command into the charter and flags [ATTENDED-RUN].** (Mark Edmondson, attended 2026-12-15, recorded directly in this ledger.)| Verified in World episode `sched-20261215t110458z-7dc6a25e` (2026-12-15): `ailang-cli` refuses `op: "chains"`, `.gitignore` excludes raw `eval_results/` (newest committed baseline is `v0.13.0`), and `workspace-exec` admits only the 6 `ailang-docs` commands.  **Attended ruling 2026-12-15** — recorded in-session under the ATTENDED LEDGER EDITS contract, not via the bookkeeping issue. Provenance is the ATTENDED SESSION, not the commit author: this script stamps a fixed attended identity for EVERY caller (ATT_NAME/ATT_EMAIL are defaults, not derived from the invoker), and nothing in scripts/mission_decisions.sh or the mission-control skill reads the commit author of a ledger resolution (verified 2026-09-04, positive-controlled). The control is the charter rule that the UNATTENDED loop may not resolve a row on its own behalf.|
| D-6 | RESOLVED | Which language are this mission's data and analysis tools written in?  **ANSWERED — RESOLVED by Mark (attended 2026-12-15): 'this is part of the job'. Mission data/analysis tools are written in AILANG; Python only for MLX training/inference, Hugging Face tokenizers and chat templates. Port each Python tool with its Python output as the reference oracle, and file every porting friction to the AILANG-fix lane.** (Mark Edmondson, attended 2026-12-15, recorded directly in this ledger.)| Mark, attended 2026-12-15: "this is part of the job".  **Attended ruling 2026-12-15** — recorded in-session under the ATTENDED LEDGER EDITS contract, not via the bookkeeping issue. Provenance is the ATTENDED SESSION, not the commit author: this script stamps a fixed attended identity for EVERY caller (ATT_NAME/ATT_EMAIL are defaults, not derived from the invoker), and nothing in scripts/mission_decisions.sh or the mission-control skill reads the commit author of a ledger resolution (verified 2026-09-04, positive-controlled). The control is the charter rule that the UNATTENDED loop may not resolve a row on its own behalf.|
| D-7 | RESOLVED | Adopt the naming rule for a model on a new base (Guardrails, "Naming for a new base")? Recommendation: adopt it as the draft rule now; it takes effect only when a base switch is approved under D-3, and the concrete name is re-confirmed then.  **ANSWERED — ADOPTED as the draft rule (Mark, attended 2026-12-16: 'yes add that recommendation'). Display name stays AILANG <size>, total-A-active for MoE or looped bases; the base brand only in slug and base_model, with its trademark notice; versions per line. Takes effect at the first base switch approved under D-3; Mark re-confirms the concrete name then.** (Mark Edmondson, attended 2026-12-16, recorded directly in this ledger.)| Mark asked 2026-12-16 whether there is precedent for a naming switch. Internal precedent D-FT-23 (display name vs slug split). External: Nous Hermes / Dolphin cross-base lines, Qwen total-A-active MoE naming. Mark's post publicly promises "AILANG 24B and AILANG 70B", which favours size names over tier names.  **Attended ruling 2026-12-16** — recorded in-session under the ATTENDED LEDGER EDITS contract, not via the bookkeeping issue. Provenance is the ATTENDED SESSION, not the commit author: this script stamps a fixed attended identity for EVERY caller (ATT_NAME/ATT_EMAIL are defaults, not derived from the invoker), and nothing in scripts/mission_decisions.sh or the mission-control skill reads the commit author of a ledger resolution (verified 2026-09-04, positive-controlled). The control is the charter rule that the UNATTENDED loop may not resolve a row on its own behalf.|
| D-8 | OPEN | `[DECISION]` Where should `symbiosis-mission` (charter, World schedule, `D-6` AILANG ports of `ai_contract_linter.py` / `error_recovery_rate.py` / staleness & base-watch gates, and async post-publish executor wiring) live now that ADR-003 Stage 3C-2 (`2026-12-24`, `v1.6.0`) pruned `tools/finetune/`, `internal/ops/`, `cmd/ailang-ops/`, `deploy/`, `docker/`, and `tools/symbiosis_*` from public `sunholo-data/ailang` into private `sunholo-data/ailang-ops`? **Option A (Recommended — matches ADR-003 Bucket 4):** Migrate `symbiosis-mission` (World schedule `symbiosis-mission`, `symbiosis-mission*.md`, and `D-6` AILANG tooling + `py-test-finetune` exec profile) to private `sunholo-data/ailang-ops` where the Python reference oracles (`tools/finetune/*`) and executor runtime now live, routing only public language-fix backlog items back to `sunholo-data/ailang`. **Option B (Split):** Keep a public language/DX semantic contract linter (Z3 non-vacuity verifier + contract-lint core, zero SFT/finetune dependencies) in `sunholo-data/ailang` while moving `tools/finetune/`-coupled items (items 1–4, 6–7, 9c, 9e) to `sunholo-data/ailang-ops` and updating the `ailang-symbiosis` World exec profile (removing broken `py-test-finetune`). | Verified in World episode `sched-20261228t102129z-7a5b3469` on `409aab7` (`v1.6.4`, 2026-12-28): `tools/finetune/` does not exist (`internal/diag/ops_boundary_test.go::TestNoOpsTreesInPublicRepo` passes and explicitly forbids `tools/finetune/` in `sunholo-data/ailang`), `tools/symbiosis_{staleness,base_watch,world_data}/` and `tools/ci/symbiosis_staleness_advisory.sh` are absent from `tools/`, `workspace-exec py-test-finetune` exits `1` (`cd: tools/finetune: No such file or directory`), and `ADR-003` Bucket 4 classifies `symbiosis-mission*.md` and `tools/finetune/` under private `sunholo-data/ailang-ops`. Queue item 9a (`ai_contract_linter.py` `D-6` port) cannot verify byte-identical JSON against its Python reference oracle inside `sunholo-data/ailang`. |
<!-- decision-ledger:end -->

## Queue (top = next)

> **Post-ADR-003 Stage 3C-2 note (2026-12-28 Iteration 7; updated 2027-01-02 Iteration 12):** `tools/finetune/` (and `internal/ops/`, `cmd/ailang-ops/`, `tools/symbiosis_*`) were extracted from public `sunholo-data/ailang` to private `sunholo-data/ailang-ops` in `v1.6.0` (`2026-12-24`; enforced by `TestNoOpsTreesInPublicRepo`). Attended host/rig commands below that invoke `tools/finetune/*` now run from the `sunholo-data/ailang-ops` checkout; `tools/pkgpar_swarm/` remains public in `sunholo-data/ailang` (ADR-003 Bucket 2), and its zero-GPU `D-6` AILANG rules, fixtures, and exact rig commands for Clause 4 outside-World `pilot.sh` (item 5, Iteration 8), Clause 4 World `host/swarm` `world/swarm/v1` paired replay (item 8, Iteration 9), Clause 2 compiler-graded self-training full-group `G`-rollout harvester, referee, Held-Out seal & task-disjoint SFT dataset emitter (item 6, Iterations 10–11), and Clause 2/4 non-vacuous Z3 contract-triple flywheel referee, 34-benchmark `TST-CORPUS-01` quarantine seal & module-disjoint `(12B, 27B)` pool builder + `motoko-ext-ailang-lint` boundary routing (items 9e & 9b, Iteration 12) have all now landed. Remaining `tools/finetune/`-coupled coding items (`2`, `9a`, `9c`, and SFT execution in `6`/`9e`) await **`D-8`**, and every `[GPU-NEEDED]` / `[ATTENDED-RUN]` item (`1`, `3`, `4`, `5`, `6`, `7`, `8`, `9b`, `9e`) now has its exact host/rig command ready to run attended.

1. `[ATTENDED-RUN]` `[GPU-NEEDED]` **Recovery rate for each error code**: clause 3, small. Measure it from existing 12B and
   Opus eval transcripts (`ailang chains`, motoko session JSONL). Output: a ranked table, and the
   5 lowest codes routed to the AILANG-fix lane.
   - *2026-12-15 (Iteration 1)*: Measurement spec landed in
     [m-symbiosis-error-recovery-rate.md](planned/v1_1_0/m-symbiosis-error-recovery-rate.md)
     (full 14-prefix + `UNCODED` taxonomy from `internal/errors/codes.go`, anti-survivorship-bias
     event definitions, Wilson 95% CI, `n >= 5` routing floor).
   - *2026-12-15 (Iteration 2)*: Zero-dependency analyzer implemented and unit-tested
     (`tools/finetune/error_recovery_rate.py`, `tools/finetune/test_error_recovery_rate.py`,
     9/9 passing under `workspace-exec py-test-file`, including automated taxonomy sync check against
     `internal/errors/codes.go`). **No recovery numbers measured yet** (no host transcript access
     in confined loop per `D-5`; no GPU needed).
   - *2026-12-15 attended run (Claude, reviewing iteration 2)*: the 9 tests pass, and a mutation
     (abandoned counted as recovered) is caught. Run over host transcripts it finished in 70 s. Results:
     Opus 545 exposures, Haiku 703, Qwen 3.8 570, GLM 5.3 Flash 1,690. **AILANG 12B: none.** The
     baseline is NOT banked, because it lacks the model this clause is about. Three faults, fix them
     before re-running:
     1. **Mislabel.** `normalize_stratum` maps the trained tag `ollama/marked/ailang-gemma-4-12b:v1.1.0`
        (and `:v1.0.0`, `:latest`, `:nvfp4`) to `base-12b-untrained`. It must key on `marked/ailang-`
        plus the version tag. Add a test that uses the real tag strings.
     2. **Verification inside motoko is not seen.** All 48 `~/dev/mk-12b/.motoko/logfile` sessions
        (chess run 9) parse to 0 episodes and 0 verify calls: a verify event is counted only from a
        bash command matching `VERIFY_RE`. Count motoko's check paths too (`ailang_check` and `ext_tool`
        results; `WriteFile` refusals are not verifies). Add a fixture in the current motoko v2 event
        format (`native_tool_calls`/`native_tool_results`).
     3. **The 12B's held-out runs are not on disk where the tool looks.** No file under `eval_results/`
        names the 12B. The v1.1.0 motoko 18/24 run's transcripts must be located (observatory chains?
        a temporary motoko workspace?). If they were not kept, say so: banking them is then a clause 1
        prerequisite.
     The excerpts in the report come from Mark's private Claude Code sessions, so the baseline
     Markdown and JSON stay off git until they have been reviewed.
   - *2026-12-16 attended search (Claude) — fault 3 answered:* the v1.1.0 held-out runs exist outside
     the repo, under `~/models/finetune/pilot7d/`: `eval_g2d_motoko_ollama12b` (24 rows, the 18/24),
     `eval_g2d_motoko_nvfp4` (12), `eval_g2d_pi_core` (24) and `eval_g2d_standard_core` (24). Each row
     has pass/fail and `agent_transcript`, but that field holds **tool calls only**, with file contents
     cut. The **tool results were not kept**: `run_g2d_motoko.sh` ran motoko from
     `/tmp/mk-ollama-12b` (since wiped), and no pi session from 2026-12-11 is on disk. The 54
     `~/dev/mk-12b` logs from 2026-12-11 are the chess swarm (`c9m`), not the held-out run. So
     verify outcomes for the 12B's held-out run cannot be recovered. Consequences: (a) the analyzer
     should read the `pilot7d` rows for call-level counts only; (b) **banking tool results is a
     clause 1 prerequisite**: the run scripts must put the motoko workspace in a durable directory
     under the run's output (not `/tmp`) and import each session with `ailang chains import-motoko`;
     (c) a fresh held-out run of `marked/ailang-gemma-4-12b:v1.1.0` with logs kept is `[GPU-NEEDED]`.
   - *2026-12-17 (Iteration 3)*: Fixed all three faults in `tools/finetune/error_recovery_rate.py` +
     `tools/finetune/test_error_recovery_rate.py` (13/13 unit tests passing via `workspace-exec py-test-file`,
     including committed fixtures `tools/finetune/testdata/session_motoko_v2_12b_pkg.jsonl` and
     `tools/finetune/testdata/pilot7d_motoko_call_only_row.json` plus live check against
     `internal/executor/motoko/testdata/session_motoko_main_success.jsonl`). Specifically: (1) `normalize_stratum`
     keys on `marked/ailang-*` and `sunholo/ailang-*` + version/quant tags (`:v1.1.0`, `:latest`, `:v1.0.0`,
     `:nvfp4`, `:v1.1.0-nvfp4`, `motoko-g2d-*`, `pi-g2d-*`, `p5g2e`) obeying `D-FT-23`; (2) motoko v2 check
     paths are counted (`ext_tool` inline `ailang check:` verdicts and `payload.typecheck` on `.ail`
     `WriteFile`/`EditFile`/`EditDecl`, structured JSON `ailang_check`, `BashExec {cmd, args}` including
     `ailang pkg checkpoint`, and `dp7_verifier_rejected`), while `WriteFile` read-before-overwrite refusals,
     drifted `EditFile` match failures, and `denied_by_policy` refusals are excluded from both verify counts
     and applied-edit markers; (3) `--eval-dir` accepts multiple paths and reports call-only `RunMetrics`
     rows (`pilot7d`) under `call_only_eval` (`verify_outcomes_banked: false`) without fabricating recovery
     denominators. **Recovery rates on host transcripts remain UNMEASURED in this confined World episode (`D-5`).**
   - **Exact host command (`[ATTENDED-RUN]`, no GPU)**:
     ```bash
     python3 tools/finetune/error_recovery_rate.py \
       --eval-dir eval_results/finetune-pilot5 \
       --eval-dir "$HOME/models/finetune/pilot7d" \
       --motoko-glob "$HOME/dev/mk-*/.motoko/logfile/*.jsonl" \
       --pi-glob "$HOME/.pi/agent/sessions/*/*.jsonl" \
       --claude-glob "$HOME/.claude/projects/*/*.jsonl" \
       --min-exposures 5 \
       --out-md design_docs/planned/v1_1_0/m-symbiosis-error-recovery-baseline-2026-12.md \
       --out-json .ailang/state/symbiosis/error_recovery_baseline.json
     ```
     Expected output: ranked per-model recovery table (`ailang-12b-v1.1.0` from `mk-12b` package-swarm
     sessions vs `claude-opus`, plus `ailang-12b-g2e` stratified separately and `pilot7d` 84 rows summarized
     under `call_only_eval` with `verify_outcomes_banked: false`) in
     `design_docs/planned/v1_1_0/m-symbiosis-error-recovery-baseline-2026-12.md` and
     `.ailang/state/symbiosis/error_recovery_baseline.json` (keep both off git until private Claude Code
     excerpts are reviewed), plus the 5 lowest-recovery codes (`n >= 5`) ready to route to
     `design_docs/planned/ailang-core-triage/`.
   - **Exact rig command (`[GPU-NEEDED]`, fresh `2 × 12` Held-Out Core run with durable motoko logs banked)**:
     ```bash
     OUT_DIR="$HOME/models/finetune/pilot7d/eval_v1_1_0_motoko_core_banked_$(date -u +%Y%m%d)"
     MK_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}"
     mkdir -p "$OUT_DIR/motoko_sessions"
     STAMP="$OUT_DIR/.session_stamp" && touch "$STAMP"
     HELD_CORE=$(python3 -I -c "import json; print(','.join(json.load(open('tools/finetune/heldout.json'))['core']))")
     python3 -I - internal/modelreg/models.yml "$OUT_DIR/models.v1_1_0.yml" <<'PYEOF'
     import sys
     src, out = sys.argv[1:3]
     s = open(src, encoding="utf-8").read()
     entry = """
       motoko-ailang-12b-v1-1-0:
         api_name: "marked/ailang-gemma-4-12b:v1.1.0"
         provider: "ollama"
         default_thinking: "always_on"
         description: "AILANG 12B v1.1.0 (mxfp8) via motoko ollama_12b profile"
         env_var: ""
         agent_cli: "motoko"
         motoko_profile: "ollama_12b"
         agent_model_name: "ollama/marked/ailang-gemma-4-12b:v1.1.0"
         model_family: "gemma-4"
         max_output_tokens: 8192
         pricing: { input_per_1k: 0.0, output_per_1k: 0.0 }
         budgets: { hard_timeout_secs: 480 }
     """
     k = s.index("\nmodels:\n") + len("\nmodels:\n")
     open(out, "w", encoding="utf-8").write(s[:k] + entry + s[k:])
     PYEOF
     MOTOKO_REPO="$MK_REPO" AILANG_MODELS_PATH="$OUT_DIR/models.v1_1_0.yml" AILANG_EVAL_TRAPS_CARD=off \
       ailang eval-suite --agent --no-canary --models motoko-ailang-12b-v1-1-0 \
       --benchmarks "$HELD_CORE" --langs ailang --trials 2 --parallel 1 \
       --prompt-version ft-compact-v1 --output "$OUT_DIR"
     for f in $(find "$MK_REPO/.motoko/logfile" -name 'session_*.jsonl' -newer "$STAMP" | sort); do
       cp "$f" "$OUT_DIR/motoko_sessions/"
       ailang chains import-motoko "$OUT_DIR/motoko_sessions/$(basename "$f")"
     done
     python3 tools/finetune/error_recovery_rate.py \
       --eval-dir "$OUT_DIR" \
       --min-exposures 5 \
       --out-md "$OUT_DIR/error_recovery_heldout_core.md" \
       --out-json "$OUT_DIR/error_recovery_heldout_core.json"
     ```
     Expected output: 24 Held-Out Core `RunMetrics` rows (`~18/24 = 75%` expected baseline) plus 24 full
     `session_*.jsonl` files (including `native_tool_results`) durably archived in `$OUT_DIR/motoko_sessions/`
     and imported into `~/.ailang/state/observatory.db` via `ailang chains import-motoko`, yielding a measured
     Held-Out Core per-error-code recovery report for `ailang-12b-v1.1.0` in `$OUT_DIR/error_recovery_heldout_core.md`.
2. `[BLOCKED: item 1 Python baseline]` **Port the clause 3 analyzer to AILANG (D-6)**: medium. Starts after item 1's three faults are
   fixed and a Python baseline is banked.
   - The Python `tools/finetune/error_recovery_rate.py` is the **reference**. The AILANG port must
     produce byte-identical JSON on the committed fixtures, and the same JSON (after sorting) on one
     attended host run.
   - Type it `! {FS}` only, with contracts where they fit (rates in [0,1]; the Wilson bounds order
     lower ≤ rate ≤ upper).
   - Expected first AILANG friction: `readFile`/`readLines` load whole files (some session logs are
     400 MB), and `std/stream` has no line streaming for files. File each friction as an AILANG-fix
     backlog item with the measured case. Also record the wall-clock time against Python
     (about 70 s for 5.8 GB).
   - Then port the other data scripts (`extract_traj.py`, `build_mix*.py`, `check_mix.py`,
     `neardup.py`, `ft_clean.py`) one per iteration, each checked against its Python output.
3. `[GPU-NEEDED]` **Staleness gate across the three versions**: clause 1, small to medium. Record the three versions
   in the model card, enforce durable motoko session archival (`<out>/motoko_sessions/`, never `/tmp`) +
   `ailang chains import-motoko` in the held-out eval runner (per item 1 fault 3b), and add a path-filtered
   gate that runs the held-out eval and reports the paired delta.
   - *2026-12-18 (Iteration 4)*: All Clause 1 tooling landed and unit-tested in repo (no GPU run executed in World):
     1. **Three-version release pin & model card**: `tools/finetune/ailang_12b_releases.json` pins `v1.1.0` (`language_version: "v1.0.0"`, `prompt_version: "ft-compact-v1"` @ `sha256:8452d11df9ee263e...`, `harness_profile: "motoko:ollama_12b"`, `eval_model_id: "motoko-ailang-12b"`) and `v1.0.0`; `tools/finetune/build_model_card.py` + `tools/finetune/publish_ailang_12b.sh` emit the three versions into YAML frontmatter, the `Trained Version Pin (Symbiosis Clause 1)` table in `README.md`, and `ailang_12b_version_pin.json` (`3/3` tests passing in `tools/finetune/test_build_model_card.py`, including live SHA-256 sync with `prompts/ft-compact-v1.md` and `prompts/versions.json`).
     2. **Durable motoko session archival + `chains import-motoko` (Fault 3b)**: `tools/finetune/run_g2d_motoko.sh` eliminates all `/tmp/mk-ollama-12b*` paths, refuses ephemeral `/tmp`/`/private/tmp`/`/var/folders`/`$TMPDIR` targets, copies every newly produced `session_*.jsonl` into `<out>/motoko_sessions/` with SHA-256 `manifest.json`, and imports each session via `ailang chains import-motoko`.
     3. **AILANG path-filtered staleness gate (`D-6`)**: `tools/symbiosis_staleness/{rules,rules_test,main}.ail` (`--caps IO,FS,Env`, tested via `tools/symbiosis_staleness/gate_test.go` + `tools/finetune/test_staleness_gate.py`, `5/5` runner tests passing) classifies `syntax`/`stdlib`/`prompt` diffs, skips GPU lock acquisition when no language-surface files changed, parses `ailang eval-paired` JSON, and renders report-only Markdown/JSON (`exitCode == 0` enforced by `ensures` contract even on `stale_warning`). Filed `D-6` porting bug [embed-compile-module-ignores-basepath.md](planned/ailang-core-triage/embed-compile-module-ignores-basepath.md). Also added `tools/ci/symbiosis_staleness_advisory.sh` for cloud CI `::notice::` + `$GITHUB_STEP_SUMMARY` advisories (`.github/**` is `fs_deny_write` under World policy; wire attended in `.github/workflows/ci.yml` as `- run: tools/ci/symbiosis_staleness_advisory.sh`). *World operator note*: `ailang-symbiosis` World profile still pins `ailang v1.0.0` while `dev` `std/string.ail` uses `v1.0.2` builtin `_str_fromCharCode`; bump the profile's pinned `ailang` binary to `>= v1.0.2` so World's `ailang-check`/`ailang-cli` match `go test`.
   - **Exact rig command (`[GPU-NEEDED]`, banks the durable `v1.1.0` Held-Out Core baseline + runs Clause 1 gate on real language surface changes `v1.0.0...origin/dev`)**:
     ```bash
     # Step 1 (one-time, also satisfies Queue Item 1 fresh Held-Out Core log banking + error_recovery_heldout_core.{md,json}):
     MOTOKO_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}" \
       tools/finetune/staleness_gate.sh --init-baseline

     # Step 2 (runs Clause 1 path-filtered gate across real post-v1.0.0 stdlib/compiler changes and banks the report):
     MOTOKO_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}" \
       tools/finetune/staleness_gate.sh \
       --base v1.0.0 \
       --head origin/dev \
       --bank-md design_docs/planned/v1_1_0/m-symbiosis-staleness-report-v1_0_2.md \
       --bank-json .ailang/state/symbiosis/staleness_v1_0_0_to_dev.json
     ```
     Expected output: Step 1 archives 24 Held-Out Core `RunMetrics` rows (`~18/24 = 75%` expected) + 24 durable `motoko_sessions/session_*.jsonl` logs (with `manifest.json` + `ailang chains import-motoko`) + `error_recovery_heldout_core.{md,json}` under `$HOME/models/finetune/baselines/ailang-12b-v1.1.0-heldout-core/`; Step 2 detects `syntax` + `stdlib` surface changes in `v1.0.0...origin/dev`, runs `2 × 12` Held-Out Core at `HEAD` under `rig.lock`, computes `ailang eval-paired --wire=false --json`, exits `0` (report-only), and banks the Clause 1 paired-delta report in `design_docs/planned/v1_1_0/m-symbiosis-staleness-report-v1_0_2.md` (fulfilling Clause 1's *Done when*).
4. `[GPU-NEEDED]` **Place Inkling 2 Mini untrained**: clause 5, small. An earlier A/B exists at
   `eval_results/ab_inkling2mini_2026_11_24`; read it before planning a new run. Use the local-model-onboarding skill's
   checks first: does ollama or MLX support it, and does it fit in memory?
   - *2026-12-16 attended read (Claude):* that A/B does not separate the models. Through pi on
     OpenRouter, Inkling 2 Mini and Qwen 3.8 27B each passed 80/81 trials over 27 benchmarks (both
     failed only `cp_60166`, 2/3). Inkling used fewer turns (median 5 vs 8) and fewer tokens (268k vs
     391k). The on-device verdict of 2026-11-25 (`internal/modelreg/models.yml`) says: it runs on the
     rig through ollama, decodes 1.8x faster than Qwen 3.8, but ollama 0.40.17's MLX prefix cache
     missed on 23/32 turns, so long agent runs are slow; it also thinks to the 32k cap on hard
     tasks. **No comparison with untrained Gemma 4 12B exists**, and that is what D-3 asks for. The
     next step is an anchored ELO placement of the untrained model on the held-out Core set through
     motoko, run alone (rolling-ELO rule), after the prefix-cache issue is re-checked on the current
     ollama. Whether MLX can LoRA-train a looped MoE base is not yet checked.
   - *2026-12-18 (Iteration 5)*: Audited repo measurement code & registry (`internal/modelreg/models.yml`,
     `cmd/ailang/eval_elo.go`, `tools/eval-elo/main.go`, `internal/eval_harness/anchor_v1.json`,
     `.claude/skills/local-model-onboarding/SKILL.md`) and landed full Clause 5 entry-test & anchored-ELO
     placement tooling (no GPU/Ollama calls run in World):
     1. **Hardware fit/shape gate (measured from banked `models.yml:4486` spec)**: Inkling 2 Mini
        (`26.4B` total / `3.4B` active looped MoE, NVFP4+MXFP8 `~20 GB` disk / `~22 GB` resident) scores
        **`GREEN`** (`22.0 GB <= 50.0 GB` green ceiling, `74.0 GB` safe ceiling on the `128 GB` M4 Max)
        and **`good_shape`** (`3.4B <= 8.0B` active bandwidth rule).
     2. **Three measurement gaps closed before spending GPU hours**:
        - *Missing Motoko untrained lanes*: `models.yml` previously had `opencode-` and `pi-inkling-2-mini`
          (`ollama-rig/...`, which Motoko's `ai.GuessProvider` rejects!) and `pi-gemma4-12b`, with **zero**
          Motoko lane for either untrained base (`motoko-ailang-12b` is the fine-tuned `v1.1.0` `16k`
          `ft-compact-v1` profile, under which untrained 12B collapses to `13.9%`). Registered
          `motoko-local-inkling-2-mini`, `ollama-inkling-2-mini`, and `motoko-local-gemma4-12b` in
          `internal/modelreg/models.yml` (`motoko_profile: "ollama"`, `agent_model_name: "ollama/..."`,
          `max_output_tokens: 32768`, `3.0M` work gate) so the untrained base model is the sole variable.
        - *`eval-elo` leaves `--agent` unanchored*: `cmd/ailang/eval_elo.go:171` and `tools/eval-elo/main.go:170`
          apply `FitFromTrialsAnchored(..., AnchorPanelV1, nil)` **only** to `mode == "standard"`, leaving
          `--agent` on unanchored `FitFromTrials` (a solo 1-model `--agent` fit has no fixed scale!). Built
          `tools/symbiosis_base_watch/{rules,rules_test,main}.ail` (`--caps IO,FS,Env`, `D-6`, using
          `std/map` + `std/array`; verified in `tools/symbiosis_base_watch/watch_test.go` to match Go's
          400-epoch `eval_harness.FitFromTrialsAnchored` on the `10/12` `anchor_v1.json` Held-Out Core
          benchmarks within `< 0.1` ELO) plus paired `ailang eval-paired` discordant-win synthesis,
          `D-7` brand/slug validation (`AILANG 26B-A3B` / `ailang-inkling-2-mini-26b-a3b`), 3-turn Ollama
          prefix-cache classification, and MLX looped-MoE LoRA trainability classification.
        - *Turnkey rig runner*: `tools/finetune/base_model_entry_gate.sh` + `tools/finetune/symbiosis_base_candidates.json`
          (`4/4` offline tests passing in `tools/finetune/test_base_model_entry_gate.py`) runs the `.venv`
          `mlx_lm.models` + `LoRASwitchLinear` + 3-pass shared-weight autograd check, runs a 3-turn
          `~2.4k`-token shared-prefix Ollama probe, executes sequential solo `--parallel 1` Held-Out Core
          Motoko arms (`motoko-local-gemma4-12b` reusable baseline + `motoko-local-inkling-2-mini`) under
          `rig.lock`, archives `motoko_sessions/session_*.jsonl` + `ailang chains import-motoko`, and banks
          the Clause 5 verdict. **Live Ollama prefix-cache status, rig `.venv` MLX `inkling*` architecture
          support, and untrained Motoko ELO delta remain UNMEASURED in World.**
   - **Exact rig command (`[GPU-NEEDED]`, runs 30s MLX + prefix-cache preflight, then sequential solo `--parallel 1` Held-Out Core Motoko placement & banks Clause 5 report)**:
     ```bash
     # Optional 30-second preflight first (checks .venv mlx_lm looped-MoE LoRA support + current Ollama 3-turn MLX prefix cache & resident VRAM):
     tools/finetune/base_model_entry_gate.sh \
       --candidate inkling-2-mini \
       --probes-only

     # Full Clause 5 untrained Motoko placement (solo --parallel 1 under rig.lock: motoko-local-gemma4-12b control -> motoko-local-inkling-2-mini candidate):
     MOTOKO_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}" \
       tools/finetune/base_model_entry_gate.sh \
       --candidate inkling-2-mini \
       --bank-md design_docs/planned/v1_1_0/m-symbiosis-clause5-inkling2mini-placement.md \
       --bank-json .ailang/state/symbiosis/clause5_inkling2mini.json
     ```
     Expected output: writes `probe_mlx_lora.json` (recording whether rig `.venv` `mlx_lm` includes an
     `inkling*` architecture module + `LoRASwitchLinear` + 3-pass shared-weight gradients) and
     `probe_prefix_cache.json` (recording current `ollama` version, real VRAM GB, and Turn 2/3 shared-prefix
     re-eval ratio vs `0.40.17`'s `23/32` miss); runs `2 × 12 = 24` Held-Out Core trials solo (`--parallel 1`)
     on `motoko-local-gemma4-12b` (banked reusably under `$HOME/models/finetune/baselines/gemma4-12b-untrained-motoko-core/`
     with `24` `motoko_sessions/session_*.jsonl` logs imported to `chains`) followed solo by
     `motoko-local-inkling-2-mini`; fits 400-epoch `anchor_v1` anchored ELO + `ailang eval-paired`; and banks
     the Clause 5 report + `D-3` decision (`recommend_finetune_trial`, `placed_beats_incumbent_blocked_by_tooling`,
     `placed_keep_incumbent`, or `blocked_prefix_cache_or_runtime` with written reason) in
     `design_docs/planned/v1_1_0/m-symbiosis-clause5-inkling2mini-placement.md` (fulfilling Clause 5's *Done when*).
5. `[GPU-NEEDED]` **Contract-sliced & `iface`-inlined chess run**: clause 4, medium.
   - *2026-12-16 attended Round 9 (`g2e`, Field Note 37) update*: Round 9 tested three rungs on
     `task-chess` Arm F (`4`-slot `:11436`). Task-neutralizing `motoko_agent_header()` (`motoko_agent#13`
     @ `43fd3536`) + `PILOT_LOCAL_CONCURRENCY=4` eliminated `100%` of `stream: idle timeout`s (`8+ → 0`)
     and `benchmark/solution.ail` hallucinations (`0/48`), and SFT `g2e` lifted Step-0 `ReadFile`
     compliance from `43% → 100%` (`20/20`). However, `g2e` regressed single-file Core (`18/24 → 16/24`)
     and hit a cross-package API unification wall (`0/7` green checkpoints even on `:nvfp4` @ `180 s` with
     `<pkg>/<pkg>.ail` pre-inlined), so `g2e` was rejected under `D-FT-27` and **`AILANG 12B v1.1.0`
     remains frozen**.
   - *Measured ELO capability thresholds & `Best-of-N` routing rule (2026-12-17)*:
     - **`≤ 1,675` ELO (self-contained 1-file tasks, or package files with upstream `ailang iface --compact`
       signatures pre-injected by the harness + Z3/test selector)**: `AILANG 12B v1.1.0` (`~1,861` Agent ELO
       in Motoko `ollama_12b`) reaches `50–85%` single-try and **`94–99%` under `Best-of-4` parallel** at `$0`.
     - **`2,200 – 2,400` Agent ELO (unassisted multi-package swarm worker reading sibling `pkg/` imports)**:
       already cleared on the `128 GB` rig by `Qwen 3.8 27B` (`2,260–2,278` Agent ELO) and `Qwen 3.6 35B-A3B`
       (`2,191` Agent ELO); next-gen `12B` bases (Clause 5) target this bar on `16–24 GB` laptops.
     - **`≥ 2,600 – 2,800` Agent ELO (autonomous multi-package lead)**: `gpt6-luna` (`2,634`), `claude-haiku-5-5`
       (`2,815`).
   - *Next experiment for this item*: test deterministic harness pre-injection of `ailang iface --compact <deps>`
     + lead-written Z3 `requires`/`ensures` contracts + `Best-of-2/4` on leaf packages (`≤ 1,650` ELO) to measure
     how much cross-package work collapses into verified single-file synthesis without weight changes.
   - *2026-12-29 (Iteration 8)*: Landed zero-GPU Clause 4 harness & measurement prep in public
     `tools/pkgpar_swarm/` (ADR-003 Bucket 2, `D-8`-independent):
     1. **AILANG-fix lane finding**: verified live via `ailang iface --compact tools/pkgpar_swarm/task-chess/base/board/board.ail`
        (`AILANG v1.6.3`) that `compactInterface()` (`cmd/ailang/check.go:447-503`) silently omits all
        exported `requires`/`ensures` contracts (`bit`, `coordToSq`, `fileOf`, `rankOf`, `popcount`) even
        though `InterfaceJSON` (`internal/iface/json.go:67`) already emits `"contracts": [...]`. Filed
        [iface-compact-omits-contracts.md](planned/ailang-core-triage/iface-compact-omits-contracts.md) per
        the Boundaries table; `pilotlib.py` renders compact signatures + contracts directly from `ailang iface`
        JSON so Clause 4 runs do not wait on the CLI patch.
     2. **Z3-verified `D-6` AILANG rules**: `tools/pkgpar_swarm/clause4_rules.ail` (`5/5` Z3-proved via
        `ailang-verify`, `0` skipped, `0` caveats; `54` passed / `0` failed via `ailang test`) proves
        tier-0 fill/escalation basis-point bounds, `bestOfNShouldRetry` invariants (tier 0 local only,
        never retries on pass / `DISPUTE` / `harness_error`), and Run-9 comparison classification.
     3. **Opt-in `iface` pre-injection, `Best-of-N` tier-0 sampling, provenance & Clause 4 metrics**:
        `tools/pkgpar_swarm/{pilot.sh,pilotlib.py}` adds `PILOT_INLINE_IFACE=1` (bounded direct-dep compact
        interfaces + `requires`/`ensures`), `PILOT_INLINE_SELF=1` (bounded package stubs), `PILOT_BEST_OF_N=N`
        (independent tier-0 local candidates before escalation), Clause 1 `run_provenance.json` + durable
        `motoko_sessions/` archival, and `summary.json["clause4"]` (`tier0_fill_rate`, `escalation_rate`,
        `best_of_n_*`, `lead_cost_usd`, `wall_seconds`, `outcome_class`), verified offline by
        `tools/pkgpar_swarm/test_clause4_harness.py` (`6/6` passing via `workspace-exec py-test-file`).
        **Live 12B tier-0 fill rate, escalation rate, wall-clock time, and lead cost remain UNMEASURED in World.**
   - **Exact rig command (`[GPU-NEEDED]`, D-4 compliant: Claude lead/escalation + local `motoko` 12B `Best-of-2` with compact+contract dep `iface` & self-stub pre-injection on `task-chess` Arm F)**:
     ```bash
     RUN_ID="chess-c4-iface-bon2-$(date -u +%Y%m%d)"
     OUT_BASE="${PKGPAR_OUT:-$HOME/.ailang/state/pkgpar-pilot}"
     PILOT_TASK=chess \
     PILOT_LEAD="claude:claude-opus-5-5" \
     PILOT_LADDER="motoko:marked/ailang-gemma-4-12b:v1.1.0 claude:claude-haiku-5-5 claude:claude-opus-5-5" \
     PILOT_OLLAMA_URL="${PILOT_OLLAMA_URL:-http://127.0.0.1:11436}" \
     PILOT_LOCAL_CONCURRENCY=4 \
     PILOT_PI_SECS=240 \
     PILOT_INLINE_IFACE=1 \
     PILOT_INLINE_SELF=1 \
     PILOT_BEST_OF_N=2 \
     AILANG_BIN="$(command -v ailang)" \
       tools/pkgpar_swarm/pilot.sh F "$RUN_ID" 1,2,3

     # Archive durable motoko sessions into Observatory chains (Clause 1 / Fault 3b):
     for f in "$OUT_BASE/${RUN_ID}-F/motoko_sessions"/session_*.jsonl; do
       [ -f "$f" ] && ailang chains import-motoko "$f"
     done
     ```
     Expected output: writes `$OUT_BASE/${RUN_ID}-F/run_provenance.json` (Clause 1 three-version pin +
     `inline_iface=1`, `inline_self=1`, `best_of_n=2`), durable `motoko_sessions/session_*.jsonl` imported
     via `ailang chains import-motoko`, and `summary.json` reporting `clause4.tier0_fill_rate`,
     `clause4.escalation_rate`, `clause4.best_of_n_first_try_wins`, `clause4.best_of_n_retry_wins`,
     `clause4.wall_seconds`, `clause4.lead_cost_usd`, and `clause4.outcome_class` banked directly against
     Run 9's `0/4` tier-0 baseline (fulfilling Clause 4's *Done when*, either result counts as done).
6. `[GPU-NEEDED]` **One compiler-graded self-training round**: clause 2, large. Generate tasks, sample the 12B on
   the rig at no cost, filter with the compiler, retrain, and run a paired eval.
   - *2026-12-30 (Iteration 10)*: Completed zero-GPU Clause 2 design, cross-layer referee audit, and `D-6`
     Z3-verified AILANG on-policy rollout filter & 25-benchmark `std/simhash` Held-Out seal in public
     `tools/pkgpar_swarm/` (ADR-003 Bucket 2, `D-8`-independent; spec in
     [m-symbiosis-clause2-compiler-graded-self-training.md](planned/v1_1_0/m-symbiosis-clause2-compiler-graded-self-training.md)):
     1. **AILANG-fix lane finding (`ailang export-training` leak)**: auditing `cmd/ailang/export_training.go:15`
        and `internal/trace/{exporter.go:46-66,scorer.go:36-64}` uncovered that `ailang export-training` defaults
        to `--min-score 0.0` with **zero hard filter** on `stats.HasErrors` or `stats.ContractsPassed < stats.ContractChecks`
        (`ScoreTrace`'s neutral `0.5` defaults give a 1-event crash trace `0.175 > 0.0`, multi-function crashes up to
        `0.525`, and `0/3` contract-violating traces without `EventError` up to `0.800 > 0.7`), while `resolveAndReadSource`
        neither re-checks `.ail` sources nor blocks the 25 sealed Held-Out benchmarks. Filed
        [export-training-admits-errored-and-unverified-traces.md](planned/ailang-core-triage/export-training-admits-errored-and-unverified-traces.md)
        to `ailang-core-triage` per the Boundaries table.
     2. **Post-`2026-12-15` empirical guardrails encoded (`D-FT-27`, `D-FT-29`, Field Notes 33, 34, 36, 41)**:
        enforces 8-bit `mxfp8`/`q8_0`/`bf16` rollout sampling (rejecting 4-bit `:nvfp4`/`q4_k_m`, which drop `12B`
        Held-Out Core `75.0% → 41.7%`), zero prompt swap (`ft-compact-v1` inside `16,384` context), mandatory
        post-edit runtime/test verification before stop (Field Note 33), and `G = 4` zero-variance task
        partitioning (`all_pass_zero_variance` `4/4` quarantined by default so gradient updates focus on `1..3`
        `informative_variance` frontier tasks and `repair_turn_only_mask_failed_prefix` error-repair turns).
     3. **Z3-verified `D-6` AILANG referee & live 25-benchmark `std/simhash` Held-Out seal**:
        `tools/pkgpar_swarm/clause2_selftrain_rules.ail` (`7/7` Z3-proved via `ailang-verify`, `0` caveats, `0`
        uncontracted; `100%` QuickCheck properties passing via `ailang test` with `0` skipped) +
        `tools/pkgpar_swarm/clause2_selftrain_filter.ail` (`! {IO, FS}` — zero `Env` cap, loading all `25`
        `benchmarks/{,retired/}*.yml` specs at `seal_manifest_sha256`
        `sha256:eaf6542aab5a2866acab152c16c108044922e503cc60b62a977a609040b05b7f`, verified live via `ailang-run`
        with `zero_heldout_leaks: true`, `clause2_selftrain_test.ail` `7/7` passing, and `clause2_selftrain_test.go`
        passing via `go test ./tools/pkgpar_swarm/...` with automated 25-ID sync against
        `docs/docs/finetuning/qwen4-35b-a3b.md`).
   - *2026-12-31 (Iteration 11)*: Closed four end-to-end `Harness → Referee → SFT Dataset` join defects in
     public `tools/pkgpar_swarm/` before attended GPU execution:
     1. **Full-group `G = 4` zero-variance sampling (`PILOT_SAMPLE_ALL_G=1`)**: `pilot.sh`'s default
        `PILOT_BEST_OF_N=4` stopped immediately on Candidate 1 passing (`totalRollouts = 1` → rejected by
        `clause2_selftrain_filter.ail` and unable to distinguish `4/4` zero-variance tasks from `1/4` frontier
        tasks). Proved `fullGroupShouldContinue` and `selectGroupWinnerCandidate` in
        `tools/pkgpar_swarm/clause2_selftrain_rules.ail` (`10/10` Z3-proved via `ailang-verify`, `0` caveats,
        `0` uncontracted, `100%` QuickCheck properties passing with `0` skipped) and wired `PILOT_SAMPLE_ALL_G=1`
        in `tools/pkgpar_swarm/{pilot.sh,pilotlib.py}` (`7/7` passing via `py-test-file`) so all `G` tier-0
        candidates run from identical starting checkpoints before promoting the first winning checkpoint.
     2. **AILANG-fix lane finding (`ailang pkg quality --strict` drops `EnforceCallerRequires`)**: auditing
        `cmd/ailang/pkg_quality.go:65,87,155` and `cmd/ailang/verify_package.go:121-128` revealed that
        `pkgQualityCommand` omits `Strict` when invoking `verifyPackage`, `verifyOneModule` drops
        `CaveatRequiresViolation`, and `measurePackageQuality` (`pkg_quality.go:177`) fetches the remote registry
        unconditionally (`30 s` HTTP timeout, no `--offline`). Filed
        [pkg-quality-drops-strict-caller-requires-and-offline.md](planned/ailang-core-triage/pkg-quality-drops-strict-caller-requires-and-offline.md)
        to `ailang-core-triage` per the Boundaries table, and wired `pilot.sh`'s `capture_rollout` to run
        `ailang verify --package . --strict --json` + `ailang test --allow-skips --json --package .` per candidate.
     3. **`D-6` AILANG rollout harvester & task-disjoint `dataset/{train,valid}.jsonl` emitter**: landed
        `tools/pkgpar_swarm/clause2_rollout_harvest.ail` (`! {IO, FS}` — pure AILANG Motoko v2 / `pi` session
        scanner + strict verify/test harvester writing `rollouts_raw.json`, verified against
        `pkg/executor/motoko/testdata/session_*.jsonl` and `testdata/pilot_c2_harvest_fixture/`) and extended
        `clause2_selftrain_filter.ail` (`dataset_dir`) with Z3-proved task-disjoint 80/20 splitting
        (`isTaskInValidSplit5`) writing `dataset/{train,valid}.jsonl` + `clause2_dataset_manifest.json`
        (`clause2_selftrain_test.ail` `10/10` passing; `go test ./tools/pkgpar_swarm/... ./internal/diag/...`
        PASS; live end-to-end `ailang-run` verified). **Live `G = 4` `12B` rollout yields, LoRA training loss, and
        paired Held-Out 24 delta remain UNMEASURED in World.**
   - **Exact attended rig command (`[GPU-NEEDED]`, D-4 compliant — `agy`/`Claude` only, zero API credits: `G = 4` full-group `PILOT_SAMPLE_ALL_G=1` on-policy `12B v1.1.0` `mxfp8` sampling under `rig.lock` → `D-6` AILANG rollout harvester → `D-6` AILANG compiler-referee, 25-benchmark `std/simhash` Held-Out filter & task-disjoint dataset split → `ailang-ops` 7-gate `preflight_gate.py` + 1-epoch LoRA → frozen-`std/` Held-Out 24 `ailang eval-paired`)**:
     ```bash
     OUT_DIR="$HOME/models/finetune/clause2_selftrain_$(date -u +%Y%m%d)"
     AILANG_OPS_DIR="${AILANG_OPS_DIR:-$HOME/dev/sunholo-data/ailang-ops}"
     MK_REPO="${MOTOKO_REPO:-$HOME/dev/mk-12b}"
     mkdir -p "$OUT_DIR/rollouts" "$OUT_DIR/dataset" "$OUT_DIR/eval_c2/motoko_sessions"

     # Step 1a (G=4 full-group on-policy 12B v1.1.0 mxfp8 sampling at 16,384 context + ft-compact-v1, $0 local GPU under rig.lock):
     # NOTE (TST-CORPUS-01 quarantine guard): `task-chess` and `task-inventory` are quarantined eval swarm tasks in
     # `ailang-ops/tools/finetune/quarantine.json` (`verify_quarantine.py` exits 1 on `task-chess`/`task-inventory`/`inventory/`).
     # Point `PILOT_TASK` at a clean non-quarantined synthesis task (`task-<clean-synth>`, never `chess` or `inventory`) when
     # harvesting training data. `PILOT_SAMPLE_ALL_G=1` samples all G=4 tier-0 candidates from identical base checkpoints
     # (NEVER early-stopping on c=1, NEVER 4-bit :nvfp4) and archives per-candidate `verify --package . --strict --json`,
     # `test --json`, `.ail` source, durable `motoko_sessions/session_*.jsonl`, and `rollouts_index.jsonl`:
     SYNTH_TASK="${CLAUSE2_SYNTH_TASK:?set CLAUSE2_SYNTH_TASK to a non-quarantined task-<name> (never chess or inventory)}"
     PILOT_TASK="$SYNTH_TASK" \
     PILOT_LEAD="claude:claude-opus-5-5" \
     PILOT_LADDER="motoko:marked/ailang-gemma-4-12b:v1.1.0 claude:claude-haiku-5-5" \
     PILOT_OLLAMA_URL="${PILOT_OLLAMA_URL:-http://127.0.0.1:11436}" \
     PILOT_LOCAL_CONCURRENCY=4 \
     PILOT_INLINE_IFACE=1 \
     PILOT_INLINE_SELF=1 \
     PILOT_BEST_OF_N=4 \
     PILOT_SAMPLE_ALL_G=1 \
     PKGPAR_OUT="$OUT_DIR/rollouts" \
     AILANG_BIN="$(command -v ailang)" \
       tools/pkgpar_swarm/pilot.sh F "c2-synth-bon4" 1,2,3

     # Step 1b (pure D-6 AILANG `! {IO, FS}` rollout harvester): converts `c2-synth-bon4-F/rollouts_index.jsonl` + Motoko v2
     # session logs + strict Z3/test verdicts into `symbiosis/clause2-rollouts/v1` (`rollouts_raw.json`):
     ailang run --caps IO,FS --entry main tools/pkgpar_swarm/clause2_rollout_harvest.ail <<EOF
     {"run_dir":"${OUT_DIR}/rollouts/c2-synth-bon4-F","out":"${OUT_DIR}/rollouts_raw.json"}
     EOF

     # Step 2 (pure D-6 AILANG `! {IO, FS}` compiler referee + 25-benchmark `std/simhash` Held-Out seal + task-disjoint SFT split):
     # Rejects any exact or SimHash near-duplicate (<= 6 bits) of the 25 sealed Held-Out + retired benchmarks,
     # rejects 4-bit/off-policy/self-graded/unverified/strict-caller-requires-violating rollouts, quarantines 4/4
     # zero-variance easy tasks, writes signed `clause2_receipt.json` (`zero_heldout_leaks: true`), and populates
     # task-disjoint `${OUT_DIR}/dataset/{train.jsonl,valid.jsonl,clause2_dataset_manifest.json}`:
     ailang run --caps IO,FS --entry main tools/pkgpar_swarm/clause2_selftrain_filter.ail <<EOF
     {"rollouts":"${OUT_DIR}/rollouts_raw.json","benchmarks_dir":"benchmarks","max_neardup_hamming":6,"allow_replay_anchor":false,"out":"${OUT_DIR}/clause2_receipt.json","dataset_dir":"${OUT_DIR}/dataset"}
     EOF

     # Step 3 (from private `sunholo-data/ailang-ops` checkout: 7-gate preflight_gate.py + gentle 1-epoch LoRA from base):
     (cd "$AILANG_OPS_DIR" && \
       python3 tools/finetune/preflight_gate.py \
         --dataset "$OUT_DIR/dataset" \
         --base-family gemma4 \
         --lr 1.5e-5 --epochs 1.0 --lora-rank 32 --lora-alpha 64 && \
       python3 tools/finetune/train2.py \
         --dataset "$OUT_DIR/dataset" \
         --receipt "$OUT_DIR/dataset/preflight_receipt.json" \
         --lr 1.5e-5 --epochs 1.0 --out "$OUT_DIR/adapter_c2")

     # Step 4 (paired Held-Out 24 evaluation in isolated frozen-std/ workdir under rig.lock + D-FT-K / Clause 2 bar):
     # Serve exported 8-bit `mxfp8` candidate (`marked/ailang-gemma-4-12b:c2-cand`) on isolated `:11436` (`OLLAMA_CONTEXT_LENGTH=16384`),
     # run Held-Out 24 (`--trials 2 --parallel 1 --prompt-version ft-compact-v1`), archive `motoko_sessions/*.jsonl` via
     # `ailang chains import-motoko`, and compare paired against banked `AILANG 12B v1.1.0`:
     ailang eval-paired --wire=false --json \
       "$HOME/models/finetune/baselines/ailang-12b-v1.1.0-heldout-24" \
       "$OUT_DIR/eval_c2" > "$OUT_DIR/eval_paired_c2_vs_v1_1_0.json"
     ```
     Expected output: Step 1a/1b harvests full `G = 4` tier-0 rollout groups into `$OUT_DIR/rollouts_raw.json`
     (`schema: "symbiosis/clause2-rollouts/v1"`); Step 2 emits `$OUT_DIR/clause2_receipt.json`
     (`schema: "symbiosis/clause2-selftrain-receipt/v1"`, `sealed_heldout_count: 25`,
     `seal_manifest_sha256: "sha256:eaf6542aab5a2866acab152c16c108044922e503cc60b62a977a609040b05b7f"`,
     `zero_heldout_leaks: true`) plus task-disjoint `$OUT_DIR/dataset/{train.jsonl,valid.jsonl,clause2_dataset_manifest.json}`,
     keeping only compiler+Z3(`--strict`)+test-verified `informative_variance` (`1 <= k < 4`)
     `admit_compiler_guided_repair` and `admit_verified_synthesis` episodes; Step 3 signs `preflight_receipt.json`
     (`G1`–`G7` `[PASS]`) and trains `adapter_c2` (`1.0` epoch @ `lr=1.5e-5`); Step 4 archives durable `motoko_sessions/`
     logs into `chains` and writes `eval_paired_c2_vs_v1_1_0.json` checked by `evaluateClause2ReleaseGate`
     (`pairedWins > pairedLosses`, `heldOutLeaks == 0`, `medianPassMsAfter <= 2 * medianPassMsBefore`, fulfilling Clause 2's
     *Done when* or recording a clean `D-FT-K` negative result).
7. `[ATTENDED-RUN]` **World episodes as a labelled data source**: clauses 2 and 3, small design first. Specify what one
   episode record gives a training or recovery row (proposal, verdict, error code, receipts, the
   PR #1024 episode summary, the ACP transcript), and which World grant lets the loop read it.
   Episodes can hold Mark's work too: excerpts stay off git until reviewed, the same rule as item 1.
   Extend the clause 3 analyzer to read the ACP transcript format.
   - *2026-12-23 (Iteration 6)*: Landed full Clause 2/3 World episode data spec, `D-6` AILANG row-eligibility
     & privacy module, and uniform ACP transcript parser (no host transcripts read in World per `D-5`):
     1. **Live World daemon verification (`sched-20261223t132318z-ae284306`, `v1.5.0`)**: confirmed PR #1024
        MCP tools (`episode-summary`, `workspace-checkpoint`, `workspace-checkpoint-diff`, `workspace-restore`)
        and `AILANG v1.5.0` (`7e86a51`) are now active on the running daemon (resolving Iteration 4's `v1.0.0`
        profile pin note). Discovered via live `ailang-check` calls that World MCP check responses return
        `{"ok": true, "passed": false, "error_count": N, "errors": [{"code": "...", "file": "...", "message": "..."}], "world": ...}`
        where `ok: true` is the broker effect status and `passed: false` + `errors` is the compiler verdict
        (unlike Motoko's `{ok, diagnostics}`).
     2. **Design & grant specification**: [m-symbiosis-world-episode-data-source.md](planned/v1_1_0/m-symbiosis-world-episode-data-source.md)
        defines the 6 episode surfaces (proposal, checker/Z3/test verdict, broker SHA-256 receipts + pinned
        `interpreter_version`, PR #1024 `episode-summary` triage manifest, ACP `session/update` JSONL stream,
        and `world/task-outcome/v1`), the derived `world/symbiosis-recovery-row/v1` and
        `world/symbiosis-training-row/v1` (`verified_synthesis` + `compiler_guided_repair`) schemas, and the
        narrow World grant to request from `mission-world`: `Workspace.Read` in scope
        `episodes:preset=pkgpar-*,ple-*,ailang-eval-*,symbiosis-*` (excluding attended `launch-*` sessions).
     3. **Z3-verified `D-6` AILANG rules**: `tools/symbiosis_world_data/{rules,rules_test}.ail` +
        `world_data_test.go` (`1/1` Z3 contract proved in `5.7 ms` via `ailang-verify`, `15/15` AILANG
        inline/property tests + Go `heldout.json` sync test passing) enforces `Generator != judge`, sealed
        Held-Out Core/Stretch/Retired exclusion (`25` tasks), and attended-episode quarantine.
     4. **Clause 3 ACP & World MCP analyzer extension**: `tools/finetune/error_recovery_rate.py` adds
        `parse_acp_all` / `--acp-glob` / `--include-attended-episodes` (coalescing streaming
        `tool_call` + `tool_call_update` frames by `toolCallId`, quarantining `launch-*`/interactive episodes
        by default, mapping `mcp__world__*`, `mcp__ailang-world_world__*`, `ailang-*`, and AGY `call_mcp_tool`,
        and unpacking World `ailang-check` `{passed, errors}` + `ailang-verify` `ailang.verification-evidence/v1`),
        plus committed fixtures `tools/finetune/testdata/world_acp_opencode_12b.transcript.jsonl` and
        `world_acp_agy_abandoned.transcript.jsonl` and `internal/ops/executor/motoko` path fix (`17/17` tests
        passing via `py-test-file`). **World ACP recovery rates on host sessions remain UNMEASURED in World (`D-5`).**
   - **Exact host command (`[ATTENDED-RUN]`, no GPU)**:
     ```bash
     python3 tools/finetune/error_recovery_rate.py \
       --eval-dir eval_results/finetune-pilot5 \
       --eval-dir "$HOME/models/finetune/pilot7d" \
       --motoko-glob "$HOME/dev/mk-*/.motoko/logfile/*.jsonl" \
       --pi-glob "$HOME/.pi/agent/sessions/*/*.jsonl" \
       --claude-glob "$HOME/.claude/projects/*/*.jsonl" \
       --acp-glob "$HOME/.ailang/world/sessions/*.transcript.jsonl" \
       --min-exposures 5 \
       --out-md design_docs/planned/v1_1_0/m-symbiosis-error-recovery-baseline-2026-12.md \
       --out-json .ailang/state/symbiosis/error_recovery_baseline.json
     ```
     Expected output: folds governed World ACP `<episode>.transcript.jsonl` sessions (`pkgpar-*`, `ple-*`,
     `sched-*`, `eval-*`) into the stratified per-error-code recovery report while automatically quarantining
     attended `launch-*` episodes (`skipped_attended_episodes` reported in JSON/Markdown; keep outputs off git
     until private Claude Code excerpts are reviewed).
8. `[GPU-NEEDED]` **12B package swarm on World `host/swarm`**: clause 4, medium. Run the existing
   pkg-swarm 12B pilot as a `world/swarm/v1` spec: agy or Claude for the hard packages, AILANG 12B
   through `opencode acp` on ollama for packages under about 1,350 ELO. Record model, prompt and
   harness versions with each result (clause 1). Then replay the same plan with a second worker model
   for a paired comparison. Starting the swarm on the live daemon is attended *(2026-12-23 note:
   daemon upgrade to `v1.5.0` + PR #1024 tools confirmed live in `sched-20261223t132318z-ae284306`)*.
   - *2026-12-30 (Iteration 9)*: Completed zero-GPU cross-layer join audit, spec, and pure-AILANG (`D-6`)
     `world/swarm/v1` planner & paired-replay tooling in public `tools/pkgpar_swarm/` (ADR-003 Bucket 2):
     1. **Three cross-layer join traps caught & mitigated before spending GPU time** (documented in
        [m-symbiosis-world-host-swarm-12b-pilot.md](planned/v1_1_0/m-symbiosis-world-host-swarm-12b-pilot.md)):
        - *`opencode` `~100k` framework prompt vs `AILANG 12B` `16k` envelope*: `pkg/modelreg/models.yml:5159`
          explicitly omits `opencode` for `AILANG 12B v1.1.0` (*"its ~100k framework prompt overflows 16k"*),
          and `.agents/skills/local-ollama-eval/SKILL.md:188` measures `~100k` `opencode` framework tokens/request
          (`~6.1×` over `OLLAMA_CONTEXT_LENGTH=16384`; uncapping to `131k` inflates VRAM `13 GB → 57–78 GB` and
          leaves `12B`'s trained `16k` `ft-compact-v1` envelope). Routed **Row 28** (`[PARKED — after row 25]`,
          `motoko` ACP worker mode preserving `--profile ollama_12b`) to [motoko-mission.md](motoko-mission.md)
          per the Boundaries table, and gated the `opencode acp` experiment behind an explicit Step-0 Turn-1
          token-count preflight (`<= 12,288` tokens inside `16,384`, recording `blocked_acp_context_overflow`
          if lean MCP-only `opencode acp` still exceeds `12,288` rather than misattributing truncation to `12B`).
        - *World MCP `ailang-cli {op: "prompt"}` overflows `16k`*: verified live on World daemon (`AILANG v1.8.0`
          `0779af9`; note `dev` `std/VERSION` is `v1.10.0`) that `ailang-cli {op: "prompt"}` refuses both
          `--compact` and `--version` (`admitted: none`) and returns `prompts/v0.16.21.md` (`124,736` bytes /
          `~31,184` tokens = `1.9×` `12B`'s entire `16,384` context window), while `op: "lock"` and `op: "pkg"`
          remain omitted. Every `tier0_12b` worker brief therefore pre-injects `prompts/ft-compact-v1.md`
          (`6,406` bytes / `6,381` chars, `sha256:8452d11df9ee263effa20dce37d75cb6c77caf9faac1ea1958004c20c21dc87b`,
          `~1.8k` tokens) + upstream compact+contract `iface`s (`turn1_estimated_tokens <= 3,920`) and sets
          `forbid_full_prompt_op: true`.
     2. **Z3-verified `D-6` AILANG rules & narrow-cap `! {IO, FS}` planner**:
        `tools/pkgpar_swarm/world_swarm_rules.ail` (`7/7` Z3-proved via `ailang-verify`, `0` caveats, `0`
        uncontracted) + `tools/pkgpar_swarm/world_swarm_plan.ail` (`! {IO, FS}` — zero `Env` cap, verified live
        under confined World `ailang-run` policy `["FS", "IO"]`, `world_swarm_plan_test.ail` `8/8` passing, and
        `world_swarm_test.go` passing via `go test ./tools/pkgpar_swarm/...`) + committed `task-chess` Stage 4
        7-package fixture `tools/pkgpar_swarm/testdata/chess_r4_world_swarm_manifest.json` (`3` Wave-1 packages
        `<= 1,350` ELO → `tier0_12b`: `material`, `divide`, `epd`; `4` `> 1,350` ELO → `D-4` `claude`/`agy`:
        `lan`, `attacks`, `pins`, Wave-2 `cli`; canonical `plan_digest`
        `sha256:2362e4f2b96ab79b962e1ec69195c0fabca272b97a7811fdb5ee8ec3f482a59c` invariant across paired
        `claude-haiku-5-5` worker-swap replay). **Live `opencode acp` Turn-1 token count and World `host/swarm`
        outcomes remain UNMEASURED in World.**
   - **Exact attended rig command (`[GPU-NEEDED]`, D-4 compliant: Step-0 `16k` `opencode acp` token preflight → paired `world/swarm/v1` plan generation → attended `ailang-worldd` Arm `WF-12b` vs Arm `WF-haiku` replay on `task-chess` Stage 4)**:
     ```bash
     OUT_DIR="${PKGPAR_WORLD_OUT:-$HOME/.ailang/state/pkgpar-world/runs/wf-c4-r4-$(date -u +%Y%m%d)}"
     OLLAMA_URL="${PILOT_OLLAMA_URL:-http://127.0.0.1:11436}"
     mkdir -p "$OUT_DIR"

     # Step 0 (mandatory 16k envelope preflight on :11436 before spending swarm GPU time):
     # Measure actual Turn-1 prompt_eval_count emitted by Ollama for MCP-only `opencode acp` (or `motoko` once Row 28 lands).
     FW_TOKENS=$(python3 -I - "$OLLAMA_URL" <<'PYEOF'
     import json, os, sys, urllib.request
     # Replace with measured prompt_eval_count from 1-turn MCP-only `opencode acp` smoke on :11436
     # (override via OPENCODE_ACP_FW_TOKENS after measuring once; defaults to 100000 if unmeasured in standard mode):
     print(int(os.environ.get("OPENCODE_ACP_FW_TOKENS", "100000")))
     PYEOF
     )

     # Step 1 (pure D-6 AILANG `! {IO, FS}` planner): emits Arm A (`12B`) + Arm B (`claude-haiku-5-5`) `world/swarm/v1`
     # specs with identical canonical `plan_digest`, disjoint `package:<dir>` write scopes, and Clause 1 three-version pins.
     # Exits 1 with `overflow_context_window` if `FW_TOKENS + brief_tokens > 12288` inside `16384`:
     ailang run --caps IO,FS --entry main tools/pkgpar_swarm/world_swarm_plan.ail <<EOF
     {"manifest":"tools/pkgpar_swarm/testdata/chess_r4_world_swarm_manifest.json","tier0_framework_tokens":${FW_TOKENS},"out":"${OUT_DIR}/arm_a_12b.world_swarm.json","replay_harness":"claude","replay_harness_version":"claude-acp:default","replay_model":"claude-haiku-5-5","replay_out":"${OUT_DIR}/arm_b_haiku.world_swarm.json"}
     EOF

     # Step 2 (attended `ailang-worldd` swarm execution & paired replay against host-prelocked chess-repo at Stage 3 HEAD):
     # Ensure `$HOME/.ailang/state/pkgpar-world/chess-repo` is initialized (`AILANG_BIN=$(command -v ailang) python3 tools/pkgpar_swarm/world_pilot.py init`)
     # and advanced through Stage 3, with Request 4 new package dirs (`lan epd material attacks pins divide`) pre-locked on host.
     ailang-worldd swarm run --spec "$OUT_DIR/arm_a_12b.world_swarm.json" --out "$OUT_DIR/arm_a_12b_report.json"
     AILANG_BIN="$(command -v ailang)" python3 tools/pkgpar_swarm/task-chess/oracle.py grade 4 \
       "$HOME/.ailang/state/pkgpar-world/chess-repo/cli" > "$OUT_DIR/arm_a_12b_hidden_r4.json"

     # Reset shared task repo to the identical pre-Stage-4 commit and replay the exact same plan_digest with Arm B (`claude-haiku-5-5`):
     ailang-worldd swarm run --spec "$OUT_DIR/arm_b_haiku.world_swarm.json" --out "$OUT_DIR/arm_b_haiku_report.json"
     AILANG_BIN="$(command -v ailang)" python3 tools/pkgpar_swarm/task-chess/oracle.py grade 4 \
       "$HOME/.ailang/state/pkgpar-world/chess-repo/cli" > "$OUT_DIR/arm_b_haiku_hidden_r4.json"
     ```
     Expected output: Step 1 either refuses early with `12B 16k context preflight refused (... overflow_context_window)` if
     `opencode acp` cannot strip its `~100k` framework prompt below `12,288` tokens (recording a clean harness-fit block
     pointing to `motoko-mission.md` Row 28), or writes `arm_a_12b.world_swarm.json` and `arm_b_haiku.world_swarm.json`
     sharing `plan_digest: "sha256:2362e4f2b96ab79b962e1ec69195c0fabca272b97a7811fdb5ee8ec3f482a59c"` and complete
     Clause 1 provenance; Step 2 banks uniform `<sessions>/<episode>.transcript.jsonl` files, hidden Stage-4 oracle grades
     (`79` cases), wall-clock time, and paired tier-0 fill delta (`3` `<= 1,350` ELO packages: `material`, `divide`, `epd`)
     against World solo baseline Arm `WA` (`304 s`, `$1.12`).
9. `[BLOCKED: D-8]` `[GPU-NEEDED]` **Compiler- & Z3-refereed semantic contract linter (`ai_contract_linter`)**: clauses 2 and 4,
   medium *(sub-item `(d)` DONE 2026-12-28 Iteration 7; sub-items `(a)` and `(c)` `[BLOCKED: D-8]` — `tools/finetune/ai_contract_linter.py` and executor runtime moved to private `sunholo-data/ailang-ops` in ADR-003 Stage 3C-2; live `:nvfp4` eval uplift `(b)` is `[GPU-NEEDED]`)*. `AILANG 12B` (`marked/ailang-gemma-4-12b:nvfp4`, `Best-of-2`) proposes `requires`/`ensures`
   contracts and boundary `tests [...]` for uncontracted exported pure functions; `ailang check --verify`
   (Z3), `ailang test`, and a Z3 body-mutation non-vacuity check filter proposals to `0%` false-positive
   noise.
   - *2026-12-17 attended PoC & reference oracle (`06cbf753`)*: `tools/finetune/ai_contract_linter.py` (+
     `test_ai_contract_linter.py`) landed. On 12 live uncontracted `export pure func` declarations
     across `ailang-packages` (`auth`, `gcs-storage`, `deontic`, `testing-utils`, `gemini-live`) and
     `stapledons-godot/sim`, `Best-of-2` `:nvfp4` yielded **7/12 (`58.3%`) non-vacuous verified specs**
     (`8/12` raw; `6` Z3-proved `ensures` contracts, `4` passing boundary `tests [...]`, `0` false
     positives, `10.6–36 s`/fn co-resident alongside `qwen3.8:27b`).
   - *2026-12-28 (Iteration 7)*: Verified post-ADR-003 Stage 3C-2 (`2026-12-24`, `v1.6.0`) that
     `tools/finetune/ai_contract_linter.py` and `test_ai_contract_linter.py` moved to private
     `sunholo-data/ailang-ops` (`TestNoOpsTreesInPublicRepo` forbids `tools/finetune/` in
     `sunholo-data/ailang`), blocking `(a)`'s byte-identical JSON verification here until **`D-8`** is
     resolved. Completed `(d)` (`$0` paper cost/latency audit) in
     [m-symbiosis-ai-contract-linter-cost-audit.md](planned/v1_1_0/m-symbiosis-ai-contract-linter-cost-audit.md):
     grounded `/publish` deterministic CPU caps in `cmd/registry-validator/{main,validate,bounded}.go`
     and banked PoC yields; modeled Cloud Run `1× L4` (`UNMEASURED` on GCP) showing `~$0.002/pkg` holds
     only in warm/batched bursts (`k >= 10`) while sporadic isolated publishes pay `~$0.010–$0.012/pkg`
     with no latency win over Studio (`~10–60 s`, `0 s` cold start, `$0/mo`); `min-instances = 1`
     (`~$631–$867/mo`) is not justified below `~6,000 pkgs/day`; and defined concrete switch-over triggers
     (`T1`: `> 150 pkgs/day` or Studio `p95 > 10 min` under `rig.lock`; `T2`: untrusted third-party
     publishers needing GCP container isolation via `min-instances = 0`, `max-instances = 2` at
     `$3–$30/mo`).
   - *Deployment ruling & investigation roadmap (Mark, attended 2026-12-17)*:
     - **No Cloud Run GPUs by default (cost discipline)**: keep `registry-validator` Cloud Run
       (`cmd/registry-validator/main.go`, `POST /publish`) 100% deterministic, CPU-only, and `<2 s`
       (never put LLM inference in the synchronous `/publish` path, and do not provision Cloud Run GPUs
       without an approved cost/volume case).
     - **(a) `[BLOCKED: D-8]` Port `ai_contract_linter.py` to AILANG (`D-6`)**: `! {FS, Process, Net}`,
       verified against the Python reference JSON on committed fixtures (reference oracle now lives in
       `sunholo-data/ailang-ops` per ADR-003 Stage 3C-2).
     - **(b) `[GPU-NEEDED]` Measure bigger-model eval uplift (`motoko-ext-ailang-lint`)**: wire as an
       opt-in `SolverJudge` / post-edit pass so larger coding models (Haiku, Sonnet, Opus, `Qwen 3.8 27B`)
       get fast local `12B :nvfp4` Z3 contract + adversarial boundary-test synthesis before finishing, and
       measure paired eval uplift (`ailang eval-paired`) on `logic_error` benchmarks — plus downstream
       uplift when imported packages expose proved `requires`/`ensures` in `ailang iface` / `ailang pkg docs`
       (activating `uncontracted_requires_violations` in `ai_check.go`). *(2027-01-02 Iteration 12: routed
       ABI 8.0 `motoko_ext_ailang_lint` extension build to [motoko-mission.md](motoko-mission.md) **Row 29**
       per the Boundaries table; exact `[GPU-NEEDED]` paired eval command below.)*
     - **(c) `[BLOCKED: D-8]` Async post-publish Studio Executor worker (`$0`, `0 s` cold start)**: design
       & trial an executor job (in `sunholo-data/ailang-ops`) consuming Pub/Sub `ailang-cascade` events
       after `ailang publish`, running `4×` parallel co-resident `12B :nvfp4` (`8.5 GB` Metal RAM) on the
       Mac Studio (`~10–18 s`/package) to attach verified contract/test PRs or registry quality cards at
       zero cloud GPU spend.
     - **(d) DONE (2026-12-28, Iteration 7) Cloud Run GPU vs. Executor paper cost/latency audit
       (design-only, `$0`)**: landed in
       [m-symbiosis-ai-contract-linter-cost-audit.md](planned/v1_1_0/m-symbiosis-ai-contract-linter-cost-audit.md)
       with exact break-even equations, cold-start vs. warm-batch amortization, and explicit `T0`–`T3`
       switch-over triggers.
     - **(e) `[GPU-NEEDED]` Clause 2 self-training flywheel**: bank every non-vacuous Z3-proved
       `(function, contract, tests)` triple into the compiler-graded self-training pool for future `12B`
       and `27B` rounds.
       - *2027-01-02 (Iteration 12)*: Completed zero-GPU Clause 2/4 cross-layer referee audit, spec
         ([m-symbiosis-clause2-contract-flywheel.md](planned/v1_1_0/m-symbiosis-clause2-contract-flywheel.md)),
         and `D-6` Z3-verified AILANG contract-triple flywheel referee & `(12B, 27B)` SFT pool builder in
         public `tools/pkgpar_swarm/` (ADR-003 Bucket 2, `D-8`-independent):
         1. **AILANG-fix lane finding (`ailang verify --mutants` vacuous test-kill & whole-module scope gaps)**:
            verified in `cmd/ailang/verify_mutants.go:215-266, 354-384` and `verify_mutants_test.go:90-131`
            (`TestVerifyMutants_KilledByTest`) that `ailang verify --mutants` exits `0` (`passed: true`) even
            when `summary.killed_by_proof == 0` (admitting vacuous `ensures { true }` whenever inline `tests`
            kill the mutant) and exits `1` (`uncovered_verified_functions`) when a single-function manifest
            targets one newly-contracted function inside a partially-contracted module. Filed
            [verify-mutants-lacks-proof-kill-and-function-scope.md](planned/ailang-core-triage/verify-mutants-lacks-proof-kill-and-function-scope.md)
            to `ailang-core-triage` per the Boundaries table, and built per-function `ailang.verify.mutants/v1`
            proof-kill parsing directly in `clause2_contract_flywheel.ail`.
         2. **Z3-verified `D-6` AILANG non-vacuity rules & 34-benchmark `TST-CORPUS-01` quarantine seal**:
            `tools/pkgpar_swarm/clause2_contract_flywheel_rules.ail` (`6/6` Z3-proved via `ailang-verify`,
            `0` caveats, `0` uncontracted) + `tools/pkgpar_swarm/clause2_contract_flywheel.ail` (`! {IO, FS}`,
            zero `Env` cap, sealing all `34` Held-Out, Retired, and Frontier/Reimplement `benchmarks/{,retired/}*.yml`
            prompts at `quarantine_seal_sha256: "sha256:7fd01005c0e7f668674cc4a07f1f8addc2a1e14491e29ab113a2b4b8a04dca70"`,
            blocking `_vN` stems and `task-chess`/`task-inventory`/PLE paths, stripping raw `:nvfp4` scratchpads,
            upgrading `Best-of-N` winners on higher `killed_by_proof`, and emitting module-disjoint
            `{train,valid}_{12b,27b}.jsonl` + `flywheel_pool_manifest.json`; verified by
            `clause2_contract_flywheel_test.ail` `6/6` in `5.06 ms`, live confined `ailang-run`, and
            `go test ./tools/pkgpar_swarm/... ./internal/diag/...` PASS). **Live `:nvfp4` ecosystem flywheel
            yield and `9(b)` paired `logic_error` uplift remain UNMEASURED in World.**
   - **Exact attended rig command for `9(e)` (`[GPU-NEEDED]`, D-4 compliant, `$0` local GPU under `rig.lock`: co-resident `AILANG 12B :nvfp4` `Best-of-2` proposal harvest → pure `D-6` AILANG Z3 proof-kill non-vacuity referee, 34-benchmark `TST-CORPUS-01` quarantine seal & module-disjoint `(12B, 27B)` SFT pool emission → `ailang-ops` `verify_quarantine.py` gate)**:
     ```bash
     OUT_DIR="$HOME/models/finetune/clause2_contract_flywheel_$(date -u +%Y%m%d)"
     AILANG_OPS_DIR="${AILANG_OPS_DIR:-$HOME/dev/sunholo-data/ailang-ops}"
     mkdir -p "$OUT_DIR/pool"

     # Step 1 (from `ailang-ops` under `rig.lock`: run `Best-of-2` local `marked/ailang-gemma-4-12b:nvfp4` on clean
     # uncontracted `export pure func` targets across `std/`, `ailang-packages`, and `daneel`, emitting raw proposals +
     # `ailang ai-check --strict --json`, `ailang test --json`, and `ailang verify --mutants --json` per proposal):
     (cd "$AILANG_OPS_DIR" && \
       python3 tools/finetune/ai_contract_linter.py \
         --model "ollama/marked/ailang-gemma-4-12b:nvfp4" \
         --best-of-n 2 \
         --emit-proposals-json "$OUT_DIR/proposals_raw.json")

     # Step 2 (pure D-6 AILANG `! {IO, FS}` Z3 non-vacuity referee + 34-benchmark `std/simhash` & `TST-CORPUS-01`
     # quarantine seal + scratchpad-stripped module-disjoint `(12B <=12,288 tok, 27B <=32,768 tok)` pool builder):
     ailang run --caps IO,FS --entry main tools/pkgpar_swarm/clause2_contract_flywheel.ail <<EOF
     {"proposals":"${OUT_DIR}/proposals_raw.json","benchmarks_dir":"benchmarks","max_neardup_hamming":6,"out":"${OUT_DIR}/flywheel_receipt.json","pool_dir":"${OUT_DIR}/pool"}
     EOF

     # Step 3 (cross-check emitted 12B & 27B JSONL shards against `ailang-ops` hard-fail `verify_quarantine.py` gate):
     (cd "$AILANG_OPS_DIR" && \
       python3 tools/finetune/verify_quarantine.py --dataset "$OUT_DIR/pool")
     ```
     Expected output: writes `$OUT_DIR/flywheel_receipt.json` (`schema: "symbiosis/clause2-contract-flywheel-receipt/v1"`,
     `sealed_quarantine_benchmark_count: 34`, `quarantine_seal_sha256: "sha256:7fd01005c0e7f668674cc4a07f1f8addc2a1e14491e29ab113a2b4b8a04dca70"`,
     `zero_quarantine_leaks: true`, `zero_vacuous_admitted: true`, `scratchpads_stripped: true`, rejecting any proposal
     with `killed_by_proof == 0` even if `verify --mutants` exited `0` via `killed_by_test`), module-disjoint
     `$OUT_DIR/pool/{train_12b,valid_12b,train_27b,valid_27b}.jsonl` (`symbiosis/clause2-contract-triple/v1`), and
     `verify_quarantine.py` `[PASS]` (`0` violations) ready for `build_dataset.py` (`Bucket C`, fulfilling Item `9e`).
   - **Exact attended rig command for `9(b)` (`[GPU-NEEDED]`, D-4 compliant, after `motoko-mission.md` Row 29 lands `motoko_ext_ailang_lint` in `mk-main`: paired on/off evaluation on `logic_error`-headroom Stretch + Contract benchmarks)**:
     ```bash
     OUT_DIR="$HOME/models/finetune/eval_9b_ailang_lint_$(date -u +%Y%m%d)"
     MK_MAIN="${MOTOKO_REPO:-$HOME/dev/mk-main}"
     mkdir -p "$OUT_DIR/off/motoko_sessions" "$OUT_DIR/on/motoko_sessions"
     BENCH_SET="contract_bst_validate,contract_roman_numeral,contract_leap_year,contract_matrix_determinant,contract_rle_roundtrip,contract_sorted_merge,log_file_analyzer,dep_resolver_backtrack,parse_prec_climb,explicit_dataflow_ssa"

     # Control arm (motoko_ext_ailang_lint OFF, solo --parallel 1 under rig.lock):
     MOTOKO_REPO="$MK_MAIN" MOTOKO_AILANG_LINT=0 \
       ailang eval-suite --agent --no-canary --models motoko-local-qwen38-27b \
       --benchmarks "$BENCH_SET" --langs ailang --trials 2 --parallel 1 --output "$OUT_DIR/off"

     # Treatment arm (motoko_ext_ailang_lint ON with co-resident local `marked/ailang-gemma-4-12b:nvfp4` Best-of-2 + Z3 `killed_by_proof >= 1` gate):
     MOTOKO_REPO="$MK_MAIN" MOTOKO_AILANG_LINT=1 MOTOKO_AILANG_LINT_MODEL="ollama/marked/ailang-gemma-4-12b:nvfp4" \
       ailang eval-suite --agent --no-canary --models motoko-local-qwen38-27b \
       --benchmarks "$BENCH_SET" --langs ailang --trials 2 --parallel 1 --output "$OUT_DIR/on"

     ailang eval-paired --wire=false --json "$OUT_DIR/off" "$OUT_DIR/on" > "$OUT_DIR/eval_paired_9b_qwen38_27b.json"
     ```
     Expected output: banks paired `off` vs `on` `RunMetrics` + durable `motoko_sessions/session_*.jsonl` logs and
     `eval_paired_9b_qwen38_27b.json` reporting discordant `logic_error` → pass wins, wall-clock overhead per trial,
     and `uncontracted_requires_violations` catches (`cmd/ailang/ai_check.go:53`) without API credit spend.

---
**Document created**: 2026-12-15 (attended draft). Iteration 0 ratifies it with Mark before any
sprint is routed.
