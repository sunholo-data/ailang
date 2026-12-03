### Changed — benchmark curation for v1.0.0 (benchmarks/CURATION.md)

- Saturation and tier moves are now judged **per model band** (weak / mid / flagship), never pooled across all models. Promotion to `smoke` and the 4-dimension demotion need the condition in the weak band; the `frontier` rules name the flagship roster.
- "N consecutive baselines" is replaced by an **evidence window**: ≥ 3 runs from ≥ 2 models of the band, on or after the latest comparability boundary, plus a 3-trial confirmation of the deciding cells.
- New §5a **anchors** (occasional pinned baselines; v1.0.0 is the first; nothing carried forward) and §5b **comparability boundaries** (v1.0.0-rc.3: `MOD017`, `TC_UNBOUND_TYPE_001`).
- Design: `design_docs/planned/v1_0_0/m-v1-benchmark-baseline-curation.md`.
