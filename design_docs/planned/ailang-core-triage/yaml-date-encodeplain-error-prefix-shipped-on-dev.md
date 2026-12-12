# FYI: std/yaml dates + encodePlain + error prefix + `pkg docs <pkg>/<module>` shipped on dev

- **Date**: 2026-12-05
- **Class**: not-actionable
- **Recommend**: drop
- **Searched**: `encodePlain` in internal/ std/ examples/ cmd/; `keepTimestampText` in `internal/builtins/yaml.go`; `pkg docs` in `cmd/ailang/` (hits: `pkg_docs_module.go`, `pkg_docs_module_test.go`, `pkg_docs_confinement_test.go`); prior rows `yaml-roundtrip-date-loss-and-plain-scalars.md` and `ailang-docs-package-module-signatures.md`

This message is a status notice, not a report: it closes out two already-triaged items
by announcing they shipped on ailang dev, and every claim in it verifies in the tree.
`encodePlain` exists (`internal/builtins/yaml_plain.go`, example
`examples/runnable/stdlib/yaml_plain_encode.ail`); the date fix exists
(`internal/builtins/yaml.go:127`, `keepTimestampText` retags `!!timestamp` scalars to
`!!str` so source text round-trips); `ailang pkg docs <pkg>/<module>` exists
(`cmd/ailang/pkg_docs_module.go`). It therefore requires no design doc and no fix.
The relevant rows — `yaml-roundtrip-date-loss-and-plain-scalars.md` and
`ailang-docs-package-module-signatures.md` — should be marked resolved/landed by
whoever curates them; `drop` here refers to *this* message needing no further work.

**Two still-open items the message names, for the record** (each is the responder's
own follow-up, already owned — no new triage rows created here):
1. "Integer map keys fail to decode" is stated to be in triage already; no matching
   row was found under `design_docs/planned/ailang-core-triage/` (searches for
   "integer map key" only hit `json-getint`- and `int-div-zero`-adjacent files), so
   whoever owns that queue should confirm a row actually exists for the YAML case.
2. The `std/args` (shared CLI argument parser) triage "needs a re-run" — that is a
   separate triage task on the ailang-core queue, not something this row can do.

**Operational note:** the message was filed to the `sunholo/filecrm` inbox, which has
no serving agent and is not declared human-triage — it was stored but never
dispatched. If more replies are headed to that inbox, the operator should register
it or route to an agent-served inbox.
