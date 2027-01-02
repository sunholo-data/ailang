### Changed — registry check budgets: refusals you can reproduce, and a deadline on every check (2026-12-29)

- A package refused for memory or time now gets the cap and its source, the instance limit, the measured peak and wall
  time, the machine it ran on, and a `docker run` command with the same limits. The old advice, to measure locally, gave
  numbers that do not compare.
- `ailang check` on the validator runs with `GOMEMLIMIT` set 64 MiB under the memory cap, so Go collects garbage before
  the cap is reached. The process is still killed above the cap.
- The single-file check, `ailang verify` and the strict-bytecode check are now killed after 200 s. They had no kill
  deadline, so one upload could hold a validator process for good.
- Each publish records `check_peak_rss` and `check_wall_ms` under `validation` in `metadata.json`.
- The validator refuses to start when the instance leaves less than 128 MiB for a check.

Takes effect when the validator is next deployed. Guide: `docs/docs/guides/package-publishing.md`, "Check Budgets". Design:
`design_docs/planned/v0_56_1/m-validator-check-budget-parity.md`.
