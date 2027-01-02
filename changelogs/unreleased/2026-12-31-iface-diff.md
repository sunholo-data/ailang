### Added — `ailang iface --diff` structured interface blast-radius comparison (2026-12-31)

Implemented M1 of `m-decision-entropy-monitor` (`design_docs/planned/v0_31_0/m-decision-entropy-monitor.md`):

- Added pure, deterministic `iface.DiffInterfaces` and `iface.UnavailableDiff` in `internal/iface/diff.go`, classifying edits between two normalized module interfaces as `none`, `additive`, `breaking`, or `unavailable`, with per-function signature/effect-row changes (`effect_row_changed`) and per-type constructor, parameter, and alias diffs.
- Added `ailang iface --diff [--relax-modules] <before.ail> <after.ail>` in `cmd/ailang/iface_diff.go` and `cmd/ailang/commands_language.go`. Following the machine-to-machine Rev-2 contract, `--diff` always emits one structured JSON verdict on stdout and exits `0` — including when either side fails to parse/typecheck (`compile_failed`) or does not exist (`snapshot_missing`) — while leaving existing one-arg and `--compact` `ailang iface` behavior unchanged.
