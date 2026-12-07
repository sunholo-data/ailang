# `std/json.getObject` returns `Some(JNull)` for a key holding JSON null

- **Date**: 2026-12-07
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `getObject`, `JNull` across `design_docs/`; read the implementing doc `design_docs/implemented/v0_7_0/m-json-helpers.md` (introduced getObject, silent on null); sibling triage rows `json-getint-silent-float-truncation.md` and `stdlib-number-naming-and-result-option-convention.md` (same accessor family, neither rules on null); `grep getObject` over `tests/ goldens/ .stdlib-golden/ docs/` (`.stdlib-golden/json.json` pins the signature only; no test pins the null behaviour).
- **Estimate**: omitted (design-doc route)

**Verified by reproduction** on the local dev build (v1.0.0-rc.4, a3572ea; report used rc.5/109f119): the reporter's inline test — `getObject(decode("{\"cost\": null}"), "cost")` → `Some`, `asObject` of it → `None`, `encode` → `"null"` — passes as written (`ailang test` ✓). The mechanism is `std/json.ail` (`getObject`, lines 255-257): it is a bare `get(obj, key)` passthrough, the only getter in the v0.6.4 convenience family that does not apply its `asX` to the found value. Every sibling (`getString`, `getNumber`, `getInt`, `getBool`, `getArray`) returns `None` on a null value because `asX(JNull)` is `None`; `getObject` alone leaks `Some(JNull)`, contradicting its own doc comment ("Get nested object from JSON object by key").

**Why design-doc and not direct-fix, despite the ~1-line fix** (`match get(obj, key) { Some(j) => asObject(j), None => None }`): (a) rubric row 3 — there is more than one acceptable answer: align with the sibling family (`None` on null), or keep the raw passthrough and document it as such (`get` itself must return `Some(JNull)` — null is a legitimate JSON value — so "getObject is a raw get" is a defensible reading of the current contract); (b) rubric row 4 — `std/json` is `"stable"` in `std/STABILITY.toml`, so changing the return on the null-value class is a public-surface semantics change that must be made deliberately, with the doc comment, `ailang docs` LongDesc and any caller-facing notes moved together.

Scope guidance for the eventual doc (not a decision here): fold into one `std/json` accessor-family contract doc together with `json-getint-silent-float-truncation.md` — same file, adjacent contracts (null-handling and number-lossiness), one coherent ruling — and decide explicitly whether `get` keeps returning `Some(JNull)` (it should: it is the raw accessor) so the family convention becomes "convenience getters apply their `asX`, `get` does not".
