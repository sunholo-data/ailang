### Fixed — The IFC labels guide no longer shows a join annotation that does not parse (#2131, note 3)

The guide said joins "combine naturally (`<email ⊔ pii>`)", but `string<email ⊔ pii>` fails to parse. The guide and the Why AILANG page now say the following:
- an annotation names one label;
- joins are inferred, never written;
- diagnostics print joins as `<email> ⊔ <pii>`.

Ruled as D-TRIAGE-59.
