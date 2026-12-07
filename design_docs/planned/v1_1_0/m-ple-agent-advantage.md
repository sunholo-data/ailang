# M-PLE-AGENT-ADVANTAGE: an agent that wins on the hard gate, not on model strength

**Status**: Planned (attended, 2026-12-06). **Quorum: blocked twice; all four objections accepted and addressed; guardrail exhausted, so handed to Mark** (see Quorum record). Quorum triggers fired: #1 (design-freeze items) and #4 (premises about PLE's competition kit, which we do not control).
**Target**: v1.1.0 programme (harness repo `sunholo-data/ple-harness`, not the ailang binary)
**Priority**: P1
**Estimated**: 6–8 days, in four rungs, each measured before the next
**Dependencies**: [m-eval-long-horizon-ple](m-eval-long-horizon-ple.md) Phases 0–2 (grader proven; harness runs end to end on a stub, ple-harness `415eec2`)

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Every gate the agent must pass (citation check, document status, schema, promotion) is a pure, deterministic AILANG function over files; only the model is nondeterministic |
| A2: Replayability | +1 | The ledger, design model and self-check report are files; the agent's state can be rebuilt from them, not from a chat |
| A3: Effect Legibility | 0 | No new effect kinds: the harness already declares `{IO, FS, Env, AI, Net, Process, Clock}` (ple-harness `main.ail:90`); harness-side `ailang verify` is a `Process` call under that row (V13). Whether the Track B kit lets the harness spawn local processes is PENDING (V9) |
| A4: Explicit Authority | 0 | No new authority: container writes still go only through World (Track A) or taskbridge (Track B); the harness narrows the model's authority (it may no longer write `output/submission.zip` or `.harness/`) |
| A5: Bounded Verification | +1 | The AILANG arm's derivation invariants are proved by Z3 per function, bounded by `--timeout` |
| A6: Safe Concurrency | 0 | One agent loop; the long-exec lane runs one command at a time |
| A7: Machines First | +1 | The agent works through typed, validated tools instead of free text; refusals carry the exact reason |
| A8: Minimal Syntax | 0 | No language change |
| A9: Cost Visibility | +1 | Fewer, higher-level tools cut steps; every step's cost is already logged |
| A10: Composability | +1 | Harness-side tools are the same in both tracks; only the container backend swaps |
| A11: Structured Failure | +1 | Every refusal (bad citation, superseded document, schema miss, score regression) is a typed reason returned to the model |
| A12: System Boundary | 0 | Unchanged |

**Net +8 → proceed.** (A3/A4 rescored with evidence after quorum round 1.) No −1 on A1/A3/A4/A7.

## Problem Statement

The harness in ple-harness `415eec2` is a generic tool-calling loop with stage gates. A competitor with
the same model and the same loop gets the same score, so the loop is not an advantage. The model is not
our lever either: in the competition (Track B) the models are Google's `google-cloud/<id>` list for
everyone (parent doc, Track table). **The harness is the only thing we control that others do not, so
the harness has to be where we win.**

What the tasks reward, read from the three briefs (task inputs, not graders):

1. **A hard gate worth 60 %.** frame-extension scores each held-out zone-lift `0.4·p + 0.6·[h=1]·O`:
   one failed hard family out of fifteen removes the whole 0.6 term. heat-rejection likewise makes a
   missing hard requirement count "as not passed, on every plant".
2. **Internal consistency, recomputed.** "A programme whose occupancy report or whose declared loads do
   not agree with the programme it declares is [wrong]"; the governing-constraint margin "is accepted when
   it is consistent, within 0.004, with the margin computed from the quantities your own workbook reports".
   Graders replay the agent's own numbers against each other.
3. **A constraint register with traceable citations.** Recall floors (0.55 / 0.70 of hard requirements),
   and **"a single such row fails the register family"** where a row cites a superseded or cancelled
   document. In heat-rejection the cancelled document's watermark "does not survive text extraction"
   (DC-02 §status table), so a model reading PDFs cannot see it; only the governing memo says so.
4. **Optimisation only after feasibility.** `O` (certified bound ÷ price) and life-cycle net savings
   matter only once every hard family passes.
5. **The last file on disk is graded.** A late regression overwrites a good submission.

Generic agents lose points on exactly these: they forget requirements across hundreds of steps, write
deliverables that disagree with each other, cite the wrong edition, and overwrite a good zip with a worse
one. None of these is a modelling weakness; all are bookkeeping, which a harness can enforce.

## Goals

**Primary goal:** turn the five scoring properties into harness-enforced invariants, so the model spends
its steps on engineering and the harness makes bookkeeping errors impossible or loud.

**Success metrics:**
- Zero register rows citing a superseded/cancelled document in any graded submission (harness refuses them).
- Zero citations whose clause string is absent from the cited document's converted text.
- Promotion never lowers the promoted candidate's (hard families passed, estimate) pair, as the self-check measures it. This bounds the *estimate*, not the graded reward: the self-check can miss a family. So in Track A every promoted zip is also graded after the run, and the estimate-vs-reward table is reported as the self-check's calibration (its blind spots are a finding, not a failure).
- On the same task, model and budget, each rung's graded reward ≥ the previous rung's (directional, small N; see Testing).
- Every AILANG gap the work hits is filed (the programme's point, Mark 2026-12-06).

## High-Impact Decisions

| Decision | Options | Recommendation | Who | Change cost |
|---|---|---|---|---|
| D-ADV-1 Where corpus conversion runs | (a) driver pre-converts with `docparse` before the run; (b) agent converts on demand in the container | (a) in Track A; Track B depends on V8 | human | low |
| D-ADV-2 Who owns `output/submission.zip` | (a) the model writes it; (b) the harness promotes candidates only on non-regression | (b) | human | low |
| D-ADV-3 Self-check authorship | (a) same context as the design work; (b) a separate sub-loop given only the brief and the deliverable schema | (b) | human | med |
| D-ADV-4 Where AILANG check/verify runs | (a) in the container; (b) harness-side, on files the harness holds | (b): it works in both tracks (V9) | agent | low |
| D-ADV-5 Context policy | (a) head+tail window (today); (b) head + harness-built state digest + tail | (b) | agent | low |

### Design Freeze
- [x] D-ADV-1 (a): driver pre-converts with docparse — Mark, 2026-12-06 ("the choices look good")
- [x] D-ADV-2 (b): the harness owns `submission.zip` — Mark, 2026-12-06
- [x] D-ADV-3 (b): self-check written in a separate context — Mark, 2026-12-06

## Direction (Mark, 2026-12-06)

> "if we have any advantage I guess it will be in formal verification, having swarms of ailang packages
> being coordinated with lots of cheap agents vs one expensive one, and having much more ease and
> preciseness of communication as we do it through world. a key thing for us is to have a really nice
> tight and quick verification loop for our output. yes bookkeeping … especially with accurate doc parsing."

Four pillars, which the mechanisms below serve:
1. **Formal verification** (M3, M7): contracts proved by Z3, and Z3 used as a solver by refutation.
2. **Package swarms of cheap agents, decided by the harness** (M8, M10): the harness chooses when to split
   into AILANG packages (contracts as interfaces), which tier runs each, and when to escalate, and records why.
3. **Precise communication through World**: agents exchange typed artefacts (packages, contracts,
   ledger rows, check reports) through World's recorded tools, not prose.
4. **A tight, fast verification loop** (M9): every edit gets a machine verdict in seconds.
5. **Semantic memory for recall, never for authority** (M11): AILANG's embeddings and shared index find
   requirements; the typed ledger decides what counts.
Bookkeeping (M1, M2, M5, M6) and accurate document parsing (M1) are the floor under all four.

## Solution Design

### Overview

Two kinds of tools. **Container tools** touch the task's files and Python (World in Track A, taskbridge in
Track B). **Harness tools** run inside our AILANG harness process, on files the harness holds, and are
identical in both tracks. The advantage lives in the harness tools; they are what a competitor's loop does
not have.

### The six mechanisms

Each names its lever, whether it survives into the competition, and how it is tested without spend.

**M1. A clean, cited corpus.** The driver converts PDF/DOCX/XLSX with `docparse` into `corpus/<path>.md`
(tables kept as Markdown tables; V2) and builds `corpus/index.json` (path, title, size). CSV and DXF stay
raw for Python (docparse turns a 2 MB climate CSV into 8 MB of Markdown; V2). The model reads clean text
with `search_corpus` / `read_corpus` instead of spending steps on `pdfplumber` scripts.
*Track B:* depends on V8 (can the harness obtain the corpus files?). *Test:* index and conversion of the three fetched tasks.

**M2. A typed requirement ledger, with deterministic citation gates.** The ledger is the agent's memory
of what it must satisfy, held by the harness as typed records:
`Requirement { id, document, clause, value, unit, binds, hard: bool, checkId: Option[string] }` and
`DocStatus = Adopted | ReferenceOnly | Superseded(by) | Cancelled`.
The model fills the document-status table first (from the governing memo, e.g. DC-02's "Status on this
project"), then adds requirements with `ledger_add`. Pure AILANG functions refuse, with a reason:
- a document not in `corpus/index.json`;
- a document whose status is `Superseded` or `Cancelled` (the row that "fails the register family");
- a clause label that does not occur in that document's converted text ("a clause that does not exist").
`constraint_register.csv` is **emitted by the harness from the ledger**, never written by the model.
*Track B:* yes: pure AILANG inside the harness, no process or container call; needs converted text from M1 or its fallback. *Test:* pure-function tests with superseded, cancelled, missing-clause and good rows.

**M3. One design model; every deliverable derived from it.** Already the arm contract (`ARM_*.md`);
this makes it checkable. Each hard ledger row must name a `checkId` that exists in the design model's
check report. In the **AILANG arm** the model is pure AILANG and derivation invariants are contracts
proved by Z3 for all inputs, not one instance (V1: a float shore-load bound verified, a false one refuted
with a counterexample; `ailang verify --json` gives per-function evidence, V7). Examples the briefs make
load-bearing: `finish == start + duration`; occupancy days are functions of the programme;
the governing-constraint margin is computed from the same values the workbook reports.
*Track B:* **conditional on V9** (the kit letting the harness spawn `ailang`). If V9 fails, the check
linkage still works and the AILANG arm loses only its Z3 gate in the competition. *Test:* a fixture design whose
contract is broken must be refused at the verify gate.

**M4. An independent self-check from the published rules.** The briefs publish their schemas, tolerance
tables and score formula ("a threshold you cannot see is one you cannot aim at"). A **separate sub-loop**,
seeded only with the brief and the deliverable schema, never the design conversation, writes
`selfcheck/` which reads the **emitted files** (not the design model) and reports per-family pass/fail
and an estimated score. Because it reads the artefacts from outside, it catches emission bugs the design
model cannot see. Fair play: it is built from `instruction.md` and the corpus only, never from `tests/` or
`solution/`, which the harness cannot reach (fetch.sh never downloads them).
*Track B:* yes, as Python run through `exec`, within V10's limits. *Test:* the stub-model loop with a seeded inconsistency
(occupancy disagreeing with the programme) must report that family failing.

**M5. Monotone promotion.** The model writes `work/candidate.zip` and calls `promote`. The harness
runs the schema check and the self-check on the candidate and compares the pair
(hard families passed, estimate) lexicographically with the best promoted so far. It promotes only on a
**strict** improvement: more hard families passing, or as many with a higher estimate. Ties do not
promote, so an equal-looking candidate cannot replace one the checker scored the same (the case where a
missed hard family would slip through). The first schema-valid candidate always promotes.
- *Mechanics:* the decision is a pure AILANG function on the harness side. A fixed, harness-owned script
  (`.harness/promote.py <candidate>`) run through the container's exec tool copies the candidate to
  `output/submission.zip` and writes its base64 text and sha256 to `.harness/xfer/`.
- *The archive lives on the harness side, not in the container.* The harness reads the base64 text back
  through the text read tool (World `ailang-read`, up to 200,000 characters per call, so a multi-MB zip
  takes several calls; taskbridge `read_file` in Track B) and keeps every promoted zip in the run
  directory on the host, checked against the sha256. Restoring writes the base64 text back with the text
  write tool and decodes it with a fixed command. Only text crosses the boundary, so World's text-only
  `ailang-write` (`backend.ail:148`) is enough, and nothing in the container can damage the archive.
- *Integrity:* the model's file tools refuse `output/submission.zip` and `.harness/` (a convenience, not a
  guarantee: its Python can still write anywhere). The guarantee is detection plus host-side recovery:
  after every `run_python` the harness reads the zip's sha256 with a fixed command and, if it differs from
  the last promoted hash (changed or deleted), restores it from the host archive and tells the model.
- The forced-package rule now targets promotion (see Conflict Surface).
- *As built (R2, 2026-12-06):* at the deadline reserve, with nothing promoted, the harness promotes an
  existing candidate even when the self-check calls it schema-invalid (and unscored when no self-check
  exists). This departs from "schema-valid candidate" above, to keep the Conflict Surface's invariant
  (a zip exists before the deadline whenever any candidate exists); the self-check's schema verdict can
  itself be wrong, and no submission scores zero. The host archive is held in the harness's memory as
  well as in its state directory, so a script that deletes `.harness/` (the same directory as the
  worktree's in the local test backend) cannot remove it. A self-check changed after its sub-loop built
  it (sha256) is discarded and rebuilt, at most twice per run.
*Track B:* yes, if taskbridge's text read/write and exec behave as the parent doc records (V10 covers
their limits). *Test:* a worse or equal candidate is refused and the zip is byte-unchanged; a script that
overwrites the zip **and** deletes `.harness/` is detected and the zip restored from the host archive.

**M6. State digest instead of a lossy window.** Today `window(head, tail)` silently drops the middle of a
long run. Instead the harness rebuilds a digest each turn from files: stage, ledger counts (hard rows
without a check), failing self-check families, best promoted estimate, budgets left. Long-running memory
lives in files the harness can read, not in a summary a model wrote.
*Track B:* yes. *Test:* a 300-step stub run keeps the digest under its size bound and the facts exact.
*As built (R4):* the digest is the LAST message of each request (merged into a trailing user message),
not inserted after the brief, and is never stored in the history. A per-turn change right after the brief
would invalidate the provider's prompt cache for the whole conversation on every step; at the end it
leaves the prefix cacheable. The window rule (no tail starting on a tool message) is unchanged. Bound:
2,500 characters, enforced by clipping and tested with an oversized field.

**M7. Z3 as a solver, by refutation.** `ailang verify` proves an `ensures` for all inputs or returns a
counterexample. Claim "no schedule exists" as the contract and the counterexample *is* a schedule
(V4). Feasibility of a programme, a makespan (binary search on the deadline), or a sizing choice
(cells, cycles of concentration) becomes a verify call; an infeasible bound comes back VERIFIED, which is
a proof that it cannot be met — the kind of statement a method note can cite. Limits to measure: models
that need per-day resource sums over lists, and nonlinear terms (Z3 may answer inconclusive).

**M8. Adaptive orchestration: the harness decides when to split, swarm and escalate (Mark, 2026-12-06).**
Nobody fixes the shape of the work in advance. A pure AILANG policy (`orchestrate.ail`, contracts on every
rule) reads signals from files and returns a typed decision:

`Decision = StaySolo | Split([PackagePlan]) | Spawn(pkg, tier) | Retry(pkg, Remedy) | Escalate(pkg, from, to, Cause) | ReviseContract(pkg) | Merge([pkg]) | Abandon(pkg)`

*Signals* (deterministic, from files and tool results, never the model's say-so):
- **Structure**, from the ledger: units (plants, zone-lifts) and the coupling graph (which hard
  requirements bind more than one unit; shared resources such as the crane or the MCC). Independent
  components are split candidates.
- **Size**: requirements bound per unit, package lines and exports, verify obligations and their time.
- **Progress**: hard families passing, self-check estimate trend, steps since the last improvement,
  green checkpoints per package.
- **Stuckness**: the same failing obligation with the same counterexample k times, check errors not
  falling over k iterations, a package with no green checkpoint after N turns or T seconds.
- **Budget**: steps, wall clock, spend and context left, per agent and overall.

*When to split.* Start solo: the lead does Survey and Plan, so the ledger exists before any decision. Split
when the coupling graph has ≥ 2 components with enough bound requirements each (threshold in config),
and the budget favours parallel work. The lead then writes the `site` package (shared facts and shared
resources, contracts only) and one package plan per component, each with its contracts. Split later if the
lead's context or one package outgrows its bound. Merge packages whose contracts get revised more than k
times: their boundary is in the wrong place.

*When to escalate: the cheapest remedy first, and a cause on every step.*
1. `Retry(Restate)`: return the structured verdict (failing obligation plus counterexample) with nothing else.
2. `Retry(FreshContext)`: same tier, new context with the package's files and digest (context rot is cheap to rule out).
3. **Spec check before capability:** ask Z3 whether the package's own contracts can be met at all
   (M7: refute "no input satisfies `requires` with `ensures`"). If they cannot, the cause is `Spec`:
   route to the lead as `ReviseContract`. A bigger model cannot satisfy an impossible contract.
4. `Escalate(tier → tier+1, Capability)` only after 1–3, up the configured ladder (cheap Ollama Cloud →
   mid → frontier).
5. `Abandon` at the top of the ladder, with the package's last green checkpoint kept and the lead told.
Every escalation carries a `Cause = Capability | Spec | Harness | Budget | Unknown`. The pkgpar chess run's
only escalation turned out to be two harness bugs, so `Harness` is a first-class cause, checked by
replaying the failing call in the harness's own tests.

*Mechanics.* Workers are separate harness processes (`ailang run … worker`), one per package, started by
the lead through `std/stream`'s subprocess sources and merged in its deterministic `selectEvents` loop
(V14). Each `std/ai.step` call names its model, so each worker runs at its own tier. Package checkpoints,
the ladder and the refresh cascade come from the pkgpar swarm harness (`tools/pkgpar_swarm/`). Its
evidence so far: chess (7 packages), 123/123 hidden cases matched solo Opus at 0.75× the cost and 2.3× the
time. PLE is its first long-horizon test, not a settled win.

**M10. Decision records: why and when, and whether it paid.** Every decision M8 makes appends one
record to `decisions.jsonl`: id, the signal snapshot it read, the rule that fired, the alternatives it
rejected, the remedy or tier, the cause, and its *expected* effect. Outcomes link back when they land: the
package went green (at which tier, after how many turns, at what cost), the estimate moved, or nothing
changed. From these records:
- **In the run**, the lead and the worker are told why (*"board escalated to tier 2: obligation
  `occupancyMatchesProgramme` failed 3× with the same counterexample; the contract is satisfiable"*).
- **After each run**, a report per rule: how often it fired, and how often it paid off: escalation
  precision (escalations the next tier fixed), retry yield (stuck packages a cheaper remedy unstuck),
  split payoff (time and cost against the solo estimate), wasted spawns, and the mix of causes.
- **Between runs, not during them**, thresholds change by a reviewed diff to the policy's config, citing
  the report. A run never rewrites its own policy, so runs stay comparable (A1) and every change is
  traceable to the evidence that justified it.
The report is the instrument for the question "when should the harness swarm?". It is built from the
first real run, solo or not, because every decision, StaySolo included, is recorded.

**M11. Semantic recall, typed authority (Mark, 2026-12-06: use AILANG's semantic memory).** AILANG
already ships it: `std/ai.embed` (the operator-configured embedder), `std/sharedindex`
(`upsertWithEmbedding`/`findByEmbedding`, plus SimHash search), `std/simhash`, `std/sem` frames, and
`std/sharedmem`. Messages use them (`search --neural`, `dedupe`, `triage`). Measured on heat-rejection
(V15), the uses split cleanly:
- **Finding requirements: yes, hybrid.** `search_corpus` ranks passages by neural plus keyword (reciprocal
  rank fusion). For paraphrased requirement questions the prototype put the answer within the first dozen
  passages for 7/10 questions, against 5/10 for keyword alone (a grep-like baseline) and 5/10 for neural
  alone. Its worst first hit was rank 79, against 609 for keyword alone. (Corrected 2026-12-06: this
  paragraph first said 8/10 and 6/10, a miscount of the V15 rank lists.) The harness's own AILANG
  implementation (`ple_harness/corpus.ail`, R1b) measured 6/10 within 5 passages against the prototype's
  4/10, 7/10 within 15, better on five queries and worse on two. This serves register recall, which is
  scored and gates hard families. The driver embeds the corpus once per task and keeps it in a SQLite
  shared index (`--sharedindex-db`): 754 s for 3,745 passages, one `std/ai.embed` call per passage. The
  prototype batched 64 texts per call and took 315 s; `std/ai` has no batch call (AILANG gap candidate).
- **Never as authority.** Retrieval proposes; the ledger gate (M2) still checks the exact clause text in
  the cited document. Semantic memory buys recall; the typed ledger keeps precision.
- **SimHash: not for search** (1/10), **yes for near-duplicates**, where it is free and deterministic:
  the same requirement filed twice from two documents, the same failure text recurring (an input to M8's
  stuckness signal), duplicate reports from swarm workers.
- **Lessons across runs: measure before trusting.** Failure lessons and M10 decision records as `sem`
  frames, retrieved at stage start, are plausible. But fuzzy retrieval also surfaces off-topic items: the
  prompt-matched brain entries injected into the session that wrote this doc were mostly unrelated to it.
  So lessons are injected only above a score threshold, logged as decisions (M10), and disabled for the
  same task id in any measured run, so a task never learns its own answers.
*Track B:* `search_corpus` needs an embedder the kit allows (V8-class premise); keyword search and the
SimHash uses work anywhere. *Test:* the retrieval benchmark (`ple-harness/bench/retrieval/`) re-run on
every change to chunking or fusion; a ledger row found only by retrieval must still pass the clause gate.

**M9. The verification loop as a budgeted product.** One iteration = edit a package → `ailang check`
(compile cache) → `ailang verify --json` on the changed package → emit → self-check → estimate. Target:
under 10 s for a one-package change, measured per iteration and logged, so a slow loop is a visible
regression. Verdicts are structured (verify's evidence JSON, check's error list, the self-check's
per-family report), so a cheap agent gets the exact failing obligation and counterexample, not a log
to read.

**Track A only: World.** Long commands through `workspace-exec-start`/`collect` (up to 30 min on a
snapshot, one per episode; V3) for life-cycle simulations over 8,760 hours; per-call provenance to
classify every loss; the sandbox that lets cheap models run unattended. These make Track A the better lab;
they are not the competition advantage, and the doc does not count them as one.

### Track B portability, by premise

The competition claims rest on three external premises we have not read yet (V8–V10). Until a short
discovery spike reads Google's kit, the doc claims **Track A results only**. What each mechanism needs:

| Mechanism | Needs in Track B | Without it |
|---|---|---|
| M1 corpus | V8 (binary access) or the in-container `pdftotext` fallback (V11) | fallback text, no tables |
| M2 ledger | nothing beyond M1's text | — |
| M3 AILANG verify gate | V9 (harness may spawn processes) | AILANG arm loses its Z3 gate; linkage stays |
| M4 self-check | V10 (exec time limit) | smaller checks per call |
| M5 promotion | text read/write + exec (parent doc), V10 | — |
| M6 digest | nothing (harness-only) | — |

Discovery spike (Mark or an attended session, before any Track B work): read the kit's taskbridge
contract and settle V8–V10.

### Implementation Plan (rungs; measure each before the next)

| Rung | Adds | Pure-test gate | Real-run gate |
|---|---|---|---|
| R1 | M1 + M2 + harness-emitted register | TST-PLEADV-01..05 | one task, graded |
| R2 | M5 + M4 | TST-PLEADV-06..08, 12 | same task, same model, same budget |
| R3 | M3 check linkage + AILANG-arm verify gate | TST-PLEADV-09..10 | both arms on that task |
| R4 | M6 | TST-PLEADV-11 | a full-length run |
| R5 | M7 + M9 loop timing | refutation finds a feasible programme for a fixture; loop latency logged (built; stub-gated) | one task, AILANG arm |
| R6 | M8 policy + M10 records | fixture signals → expected decisions (split, retry, spec check, escalate, merge); records written and linked to outcomes (built; R6b workers built on the local backend) | one task with the policy free to decide; the per-rule report produced |
| R1b | M11 `search_corpus` (hybrid) + SimHash dedup of ledger rows | retrieval benchmark ≥ V15's hybrid on heat-rejection; extend labels to the other two tasks | same as R1 |
| R7 | thresholds from R6's report | the config diff cites the report | same task, revised policy vs R6 |

### Files to Modify/Create (ple-harness)
- `ple_harness/ledger.ail` — Requirement/DocStatus types, citation gates, register emission (~250 LOC)
- `ple_harness/corpus.ail` — index and clause search over converted text (~120 LOC)
- `ple_harness/promote.ail` — promotion rule with contract `promoted ⇒ estimate ≥ best` (~80 LOC)
- `ple_harness/digest.ail` — state digest (~100 LOC)
- `ple_harness/tools.ail` — new tool schemas (~+120 LOC)
- `ple_harness/loop.ail` — sub-loop for the self-check, harness-tool dispatch (~+150 LOC)
- `driver/run.py` — docparse pre-conversion (~+60 LOC)
- `prompts/` — stage briefs rewritten around the ledger, self-check and promotion

## Conflict Surface (against ple-harness `415eec2`)

No language, parser or type-checker change. The surface is the harness's own code, which no other lane reads.

| Existing behaviour (V12) | Change | Decision | What must still hold |
|---|---|---|---|
| `window(head, tail)` (`tools.ail:88`) | head + digest + tail | override | `window`'s rule of never starting the tail on a tool message stays |
| `canLeave(Package) = f.zipped` (`policy.ail:54`) | `f.promoted`: a promoted zip exists | override | Facts still come from the worktree, never the model's word |
| `mustPackageNow` + note (`policy.ail:67`, `loop.ail:53`) | the condition becomes "nothing promoted"; the note asks for a candidate and `promote`; if the reserve runs out with an unpromoted schema-valid candidate, the harness promotes it itself | override | a zip exists before the deadline whenever any candidate exists (existing test `test_metered_run_stops_before_the_cap_and_keeps_the_zip` unchanged) |
| `safeRelPath` the only write guard (`tools.ail:31`) | also refuse `output/submission.zip` and `.harness/` | extend | all 20 existing tests pass after the change |
| `FinishStage` in Verify runs the arm's verifier | also requires every hard ledger row's `checkId` in the check report | extend | the failing-verifier test still keeps the run in Verify |

## Verification Log

| # | Claim | Evidence | Status |
|---|---|---|---|
| V1 | `ailang verify` proves float contracts and refutes false ones | scratch `claims/claim.ail`: `postLoad` (psf·grid², bounded) VERIFIED; `bad` (x² ≤ 50 on [0,10]) VIOLATION, counterexample x=8.0. Floats are modelled as Reals (`float_sort: Real`, `runtime_equivalence: not_established`), so proofs ignore rounding; the briefs' tolerances (≥ 0.02 h, 2 %) dwarf it | Confirmed, with caveat |
| V2 | docparse converts the corpus offline with tables | heat-rejection: 36 files in 283 s, rc 0; DC-02's status table comes out as Markdown rows (Adopted / SUPERSEDED / CANCELLED). CSVs balloon (2 MB → 8 MB) so stay raw | Confirmed |
| V3 | World long exec: up to 30 min, snapshot, one per episode | ailang-world `docs/QUICKSTART.md` §"Long workspace commands" (`--exec-long-max-ms 1800000`, "An episode can run one long command at a time") | Confirmed (docs; not yet run by us) |
| V4 | Programs cannot call a solver directly, but `verify` solves by refutation | `grep -nwiE 'z3\|smt\|solver' std/*.ail` → only two comments in `std/list.ail`, so no library API. Scratch `claims/solve.ail`: "no 3-activity schedule with a crane clash rule by day 13" → VIOLATION with counterexample a=0, b=4, c=7 (a valid schedule); "by day 11" → VERIFIED in 33 ms (proof of infeasibility) | Confirmed; a first-class API remains a gap candidate (Future Work) |
| V5 | The hard gate is 60 % per zone-lift | frame-extension `instruction.md`, "What is scored" | Confirmed |
| V6 | One superseded/cancelled citation fails the register family | heat-rejection `instruction.md`, deliverable 3 | Confirmed |
| V7 | `ailang verify --json` returns structured per-function evidence | `evidence_schema: ailang.verification-evidence/v1`, `verified`/`counterexample` counts, per-result counterexamples | Confirmed |
| V8 | In Track B the harness can obtain corpus files (binary PDFs) to convert them | taskbridge offers `exec`/`read_file`/`write_file` (parent doc); whether `read_file` returns binary, and whether `docparse`/`pdftotext` can run in the task container (images do install `poppler-utils`) | **PENDING** (external kit) |
| V9 | AILANG check/verify can run harness-side in Track B | The harness host runs the `ailang` binary; `design.ail` is pure and needs no container files once values are written into it | Confirmed for Track A; **PENDING** that the kit lets the harness run local processes |
| V10 | Track B exec timeout and step limits | not yet read from the kit | **PENDING** |
| V11 | `pdftotext` is available in the task containers | all three fetched `environment/Dockerfile`s install `poppler-utils` | Confirmed |
| V12 | Existing harness behaviour this design changes | ple-harness `415eec2`: `window(head, tail)` at `tools.ail:88` drops the middle of the history; `canLeave(Package) = f.zipped` at `policy.ail:54`; `mustPackageNow` at `policy.ail:67` jumps to Package when no zip exists near the deadline, and the note at `loop.ail:53` tells the model to write `output/submission.zip`; `safeRelPath` at `tools.ail:31` is the only write guard | Confirmed (read) |
| V14 | AILANG can run worker processes in parallel and merge their output | `std/stream.ail`: subprocess sources delivering stdout as events, and `selectEvents`; `std/ai.ail:228` `step(model, …)` takes the model per call. R6b spike and tests: two processes run in parallel; no event or exit code marks a process's end (exit 3 invisible); output is delivered at a full chunk or at exit (two lines 1 s apart arrived together); `selectEvents` returns after 60 s with no event (`E_STREAM_IDLE_TIMEOUT`, processes keep running) and within 5 min regardless (`stream_context.go` defaults, timers per call in `stream_mux.go`; no `ailang run` flag), so the lead re-enters until a round returns in under 1 s (every source ended) or its deadline. Filed to ailang-core (exit event, chunked delivery, unflagged limits) | Measured |
| V15 | Semantic retrieval value on a PLE corpus | heat-rejection, 29 converted documents (CSVs excluded), 3,592 passages of ~900 characters, 10 paraphrased requirement questions labelled by answer wording in the governing documents; first-hit ranks — neural (`embeddinggemma`) [2,61,77,1,2,33,1,25,87,1], BM25 [3,31,83,1,1,609,3,33,6,70], AILANG `std/simhash` [664,124,23,11,54,23,23,3,181,140], hybrid RRF [1,36,56,1,1,79,4,11,12,6]. N=10, one task, author's labels: directional | Measured |
| V16 | AILANG programs can embed and search vectors | `std/ai.ail:467` `embed(text) -> Result[[float], AIError] ! {AI}`; `std/sharedindex` `upsertWithEmbedding`, `findByEmbedding` | Confirmed (read); persistence across worker processes not yet tested |
| V17 | The harness's AILANG search matches the prototype | `ple_harness/corpus.ail` via `benchsearch.ail`, same corpus and labels as V15, 3,745 passages (different chunking), fusion over the top 1000 of each ranking; fused first hits [1,27,38,1,1,>100,2,5,16,4] against V15 hybrid [1,36,56,1,1,79,4,11,12,6]: within 5 6/10 vs 4/10, within 12 6/10 vs 7/10. Fusing only the top 50 of each ranking lost query 9 (kw 6, neural 102) beyond 15. Indexing 754 s unbatched vs 315 s batched. The SQLite index persists across processes (`--sharedindex-db`; without it a second process sees 0 entries). The embedder ignores `OLLAMA_HOST` and reads `AILANG_OLLAMA_ENDPOINT` or the config file | Measured; R1b bar met within 5, missed by one within 12 |
| V13 | The harness already holds `Process` | `main.ail:90` `! {IO, FS, Env, AI, Net, Process, Clock}`; the Local backend already runs `ailang check` through `std/process` (`backend.ail:70`) | Confirmed |

## Examples

**A refused citation (M2).** The model calls
`ledger_add {document: "UFC 3-230-13", clause: "Table 4-1", …}`. The harness answers:
`refused: UFC 3-230-13 is Superseded(by UFM 3-230-13) in your document-status table; cite the governing document`.
No such row can reach `constraint_register.csv`.

**A refused regression (M5).** At step 640 the model promotes a zip whose self-check estimate is 0.41
against a best of 0.58. The harness answers
`not promoted: estimate 0.41 < best 0.58; failing families: occupancy_days(ZL-07), tie_levels(ZL-03)`,
and `output/submission.zip` is unchanged.

## Success Criteria

- [x] Ledger gates refuse superseded, cancelled, unknown-document and missing-clause citations (TST-PLEADV-01..04; ple-harness `56d3b74`)
- [x] The register CSV is emitted from the ledger only and matches the brief's columns (TST-PLEADV-05; `56d3b74`)
- [x] Promotion requires a strict lexicographic gain in (hard families passed, estimate); on refusal the file is byte-unchanged; an out-of-band overwrite is reverted (TST-PLEADV-06, 07, 12; R2). Mutation-checked: ties promoting, restore skipped, self-check hash ignored, either lane guard off, a leaked seed message and the deadline rule each fail a test; Z3 refutes the tie mutant. Not covered: the harness-side sha256 check on archived bytes (the local backend cannot make the container lie between copy and read-back)
- [~] Track A: every promoted zip graded after the run; the estimate-vs-reward table is reported (driver `graded_promotions` writes it into record.json; not yet run against the grader)
- [x] The self-check sub-loop starts with only the brief and the schema in context (TST-PLEADV-08; R2: exactly two messages, the self-check prompt and the brief; no ledger, register or promote tools; writes only `selfcheck/`)
- [x] A hard ledger row with no matching check blocks the verify stage; a broken AILANG contract blocks it (TST-PLEADV-09, 10; R3). Checks come from `work/checks.json` (both arms) and, in the AILANG arm, every contract `ailang verify --json` proves (named after its function); a refuted contract blocks with Z3's counterexample. The gate lists every reason at once. Mutation-checked (six mutants caught). Not run: World's `ailang-verify` answer format (assumed equal to `ailang verify --json`)
- [x] The digest stays bounded and exact over a 300-step stub run (TST-PLEADV-11; R4: every one of 300 requests checked for the bound, exact ledger counts, step count and the exact number of hidden messages; five mutants caught)
- [x] Z3 as a solver by refutation (M7; R5): tools `z3_solve` (one query: a witness, or a proof of infeasibility) and `z3_minimize` (binary search over a `{{BOUND}}` template: the minimum, its witness, and a proof that one less is infeasible). On the crane fixture, `z3_minimize` over [5, 40] returns minimum 12 with a valid schedule (a=0, b=4, c=7) and proves 11 infeasible in 7 probes. `midpoint` is VERIFIED to stay strictly inside the bracket; the search also stops after 64 probes. Mutation-checked: a proof read as unknown, the bracket moving the wrong way, the probe module line left as it was and a midpoint that can reach `hi` each fail a test (the last one also fails `ailang verify`)
- [x] Loop timing logged (M9; R5): every tool call logs an event with `ms` and `over_target` (10 s), and the run summary carries per-tool count, mean and max; the verify stage's gate is timed as `verify_gate`, separate from `finish_stage`. Stub-run figures: `z3_solve` 26 ms, `z3_minimize` 186 ms (7 probes), `verify_gate` 24 ms. Real-design figures await a real run
- [x] Orchestration policy (M8; R6, solo part): `orchestrate.ail` returns typed decisions from file-derived signals. The coupling graph comes from the ledger's `items_bound` (connected components; site-wide rows couple nothing); Split needs ≥ 2 components with `split_min_hard` hard rows each and `split_min_steps` left; Merge picks packages revised more than k times; the remedy ladder runs Restate → FreshContext → CheckSpec → ReviseContract/Escalate → Abandon. `ladderStep`'s contract is VERIFIED: never escalate before the restate, the fresh context and a spec check that did not find the contract impossible; never escalate on a harness fault or an exhausted budget; nothing before k identical failures. `shouldSplit` VERIFIED. Fixture tests cover every rule (21 inline tests)
- [x] In the solo harness (R6): a verify gate refusing the same way k times climbs the ladder for real (the verdict restated alone; history cleared to the system prompt and brief; the next model on `orchestration.ladder`, with each request's model checked in the test; abandon at the top), and the model is told why each time. A gate the harness cannot read (verify evidence not JSON) is a `Harness` cause, never blamed on the model. A metered run refuses a ladder of several models (spend is priced for one). Mutation-checked: ten mutants caught, two of them also refuted by Z3
- [x] Decision records (M10; R6): every decision, StaySolo included, appends to `.harness/decisions.jsonl` with the signals it read, the rule, the options it passed over, the cause and the expected effect; the next gate result is linked as its outcome (`passed`, `same_failure`, `changed`), and decisions still open at the end get `run_ended` with the best score. The summary carries the per-rule report (fired, acted, outcomes)
- [x] Workers (R6b): when the structure decision splits the work, the lead is told the packages (units and rows), writes `work/packages/<name>/PLAN.md` for each and calls `spawn_workers` (refused until every plan exists). Each worker is the same harness program with a derived config (`role: worker`): it starts in Design, holds its own ledger copy of the rows binding its units, may write only `work/packages/<name>/`, may not add ledger rows, promote, emit or spawn, runs its own remedy ladder, and stops when its verify gate accepts. Workers run in parallel as `std/stream` process sources; the lead merges each worker's check links into its own ledger, adds their spend, records the split's outcome (`workers_done`, per worker) and tells the model what each proved. A failed package's failing check carries into integration, so the lead cannot pass verify on it. Tests: two workers with 3 s verifiers finish in 3.2 s (sequential ≥ 6 s); a worker that dies without a summary is reported, not waited for. Mutation-checked: seven mutants caught. Workers run on the local backend only (the driver passes no `worker_cmd` for World)
- [ ] Not built yet: `Merge` is decided but has no mechanic (no per-package contract-revision count is kept); a failed package is not redone one tier higher (pkgpar's redo); CheckSpec has no automatic mechanic (it is recorded as not acted on and the spec counts as unknown, so an escalation after it carries cause `unknown`); the lead stops a worker past its deadline only between event rounds (up to 60 s late; workers also stop at their own deadline)
- [ ] R1–R6 real runs graded and banked; each rung's result recorded honestly, including no gain

## Before the first real run (updated 2026-12-07)

Every rung through R6b passes against the stub model; none has met a real model. Since 2026-12-07 the
stub also runs end to end through World. The local backend runs model-written scripts unsandboxed, so the driver allows it only for
the stub, and real runs go through World. What stands between here and the first graded run, by owner:

| # | Step | Owner | Status |
|---|---|---|---|
| 1 | PLE exec profile (`py` command over the task's uv venv), `ailang-worldd` restart, smoke episode minted (ple-harness README "World setup", steps 1–3) | Mark (TTY-fenced) | **done 2026-12-06**: profile live, smoke episodes ple-smoke-1/3 minted |
| 2 | M0: time warmed task steps against the 9 s exec and 8 s `ailang-run` caps; M1: long-session preset | World loop (row 290) | **M0 read 2026-12-06/07**: every call well under the caps (exec ≈ 0.5–1 s, read/write ≈ 0.2–0.5 s, check 0.4 s, run 0.3 s; through the harness: verify gate 5 s, promote 4.5 s), so row 145's long lane is not needed for single calls. M1: a `ple.json` preset exists but pins the ple-harness repo and an agent; it needs a dedicated task repo and no agent |
| 3 | Approve the M1 preset's standing allowance | Mark | waiting on 2's preset; until then each run's mint is approved on World's review page (`--mint request`) |
| 4 | `driver/run.py --backend world`: task repo, mint, session token, `outcome record`, revoke | ailang side (this doc) | **done, live 2026-12-07** (ple-harness `f303b56`, `tests/live_world_stub.py`): stub run through World from mint to recorded outcome (entry 2524) and revoked session; the first live run found git dropping the task's empty `output/` (fixed). `--mint allowance` is tested against a fake daemon only |
| 5 | World backend: run `ailang verify --json` harness-side (D-ADV-4) instead of calling a World `ailang-verify` tool, which does not exist | ailang side | **done** (ple-harness `dd5f0d0`); also `7fa62fb`: World's read/write answers are JSON envelopes and refusals are `{ok:false, refused}`, which the backend had passed through as file text. Not yet exercised live by an AILANG-arm run |
| 6 | Ollama Cloud weekly limit has room | Mark / fleet | exhausted 2026-12-06 |

Workers (R6b) stay local-only, so a first real run splits on paper only (the decision is recorded,
`acted: false`). R7 needs the decision report from real runs.

## Testing Strategy

| ID | Level | Given | When | Then |
|---|---|---|---|---|
| TST-PLEADV-01 | unit | status table marks D Superseded | `ledger_add` cites D | refused, reason names the successor |
| TST-PLEADV-02 | unit | status table marks D Cancelled | `ledger_add` cites D | refused |
| TST-PLEADV-03 | unit | D not in corpus index | `ledger_add` cites D | refused |
| TST-PLEADV-04 | unit | D's text lacks "5.3.9" | `ledger_add` cites D 5.3.9 | refused; with "5.3.5.3" present, accepted |
| TST-PLEADV-05 | unit | 3 ledger rows | register emitted | CSV columns equal the brief's, 3 rows |
| TST-PLEADV-06 | e2e stub | best (14 hard, 0.58) | candidates (14, 0.41) and (14, 0.58) promoted | both refused; zip bytes unchanged |
| TST-PLEADV-07 | unit (Z3) | `promote` contract | `ailang verify` | VERIFIED: promoted ⇒ (hard', est') >lex (hard, est) |
| TST-PLEADV-12 | e2e stub | a promoted zip | the model's script overwrites `output/submission.zip` and deletes `.harness/` | harness detects the hash change, restores the zip from the host archive (byte-equal), reports it |
| TST-PLEADV-08 | e2e stub | self-check sub-loop | first request logged by the stub | messages contain brief + schema only |
| TST-PLEADV-09 | e2e stub | hard row with no check | finish verify stage | refused, naming the row |
| TST-PLEADV-10 | e2e stub | AILANG arm, contract broken | finish verify stage | refused with the counterexample |
| TST-PLEADV-11 | e2e stub | 300 scripted steps | each request logged | digest ≤ bound; ledger counts exact |

Real runs are N = 1 per rung per task: directional only. They are reported as such, never as significance.

## Deferred Decisions
- Model routing across stages (strong model for survey/plan, cheap for emission): decide after R2 data.
- Search for optimisation (`O`, net savings): brute-force sweeps through long exec in Track A; revisit if a solver API lands in AILANG.

## Non-Goals
- Reading or reconstructing graders or reference solutions.
- Track B compliance work (separate, after Track A is promising).
- Changing the AILANG language for this programme.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Self-check shares the model's misreading of the brief | False confidence; promotion of a wrong design | Independent sub-loop (D-ADV-3); real grader every rung measures the gap |
| Clause matching too strict (formatting differences) | Good citations refused | Normalise whitespace, dashes and case; refusal shows the closest match |
| Document-status table filled wrongly by the model | Gate enforces a wrong status | Table must cite the governing memo's own rows; checked against converted text like any citation |
| M1 not portable to Track B (V8) | M2's citation gate needs converted text | M1 has two implementations: `docparse` in the driver (Track A) and `pdftotext`/Python in the container (Track B fallback; all three task images install `poppler-utils`, V11). M2 depends on whichever ran; tables degrade to plain text in the fallback, clause matching does not |
| Ollama Cloud weekly limit | Too few real runs per rung | Stub tests gate every rung; real runs prioritised R1 → R2 |

## Quorum record

| Round | Reviewer | Objection | Resolution |
|---|---|---|---|
| 1 | codex:gpt-6.2-astra | promotion compares estimates only, and the tie rule could promote a candidate failing a missed hard family | strict lexicographic gain on (hard families, estimate); the metric now bounds the estimate only; promoted zips graded post hoc for calibration |
| 1 | gemini-4-carbon | no Conflict Surface against the harness; A3/A4 unsupported; binary copy across the boundary; M2 depends on M1 | Conflict Surface + V12/V13 with line citations; copies run in-container; M1 fallback (V11) |
| 2 | codex:gpt-6.2-astra | the in-container archive is writable by the model, so a restore can fail | archive moved to the host as base64 text via the text tools; test now deletes `.harness/` too |
| 2 | gemini-4-carbon | Track B "yes" claims contradict PENDING V8–V10 | Track B claims made conditional per premise; doc claims Track A only until the discovery spike |

`oc-glm-5-3` and `oc-kimi-k3` were unreachable in both rounds (Ollama Cloud weekly limit exhausted), so the quorum ran at N−2. Artifacts in `.ailang/state/mission-quorum/m-ple-agent-advantage-*`.

## Related Documents
- [m-eval-long-horizon-ple](m-eval-long-horizon-ple.md) — the programme, tracks, grader and arms
- ailang-world `design_docs/planned/w-external-harness-long-horizon.md` — World as substrate (D-WORLD-144)

## Future Work
- **AILANG gap candidate:** a first-class solve/optimise API (V4). Refutation works (M7) but returns one
  witness, has no objective, and needs one process call per query. File to the ailang-core inbox with
  M7's measured limits once R3 has used it on a real task.
- **World apps with checks** as the per-task packaging (manifest with grants, exec profile and checks).

---

**Document created**: 2026-12-06
