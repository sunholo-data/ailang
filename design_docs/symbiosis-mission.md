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

## STATUS 2026-12-17 — Iteration 3: Fixed all 3 Clause 3 attended-review faults in `tools/finetune/error_recovery_rate.py` + durable Motoko session banking in `tools/finetune/run_g2d_motoko.sh` (13/13 unit tests passing on committed Motoko v2 + `pilot7d` fixtures). Recovery rates UNMEASURED — awaiting `[ATTENDED-RUN]` on host transcripts and `[GPU-NEEDED]` fresh `v1.1.0` held-out log-banked run. Next: queue item 3 (clause 1 staleness gate; item 2 unblocks once item 1 baseline is banked).

## STATUS 2026-12-15 — Iteration 2: Clause 3 tool (`tools/finetune/error_recovery_rate.py`) + 9 unit tests landed and passing (`py-test-file`). Recovery rates UNMEASURED — awaiting `[ATTENDED-RUN]` on host transcripts (D-5). Next: queue item 2 (clause 1 staleness gate).

## STATUS 2026-12-15 — Iteration 1: Clause 3 measurement spec landed (`m-symbiosis-error-recovery-rate.md`); recovery rates UNMEASURED — blocked on `ailang-docs-agy` preset confinement (`D-5` OPEN). Next: resolve `D-5` or run host command for queue item 1.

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
<!-- decision-ledger:end -->

## Queue (top = next)

1. [ATTENDED-RUN] [GPU-NEEDED] **Recovery rate for each error code**: clause 3, small. Measure it from existing 12B and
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
   - **Exact host command (`[ATTENDED-RUN]`, updated Iteration 3 — keeps unreviewed private excerpts off git)**:
     ```bash
     python3 tools/finetune/error_recovery_rate.py \
       --eval-dir eval_results/finetune-pilot5 \
       --eval-dir "$HOME/models/finetune/pilot7d" \
       --motoko-glob "$HOME/dev/mk-*/.motoko/logfile/*.jsonl" \
       --pi-glob "$HOME/.pi/agent/sessions/*/*.jsonl" \
       --claude-glob "$HOME/.claude/projects/*/*.jsonl" \
       --min-exposures 5 \
       --out-md .ailang/state/symbiosis/error_recovery_baseline_2026_12.md \
       --out-json .ailang/state/symbiosis/error_recovery_baseline.json
     ```
     Expected output: ranked per-model recovery table (`ailang-12b-v1.1.0` from the 54 `~/dev/mk-12b`
     chess-swarm sessions vs `claude-opus`, plus a separate Call-Only Eval Summary table for the 84
     `pilot7d` rows whose tool results were not kept) in gitignored
     `.ailang/state/symbiosis/error_recovery_baseline_2026_12.md` and deterministic JSON in
     `.ailang/state/symbiosis/error_recovery_baseline.json` (pass `--no-excerpts` when writing a
     git-safe report to `design_docs/planned/v1_1_0/m-symbiosis-error-recovery-baseline-2026-12.md`),
     with the 5 lowest-recovery codes (`n >= 5`) ready to route to
     `design_docs/planned/ailang-core-triage/`.
   - **Exact rig command (`[GPU-NEEDED]` — fresh `2×12` Held-Out Core run of `v1.1.0` with tool results durably banked)**:
     ```bash
     NAME_MXFP8=marked/ailang-gemma-4-12b:v1.1.0 \
     MOTOKO_REPO="$HOME/dev/mk-12b" \
     P7D="$HOME/models/finetune/symbiosis_v1_1_0_heldout" \
       bash tools/finetune/run_g2d_motoko.sh eval_motoko_core
     ```
     Expected output: acquires `rig.lock` (`finetune-g2d-eval_motoko_core`), runs 24 held-out Core
     trials (`12 benchmarks × 2 trials`, ~`18/24 = 75.0%` expected) on
     `ollama/marked/ailang-gemma-4-12b:v1.1.0` in Motoko `ollama_12b`, copies all 24 newly created
     `session_*.jsonl` logs (with full `native_tool_results` / inline `ailang check` outputs) into
     `$HOME/models/finetune/symbiosis_v1_1_0_heldout/eval_g2d_motoko_ollama12b/sessions/`, and
     imports all 24 sessions via `ailang chains import-motoko`. Re-run the `[ATTENDED-RUN]` command
     above adding `--eval-dir "$HOME/models/finetune/symbiosis_v1_1_0_heldout"` to include held-out
     Core recovery alongside `c9m` package-mode recovery.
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
   - *2026-12-17 (Iteration 3)*: Fixed all three faults and unit-tested against committed fixtures in
     `tools/finetune/testdata/error_recovery/` (`13/13` passing via `workspace-exec py-test-file`):
     (1) `normalize_stratum` now keys on `marked/ailang-*` / `Sunholo/ailang-*` + version/quant tags
     (`:v1.1.0`, `:v1.0.0`, `:latest`, `:nvfp4`, `:v1.1.0-nvfp4`) and `motoko-g2d-{mxfp8,nvfp4}`;
     (2) Motoko v2 parsing now counts `BashExec` `cmd`+`args` arrays, `ailang_check` (text & `--json`),
     `ext_tool` inline check verdicts (`ailang check: OK`/`FAILED`, `fmt: NOT formatted` parse errors,
     `payload.typecheck`), and `dp7_verifier_rejected` compiler diagnostics while excluding
     `WriteFile`/`EditFile` refusals; (3a) `error_recovery_rate.py` reads `pilot7d` call-only rows into
     `call_only_strata` without fabricating error-code exposures and deduplicates sessions by
     `session_id`/SHA-256; (3b) `tools/finetune/run_g2d_motoko.sh` refuses `/tmp` Motoko paths,
     snapshots and banks newly created `session_*.jsonl` files into durable `$out_dir/sessions/`, and
     imports each session via `ailang chains import-motoko`. **Recovery rates remain UNMEASURED in
     this confined episode** (`D-5`, zero GPU); ready for `[ATTENDED-RUN]` and `[GPU-NEEDED]` commands above.
2. [BLOCKED] **Port the clause 3 analyzer to AILANG (D-6)**: medium. Starts after item 1's three faults are
   fixed and a Python baseline is banked (committed reference fixtures ready in
   `tools/finetune/testdata/error_recovery/`).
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
3. [NEXT] **Staleness gate across the three versions**: clause 1, small to medium. Record the three versions
   in the model card, and add a path-filtered gate that runs the held-out eval and reports the paired
   delta. (Clause 1 log-banking prerequisite landed in `tools/finetune/run_g2d_motoko.sh` in Iteration 3;
   if Item 1's Python baseline has been banked before the next iteration, take Item 2 first.)
4. **Place Inkling 2 Mini untrained**: clause 5, small. An earlier A/B exists at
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
5. **Contract-sliced chess run**: clause 4, medium. Start after round 9 lands; the run 9 harness is
   the baseline.
6. **One compiler-graded self-training round**: clause 2, large. Generate tasks, sample the 12B on
   the rig at no cost, filter with the compiler, retrain, and run a paired eval.
7. **World episodes as a labelled data source**: clauses 2 and 3, small design first. Specify what one
   episode record gives a training or recovery row (proposal, verdict, error code, receipts, the
   PR #1024 episode summary, the ACP transcript), and which World grant lets the loop read it.
   Episodes can hold Mark's work too: excerpts stay off git until reviewed, the same rule as item 1.
   Extend the clause 3 analyzer to read the ACP transcript format.
8. **12B package swarm on World `host/swarm`**: clause 4, medium, `[GPU-NEEDED]`. Run the existing
   pkg-swarm 12B pilot as a `world/swarm/v1` spec: agy or Claude for the hard packages, AILANG 12B
   through `opencode acp` on ollama for packages under about 1,350 ELO. Record model, prompt and
   harness versions with each result (clause 1). Then replay the same plan with a second worker model
   for a paired comparison. Starting the swarm on the live daemon is attended, and needs the daemon
   reinstalled (PR #1023).

---
**Document created**: 2026-12-15 (attended draft). Iteration 0 ratifies it with Mark before any
sprint is routed.
