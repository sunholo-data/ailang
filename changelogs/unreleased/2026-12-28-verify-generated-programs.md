### Added — generated programs check that the verifier and the VM agree (2026-12-28)

`TestGeneratedProgramsAgreeWithVM` runs 240 generated programs on the bytecode VM and asks `ailang verify` to
prove each answer. The programs combine `match` guards, shadowed names, records, ADTs, helpers and imports. A
nightly job checks 2000 more with a new seed. It has found no disagreement so far. Design:
[M-VERIFY-RUNTIME-AGREEMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-verify-runtime-agreement.md), milestone M4.
