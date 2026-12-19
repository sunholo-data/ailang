# PLE-Bench 5-vs-5 A/B (deepseek-v4.1-flash, bf9a2f4): three AILANG-side gaps — superlinear `check` latency, missing numerical stdlib, no hybrid Python-compute/AILANG-verify workflow

- **Date**: 2026-12-19
- **Class**: bug (gap 1) + feature (gaps 2, 3) — one report, three itemized gaps
- **Recommend**: design-doc
- **Searched**: `latency|timeout|slow` over design_docs/ (only coordinator/package-timeout rows, unrelated); `interpolation|NPV|linear algebra|numerical` (nothing); `std/math` (found `examples-stdlib-gaps-batch.md`, item 2 = int max/min — since landed as `minInt`/`maxInt`/`clampInt` in `std/math.ail`); `verify|Z3` (found `v1_1_0/m-verify-result-cache-proof-replay.md`, `v1_1_0/m-ple-agent-advantage.md`, `v0_61_0/m-verify-soundness-coverage-program.md`, backlog row "proof/refutation asymmetry"); `cache` (found `compile-cache-path-dep-invalidation.md` and prior art `implemented/v0_11_2/m-incremental-typecheck.md`); `internal/types/typecheck_budget.go` (M-WASM-TYPECHECK-LIMITS). No existing doc rules on any of the three gaps.
- **Estimate**: omitted (design-doc)

## Why

The A/B (AILANG 2/5 delivered, mean 0.0611 vs Python 5/5, mean 0.2291 at equal cost) attributes
the loss to three mechanisms. I re-verified the load-bearing one first-party on HEAD
(`d12bfa3`, v1.0.1, linux/amd64) before classifying.

### Gap 1 — `ailang check` latency scales superlinearly in module size (bug → design-doc, rubric rows 3+5)

**First-party measurement** (synthetic float/record-heavy module, same shape as the eval's
hand-rolled engineering math; timing `ailang check` end to end):

| lines | check time | ×/2× lines |
|---|---|---|
| 1,144 | 1.20 s | — |
| 2,284 | 2.44 s | 2.04 |
| 4,564 | 7.13 s | 2.92 |
| 9,124 | 25.7 s | 3.60 |

Per-doubling exponent 1.03 → 1.55 → 1.85 and rising — asymptotically ≈O(n²). `check
-debug-compile` on the 9,124-line module reports only **340 ms** in its measured "Compile"
phase of a **25.7 s** wall clock, so the cost lives in the type/effect checking phases that
`-debug-compile` does not time. This is exactly the eval's signature: in run `eeb0ec`
(frame-extension-method) edit_check grew 731 ms (step 80) → 1,430 → 2,023 → 5,141 →
10,237–10,569 ms as the module accreted through ~200 edit iterations, then crossed the
harness's fixed 10 s check deadline — after which every subsequent edit reads as a failed
check and the agent traps in a verify-retry loop until spend cap.

Design-doc, not direct-fix, because there is more than one acceptable remedy (row 3) and they
compose non-trivially: (a) algorithmic fix in the unification/substitution path (localize the
quadratic component first — nothing yet profiles *which* phase of type/effect checking
dominates); (b) incremental/module-level check caching, extending the `m-incremental-typecheck`
contract (v0_11_2) that today only covers compiled units; (c) expose the deterministic
step-count budget that `internal/types/typecheck_budget.go` already computes (currently
WASM-armed only, explicitly "not a gate yet") so an agent harness gets a machine-independent
headroom signal instead of a wall-clock cliff; and separately (d) the harness-side policy
question — a fixed 10 s `edit_check` deadline in World (motoko repo, not this one) converts a
performance cliff into a correctness trap, and whether the deadline, the retry semantics, or a
"check timed out ≠ check failed" structured reason is the right contract belongs in the doc too.

### Gap 2 — numerical/engineering stdlib gap (feature → design-doc, rubric rows 3+4)

Confirmed against `std/`: `std/math.ail` has scalar transcendentals, `absFloat`, `minInt`/
`maxInt`/`clampInt` (the int-max/min gap from `examples-stdlib-gaps-batch.md` item 2 has since
landed), and `std/array.ail` has float **vector** primitives (`dot`, `axpy`, `scale`, `add`,
`sub`, `mul`, `sum`, `argmax`, `scatterAdd`, `accumulate`) — but nothing for interpolation/
bin-table lookup, matrix/array-of-arrays ops, or financial NPV/IRR. The eval confirms the
causal story: tasks needing psychrometric bins and NPV tables (heat-rejection 742805) forced
~330 agent iterations of hand-rolled recursion vs 1 clean Python script, while the discrete/
table task AILANG could express (data-hall-device-takeoff) **beat** Python (0.1739 vs 0.1391,
lower cost). Design decisions a doc must make: pure-AILANG stdlib module vs `_math_*` builtins
(affects SMT-encodability — see `internal/smt/encodable.go` and the backlog's encoding rows);
which module homes (`std/math` vs a new `std/numeric` vs extending `std/array`); and whether
the teaching prompt advertises them (models invent `np.interp`-shaped calls unprompted, per the
earlier max/min report's prompt-teaching observation).

### Gap 3 — hybrid "Python computes, AILANG verifies" workflow (feature → design-doc, rubric row 3)

The proposal — Python/scientific-stack produces design numbers; a small (~30-line) AILANG
module Z3-verifies code-compliance invariants over them — is a workflow contract decision, not
a core change. Adjacent docs exist and must be reconciled, none rules on it:
`v1_1_0/m-verify-result-cache-proof-replay.md` (per-function verify cache; its caller #1 is
exactly this eval agent loop), `v1_1_0/m-ple-agent-advantage.md` (harness-side Z3 verification
as the competitive lever, quorum-approved and handed to Mark), and backlog row 1 (the
proof/refutation asymmetry any heavier reliance on `ailang verify` would amplify). Open
questions: who authors the contracts, how computed floats enter the verified module (literals?
FS/JSON effect?), determinism/float-equality semantics at the boundary, and how the workflow
is taught in the eval prompt.

## Routing note

Gap 1 is the highest-leverage (it also amplifies gap 3's verify loop); if sequenced, profile
type/effect checking on the 4,564-line fixture above before choosing between (a) and (b).
Gap 3 is a good candidate to fold into the `m-ple-agent-advantage` review rather than a
standalone doc.
