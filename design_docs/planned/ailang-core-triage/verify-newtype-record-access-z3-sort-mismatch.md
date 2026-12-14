# verify: Z3 sort mismatch on newtype record access (b.quote on Box newtype, #2743)

- **Date**: 2026-11-24
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `newtype` across design_docs/, `z3|smt` across design_docs/, `accessor` in `internal/smt/`, the existing triage rows (`smt-encode-dt-builtins.md`, `verify-ensures-verified-without-encodable-refutation.md`), and the backlog (`ailang-core-backlog.md` — no row for this; none found for terms: newtype record access SMT encoding, Box unwrap, Z3 sort mismatch)
- **Estimate**: n/a (design-doc)

The report is actionable and the mechanism checks out in the code. `encodeRecordAccess`
(`internal/smt/codegen_records.go`) emits `(quote b)` where `b` has the newtype's own ADT sort
(`Box`), but the `quote` accessor is only declared on the *inline record* of the constructor field
(declared via `ExtraDeclarations`, registered in `internal/smt/codegen_record_sorts.go`) — the
accessor does not exist on the `Box` sort, so Z3 rejects with a sort mismatch. This is a loud
error, not unsoundness, consistent with the report. The workaround works because pattern
encoding (`encodePattern`, `internal/smt/codegen_control.go`) is the only place that currently
unwraps the constructor before binding the record.

Why design-doc, not direct-fix: there are at least three acceptable encodings with different
semantics and blast radius — (a) apply the Box datatype selector before the record accessor in
`encodeRecordAccess` (local, but only fixes the direct-access shape and must match how
`encodeRecordUpdate` builds `(Box …)` args, which has the same latent unwrap problem);
(b) encode newtype-record ADTs transparently as their inner record sort — stronger, but this
collides with the ruling in `design_docs/planned/v1_0_0/m-v1-nominal-type-identity.md` that
newtype-record ADTs are *nominal*, not aliases ("newtype-record ADTs expand only against a
record", and "two newtypes can meet through a record" — a transparent SMT encoding would make
distinct `Box` sorts equal to their records inside Z3, changing what VERIFIED means for
newtype-typed contracts); (c) refuse to encode with a clear "access through pattern first" reason
instead of surfacing a raw Z3 error. Choice (a) vs (b) changes the verifier's trust contract for
nominal types (row 3/4 of the rubric), and (b) also requires reconciling with the nominal-type
identity doc, which no single ≤2-line edit can do. The fix likely touches `encodeRecordAccess`,
`encodeRecordUpdate`, and whichever pass declares the ADT + inline record — more than one file
in the (b) case regardless.

Secondary note from the report: S1 (substring out of range, #2741) re-confirmed on origin/dev
`248e9e11c` — that is a re-confirmation of an existing issue, not a new subject; no existing
design doc or backlog row mentions it (`none found` for `substring` in planned/ and the
backlog), so #2741 itself should simply be moved forward in whatever queue holds it.

**TRIAGE_FILE:** `design_docs/planned/ailang-core-triage/verify-newtype-record-access-z3-sort-mismatch.md`
**RECOMMEND:** `design-doc`
