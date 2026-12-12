# Sprint Plan — Tessera gate methodology


- **Sprint ID** — M-EVAL-EXTERNAL-BENCHMARK-TESSERA
- **Status** — Proposed for review
- **Estimate** — 0.5 day, approximately 15 documentation lines, low implementation risk
- **Design** — [Approved Tessera assessment](m-eval-external-benchmark-tessera.md)

## Scope and current state

The assessment phase is complete. Its recommendation holds Tessera adoption and retains HumanEval-164 as the external anchor candidate. This sprint proposes one edit to [Frontier Benchmark Discrimination](m-eval-frontier-discrimination.md), under **Part 1 → Design Guardrails**. The target already specifies public smoke cases and held-out adversarial cases via `hidden_tests_dir`. The open PR snapshot supplied with the handoff contains no competing Tessera or frontier calibration work.

The watch-list remains in the assessment. Reassessment requires at least two of its four triggers: a published 27-run aggregate, a second problem, independent uptake, or upstream support or invitation for non-Python target arms. Upstream arm scoping and any first-party vision-tier benchmark require separate design work. Benchmark authoring and calibration runs belong to the frontier implementation sprint.

The seven-day velocity script saw only commit `714e70ac` in the shallow checkout, so there is insufficient history for a LOC/day baseline or historical completion rate. The estimate uses the approved design's half-day allowance for one local document edit, approval evidence review, and diff review. Time awaiting a ruling is outside the estimate.

## Execution gate

The Tessera assessment's **High-Impact Decisions → Design Freeze** explicitly leaves Mark's approval of the methodology-harvest note open. Approval of the assessment authorizes planning. At the start of execution, check for a recorded approval that names the frontier design-note edit. If approval is absent or Mark declines, leave the target document untouched.

**STOP: commit current work, report `BLOCKED: Mark's approval of the Tessera methodology-harvest note is required`, and end the run.** If the ruling is a decline, report that decline as the reason. When there are no changes, report the gate without an empty commit.

## Day 1 milestones

### M1_CALIBRATION — Document mutant calibration

Allocate the first two hours of the half-day and about 10 documentation lines. After the execution gate clears, add a short subsection beside the existing hidden-test guardrail. Specify 2–3 deliberately incorrect implementations per new frontier benchmark and require the hidden suite to reject each before the benchmark is used for model scoring. Record any surviving mutant as a gate defect to fix before scoring. Include one prose example using a sorted merge that drops an input element, with held-out cases that expose the omission.

Acceptance check: the frontier design states the mutant count, rejection requirement, gate-defect disposition, and worked example. Inspect the document diff. Registry reuse is **none** because the milestone edits an existing design and introduces no package capability.

### M2_BLIND_SCORING — Document the public-suite boundary

Allocate the rest of the half-day and about 5 documentation lines. After M1, connect the calibration subsection to the existing hidden-tests-by-default rule. Record that visible smoke cases provide a lower bound and that held-out cases stay outside the prompt and agent workspace. Cite Tessera as prior art. [Tessera benchmark](https://github.com/scidonia/vericode-benchmark/)

Acceptance check: the note cites Tessera and states the visibility boundary without duplicating the existing fixture-count rules. Verify that only the frontier design changed during execution and run `git diff --check`. Registry reuse is **none** because the milestone documents existing fixture handling and introduces no package capability.

## Validation

Review both acceptance checks against the final diff. This is a Markdown-only sprint, so coverage, runtime tests, runnable example files, and AILANG syntax validation are outside its scope. The sorted-merge example is prose. The future frontier implementation owns executable mutant checks.
