### Tests — Check the full output of `ailang iface --compact` (2026-12-29)

The CLI regression test now compares compact output byte for byte with the
formatted JSON interface for a function module and a module exporting a record
and a recursive ADT. This catches missing signatures, output from the wrong
module, and changes to trailing newlines. See [M-IFACE-COMPACT-ADT-FIELDS](../../design_docs/implemented/v0_25_1/m-iface-compact-adt-fields.md).
