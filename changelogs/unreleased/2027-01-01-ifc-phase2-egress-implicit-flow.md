### Added
- Opt-in package IFC egress policy (`[ifc] egress_forbid = [...]` in `ailang.toml`, `#2591`) enforcing `{not ℓ}` across all parameter positions of registered stdlib egress sinks (`std/fs`, `std/net`, `std/ai`, `std/ai/transport`, `std/io`, `std/debug`, `std/stream`, `std/process`, and bare prelude `println`) for the declaring package's own modules, with compile-cache invalidation (`$ifc.egress_forbid`) and inferred-demand publication for exported wrappers.
- Machine-readable per-file `files` status array (`file`, `status`, `error_count`) in `ailang check --package --json` / `--package-dir --json` output while preserving non-zero exit on any failure (`#2131`, D-TRIAGE-61 = A).

### Changed
- Static IFC checking now propagates `if` condition labels and `match` guard labels into the selected value (`#2131`, D-TRIAGE-60 = A), unifying implicit-flow handling across `if`, `match` guards, and `std/list.filterE` (compile cache bumped `v23` → `v24`).
