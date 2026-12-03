### Fixed — publishing a release baseline no longer removes models from the benchmark dashboard

`tools/publish-unified-dashboard.sh <version>` used to publish only that version's baseline (plus its local
rotation) whenever `eval_results/baselines/<version>` existed, so every model not re-run for the release
vanished from the site — publishing the v1.0.0 baseline cut it from 19 standard and 16 agent models to 6.
Release mode now also merges the cloud rolling bank and every local rotation, exactly as rolling mode
does: the newest result wins each (model, benchmark, language, mode, trial) slot, and each model's row
shows the version and date it was last measured on (`latestVersion`, `lastRun`). Re-running a model is
no longer needed to keep it on the dashboard.
