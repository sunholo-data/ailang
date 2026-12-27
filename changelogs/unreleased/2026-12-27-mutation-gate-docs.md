### Fixed — the contracts guide matches what `ailang verify` does (2026-12-27)

The guide now documents `ailang verify --mutants`, which shipped in v1.1.0 without a guide entry. It
also said that recursion is only checked by bounded unrolling and that bitwise operators are skipped;
direct recursion on a list tail or a countdown is proved by induction, and bitwise operators on scalar
integers are checked as 64-bit bitvectors. The evaluation guides link to the current locations of the
eval harness and `models.yml`. The mutation gate's design doc is filed as implemented.
