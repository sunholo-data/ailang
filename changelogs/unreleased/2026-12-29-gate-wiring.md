### Fixed — CI wiring checks cover formatting and ShellCheck (2026-12-29)

The workflow audit now detects missing invocations of both gates and their
self-tests. Their names bypassed the prefix check described in the
[V1 queue](../../design_docs/v1-mission.md) under m-gate-wiring-classifier-prefix-blind.
