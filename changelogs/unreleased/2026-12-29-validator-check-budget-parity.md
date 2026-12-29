### Changed — a publish stopped by the registry's check budget says what it ran on (2026-12-29)

When the registry stopped a package's check for using too much memory or time, it told the publisher to
measure on their own machine. Those numbers do not compare: `sunholo/celestial@0.6.0` peaked at 241 MB on a
Mac and was stopped at 384 MiB. The refusal now gives the cap and where it comes from, the sampled peak, the time,
the platform, `GOMAXPROCS` and `GOMEMLIMIT`, and a `docker run` command that runs the check in the validator's image.
New section in `docs/docs/guides/package-publishing.md`: "When the Validator Stops the Check".

- The check now runs with `GOMEMLIMIT` 64 MiB under the cap, so Go collects garbage harder before the
  validator has to stop it. The cap and the 200-second limit are unchanged.
- `metadata.json` records `validation.check_peak_rss` and `validation.check_wall_ms` for each published version.
  Older records still read; a missing value was not measured.
- A server with too little memory to run a check answers 500, not a refusal of the package.

Takes effect when the validator is deployed with the next release.
Design: `design_docs/planned/v0_56_1/m-validator-check-budget-parity.md`.
