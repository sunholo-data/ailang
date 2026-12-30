### Fixed

The compiler now rejects [cache artifacts](../../design_docs/implemented/v0_54_7/m-coreti-shared-encoding.md) with duplicate type node IDs, record fields, or row labels. Previously, a later entry could silently replace an earlier one even when the file passed its digest check.
