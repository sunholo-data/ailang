### Fixed — motoko starts again on the eval rig (2026-12-28)

The rig's motoko checkout predated AILANG v1.1.0's 3-argument `ProcessError::Timeout` and
`OutputLimitExceeded` (#2834), so it exited before starting and the eval canary dropped every motoko arm
(#3023). The rig now runs `sunholo/main-dst-20261228`: upstream motoko `main` `dd3cf752` plus our eval
profiles. See `MOTOKO.md` §23.
