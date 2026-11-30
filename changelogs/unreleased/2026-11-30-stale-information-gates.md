### Added — two gates that stop documentation from claiming what is no longer true

- `make check-limitation-probes` (CI): every row on `docs/LIMITATIONS.md` and the site
  limitations page is backed by a probe in `docs/limitation_probes/` that must still
  reproduce the limitation, or by a reasoned line in `UNPROBED.txt`. A fix that lifts a
  limitation turns the gate red until the pages say so. 14 probes; self-test with
  `make test-check-limitation-probes`.
- `make check-planned-status` (CI): a design doc whose header says Implemented, RESOLVED or
  SUPERSEDED may not stay in `design_docs/planned/`, which the public roadmap is generated
  from. Self-test with `make test-check-planned-status`.

### Fixed — stale limitation and roadmap entries (sweep, 2026-11-30)

- Re-measured every limitation row on `v1.0.0-rc.1`. The WASM/REPL parity row described a
  fix, not a limitation, and moved to "Recently resolved"; the callback-effect note cited
  `#573`/`#1326` as tracking an open defect, but both are closed (the defect still
  reproduces and is now marked untracked).
- 18 finished design docs and sprint plans moved out of `design_docs/planned/` (to
  `implemented/<version>/`, or `archive/2026-11/` when superseded), links rewritten; the
  roadmap no longer lists them (incl. three verifier bugs fixed in `v0.61.0`).
