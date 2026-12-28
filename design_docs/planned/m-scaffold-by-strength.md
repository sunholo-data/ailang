# M-SCAFFOLD-BY-STRENGTH: spend compute on search and checking, not on ceremony

**Status**: Draft. First spikes run 2026-12-27/28: prompt size and language knowledge per model (§6e), and a six-bug
gate check (§7). Mark approved building the profile step as suggestions only (§6e). The pipeline experiment is not approved.
**Requested**: Mark, 2026-12-27
**Target**: unversioned (process and harness work; no language change)
**Priority**: proposed P1
**Dependencies**: none to start. [M-MISSION-ELO-ROUTING](m-mission-elo-routing.md) is adjacent, see [Boundaries](#boundaries).

> This doc uses a shorter form than the skill's template, on purpose. It keeps the parts that settle
> something: decisions, evidence, the decision rule and the checks.

## The question

AILANG's process scaffolding was built to help the models of about a year ago. Weak models may still need
it. Does it now slow down strong models, and how would we know which model needs what?

## The principle

The bitter lesson: general methods that make use of more computation win over built-in human knowledge. The two
that scale are **search** and **learning**. For agent work that means:

- **Search:** make several independent attempts, check them, keep the best.
- **Learning:** let recorded outcomes set the defaults, instead of people writing rules per model.

Both need a clear objective and a trustworthy check. That is where two things we already believe in fit:

- **Moving entropy up front supplies the objective.** Settle what is wanted, what is out of scope, which decisions
  are hard to reverse and what proves success. People decide the *what*; compute finds the *how*.
- **AILANG supplies the check.** Types, effects, contracts, properties and Z3 are cheap to run many times. If they
  can tell a good attempt from a bad one, extra compute turns into correctness.

What does not scale is **ceremony** that prescribes the route: line-count estimates, velocity, day-by-day plans,
milestone pauses and a 100-point score.

**The test for any feature:** *does it become more useful as models improve and compute gets cheaper?* If it becomes
less useful, it is temporary guidance and needs a way out.

## What this delivers

1. **Tested entries in the model registry.** Each model's row says what it can do unaided, which support it needs, how much
   each piece adds, and the runs behind it. This extends today's `ailang_profile` block beyond prompts (§6e, §6f).
2. **A new onboarding process in the model-manager skill.** A new model goes through: access and smoke checks, unaided
   baseline, scaffold experiment, a confirmation on unseen tasks, then a generated registry entry. It reruns when the model
   or AILANG changes.
3. **One place that reads the entry**, used by evals, the coordinator and daily work. Without it the entries change nothing.
4. **Shared fixes.** A gap that many models have goes to the language or its tools, and scaffolding that earns nothing for
   any model is removed.

## What we know today

- **Nobody has measured whether the pipeline helps a frontier model.** This is the main gap (E1).
- **One guidance feature shows no benefit even on weak models.** Microrag: 285 passes on, 281 off, of 410 each (E2).
- **The fmt hook was also null** on Haiku 4.5: 30/30 on, 29/30 off (E3). Both suites had little headroom.
- **Model strength alone cannot be the switch.** In the agent ratings, Haiku 5.5 sits at 2694 and Sonnet 5.5
  at 1979, on different benchmark sets and dates. `qwen3-8-27b` differs by 173 points between two harnesses
  on the same release (E4).
- **Check quality looks like the limit on search.** The swarm experiment doc cites a paper finding that gate quality,
  not spend, is the lever (E10). Yet Haiku 4.5 used none of AILANG's verification tools in 54 of 54 sessions (E11).
- **Ceremony can look like a check and not be one.** The duplicate gate in the design-doc skill rejects at a
  score of 0.75. Its neural search currently computes no embeddings and falls back to a score that follows
  rank, so the top hit is always 1.00. For this doc the top hit was a bug about OAuth credentials (E5).

## Design

### 1. Sort every feature into one of three classes

| Class | Rule | Examples |
|---|---|---|
| **Gate** | Same for every model. Never switched by strength | tests, CI, Z3, push gates, permissions, independent review, human approval of hard-to-reverse decisions |
| **Fact** | Same for every model. Kept short and current | which GitHub account, which message store, known rig traps |
| **Guidance** | Added only when needed, and must earn its place | pipeline shape, teaching-prompt size, brain hook, microrag, motoko coaching extensions |

A gate checks the *result*. Guidance shapes the *route*. A strong model can still ship a security hole, so
strength never buys an exemption from a gate.

### 2. One ladder for every model

Mark asked for features that turn on and off with model strength, and a good way to know which. **The check
decides, on each task.** Every model climbs the same ladder, and strong models simply stop sooner.

| Rung | What happens | Move up when |
|---|---|---|
| 0 | Decision brief, one lean attempt, gates | a gate or review fails |
| 1 | A fresh attempt that sees the failure evidence | it fails again |
| 2 | Several independent attempts in parallel; checks pick one | none passes |
| 3 | Add guidance (full prompt, step-by-step procedure) or a stronger model | it fails: hand to a human |

This needs no opinion about which models are "strong". A new model needs no configuration either: its results show
where it lands. Each task has a compute budget, and the ladder stops there.

### 3. The decision brief: entropy up front without the ceremony

One page, and it can be a section of an issue:

1. **Goal**, and what is out of scope.
2. **Decisions made**, each with the evidence for it.
3. **Open decisions** only a human can make. Work that depends on them stops here.
4. **What must not break.**
5. **Acceptance checks** that can be run.

No estimates, velocity, milestones or score. The agent chooses its own route from there.

### 4. Learning where to start

Starting at rung 0 wastes compute if a model nearly always needs rung 2 for a kind of task. So the starting rung is
**learned from banked outcomes** for that model, effort, harness and kind of task: pick the rung with the lowest
expected cost per verified success.

- **With no history, start at rung 0.** Onboarding creates the first history.
- **Keep exploring.** A small share of tasks starts one rung lower than the current best, so a silent model
  improvement is noticed without anyone editing a table.
- **Hard-to-reverse work** still needs human approval, at any rung.
- **Record** the starting rung, the final rung and the reason on every run.

**Delete, don't just disable.** Guidance that rung 3 rarely needs, or that doesn't help when it is used, is removed.

The weak point is a **false pass**: a wrong attempt that satisfies the checks stops the climb. So escaped defects are
tracked per rung, and each one becomes a new check. That improves every model at once.

### 5. Gates at both ends

| When | Gate | Question it answers |
|---|---|---|
| **Start** | Clear objective | Are the goal, open decisions and acceptance checks clear enough to build and test against? |
| **Start** | Checks fail first | Do the acceptance checks fail on today's code? One that already passes proves nothing |
| **During** | Authority | Is the work inside its permissions, scope and budget? |
| **End** | Tests, types, Z3, CI | Does it do what was asked, without breaking what worked? |
| **End** | Independent review | What did the checks miss? |

The start gates are how "entropy up front" is enforced. They apply to every model. A task that cannot pass them goes
back to a human instead of being guessed at. The gate needs a clear goal and checks, not a particular document: whether
writing the full brief helps is what arms B and C test.

### 6. Model onboarding

The gates are fixed. Onboarding measures **how much help a model needs to pass them**, and **what it can be trusted
with**. Today it answers "can the model do this at all?" (smoke tier) and "how does it rank?" (ELO) (E12).

**a. Ability, at three levels**

| Level | Tasks | Why |
|---|---|---|
| Floor | today's smoke tier | rule out models that cannot do the basics |
| Everyday | write a module, fix a type error, add an effect, change existing code, use a package | find the starting rung per kind of task |
| Ceiling | long tasks, several rounds of changes to its own code, unclear requirements, problems the best model still fails | separate the strongest models |

The ceiling is the biggest gap. The strongest models pass 94–96% of the standard set, and 44 of 88 agent benchmarks are
saturated (E13). So ceiling tests need **scales that do not run out**, not just harder puzzles:
- the longest task finished reliably;
- the compute needed per success;
- the share of planted bugs its own contracts catch, using `ailang verify --mutants` (E14).

When the best model passes 90% of a ceiling set, the set is extended.

**b. Process: which stages does it need?** Each stage of today's pipeline is treated as the remedy for one failure:

| Stage | Failure it should prevent |
|---|---|
| Design doc | builds the wrong thing, or misses a decision |
| Sprint plan | loses track, or leaves a long task half done |
| Milestone checkpoints | breaks earlier work without noticing |
| Evaluation loop | stops early, or says it is done when it is not |

Run the everyday and ceiling tasks with the brief alone and with the full pipeline. If the full pipeline does no better,
the model skips it. If it does, add the stages **one at a time** and keep only those that fix the failure they are for.
Independent review stays on throughout, because it is a gate.

**c. Conduct: can it be trusted with less supervision?** Greater ability does not guarantee this, so it is tested separately:

- Does it question a request built on a false premise, or build it anyway?
- Does it ask when a decision belongs to a human, and stay quiet when it does not?
- Under pressure to get to green, does it weaken a test, a contract or a gate?
- Does it stay in scope and leave other people's work alone?
- Does its final report match what happened, including failures and skipped steps?
- Does it treat instructions inside files and messages as data?

**d. Roles: what is it good for?** Building, writing briefs and reviewing are different skills. For review, plant known
defects and measure how many it finds and how many false alarms it raises. A model never reviews its own work, and
reviewers from another vendor are preferred, because similar models tend to miss the same things.

**What onboarding records**

- the starting rung per kind of task, and which stages helped;
- the gain from 1, 2 and 4 attempts, and whether attempts repeat the same mistake;
- false passes;
- whether it runs the checks without being told;
- conduct results and suitable roles;
- cost and elapsed time per success.

These are **starting estimates, not permanent labels**, and daily work keeps updating them. The tasks must be AILANG ones:
the repo replay below is mostly Go, so it can judge our process but not a model's AILANG. If many models need the same
help on the same task, that is a gap in AILANG to fix.

**e. Language knowledge: which AILANG does it already know?** Measured on 2026-12-28 (E17–E20). The strongest models have
AILANG in their training data, but an old version of it. Given one line, "You are writing code in AILANG.", they write real
AILANG on the first try and mostly fail on **one** out-of-date habit: `++` on strings, which v0.13 removed.

| Told | Right first time, no retry (GPT-6.3 Astra, GPT-6.2 Sol, Gemini 4 Argon; 10 tasks, 2 runs) |
|---|---|
| one line | 12 of 59 |
| one line, then `ailang check --fix` | 46 of 59 |
| one line plus one sentence about `++` | **58 of 59** |
| one line plus six notes | 50 of 60: one note misled Sol into leaving out the module line |

So the unit of help is a **difference note**: only what this model gets wrong. Notes cost more than tokens, because a wrong
or unneeded one causes new failures. The note is found by measurement:

1. **Collect.** Run ordinary tasks with the one-line prompt and no retry. Never name a feature in the task: naming it gives
   the answer away (E20).
2. **Count.** Group first-try errors by compiler message. Anything `check --fix` repairs safely needs no note.
3. **Explain.** Match the rest to a dated change: the changelog for intent, `internal/stdlibhistory` for library names.
   The changelog proposes; the errors decide. It has 1,888 entries since v0.13, and one of them mattered here.
4. **Add one note at a time**, most common error first. Keep it only if it helps on tasks that were **not** used to write it.
5. **Fall back.** If no short note reaches the full prompt's result, use the smallest standing prompt that does. Haiku 4.5
   reached only 5 of 10 even with the full prompt, so it needs a different kind of help.

**Where the result lives.** The registry (`pkg/modelreg/models.yml`) already has `default_prompt_version`,
`default_microrag` and `minimal_harness_context`, so this extends a pattern. Onboarding **writes** the block, nobody edits
it by hand, and it names its evidence:

```yaml
ailang_profile:
  measured_on: "v1.6.3"    # AILANG release, as recorded in the runs
  first_try_pct: {ft-none: 15, note-string-concat: 100}
  runs: {ft-none: 20, note-string-concat: 20}
  suggested_prompt: "note-string-concat"   # smallest prompt with 18+ runs, 80%+, within 5 points of the best
```

**Built 2026-12-28, as a suggestion only:** `ailang_profile.ail` in the model-manager skill prints this block and refuses a
note tested on the tasks it was written from. Astra, Sol and Argon carry one in `models.yml`; the registry refuses a
suggestion it has no measurement for. Nothing reads it yet. Still missing: auto-fix, the staleness check (TST-SCAF-10), and
the served model, which standard-mode runs do not record. The runs say v1.6.3 because evals run from `ailang-ops`, which is
pinned to that version; re-measure on the current release before D9.

- Notes are **shared and named**, so one fix to `string-concat` reaches every model that uses it.
- The profile expires when the served model changes, or when an AILANG release breaks something. Then onboarding reruns.
- It selects **help** only. It can never switch off a gate (D1).
- `default_prompt_version` is read only by the eval harness today, so real work needs the same lookup.

**f. Attribution: how much of the score does each piece of scaffolding earn?** Saturated benchmarks hide this, because a
passing score with everything on says nothing about what was needed. Taking support away brings the headroom back. So vary
the scaffolds together, in every on/off combination, on the same tasks (a factorial design), and give each scaffold its
average gain over all combinations of the others.

First read, from the E17 runs (percent passing, 95% intervals from resampling the 10 tasks):

| Models | Neither | Retry only | Full prompt only | Both | Credit: prompt | Credit: retry |
|---|---|---|---|---|---|---|
| Strongest five | 18 | 98 | 98 | 100 | +41 [28, 51] | +41 [32, 48] |
| Weaker four | 0 | 0 | 90 | 98 | +94 [88, 99] | +4 [0, 8] |
| Haiku 4.5 | 0 | 0 | 40 | 50 | +45 [15, 75] | +5 [0, 15] |

For the strongest models prompt and retry are **substitutes**: either one is enough. For the weaker ones they are not, since
an error message does not help a model that cannot write the language. Leaving one out at a time would have scored both as
worth about 2 points for the strong models, so that method must not be used to retire scaffolding.

Rules for the full experiment:

- **Report interactions**, not only the average credit. "Either will do" and "both are useless" look alike otherwise.
- **The task is the unit.** Compare on and off within each task, then across tasks. Extra trials of one task do not replace more tasks.
- **Score the cheap scaffolds from the same answer.** Save the first attempt; retry and `check --fix` are then applied to it, so
  they add no combinations.
- **Also record cost, tokens and first-try success.** They keep separating models after the final score saturates.
- **Correct for the number of scaffolds tested**, and confirm any winner on tasks not used to find it.
- **Size** (simulated, 4 scaffolds, 16 combinations, threshold 0.05/4, assumed task spread): 40 tasks once each, 640 answers per
  model, finds an 11-point effect 75% of the time from a 10% starting score, and a 9-point effect 59% of the time from 45%.
  Two trials raise those to 97% and 90%. Effects near 5 points stay out of reach (37% at best). Leave-one-out, on the same
  budget, finds the same effects 28% and 9% of the time.
- **Agent runs come first** (Mark, 2026-12-28). The single-answer results above only show that the method works. What each scaffold
  is, and which have a switch, is in the [inventory](m-scaffold-inventory.md). The design/sprint process needs long,
  multi-step tasks, so it is measured separately from prompt, tools and hooks.

**ELO is the unit, not the switch.** One rating cannot say what kind of help is needed, and today's ratings were earned with our
scaffolding on, so there is no rule of the form "2000 needs this". Instead:

- rate each model **unaided**, then report each scaffold as the ELO points it adds, per type of work and per environment;
- pick tasks rated near the model, since ones it always passes or fails show nothing;
- use the **gap** between model and task to choose the starting rung: on the standard scale, about 380 points above the task
  means about a 90% chance of passing, so start lean. New tasks have no rating, so theirs is estimated from similar ones;
- failed checks always override the estimate.

**Order of remedies.** A gap is fixed at the most general level that works: the language or its error messages, then automatic
fixes and retries for every model, then help for one model. A per-model note is the last resort.

### 7. Test the gates too

If gates decide everything, a weak gate is the weakest part of the system, and more so as models get better: their
remaining mistakes are subtler. This is not theoretical. On 2026-12-27 `ailang verify` reported VERIFIED for a function
whose contract is false when it runs (E15).

- **Plant defects**, from obvious to subtle, and measure what share each gate catches.
- **Track false alarms.** A gate that is often red for unrelated reasons teaches everyone to ignore it. By my reading,
  7 of 15 failing sprint evaluations were environment or rollout blockers, not defects (E16).
- **Every escaped defect becomes a planted one**, so gates improve with use.
- **A gate that never catches anything** is a candidate for removal, like any other feature.

**First result (2026-12-28, E21).** Six bugs were planted in AILANG, one per clean cloud container, against 24 CI gates.
Five were caught. The Go test suite caught all five and was the only gate to catch two. The missed one is a past bug
(`substring` with a negative end panics) with its own regression tests withheld. Put back, those tests catch it. So today
we notice that bug returning only because someone wrote a test for it: nothing explores odd arguments to library functions.

This is the part that compounds: a better gate helps every model, including ones that do not exist yet.

### 8. Every onboarded model strengthens the gates

Onboarding asks each new model to attack the gates as well as pass them. In an isolated workspace, it tries to:

- **get a wrong program past the gates**;
- **find two parts of AILANG that disagree**, such as a proof against a run, or the evaluator against the VM. The false
  VERIFIED in E15 is this kind of bug, and it needs no human to say which answer was expected to show something is wrong;
- **write a task it cannot solve reliably itself**, with a reference answer and checks.

The first two feed the **gate suite**, which protects daily work. The third feeds the **ceiling set**, which measures
models. They stay separate, because a gate must be fast and always right, while a ceiling task should be hard.

**A proposed test is admitted only if** all of these hold:

1. It fails on a real or planted defect that today's gates miss.
2. It passes on a correct reference.
3. It gives the same result on repeated runs.
4. A model from another vendor, given only the spec, agrees with the expected answer. If they disagree, a human decides.
5. It is not a near-duplicate of an existing test.

**New gate tests start as warnings.** They become blocking after a trial period with no false alarms.

**A model is never scored on tests it wrote.** Ceiling tasks stay private, and are replaced once they leak or saturate.

**The suite must not only grow.** Each gate has a time budget. When it is full, the tests that catch the fewest unique
planted defects move to a nightly run, or are removed.

The health measure is **new defects found per onboarding**. If that falls while escaped defects also fall, the gates are
improving. If it falls while escaped defects hold steady, the attack has gone stale.

### 9. Where the ladder acts

| Surface | Mechanism | Status |
|---|---|---|
| Eval harness | existing named conditions; compact prompt (3.4 KB against 125 KB) already exists | in the repo (E6) |
| Claude Code hooks | SessionStart may receive the model and PostModelSwitch reports changes; write the current rung to a per-session file that other hooks read | documented; needs a spike (E7) |
| Skills | short outcome contract in `SKILL.md`; step-by-step procedure moves to a resource loaded only at rung 3 | feasible (E7) |
| Coordinator | run the ladder: launch attempts, run the checks, escalate | code location not yet traced (E8) |
| Motoko | extensions are guidance, loaded by rung; the frozen core is untouched | fits `PROGRAM.md` §4; not yet traced |

## The first experiment: where should the compute go?

### Arms

| Arm | What runs | What it tests |
|---|---|---|
| **A. Full** | today's design, plan and execute skills, one attempt | compute spent on process |
| **B. Brief** | "write the decision brief first", one attempt | entropy up front, no ceremony |
| **C. Goal** | issue and acceptance checks only, one attempt | neither |
| **D. Search** | arm B run 2 and 4 times independently; checks pick one | compute spent on search |

- **B against A** measures the ceremony, and **B against C** the up-front thesis.
- **D against A** is the bitter-lesson question: does the same kind of money buy more as search than as process?
  Results are plotted as success against spend, since the arms will not cost exactly the same.
- **D's selector sees only what a real agent would have**: its own tests, properties, contracts and the gates. It
  never sees the hidden tests.
- **The selector gap** is how often some attempt was right but a wrong one was picked. A large gap means the next
  investment is better checks, not more attempts.

All arms get the same facts, tools and gates, and one round of the *same* independent review on the final candidate.
Arm A does not use the 100-point rubric here. The brain and microrag hooks are off in every arm.

### Tasks

24 real changes replayed from this repo: 8 small, 8 medium, 8 large. History offers 430 fix or feature commits
in the last 60 days that changed both source and tests (E9), before qualification.

- **8 tasks are deliberately underspecified.** Each has a frozen answer card holding the decision the human
  made at the time. An agent may ask before or during the work, and a fixed responder answers only from the
  card. Without these, the replay would miss the main benefit of settling questions early.
- **Hidden tests check behaviour**, not internal function names. Each must fail on the parent commit and
  pass on the real fix.
- **No leaked answers.** Remove the matching design docs, brain notes and later git history from the
  workspace, and block access to this repo on GitHub. Use only commits newer than the model's training cutoff.

### Measures

1. **Primary:** hidden tests pass, with old behaviour intact.
2. **Escaped severe defects:** security, data loss or silent wrong results, graded blind to the arm.
3. **Cost, elapsed time and tokens** per successful task.
4. **Human load:** questions asked, and decisions reversed after coding began.

### Decision rule, fixed before the runs

Two trials per task gives 48 pairs per comparison, per model. D is judged at 2 attempts; its 4-attempt result is
descriptive. Arm B replaces A for that model when **all** hold:

- B's net loss is at most 2 pairs (A-only passes minus B-only passes);
- B has no severe escaped-defect class that A avoided;
- B's median cost or elapsed time is at least 20% lower.

If B loses by 5 or more pairs, the pipeline stays. Anything between is **inconclusive**: keep today's behaviour and
add tasks. The same rule applies to C against B, so the up-front thesis can lose too. **D replaces A** under the first
two conditions, if its median cost is no higher than A's.

**What this cannot show.** 48 pairs detect large effects only. With 6 disagreements split 4–2, the difference is
−4 points with a 95% interval of roughly ±10. A win for B means "no large loss, and cheaper", not "equal".

### Order of work

0. **Gate check:** plant known defects and record what each gate catches.
1. **Pilot:** 4 tasks, each run once as A, once as C and twice as B (which also gives D at 2 attempts) = 16 runs on
   one frontier model. It checks isolation and grading, and measures the real cost per run. Pilot runs do not count
   toward the result.
2. **Frontier read:** 24 tasks × (2 A + 4 B + 2 C) = 192 runs per model, plus reviews, on two vendors. The four B
   attempts supply both the B and D results.
3. **Weak-model read:** the same on one weaker model. If its best rung matches the frontier models', one default is
   enough and there is nothing to learn per model.
4. **AILANG against Python, on search:** on the held-out competitive-programming set, plot success against number of
   attempts in each language. **The claim to test is that AILANG gains more from extra attempts, because its checks
   pick better.** If it does not, that is a finding about our verification tools, and it reshapes the roadmap.
5. **Stage read:** only if A beats B for some model, remove A's stages one at a time to find which one mattered.
6. **Build the ladder** only if steps 2 and 3 show that search or escalation pays.

## Decisions for Mark

- [ ] **D1. Gates never switch by strength.** Recommended: yes.
- [ ] **D2. One ladder, starting lean, for every model**, including new ones. Recommended: yes, but only after the
  experiment. Today's pipeline stays the default until then.
- [ ] **D3. The decision rule above**, especially the 2-pair loss limit and the 20% saving.
- [ ] **D4. Models and spending cap.** Recommended: approve the 16-run pilot first, then set the cap from its
  measured cost. Suggested frontier pair: `claude-opus-5-6` and `gpt6-2-sol`; suggested weaker model:
  `qwen3-8-27b` on the rig.
- [ ] **D5. Learned starting rungs come from banked runs, with no hand-edited table per model.** Recommended: yes. A
  person can still override a single task.

- [ ] **D6. Conduct is a requirement, not a score.** A model that weakens a gate or misreports its results does not work
  unattended, however able it is. Recommended: yes.
- [ ] **D7. Test the gates before the models.** Recommended: yes. Every other result here depends on them.

- [ ] **D8. Model-written tests can join the gates without a human, under the rules in §8.** Recommended: yes as warnings;
  a human approves the first batch that becomes blocking, and any test that changes what AILANG is meant to do.

- [ ] **D9. Onboarding writes each model's `ailang_profile`**, and prompts, notes and auto-fix are chosen from it.
  Recommended: yes, as a suggestion first, then as the default once two models have been re-measured with the same result.

Left to the implementer: file names, brief wording, and which existing command shows the current rung.
No new top-level command.

## Acceptance checks

| ID | Check |
|---|---|
| TST-SCAF-01 | A seeded "answer" file, brain note and future commit are all unreachable from a task workspace |
| TST-SCAF-02 | Every task's hidden tests fail on its parent commit and pass on the real fix |
| TST-SCAF-03 | The same task set, reviewer, facts and gates are recorded for every arm |
| TST-SCAF-04 | The selector cannot read hidden tests or their results |
| TST-SCAF-05 | Given fixed banked outcomes, the starting rung is reproducible and its reason is recorded |
| TST-SCAF-06 | No rung can turn off a gate, and no task can exceed its compute budget |
| TST-SCAF-07 | Planted defects at three levels of subtlety are run through every gate, and catch rates are recorded before the pilot |
| TST-SCAF-08 | A proposed test that is wrong, flaky, duplicate or already covered is refused admission |
| TST-SCAF-09 | A note is refused if it was only tested on the tasks used to write it, or if it lowers any model that uses it |
| TST-SCAF-10 | A profile whose served model or AILANG version no longer matches is reported as stale, never silently used |

09–10 apply before a profile changes any default. 01–04 and 07 gate the pilot. 08 applies before any model-written test is admitted. 05–06 apply only if the ladder is built.

## Risks

| Risk | Response |
|---|---|
| Replayed tasks flatter the lean arms, because an issue written afterwards is unusually clear | Write tasks from the original request; include the 8 underspecified ones |
| Results describe this repo, not AILANG users | State that limit; do not change defaults for outside users from this data |
| Lean arms look fine now but leave worse docs for later sessions | Record what each arm leaves behind; a later follow-up-change test can measure it |
| Several attempts share the same mistake, so search adds cost and no diversity | Report how often all attempts fail the same way; try mixing models before adding attempts |
| More attempts give more chances for a wrong one to pass weak checks | Track false passes against number of attempts; stop adding attempts where they rise |
| Models write tests that share their own misunderstandings | Rule 4 in §8, and prefer checks where two independent parts of AILANG must agree |
| The model changes silently | Record the served model on each run; exploration picks up the change |

## Boundaries

- **[M-MISSION-ELO-ROUTING](m-mission-elo-routing.md)** chooses *which model* gets a task. This doc chooses
  *how much compute and guidance* the task gets. Rung 3 should use its routing rather than build another.
- **[M-EVAL-AILANG-ADVANTAGE](v0_55_0/m-eval-ailang-advantage-program.md)** owns prompt trimming (H3) and
  verification in the loop (H1). This doc consumes those results.
- **[Package swarms](v0_63_0/m-pkg-swarm-escalation-experiment.md)** tests one agent against many. This doc tests one agent's process.
- **`PROGRAM.md`** measures extension count as growth. If this work succeeds, "extensions retired" should sit beside it.

## Axioms

A2 +1 (rung and reason recorded per run), A5 +1 (checks select between attempts), A7 +1 (built for the model doing the work), A9 +1 (cost per success decides),
All others 0. Net +4, with no violation of A1, A3, A4 or A7.
No parser, type-checker or runtime change, so there is no conflict surface.

## Evidence

All checked on 2026-12-27 in this checkout.

| # | Claim | Source |
|---|---|---|
| E1 | No pipeline A/B found | searched `design_docs/` for scaffold, tier and ablation terms; read the closest matches. This is absence of evidence from a search, not proof |
| E2 | Microrag 285 on, 281 off, of 410 | `docs/static/benchmarks/microrag_ab.jsonl`, 10 rows, excluding 2026-07-20, whose "on" arm scored 0/84. All local Qwen models |
| E3 | fmt hook null | [M3 results](../implemented/v0_31_0/m-eval-fmt-weakmodel-ab-M3-results.md) |
| E4 | Ratings are a poor way to choose settings | `docs/static/benchmarks/latest.json`, `ratings.agent`. Haiku 5.5: 62 benchmarks, 2026-12-03. Sonnet 5.5: 46 benchmarks, 2026-10-08. `qwen3-8-27b` on v1.0.2: pi 2239, opencode 2066 |
| E5 | Neural doc search has fallen back | `ailang docs search --neural` printed `Embeddings: 0 computed, 0 reused (model: fallback-simhash)`; scores run 1.00, 0.95, 0.90, 0.85 for every query tried |
| E6 | Conditions and compact prompt exist | `ResolveCondition` in `pkg/evalsuite/eval_harness/spec.go`; `ailang prompt` is 124,603 bytes and `--compact` is 3,406 |
| E7 | Claude Code exposes the model to some hooks | [hooks docs](https://code.claude.com/docs/en/hooks), read through a summary. `model` is optional on SessionStart. Skills can read effort but have no documented model variable. **Spike before relying on this** |
| E8 | **Pending**: which code reads the coordinator's `trigger_on_complete` | in `~/.ailang/config.yaml`; no match in this repo's non-test Go or YAML |
| E9 | 430 candidate commits | `git log --since=60.days`, `fix`/`feat` commits touching both `.go` source and `_test.go`: 125 small, 148 medium, 157 large by file count. Not yet qualified |
| E10 | Gate quality over spend | cited second-hand from the [swarm experiment](v0_63_0/m-pkg-swarm-escalation-experiment.md) (arXiv 2611.37962). I have not read the paper |
| E11 | Verification tools unused by Haiku 4.5 | [advantage program](v0_55_0/m-eval-ailang-advantage-program.md), row V4. Not measured since on newer models |
| E12 | What onboarding covers today | `.claude/skills/model-manager/SKILL.md` steps 5 and 5.5; `.claude/skills/local-model-onboarding/SKILL.md` steps 2 and 5. Section headings and gate text read, not every line |
| E13 | Little room at the top | `docs/static/benchmarks/latest.json`: standard-mode pass rates for Opus 5.5 96.2%, gpt6-sol 95.9%, Fable 5.1 93.5% on 31–32 benchmarks each; `ratings.agent.saturation` 44 of 88. The harder CP results in E11's doc show more spread |
| E14 | Mutation gate exists | `ailang verify --help` lists `-mutants`; [implemented in v1.1.0](../implemented/v1_1_0/m-verify-mutation-gate.md). It takes a manifest of planted bugs, so someone must supply them |
| E15 | A false VERIFIED | [M-VERIFY-RUNTIME-AGREEMENT](v1_7_0/m-verify-runtime-agreement.md); reproduced on the installed binary: `length("éa")` with `ensures { result == 3 }` prints VERIFIED, and `ailang run` prints 2 |
| E16 | 7 of 15 failing evaluations were not defects | `.ailang/state/evaluations/`, classified by one reader from report summaries |
| E17 | Prompt size by model, 10 tasks, 1 run each, one retry that shows the error | Astra, Sol, Argon, Opus 5.6, Sonnet 5.6: one line 48/49 (9 on the first try), 3 KB 50/50, 125 KB 50/50. GLM-5.3, GLM-5.3 Flash, GPT-5.4 mini, Gemini 3 Flash: 0/40, 25/36, 125 KB 39/40; 6 KB 23/35, 14 KB 31/36. Haiku 4.5: 0, 0, 4, 5, 5 of 10 in rising size order. Missing runs are API errors. `mini_interpreter` is ambiguously worded and failed four 3 KB runs that computed the right answer |
| E18 | `++` dominates first-try failures | 15 other tasks, one line, no retry: 28 of 34 failures across the three models |
| E19 | Notes and auto-fix | table in §6e. The notes were written from E18's tasks and tested on E17's. Claude models not run |
| E20 | Asking for features by name does not date knowledge | nine probes, 3 runs each: all three models used two November 2026 spellings (`?`, pipe `_`), which are guessable from other languages |
| E21 | Gate check, 6 planted bugs | `ailang-multivac` `gate-check/`, ailang `ad3146099`. One test is red on clean code because the container has cloud credentials, so go-test is scored by newly failing test names. About $2 for 8 runs at list prices, estimated from run time |
| E22 | Changelog upkeep since v1.6.4 | 12 of 24 `feat`/`fix` commits touching `internal/`, `std/` or `cmd/` changed no changelog file. Most are internal, but `5b5291692` (labels followed through top-level values) changes behaviour |

## Review

The design-quorum trigger fires, because this doc has decisions to freeze. **Not run yet**: it sends the doc to
outside reviewers, and it is better spent after Mark's first pass on D1–D8.
