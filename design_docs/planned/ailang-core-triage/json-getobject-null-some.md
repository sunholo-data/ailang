# std/json.getObject returns Some(JNull) on a JSON null key — inconsistent with the other getters

- **Date**: 2026-12-10
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `getObject` across `design_docs/` (hits: `implemented/v0_7_0/m-json-helpers.md`, which introduced the helpers and rules on nothing about null), `docs/docs/reference/option-vs-result.md` (documents the family, not the null case). No existing doc rules on this. none found for the null-semantics question.
- **Estimate**: ~3 lines in `std/json.ail` (`getObject`) + goldens/tests — exceeds what a silent semantics change to a **stable** module may cost

**Why**: Verified reproduction on v1.0.0: `getObject(decode('{"cfg": null}'), "cfg")` gives `Some(JNull)`, while `getString`/`getInt`/`getBool`/`getArray` all give `None` on `null` because each applies its `asX` conversion (`std/json.ail` v0.6.4 block). `getObject` is the odd one out — it returns `get(obj, key)` unconverted, so it also returns `Some(JString)`/`Some(JInt)` for non-object values, not just `Some(JNull)`; the report undersells the inconsistency. The two-line fix is obvious, but `std/json` is `"stable"` in `std/STABILITY.toml` under the 1.x Stability Promise (lowering a tier is a breaking change after 1.0, m-v1-release-gates §4.2) and PLE harnesses already code around the current behaviour (`realObject` guard in `ple_harness/driver_core.ail:221`). Changing what a stable function returns for existing inputs is a public-semantics change post-1.0 — it needs a design doc ruling (fix now as a bugfix vs deprecate-and-add `getObjectStrict` vs document-as-is), a golden/changelog/docs pass, and a decision on the broader non-object case. Row 4 of the rubric; the trivial diff is exactly the trap the rubric warns about.
