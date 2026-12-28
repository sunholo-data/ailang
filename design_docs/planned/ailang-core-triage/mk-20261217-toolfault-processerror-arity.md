# mk-20261217 exits 1 at startup: TC_ARITY_001 in tool_fault.ail after std/process.ail #2856 arity change

- **Date**: 2026-12-28
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `TC_ARITY_001` across design_docs (the diagnostic itself is long since landed — `m-arity-style-diagnostic`, PR #363, v1-mission.md:2523; NOT the subject here), `tool_fault`, `ProcessError`, `2856`, `mk-20261217`, `FINETUNE-QWEN4` (design doc exists: `design_docs/planned/v1_7_0/m-finetune-qwen4-ondevice-grpo.md`); the ailang-core-triage backlog (125 rows) has no row for this. Closest existing coverage: `design_docs/planned/v1_0_0/m-v1-downstream-compat-gate.md` (Planned) targets exactly this failure class — breaking stdlib changes silently breaking downstream motoko checkouts — and documents that `tools/ci/motoko_smoke.sh`'s local arm is dead (it still defaults `MOTOKO_REPO` to `~/dev/mk-ast`, while the rig runs `mk-20261217`, MOTOKO.md §21), which is why this break shipped unnoticed.
- **Estimate**: omitted (design-doc; the immediate patch is in a foreign worktree)

Mechanism verified against this repo at HEAD: `std/process.ail` exports `Timeout(int, bytes, bytes)` and `OutputLimitExceeded(int, bytes, bytes)` (the #2856 3-arg shape with captured stdout/stderr). The `mk-20261217` motoko worktree's `src/core/tool_fault.ail:238` still constructs/matches the pre-#2856 1-arg `Timeout(ms)` / `OutputLimitExceeded(n)`, so `TC_ARITY_001` fires at type-check and motoko exits 1 before startup (all canary logs since Dec 25 are the 552B failure stub). This blocks the Motoko eval-suite runs and the blocking gates `V13` (Motoko ↔ rollout_env harness parity) and `V12` (Control M0 denominator) of M-FINETUNE-QWEN4-ONDEVICE-GRPO before any optimizer step.

Why design-doc and not direct-fix, even though the report names the line:

1. **Row 3 — more than one acceptable remedy, and they disagree in scope.** (a) Patch `tool_fault.ail` in place to the 3-arg constructors/matches (mechanical, but per MOTOKO.md every `~/dev/mk-*` worktree is a worktree of ONE clone on a pinned branch `sunholo/main-dst-20261217` — patching it unpins the rig); (b) roll the rig forward to a worktree that already matches #2856 (the documented §-numbered roll procedure, with a rollback slot); (c) add a stdlib compat/deprecation shim for the old arities; (d) revive `motoko_smoke.sh` against the current rig path so this class is caught at release time rather than by canary logs three days later. Choosing between (a) and (b) alone is a decision someone could reasonably disagree with — (a) is faster, (b) is the doctrine-correct move.
2. **Row 4 — public surface.** #2856 changed a stdlib ADT constructor arity; the downstream-compat gate doc exists precisely because such changes need a measured blast radius (`make downstream-check`), which is still Planned and would have caught this before it blocked V13/V12.
3. **Row 5 — foreign file.** The immediate fix lives outside this repo (`mk-20261217/src/core/tool_fault.ail`), violating DIRECT_FIX_MAX_FILES for an in-repo direct fix.

**Next:** route to `design-doc-creator` with the four remedies above as the Conflict Surface; the doc should also decide whether the compat-gate sprint is pulled forward, since this is the second measured instance of its failure class (the first: #2184's 106 downstream breaks, hand-measured).
