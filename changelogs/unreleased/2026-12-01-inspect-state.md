### Added — `ailang inspect --state`: find implicit state machines (M-EXPLICIT-STATE)

An opt-in report, read from the type-checked module (typed Core and its type info, never the
AST), of state that never became a sum type. For each state record (a record type the module
declares and some function takes and returns) it reports:

- **string modes**: a `string` field compared with and assigned only string literals (directly,
  by copying the same field, or through one level of helper parameter that every in-module call
  fills with a literal), with its literal set and a suggested `type Mode = A | B | …`;
- **implied flags**: bool fields where `b ⇒ a` is an inductive invariant of every construction
  and update in the module (`(a=false, b=true)` is never built) — any write the rule cannot
  classify (a parameter, a call, another record's field) suppresses the pair;
- **hidden pairs**: in a `(S, E) -> S` function over sum types, the (state, event) values a
  catch-all arm covers, computed with the same `exhaust.Check` engine as `TC_MATCH_002`
  (`unknown` when the constructor universe is unavailable, never "all explicit").

A field read through an unannotated helper (an open row) is counted beside the finding, never
attributed; a use the matcher does not recognise makes the field `unresolved`, not a finding.
`--json` adds a `state` array per file; the agent format prints a `state:` block only for files
with findings. Without `--state`, `inspect` output is byte-identical. New package
`internal/stateaudit`; `pipeline.Artifacts` gains `MatchUniverse`. Design:
`design_docs/planned/v1_1_0/m-explicit-state-machines.md`.
