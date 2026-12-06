### Fixed — benchmark dashboard dropped the v1.0.0 baseline when published as an rc

`tools/publish-unified-dashboard.sh v1.0.0-rc.4` found no `eval_results/baselines/v1.0.0-rc.4`,
fell back to the cloud rolling bank, and never read `baselines/v1.0.0`. The rolling bank holds
no baseline rows, so the 2026-12-05 publish rated 803 runs instead of 1,916: the standard-mode
Python ELO showed one model, last run on v0.41.0, and the AILANG and agent boards lost their
v1.0 rows too. A publish with no baseline for its own version now also merges the newest
release baseline (only the newest; merging all 43 would bring back retired models). Newest
result per slot still wins. Republished: standard Python now rates 11 models on v1.0.0-rc.4.
