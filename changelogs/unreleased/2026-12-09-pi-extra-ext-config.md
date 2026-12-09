### Fixed — `AILANG_PI_EXTRA_EXT` is read through the config registry

The fine-tune harness's extra pi extensions were read with a bare `os.Getenv` in
`internal/executor/pi/args.go`, which the lint rule forbids, so dev CI was red from
ac80fdb45. The variable is now registered in `internal/config` (`PiExtraExt()`),
with the same behaviour: comma-separated paths, each
passed to pi as `-e <path>`. The M-AI-MAX-TOKENS-DEFAULTS design doc, marked
implemented in ee42429de, moves to `design_docs/implemented/v1_0_1/`.
