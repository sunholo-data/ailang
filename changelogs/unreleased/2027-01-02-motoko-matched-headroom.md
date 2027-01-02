### Fixed — Motoko comparisons calculate headroom on matched runs (2027-01-02)

Unmatched peer results could trigger or hide a ceiling warning in the
[Motoko harness comparison](https://github.com/sunholo-data/ailang/blob/dev/design_docs/motoko-mission.md).
Each comparison now uses its matched controls, and the pooled warning uses
only runs shared by all three harnesses. The table shows a dash when no
controls match. Per-harness pass rates still include every valid run after deduplication.
