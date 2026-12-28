# #2905 (Hybrid Python-compute / AILANG Z3-verify) shipped harness-side as `--arm hybrid` — no ailang-core changes; close

- **Date**: 2026-12-23
- **Class**: already-covered
- **Recommend**: duplicate-of design_docs/planned/ailang-core-triage/ple-bench-ab-check-latency-numerical-stdlib-hybrid-verify.md
- **Searched**: `hybrid` and `2905|Z3|ple-harness` over design_docs/ (grep; no issue-numbered doc for #2905 exists — the ruling lives in the PLE-Bench A/B triage, Gap 3); `design_docs/planned/ailang-core-triage/` listing (one prior row covers this report).
- **Estimate**: omitted (duplicate-of; zero core lines)

## Why

This is Gap 3 of `ple-bench-ab-check-latency-numerical-stdlib-hybrid-verify.md` (2026-12-19), which
already ruled it "a workflow contract decision, not a core change" and suggested folding it into the
harness rather than a standalone core doc. That ruling is now confirmed closed out by the reporter:
#2905 is implemented on ple-harness main as `--arm hybrid` — Python compute in `work/design.py` plus
AILANG Z3 verification in `work/verify.ail`, enforced in `verifyGate` (≥1 proved contract +
`main()` check over `work/design.json`) — with AILANG v1.5.0 pinned in `install.sh` and
`ailang.lock`. No `ailang-core` changes were needed; the issue is safe to close.

No new design doc is warranted (the prior triage said as much), and no core code change is
actionable — the feature lives entirely in the ple-harness repo. The only residual thread from the
original report is Gap 1 (`check` superlinear latency), which remains a separate triage item; this
row neither re-opens nor re-estimates it.

## Close-out note

The prior triage's open questions for Gap 3 (contract authorship, float boundary semantics, prompt
teaching) were resolved by the harness implementation rather than a core design doc; if the
`m-ple-agent-advantage` review (v1_1_0) later wants the workflow documented, that is the home for it,
not a new core doc.
