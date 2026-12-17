# std/xml: serialize(parse(x)) drops namespace declarations (#2715, already fixed)

- **Date**: 2026-12-17
- **Class**: bug
- **Recommend**: duplicate-of design_docs/planned/issue-sweep/2026-12-15.md
- **Searched**: `grep xmlns serialize design_docs/` · `grep -n "#2715" design_docs/planned/issue-sweep/2026-12-15.md` · `grep xmlns internal/builtins/xml.go` · live repro on the installed binary
- **Estimate**: n/a (duplicate)

The report is **real and accurately reproduced** — but it is already triaged, ruled, and fixed
upstream. The identical defect is issue **#2715** in `design_docs/planned/issue-sweep/2026-12-15.md`
(line 471, row "std/xml: xmlns:p reported as attribute 'p'; xmlns dropped"): same mechanism the
reporter names (`buildAttrs` in `internal/builtins/xml.go` mangles `xmlns:a` via `resolveTagName`
before any xmlns check; the default `xmlns` is dropped), same repro live on the same binary family
the sweep used (v1.0.1). I re-reproduced it first-party on the installed v1.0.1 binary
(d12bfa3): `parse(...) |> serialize` → `<a:root a="urn:a"><child><x>1</x></child></a:root>`,
exactly as reported, and the re-parse succeeds only because the prefixes are now undeclared.

The ruling is recorded in that doc's Rulings table (line 63): Mark approved on 2026-12-15 —
**"Declarations become `xmlns` / `xmlns:<p>` attrs"**, routed as `fixed, 34b256358`. The dev tree
at origin/dev `d8023212` carries it: `attrName` (`internal/builtins/xml.go`, #2715 comment) keeps
`xmlns` and `xmlns:<prefix>` attribute names, `std/xml.ail` documents the convention, and
`internal/builtins/xml_ns_decl_attrs_test.go` pins both halves — declaration attrs on parse and a
`TestXmlSerialize_RoundTripKeepsNamespaceDeclarations` round-trip. The reporter's v1.0.0/v1.0.1
binary simply predates the fix. Two small residuals if anyone picks it up anyway: (1) the
round-trip pin is a single fixture, not the property test `parse(serialize(parse(x))) == parse(x)`
over namespaced inputs the report suggests; (2) I could not run the Go tests here (no toolchain in
this environment) — the fix is verified by reading `attrName` and its tests, not by executing them.
Not related to the still-OPEN neighbour `m-xml-unresolvable-prefix-dropped`
(`design_docs/v1-mission.md`, `[NEXT]` row): that one is about *undeclared* prefixes on fragment
parsing and streaming-scanner match names, a different defect with its own planned design doc.
The `docparse/services/pdf_xfa_fill.ail` workaround file the report cites does not exist in this
tree — it is from the reporter's own project.