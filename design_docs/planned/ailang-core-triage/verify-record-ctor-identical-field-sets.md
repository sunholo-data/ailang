# `ailang verify` picks a record constructor by field set — two loaded types with identical fields give flaky / wrong SMT

- **Date**: 2026-12-23
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `record constructor`, `field shape/set`, `mk_`, `identical fields`, `nondetermin*|random iter*|map iteration`, `smt|z3|verify`, changelog scan for "same field names"; cross-read `design_docs/planned/v0_61_0/m-verify-soundness-coverage-program.md`
- **Binary**: reported against v1.5.0-dirty (7e86a51); analysis below is against tree HEAD 4349a1fe, which is newer. The reported repro (`docparse/services/pdf_backend_external.ail`) is not in this workspace, so the 12/30 split was not re-measured here.

## Why

The reporter's guess is right in kind, and the tree narrows it further. Record literals resolve their SMT sort by **field-set key**, and the disambiguation the report asks for ("use the literal's checked type") already exists but **does not engage when two *named aliases* share a field set** — the exact reported shape (`PdfTextLayer` local vs `PopplerTextLayer` in `ailang_parse/pdf_poppler`, both loaded, identical fields):

- `registerRecordAlias` (`internal/smt/codegen_decl_graph.go`, `registerRecordAlias`) writes `activeFieldSetToSort[key] = aliasName` **unconditionally — last registration wins**. Aliases register in sorted name order (`beginRecordSorts`, `internal/smt/codegen_record_sorts.go`), so at HEAD `PopplerTextLayer` > `PdfTextLayer` means `mk_PopplerTextLayer` is the primary for that field set **always**, whatever the literal's checked type says.
- The collision-escape hatch, `recordForLiteral` (`internal/smt/codegen_record_sorts.go`, `recordForLiteral`), only consults the literal's checked type when the field set has **shadowed candidates** in `activeShadowedRecords` — and only the `ExtraDeclarations` loop (inline ADT records) populates that table. The alias loop never does, so alias-vs-alias never reaches the checked-type branch: `recordForLiteral` returns the last-registered alias with no disambiguation. That is the emitted `(define-const result PdfTextLayer (mk_PopplerTextLayer ...))` → Z3 sort mismatch ERROR.
- This is a residual gap in a fix that already shipped for the neighbour case: alias vs **inline record** with the same field names (A2UIProp vs `std/json`'s `{key, value}`) was fixed by checked-type disambiguation — `m-verify-soundness-coverage-program.md` line 80 and `changelogs/v0.32-current.md:3203`. The alias-vs-alias case (identical fields, identical field sorts, across module boundary) was left to registration order.

On determinism: the reported binary flapped 12/30; at HEAD alias registration is sorted, so the same defect would be *deterministically wrong* (mk_PopplerTextLayer every run) rather than flaky — unless a second registration-order source (per-function `FilterSMTInputsForFunction` seeding, or the binary's unsorted alias loop at 7e86a51) supplies the variance. The design doc should pin down which. Either way the gate concern stands: `ailang verify` verdicts gate CI and published proof counts, and wrong-constructor encoding can in principle also **silently prove the wrong type's obligations** when field sorts happen to align, not just ERROR.

Scope notes for the design doc:
- Also audit the call sites that use bare `lookupRecordByFields` with no checked-type input at all: `codegen_infer.go:67`, `codegen_seq_hint.go:321`, `codegen_control.go:247` (record patterns), plus the seed resolution `resolveRecordLiteralSeeds` (`codegen_record_sorts.go`), which keys by field set too.
- Regression test needs a **two-module** fixture (local alias + imported alias, identical field sets) and repeated runs — a single-run golden test would not have caught the 12/30 flap.
- Fix is not a two-liner: `registerRecordAlias` must register collisions instead of overwriting (or the alias loop must feed `activeShadowedRecords`), `recordForLiteral`'s checked-type branch must be reachable for alias candidates, and the seed filter must keep both candidates when types tie — touching `codegen_decl_graph.go`, `codegen_record_sorts.go`, and likely `filter.go`, plus the fixture. Multiple acceptable remedies exist (registration-order fix + type check, checked-type-first resolution, or honest skip on tie), and the output gates CI and published proof counts, so per the rubric this is a design doc, not a direct fix.
