### Changed — Stability promise states that soundness fixes are not breaking changes

`docs/docs/reference/stability.md` gains a **Soundness fixes** section: if `ailang check` accepts a
program the documented rules reject, fixing it may make that program fail to check in any 1.x
release. Such a fix only rejects programs, never changes what an accepted program computes, is
listed under `Fixed — … (soundness)` with its error code and migration, is measured with
`make downstream-check` first, and ships as a warning for one minor where feasible (immediately as
an error when the hole lets a program reach behaviour its types forbid). Ruled 2026-11-10 (`D-66`,
decision 5); wording from `design_docs/planned/v1_0_0/m-v1-nominal-type-identity.md` §10.
