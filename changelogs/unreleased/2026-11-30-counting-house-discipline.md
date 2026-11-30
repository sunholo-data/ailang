### Added — M-COUNTING-HOUSE-DISCIPLINE M1: the fleet's intent policy, in AILANG

- `internal/mission/policy/intents.ail` is the one vocabulary for fleet autonomy:
  - tiers `off | shadow | propose | act`;
  - the eight write-intent kinds;
  - harm classes H0–H3;
  - the closed set of reason codes, each routed to one queue (`hard_no`, `maybe`, `system`) by an exhaustive match;
  - the approval decision per tier;
  - the promotion and demotion ladder.
- The ladder rules:
  - the rule only files a proposal, one tier up and never a skip;
  - the row moves only on an approval (D1);
  - demotion is automatic: one tier on H2/H3 or three consecutive `outcome_unknown`, and `off` on a quota pause.
- The ladder's integer core (`stepDown`, `approvedRank`, `shadowReady`, `proposeReady`) is proved with `ailang verify`.
- `internal/mission/policy` (Go) carries the module inside the binary with `//go:embed`, because the coordinator images have no source tree. It writes the module out at load time and compiles it there. There is no Go copy of any rule: a module that cannot load is an error.

### Fixed — `internal/embed`: a local module that fails the type checker no longer loads

- `Engine.Load` discarded the pipeline's compile error and elaborated the module anyway through `LoadAndEvaluate`, which skips the pipeline's checks (match exhaustiveness, IFC, typed holes). So an embedded AILANG policy with a non-exhaustive match loaded and ran.
- A compile error is now returned whenever the module's source is under the engine's root. The fall-through is kept only for preloaded package modules with no local file.
- Regression test: `internal/embed/load_checks_test.go`.
